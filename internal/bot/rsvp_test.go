package bot_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/go-telegram/bot/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	botpkg "misk-club-bot/internal/bot"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

func setClock(_ *botpkg.Service, at *time.Time) {
	testNow = func() time.Time { return *at }
}

func latestScheduledMeeting(t *testing.T, st *store.Store) store.Meeting {
	t.Helper()
	meetings, err := st.UpcomingScheduled(context.Background(), 0)
	require.NoError(t, err)
	require.NotEmpty(t, meetings)
	best := meetings[0]
	for _, meeting := range meetings {
		if meeting.ID > best.ID {
			best = meeting
		}
	}
	return best
}

func createMeetingAt(t *testing.T, st *store.Store, fake *fakeTelegram, service *botpkg.Service, start time.Time) store.Meeting {
	t.Helper()
	fake.send(service, 100, "Новая встреча")
	fake.send(service, 100, start.Format("02.01.2006 15:04"))
	return latestScheduledMeeting(t, st)
}

func seedPastMeeting(t *testing.T, st *store.Store, start time.Time, topics []string) store.Meeting {
	t.Helper()
	m, err := st.CreateMeeting(context.Background(), store.Meeting{
		Slug:      fmt.Sprintf("past-%d", start.Unix()),
		StartsAt:  start.Unix(),
		LocalDate: start.Format("2006-01-02"),
		LocalTime: start.Format("15:04"),
		TZ:        "Europe/Belgrade",
		Place:     "Чердак Чая",
		Status:    "scheduled",
		Source:    "manual",
	}, topics, store.PosterAsset{
		Source:   "placeholder",
		MimeType: "image/png",
		Data:     []byte("png"),
	}, store.AuditEntry{Action: "meeting.created"})
	require.NoError(t, err)
	return m
}

// seedAttendees открывает раунд прошедшей встречи и ставит отметки «Буду».
func seedAttendees(t *testing.T, st *store.Store, meeting store.Meeting, now int64, users ...int64) {
	t.Helper()
	ctx := context.Background()
	round, err := st.CreateRSVPRound(ctx, store.RSVPRound{
		MeetingID:  meeting.ID,
		StartsAt:   meeting.StartsAt,
		LocalDate:  meeting.LocalDate,
		LocalTime:  meeting.LocalTime,
		TZ:         meeting.TZ,
		Place:      meeting.Place,
		PublishAt:  now - 7200,
		DeadlineAt: now + 7200,
	}, store.AuditEntry{Action: "rsvp.round_created"})
	require.NoError(t, err)
	require.NoError(t, st.MarkRoundOpen(ctx, round.ID, fmt.Sprintf("poll-seed-%d", round.ID), -100, 1, now))
	for _, id := range users {
		require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: id, FirstName: "Участник"}))
		_, err := st.ApplyPollAnswer(ctx, round.ID, id, "yes", "Участник", 0, now, store.AuditEntry{})
		require.NoError(t, err)
	}
}

func pollAnswerUpdate(fake *fakeTelegram, userID int64, pollID string, options []int) *models.Update {
	fake.nextUpdate++
	return &models.Update{
		ID: fake.nextUpdate,
		PollAnswer: &models.PollAnswer{
			PollID:    pollID,
			User:      &models.User{ID: userID, FirstName: "Анна"},
			OptionIDs: options,
		},
	}
}

func TestCreateMeetingSchedulesRSVPRoundAtThreshold(t *testing.T) {
	st, fake, service := newService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	eligible := createMeetingAt(t, st, fake, service, now.Add(36*time.Hour))
	round, err := st.LatestRSVPRound(context.Background(), eligible.ID)
	require.NoError(t, err)
	assert.Equal(t, "scheduled", round.State)
	assert.Equal(t, eligible.StartsAt-36*60*60, round.PublishAt)
	assert.Equal(t, eligible.StartsAt-60*60, round.DeadlineAt)
	assert.Equal(t, texts.DefaultPlace, round.Place)

	tooLate := createMeetingAt(t, st, fake, service, now.Add(35*time.Hour))
	_, err = st.LatestRSVPRound(context.Background(), tooLate.ID)
	assert.True(t, store.ErrNoRows(err))
}

func TestSchedulerCanceledBeforePassLogsNoErrorsOrTelegramCalls(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := seedPastMeeting(t, st, now.Add(48*time.Hour), []string{"Тема"})
	_, err := st.LatestRSVPRound(ctx, meeting.ID)
	assert.True(t, store.ErrNoRows(err))

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	service.RunSchedulerOnce(canceled)

	errorsList, err := st.ErrorEntries(ctx, 10)
	require.NoError(t, err)
	assert.Empty(t, errorsList, "отмена при остановке не создаёт записей об ошибках")
	assert.Empty(t, fake.texts)
	assert.Empty(t, fake.polls)
	assert.Empty(t, fake.stopped)
	_, err = st.LatestRSVPRound(ctx, meeting.ID)
	assert.True(t, store.ErrNoRows(err), "проход не должен начинать создание расписания")
}

func TestSchedulerPublishesLateRecoveryAndPins(t *testing.T) {
	st, fake, service := newService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	round, err := st.LatestRSVPRound(context.Background(), meeting.ID)
	require.NoError(t, err)
	assert.Equal(t, now.Unix()+4*60*60, round.PublishAt)

	// Планировщик пропустил публикацию на час, но дедлайн ещё впереди.
	now = now.Add(5 * time.Hour)
	service.RunDueActions(context.Background())

	require.Len(t, fake.polls, 1)
	assert.Equal(t, int64(-100), fake.polls[0].chatID)
	assert.Contains(t, fake.polls[0].question, "в 04:00")
	assert.Equal(t, []string{"Буду", "Не буду"}, fake.polls[0].options)
	require.Len(t, fake.pinned, 1)
	assert.Equal(t, fake.polls[0].options, []string{"Буду", "Не буду"})

	stored, err := st.RSVPRound(context.Background(), round.ID)
	require.NoError(t, err)
	assert.Equal(t, "open", stored.State)
	assert.NotEmpty(t, stored.PollID)
	assert.NotZero(t, stored.MessageID)

	service.RunDueActions(context.Background())
	assert.Len(t, fake.polls, 1)
}

