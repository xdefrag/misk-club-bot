package site_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

func seedSurvey(t *testing.T, st *store.Store, meetingID int64, topics []string) (store.FeedbackSurvey, []int64) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().Unix()
	questions := []store.SurveyQuestion{
		{Position: 1, Type: "topics", Text: "Интересные темы", Required: 1},
		{Position: 2, Type: "rating", Text: "Оценка", MinRating: sql.NullInt64{Int64: 1, Valid: true}, MaxRating: sql.NullInt64{Int64: 10, Valid: true}, Required: 1},
		{Position: 3, Type: "comment", Text: "Комментарий", Required: 0},
	}
	options := make([][]store.SurveyOption, len(questions))
	for i, topic := range topics {
		options[0] = append(options[0], store.SurveyOption{Position: int64(i + 1), Text: topic})
	}
	survey, err := st.CreateSurvey(ctx, store.FeedbackSurvey{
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

func seedOpenRound(t *testing.T, st *store.Store, meetingID int64, now int64, pollID string) store.RSVPRound {
	t.Helper()
	ctx := context.Background()
	m, err := st.Meeting(ctx, meetingID)
	require.NoError(t, err)
	round, err := st.CreateRSVPRound(ctx, store.RSVPRound{
		MeetingID:  meetingID,
		StartsAt:   m.StartsAt,
		LocalDate:  m.LocalDate,
		LocalTime:  m.LocalTime,
		TZ:         m.TZ,
		Place:      m.Place,
		PublishAt:  now - 7200,
		DeadlineAt: now + 7200,
	}, store.AuditEntry{Action: "rsvp.round_created"})
	require.NoError(t, err)
	require.NoError(t, st.MarkRoundOpen(ctx, round.ID, pollID, -100, 1, now))
	return round
}

func seedYesMark(t *testing.T, st *store.Store, round store.RSVPRound, userID int64, now int64, updateID int64) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: userID, FirstName: fmt.Sprintf("Участник %d", userID)}))
	_, err := st.ApplyPollAnswer(ctx, round.ID, userID, "yes", fmt.Sprintf("Участник %d", userID), updateID, now, store.AuditEntry{})
	require.NoError(t, err)
}

func memberJSONRequest(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-Telegram-Init-Data", validInitData(t))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func memberSurveySite(t *testing.T) (*store.Store, http.Handler) {
	t.Helper()
	checker := &fakeMembership{states: map[int64]map[int64]telegram.MemberState{
		-100: {42: telegram.MemberStateMember},
		-200: {},
	}}
	st, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))
	return st, handler
}

type meetingPayload struct {
	SurveyID int64 `json:"survey_id"`
	Open     bool  `json:"open"`
	Answered bool  `json:"answered"`
	Results  *struct {
		Rating     string `json:"rating"`
		ShownLabel string `json:"shown_label"`
		Topics     []struct {
			Text  string `json:"text"`
			Count int64  `json:"count"`
		} `json:"topics"`
	} `json:"results"`
}

