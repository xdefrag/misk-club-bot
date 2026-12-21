package bot

import (
	"context"
	"fmt"
	"strings"

	"github.com/go-telegram/bot/models"

	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

func (s *Service) handleMessage(ctx context.Context, msg *models.Message) error {
	if msg.Chat.Type != models.ChatTypePrivate {
		return nil
	}
	if msg.From == nil {
		return nil
	}
	user := *msg.From
	if err := s.store.SaveUser(ctx, s.clubUser(user)); err != nil {
		return fmt.Errorf("save user: %w", err)
	}

	text := strings.TrimSpace(msg.Text)
	if payload, ok := startPayload(text); ok {
		return s.handleStart(ctx, user, payload)
	}

	admin, err := s.isAdmin(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("get chat administrators: %w", err)
	}
	if !admin {
		return s.handleVisitorMessage(ctx, user, text)
	}

	cancelText, _ := s.button(ctx, "bot.btn.cancel")
	if text != "" && text == cancelText {
		if err := s.resetDialog(ctx, user.ID); err != nil {
			return err
		}
		s.sendKey(ctx, user.ID, "bot.common.cancelled", nil, telegram.Markup{})
		s.mainMenu(ctx, user.ID, actorFromUser(user))
		return nil
	}

	state, err := s.store.Dialog(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("load dialog: %w", err)
	}

	if state.Flow == "meeting" && (state.Step == "illustration" || state.Step == "tg_poster" || state.Step == "poster") && (len(msg.Photo) > 0 || msg.Document != nil) {
		return s.handlePhotoInput(ctx, user, state, msg)
	}
	if state.Flow == "application_review" && state.Step == "reject_reason" && text == "" {
		s.sendInputKey(ctx, user.ID, "bot.app.reason_required", nil)
		return nil
	}
	if text != "" && state.Step != "" {
		return s.handleTextInput(ctx, user, state, text)
	}
	if text == "" {
		return nil
	}

	newText, _ := s.button(ctx, "bot.menu.new_meeting")
	nextText, _ := s.button(ctx, "bot.menu.next_meeting")
	applicationsText, _ := s.button(ctx, "bot.menu.applications")
	surveysText, _ := s.button(ctx, "bot.menu.surveys")
	switch text {
	case newText:
		if err := s.startNewMeeting(ctx, user.ID); err != nil {
			return err
		}
	case nextText:
		s.nextMeetingList(ctx, user.ID)
	case applicationsText:
		s.applicationsMenu(ctx, user.ID)
	case surveysText:
		s.surveysMenu(ctx, user.ID)
	default:
		s.mainMenu(ctx, user.ID, actorFromUser(user))
	}
	return nil
}

func (s *Service) handleStart(ctx context.Context, user models.User, payload string) error {
	if err := s.resetDialog(ctx, user.ID); err != nil {
		return err
	}
	admin, err := s.isAdmin(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("get chat administrators: %w", err)
	}
	if !admin {
		if payload == "apply" {
			return s.startApplication(ctx, user)
		}
		s.visitorMenu(ctx, user.ID, actorFromUser(user))
		return nil
	}
	s.mainMenu(ctx, user.ID, actorFromUser(user))
	return nil
}

// startPayload разбирает команду /start и её параметр deep link. Второй
// результат — была ли это команда /start или /start@bot. Незнакомые параметры
// обрабатываются как обычный /start и не открывают действий.
func startPayload(text string) (string, bool) {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return "", false
	}
	if fields[0] != "/start" && !strings.HasPrefix(fields[0], "/start@") {
		return "", false
	}
	if len(fields) < 2 {
		return "", true
	}
	return fields[1], true
}

// handleVisitorMessage обслуживает не-администратора: подачу заявки и её статус.
func (s *Service) handleVisitorMessage(ctx context.Context, user models.User, text string) error {
	state, err := s.store.Dialog(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("load dialog: %w", err)
	}
	cancelText, _ := s.button(ctx, "bot.btn.cancel")
	if text != "" && text == cancelText && state.Flow != "" {
		if err := s.resetDialog(ctx, user.ID); err != nil {
			return err
		}
		s.sendKey(ctx, user.ID, "bot.common.cancelled", nil, telegram.Markup{})
		s.visitorMenu(ctx, user.ID, actorFromUser(user))
		return nil
	}
	if state.Flow == "application" {
		if text == "" {
			s.sendInputKey(ctx, user.ID, "bot.app.text_required", nil)
			return nil
		}
		return s.submitApplication(ctx, user, text)
	}

	applyText, _ := s.button(ctx, "bot.menu.apply")
	if text != "" && text == applyText {
		return s.startApplication(ctx, user)
	}

	if err := s.resetDialog(ctx, user.ID); err != nil {
		return err
	}
	s.visitorMenu(ctx, user.ID, actorFromUser(user))
	return nil
}

