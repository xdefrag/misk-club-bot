package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"misk-club-bot/internal/store"
)

func newTestSurvey(t *testing.T, st *store.Store, meetingID int64, now int64, topics []string) (store.FeedbackSurvey, []int64) {
	t.Helper()
	questions := []store.SurveyQuestion{
		{Position: 1, Type: "topics", Text: "Темы", Required: 1},
		{Position: 2, Type: "rating", Text: "Оценка", MinRating: sql.NullInt64{Int64: 1, Valid: true}, MaxRating: sql.NullInt64{Int64: 10, Valid: true}, Required: 1},
		{Position: 3, Type: "comment", Text: "Комментарий", Required: 0},
	}
	options := make([][]store.SurveyOption, len(questions))
	for i, topic := range topics {
		options[0] = append(options[0], store.SurveyOption{Position: int64(i + 1), Text: topic})
	}
	survey, err := st.CreateSurvey(context.Background(), store.FeedbackSurvey{
		MeetingID: meetingID,
		CreatedBy: 100,
	}, questions, options, now, store.AuditEntry{Action: "survey.created"})
	require.NoError(t, err)
	ids := make([]int64, 0, len(options[0]))
	for _, option := range options[0] {
		ids = append(ids, option.ID)
	}
	return survey, ids
}

// markAttended ставит пользователям отметку «Буду» в новом раунде встречи.
func markAttended(t *testing.T, st *store.Store, meetingID, now int64, users ...int64) store.RSVPRound {
	t.Helper()
	ctx := context.Background()
	round := newTestRound(t, st, meetingID, now-7200, now+7200)
	require.NoError(t, st.MarkRoundOpen(ctx, round.ID, fmt.Sprintf("poll-attended-%d", round.ID), -100, 9, now))
	for _, id := range users {
		_, err := st.ApplyPollAnswer(ctx, round.ID, id, "yes", "Участник", 0, now, store.AuditEntry{})
		require.NoError(t, err)
	}
	return round
}

func TestSurveyResponseRequiresAttendance(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	now := time.Now().Unix()
	m := newTestMeeting(t, st, time.Now().Add(-24*time.Hour))
	survey, options := newTestSurvey(t, st, m.ID, now, []string{"Тема"})
	for id := int64(42); id <= 46; id++ {
		require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: id, FirstName: "Участник"}))
	}
	submit := func(userID int64) error {
		_, err := st.SaveSurveyResponse(ctx, store.SurveyResponse{
			SurveyID: survey.ID, UserTGID: userID,
			Rating: sql.NullInt64{Int64: 7, Valid: true},
		}, []int64{options[0]}, now+1, store.AuditEntry{})
		return err
	}

	// Без раунда ответить не может никто.
	require.ErrorIs(t, submit(42), store.ErrSurveyAttendanceRequired)

	round := markAttended(t, st, m.ID, now, 42, 44, 45)
	_, err := st.ApplyPollAnswer(ctx, round.ID, 43, "no", "Участник", 0, now, store.AuditEntry{})
	require.NoError(t, err)
	_, err = st.ApplyPollAnswer(ctx, round.ID, 44, "withdrawn", "Участник", 0, now, store.AuditEntry{})
	require.NoError(t, err)
	_, err = st.AdminRemoveMark(ctx, round.ID, 45, now, store.AuditEntry{ActorTGID: 100})
	require.NoError(t, err)

	for _, id := range []int64{43, 44, 45, 46} {
		assert.ErrorIs(t, submit(id), store.ErrSurveyAttendanceRequired, "user %d", id)
	}
	_, err = st.CloseRound(ctx, round.ID, "deadline", now, store.AuditEntry{Action: "rsvp.round_closed"})
	require.NoError(t, err)
	require.NoError(t, submit(42))

	// Снятие отметки после ответа не стирает его.
	_, err = st.AdminRemoveMark(ctx, round.ID, 42, now+2, store.AuditEntry{ActorTGID: 100})
	require.NoError(t, err)
	require.ErrorIs(t, submit(42), store.ErrSurveyAlreadyAnswered)
	count, err := st.CountSurveyResponses(ctx, survey.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
}