func TestMiniAppMeShowsPersonalRSVPAndSurveyState(t *testing.T) {
	st, handler := memberSurveySite(t)
	ctx := context.Background()
	now := time.Now().Unix()

	future := seedMeeting(t, st, texts.New(st), "survey-future", time.Now().Add(24*time.Hour), "manual", false, []string{"Тема"})
	round := seedOpenRound(t, st, future.ID, now, "poll-me")
	seedYesMark(t, st, round, 42, now, 9001)

	past := seedMeeting(t, st, texts.New(st), "survey-past", time.Now().Add(-24*time.Hour), "manual", false, []string{"Тема A", "Тема B"})
	pastRound := seedOpenRound(t, st, past.ID, now, "poll-past")
	for i, id := range []int64{42, 43, 44} {
		seedYesMark(t, st, pastRound, id, now, int64(9100+i))
	}
	survey, options := seedSurvey(t, st, past.ID, []string{"Тема A", "Тема B"})
	_, err := st.SaveSurveyResponse(ctx, store.SurveyResponse{
		SurveyID: survey.ID, UserTGID: 42,
		Rating: sql.NullInt64{Int64: 8, Valid: true}, Comment: "Секретный комментарий",
	}, []int64{options[0]}, now, store.AuditEntry{})
	require.NoError(t, err)
	_, err = st.SaveSurveyResponse(ctx, store.SurveyResponse{
		SurveyID: survey.ID, UserTGID: 43,
		Rating: sql.NullInt64{Int64: 6, Valid: true},
	}, []int64{options[0], options[1]}, now, store.AuditEntry{})
	require.NoError(t, err)

	rec := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

	var payload struct {
		Status                string `json:"status"`
		PersonalDataAvailable bool   `json:"personal_data_available"`
		RSVP                  *struct {
			Available    bool   `json:"available"`
			MeetingLabel string `json:"meeting_label"`
			State        string `json:"state"`
		} `json:"rsvp"`
		Survey  *meetingPayload `json:"survey"`
		Results *meetingPayload `json:"results"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	assert.Equal(t, "member", payload.Status)
	assert.True(t, payload.PersonalDataAvailable)
	require.NotNil(t, payload.RSVP)
	assert.True(t, payload.RSVP.Available)
	assert.Equal(t, "yes", payload.RSVP.State)
	assert.NotEmpty(t, payload.RSVP.MeetingLabel)
	assert.Nil(t, payload.Survey, "анкета с открытыми итогами не дублируется")
	require.NotNil(t, payload.Results)
	assert.Equal(t, survey.ID, payload.Results.SurveyID)
	assert.True(t, payload.Results.Answered)
	require.NotNil(t, payload.Results.Results)
	require.Len(t, payload.Results.Results.Topics, 2)
	assert.Equal(t, int64(2), payload.Results.Results.Topics[0].Count)
	assert.Equal(t, "7,0", payload.Results.Results.Rating)

	// Индивидуальные ответы, имена и комментарии не попадают в ответ.
	assert.NotContains(t, rec.Body.String(), "Секретный комментарий")
	assert.NotContains(t, rec.Body.String(), "Участник")
	assert.NotContains(t, rec.Body.String(), "\"42\"")
}

func TestMiniAppMeHidesSummaryBeforeThreshold(t *testing.T) {
	st, handler := memberSurveySite(t)
	ctx := context.Background()
	now := time.Now().Unix()

	past := seedMeeting(t, st, texts.New(st), "survey-threshold", time.Now().Add(-24*time.Hour), "manual", false, []string{"Тема"})
	round := seedOpenRound(t, st, past.ID, now, "poll-threshold")
	for i, id := range []int64{42, 43, 44} {
		seedYesMark(t, st, round, id, now, int64(9200+i))
	}
	survey, options := seedSurvey(t, st, past.ID, []string{"Тема A", "Тема B"})
	_, err := st.SaveSurveyResponse(ctx, store.SurveyResponse{
		SurveyID: survey.ID, UserTGID: 42,
		Rating: sql.NullInt64{Int64: 9, Valid: true},
	}, []int64{options[0]}, now, store.AuditEntry{})
	require.NoError(t, err)

	rec := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
	require.Equal(t, http.StatusOK, rec.Code)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	surveyState, ok := payload["survey"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, true, surveyState["answered"])
	assert.NotContains(t, surveyState, "results")
	assert.NotContains(t, payload, "results")
	assert.NotContains(t, rec.Body.String(), "rating")
	assert.NotContains(t, rec.Body.String(), "topics")
}

func TestMiniAppSurveyFormAndSubmission(t *testing.T) {
	st, handler := memberSurveySite(t)

	past := seedMeeting(t, st, texts.New(st), "survey-form", time.Now().Add(-24*time.Hour), "manual", false, []string{"Тема"})
	survey, options := seedSurvey(t, st, past.ID, []string{"Тема A", "Тема B"})
	now := time.Now().Unix()
	seedYesMark(t, st, seedOpenRound(t, st, past.ID, now, "poll-form"), 42, now, 9300)

	path := fmt.Sprintf("/api/miniapp/survey/%d", survey.ID)
	rec := miniAppMeRequest(t, handler, path, validInitData(t))
	require.Equal(t, http.StatusOK, rec.Code)
	var form struct {
		Status      string `json:"status"`
		SurveyID    int64  `json:"survey_id"`
		Answered    bool   `json:"answered"`
		RatingMin   int    `json:"rating_min"`
		RatingMax   int    `json:"rating_max"`
		MeetingDate string `json:"meeting_date"`
		Topics      []struct {
			OptionID int64  `json:"option_id"`
			Text     string `json:"text"`
		} `json:"topics"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &form))
	assert.Equal(t, "open", form.Status)
	assert.Equal(t, survey.ID, form.SurveyID)
	assert.False(t, form.Answered)
	assert.Equal(t, 1, form.RatingMin)
	assert.Equal(t, 10, form.RatingMax)
	require.Len(t, form.Topics, 2)
	assert.Equal(t, "Тема A", form.Topics[0].Text)

	body := fmt.Sprintf(`{"option_ids":[%d,%d],"rating":8,"comment":"Свободный текст"}`, options[0], options[1])
	created := memberJSONRequest(t, handler, http.MethodPost, path, body)
	require.Equal(t, http.StatusOK, created.Code)
	assert.Contains(t, created.Body.String(), "accepted")

	duplicate := memberJSONRequest(t, handler, http.MethodPost, path, body)
	require.Equal(t, http.StatusConflict, duplicate.Code)
	assert.Contains(t, duplicate.Body.String(), "already_answered")

	answered := miniAppMeRequest(t, handler, path, validInitData(t))
	require.Equal(t, http.StatusOK, answered.Code)
	assert.Contains(t, answered.Body.String(), `"answered":true`)
}