func TestSchedulerSkipsWhenDeadlinePassed(t *testing.T) {
	st, fake, service := newService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(36*time.Hour))
	round, err := st.LatestRSVPRound(context.Background(), meeting.ID)
	require.NoError(t, err)

	now = time.Unix(round.DeadlineAt, 0)
	service.RunDueActions(context.Background())

	assert.Empty(t, fake.polls)
	stored, err := st.RSVPRound(context.Background(), round.ID)
	require.NoError(t, err)
	assert.Equal(t, "skipped", stored.State)
	assert.Equal(t, "deadline_passed", stored.EndReason)
}

func TestPinFailureKeepsRoundOpenAndNotifies(t *testing.T) {
	st, fake, service := newService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)
	require.NoError(t, st.SetSetting(context.Background(), "errors.notification_recipients", "[100]"))
	fake.pinErr = errors.New("pin failed")

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	now = now.Add(5 * time.Hour)
	service.RunDueActions(context.Background())

	round, err := st.LatestRSVPRound(context.Background(), meeting.ID)
	require.NoError(t, err)
	assert.Equal(t, "open", round.State)
	require.Len(t, fake.polls, 1)
	assert.Empty(t, fake.pinned)

	var notified bool
	for _, message := range fake.texts {
		if message.chatID == 100 && stringsContains(message.text, "rsvp.pin_poll") {
			notified = true
		}
	}
	assert.True(t, notified)

	errorsList, err := st.ErrorEntries(context.Background(), 10)
	require.NoError(t, err)
	var found bool
	for _, entry := range errorsList {
		if entry.Operation == "rsvp.pin_poll" {
			found = true
		}
	}
	assert.True(t, found)
}

func stringsContains(value, part string) bool {
	for i := 0; i+len(part) <= len(value); i++ {
		if value[i:i+len(part)] == part {
			return true
		}
	}
	return false
}

func TestPollSendErrorNeedsAttentionWithoutRetry(t *testing.T) {
	st, fake, service := newService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)
	require.NoError(t, st.SetSetting(context.Background(), "errors.notification_recipients", "[100]"))
	fake.pollErr = errors.New("timeout after request was sent")

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	now = now.Add(5 * time.Hour)
	service.RunDueActions(context.Background())
	assert.Equal(t, 1, fake.pollCalls)

	service.RunDueActions(context.Background())
	assert.Equal(t, 1, fake.pollCalls, "неопределённая отправка не повторяется автоматически")

	round, err := st.LatestRSVPRound(context.Background(), meeting.ID)
	require.NoError(t, err)
	assert.Equal(t, "scheduled", round.State)
	assert.Empty(t, round.PollID)
	assert.Empty(t, fake.polls)

	errorsList, err := st.ErrorEntries(context.Background(), 10)
	require.NoError(t, err)
	assert.Contains(t, errorOperations(errorsList), "rsvp.publish_poll")
	for _, entry := range errorsList {
		if entry.Operation != "rsvp.publish_poll" {
			continue
		}
		var details map[string]any
		require.NoError(t, json.Unmarshal([]byte(entry.Context), &details))
		assert.Equal(t, float64(1), details["attempts"])
		assert.Equal(t, "manual_review", details["recovery_state"])
	}
}

func errorOperations(entries []store.ErrorEntry) map[string]bool {
	operations := map[string]bool{}
	for _, entry := range entries {
		operations[entry.Operation] = true
	}
	return operations
}

func TestSchedulerLeavesUnstartedActionsScheduledOnCanceledContext(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	round, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	now = now.Add(5 * time.Hour)

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	service.RunDueActions(canceled)

	assert.Zero(t, fake.pollCalls, "отменённый контекст не запускает действие")
	stored, err := st.RSVPRound(ctx, round.ID)
	require.NoError(t, err)
	assert.Equal(t, "scheduled", stored.State)
	assert.Empty(t, stored.PollID)
	due, err := st.DueScheduledActions(ctx, now.Unix(), 10)
	require.NoError(t, err)
	require.Len(t, due, 1)
	assert.Equal(t, "scheduled", due[0].State)
}

func TestSchedulerCompletesActionCanceledWhileRunning(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	round, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	now = now.Add(5 * time.Hour)

	running, cancel := context.WithCancel(ctx)
	fake.pollHook = cancel
	service.RunDueActions(running)

	require.Equal(t, 1, fake.pollCalls)
	stored, err := st.RSVPRound(ctx, round.ID)
	require.NoError(t, err)
	assert.Equal(t, "open", stored.State)
	assert.NotEmpty(t, stored.PollID)
	assert.NotZero(t, stored.MessageID)
	due, err := st.DueScheduledActions(ctx, now.Unix()+24*60*60, 10)
	require.NoError(t, err)
	assert.Empty(t, due, "результат действия записан после отмены контекста")
}

