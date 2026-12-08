package bot

import (
	"context"
	"fmt"
	"strconv"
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
	if err := s.store.SaveUser(ctx, clubUser(user)); err != nil {
		s.failDB(ctx, "save_user", err)
		return err
	}

	text := strings.TrimSpace(msg.Text)
	if payload, ok := startPayload(text); ok {
		return s.handleStart(ctx, user, payload)
	}

	admin, err := s.isAdmin(ctx, user.ID)
	if err != nil {
		s.failTelegram(ctx, "get_chat_administrators", err)
		s.sendCommonError(ctx, user.ID)
		return nil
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
		s.failDB(ctx, "dialog", err)
		return err
	}

	if len(msg.Photo) > 0 && state.Step == "poster" {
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
		s.failTelegram(ctx, "get_chat_administrators", err)
		s.sendCommonError(ctx, user.ID)
		return nil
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
		s.failDB(ctx, "dialog", err)
		return err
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
	if state.Flow != "meeting" || state.Step != "poster" {
		s.sendKey(ctx, user.ID, "bot.meeting.ask_poster", nil, telegram.Markup{})
		return nil
	}
	return s.replacePoster(ctx, user, state.MeetingID, msg)
}

func (s *Service) handleCallback(ctx context.Context, cq *models.CallbackQuery) error {
	if err := s.tg.AnswerCallbackQuery(ctx, cq.ID); err != nil {
		s.failTelegram(ctx, "answer_callback_query", err)
	}
	user := cq.From
	if err := s.store.SaveUser(ctx, clubUser(user)); err != nil {
		s.failDB(ctx, "save_user", err)
		return err
	}
	admin, err := s.isAdmin(ctx, user.ID)
	if err != nil {
		s.failTelegram(ctx, "get_chat_administrators", err)
		s.sendCommonError(ctx, user.ID)
		return nil
	}
	if !admin {
		if cq.Data == "mtg:cancelinput" {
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
	switch {
	case data == "mtg:back":
		if err := s.resetDialog(ctx, user.ID); err != nil {
			return err
		}
		s.mainMenu(ctx, user.ID, actorFromUser(user))

	case data == "mtg:cancelinput":
		state, err := s.store.Dialog(ctx, user.ID)
		if err != nil {
			s.failDB(ctx, "dialog", err)
			return err
		}
		if err := s.resetDialog(ctx, user.ID); err != nil {
			return err
		}
		s.sendKey(ctx, user.ID, "bot.common.cancelled", nil, telegram.Markup{})
		switch {
		case state.Flow == "meeting" && state.MeetingID != 0:
			s.meetingMenu(ctx, user.ID, state.MeetingID)
		case state.Flow == "application_review" && state.ApplicationID != 0:
			s.openApplication(ctx, user.ID, state.ApplicationID)
		default:
			s.mainMenu(ctx, user.ID, actorFromUser(user))
		}

	case strings.HasPrefix(data, "mtg:open:"):
		id, ok := callbackID(data, "mtg:open:")
		if !ok {
			return nil
		}
		if err := s.openMeeting(ctx, user.ID, id); err != nil {
			return err
		}

	case strings.HasPrefix(data, "mtg:dt:"):
		id, ok := callbackID(data, "mtg:dt:")
		if !ok {
			return nil
		}
		return s.startStep(ctx, user.ID, id, "datetime")

	case strings.HasPrefix(data, "mtg:title:"):
		id, ok := callbackID(data, "mtg:title:")
		if !ok {
			return nil
		}
		return s.startStep(ctx, user.ID, id, "title")

	case strings.HasPrefix(data, "mtg:description:"):
		id, ok := callbackID(data, "mtg:description:")
		if !ok {
			return nil
		}
		return s.startStep(ctx, user.ID, id, "description")

	case data == "mtg:skipdescription":
		return s.skipDescription(ctx, user)

	case strings.HasPrefix(data, "mtg:topic:"):
		id, ok := callbackID(data, "mtg:topic:")
		if !ok {
			return nil
		}
		return s.startStep(ctx, user.ID, id, "topic")

	case strings.HasPrefix(data, "mtg:deltopics:"):
		id, ok := callbackID(data, "mtg:deltopics:")
		if !ok {
			return nil
		}
		s.topicsList(ctx, user.ID, id)

	case strings.HasPrefix(data, "mtg:dtopic:"):
		rest := strings.TrimPrefix(data, "mtg:dtopic:")
		parts := strings.Split(rest, ":")
		if len(parts) != 2 {
			return nil
		}
		meetingID, err1 := strconv.ParseInt(parts[0], 10, 64)
		topicID, err2 := strconv.ParseInt(parts[1], 10, 64)
		if err1 != nil || err2 != nil {
			return nil
		}
		return s.deleteTopic(ctx, user, meetingID, topicID)

	case strings.HasPrefix(data, "mtg:place:"):
		id, ok := callbackID(data, "mtg:place:")
		if !ok {
			return nil
		}
		return s.startStep(ctx, user.ID, id, "place")

	case strings.HasPrefix(data, "mtg:poster:"):
		id, ok := callbackID(data, "mtg:poster:")
		if !ok {
			return nil
		}
		return s.startStep(ctx, user.ID, id, "poster")

	case strings.HasPrefix(data, "mtg:sync:"):
		id, ok := callbackID(data, "mtg:sync:")
		if !ok {
			return nil
		}
		return s.syncAction(ctx, user, id)

	case strings.HasPrefix(data, "mtg:cancel:"):
		id, ok := callbackID(data, "mtg:cancel:")
		if !ok {
			return nil
		}
		return s.confirmCancel(ctx, user.ID, id)

	case strings.HasPrefix(data, "mtg:cancelyes:"):
		id, ok := callbackID(data, "mtg:cancelyes:")
		if !ok {
			return nil
		}
		return s.cancelMeeting(ctx, user, id)

	case strings.HasPrefix(data, "mtg:cancelno:"):
		id, ok := callbackID(data, "mtg:cancelno:")
		if !ok {
			return nil
		}
		return s.openMeeting(ctx, user.ID, id)

	case strings.HasPrefix(data, "mtg:delete:"):
		id, ok := callbackID(data, "mtg:delete:")
		if !ok {
			return nil
		}
		return s.confirmDelete(ctx, user.ID, id)

	case strings.HasPrefix(data, "mtg:deleteyes:"):
		id, ok := callbackID(data, "mtg:deleteyes:")
		if !ok {
			return nil
		}
		return s.deleteAnnouncement(ctx, user, id)

	case strings.HasPrefix(data, "mtg:deleteno:"):
		id, ok := callbackID(data, "mtg:deleteno:")
		if !ok {
			return nil
		}
		return s.openMeeting(ctx, user.ID, id)

	case strings.HasPrefix(data, "rsvp:list:"):
		id, ok := callbackID(data, "rsvp:list:")
		if !ok {
			return nil
		}
		return s.sendRSVPList(ctx, user.ID, id)

	case strings.HasPrefix(data, "rsvp:rm:"):
		roundID, targetID, ok := callbackPair(data, "rsvp:rm:")
		if !ok {
			return nil
		}
		return s.confirmRemoveRSVPMark(ctx, user.ID, roundID, targetID)

	case strings.HasPrefix(data, "rsvp:rmyes:"):
		roundID, targetID, ok := callbackPair(data, "rsvp:rmyes:")
		if !ok {
			return nil
		}
		return s.removeRSVPMark(ctx, user, roundID, targetID)

	case strings.HasPrefix(data, "rsvp:back:"):
		id, ok := callbackID(data, "rsvp:back:")
		if !ok {
			return nil
		}
		return s.openMeeting(ctx, user.ID, id)

	case strings.HasPrefix(data, "srv:"):
		return s.handleSurveyCallback(ctx, user, data)

	case strings.HasPrefix(data, "app:"):
		return s.handleApplicationCallback(ctx, user, data)

	case strings.HasPrefix(data, "mtg:publish:"):
		id, ok := callbackID(data, "mtg:publish:")
		if !ok {
			return nil
		}
		return s.publishAnnouncement(ctx, user, id)

	default:
		s.mainMenu(ctx, user.ID, actorFromUser(user))
	}
	return nil
}

func (s *Service) startNewMeeting(ctx context.Context, chatID int64) error {
	if err := s.store.SaveDialog(ctx, store.DialogState{
		UserTGID: chatID,
		Flow:     "new_meeting",
		Step:     "datetime",
	}); err != nil {
		s.failDB(ctx, "save_dialog", err)
		return err
	}
	defaultTime, err := s.setting(ctx, "meeting.default_time", "19:00")
	if err != nil {
		s.sendCommonError(ctx, chatID)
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
		s.failDB(ctx, "meeting", err)
		return err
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
		s.failDB(ctx, "save_dialog", err)
		return err
	}
	switch step {
	case "datetime":
		defaultTime, err := s.setting(ctx, "meeting.default_time", "19:00")
		if err != nil {
			s.sendCommonError(ctx, chatID)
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
	case "poster":
		s.sendInputKey(ctx, chatID, "bot.meeting.ask_poster", nil)
	}
	return nil
}

func (s *Service) skipDescription(ctx context.Context, user models.User) error {
	state, err := s.store.Dialog(ctx, user.ID)
	if err != nil {
		s.failDB(ctx, "dialog", err)
		return err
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
		s.failDB(ctx, "save_dialog", err)
		return err
	}
	s.meetingMenu(ctx, chatID, meetingID)
	return nil
}

func (s *Service) resetDialog(ctx context.Context, chatID int64) error {
	if err := s.store.ResetDialog(ctx, chatID); err != nil {
		s.failDB(ctx, "reset_dialog", err)
		return err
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
		s.failDB(ctx, "meeting", err)
		return err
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
		{Text: yes, Data: fmt.Sprintf("mtg:cancelyes:%d", meetingID)},
		{Text: no, Data: fmt.Sprintf("mtg:cancelno:%d", meetingID)},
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
		{Text: yes, Data: fmt.Sprintf("mtg:deleteyes:%d", meetingID)},
		{Text: no, Data: fmt.Sprintf("mtg:deleteno:%d", meetingID)},
	}}
	s.sendKey(ctx, chatID, "bot.meeting.delete_ask", nil, telegram.Markup{
		Inline: &telegram.InlineKeyboard{Rows: rows},
	})
	return nil
}