func TestMiniAppSurveyRequiresAttendance(t *testing.T) {
	st, handler := memberSurveySite(t)
	now := time.Now().Unix()
	past := seedMeeting(t, st, texts.New(st), "survey-attendance", time.Now().Add(-24*time.Hour), "manual", false, []string{"Тема"})
	seedYesMark(t, st, seedOpenRound(t, st, past.ID, now, "poll-attendance"), 43, now, 9500)
	survey, options := seedSurvey(t, st, past.ID, []string{"Тема A"})
	path := fmt.Sprintf("/api/miniapp/survey/%d", survey.ID)

	form := miniAppMeRequest(t, handler, path, validInitData(t))
	require.Equal(t, http.StatusOK, form.Code)
	assert.Contains(t, form.Body.String(), `"status":"attendance_required"`)
	assert.NotContains(t, form.Body.String(), "Тема A")

	rec := memberJSONRequest(t, handler, http.MethodPost, path, fmt.Sprintf(`{"option_ids":[%d],"rating":8}`, options[0]))
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "attendance_required")

	me := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
	require.Equal(t, http.StatusOK, me.Code)
	assert.NotContains(t, me.Body.String(), `"survey"`)

	// Итоги закрыты для не бывшего на встрече и по прямой ссылке, и после закрытия анкеты.
	_, err := st.SaveSurveyResponse(context.Background(), store.SurveyResponse{
		SurveyID: survey.ID, UserTGID: 43, Rating: sql.NullInt64{Int64: 8, Valid: true},
	}, []int64{options[0]}, now, store.AuditEntry{})
	require.NoError(t, err)
	_, err = st.CloseSurvey(context.Background(), survey.ID, "manual", now, store.AuditEntry{})
	require.NoError(t, err)
	for _, url := range []string{path, "/api/miniapp/me", "/api/miniapp/me/meetings"} {
		rec := miniAppMeRequest(t, handler, url, validInitData(t))
		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), "Тема A", url)
		assert.NotContains(t, rec.Body.String(), "rating", url)
	}
}