func TestSurveyClosesPreviousAndSnapshotsQuestions(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	now := time.Now().Unix()
	m := newTestMeeting(t, st, time.Now().Add(-24*time.Hour))

	first, firstOptions := newTestSurvey(t, st, m.ID, now, []string{"Первая тема", "Вторая тема"})
	second, _ := newTestSurvey(t, st, m.ID, now+1, []string{"Новая тема"})

	firstStored, err := st.Survey(ctx, first.ID)
	require.NoError(t, err)
	assert.Equal(t, "closed", firstStored.State)
	assert.True(t, firstStored.ClosedAt.Valid)
	assert.Equal(t, "superseded", firstStored.CloseReason)

	open, err := st.OpenSurvey(ctx)
	require.NoError(t, err)
	assert.Equal(t, second.ID, open.ID)

	questions, err := st.SurveyQuestions(ctx, first.ID)
	require.NoError(t, err)
	require.Len(t, questions, 3)
	options, err := st.SurveyOptions(ctx, questions[0].ID)
	require.NoError(t, err)
	require.Len(t, options, 2)
	assert.Equal(t, "Первая тема", options[0].Text)
	assert.Equal(t, firstOptions[0], options[0].ID)
}

func TestSaveSurveyResponseValidatesAndIsAtomic(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	now := time.Now().Unix()
	m := newTestMeeting(t, st, time.Now().Add(-24*time.Hour))
	first, firstOptions := newTestSurvey(t, st, m.ID, now, []string{"Тема A", "Тема B"})
	second, secondOptions := newTestSurvey(t, st, m.ID, now+1, []string{"Тема C", "Тема D"})
	require.Equal(t, "closed", mustSurvey(t, st, first.ID).State)

	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 42, FirstName: "Анна"}))
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 43, FirstName: "Борис"}))
	markAttended(t, st, m.ID, now, 42, 43)

	_, err := st.SaveSurveyResponse(ctx, store.SurveyResponse{
		SurveyID: second.ID, UserTGID: 43,
		Rating: sql.NullInt64{Int64: 8, Valid: true}, Comment: "x",
	}, []int64{firstOptions[0]}, now+2, store.AuditEntry{})
	assert.ErrorIs(t, err, store.ErrSurveyOptionsInvalid)

	_, err = st.SaveSurveyResponse(ctx, store.SurveyResponse{
		SurveyID: second.ID, UserTGID: 43,
		Rating: sql.NullInt64{Int64: 11, Valid: true},
	}, []int64{secondOptions[0]}, now+2, store.AuditEntry{})
	assert.ErrorIs(t, err, store.ErrSurveyRatingInvalid)

	response, err := st.SaveSurveyResponse(ctx, store.SurveyResponse{
		SurveyID: second.ID, UserTGID: 42,
		Rating: sql.NullInt64{Int64: 9, Valid: true}, Comment: "Свободный текст",
	}, []int64{secondOptions[0], secondOptions[1]}, now+3, store.AuditEntry{})
	require.NoError(t, err)
	assert.NotZero(t, response.ID)

	options, err := st.ResponseOptions(ctx, response.ID)
	require.NoError(t, err)
	assert.Len(t, options, 2)

	_, err = st.SaveSurveyResponse(ctx, store.SurveyResponse{
		SurveyID: second.ID, UserTGID: 42,
		Rating: sql.NullInt64{Int64: 5, Valid: true},
	}, []int64{secondOptions[0]}, now+4, store.AuditEntry{})
	assert.ErrorIs(t, err, store.ErrSurveyAlreadyAnswered)

	ok, err := st.CloseSurvey(ctx, second.ID, "manual", now+5, store.AuditEntry{})
	require.NoError(t, err)
	assert.True(t, ok)
	_, err = st.SaveSurveyResponse(ctx, store.SurveyResponse{
		SurveyID: second.ID, UserTGID: 43,
		Rating: sql.NullInt64{Int64: 5, Valid: true},
	}, []int64{secondOptions[0]}, now+6, store.AuditEntry{})
	assert.ErrorIs(t, err, store.ErrSurveyClosed)
}

