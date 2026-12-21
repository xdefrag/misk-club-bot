package store

import (
	"context"
	"encoding/json"
)

// ErrorNotificationRecipients читает список адресатов уведомлений о сбоях.
func (s *Store) ErrorNotificationRecipients(ctx context.Context) ([]int64, error) {
	raw, err := s.SettingOr(ctx, "errors.notification_recipients", "[]")
	if err != nil {
		return nil, err
	}
	return parseRecipients(raw)
}

// parseRecipients разбирает JSON-массив Telegram ID.
func parseRecipients(raw string) ([]int64, error) {
	var ids []int64
	if err := json.Unmarshal([]byte(raw), &ids); err != nil {
		return nil, err
	}
	return ids, nil
}