func TestMiniAppSurveyRejectsInvalidPayloads(t *testing.T) {
	st, handler := memberSurveySite(t)
	now := time.Now().Unix()
	past := seedMeeting(t, st, texts.New(st), "survey-invalid", time.Now().Add(-24*time.Hour), "manual", false, []string{"Тема"})
	seedYesMark(t, st, seedOpenRound(t, st, past.ID, now, "poll-invalid"), 42, now, 9400)
	survey, options := seedSurvey(t, st, past.ID, []string{"Тема A"})
	path := fmt.Sprintf("/api/miniapp/survey/%d", survey.ID)

	cases := []struct {
		name string
		body string
		code int
		text string
	}{
		{"rating", fmt.Sprintf(`{"option_ids":[%d],"rating":11}`, options[0]), http.StatusUnprocessableEntity, "invalid_rating"},
		{"no options", `{"option_ids":[],"rating":5}`, http.StatusUnprocessableEntity, "invalid_options"},
		{"unknown option", `{"option_ids":[99999],"rating":5}`, http.StatusUnprocessableEntity, "invalid_options"},
		{"malformed", `{"option_ids":`, http.StatusBadRequest, "invalid_payload"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			rec := memberJSONRequest(t, handler, http.MethodPost, path, testCase.body)
			assert.Equal(t, testCase.code, rec.Code)
			assert.Contains(t, rec.Body.String(), testCase.text)
		})
	}

	oversized := fmt.Sprintf(`{"option_ids":[%d],"rating":5,"comment":%q}`, options[0], strings.Repeat("x", 70<<10))
	rec := memberJSONRequest(t, handler, http.MethodPost, path, oversized)
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	assert.Contains(t, rec.Body.String(), "payload_too_large")

	closedSurvey, closedOptions := seedSurvey(t, st, past.ID, []string{"Тема"})
	_, err := st.CloseSurvey(context.Background(), closedSurvey.ID, "manual", now, store.AuditEntry{})
	require.NoError(t, err)
	closedPath := fmt.Sprintf("/api/miniapp/survey/%d", closedSurvey.ID)
	body := fmt.Sprintf(`{"option_ids":[%d],"rating":5}`, closedOptions[0])
	closed := memberJSONRequest(t, handler, http.MethodPost, closedPath, body)
	assert.Equal(t, http.StatusConflict, closed.Code)
	assert.Contains(t, closed.Body.String(), "survey_closed")
}

func TestMiniAppSurveyAccessRules(t *testing.T) {
	st, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(&fakeMembership{}, -100, -200))
	past := seedMeeting(t, st, texts.New(st), "survey-access", time.Now().Add(-24*time.Hour), "manual", false, []string{"Тема"})
	survey, _ := seedSurvey(t, st, past.ID, []string{"Тема"})
	path := fmt.Sprintf("/api/miniapp/survey/%d", survey.ID)

	missing := miniAppMeRequest(t, handler, path, "")
	assert.Equal(t, http.StatusUnauthorized, missing.Code)

	checker := &fakeMembership{}
	_, _, handler = newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))
	nonMember := miniAppMeRequest(t, handler, path, validInitData(t))
	assert.Equal(t, http.StatusForbidden, nonMember.Code)
	assert.Contains(t, nonMember.Body.String(), "member_required")

	checker = &fakeMembership{errs: map[int64]error{-100: fmt.Errorf("telegram down"), -200: fmt.Errorf("telegram down")}}
	_, _, handler = newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))
	unavailable := miniAppMeRequest(t, handler, path, validInitData(t))
	assert.Equal(t, http.StatusServiceUnavailable, unavailable.Code)

	require.NoError(t, st.SaveUser(context.Background(), store.ClubUser{TGID: 42, FirstName: "Тест"}))
}

