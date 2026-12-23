package bot

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot/models"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

const surveyPageSize = 6

// surveysMenu показывает прошедшие встречи и вход к списку анкет.
func (s *Service) surveysMenu(ctx context.Context, chatID int64) {
	meetings, err := s.store.PastMeetings(ctx, s.now().Unix(), 10)
	if err != nil {
		s.failDB(ctx, "past_meetings", err)
		s.sendCommonErrorCause(ctx, chatID, err)
		return
	}
	heading, ok := s.render(ctx, "bot.survey.menu", nil)
	if !ok {
		return
	}
	var rows [][]telegram.Button
	for _, meeting := range meetings {
		label, ok := s.render(ctx, "bot.survey.meeting_item", map[string]any{
			"Date":   texts.Date(meetingStart(meeting)),
			"Topics": shortTopics(ctx, s, meeting.ID),
		})
		if !ok {
			return
		}
		row := []telegram.Button{{
			Text: truncate(label.Text, 60),
			Data: fmt.Sprintf(cbSurveyLaunch+"%d", meeting.ID),
		}}
		if round, err := s.store.LatestRSVPRound(ctx, meeting.ID); err == nil {
			if round.State == "open" || round.State == "closed" {
				rsvpText, ok := s.button(ctx, "bot.btn.rsvp")
				if !ok {
					return
				}
				row = append(row, telegram.Button{
					Text: rsvpText,
					Data: fmt.Sprintf(cbRSVPList+"%d", meeting.ID),
				})
			}
		} else if !store.ErrNoRows(err) {
			s.failDB(ctx, "latest_rsvp_round", err)
			return
		}
		rows = append(rows, row)
	}
	responses, ok := s.button(ctx, "bot.btn.survey_responses")
	if !ok {
		return
	}
	rows = append(rows, []telegram.Button{{Text: responses, Data: cbSurveyList}})

	text := heading.Text
	if len(meetings) == 0 {
		empty, ok := s.render(ctx, "bot.survey.empty", nil)
		if !ok {
			return
		}
		text += "\n\n" + empty.Text
	}
	if _, err := s.tg.SendMessage(ctx, chatID, text, telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: rows}}); err != nil {
		s.failTelegram(ctx, "send_survey_menu", err)
	}
}

func shortTopics(ctx context.Context, s *Service, meetingID int64) string {
	topics, err := s.store.Topics(ctx, meetingID)
	if err != nil || len(topics) == 0 {
		return "—"
	}
	return truncate(texts.TopicsShort(topicTexts(topics)), 80)
}

// handleSurveyCallback маршрутизирует кнопки административных анкет. Права
// администратора уже проверены общим обработчиком callback.
func (s *Service) handleSurveyCallback(ctx context.Context, user models.User, data string) error {
	switch {
	case data == cbSurveyList:
		return s.surveyList(ctx, user.ID)
	case data == cbSurveyMenu:
		s.surveysMenu(ctx, user.ID)
		return nil
	case strings.HasPrefix(data, cbSurveyLaunch):
		id, ok := callbackID(data, cbSurveyLaunch)
		if !ok {
			return nil
		}
		return s.launchSurvey(ctx, user, id)
	case strings.HasPrefix(data, cbSurveyOpen):
		id, ok := callbackID(data, cbSurveyOpen)
		if !ok {
			return nil
		}
		return s.surveyCard(ctx, user.ID, id)
	case strings.HasPrefix(data, cbSurveyResults):
		surveyID, offset, ok := callbackPair(data, cbSurveyResults)
		if !ok {
			return nil
		}
		return s.surveyResponses(ctx, user.ID, surveyID, int(offset))
	case strings.HasPrefix(data, cbSurveyAnswer):
		id, ok := callbackID(data, cbSurveyAnswer)
		if !ok {
			return nil
		}
		return s.surveyResponseCard(ctx, user.ID, id)
	default:
		return nil
	}
}