func (s *Service) handleTextInput(ctx context.Context, user models.User, state store.DialogState, text string) error {
	switch state.Flow {
	case "new_meeting":
		if state.Step == "datetime" {
			return s.createMeeting(ctx, user, text)
		}
	case "meeting":
		switch state.Step {
		case "datetime":
			return s.changeDatetime(ctx, user, state.MeetingID, text)
		case "title":
			return s.updateTitle(ctx, user, state.MeetingID, text)
		case "description":
			return s.updateDescription(ctx, user, state.MeetingID, text)
		case "topic":
			return s.addTopic(ctx, user, state.MeetingID, text)
		case "place":
			return s.changePlace(ctx, user, state.MeetingID, text)
		}
	case "application_review":
		if state.Step == "reject_reason" && state.ApplicationID != 0 {
			return s.submitRejection(ctx, user, state.ApplicationID, text)
		}
	}
	if err := s.resetDialog(ctx, user.ID); err != nil {
		return err
	}
	s.mainMenu(ctx, user.ID, actorFromUser(user))
	return nil
}

func (s *Service) handlePhotoInput(ctx context.Context, user models.User, state store.DialogState, msg *models.Message) error {
	if state.Flow != "meeting" {
		s.sendKey(ctx, user.ID, "bot.meeting.ask_poster", nil, telegram.Markup{})
		return nil
	}
	switch state.Step {
	case "illustration", "poster":
		return s.uploadPoster(ctx, user, state.MeetingID, store.PosterRoleSite, msg)
	case "tg_poster":
		return s.uploadPoster(ctx, user, state.MeetingID, store.PosterRoleTelegram, msg)
	default:
		s.sendKey(ctx, user.ID, "bot.meeting.ask_poster", nil, telegram.Markup{})
		return nil
	}
}

func (s *Service) handleCallback(ctx context.Context, cq *models.CallbackQuery) error {
	if err := s.tg.AnswerCallbackQuery(ctx, cq.ID); err != nil {
		s.failTelegram(ctx, "answer_callback_query", err)
	}
	user := cq.From
	if err := s.store.SaveUser(ctx, s.clubUser(user)); err != nil {
		return fmt.Errorf("save user: %w", err)
	}
	admin, err := s.isAdmin(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("get chat administrators: %w", err)
	}
	if !admin {
		if cq.Data == cbMeetingCancelInput {
			if err := s.resetDialog(ctx, user.ID); err != nil {
				return err
			}
			s.sendKey(ctx, user.ID, "bot.common.cancelled", nil, telegram.Markup{})
			s.visitorMenu(ctx, user.ID, actorFromUser(user))
			return nil
		}
		s.sendKey(ctx, user.ID, "bot.start.not_admin", nil, telegram.Markup{})
		return nil
	}

	data := cq.Data
	if strings.HasPrefix(data, cbSurveyPrefix) {
		return s.handleSurveyCallback(ctx, user, data)
	}
	if strings.HasPrefix(data, cbAppPrefix) {
		return s.handleApplicationCallback(ctx, user, data)
	}
	for _, route := range s.callbackRoutes() {
		if !route.matches(data) {
			continue
		}
		args, ok := route.parse(data)
		if !ok {
			return nil
		}
		return route.handle(ctx, user, args)
	}
	s.mainMenu(ctx, user.ID, actorFromUser(user))
	return nil
}

func (s *Service) startNewMeeting(ctx context.Context, chatID int64) error {
	if err := s.store.SaveDialog(ctx, store.DialogState{
		UserTGID: chatID,
		Flow:     "new_meeting",
		Step:     "datetime",
	}); err != nil {
		return fmt.Errorf("save dialog: %w", err)
	}
	defaultTime, err := s.setting(ctx, "meeting.default_time", "19:00")
	if err != nil {
		return err
	}
	s.sendInputKey(ctx, chatID, "bot.meeting.ask_datetime", map[string]any{"DefaultTime": defaultTime})
	return nil
}

