package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

const maxCaption = 1024

func (s *Service) render(ctx context.Context, key string, vars map[string]any) (texts.Rendered, bool) {
	out, err := s.texts.Render(ctx, key, vars)
	if err != nil {
		logx.Fail(ctx, s.store, "template.render_failed", err, "template_key", key)
		return texts.Rendered{}, false
	}
	return out, true
}

func (s *Service) button(ctx context.Context, key string) (string, bool) {
	out, ok := s.render(ctx, key, nil)
	if !ok {
		return "", false
	}
	return out.Text, true
}

func (s *Service) sendKey(ctx context.Context, chatID int64, key string, vars map[string]any, markup telegram.Markup) bool {
	out, ok := s.render(ctx, key, vars)
	if !ok {
		s.sendCommonError(ctx, chatID)
		return false
	}
	if _, err := s.tg.SendMessage(ctx, chatID, out.Text, markup); err != nil {
		s.failTelegram(ctx, "send_message", err)
		return false
	}
	return true
}

func (s *Service) inputCancelMarkup(ctx context.Context) telegram.Markup {
	text, ok := s.button(ctx, "bot.btn.cancel")
	if !ok {
		return telegram.Markup{}
	}
	return telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: [][]telegram.Button{{
		{Text: text, Data: "mtg:cancelinput"},
	}}}}
}

func (s *Service) sendInputKey(ctx context.Context, chatID int64, key string, vars map[string]any) bool {
	return s.sendKey(ctx, chatID, key, vars, s.inputCancelMarkup(ctx))
}

func (s *Service) descriptionMarkup(ctx context.Context) telegram.Markup {
	skip, ok := s.button(ctx, "bot.btn.skip")
	if !ok {
		return s.inputCancelMarkup(ctx)
	}
	cancel, ok := s.button(ctx, "bot.btn.cancel")
	if !ok {
		return telegram.Markup{}
	}
	return telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: [][]telegram.Button{{
		{Text: skip, Data: "mtg:skipdescription"},
		{Text: cancel, Data: "mtg:cancelinput"},
	}}}}
}

func (s *Service) sendCommonError(ctx context.Context, chatID int64) {
	out, err := s.texts.Render(ctx, "bot.common.error", nil)
	if err != nil {
		logx.Fail(ctx, s.store, "template.render_failed", err, "template_key", "bot.common.error")
		return
	}
	if _, err := s.tg.SendMessage(ctx, chatID, out.Text, telegram.Markup{}); err != nil {
		s.failTelegram(ctx, "send_common_error", err)
	}
}

func (s *Service) failTelegram(ctx context.Context, operation string, err error) {
	logx.Fail(ctx, s.store, "telegram.request_failed", err, "operation", operation)
}

func (s *Service) failDB(ctx context.Context, operation string, err error) {
	logx.Fail(ctx, s.store, "database.request_failed", err, "operation", operation)
}

// finishAction сбрасывает диалог и открывает меню встречи. Ошибка сброса
// не отменяет уже выполненное действие, поэтому только журналируется.
func (s *Service) finishAction(ctx context.Context, chatID, meetingID int64) {
	if err := s.resetDialog(ctx, chatID); err != nil {
		s.failDB(ctx, "reset_dialog", err)
	}
	s.meetingMenu(ctx, chatID, meetingID)
}

func (s *Service) setting(ctx context.Context, key, fallback string) (string, error) {
	value, err := s.store.SettingOr(ctx, key, fallback)
	if err != nil {
		logx.Fail(ctx, s.store, "database.request_failed", err, "operation", "setting", "key", key)
		return "", err
	}
	return value, nil
}

func mergeTemplate(details map[string]any, caption texts.Rendered) map[string]any {
	if details == nil {
		details = map[string]any{}
	}
	details["template_key"] = caption.TemplateKey
	details["template_version_id"] = caption.TemplateVersionID
	details["text"] = caption.Text
	return details
}

func auditEntry(actor actor, action, entityType string, entityID int64, details map[string]any) store.AuditEntry {
	encoded, err := json.Marshal(details)
	if err != nil {
		encoded = []byte("{}")
	}
	return store.AuditEntry{
		Action:     action,
		EntityType: entityType,
		EntityID:   entityID,
		ActorType:  "admin",
		ActorTGID:  actor.ID,
		ActorName:  actor.Name,
		Details:    string(encoded),
	}
}

func parseMeetingTime(raw, defaultTime string, now time.Time) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	loc := texts.Location()
	var parsed time.Time
	var err error
	if strings.Contains(raw, " ") {
		parsed, err = time.ParseInLocation("02.01.2006 15:04", raw, loc)
	} else {
		parsed, err = time.ParseInLocation("02.01.2006", raw, loc)
		if err == nil {
			clock, clockErr := time.ParseInLocation("15:04", defaultTime, loc)
			if clockErr != nil {
				return time.Time{}, fmt.Errorf("default time: %w", clockErr)
			}
			parsed = time.Date(parsed.Year(), parsed.Month(), parsed.Day(), clock.Hour(), clock.Minute(), 0, 0, loc)
		}
	}
	if err != nil {
		return time.Time{}, err
	}
	today := time.Date(now.In(loc).Year(), now.In(loc).Month(), now.In(loc).Day(), 0, 0, 0, 0, loc)
	if parsed.Before(today) {
		return time.Time{}, fmt.Errorf("date is in the past")
	}
	return parsed, nil
}

func dateVars(t time.Time) map[string]any {
	return map[string]any{
		"Date":    texts.Date(t),
		"Weekday": texts.Weekday(t),
		"Time":    texts.Clock(t),
	}
}

func meetingStart(m store.Meeting) time.Time {
	return time.Unix(m.StartsAt, 0).In(texts.Location())
}

func topicTexts(topics []store.MeetingTopic) []string {
	out := make([]string, 0, len(topics))
	for _, topic := range topics {
		out = append(out, topic.Text)
	}
	return out
}

func captionFits(caption string) bool {
	return len(utf16.Encode([]rune(caption))) <= maxCaption
}

func filenameFor(p store.PosterAsset) string {
	switch p.MimeType {
	case "image/jpeg":
		return "poster.jpg"
	case "image/webp":
		return "poster.webp"
	default:
		return "poster.png"
	}
}

func (s *Service) uniqueSlug(ctx context.Context, now time.Time) (string, error) {
	base := now.In(texts.Location()).Format("2006-01-02")
	slug := base
	for i := 2; ; i++ {
		_, err := s.store.MeetingBySlug(ctx, slug)
		if err != nil {
			if store.ErrNoRows(err) {
				return slug, nil
			}
			return "", err
		}
		slug = fmt.Sprintf("%s-%d", base, i)
	}
}

func (s *Service) ensureEditable(ctx context.Context, chatID int64, m store.Meeting) bool {
	if m.Status == "scheduled" && m.StartsAt > s.now().Unix() {
		return true
	}
	s.sendCommonError(ctx, chatID)
	_ = s.resetDialog(ctx, chatID)
	s.meetingMenu(ctx, chatID, m.ID)
	return false
}

func callbackID(data, prefix string) (int64, bool) {
	rest, ok := strings.CutPrefix(data, prefix)
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}