// launchSurvey фиксирует снимок вопросов и отправляет в клубный чат сообщение
// с Direct Link Mini App. Предыдущая открытая анкета закрывается атомарно.
func (s *Service) launchSurvey(ctx context.Context, user models.User, meetingID int64) error {
	who := actorFromUser(user)
	now := s.now().Unix()
	meeting, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		if store.ErrNoRows(err) {
			s.sendKey(ctx, user.ID, "bot.survey.not_found", nil, telegram.Markup{})
			return nil
		}
		return fmt.Errorf("load meeting: %w", err)
	}
	if meeting.Status != "scheduled" || meeting.StartsAt > now {
		s.sendKey(ctx, user.ID, "bot.survey.not_found", nil, telegram.Markup{})
		return nil
	}
	topics, err := s.store.Topics(ctx, meetingID)
	if err != nil {
		return fmt.Errorf("load topics: %w", err)
	}
	if len(topics) == 0 {
		s.sendKey(ctx, user.ID, "bot.survey.no_topics", nil, telegram.Markup{})
		return nil
	}
	if existing, err := s.store.SurveyByMeeting(ctx, meetingID); err == nil && existing.State == "open" {
		s.sendKey(ctx, user.ID, "bot.survey.already_open", nil, telegram.Markup{})
		return nil
	} else if err != nil && !store.ErrNoRows(err) {
		return fmt.Errorf("load survey by meeting: %w", err)
	}
	// Отвечают только участники с отметкой «Буду»: без них анкета бесполезна и
	// зря закрыла бы предыдущую.
	attendees := int64(0)
	round, err := s.store.LatestValidRSVPRound(ctx, meetingID)
	switch {
	case err == nil:
		if attendees, err = s.store.RoundYesCount(ctx, round.ID); err != nil {
			return fmt.Errorf("count attendees: %w", err)
		}
	case !store.ErrNoRows(err):
		return fmt.Errorf("load rsvp round: %w", err)
	}
	if attendees == 0 {
		s.sendKey(ctx, user.ID, "bot.survey.no_attendees", nil, telegram.Markup{})
		return nil
	}
	if s.clubChatID == 0 {
		s.sendCommonError(ctx, user.ID)
		return nil
	}
	if s.botUsername == "" {
		s.notifyFailure(ctx, "survey.launch", fmt.Errorf("bot username is not configured"), 1, "configure_bot_username", "meeting_id", meetingID)
		s.sendCommonError(ctx, user.ID)
		return nil
	}

	topicsLabel, ok := s.render(ctx, "site.miniapp.survey.topics_label", nil)
	if !ok {
		return nil
	}
	ratingLabel, ok := s.render(ctx, "site.miniapp.survey.rating_label", nil)
	if !ok {
		return nil
	}
	commentLabel, ok := s.render(ctx, "site.miniapp.survey.comment_label", nil)
	if !ok {
		return nil
	}
	questions := []store.SurveyQuestion{
		{Position: 1, Type: "topics", Text: topicsLabel.Text, Required: 1},
		{Position: 2, Type: "rating", Text: ratingLabel.Text, MinRating: sql.NullInt64{Int64: 1, Valid: true}, MaxRating: sql.NullInt64{Int64: 10, Valid: true}, Required: 1},
		{Position: 3, Type: "comment", Text: commentLabel.Text, Required: 0},
	}
	options := make([][]store.SurveyOption, len(questions))
	for i, topic := range topics {
		options[0] = append(options[0], store.SurveyOption{
			Position: int64(i + 1),
			TopicID:  sql.NullInt64{Int64: topic.ID, Valid: true},
			Text:     topic.Text,
		})
	}
	survey, err := s.store.CreateSurvey(ctx, store.FeedbackSurvey{
		MeetingID: meetingID,
		CreatedBy: user.ID,
	}, questions, options, now, auditEntry(who, "survey.created", "feedback_survey", 0, map[string]any{
		"meeting_id": meetingID,
		"topics":     len(topics),
	}))
	if err != nil {
		return fmt.Errorf("create survey: %w", err)
	}

	message, ok := s.render(ctx, "survey.chat.message", map[string]any{
		"Date":  texts.Date(meetingStart(meeting)),
		"Title": strings.TrimSpace(meeting.Title),
	})
	if !ok {
		_ = s.closeSurveyAfterFailure(ctx, survey.ID)
		return nil
	}
	button, ok := s.button(ctx, "survey.chat.button")
	if !ok {
		_ = s.closeSurveyAfterFailure(ctx, survey.ID)
		return nil
	}
	link := fmt.Sprintf("https://t.me/%s?startapp=survey_%d", s.botUsername, survey.ID)
	sent, err := s.tg.SendGroupURLMessage(ctx, s.clubChatID, message.Text, button, link)
	if err != nil {
		errID := s.notifyFailure(ctx, "survey.send_link", err, 1, "survey_closed_delivery_failed", "survey_id", survey.ID, "meeting_id", meetingID)
		linkAudit := auditEntry(who, "survey.link_failed", "feedback_survey", survey.ID, map[string]any{
			"meeting_id": meetingID,
			"error_id":   errID,
		})
		if auditErr := s.store.RecordAudit(ctx, linkAudit); auditErr != nil {
			logx.Fail(ctx, s.store, "survey.audit_link_failed", auditErr, "survey_id", survey.ID, "attempts", 1, "recovery_state", "survey_closed_audit_error")
		}
		_ = s.closeSurveyAfterFailure(ctx, survey.ID)
		s.sendKey(ctx, user.ID, "bot.survey.launch_failed", nil, telegram.Markup{})
		return nil
	}
	if err := s.store.SetSurveyMessage(ctx, survey.ID, s.clubChatID, sent.ID); err != nil {
		s.notifyFailure(ctx, "survey.save_message", err, 1, "survey_open_message_id_missing", "survey_id", survey.ID)
	}
	linkAudit := auditEntry(who, "survey.link_sent", "feedback_survey", survey.ID, map[string]any{
		"meeting_id": meetingID,
		"message_id": sent.ID,
	})
	if err := s.store.RecordAudit(ctx, linkAudit); err != nil {
		s.notifyFailure(ctx, "survey.audit_link", err, 1, "survey_open_audit_error", "survey_id", survey.ID)
	}
	logx.From(ctx).Info("survey.launched", "survey_id", survey.ID, "meeting_id", meetingID, "message_id", sent.ID)

	// Анкета уже в чате: сбой закрепления её не закрывает.
	if err := s.tg.PinChatMessage(ctx, s.clubChatID, sent.ID); err != nil {
		s.notifyFailure(ctx, "survey.pin_message", err, 1, "survey_open_pin_failed", "survey_id", survey.ID, "message_id", sent.ID)
	} else {
		logx.From(ctx).Info("survey.message_pinned", "survey_id", survey.ID, "message_id", sent.ID)
	}
	s.sendKey(ctx, user.ID, "bot.survey.launched", map[string]any{"SurveyID": survey.ID}, telegram.Markup{})
	return nil
}

