package store_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/store"
)

func newTestMeeting(t *testing.T, st *store.Store, start time.Time) store.Meeting {
	t.Helper()
	m, err := st.CreateMeeting(context.Background(), store.Meeting{
		Slug:      fmt.Sprintf("m-%d", start.Unix()),
		StartsAt:  start.Unix(),
		LocalDate: start.Format("2006-01-02"),
		LocalTime: start.Format("15:04"),
		TZ:        "Europe/Belgrade",
		Place:     "Чердак Чая",
		Status:    "scheduled",
		Source:    "manual",
	}, nil, store.PosterAsset{
		Source:   "placeholder",
		MimeType: "image/png",
		Data:     []byte("png"),
	}, store.AuditEntry{Action: "meeting.created"})
	require.NoError(t, err)
	return m
}

func newTestRound(t *testing.T, st *store.Store, meetingID, publishAt, deadlineAt int64) store.RSVPRound {
	t.Helper()
	round, err := st.CreateRSVPRound(context.Background(), store.RSVPRound{
		MeetingID:  meetingID,
		StartsAt:   deadlineAt + 3600,
		LocalDate:  "2026-12-20",
		LocalTime:  "19:00",
		TZ:         "Europe/Belgrade",
		Place:      "Чердак Чая",
		PublishAt:  publishAt,
		DeadlineAt: deadlineAt,
	}, store.AuditEntry{Action: "rsvp.round_created"})
	require.NoError(t, err)
	return round
}

func TestRSVPRoundCreatesPublishAndCloseActions(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	now := time.Now().Unix()
	m := newTestMeeting(t, st, time.Now().Add(40*time.Hour))
	round := newTestRound(t, st, m.ID, now+10, now+1000)

	assert.Equal(t, "scheduled", round.State)
	actions, err := st.DueScheduledActions(ctx, now+10, 10)
	require.NoError(t, err)
	require.Len(t, actions, 1)
	assert.Equal(t, "rsvp_publish", actions[0].Kind)

	claimed, err := st.ClaimScheduledAction(ctx, actions[0].ID, now+10)
	require.NoError(t, err)
	assert.True(t, claimed)
	claimed, err = st.ClaimScheduledAction(ctx, actions[0].ID, now+10)
	require.NoError(t, err)
	assert.False(t, claimed)
	require.NoError(t, st.FinishScheduledAction(ctx, actions[0].ID, "done", 0, now+10))

	actions, err = st.DueScheduledActions(ctx, now+1000, 10)
	require.NoError(t, err)
	require.Len(t, actions, 1)
	assert.Equal(t, "rsvp_close", actions[0].Kind)
}

func TestRSVPOnlyOneCurrentRoundPerMeeting(t *testing.T) {
	st, _ := openStore(t)
	m := newTestMeeting(t, st, time.Now().Add(48*time.Hour))
	now := time.Now().Unix()
	newTestRound(t, st, m.ID, now, now+1000)

	_, err := st.CreateRSVPRound(context.Background(), store.RSVPRound{
		MeetingID:  m.ID,
		StartsAt:   now + 2000,
		LocalDate:  "2026-12-21",
		LocalTime:  "19:00",
		TZ:         "Europe/Belgrade",
		Place:      "Чердак Чая",
		PublishAt:  now,
		DeadlineAt: now + 1900,
	}, store.AuditEntry{Action: "rsvp.round_created"})
	require.Error(t, err)
}

func TestPollAnswerLifecycleAndIdempotency(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	now := time.Now().Unix()
	m := newTestMeeting(t, st, time.Now().Add(40*time.Hour))
	round := newTestRound(t, st, m.ID, now-10, now+3600)
	require.NoError(t, st.MarkRoundOpen(ctx, round.ID, "poll-1", -100, 5, now))
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 42, FirstName: "Анна"}))

	changed, err := st.ApplyPollAnswer(ctx, round.ID, 42, "yes", "Анна", 1001, now+1, store.AuditEntry{})
	require.NoError(t, err)
	assert.True(t, changed)
	mark, err := st.RSVPMark(ctx, round.ID, 42)
	require.NoError(t, err)
	assert.Equal(t, "yes", mark.State)

	// Тот же update_id не меняет отметку и не добавляет историю, даже если
	// полезная нагрузка отличается.
	changed, err = st.ApplyPollAnswer(ctx, round.ID, 42, "no", "Анна", 1001, now+2, store.AuditEntry{})
	require.NoError(t, err)
	assert.False(t, changed)
	mark, err = st.RSVPMark(ctx, round.ID, 42)
	require.NoError(t, err)
	assert.Equal(t, "yes", mark.State)

	changed, err = st.ApplyPollAnswer(ctx, round.ID, 42, "no", "Анна", 1002, now+3, store.AuditEntry{})
	require.NoError(t, err)
	assert.True(t, changed)
	changed, err = st.ApplyPollAnswer(ctx, round.ID, 42, "withdrawn", "Анна", 1003, now+4, store.AuditEntry{})
	require.NoError(t, err)
	assert.True(t, changed)

	history, err := st.AttendanceHistoryList(ctx, round.ID)
	require.NoError(t, err)
	require.Len(t, history, 3)
	assert.Equal(t, "vote", history[0].Action)
	assert.Equal(t, "change", history[1].Action)
	assert.Equal(t, "withdraw", history[2].Action)

	_, err = st.ApplyPollAnswer(ctx, round.ID, 42, "yes", "Анна", 1004, round.DeadlineAt, store.AuditEntry{})
	assert.ErrorIs(t, err, store.ErrRSVPRoundClosed)
}

