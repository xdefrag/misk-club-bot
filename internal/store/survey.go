package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
)

var (
	// ErrSurveyClosed — анкета уже закрыта.
	ErrSurveyClosed = errors.New("store: feedback survey is closed")
	// ErrSurveyAlreadyAnswered — пользователь уже отправил ответ на анкету.
	ErrSurveyAlreadyAnswered = errors.New("store: feedback survey already answered")
	// ErrSurveyAttendanceRequired — у пользователя нет действующей отметки «Буду».
	ErrSurveyAttendanceRequired = errors.New("store: feedback survey requires attendance mark")
	// ErrSurveyOptionsInvalid — выбранные варианты не принадлежат этой анкете или пусты.
	ErrSurveyOptionsInvalid = errors.New("store: survey options are invalid")
	// ErrSurveyRatingInvalid — оценка вне допустимого диапазона.
	ErrSurveyRatingInvalid = errors.New("store: survey rating is invalid")
)

// CreateSurvey создаёт анкету со снимком вопросов и вариантов, закрывая
// предыдущую открытую анкету в той же транзакции.
func (s *Store) CreateSurvey(ctx context.Context, survey FeedbackSurvey, questions []SurveyQuestion, options [][]SurveyOption, now int64, audit AuditEntry) (FeedbackSurvey, error) {
	if len(questions) != len(options) {
		return FeedbackSurvey{}, errors.New("store: survey questions and options length mismatch")
	}
	err := s.inTx(ctx, func(tx *sqlx.Tx) error {
		var open []FeedbackSurvey
		if err := selectSelect(ctx, tx, &open, squirrel.Select(surveyColumns...).
			From("feedback_survey").
			Where(squirrel.Eq{"state": "open"})); err != nil {
			return err
		}
		for _, previous := range open {
			if err := updateRow(ctx, tx, "feedback_survey", previous.ID, map[string]any{
				"state":        "closed",
				"closed_at":    now,
				"close_reason": "superseded",
			}); err != nil {
				return err
			}
			if err := addAudit(ctx, tx, AuditEntry{
				Action:     "survey.closed",
				EntityType: "feedback_survey",
				EntityID:   previous.ID,
				ActorType:  "system",
				Details:    `{"reason":"superseded"}`,
			}); err != nil {
				return err
			}
		}

		survey.State = "open"
		survey.CreatedAt = now
		survey.OpenedAt = now
		survey.ClosedAt = sql.NullInt64{}
		survey.CloseReason = ""
		id, err := insertRow(ctx, tx, "feedback_survey", map[string]any{
			"meeting_id":    survey.MeetingID,
			"state":         survey.State,
			"created_by":    survey.CreatedBy,
			"created_at":    survey.CreatedAt,
			"opened_at":     survey.OpenedAt,
			"closed_at":     nil,
			"close_reason":  "",
			"tg_chat_id":    survey.TGChatID,
			"tg_message_id": survey.TGMessageID,
		})
		if err != nil {
			return err
		}
		survey.ID = id

		for i := range questions {
			question := questions[i]
			question.SurveyID = survey.ID
			questionID, err := insertRow(ctx, tx, "survey_question", map[string]any{
				"survey_id":  survey.ID,
				"position":   question.Position,
				"type":       question.Type,
				"text":       question.Text,
				"min_rating": nullInt64(question.MinRating),
				"max_rating": nullInt64(question.MaxRating),
				"required":   question.Required,
			})
			if err != nil {
				return err
			}
			questions[i].ID = questionID
			for j := range options[i] {
				option := options[i][j]
				option.QuestionID = questionID
				optionID, err := insertRow(ctx, tx, "survey_option", map[string]any{
					"question_id": questionID,
					"position":    option.Position,
					"topic_id":    nullInt64(option.TopicID),
					"text":        option.Text,
				})
				if err != nil {
					return err
				}
				options[i][j].ID = optionID
			}
		}

		audit.EntityType = "feedback_survey"
		audit.EntityID = survey.ID
		if audit.Action == "" {
			audit.Action = "survey.created"
		}
		return addAudit(ctx, tx, audit)
	})
	if err != nil {
		return FeedbackSurvey{}, err
	}
	return survey, nil
}

// Survey возвращает анкету по идентификатору.
func (s *Store) Survey(ctx context.Context, id int64) (FeedbackSurvey, error) {
	var survey FeedbackSurvey
	err := getSelect(ctx, s.db, &survey, squirrel.Select(surveyColumns...).
		From("feedback_survey").
		Where(squirrel.Eq{"id": id}))
	return survey, err
}