func TestClosePollErrorKeepsRoundOpenAndRetries(t *testing.T) {
	st, fake, service := newService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)
	require.NoError(t, st.SetSetting(context.Background(), "errors.notification_recipients", "[100]"))

	meeting := createMeetingAt(t, st, fake, service, now.Add(36*time.Hour))
	service.RunDueActions(context.Background())
	round, err := st.LatestRSVPRound(context.Background(), meeting.ID)
	require.NoError(t, err)
	require.Equal(t, "open", round.State)

	fake.stopErr = errors.New("stop failed")
	now = time.Unix(round.DeadlineAt, 0)
	service.RunDueActions(context.Background())

	// Неуспешный stopPoll не считается закрытием: раунд остаётся open до
	// подтверждения, действие возвращается в очередь с backoff.
	stored, err := st.RSVPRound(context.Background(), round.ID)
	require.NoError(t, err)
	assert.Equal(t, "open", stored.State)
	errorsList, err := st.ErrorEntries(context.Background(), 10)
	require.NoError(t, err)
	assert.Contains(t, errorOperations(errorsList), "rsvp.close_poll")
	for _, entry := range errorsList {
		if entry.Operation != "rsvp.close_poll" {
			continue
		}
		var details map[string]any
		require.NoError(t, json.Unmarshal([]byte(entry.Context), &details))
		assert.Equal(t, float64(1), details["attempts"])
		assert.Equal(t, "stop_poll_retry", details["recovery_state"])
	}

	due, err := st.DueScheduledActions(context.Background(), now.Unix()+29, 10)
	require.NoError(t, err)
	assert.Empty(t, due, "первый повтор ожидает экспоненциальную паузу")

	due, err = st.DueScheduledActions(context.Background(), now.Unix()+30, 10)
	require.NoError(t, err)
	require.Len(t, due, 1)
	assert.Equal(t, "rsvp_close", due[0].Kind)
	assert.Equal(t, int64(1), due[0].Attempts)

	fake.stopErr = nil
	now = time.Unix(now.Unix()+30, 0)
	service.RunDueActions(context.Background())

	stored, err = st.RSVPRound(context.Background(), round.ID)
	require.NoError(t, err)
	assert.Equal(t, "closed", stored.State)
	due, err = st.DueScheduledActions(context.Background(), now.Unix()+61, 10)
	require.NoError(t, err)
	assert.Empty(t, due)
	require.NotEmpty(t, fake.stopped)
}

func TestPollAnswersPersistChangeWithdrawAndIgnoreInvalid(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	now = now.Add(5 * time.Hour)
	service.RunDueActions(ctx)
	round, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	require.NotEmpty(t, round.PollID)

	first := pollAnswerUpdate(fake, 42, round.PollID, []int{0})
	service.HandleUpdate(ctx, first)
	mark, err := st.RSVPMark(ctx, round.ID, 42)
	require.NoError(t, err)
	assert.Equal(t, "yes", mark.State)

	change := pollAnswerUpdate(fake, 42, round.PollID, []int{1})
	service.HandleUpdate(ctx, change)
	mark, err = st.RSVPMark(ctx, round.ID, 42)
	require.NoError(t, err)
	assert.Equal(t, "no", mark.State)

	withdraw := pollAnswerUpdate(fake, 42, round.PollID, []int{})
	service.HandleUpdate(ctx, withdraw)
	mark, err = st.RSVPMark(ctx, round.ID, 42)
	require.NoError(t, err)
	assert.Equal(t, "withdrawn", mark.State)

	history, err := st.AttendanceHistoryList(ctx, round.ID)
	require.NoError(t, err)
	require.Len(t, history, 3)
	assert.Equal(t, "vote", history[0].Action)
	assert.Equal(t, "change", history[1].Action)
	assert.Equal(t, "withdraw", history[2].Action)

	// Повторная доставка того же update не добавляет историю.
	service.HandleUpdate(ctx, first)
	history, err = st.AttendanceHistoryList(ctx, round.ID)
	require.NoError(t, err)
	assert.Len(t, history, 3)

	// Голос от имени чата и неизвестный poll безопасно игнорируются.
	fake.nextUpdate++
	service.HandleUpdate(ctx, &models.Update{
		ID: fake.nextUpdate,
		PollAnswer: &models.PollAnswer{
			PollID:    round.PollID,
			VoterChat: &models.Chat{ID: -100},
		},
	})
	fake.nextUpdate++
	service.HandleUpdate(ctx, &models.Update{
		ID: fake.nextUpdate,
		PollAnswer: &models.PollAnswer{
			PollID:    "unknown",
			User:      &models.User{ID: 42, FirstName: "Анна"},
			OptionIDs: []int{0},
		},
	})
	history, err = st.AttendanceHistoryList(ctx, round.ID)
	require.NoError(t, err)
	assert.Len(t, history, 3)

	// После дедлайна голос не меняет отметку.
	now = time.Unix(round.DeadlineAt, 0)
	late := pollAnswerUpdate(fake, 42, round.PollID, []int{0})
	service.HandleUpdate(ctx, late)
	mark, err = st.RSVPMark(ctx, round.ID, 42)
	require.NoError(t, err)
	assert.Equal(t, "withdrawn", mark.State)
}

func TestAdminCannotRemoveBeforeMeeting(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	now = now.Add(5 * time.Hour)
	service.RunDueActions(ctx)
	round, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	vote := pollAnswerUpdate(fake, 42, round.PollID, []int{0})
	service.HandleUpdate(ctx, vote)

	fake.callback(service, 100, fmt.Sprintf("rsvp:rmyes:%d:42", round.ID))
	assert.Contains(t, fake.lastText().text, "только после начала встречи")
	mark, err := st.RSVPMark(ctx, round.ID, 42)
	require.NoError(t, err)
	assert.Equal(t, "yes", mark.State)
}

func TestAdminCanRemoveOnlyYesAfterMeetingAndLateUpdateDoesNotRestore(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	now = now.Add(5 * time.Hour)
	service.RunDueActions(ctx)
	round, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)

	yes := pollAnswerUpdate(fake, 42, round.PollID, []int{0})
	service.HandleUpdate(ctx, yes)
	no := pollAnswerUpdate(fake, 43, round.PollID, []int{1})
	service.HandleUpdate(ctx, no)

	// Коррекция доступна только после начала встречи.
	now = time.Unix(round.DeadlineAt, 0)
	service.RunDueActions(ctx)
	stored, err := st.RSVPRound(ctx, round.ID)
	require.NoError(t, err)
	require.Equal(t, "closed", stored.State)
	now = time.Unix(meeting.StartsAt+3600, 0)

	fake.callback(service, 100, fmt.Sprintf("rsvp:list:%d", meeting.ID))
	require.Contains(t, fake.lastText().text, "Отметки «Буду»")

	fake.callback(service, 999, fmt.Sprintf("rsvp:rmyes:%d:42", round.ID))
	mark, err := st.RSVPMark(ctx, round.ID, 42)
	require.NoError(t, err)
	assert.Equal(t, "yes", mark.State)

	fake.callback(service, 100, fmt.Sprintf("rsvp:rmyes:%d:42", round.ID))
	mark, err = st.RSVPMark(ctx, round.ID, 42)
	require.NoError(t, err)
	assert.Equal(t, "removed_by_admin", mark.State)

	again := pollAnswerUpdate(fake, 42, round.PollID, []int{0})
	service.HandleUpdate(ctx, again)
	mark, err = st.RSVPMark(ctx, round.ID, 42)
	require.NoError(t, err)
	assert.Equal(t, "removed_by_admin", mark.State)

	// Нельзя снять отметку «Не буду».
	fake.callback(service, 100, fmt.Sprintf("rsvp:rmyes:%d:43", round.ID))
	assert.Contains(t, fake.lastText().text, "только актуальную отметку")
	mark, err = st.RSVPMark(ctx, round.ID, 43)
	require.NoError(t, err)
	assert.Equal(t, "no", mark.State)
}