func (s *Service) closeSurveyAfterFailure(ctx context.Context, surveyID int64) error {
	_, err := s.store.CloseSurvey(ctx, surveyID, "delivery_failed", s.now().Unix(), store.AuditEntry{
		Action:     "survey.closed",
		EntityType: "feedback_survey",
		EntityID:   surveyID,
		ActorType:  "system",
		Details:    `{"reason":"delivery_failed"}`,
	})
	return err
}

// surveyList показывает все анкеты с числом ответов.
func (s *Service) surveyList(ctx context.Context, chatID int64) error {
	surveys, err := s.store.SurveysPage(ctx, 10, 0)
	if err != nil {
		return fmt.Errorf("list surveys: %w", err)
	}
	if len(surveys) == 0 {
		s.sendKey(ctx, chatID, "bot.survey.empty_list", nil, telegram.Markup{})
		return nil
	}
	heading, ok := s.render(ctx, "bot.survey.list_heading", nil)
	if !ok {
		return nil
	}
	var rows [][]telegram.Button
	for _, survey := range surveys {
		meeting, err := s.store.Meeting(ctx, survey.MeetingID)
		if err != nil {
			continue
		}
		count, err := s.store.CountSurveyResponses(ctx, survey.ID)
		if err != nil {
			continue
		}
		label, ok := s.render(ctx, "bot.survey.list_item", map[string]any{
			"ID":    survey.ID,
			"Date":  texts.Date(meetingStart(meeting)),
			"Count": count,
		})
		if !ok {
			return nil
		}
		rows = append(rows, []telegram.Button{{
			Text: truncate(label.Text, 60),
			Data: fmt.Sprintf(cbSurveyOpen+"%d", survey.ID),
		}})
	}
	back, ok := s.button(ctx, "bot.btn.back")
	if ok {
		rows = append(rows, []telegram.Button{{Text: back, Data: cbSurveyMenu}})
	}
	if _, err := s.tg.SendMessage(ctx, chatID, heading.Text, telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: rows}}); err != nil {
		return fmt.Errorf("send survey list: %w", err)
	}
	return nil
}