// OpenSurvey возвращает текущую открытую анкету, если она есть.
func (s *Store) OpenSurvey(ctx context.Context) (FeedbackSurvey, error) {
	var survey FeedbackSurvey
	err := getSelect(ctx, s.db, &survey, squirrel.Select(surveyColumns...).
		From("feedback_survey").
		Where(squirrel.Eq{"state": "open"}).
		Limit(1))
	return survey, err
}

// SurveyByMeeting возвращает последнюю анкету встречи.
func (s *Store) SurveyByMeeting(ctx context.Context, meetingID int64) (FeedbackSurvey, error) {
	var survey FeedbackSurvey
	err := getSelect(ctx, s.db, &survey, squirrel.Select(surveyColumns...).
		From("feedback_survey").
		Where(squirrel.Eq{"meeting_id": meetingID}).
		OrderBy("id DESC").
		Limit(1))
	return survey, err
}

// AttendedSurvey — последняя анкета встречи, на которой пользователь был.
type AttendedSurvey struct {
	ID       int64  `db:"id"`
	State    string `db:"state"`
	StartsAt int64  `db:"starts_at"`
	Title    string `db:"title"`
	Answered bool   `db:"answered"`
}

// AttendedSurveys возвращает анкеты встреч с действующей отметкой «Буду»
// пользователя, от новых встреч к старым: по одной последней анкете на встречу,
// без анкет, сообщение о которых не удалось отправить.
func (s *Store) AttendedSurveys(ctx context.Context, userID int64) ([]AttendedSurvey, error) {
	var list []AttendedSurvey
	err := selectSelect(ctx, s.db, &list, squirrel.Select("f.id", "f.state", "m.starts_at", "m.title").
		Column("EXISTS (SELECT 1 FROM survey_response sr WHERE sr.survey_id = f.id AND sr.user_tg_id = ?) AS answered", userID).
		From("feedback_survey f").
		Join("meeting m ON m.id = f.meeting_id").
		Where(`f.id = (SELECT MAX(last.id) FROM feedback_survey last
			WHERE last.meeting_id = f.meeting_id AND last.close_reason <> 'delivery_failed')`).
		Where(`EXISTS (SELECT 1 FROM attendance_mark a
			WHERE a.user_tg_id = ? AND a.state = 'yes' AND a.round_id = (
				SELECT MAX(r.id) FROM rsvp_round r
				WHERE r.meeting_id = f.meeting_id AND r.state IN ('open', 'closed')))`, userID).
		OrderBy("m.starts_at DESC", "f.id DESC"))
	return list, err
}

// SurveysPage возвращает анкеты от новых к старым.
func (s *Store) SurveysPage(ctx context.Context, limit, offset int) ([]FeedbackSurvey, error) {
	var list []FeedbackSurvey
	err := selectSelect(ctx, s.db, &list, squirrel.Select(surveyColumns...).
		From("feedback_survey").
		OrderBy("id DESC").
		Limit(uint64(limit)).
		Offset(uint64(offset)))
	return list, err
}

// CountSurveys возвращает число анкет.
func (s *Store) CountSurveys(ctx context.Context) (int64, error) {
	var count int64
	err := getSelect(ctx, s.db, &count, squirrel.Select("COUNT(*)").From("feedback_survey"))
	return count, err
}

// SurveyQuestions возвращает снимок вопросов анкеты.
func (s *Store) SurveyQuestions(ctx context.Context, surveyID int64) ([]SurveyQuestion, error) {
	var list []SurveyQuestion
	err := selectSelect(ctx, s.db, &list, squirrel.Select(surveyQuestionColumns...).
		From("survey_question").
		Where(squirrel.Eq{"survey_id": surveyID}).
		OrderBy("position"))
	return list, err
}

// SurveyOptions возвращает варианты вопроса.
func (s *Store) SurveyOptions(ctx context.Context, questionID int64) ([]SurveyOption, error) {
	var list []SurveyOption
	err := selectSelect(ctx, s.db, &list, squirrel.Select(surveyOptionColumns...).
		From("survey_option").
		Where(squirrel.Eq{"question_id": questionID}).
		OrderBy("position"))
	return list, err
}

// SurveyOptionsForSurvey возвращает все варианты анкеты по порядку вопросов.
func (s *Store) SurveyOptionsForSurvey(ctx context.Context, surveyID int64) ([]SurveyOption, error) {
	var list []SurveyOption
	err := selectSelect(ctx, s.db, &list, squirrel.Select(
		"o.id", "o.question_id", "o.position", "o.topic_id", "o.text").
		From("survey_option o").
		Join("survey_question q ON q.id = o.question_id").
		Where(squirrel.Eq{"q.survey_id": surveyID}).
		OrderBy("q.position, o.position"))
	return list, err
}

