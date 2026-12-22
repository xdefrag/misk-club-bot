package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-telegram/bot/models"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

// visitorMenu показывает посетителю приветствие и кнопку подачи заявки,
// затем актуальный статус его последней заявки, если она есть. Участнику
// клуба заявка не нужна: он получает своё приветствие без кнопки.
func (s *Service) visitorMenu(ctx context.Context, chatID int64, who actor) bool {
	if s.membershipConfirmed(ctx, chatID) {
		return s.sendKey(ctx, chatID, "bot.start.member", map[string]any{"Name": who.Name}, telegram.Markup{RemoveReply: true})
	}
	apply, ok := s.button(ctx, "bot.menu.apply")
	if !ok {
		return false
	}
	markup := telegram.Markup{Reply: &telegram.ReplyKeyboard{Rows: [][]string{{apply}}}}
	if !s.sendKey(ctx, chatID, "bot.start.visitor", map[string]any{"Name": who.Name}, markup) {
		return false
	}
	s.sendApplicationStatus(ctx, chatID)
	return true
}

// sendApplicationStatus отправляет статус последней заявки, если она есть.
func (s *Service) sendApplicationStatus(ctx context.Context, chatID int64) {
	app, err := s.store.LatestApplication(ctx, chatID)
	if err != nil {
		if !store.ErrNoRows(err) {
			s.failDB(ctx, "latest_application", err)
		}
		return
	}
	s.sendApplicationStatusMessage(ctx, chatID, app)
}

func (s *Service) sendApplicationStatusMessage(ctx context.Context, chatID int64, app store.Application) bool {
	vars := map[string]any{
		"Status":      s.applicationStatus(ctx, app.Status),
		"Date":        applicationDate(app.SubmittedAt),
		"Reason":      "",
		"RepeatAfter": "",
	}
	if app.Status == "rejected" {
		decision, err := s.store.ApplicationDecision(ctx, app.ID)
		if err != nil {
			if !store.ErrNoRows(err) {
				s.failDB(ctx, "application_decision", err)
			}
		} else if decision.Reason.Valid {
			vars["Reason"] = decision.Reason.String
		}
		if app.RepeatAfter.Valid {
			vars["RepeatAfter"] = applicationDate(app.RepeatAfter.Int64)
		}
	}
	return s.sendKey(ctx, chatID, "bot.app.status", vars, telegram.Markup{})
}

func (s *Service) applicationStatus(ctx context.Context, status string) string {
	if text, ok := s.button(ctx, "bot.app.status."+status); ok {
		return text
	}
	return status
}

func applicationDate(timestamp int64) string {
	return texts.Date(time.Unix(timestamp, 0).In(texts.Location()))
}

// startApplication переводит посетителя в ввод текста заявки.
// Участнику клуба ввод не открывается; ошибка проверки заявке не мешает.
func (s *Service) startApplication(ctx context.Context, user models.User) error {
	if s.membershipConfirmed(ctx, user.ID) {
		s.sendKey(ctx, user.ID, "bot.app.already_member", nil, telegram.Markup{RemoveReply: true})
		return nil
	}
	app, err := s.store.ActiveApplication(ctx, user.ID)
	switch {
	case err == nil:
		s.sendApplicationStatusMessage(ctx, user.ID, app)
		return nil
	case !store.ErrNoRows(err):
		return fmt.Errorf("load active application: %w", err)
	}

	latest, err := s.store.LatestApplication(ctx, user.ID)
	switch {
	case err == nil:
		if latest.Status == "rejected" && latest.RepeatAfter.Valid && latest.RepeatAfter.Int64 > s.now().Unix() {
			s.sendKey(ctx, user.ID, "bot.app.repeat_too_early", map[string]any{
				"Date": applicationDate(latest.RepeatAfter.Int64),
			}, telegram.Markup{})
			return nil
		}
	case !store.ErrNoRows(err):
		return fmt.Errorf("load latest application: %w", err)
	}

	if err := s.store.SaveDialog(ctx, store.DialogState{
		UserTGID: user.ID,
		Flow:     "application",
		Step:     "message",
	}); err != nil {
		return fmt.Errorf("save dialog: %w", err)
	}
	s.sendInputKey(ctx, user.ID, "bot.app.ask_text", nil)
	return nil
}