// surveyCard показывает сводку анкеты и вход к ответам.
func (s *Service) surveyCard(ctx context.Context, chatID, surveyID int64) error {
	survey, err := s.store.Survey(ctx, surveyID)
	if err != nil {
		if store.ErrNoRows(err) {
			s.sendKey(ctx, chatID, "bot.survey.not_found", nil, telegram.Markup{})
			return nil
		}
		return fmt.Errorf("load survey: %w", err)
	}
	meeting, err := s.store.Meeting(ctx, survey.MeetingID)
	if err != nil {
		return fmt.Errorf("load survey meeting: %w", err)
	}
	count, err := s.store.CountSurveyResponses(ctx, surveyID)
	if err != nil {
		return fmt.Errorf("count survey responses: %w", err)
	}
	statusKey := "bot.survey.status.closed"
	if survey.State == "open" {
		statusKey = "bot.survey.status.open"
	}
	status, ok := s.render(ctx, statusKey, nil)
	if !ok {
		return nil
	}
	card, ok := s.render(ctx, "bot.survey.card", map[string]any{
		"ID":     survey.ID,
		"Date":   texts.Date(meetingStart(meeting)),
		"Status": status.Text,
		"Count":  count,
	})
	if !ok {
		return nil
	}
	text := card.Text
	if count > 0 {
		results, ok, err := s.surveyResults(ctx, surveyID)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		text += "\n\n" + results
	}
	responses, ok := s.button(ctx, "bot.btn.survey_responses")
	if !ok {
		return nil
	}
	back, ok := s.button(ctx, "bot.btn.back")
	if !ok {
		return nil
	}
	rows := [][]telegram.Button{
		{{Text: responses, Data: fmt.Sprintf("%s%d:0", cbSurveyResults, survey.ID)}},
		{{Text: back, Data: cbSurveyList}},
	}
	if err := s.sendMessageChunks(ctx, chatID, text, telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: rows}}); err != nil {
		return fmt.Errorf("send survey card: %w", err)
	}
	return nil
}

// surveyResults собирает итоги для администратора: оценку, голоса по темам и
// комментарии с именами. Порог раскрытия участникам здесь не действует.
func (s *Service) surveyResults(ctx context.Context, surveyID int64) (string, bool, error) {
	results, err := s.store.SurveyResults(ctx, surveyID)
	if err != nil {
		return "", false, fmt.Errorf("load survey results: %w", err)
	}
	comments, err := s.store.SurveyComments(ctx, surveyID)
	if err != nil {
		return "", false, fmt.Errorf("load survey comments: %w", err)
	}
	sort.SliceStable(results.Topics, func(i, j int) bool {
		return results.Topics[i].Count > results.Topics[j].Count
	})
	topicLines := make([]string, 0, len(results.Topics))
	for _, topic := range results.Topics {
		topicLines = append(topicLines, fmt.Sprintf("%d — %s", topic.Count, topic.Text))
	}
	commentLines := make([]string, 0, len(comments))
	for _, comment := range comments {
		commentLines = append(commentLines, responseName(comment)+": "+strings.TrimSpace(comment.Comment))
	}
	out, ok := s.render(ctx, "bot.survey.results", map[string]any{
		"Rating":    strconv.FormatFloat(results.RatingAverage, 'f', 1, 64),
		"Attendees": results.Attendees,
		"Topics":    strings.Join(topicLines, "\n"),
		"Comments":  strings.Join(commentLines, "\n\n"),
	})
	return out.Text, ok, nil
}