func TestAdminRemovesAttendanceAfterMeetingFromSurveyMenu(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	now = now.Add(5 * time.Hour)
	service.RunDueActions(ctx)
	round, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)

	vote := pollAnswerUpdate(fake, 42, round.PollID, []int{0})
	service.HandleUpdate(ctx, vote)

	// Закрываем раунд по дедлайну и переходим к моменту после встречи.
	now = time.Unix(round.DeadlineAt, 0)
	service.RunDueActions(ctx)
	stored, err := st.RSVPRound(ctx, round.ID)
	require.NoError(t, err)
	require.Equal(t, "closed", stored.State)
	now = time.Unix(meeting.StartsAt+3600, 0)

	fake.send(service, 100, "Опросы")
	last := fake.lastText()
	require.NotNil(t, last.markup.Inline)
	var callbacks []string
	for _, row := range last.markup.Inline.Rows {
		for _, button := range row {
			callbacks = append(callbacks, button.Data)
		}
	}
	assert.Contains(t, callbacks, fmt.Sprintf("rsvp:list:%d", meeting.ID))

	fake.callback(service, 100, fmt.Sprintf("rsvp:rmyes:%d:42", round.ID))
	mark, err := st.RSVPMark(ctx, round.ID, 42)
	require.NoError(t, err)
	assert.Equal(t, "removed_by_admin", mark.State)
	assert.Contains(t, fake.lastText().text, "Актуальных отметок «Буду» нет")
}

func TestLaunchSurveySendsDirectLinkAndViewsResponses(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	past := seedPastMeeting(t, st, now.Add(-24*time.Hour), []string{"Тема A", "Тема B"})
	seedAttendees(t, st, past, now.Unix(), 42)
	require.NoError(t, st.UpdateMeeting(ctx, past.ID, map[string]any{"title": "Клуб <А>"}, store.AuditEntry{Action: "meeting.title_changed"}))
	fake.callback(service, 100, fmt.Sprintf("srv:launch:%d", past.ID))

	require.Len(t, fake.urlTexts, 1)
	assert.Contains(t, fake.urlTexts[0].text, "в последней встрече Клуб <А>!")
	assert.Equal(t, int64(-100), fake.urlTexts[0].chatID)
	assert.Equal(t, "Открыть анкету", fake.urlTexts[0].button)
	assert.Contains(t, fake.urlTexts[0].url, "https://t.me/misk_bot?startapp=survey_")
	assert.Contains(t, fake.urlTexts[0].url, fmt.Sprintf("survey_%d", 1))

	survey, err := st.OpenSurvey(ctx)
	require.NoError(t, err)
	assert.Equal(t, past.ID, survey.MeetingID)
	assert.NotZero(t, survey.TGMessageID)
	require.Len(t, fake.pinned, 1)
	assert.Equal(t, deletedMessage{chatID: -100, messageID: survey.TGMessageID}, fake.pinned[0])
	questions, err := st.SurveyQuestions(ctx, survey.ID)
	require.NoError(t, err)
	require.Len(t, questions, 3)
	options, err := st.SurveyOptions(ctx, questions[0].ID)
	require.NoError(t, err)
	require.Len(t, options, 2)
	assert.Equal(t, "Тема A", options[0].Text)

	// Снимок темы не меняется вслед за правкой списка тем встречи.
	require.NoError(t, st.DeleteTopic(ctx, options[0].TopicID.Int64, store.AuditEntry{Action: "meeting.topic_removed"}))
	options, err = st.SurveyOptions(ctx, questions[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "Тема A", options[0].Text)

	// Повторный запуск для той же открытой анкеты отклоняется.
	fake.callback(service, 100, fmt.Sprintf("srv:launch:%d", past.ID))
	assert.Contains(t, fake.lastText().text, "уже открыта")
	assert.Len(t, fake.urlTexts, 1)
	assert.Len(t, fake.pinned, 1)

	// Новая анкета закрывает предыдущую.
	another := seedPastMeeting(t, st, now.Add(-48*time.Hour), []string{"Тема C"})
	seedAttendees(t, st, another, now.Unix(), 42, 44)
	fake.callback(service, 100, fmt.Sprintf("srv:launch:%d", another.ID))
	require.Len(t, fake.urlTexts, 2)
	// Без названия встречи текст остаётся связным.
	assert.Contains(t, fake.urlTexts[1].text, "в последней встрече!")
	closed, err := st.Survey(ctx, survey.ID)
	require.NoError(t, err)
	assert.Equal(t, "closed", closed.State)
	open, err := st.OpenSurvey(ctx)
	require.NoError(t, err)
	assert.Equal(t, another.ID, open.MeetingID)

	// Ответ и просмотр в приватном интерфейсе.
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 42, FirstName: "Анна", Username: "anna"}))
	questions, err = st.SurveyQuestions(ctx, open.ID)
	require.NoError(t, err)
	options, err = st.SurveyOptions(ctx, questions[0].ID)
	require.NoError(t, err)
	response, err := st.SaveSurveyResponse(ctx, store.SurveyResponse{
		SurveyID: open.ID, UserTGID: 42,
		Rating: sql.NullInt64{Int64: 8, Valid: true}, Comment: "Очень понравилось",
	}, []int64{options[0].ID}, now.Unix(), store.AuditEntry{})
	require.NoError(t, err)

	fake.callback(service, 100, fmt.Sprintf("srv:resp:%d:0", open.ID))
	last := fake.lastText()
	require.NotNil(t, last.markup.Inline)
	var labels []string
	for _, row := range last.markup.Inline.Rows {
		for _, button := range row {
			labels = append(labels, button.Text)
		}
	}
	assert.Contains(t, labels, "Анна — "+texts.Date(now))
	fake.callback(service, 100, fmt.Sprintf("srv:ans:%d", response.ID))
	assert.Contains(t, fake.lastText().text, "Очень понравилось")
	assert.Contains(t, fake.lastText().text, "8")

	// Длинный комментарий делится на сообщения в пределах лимита Bot API.
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 44, FirstName: "Длинный"}))
	longResponse, err := st.SaveSurveyResponse(ctx, store.SurveyResponse{
		SurveyID: open.ID, UserTGID: 44,
		Rating: sql.NullInt64{Int64: 9, Valid: true}, Comment: strings.Repeat("длинный комментарий ", 300),
	}, []int64{options[0].ID}, now.Unix(), store.AuditEntry{})
	require.NoError(t, err)
	before := len(fake.texts)
	fake.callback(service, 100, fmt.Sprintf("srv:ans:%d", longResponse.ID))
	chunks := fake.texts[before:]
	require.Greater(t, len(chunks), 1)
	var combined strings.Builder
	for _, chunk := range chunks {
		assert.LessOrEqual(t, len(utf16.Encode([]rune(chunk.text))), 4096)
		combined.WriteString(chunk.text)
	}
	assert.Contains(t, combined.String(), "длинный комментарий")
}