// SurveyResponseForUser возвращает ответ пользователя на анкету.
func (s *Store) SurveyResponseForUser(ctx context.Context, surveyID, userID int64) (SurveyResponse, error) {
	var response SurveyResponse
	err := getSelect(ctx, s.db, &response, squirrel.Select(surveyResponseColumns...).
		From("survey_response").
		Where(squirrel.Eq{"survey_id": surveyID, "user_tg_id": userID}))
	return response, err
}

// SurveyResponse возвращает ответ по идентификатору с профилем участника.
func (s *Store) SurveyResponse(ctx context.Context, id int64) (SurveyResponseView, error) {
	var response SurveyResponseView
	err := getSelect(ctx, s.db, &response, squirrel.Select(
		"r.id", "r.survey_id", "r.user_tg_id", "r.rating", "r.comment", "r.submitted_at",
		"u.first_name", "u.last_name", "u.username").
		From("survey_response r").
		Join("club_user u ON u.tg_id = r.user_tg_id").
		Where(squirrel.Eq{"r.id": id}))
	return response, err
}

// SurveyResponsesPage возвращает ответы анкеты от старых к новым.
func (s *Store) SurveyResponsesPage(ctx context.Context, surveyID int64, limit, offset int) ([]SurveyResponseView, error) {
	var list []SurveyResponseView
	err := selectSelect(ctx, s.db, &list, squirrel.Select(
		"r.id", "r.survey_id", "r.user_tg_id", "r.rating", "r.comment", "r.submitted_at",
		"u.first_name", "u.last_name", "u.username").
		From("survey_response r").
		Join("club_user u ON u.tg_id = r.user_tg_id").
		Where(squirrel.Eq{"r.survey_id": surveyID}).
		OrderBy("r.submitted_at, r.id").
		Limit(uint64(limit)).
		Offset(uint64(offset)))
	return list, err
}

// CountSurveyResponses возвращает число ответов анкеты.
func (s *Store) CountSurveyResponses(ctx context.Context, surveyID int64) (int64, error) {
	var count int64
	err := getSelect(ctx, s.db, &count, squirrel.Select("COUNT(*)").
		From("survey_response").
		Where(squirrel.Eq{"survey_id": surveyID}))
	return count, err
}

// ResponseOptions возвращает выбранные варианты ответа.
func (s *Store) ResponseOptions(ctx context.Context, responseID int64) ([]SurveyOption, error) {
	var list []SurveyOption
	err := selectSelect(ctx, s.db, &list, squirrel.Select(
		"o.id", "o.question_id", "o.position", "o.topic_id", "o.text").
		From("response_option ro").
		Join("survey_option o ON o.id = ro.option_id").
		Where(squirrel.Eq{"ro.response_id": responseID}).
		OrderBy("o.position"))
	return list, err
}

// MeetingAttended сообщает, есть ли у пользователя действующая отметка «Буду»
// в последнем актуальном раунде встречи.
func (s *Store) MeetingAttended(ctx context.Context, meetingID, userID int64) (bool, error) {
	return meetingAttended(ctx, s.db, meetingID, userID)
}

func meetingAttended(ctx context.Context, q reader, meetingID, userID int64) (bool, error) {
	round, err := latestValidRSVPRound(ctx, q, meetingID)
	if ErrNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var count int64
	if err := getSelect(ctx, q, &count, squirrel.Select("COUNT(*)").
		From("attendance_mark").
		Where(squirrel.Eq{"round_id": round.ID, "user_tg_id": userID, "state": "yes"})); err != nil {
		return false, err
	}
	return count > 0, nil
}

