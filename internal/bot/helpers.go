package bot

import (
	"context"
	"encoding/json"
	"errors"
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

const (
	maxCaption = 1024
	// maxMessage — ограничение Bot API sendMessage: 1–4096 символов
	// после разбора entities. Мы отправляем обычный текст без parse_mode.
	maxMessage = 4096
)

func (s *Service) render(ctx context.Context, key string, vars map[string]any) (texts.Rendered, bool) {
	out, err := s.texts.Render(ctx, key, vars)
	if err != nil {
		logx.Fail(ctx, s.store, "template.render_failed", err, "template_key", key)
		return texts.Rendered{}, false
	}
	return out, true
}

func (s *Service) button(ctx context.Context, key string) (string, bool) {
	s.buttonMu.Lock()
	if entry, ok := s.buttons[key]; ok && s.now().Before(entry.expires) {
		s.buttonMu.Unlock()
		return entry.text, true
	}
	s.buttonMu.Unlock()
	out, ok := s.render(ctx, key, nil)
	if !ok {
		return "", false
	}
	s.buttonMu.Lock()
	if len(s.buttons) >= buttonCacheMaxEntries {
		clear(s.buttons)
	}
	s.buttons[key] = buttonCacheEntry{text: out.Text, expires: s.now().Add(buttonCacheTTL)}
	s.buttonMu.Unlock()
	return out.Text, true
}

// sendMessageChunks отправляет длинный текст несколькими сообщениями.
// Разметка ставится только на первое сообщение, чтобы кнопки оставались
// доступны рядом с началом карточки. Длинные тела не обрезаются.
func (s *Service) sendMessageChunks(ctx context.Context, chatID int64, text string, markup telegram.Markup) error {
	for i, chunk := range splitMessage(text, maxMessage) {
		chunkMarkup := telegram.Markup{}
		if i == 0 {
			chunkMarkup = markup
		}
		if _, err := s.tg.SendMessage(ctx, chatID, chunk, chunkMarkup); err != nil {
			return err
		}
	}
	return nil
}

// splitMessage делит текст на части не длиннее limit единиц UTF-16,
// предпочитая перенос строки. Возвращает текст без потерь.
func splitMessage(text string, limit int) []string {
	if limit <= 0 || text == "" {
		return []string{text}
	}
	runes := []rune(text)
	var chunks []string
	for start := 0; start < len(runes); {
		units := 0
		end := start
		lastNewline := -1
		for end < len(runes) {
			size := 1
			if runes[end] > 0xFFFF {
				size = 2
			}
			if units+size > limit {
				break
			}
			units += size
			end++
			if runes[end-1] == '\n' {
				lastNewline = end
			}
		}
		if end >= len(runes) {
			chunks = append(chunks, string(runes[start:]))
			break
		}
		if end == start {
			// Лимит меньше одной суррогатной пары: не зацикливаемся.
			end = start + 1
		} else if lastNewline > start && (lastNewline-start)*2 >= end-start {
			end = lastNewline
		}
		chunks = append(chunks, string(runes[start:end]))
		start = end
	}
	return chunks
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
		{Text: text, Data: cbMeetingCancelInput},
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
		{Text: skip, Data: cbMeetingSkipDescription},
		{Text: cancel, Data: cbMeetingCancelInput},
	}}}}
}

func (s *Service) sendCommonError(ctx context.Context, chatID int64) {
	s.sendCommonErrorCause(ctx, chatID, nil)
}

// sendCommonErrorCause отправляет общее сообщение об ошибке. В тестовом
// окружении к нему добавляется текст исходной ошибки.
func (s *Service) sendCommonErrorCause(ctx context.Context, chatID int64, cause error) {
	out, err := s.texts.Render(ctx, "bot.common.error", nil)
	if err != nil {
		logx.Fail(ctx, s.store, "template.render_failed", err, "template_key", "bot.common.error")
		return
	}
	text := out.Text
	if s.env == "test" && cause != nil {
		text += "\n\n" + rootCause(cause).Error()
	}
	if _, err := s.tg.SendMessage(ctx, chatID, text, telegram.Markup{}); err != nil {
		s.failTelegram(ctx, "send_common_error", err)
	}
}

// rootCause возвращает исходную ошибку без обёрток форматирования, но не
// раскрывает ошибки, уже очищенные от токена Telegram.
func rootCause(err error) error {
	for {
		if _, ok := err.(interface{ Redacted() bool }); ok {
			return err
		}
		next := errors.Unwrap(err)
		if next == nil {
			return err
		}
		err = next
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
		return "", fmt.Errorf("setting %s: %w", key, err)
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

// callbackPair разбирает callback вида prefix:<id>:<id>.
func callbackPair(data, prefix string) (int64, int64, bool) {
	rest, ok := strings.CutPrefix(data, prefix)
	if !ok {
		return 0, 0, false
	}
	parts := strings.Split(rest, ":")
	if len(parts) != 2 {
		return 0, 0, false
	}
	first, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, 0, false
	}
	second, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, 0, false
	}
	return first, second, true
}