func TestLaunchSurveyLinkFailureClosesSurveyAndAudits(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)
	fake.urlErr = errors.New("chat unavailable")
	past := seedPastMeeting(t, st, now.Add(-24*time.Hour), []string{"Тема"})
	seedAttendees(t, st, past, now.Unix(), 42)

	fake.callback(service, 100, fmt.Sprintf("srv:launch:%d", past.ID))
	assert.Empty(t, fake.urlTexts)
	assert.Contains(t, fake.lastText().text, "Не удалось отправить")

	_, err := st.OpenSurvey(ctx)
	assert.True(t, store.ErrNoRows(err))

	audits, err := st.AuditEntries(ctx, 10)
	require.NoError(t, err)
	var closed, failed bool
	for _, entry := range audits {
		switch entry.Action {
		case "survey.closed":
			closed = true
		case "survey.link_failed":
			failed = true
		}
	}
	assert.True(t, closed)
	assert.True(t, failed)
}

func TestSurveyCardShowsResultsToAdminBeforeThreshold(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)
	past := seedPastMeeting(t, st, now.Add(-24*time.Hour), []string{"Тема A", "Тема B"})
	seedAttendees(t, st, past, now.Unix(), 42, 43, 44, 45, 46, 47)
	fake.callback(service, 100, fmt.Sprintf("srv:launch:%d", past.ID))
	survey, err := st.OpenSurvey(ctx)
	require.NoError(t, err)

	// Без ответов карточка остаётся короткой.
	fake.callback(service, 100, fmt.Sprintf("srv:open:%d", survey.ID))
	assert.Contains(t, fake.lastText().text, "Ответов: 0")
	assert.NotContains(t, fake.lastText().text, "Средняя оценка")

	options, err := st.SurveyOptionsForSurvey(ctx, survey.ID)
	require.NoError(t, err)
	require.Len(t, options, 2)
	answer := func(userID, rating int64, comment string, ids ...int64) {
		_, err := st.SaveSurveyResponse(ctx, store.SurveyResponse{
			SurveyID: survey.ID, UserTGID: userID,
			Rating: sql.NullInt64{Int64: rating, Valid: true}, Comment: comment,
		}, ids, now.Unix(), store.AuditEntry{})
		require.NoError(t, err)
	}
	answer(42, 8, "Очень <понравилось>", options[1].ID)
	answer(43, 7, "  ", options[0].ID, options[1].ID)

	fake.callback(service, 100, fmt.Sprintf("srv:open:%d", survey.ID))
	last := fake.lastText()
	assert.Contains(t, last.text, "Отметок «Буду»: 6")
	assert.Contains(t, last.text, "Средняя оценка: 7.5 из 10")
	assert.Contains(t, last.text, "2 — Тема B\n1 — Тема A")
	assert.True(t, strings.HasSuffix(last.text, "Комментарии:\nУчастник: Очень <понравилось>"), last.text)
	require.NotNil(t, last.markup.Inline)

	// Не администратору итоги недоступны.
	fake.callback(service, 999, fmt.Sprintf("srv:open:%d", survey.ID))
	assert.NotContains(t, fake.lastText().text, "Средняя оценка")
}

func TestLaunchSurveyPinFailureKeepsSurveyOpen(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)
	require.NoError(t, st.SetSetting(ctx, "errors.notification_recipients", "[100]"))
	fake.pinErr = errors.New("not enough rights")
	past := seedPastMeeting(t, st, now.Add(-24*time.Hour), []string{"Тема"})
	seedAttendees(t, st, past, now.Unix(), 42)

	fake.callback(service, 100, fmt.Sprintf("srv:launch:%d", past.ID))
	assert.Len(t, fake.urlTexts, 1)
	assert.Empty(t, fake.pinned)
	survey, err := st.OpenSurvey(ctx)
	require.NoError(t, err)
	assert.Equal(t, past.ID, survey.MeetingID)

	var notified bool
	for _, message := range fake.texts {
		if message.chatID == 100 && strings.Contains(message.text, "survey.pin_message") {
			notified = true
		}
	}
	assert.True(t, notified)
}