func (s *Service) startStep(ctx context.Context, chatID, meetingID int64, step string) error {
	m, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		if store.ErrNoRows(err) {
			s.sendKey(ctx, chatID, "bot.meeting.not_found", nil, telegram.Markup{})
			return nil
		}
		return fmt.Errorf("load meeting: %w", err)
	}
	if m.Status != "scheduled" || m.StartsAt <= s.now().Unix() {
		s.sendCommonError(ctx, chatID)
		return s.openMeeting(ctx, chatID, meetingID)
	}
	if err := s.store.SaveDialog(ctx, store.DialogState{
		UserTGID:  chatID,
		Flow:      "meeting",
		Step:      step,
		MeetingID: meetingID,
	}); err != nil {
		return fmt.Errorf("save dialog: %w", err)
	}
	switch step {
	case "datetime":
		defaultTime, err := s.setting(ctx, "meeting.default_time", "19:00")
		if err != nil {
			return err
		}
		s.sendInputKey(ctx, chatID, "bot.meeting.ask_datetime", map[string]any{"DefaultTime": defaultTime})
	case "title":
		s.sendInputKey(ctx, chatID, "bot.meeting.ask_title", nil)
	case "description":
		s.sendKey(ctx, chatID, "bot.meeting.ask_description", nil, s.descriptionMarkup(ctx))
	case "topic":
		s.sendInputKey(ctx, chatID, "bot.meeting.ask_topic", nil)
	case "place":
		s.sendInputKey(ctx, chatID, "bot.meeting.ask_place", nil)
	case "illustration", "poster":
		s.sendInputKey(ctx, chatID, "bot.meeting.ask_poster", nil)
	case "tg_poster":
		s.sendInputKey(ctx, chatID, "bot.meeting.ask_tg_poster", nil)
	}
	return nil
}

func (s *Service) skipDescription(ctx context.Context, user models.User) error {
	state, err := s.store.Dialog(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("load dialog: %w", err)
	}
	if state.Flow == "meeting" && state.Step == "description" && state.MeetingID != 0 {
		s.finishAction(ctx, user.ID, state.MeetingID)
		return nil
	}
	s.mainMenu(ctx, user.ID, actorFromUser(user))
	return nil
}

func (s *Service) openMeeting(ctx context.Context, chatID, meetingID int64) error {
	if err := s.store.SaveDialog(ctx, store.DialogState{
		UserTGID:  chatID,
		Flow:      "meeting",
		MeetingID: meetingID,
	}); err != nil {
		return fmt.Errorf("save dialog: %w", err)
	}
	s.meetingMenu(ctx, chatID, meetingID)
	return nil
}

func (s *Service) resetDialog(ctx context.Context, chatID int64) error {
	if err := s.store.ResetDialog(ctx, chatID); err != nil {
		return fmt.Errorf("reset dialog: %w", err)
	}
	return nil
}

func (s *Service) confirmCancel(ctx context.Context, chatID, meetingID int64) error {
	m, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		if store.ErrNoRows(err) {
			s.sendKey(ctx, chatID, "bot.meeting.not_found", nil, telegram.Markup{})
			return nil
		}
		return fmt.Errorf("load meeting: %w", err)
	}
	yes, ok := s.button(ctx, "bot.btn.yes")
	if !ok {
		return nil
	}
	no, ok := s.button(ctx, "bot.btn.no")
	if !ok {
		return nil
	}
	rows := [][]telegram.Button{{
		{Text: yes, Data: fmt.Sprintf(cbMeetingCancelYes+"%d", meetingID)},
		{Text: no, Data: fmt.Sprintf(cbMeetingCancelNo+"%d", meetingID)},
	}}
	s.sendKey(ctx, chatID, "bot.meeting.cancel_ask", map[string]any{"Date": texts.Date(meetingStart(m))}, telegram.Markup{
		Inline: &telegram.InlineKeyboard{Rows: rows},
	})
	return nil
}

func (s *Service) confirmDelete(ctx context.Context, chatID, meetingID int64) error {
	yes, ok := s.button(ctx, "bot.btn.yes")
	if !ok {
		return nil
	}
	no, ok := s.button(ctx, "bot.btn.no")
	if !ok {
		return nil
	}
	rows := [][]telegram.Button{{
		{Text: yes, Data: fmt.Sprintf(cbMeetingDeleteYes+"%d", meetingID)},
		{Text: no, Data: fmt.Sprintf(cbMeetingDeleteNo+"%d", meetingID)},
	}}
	s.sendKey(ctx, chatID, "bot.meeting.delete_ask", nil, telegram.Markup{
		Inline: &telegram.InlineKeyboard{Rows: rows},
	})
	return nil
}
