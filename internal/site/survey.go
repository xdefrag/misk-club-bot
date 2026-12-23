package site

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/texts"
)

// miniAppRSVPState — личная отметка участника без чужих голосов.
type miniAppRSVPState struct {
	Available    bool   `json:"available"`
	MeetingLabel string `json:"meeting_label,omitempty"`
	// Date и When — те же дата и время для крупного вывода: «25.12» и «Пятница, 19:00».
	Date  string `json:"date,omitempty"`
	When  string `json:"when,omitempty"`
	State string `json:"state,omitempty"`
}

// miniAppTopicCount — обезличенное число выборов темы.
type miniAppTopicCount struct {
	Text  string `json:"text"`
	Count int64  `json:"count"`
}

// miniAppSummary — обезличенная сводка после порога.
type miniAppSummary struct {
	Topics      []miniAppTopicCount `json:"topics"`
	RatingLabel string              `json:"rating_label,omitempty"`
}

// miniAppSurveyState — безопасное состояние анкеты в разделе «Моё».
type miniAppSurveyState struct {
	Available        bool            `json:"available"`
	ID               int64           `json:"id,omitempty"`
	State            string          `json:"state,omitempty"`
	Answered         bool            `json:"answered"`
	Eligible         bool            `json:"eligible"`
	SummaryAvailable bool            `json:"summary_available"`
	Summary          *miniAppSummary `json:"summary,omitempty"`
}

type miniAppSurveyTopic struct {
	OptionID int64  `json:"option_id"`
	Text     string `json:"text"`
}

type miniAppSurveyForm struct {
	Status           string               `json:"status"`
	SurveyID         int64                `json:"survey_id"`
	MeetingDate      string               `json:"meeting_date,omitempty"`
	Answered         bool                 `json:"answered"`
	Topics           []miniAppSurveyTopic `json:"topics,omitempty"`
	RatingMin        int                  `json:"rating_min,omitempty"`
	RatingMax        int                  `json:"rating_max,omitempty"`
	SummaryAvailable bool                 `json:"summary_available"`
	Summary          *miniAppSummary      `json:"summary,omitempty"`
}

type miniAppSurveySubmitPayload struct {
	OptionIDs []int64 `json:"option_ids"`
	Rating    *int64  `json:"rating"`
	Comment   string  `json:"comment"`
}

// memberPersonalData собирает личные отметки и безопасное состояние анкеты.
func (s *Server) memberPersonalData(ctx context.Context, userID int64) (*miniAppRSVPState, *miniAppSurveyState) {
	now := s.now()
	var rsvp *miniAppRSVPState
	round, err := s.store.NextRSVPRound(ctx, now.Unix())
	switch {
	case err == nil:
		rsvp = &miniAppRSVPState{Available: true, State: "none"}
		start := time.Unix(round.StartsAt, 0).In(texts.Location())
		rsvp.Date = start.Format("02.01")
		rsvp.When = texts.Weekday(start) + ", " + texts.Clock(start)
		label, labelErr := s.text(ctx, "site.miniapp.me.rsvp_meeting", map[string]any{
			"Date": texts.Date(start),
			"Time": texts.Clock(start),
		})
		if labelErr == nil {
			rsvp.MeetingLabel = label
		}
		mark, markErr := s.store.RSVPMark(ctx, round.ID, userID)
		switch {
		case markErr == nil:
			rsvp.State = mark.State
		case store.ErrNoRows(markErr):
		default:
			logx.Fail(ctx, s.store, "database.request_failed", markErr, "operation", "rsvp_mark")
		}
	case store.ErrNoRows(err):
	default:
		logx.Fail(ctx, s.store, "database.request_failed", err, "operation", "next_rsvp_round")
	}

	var surveyState *miniAppSurveyState
	survey, err := s.store.LatestSurvey(ctx)
	switch {
	case err == nil:
		surveyState = &miniAppSurveyState{
			Available: true,
			ID:        survey.ID,
			State:     survey.State,
		}
		response, answerErr := s.store.SurveyResponseForUser(ctx, survey.ID, userID)
		switch {
		case answerErr == nil:
			surveyState.Answered = response.ID != 0
		case store.ErrNoRows(answerErr):
		default:
			logx.Fail(ctx, s.store, "database.request_failed", answerErr, "operation", "survey_response")
		}
		eligible, eligibleErr := s.store.MeetingAttended(ctx, survey.MeetingID, userID)
		if eligibleErr != nil {
			logx.Fail(ctx, s.store, "database.request_failed", eligibleErr, "operation", "survey_attendance")
		}
		surveyState.Eligible = eligible
		summary, summaryErr := s.store.SurveySummary(ctx, survey.ID)
		if summaryErr != nil {
			logx.Fail(ctx, s.store, "database.request_failed", summaryErr, "operation", "survey_summary")
		} else {
			surveyState.SummaryAvailable = summary.Available
			if summary.Available {
				surveyState.Summary = s.summaryResponse(ctx, summary)
			}
		}
	case store.ErrNoRows(err):
	default:
		logx.Fail(ctx, s.store, "database.request_failed", err, "operation", "latest_survey")
	}
	return rsvp, surveyState
}