func TestMiniAppSurveyPageShellAndSitemap(t *testing.T) {
	st, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(&fakeMembership{}, -100, -200))
	past := seedMeeting(t, st, texts.New(st), "survey-page", time.Now().Add(-24*time.Hour), "manual", false, []string{"Тема"})
	survey, _ := seedSurvey(t, st, past.ID, []string{"Тема"})

	rec := request(t, handler, http.MethodGet, fmt.Sprintf("/app/survey/%d", survey.ID))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "noindex, nofollow", rec.Header().Get("X-Robots-Tag"))
	body := rec.Body.String()
	assert.Contains(t, body, "Анкета после встречи")
	assert.Contains(t, body, "Интересные темы")
	assert.Contains(t, body, `data-miniapp-survey`)
	assert.Contains(t, body, `data-survey-status="attendance-required"`)
	assert.Contains(t, body, `data-survey-validation="too_large"`)
	assert.Contains(t, body, "Ответ слишком длинный")
	assert.NotContains(t, body, "Свободный текст")
	assert.NotContains(t, body, "tester")

	missing := request(t, handler, http.MethodGet, "/app/survey/not-a-number")
	assert.Equal(t, http.StatusNotFound, missing.Code)

	sitemap := request(t, handler, http.MethodGet, "/sitemap.xml")
	assert.NotContains(t, sitemap.Body.String(), "/app/survey")

	script := request(t, handler, http.MethodGet, "/static/miniapp.js")
	require.Equal(t, http.StatusOK, script.Code)
	assert.Contains(t, script.Body.String(), `showValidation("too_large")`)
}

func TestMiniAppMeetingsListsAttendedResults(t *testing.T) {
	st, handler := memberSurveySite(t)
	ctx := context.Background()
	now := time.Now().Unix()
	topics := []string{"Первая", "Вторая", "Третья", "Четвёртая", "Без голосов"}
	// Отвечает только участник 43: участник 42 был на встречах, но оценок не ставил.
	add := func(slug string, days int, answered bool) store.FeedbackSurvey {
		meeting := seedMeeting(t, st, texts.New(st), slug, time.Now().AddDate(0, 0, -days), "manual", false, topics)
		round := seedOpenRound(t, st, meeting.ID, now, "poll-"+slug)
		seedYesMark(t, st, round, 42, now, int64(days*10+1))
		seedYesMark(t, st, round, 43, now, int64(days*10+2))
		survey, options := seedSurvey(t, st, meeting.ID, topics)
		if answered {
			_, err := st.SaveSurveyResponse(ctx, store.SurveyResponse{
				SurveyID: survey.ID, UserTGID: 43, Rating: sql.NullInt64{Int64: 9, Valid: true},
			}, options[:4], now, store.AuditEntry{})
			require.NoError(t, err)
		}
		return survey
	}
	locked := add("meetings-locked", 60, false)
	opened := add("meetings-opened", 30, true)
	current := add("meetings-current", 3, false)

	rec := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
	require.Equal(t, http.StatusOK, rec.Code)
	var me struct {
		Survey  *meetingPayload `json:"survey"`
		Results *meetingPayload `json:"results"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &me))
	require.NotNil(t, me.Survey)
	assert.Equal(t, current.ID, me.Survey.SurveyID)
	assert.False(t, me.Survey.Answered)
	require.NotNil(t, me.Results, "прошлые итоги остаются, пока не открылись новые")
	assert.Equal(t, opened.ID, me.Results.SurveyID)
	assert.Equal(t, "9,0", me.Results.Results.Rating)
	assert.Len(t, me.Results.Results.Topics, 4, "равенство на границе топа")
	assert.Equal(t, "4 из 5", me.Results.Results.ShownLabel)

	rec = miniAppMeRequest(t, handler, "/api/miniapp/me/meetings", validInitData(t))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	var list struct {
		Meetings []meetingPayload `json:"meetings"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	require.Len(t, list.Meetings, 3)
	assert.Equal(t, []int64{current.ID, opened.ID, locked.ID},
		[]int64{list.Meetings[0].SurveyID, list.Meetings[1].SurveyID, list.Meetings[2].SurveyID})
	assert.True(t, list.Meetings[0].Open)
	assert.Nil(t, list.Meetings[0].Results)
	require.NotNil(t, list.Meetings[1].Results)
	assert.Len(t, list.Meetings[1].Results.Topics, 5)
	assert.Nil(t, list.Meetings[2].Results)

	assert.Equal(t, http.StatusUnauthorized, miniAppMeRequest(t, handler, "/api/miniapp/me/meetings", "").Code)
	page := request(t, handler, http.MethodGet, "/app/me/meetings")
	require.Equal(t, http.StatusOK, page.Code)
	assert.Contains(t, page.Body.String(), "data-miniapp-meetings")
}