func mustSurvey(t *testing.T, st *store.Store, id int64) store.FeedbackSurvey {
	t.Helper()
	survey, err := st.Survey(context.Background(), id)
	require.NoError(t, err)
	return survey
}

func TestSurveyResponseImmutabilityTriggers(t *testing.T) {
	st, path := openStore(t)
	ctx := context.Background()
	now := time.Now().Unix()
	m := newTestMeeting(t, st, time.Now().Add(-24*time.Hour))
	survey, options := newTestSurvey(t, st, m.ID, now, []string{"Тема"})
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 42, FirstName: "Анна"}))
	markAttended(t, st, m.ID, now, 42)
	response, err := st.SaveSurveyResponse(ctx, store.SurveyResponse{
		SurveyID: survey.ID, UserTGID: 42,
		Rating: sql.NullInt64{Int64: 7, Valid: true}, Comment: "текст",
	}, []int64{options[0]}, now+1, store.AuditEntry{})
	require.NoError(t, err)

	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	_, err = db.Exec(`UPDATE survey_response SET comment = 'изменено' WHERE id = ?`, response.ID)
	require.Error(t, err)
	_, err = db.Exec(`DELETE FROM survey_response WHERE id = ?`, response.ID)
	require.Error(t, err)
	_, err = db.Exec(`UPDATE response_option SET option_id = option_id WHERE response_id = ?`, response.ID)
	require.Error(t, err)
}

func TestSurveySummaryThresholdAndAggregates(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	now := time.Now().Unix()
	past := newTestMeeting(t, st, time.Now().Add(-24*time.Hour))
	round := newTestRound(t, st, past.ID, now-7200, now+7200)
	require.NoError(t, st.MarkRoundOpen(ctx, round.ID, "poll-summary", -100, 9, now))

	for _, id := range []int64{42, 43, 44} {
		require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: id, FirstName: "Участник"}))
		_, err := st.ApplyPollAnswer(ctx, round.ID, id, "yes", "Участник", 4000+id, now+1, store.AuditEntry{})
		require.NoError(t, err)
	}
	// «Не буду», отзыв и снятие администратором не считаются пришедшими.
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 45, FirstName: "Нет"}))
	_, err := st.ApplyPollAnswer(ctx, round.ID, 45, "no", "Нет", 4050, now+1, store.AuditEntry{})
	require.NoError(t, err)
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 46, FirstName: "Отозвал"}))
	_, err = st.ApplyPollAnswer(ctx, round.ID, 46, "yes", "Отозвал", 4051, now+1, store.AuditEntry{})
	require.NoError(t, err)
	_, err = st.ApplyPollAnswer(ctx, round.ID, 46, "withdrawn", "Отозвал", 4052, now+1, store.AuditEntry{})
	require.NoError(t, err)
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 47, FirstName: "Снят"}))
	_, err = st.ApplyPollAnswer(ctx, round.ID, 47, "yes", "Снят", 4053, now+1, store.AuditEntry{})
	require.NoError(t, err)
	_, err = st.AdminRemoveMark(ctx, round.ID, 47, now+1, store.AuditEntry{ActorTGID: 100, ActorName: "Админ"})
	require.NoError(t, err)
	survey, options := newTestSurvey(t, st, past.ID, now, []string{"Тема A", "Тема B"})

	// Пришедших трое, порог — двое ответивших.
	_, err = st.SaveSurveyResponse(ctx, store.SurveyResponse{
		SurveyID: survey.ID, UserTGID: 42,
		Rating: sql.NullInt64{Int64: 8, Valid: true},
	}, []int64{options[0]}, now+2, store.AuditEntry{})
	require.NoError(t, err)
	summary, err := st.SurveySummary(ctx, survey.ID)
	require.NoError(t, err)
	assert.False(t, summary.Available)
	assert.Empty(t, summary.Topics)
	assert.Zero(t, summary.RatingAverage)

	// Администратору итоги доступны и до порога.
	results, err := st.SurveyResults(ctx, survey.ID)
	require.NoError(t, err)
	assert.False(t, results.Available)
	require.Len(t, results.Topics, 2)
	assert.Equal(t, int64(1), results.Topics[0].Count)
	assert.InDelta(t, 8.0, results.RatingAverage, 0.001)

	_, err = st.SaveSurveyResponse(ctx, store.SurveyResponse{
		SurveyID: survey.ID, UserTGID: 43,
		Rating: sql.NullInt64{Int64: 6, Valid: true},
	}, []int64{options[0], options[1]}, now+3, store.AuditEntry{})
	require.NoError(t, err)
	summary, err = st.SurveySummary(ctx, survey.ID)
	require.NoError(t, err)
	assert.True(t, summary.Available)
	assert.Equal(t, int64(3), summary.Attendees)
	require.Len(t, summary.Topics, 2)
	assert.Equal(t, int64(2), summary.Topics[0].Count)
	assert.Equal(t, int64(1), summary.Topics[1].Count)
	assert.InDelta(t, 7.0, summary.RatingAverage, 0.001)

	// Сводка остаётся доступной после закрытия раунда.
	_, err = st.CloseRound(ctx, round.ID, "deadline", now+4, store.AuditEntry{Action: "rsvp.round_closed"})
	require.NoError(t, err)
	summary, err = st.SurveySummary(ctx, survey.ID)
	require.NoError(t, err)
	assert.True(t, summary.Available)
}