func TestLaunchSurveyRequiresTopicsAndAdmin(t *testing.T) {
	st, fake, service := newService(t)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	past := seedPastMeeting(t, st, now.Add(-24*time.Hour), nil)
	fake.callback(service, 100, fmt.Sprintf("srv:launch:%d", past.ID))
	assert.Contains(t, fake.lastText().text, "нет тем")
	assert.Empty(t, fake.urlTexts)

	pastWithTopics := seedPastMeeting(t, st, now.Add(-25*time.Hour), []string{"Тема"})
	fake.callback(service, 999, fmt.Sprintf("srv:launch:%d", pastWithTopics.ID))
	assert.Contains(t, fake.lastText().text, "администраторов")
	assert.Empty(t, fake.urlTexts)

	// Без отметок «Буду» отвечать некому.
	fake.callback(service, 100, fmt.Sprintf("srv:launch:%d", pastWithTopics.ID))
	assert.Contains(t, fake.lastText().text, "нет отметок «Буду»")
	assert.Empty(t, fake.urlTexts)
	_, err := st.OpenSurvey(context.Background())
	assert.True(t, store.ErrNoRows(err))
}

func runSchedulerUntil(t *testing.T, service *botpkg.Service, check func() bool) {
	t.Helper()
	service.RunSchedulerOnce(context.Background())
	require.True(t, check())
}

func TestSchedulerBackfillsRoundForExistingMeetingOnce(t *testing.T) {
	st, _, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := seedPastMeeting(t, st, now.Add(48*time.Hour), []string{"Тема"})
	_, err := st.LatestRSVPRound(ctx, meeting.ID)
	assert.True(t, store.ErrNoRows(err))

	service.RunSchedulerOnce(ctx)

	round, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	assert.Equal(t, "scheduled", round.State)

	rounds, err := st.DueScheduledActions(ctx, round.PublishAt, 10)
	require.NoError(t, err)
	assert.Len(t, rounds, 1)
	assert.Equal(t, "rsvp_publish", rounds[0].Kind)
}

func TestSchedulerReconcilesRescheduledRoundAfterFailure(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	oldRound, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	require.Equal(t, "scheduled", oldRound.State)

	// Имитируем сбой между UpdateMeeting и пересчётом RSVP.
	newStart := now.Add(48 * time.Hour)
	require.NoError(t, st.UpdateMeeting(ctx, meeting.ID, map[string]any{
		"starts_at":  newStart.Unix(),
		"local_date": newStart.Format("2006-01-02"),
		"local_time": newStart.Format("15:04"),
	}, store.AuditEntry{Action: "meeting.datetime_changed"}))

	runSchedulerUntil(t, service, func() bool {
		latest, err := st.LatestRSVPRound(ctx, meeting.ID)
		return err == nil && latest.ID != oldRound.ID && latest.StartsAt == newStart.Unix()
	})

	stopped, err := st.RSVPRound(ctx, oldRound.ID)
	require.NoError(t, err)
	assert.Equal(t, "stopped", stopped.State)
	assert.Equal(t, "rescheduled", stopped.EndReason)

	latest, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	assert.NotEqual(t, oldRound.ID, latest.ID)
	assert.Equal(t, "scheduled", latest.State)
	assert.Equal(t, newStart.Unix(), latest.StartsAt)

	due, err := st.DueScheduledActions(ctx, now.Unix()+int64((36*time.Hour).Seconds()), 10)
	require.NoError(t, err)
	for _, action := range due {
		assert.NotEqual(t, oldRound.ID, action.RoundID.Int64)
	}
}

func TestSchedulerReconcilesCancelledMeetingAfterFailure(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	round, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)

	// Имитируем сбой между сменой статуса встречи и остановкой раунда.
	require.NoError(t, st.UpdateMeeting(ctx, meeting.ID, map[string]any{"status": "cancelled"}, store.AuditEntry{Action: "meeting.cancelled"}))

	runSchedulerUntil(t, service, func() bool {
		stored, err := st.RSVPRound(ctx, round.ID)
		return err == nil && stored.State == "stopped"
	})

	stored, err := st.RSVPRound(ctx, round.ID)
	require.NoError(t, err)
	assert.Equal(t, "cancelled", stored.EndReason)

	due, err := st.DueScheduledActions(ctx, now.Unix()+24*60*60, 10)
	require.NoError(t, err)
	assert.Empty(t, due)
}

func TestCancelledMeetingRetriesPollStop(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	now = now.Add(5 * time.Hour)
	service.RunDueActions(ctx)
	round, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	require.Equal(t, "open", round.State)

	fake.stopErr = errors.New("stop failed")
	require.NoError(t, st.UpdateMeeting(ctx, meeting.ID, map[string]any{"status": "cancelled"}, store.AuditEntry{Action: "meeting.cancelled"}))
	runSchedulerUntil(t, service, func() bool {
		stored, err := st.RSVPRound(ctx, round.ID)
		return err == nil && stored.State == "stopped"
	})

	fake.stopErr = nil
	now = now.Add(61 * time.Second)
	service.RunDueActions(ctx)
	assert.NotEmpty(t, fake.stopped)

	due, err := st.DueScheduledActions(ctx, now.Unix()+61, 10)
	require.NoError(t, err)
	assert.Empty(t, due)
}

