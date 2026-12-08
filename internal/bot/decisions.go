package bot

import (
	"context"
	"errors"
	"strings"

	"github.com/go-telegram/bot/models"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
)

// defaultResubmissionDelay — 7×24 часа, если настройка недоступна.
const defaultResubmissionDelay int64 = 604800

// approveApplication фиксирует одобрение и уведомляет заявителя.
func (s *Service) approveApplication(ctx context.Context, user models.User, id int64) error {
	app, err := s.store.Application(ctx, id)
	if err != nil {
		if store.ErrNoRows(err) {
			s.sendKey(ctx, user.ID, "bot.app.not_found", nil, telegram.Markup{})
			return nil
		}
		s.failDB(ctx, "application", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	if app.Status != "pending" {
		s.sendDecisionAlready(ctx, user.ID, app)
		return nil
	}

	who := actorFromUser(user)
	updated, err := s.store.DecideApplication(ctx, app.ID, "approved", "", 0, s.now().Unix(), auditEntry(
		who, "application.approved", "application", app.ID, map[string]any{"decision": "approved"},
	))
	if err != nil {
		if errors.Is(err, store.ErrApplicationNotPending) {
			s.sendDecisionAlready(ctx, user.ID, app)
			return nil
		}
		s.failDB(ctx, "approve_application", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	logx.From(ctx).Info("application.approved", "application_id", updated.ID, "user_id", updated.UserTGID, "admin_id", who.ID)

	approved, ok := s.render(ctx, "bot.app.approved_user", nil)
	if ok {
		if err := s.sendMessageChunks(ctx, updated.UserTGID, approved.Text, telegram.Markup{}); err != nil {
			logx.Fail(ctx, s.store, "application.applicant_notify_failed", err, "application_id", updated.ID)
		}
	}
	s.sendDecisionDone(ctx, user.ID, updated)
	s.openApplication(ctx, user.ID, updated.ID)
	return nil
}

// startRejection переводит администратора в ввод причины отказа.
func (s *Service) startRejection(ctx context.Context, user models.User, id int64) error {
	app, err := s.store.Application(ctx, id)
	if err != nil {
		if store.ErrNoRows(err) {
			s.sendKey(ctx, user.ID, "bot.app.not_found", nil, telegram.Markup{})
			return nil
		}
		s.failDB(ctx, "application", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	if app.Status != "pending" {
		s.sendDecisionAlready(ctx, user.ID, app)
		return nil
	}
	if err := s.store.SaveDialog(ctx, store.DialogState{
		UserTGID:      user.ID,
		Flow:          "application_review",
		Step:          "reject_reason",
		ApplicationID: app.ID,
	}); err != nil {
		s.failDB(ctx, "save_dialog", err)
		return err
	}
	s.sendInputKey(ctx, user.ID, "bot.app.ask_reason", nil)
	return nil
}

// submitRejection сохраняет отказ с обязательной причиной и сроком повтора.
func (s *Service) submitRejection(ctx context.Context, user models.User, applicationID int64, raw string) error {
	reason := strings.TrimSpace(raw)
	if reason == "" {
		s.sendInputKey(ctx, user.ID, "bot.app.reason_required", nil)
		return nil
	}
	app, err := s.store.Application(ctx, applicationID)
	if err != nil {
		if store.ErrNoRows(err) {
			_ = s.resetDialog(ctx, user.ID)
			s.sendKey(ctx, user.ID, "bot.app.not_found", nil, telegram.Markup{})
			return nil
		}
		s.failDB(ctx, "application", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	if app.Status != "pending" {
		_ = s.resetDialog(ctx, user.ID)
		s.sendDecisionAlready(ctx, user.ID, app)
		return nil
	}

	delay, err := s.store.ResubmissionDelay(ctx, defaultResubmissionDelay)
	if err != nil {
		s.failDB(ctx, "resubmission_delay", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	now := s.now().Unix()
	who := actorFromUser(user)
	updated, err := s.store.DecideApplication(ctx, app.ID, "rejected", reason, now+delay, now, auditEntry(
		who, "application.rejected", "application", app.ID, map[string]any{
			"decision":     "rejected",
			"repeat_after": now + delay,
		},
	))
	if err != nil {
		if errors.Is(err, store.ErrApplicationNotPending) {
			_ = s.resetDialog(ctx, user.ID)
			s.sendDecisionAlready(ctx, user.ID, app)
			return nil
		}
		s.failDB(ctx, "reject_application", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	logx.From(ctx).Info("application.rejected", "application_id", updated.ID, "user_id", updated.UserTGID, "admin_id", who.ID)

	if err := s.resetDialog(ctx, user.ID); err != nil {
		s.failDB(ctx, "reset_dialog", err)
	}
	rejected, ok := s.render(ctx, "bot.app.rejected_user", map[string]any{
		"Reason": reason,
		"Date":   applicationDate(updated.RepeatAfter.Int64),
	})
	if ok {
		if err := s.sendMessageChunks(ctx, updated.UserTGID, rejected.Text, telegram.Markup{}); err != nil {
			logx.Fail(ctx, s.store, "application.applicant_notify_failed", err, "application_id", updated.ID)
		}
	}
	s.sendDecisionDone(ctx, user.ID, updated)
	s.openApplication(ctx, user.ID, updated.ID)
	return nil
}

func (s *Service) sendDecisionAlready(ctx context.Context, chatID int64, app store.Application) {
	s.sendKey(ctx, chatID, "bot.app.decision_already", map[string]any{
		"Status": s.applicationStatus(ctx, app.Status),
	}, telegram.Markup{})
}

func (s *Service) sendDecisionDone(ctx context.Context, chatID int64, app store.Application) {
	s.sendKey(ctx, chatID, "bot.app.decision_done", map[string]any{
		"Status": s.applicationStatus(ctx, app.Status),
	}, telegram.Markup{})
}
