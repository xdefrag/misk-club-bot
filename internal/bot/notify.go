package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/telegram"
)

// canceledDuringShutdown отличает ошибку отмены контекста при остановке
// процесса от реального сбоя, который нужно журналировать и уведомлять.
func canceledDuringShutdown(ctx context.Context, err error) bool {
	return ctx.Err() != nil && errors.Is(err, context.Canceled)
}

// notifyFailure записывает сбой, уведомляет настроенных адресатов и возвращает
// идентификатор записи error_entry.
func (s *Service) notifyFailure(ctx context.Context, operation string, err error, attempts int64, recovery string, attrs ...any) int64 {
	if canceledDuringShutdown(ctx, err) {
		logx.From(ctx).Debug("notification.suppressed_canceled", "operation", operation)
		return 0
	}
	attrs = append(attrs, "attempts", attempts, "recovery_state", recovery)
	id := logx.Fail(ctx, s.store, operation, err, attrs...)
	recipients, recErr := s.store.ErrorNotificationRecipients(ctx)
	if recErr != nil {
		logx.Error(ctx, "rsvp.notification_recipients_failed", "error", recErr.Error())
		return id
	}
	if len(recipients) == 0 {
		logx.From(ctx).Debug("rsvp.notification_recipients_empty", "operation", operation)
		return id
	}
	out, renderErr := s.texts.Render(ctx, "error.notification", map[string]any{
		"Operation": operation,
		"Message":   err.Error(),
		"Context":   formatAttrs(attrs),
	})
	if renderErr != nil {
		logx.Error(ctx, "rsvp.notification_render_failed", "error", renderErr.Error())
		return id
	}
	for _, chatID := range recipients {
		if _, sendErr := s.tg.SendMessage(ctx, chatID, out.Text, telegram.Markup{}); sendErr != nil {
			logx.Error(ctx, "rsvp.notification_failed", "chat_id", chatID, "error", sendErr.Error())
		}
	}
	return id
}

func formatAttrs(attrs []any) string {
	var parts []string
	for i := 0; i+1 < len(attrs); i += 2 {
		key, ok := attrs[i].(string)
		if !ok {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%v", key, attrs[i+1]))
	}
	return strings.Join(parts, ", ")
}