// summaryResponse превращает агрегаты в обезличенный ответ без счётчиков участников.
func (s *Server) summaryResponse(ctx context.Context, summary store.SurveySummary) *miniAppSummary {
	out := &miniAppSummary{Topics: make([]miniAppTopicCount, 0, len(summary.Topics))}
	for _, topic := range summary.Topics {
		out.Topics = append(out.Topics, miniAppTopicCount{Text: topic.Text, Count: topic.Count})
	}
	if summary.RatingAverage > 0 {
		rating := strconv.FormatFloat(summary.RatingAverage, 'f', 1, 64)
		if label, err := s.text(ctx, "site.miniapp.survey.summary_rating", map[string]any{"Rating": rating}); err == nil {
			out.RatingLabel = label
		}
	}
	return out
}

// miniappSurveyMember проверяет подпись и членство для защищённых маршрутов анкеты.
func (s *Server) miniappSurveyMember(w http.ResponseWriter, r *http.Request) (VerifiedTelegramUser, bool) {
	user, err := s.verifiedMiniAppUser(r)
	if err != nil {
		logx.From(r.Context()).Debug("mini_app.auth_failed", "reason", err.Error())
		s.writeMiniAppAuthError(w, r, err)
		return VerifiedTelegramUser{}, false
	}
	status := s.miniAppMember(r.Context(), user.ID)
	switch status {
	case miniAppMember:
		return user, true
	case miniAppNonMember:
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "member_required"})
		return VerifiedTelegramUser{}, false
	default:
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "unavailable", "status": "unavailable"})
		return VerifiedTelegramUser{}, false
	}
}

// miniAppSurvey отдаёт форму только открытой анкеты и обезличенную сводку.
func (s *Server) miniAppSurvey(w http.ResponseWriter, r *http.Request) {
	user, ok := s.miniappSurveyMember(w, r)
	if !ok {
		return
	}
	_ = user
	surveyID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || surveyID <= 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	survey, err := s.store.Survey(r.Context(), surveyID)
	if err != nil {
		if store.ErrNoRows(err) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
			return
		}
		s.failJSON(w, r, "database.request_failed", err)
		return
	}
	meeting, err := s.store.Meeting(r.Context(), survey.MeetingID)
	if err != nil {
		s.failJSON(w, r, "database.request_failed", err)
		return
	}

	form := miniAppSurveyForm{
		Status:      "closed",
		SurveyID:    survey.ID,
		MeetingDate: texts.Date(time.Unix(meeting.StartsAt, 0).In(texts.Location())),
	}
	if response, err := s.store.SurveyResponseForUser(r.Context(), survey.ID, user.ID); err == nil {
		_ = response
		form.Answered = true
	} else if !store.ErrNoRows(err) {
		s.failJSON(w, r, "database.request_failed", err)
		return
	}
	if summary, err := s.store.SurveySummary(r.Context(), survey.ID); err == nil {
		form.SummaryAvailable = summary.Available
		if summary.Available {
			form.Summary = s.summaryResponse(r.Context(), summary)
		}
	} else {
		logx.Fail(r.Context(), s.store, "database.request_failed", err, "operation", "survey_summary")
	}

	if survey.State != "open" {
		writeJSON(w, http.StatusOK, form)
		return
	}
	if !form.Answered {
		attended, err := s.store.MeetingAttended(r.Context(), survey.MeetingID, user.ID)
		if err != nil {
			s.failJSON(w, r, "database.request_failed", err)
			return
		}
		if !attended {
			form.Status = "attendance_required"
			writeJSON(w, http.StatusOK, form)
			return
		}
	}
	questions, err := s.store.SurveyQuestions(r.Context(), survey.ID)
	if err != nil {
		s.failJSON(w, r, "database.request_failed", err)
		return
	}
	for _, question := range questions {
		switch question.Type {
		case "topics":
			options, err := s.store.SurveyOptions(r.Context(), question.ID)
			if err != nil {
				s.failJSON(w, r, "database.request_failed", err)
				return
			}
			for _, option := range options {
				form.Topics = append(form.Topics, miniAppSurveyTopic{OptionID: option.ID, Text: option.Text})
			}
		case "rating":
			form.RatingMin = int(question.MinRating.Int64)
			form.RatingMax = int(question.MaxRating.Int64)
		}
	}
	if form.RatingMin == 0 || form.RatingMax == 0 {
		form.RatingMin = 1
		form.RatingMax = 10
	}
	form.Status = "open"
	writeJSON(w, http.StatusOK, form)
}