func TestSurveySummaryClosedWithoutAttendees(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	now := time.Now().Unix()
	past := newTestMeeting(t, st, time.Now().Add(-24*time.Hour))
	survey, options := newTestSurvey(t, st, past.ID, now, []string{"Тема"})
	for _, id := range []int64{42, 43} {
		require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: id, FirstName: "Участник"}))
	}
	round := markAttended(t, st, past.ID, now, 42, 43)
	for _, id := range []int64{42, 43} {
		_, err := st.SaveSurveyResponse(ctx, store.SurveyResponse{
			SurveyID: survey.ID, UserTGID: id,
			Rating: sql.NullInt64{Int64: 7, Valid: true},
		}, []int64{options[0]}, now+1, store.AuditEntry{})
		require.NoError(t, err)
	}
	for _, id := range []int64{42, 43} {
		_, err := st.AdminRemoveMark(ctx, round.ID, id, now+2, store.AuditEntry{ActorTGID: 100})
		require.NoError(t, err)
	}
	summary, err := st.SurveySummary(ctx, survey.ID)
	require.NoError(t, err)
	assert.False(t, summary.Available)
	assert.Equal(t, int64(2), summary.Responses)
	assert.Zero(t, summary.Attendees)
}

func TestConcurrentSurveyResponsesCreateOneRow(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	now := time.Now().Unix()
	past := newTestMeeting(t, st, time.Now().Add(-24*time.Hour))
	survey, options := newTestSurvey(t, st, past.ID, now, []string{"Тема"})
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 42, FirstName: "Анна"}))
	markAttended(t, st, past.ID, now, 42)

	var wg sync.WaitGroup
	results := make(chan error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := st.SaveSurveyResponse(ctx, store.SurveyResponse{
				SurveyID: survey.ID, UserTGID: 42,
				Rating: sql.NullInt64{Int64: 7, Valid: true},
			}, []int64{options[0]}, now+1, store.AuditEntry{})
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	success := 0
	duplicates := 0
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, store.ErrSurveyAlreadyAnswered):
			duplicates++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	assert.Equal(t, 1, success)
	assert.Equal(t, 4, duplicates)
	count, err := st.CountSurveyResponses(ctx, survey.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
}