// submitApplication проверяет членство и ограничения, затем создаёт заявку.
func (s *Service) submitApplication(ctx context.Context, user models.User, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		s.sendInputKey(ctx, user.ID, "bot.app.text_required", nil)
		return nil
	}

	if s.membershipConfirmed(ctx, user.ID) {
		if err := s.resetDialog(ctx, user.ID); err != nil {
			return err
		}
		s.sendKey(ctx, user.ID, "bot.app.already_member", nil, telegram.Markup{RemoveReply: true})
		return nil
	}

	now := s.now().Unix()
	who := actorFromUser(user)
	audit := auditEntry(who, "application.submitted", "application", 0, map[string]any{
		"applicant_name":     who.Name,
		"applicant_username": user.Username,
	})
	audit.ActorType = "applicant"
	app, err := s.store.SubmitApplication(ctx, store.Application{
		UserTGID:          user.ID,
		Message:           text,
		ApplicantName:     who.Name,
		ApplicantUsername: user.Username,
	}, now, audit)
	var tooEarly *store.RepeatTooEarlyError
	switch {
	case err == nil:
	case errors.Is(err, store.ErrActiveApplication):
		if active, findErr := s.store.ActiveApplication(ctx, user.ID); findErr == nil {
			_ = s.resetDialog(ctx, user.ID)
			s.sendApplicationStatusMessage(ctx, user.ID, active)
			return nil
		}
		return fmt.Errorf("submit application: %w", err)
	case errors.As(err, &tooEarly):
		_ = s.resetDialog(ctx, user.ID)
		s.sendKey(ctx, user.ID, "bot.app.repeat_too_early", map[string]any{
			"Date": applicationDate(tooEarly.After),
		}, telegram.Markup{})
		return nil
	default:
		return fmt.Errorf("submit application: %w", err)
	}

	logx.From(ctx).Info("application.submitted", "application_id", app.ID, "user_id", user.ID)
	if err := s.resetDialog(ctx, user.ID); err != nil {
		s.failDB(ctx, "reset_dialog", err)
	}
	s.sendKey(ctx, user.ID, "bot.app.submitted", nil, telegram.Markup{})
	s.notifyApplication(ctx, app)
	return nil
}

// membershipConfirmed проверяет членство: достаточно чата или канала. Ошибка проверки не
// считается подтверждённым членством, но и не подменяет неизвестный статус.
func (s *Service) membershipConfirmed(ctx context.Context, userID int64) bool {
	resources := s.membershipResources()
	if len(resources) == 0 {
		logx.Fail(ctx, s.store, "membership.not_configured",
			errors.New("CLUB_CHAT_ID and CLUB_CHANNEL_ID are empty"), "user_id", userID)
		return false
	}
	confirmed := false
	for _, resource := range resources {
		state, err := s.tg.GetChatMember(ctx, resource, userID)
		if err != nil {
			logx.Fail(ctx, s.store, "membership.lookup_failed", err,
				"resource", s.membershipResourceName(resource), "user_id", userID)
			continue
		}
		if err := s.store.SaveMembershipObservation(ctx, store.MembershipObservation{
			UserID:   userID,
			Resource: s.membershipResourceName(resource),
			State:    string(state),
			Source:   "lookup",
		}); err != nil {
			logx.Fail(ctx, s.store, "database.request_failed", err, "operation", "save_membership")
		}
		if state == telegram.MemberStateMember {
			confirmed = true
		}
	}
	return confirmed
}

func (s *Service) membershipResources() []int64 {
	var resources []int64
	if s.clubChatID != 0 {
		resources = append(resources, s.clubChatID)
	}
	if s.clubChannelID != 0 {
		resources = append(resources, s.clubChannelID)
	}
	return resources
}

func (s *Service) membershipResourceName(chatID int64) string {
	if chatID == s.clubChannelID {
		return "channel"
	}
	return "chat"
}

// notifyApplication отправляет адресатам краткое уведомление с кнопкой карточки.
func (s *Service) notifyApplication(ctx context.Context, app store.Application) {
	ids, err := s.store.NotificationRecipients(ctx)
	if err != nil {
		logx.Fail(ctx, s.store, "application.recipients_failed", err, "application_id", app.ID)
		return
	}
	if len(ids) == 0 {
		logx.Fail(ctx, s.store, "application.no_recipients",
			errors.New("application.notification_recipients is empty"), "application_id", app.ID)
		return
	}
	name := app.ApplicantName
	if name == "" {
		name = fmt.Sprintf("%d", app.UserTGID)
	}
	vars := map[string]any{
		"Name":          name,
		"Username":      app.ApplicantUsername,
		"UserID":        app.UserTGID,
		"ApplicationID": app.ID,
		"Date":          applicationDate(app.SubmittedAt),
		"Preview":       truncate(strings.TrimSpace(app.Message), 160),
	}
	text, ok := s.render(ctx, "bot.app.notification", vars)
	if !ok {
		return
	}
	open, ok := s.button(ctx, "bot.btn.open_application")
	if !ok {
		return
	}
	markup := telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: [][]telegram.Button{{
		{Text: open, Data: fmt.Sprintf(cbAppOpen+"%d", app.ID)},
	}}}}
	for _, id := range ids {
		if _, err := s.tg.SendMessage(ctx, id, text.Text, markup); err != nil {
			logx.Fail(ctx, s.store, "application.notify_failed", err,
				"application_id", app.ID, "recipient_id", id)
		}
	}
}