// surveyResponses показывает страницу ответов анкеты.
func (s *Service) surveyResponses(ctx context.Context, chatID, surveyID int64, offset int) error {
	survey, err := s.store.Survey(ctx, surveyID)
	if err != nil {
		if store.ErrNoRows(err) {
			s.sendKey(ctx, chatID, "bot.survey.not_found", nil, telegram.Markup{})
			return nil
		}
		return fmt.Errorf("load survey: %w", err)
	}
	count, err := s.store.CountSurveyResponses(ctx, surveyID)
	if err != nil {
		return fmt.Errorf("count survey responses: %w", err)
	}
	heading, ok := s.render(ctx, "bot.survey.responses_heading", map[string]any{
		"ID":    survey.ID,
		"Count": count,
	})
	if !ok {
		return nil
	}
	if count == 0 {
		empty, ok := s.render(ctx, "bot.survey.responses_empty", nil)
		if !ok {
			return nil
		}
		back, ok := s.button(ctx, "bot.btn.back")
		if !ok {
			return nil
		}
		rows := [][]telegram.Button{{{Text: back, Data: fmt.Sprintf("%s%d", cbSurveyOpen, surveyID)}}}
		_, err := s.tg.SendMessage(ctx, chatID, heading.Text+"\n\n"+empty.Text, telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: rows}})
		if err != nil {
			return fmt.Errorf("send survey responses: %w", err)
		}
		return nil
	}
	if offset < 0 {
		offset = 0
	}
	responses, err := s.store.SurveyResponsesPage(ctx, surveyID, surveyPageSize, offset)
	if err != nil {
		return fmt.Errorf("load survey responses: %w", err)
	}
	var rows [][]telegram.Button
	for _, response := range responses {
		label, ok := s.render(ctx, "bot.survey.response_item", map[string]any{
			"Name": responseName(response),
			"Date": texts.Date(time.Unix(response.SubmittedAt, 0).In(texts.Location())),
		})
		if !ok {
			return nil
		}
		rows = append(rows, []telegram.Button{{
			Text: truncate(label.Text, 60),
			Data: fmt.Sprintf("%s%d", cbSurveyAnswer, response.ID),
		}})
	}
	var paging []telegram.Button
	if offset > 0 {
		prev, ok := s.button(ctx, "bot.btn.prev")
		if !ok {
			return nil
		}
		previous := offset - surveyPageSize
		if previous < 0 {
			previous = 0
		}
		paging = append(paging, telegram.Button{Text: prev, Data: fmt.Sprintf("%s%d:%d", cbSurveyResults, surveyID, previous)})
	}
	if offset+len(responses) < int(count) {
		next, ok := s.button(ctx, "bot.btn.next")
		if !ok {
			return nil
		}
		paging = append(paging, telegram.Button{Text: next, Data: fmt.Sprintf("%s%d:%d", cbSurveyResults, surveyID, offset+surveyPageSize)})
	}
	if len(paging) > 0 {
		rows = append(rows, paging)
	}
	back, ok := s.button(ctx, "bot.btn.back")
	if ok {
		rows = append(rows, []telegram.Button{{Text: back, Data: fmt.Sprintf("%s%d", cbSurveyOpen, surveyID)}})
	}
	if _, err := s.tg.SendMessage(ctx, chatID, heading.Text, telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: rows}}); err != nil {
		return fmt.Errorf("send survey responses: %w", err)
	}
	return nil
}

// surveyResponseCard показывает полный индивидуальный ответ только в личном чате.
func (s *Service) surveyResponseCard(ctx context.Context, chatID, responseID int64) error {
	response, err := s.store.SurveyResponse(ctx, responseID)
	if err != nil {
		if store.ErrNoRows(err) {
			s.sendKey(ctx, chatID, "bot.survey.not_found", nil, telegram.Markup{})
			return nil
		}
		return fmt.Errorf("load survey response: %w", err)
	}
	options, err := s.store.ResponseOptions(ctx, responseID)
	if err != nil {
		return fmt.Errorf("load response options: %w", err)
	}
	topicLines := make([]string, 0, len(options))
	for _, option := range options {
		topicLines = append(topicLines, option.Text)
	}
	topicsText := "—"
	if len(topicLines) > 0 {
		topicsText = strings.Join(topicLines, "\n")
	}
	ratingText := "—"
	if response.Rating.Valid {
		ratingText = strconv.FormatInt(response.Rating.Int64, 10)
	}
	comment := response.Comment
	if strings.TrimSpace(comment) == "" {
		comment = "—"
	}
	card, ok := s.render(ctx, "bot.survey.response_card", map[string]any{
		"ID":      response.ID,
		"Name":    responseName(response),
		"Date":    texts.Date(time.Unix(response.SubmittedAt, 0).In(texts.Location())),
		"Topics":  topicsText,
		"Rating":  ratingText,
		"Comment": comment,
	})
	if !ok {
		return nil
	}
	back, ok := s.button(ctx, "bot.btn.back")
	if !ok {
		return nil
	}
	markup := telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: [][]telegram.Button{{
		{Text: back, Data: fmt.Sprintf("%s%d:0", cbSurveyResults, response.SurveyID)},
	}}}}
	if err := s.sendMessageChunks(ctx, chatID, card.Text, markup); err != nil {
		return fmt.Errorf("send survey response card: %w", err)
	}
	return nil
}

func responseName(response store.SurveyResponseView) string {
	name := strings.TrimSpace(response.FirstName + " " + response.LastName)
	if name == "" {
		name = response.Username
	}
	if name == "" {
		name = fmt.Sprintf("%d", response.UserTGID)
	}
	return name
}