// SaveSurveyResponse атомарно сохраняет полный ответ и выбранные темы.
func (s *Store) SaveSurveyResponse(ctx context.Context, response SurveyResponse, optionIDs []int64, now int64, audit AuditEntry) (SurveyResponse, error) {
	if response.Rating.Valid && (response.Rating.Int64 < 1 || response.Rating.Int64 > 10) {
		return SurveyResponse{}, ErrSurveyRatingInvalid
	}
	unique := make([]int64, 0, len(optionIDs))
	seen := map[int64]bool{}
	for _, id := range optionIDs {
		if id <= 0 {
			return SurveyResponse{}, ErrSurveyOptionsInvalid
		}
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return SurveyResponse{}, ErrSurveyOptionsInvalid
	}

	err := s.inTx(ctx, func(tx *sqlx.Tx) error {
		var survey FeedbackSurvey
		if err := getSelect(ctx, tx, &survey, squirrel.Select(surveyColumns...).
			From("feedback_survey").
			Where(squirrel.Eq{"id": response.SurveyID})); err != nil {
			return err
		}
		if survey.State != "open" {
			return ErrSurveyClosed
		}

		var existing int64
		if err := getSelect(ctx, tx, &existing, squirrel.Select("COUNT(*)").
			From("survey_response").
			Where(squirrel.Eq{"survey_id": response.SurveyID, "user_tg_id": response.UserTGID})); err != nil {
			return err
		}
		if existing > 0 {
			return ErrSurveyAlreadyAnswered
		}

		attended, err := meetingAttended(ctx, tx, survey.MeetingID, response.UserTGID)
		if err != nil {
			return err
		}
		if !attended {
			return ErrSurveyAttendanceRequired
		}

		var validCount int64
		if err := getSelect(ctx, tx, &validCount, squirrel.Select("COUNT(*)").
			From("survey_option o").
			Join("survey_question q ON q.id = o.question_id").
			Where(squirrel.Eq{"q.survey_id": response.SurveyID, "q.type": "topics"}).
			Where(squirrel.Eq{"o.id": unique})); err != nil {
			return err
		}
		if validCount != int64(len(unique)) {
			return ErrSurveyOptionsInvalid
		}

		response.SubmittedAt = now
		id, err := insertRow(ctx, tx, "survey_response", map[string]any{
			"survey_id":    response.SurveyID,
			"user_tg_id":   response.UserTGID,
			"rating":       nullInt64(response.Rating),
			"comment":      response.Comment,
			"submitted_at": response.SubmittedAt,
		})
		if err != nil {
			return err
		}
		response.ID = id
		for _, optionID := range unique {
			if _, err := insertRow(ctx, tx, "response_option", map[string]any{
				"response_id": response.ID,
				"option_id":   optionID,
			}); err != nil {
				return err
			}
		}

		audit.EntityType = "survey_response"
		audit.EntityID = response.ID
		if audit.Action == "" {
			audit.Action = "survey.response_submitted"
		}
		audit.Details = mergeDetails(audit.Details, map[string]any{
			"survey_id":  response.SurveyID,
			"user_tg_id": response.UserTGID,
			"options":    len(unique),
		})
		return addAudit(ctx, tx, audit)
	})
	if err != nil {
		return SurveyResponse{}, err
	}
	return response, nil
}