func TestAdminRemovalIsTerminal(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	now := time.Now().Unix()
	m := newTestMeeting(t, st, time.Now().Add(40*time.Hour))
	round := newTestRound(t, st, m.ID, now-10, now+3600)
	require.NoError(t, st.MarkRoundOpen(ctx, round.ID, "poll-2", -100, 6, now))
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 42, FirstName: "Анна"}))
	_, err := st.ApplyPollAnswer(ctx, round.ID, 42, "yes", "Анна", 2001, now+1, store.AuditEntry{})
	require.NoError(t, err)

	_, err = st.AdminRemoveMark(ctx, round.ID, 42, now+2, store.AuditEntry{
		ActorType: "admin", ActorTGID: 100, ActorName: "Админ",
	})
	assert.ErrorIs(t, err, store.ErrRSVPTooEarly)
	mark, err := st.RSVPMark(ctx, round.ID, 42)
	require.NoError(t, err)
	assert.Equal(t, "yes", mark.State)

	correctionAt := m.StartsAt + 60
	changed, err := st.AdminRemoveMark(ctx, round.ID, 42, correctionAt, store.AuditEntry{
		ActorType: "admin", ActorTGID: 100, ActorName: "Админ",
	})
	require.NoError(t, err)
	assert.True(t, changed)
	mark, err = st.RSVPMark(ctx, round.ID, 42)
	require.NoError(t, err)
	assert.Equal(t, "removed_by_admin", mark.State)

	_, err = st.ApplyPollAnswer(ctx, round.ID, 42, "yes", "Анна", 2002, correctionAt+1, store.AuditEntry{})
	assert.ErrorIs(t, err, store.ErrRSVPRoundClosed)
	mark, err = st.RSVPMark(ctx, round.ID, 42)
	require.NoError(t, err)
	assert.Equal(t, "removed_by_admin", mark.State)

	_, err = st.AdminRemoveMark(ctx, round.ID, 99, correctionAt+2, store.AuditEntry{ActorTGID: 100})
	assert.ErrorIs(t, err, store.ErrRSVPNotYes)
}

func TestStopActiveRoundsCancelsActionsAndKeepsHistory(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	now := time.Now().Unix()
	m := newTestMeeting(t, st, time.Now().Add(40*time.Hour))
	round := newTestRound(t, st, m.ID, now-10, now+3600)
	require.NoError(t, st.MarkRoundOpen(ctx, round.ID, "poll-3", -100, 7, now))
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 42, FirstName: "Анна"}))
	_, err := st.ApplyPollAnswer(ctx, round.ID, 42, "yes", "Анна", 3001, now+1, store.AuditEntry{})
	require.NoError(t, err)

	stopped, err := st.StopActiveRounds(ctx, m.ID, "rescheduled", now+2, store.AuditEntry{Action: "rsvp.round_stopped"})
	require.NoError(t, err)
	require.Len(t, stopped, 1)
	// Возвращается состояние до остановки, чтобы вызывающий мог закрыть Telegram-опрос.
	assert.Equal(t, "open", stopped[0].State)
	stored, err := st.RSVPRound(ctx, round.ID)
	require.NoError(t, err)
	assert.Equal(t, "stopped", stored.State)

	due, err := st.DueScheduledActions(ctx, now+7200, 10)
	require.NoError(t, err)
	assert.Empty(t, due)

	_, err = st.LatestValidRSVPRound(ctx, m.ID)
	assert.True(t, store.ErrNoRows(err))

	_, err = st.CreateRSVPRound(ctx, store.RSVPRound{
		MeetingID:  m.ID,
		StartsAt:   now + 7200,
		LocalDate:  "2026-12-22",
		LocalTime:  "19:00",
		TZ:         "Europe/Belgrade",
		Place:      "Чердак Чая",
		PublishAt:  now,
		DeadlineAt: now + 7100,
	}, store.AuditEntry{Action: "rsvp.round_created"})
	require.NoError(t, err)

	history, err := st.AttendanceHistoryList(ctx, round.ID)
	require.NoError(t, err)
	require.Len(t, history, 1)
	assert.Equal(t, "yes", history[0].NewState)
}