func TestSchedulerWaitsForOldPollCloseBeforeRescheduling(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	now = now.Add(5 * time.Hour)
	service.RunDueActions(ctx)
	oldRound, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	require.Equal(t, "open", oldRound.State)

	fake.stopErr = errors.New("stop failed")
	newStart := now.Add(48 * time.Hour)
	require.NoError(t, st.UpdateMeeting(ctx, meeting.ID, map[string]any{
		"starts_at":  newStart.Unix(),
		"local_date": newStart.Format("2006-01-02"),
		"local_time": newStart.Format("15:04"),
	}, store.AuditEntry{Action: "meeting.datetime_changed"}))

	runSchedulerUntil(t, service, func() bool {
		stored, err := st.RSVPRound(ctx, oldRound.ID)
		return err == nil && stored.State == "stopped"
	})

	// Голос в старом опросе после остановки раунда не меняет отметку.
	service.HandleUpdate(ctx, pollAnswerUpdate(fake, 42, oldRound.PollID, []int{0}))
	_, err = st.RSVPMark(ctx, oldRound.ID, 42)
	assert.True(t, store.ErrNoRows(err))
	history, err := st.AttendanceHistoryList(ctx, oldRound.ID)
	require.NoError(t, err)
	assert.Empty(t, history)

	// Пока старый Telegram-опрос не закрыт, новый раунд не создаётся.
	latest, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	assert.Equal(t, oldRound.ID, latest.ID)
	assert.Equal(t, "stopped", latest.State)

	due, err := st.DueScheduledActions(ctx, now.Unix()+30, 10)
	require.NoError(t, err)
	require.Len(t, due, 1)
	assert.Equal(t, "rsvp_close", due[0].Kind)
	assert.Equal(t, oldRound.ID, due[0].RoundID.Int64)

	// После подтверждённого закрытия создаётся ровно один раунд новой даты.
	fake.stopErr = nil
	now = now.Add(31 * time.Second)
	service.RunDueActions(ctx)

	active, err := st.ActiveRSVPRounds(ctx)
	require.NoError(t, err)
	require.Len(t, active, 1)
	assert.NotEqual(t, oldRound.ID, active[0].ID)
	assert.Equal(t, "scheduled", active[0].State)
	assert.Equal(t, newStart.Unix(), active[0].StartsAt)
	require.Len(t, fake.stopped, 1)

	// Повторный запуск не создаёт дубликат.
	service.RunDueActions(ctx)
	active, err = st.ActiveRSVPRounds(ctx)
	require.NoError(t, err)
	assert.Len(t, active, 1)
}

func TestClosePollAlreadyClosedIsIdempotentSuccess(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(36*time.Hour))
	service.RunDueActions(ctx)
	round, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	require.Equal(t, "open", round.State)

	fake.stopErr = errors.New("Bad Request: poll has already been closed")
	now = time.Unix(round.DeadlineAt, 0)
	service.RunDueActions(ctx)

	stored, err := st.RSVPRound(ctx, round.ID)
	require.NoError(t, err)
	assert.Equal(t, "closed", stored.State)

	due, err := st.DueScheduledActions(ctx, now.Unix()+24*60*60, 10)
	require.NoError(t, err)
	assert.Empty(t, due)

	errorsList, err := st.ErrorEntries(ctx, 10)
	require.NoError(t, err)
	assert.NotContains(t, errorOperations(errorsList), "rsvp.close_poll")
}

// База тестовой среды — снимок прода: её раунды ссылаются на чат прода.
func TestClosePollFromForeignChat(t *testing.T) {
	const testChatID = -300
	tests := []struct {
		name       string
		env        string
		cancel     bool
		wantState  string
		wantFailed bool
	}{
		{name: "test closes locally by deadline", env: "test", wantState: "closed"},
		{name: "test closes locally after cancellation", env: "test", cancel: true, wantState: "stopped"},
		{name: "production keeps retrying", env: "production", wantState: "open", wantFailed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st, fake, prod := newService(t)
			ctx := context.Background()
			now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
			setClock(prod, &now)

			meeting := createMeetingAt(t, st, fake, prod, now.Add(36*time.Hour))
			prod.RunDueActions(ctx)
			round, err := st.LatestRSVPRound(ctx, meeting.ID)
			require.NoError(t, err)
			require.Equal(t, "open", round.State)
			require.Equal(t, int64(-100), round.ChatID)

			service := botpkg.New(botpkg.Options{
				Store:         st,
				Texts:         texts.New(st),
				Telegram:      fake,
				ClubChatID:    testChatID,
				ClubChannelID: -400,
				Env:           tt.env,
				BotUsername:   "misk_bot",
				Now:           func() time.Time { return testNow() },
			})
			fake.stopErr = &telegram.GuardError{ChatID: round.ChatID, Operation: "stop_poll"}
			if tt.cancel {
				_, err := st.StopActiveRounds(ctx, meeting.ID, "cancelled", now.Unix(), store.AuditEntry{})
				require.NoError(t, err)
			} else {
				now = time.Unix(round.DeadlineAt, 0)
			}
			service.RunDueActions(ctx)

			stored, err := st.RSVPRound(ctx, round.ID)
			require.NoError(t, err)
			assert.Equal(t, tt.wantState, stored.State)

			var closing int
			due, err := st.DueScheduledActions(ctx, now.Unix()+24*60*60, 10)
			require.NoError(t, err)
			for _, action := range due {
				if action.RoundID.Int64 == round.ID {
					closing++
				}
			}
			errorsList, err := st.ErrorEntries(ctx, 10)
			require.NoError(t, err)
			if tt.wantFailed {
				assert.Equal(t, 1, closing)
				assert.Contains(t, errorOperations(errorsList), "rsvp.close_poll")
				return
			}
			assert.Zero(t, closing, "закрытие не остаётся в очереди")
			assert.Empty(t, errorsList)
		})
	}
}

func TestPublicationTransactionFailureDoesNotRepublish(t *testing.T) {
	st, fake, service, path := newServiceWithPath(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	raw, err := sql.Open("sqlite", "file:"+path+"?_busy_timeout=5000&_foreign_keys=1")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, raw.Close()) })
	_, err = raw.Exec(`CREATE TRIGGER fail_publication_audit BEFORE INSERT ON audit_entry
		WHEN NEW.action = 'rsvp.poll_published'
		BEGIN SELECT RAISE(ABORT, 'audit failure'); END;`)
	require.NoError(t, err)

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	now = now.Add(5 * time.Hour)
	service.RunDueActions(ctx)

	assert.Equal(t, 1, fake.pollCalls, "Telegram опубликовал опрос один раз")
	round, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	assert.Equal(t, "scheduled", round.State)
	assert.Empty(t, round.PollID)

	errorsList, err := st.ErrorEntries(ctx, 10)
	require.NoError(t, err)
	assert.Contains(t, errorOperations(errorsList), "rsvp.save_poll_ids")
	for _, entry := range errorsList {
		if entry.Operation != "rsvp.save_poll_ids" {
			continue
		}
		var details map[string]any
		require.NoError(t, json.Unmarshal([]byte(entry.Context), &details))
		assert.Equal(t, float64(-100), details["chat_id"])
		assert.NotEmpty(t, details["poll_id"])
		assert.NotZero(t, details["message_id"])
	}

	// Неопределённая локальная фиксация не приводит к повторной публикации.
	service.RunDueActions(ctx)
	assert.Equal(t, 1, fake.pollCalls)
}