// CloseSurvey закрывает открытую анкету. Повторное закрытие идемпотентно.
func (s *Store) CloseSurvey(ctx context.Context, id int64, reason string, now int64, audit AuditEntry) (bool, error) {
	closed := false
	err := s.inTx(ctx, func(tx *sqlx.Tx) error {
		var survey FeedbackSurvey
		if err := getSelect(ctx, tx, &survey, squirrel.Select(surveyColumns...).
			From("feedback_survey").
			Where(squirrel.Eq{"id": id})); err != nil {
			return err
		}
		if survey.State == "closed" {
			return nil
		}
		if err := updateRow(ctx, tx, "feedback_survey", id, map[string]any{
			"state":        "closed",
			"closed_at":    now,
			"close_reason": reason,
		}); err != nil {
			return err
		}
		audit.EntityType = "feedback_survey"
		audit.EntityID = id
		if audit.Action == "" {
			audit.Action = "survey.closed"
		}
		if err := addAudit(ctx, tx, audit); err != nil {
			return err
		}
		closed = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return closed, nil
}

// SetSurveyMessage сохраняет идентификаторы отправленного сообщения со ссылкой.
func (s *Store) SetSurveyMessage(ctx context.Context, id, chatID, messageID int64) error {
	return updateRow(ctx, s.db, "feedback_survey", id, map[string]any{
		"tg_chat_id":    chatID,
		"tg_message_id": messageID,
	})
}

// SurveyTopicSummary — обезличенное число выборов темы.
type SurveyTopicSummary struct {
	OptionID int64
	Text     string
	Count    int64
}

// SurveySummary — производная обезличенная сводка анкеты.
type SurveySummary struct {
	Available     bool
	Topics        []SurveyTopicSummary
	RatingAverage float64
	Responses     int64
	Attendees     int64
}

// SurveySummary возвращает сводку для участников: до порога раскрытия в ней
// нет ни тем, ни оценки.
func (s *Store) SurveySummary(ctx context.Context, surveyID int64) (SurveySummary, error) {
	summary, err := s.SurveyResults(ctx, surveyID)
	if err != nil {
		return SurveySummary{}, err
	}
	if !summary.Available {
		summary.Topics = nil
		summary.RatingAverage = 0
	}
	return summary, nil
}

// SurveyComments возвращает ответы анкеты с непустым комментарием от старых к новым.
func (s *Store) SurveyComments(ctx context.Context, surveyID int64) ([]SurveyResponseView, error) {
	var list []SurveyResponseView
	err := selectSelect(ctx, s.db, &list, squirrel.Select(
		"r.id", "r.survey_id", "r.user_tg_id", "r.rating", "r.comment", "r.submitted_at",
		"u.first_name", "u.last_name", "u.username").
		From("survey_response r").
		Join("club_user u ON u.tg_id = r.user_tg_id").
		Where(squirrel.Eq{"r.survey_id": surveyID}).
		Where("TRIM(r.comment) <> ''").
		OrderBy("r.submitted_at, r.id"))
	return list, err
}

// SurveyResults считает агрегаты для администраторов независимо от порога.
// Available показывает, раскрыта ли сводка участникам.
func (s *Store) SurveyResults(ctx context.Context, surveyID int64) (SurveySummary, error) {
	var survey FeedbackSurvey
	if err := getSelect(ctx, s.db, &survey, squirrel.Select(surveyColumns...).
		From("feedback_survey").
		Where(squirrel.Eq{"id": surveyID})); err != nil {
		return SurveySummary{}, err
	}
	responses, err := s.CountSurveyResponses(ctx, surveyID)
	if err != nil {
		return SurveySummary{}, err
	}
	summary := SurveySummary{Responses: responses}

	round, err := s.LatestValidRSVPRound(ctx, survey.MeetingID)
	if err != nil && !ErrNoRows(err) {
		return SurveySummary{}, err
	}
	if err == nil {
		attendees, err := s.RoundYesCount(ctx, round.ID)
		if err != nil {
			return SurveySummary{}, err
		}
		summary.Attendees = attendees
	}
	threshold := (summary.Attendees + 1) / 2
	summary.Available = summary.Attendees > 0 && responses >= threshold

	var topics []struct {
		ID    int64  `db:"id"`
		Text  string `db:"text"`
		Count int64  `db:"cnt"`
	}
	// Сводка требует коррелированный подсчёт по каждому варианту.
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.id AS id, o.text AS text,
		       (SELECT COUNT(*) FROM response_option ro
		        JOIN survey_response r ON r.id = ro.response_id
		        WHERE ro.option_id = o.id AND r.survey_id = ?) AS cnt
		FROM survey_option o
		JOIN survey_question q ON q.id = o.question_id
		WHERE q.survey_id = ? AND q.type = 'topics'
		ORDER BY q.position, o.position`, surveyID, surveyID)
	if err != nil {
		return SurveySummary{}, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var row struct {
			ID    int64  `db:"id"`
			Text  string `db:"text"`
			Count int64  `db:"cnt"`
		}
		if err := rows.Scan(&row.ID, &row.Text, &row.Count); err != nil {
			return SurveySummary{}, err
		}
		topics = append(topics, row)
	}
	if err := rows.Err(); err != nil {
		return SurveySummary{}, err
	}
	for _, topic := range topics {
		summary.Topics = append(summary.Topics, SurveyTopicSummary{
			OptionID: topic.ID,
			Text:     topic.Text,
			Count:    topic.Count,
		})
	}

	var average sql.NullFloat64
	if err := getSelect(ctx, s.db, &average, squirrel.Select("AVG(rating)").
		From("survey_response").
		Where(squirrel.Eq{"survey_id": surveyID}).
		Where("rating IS NOT NULL")); err != nil {
		return SurveySummary{}, err
	}
	if average.Valid {
		summary.RatingAverage = average.Float64
	}
	return summary, nil
}

// PastMeetings возвращает прошедшие неотменённые встречи от новых к старым.
func (s *Store) PastMeetings(ctx context.Context, now int64, limit int) ([]Meeting, error) {
	var list []Meeting
	err := selectSelect(ctx, s.db, &list, squirrel.Select(meetingColumns...).
		From("meeting").
		Where(squirrel.Eq{"status": "scheduled"}).
		Where(squirrel.LtOrEq{"starts_at": now}).
		OrderBy("starts_at DESC").
		Limit(uint64(limit)))
	return list, err
}