// miniAppSurveySubmit атомарно принимает один полный ответ участника.
func (s *Server) miniAppSurveySubmit(w http.ResponseWriter, r *http.Request) {
	user, ok := s.miniappSurveyMember(w, r)
	if !ok {
		return
	}
	surveyID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || surveyID <= 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var payload miniAppSurveySubmitPayload
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&payload); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "payload_too_large"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_payload"})
		return
	}
	if payload.Rating == nil || *payload.Rating < 1 || *payload.Rating > 10 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid_rating"})
		return
	}
	if len(payload.OptionIDs) == 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid_options"})
		return
	}
	if _, err := s.store.Survey(r.Context(), surveyID); err != nil {
		if store.ErrNoRows(err) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
			return
		}
		s.failJSON(w, r, "database.request_failed", err)
		return
	}
	response, err := s.store.SaveSurveyResponse(r.Context(), store.SurveyResponse{
		SurveyID: surveyID,
		UserTGID: user.ID,
		Rating:   sqlNullInt(*payload.Rating),
		Comment:  payload.Comment,
	}, payload.OptionIDs, s.now().Unix(), store.AuditEntry{
		Action:     "survey.response_submitted",
		EntityType: "survey_response",
		ActorType:  "member",
		ActorTGID:  user.ID,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrSurveyClosed):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "survey_closed"})
		case errors.Is(err, store.ErrSurveyAlreadyAnswered):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "already_answered"})
		case errors.Is(err, store.ErrSurveyAttendanceRequired):
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "attendance_required"})
		case errors.Is(err, store.ErrSurveyOptionsInvalid):
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid_options"})
		case errors.Is(err, store.ErrSurveyRatingInvalid):
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid_rating"})
		default:
			s.failJSON(w, r, "database.request_failed", err)
		}
		return
	}
	logx.From(r.Context()).Info("survey.response_accepted", "survey_id", surveyID, "response_id", response.ID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "accepted"})
}

// appSurvey отдаёт оболочку формы без приватных данных до авторизации.
func (s *Server) appSurvey(w http.ResponseWriter, r *http.Request) {
	surveyID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || surveyID <= 0 {
		s.notFound(w, r)
		return
	}
	page, err := s.appPageBase(r.Context(), "")
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	loaded, err := s.loadTexts(r.Context(), textSpec{key: "site.miniapp.survey.title"})
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	page.Title = loaded["site.miniapp.survey.title"]
	page.SurveyID = surveyID
	s.render(r.Context(), w, "app_survey", page)
}

func (s *Server) failJSON(w http.ResponseWriter, r *http.Request, code string, err error) {
	logx.Fail(r.Context(), s.store, code, err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
}

func sqlNullInt(value int64) (out sql.NullInt64) {
	out.Int64 = value
	out.Valid = true
	return out
}