func TestCloseRoundLocalFailureRequeuesCloseAction(t *testing.T) {
	st, fake, service, path := newServiceWithPath(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(36*time.Hour))
	service.RunDueActions(ctx)
	round, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	require.Equal(t, "open", round.State)

	raw, err := sql.Open("sqlite", "file:"+path+"?_busy_timeout=5000&_foreign_keys=1")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, raw.Close()) })
	_, err = raw.Exec(`CREATE TRIGGER fail_close_round BEFORE UPDATE ON rsvp_round
		WHEN NEW.state = 'closed'
		BEGIN SELECT RAISE(ABORT, 'close failure'); END;`)
	require.NoError(t, err)

	now = time.Unix(round.DeadlineAt, 0)
	service.RunDueActions(ctx)

	stored, err := st.RSVPRound(ctx, round.ID)
	require.NoError(t, err)
	assert.Equal(t, "open", stored.State, "локальный сбой не маскирует незавершённое закрытие")
	assert.NotEmpty(t, fake.stopped)

	due, err := st.DueScheduledActions(ctx, now.Unix()+29, 10)
	require.NoError(t, err)
	assert.Empty(t, due)
	due, err = st.DueScheduledActions(ctx, now.Unix()+30, 10)
	require.NoError(t, err)
	require.Len(t, due, 1)
	assert.Equal(t, "rsvp_close", due[0].Kind)

	errorsList, err := st.ErrorEntries(ctx, 10)
	require.NoError(t, err)
	assert.Contains(t, errorOperations(errorsList), "rsvp.close_round")

	_, err = raw.Exec(`DROP TRIGGER fail_close_round`)
	require.NoError(t, err)

	now = now.Add(31 * time.Second)
	service.RunDueActions(ctx)
	stored, err = st.RSVPRound(ctx, round.ID)
	require.NoError(t, err)
	assert.Equal(t, "closed", stored.State)
	due, err = st.DueScheduledActions(ctx, now.Unix()+24*60*60, 10)
	require.NoError(t, err)
	assert.Empty(t, due)
}

func TestCloseCompletionFailureKeepsNewRoundBlockedUntilRetry(t *testing.T) {
	st, fake, service, path := newServiceWithPath(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	now = now.Add(5 * time.Hour)
	service.RunDueActions(ctx)
	oldRound, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	require.Equal(t, "open", oldRound.State)

	raw, err := sql.Open("sqlite", "file:"+path+"?_busy_timeout=5000&_foreign_keys=1")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, raw.Close()) })
	_, err = raw.Exec(`CREATE TRIGGER fail_close_completion BEFORE UPDATE ON scheduled_action
		WHEN NEW.state = 'done'
		BEGIN SELECT RAISE(ABORT, 'finish failure'); END;`)
	require.NoError(t, err)

	newStart := now.Add(48 * time.Hour)
	require.NoError(t, st.UpdateMeeting(ctx, meeting.ID, map[string]any{
		"starts_at":  newStart.Unix(),
		"local_date": newStart.Format("2006-01-02"),
		"local_time": newStart.Format("15:04"),
	}, store.AuditEntry{Action: "meeting.datetime_changed"}))

	// Точка синхронизации — запись об ошибке завершения действия, а не
	// состояние раунда: раунд переходит в stopped раньше, чем планировщик
	// обрабатывает действие закрытия, и ожидание состояния гоняется с
	// RunScheduler (флейк в CI).
	runSchedulerUntil(t, service, func() bool {
		entries, err := st.ErrorEntries(ctx, 10)
		return err == nil && errorOperations(entries)["rsvp.finish_close_action"]
	})

	stored, err := st.RSVPRound(ctx, oldRound.ID)
	require.NoError(t, err)
	require.Equal(t, "stopped", stored.State, "StopPoll прошёл")

	// StopPoll прошёл, но завершение действия не сохранилось: новый раунд
	// остаётся заблокированным до успешного повтора, а действие — в очереди.
	latest, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	assert.Equal(t, oldRound.ID, latest.ID)

	errorsList, err := st.ErrorEntries(ctx, 10)
	require.NoError(t, err)
	assert.Contains(t, errorOperations(errorsList), "rsvp.finish_close_action")

	_, err = raw.Exec(`DROP TRIGGER fail_close_completion`)
	require.NoError(t, err)

	now = now.Add(31 * time.Second)
	service.RunDueActions(ctx)

	active, err := st.ActiveRSVPRounds(ctx)
	require.NoError(t, err)
	require.Len(t, active, 1)
	assert.NotEqual(t, oldRound.ID, active[0].ID)
	assert.Equal(t, "scheduled", active[0].State)
	assert.Equal(t, newStart.Unix(), active[0].StartsAt)
}

func TestRecalcStopsOldRoundAndCreatesNew(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	meeting := createMeetingAt(t, st, fake, service, now.Add(40*time.Hour))
	oldRound, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)

	fake.send(service, 100, "Ближайшая встреча")
	fake.callback(service, 100, fmt.Sprintf("mtg:dt:%d", meeting.ID))
	fake.send(service, 100, now.Add(48*time.Hour).Format("02.01.2006 15:04"))
	now = now.Add(time.Hour)
	service.RunDueActions(ctx)

	stopped, err := st.RSVPRound(ctx, oldRound.ID)
	require.NoError(t, err)
	assert.Equal(t, "stopped", stopped.State)
	assert.Equal(t, "rescheduled", stopped.EndReason)
	assert.Empty(t, fake.polls)

	updated, err := st.Meeting(ctx, meeting.ID)
	require.NoError(t, err)
	newRound, err := st.LatestRSVPRound(ctx, meeting.ID)
	require.NoError(t, err)
	assert.NotEqual(t, oldRound.ID, newRound.ID)
	assert.Equal(t, "scheduled", newRound.State)
	assert.Equal(t, updated.StartsAt-36*60*60, newRound.PublishAt)
}
