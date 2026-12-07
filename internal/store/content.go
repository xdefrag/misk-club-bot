package store

import (
	"context"
	"database/sql"
)

// ActiveTemplate возвращает активную версию шаблона.
func (s *Store) ActiveTemplate(ctx context.Context, key string) (TemplateVersion, error) {
	var v TemplateVersion
	err := s.db.GetContext(ctx, &v, "SELECT "+tmplCols+" FROM template_version WHERE template_key = ? AND is_active = 1", key)
	return v, err
}

// ActiveTemplates возвращает все активные версии шаблонов.
func (s *Store) ActiveTemplates(ctx context.Context) ([]TemplateVersion, error) {
	var list []TemplateVersion
	err := s.db.SelectContext(ctx, &list, "SELECT "+tmplCols+" FROM template_version WHERE is_active = 1 ORDER BY template_key")
	return list, err
}

// Template возвращает описание шаблона.
func (s *Store) Template(ctx context.Context, key string) (Template, error) {
	var t Template
	err := s.db.GetContext(ctx, &t, "SELECT key, allowed_vars, description FROM template WHERE key = ?", key)
	return t, err
}

// Setting возвращает значение настройки.
func (s *Store) Setting(ctx context.Context, key string) (string, error) {
	var value string
	err := s.db.GetContext(ctx, &value, "SELECT value FROM setting WHERE key = ?", key)
	return value, err
}

// Settings возвращает все настройки.
func (s *Store) Settings(ctx context.Context) ([]Setting, error) {
	var list []Setting
	err := s.db.SelectContext(ctx, &list, "SELECT key, value, updated_at FROM setting ORDER BY key")
	return list, err
}

// SettingOr возвращает значение настройки или запасное значение.
func (s *Store) SettingOr(ctx context.Context, key, fallback string) string {
	value, err := s.Setting(ctx, key)
	if err != nil {
		return fallback
	}
	return value
}

// AuditEntries возвращает последние записи журнала действий.
func (s *Store) AuditEntries(ctx context.Context, limit int) ([]AuditEntry, error) {
	var list []AuditEntry
	err := s.db.SelectContext(ctx, &list, "SELECT "+auditCols+" FROM audit_entry ORDER BY id DESC LIMIT ?", limit)
	return list, err
}

// ErrorEntries возвращает последние записи журнала ошибок.
func (s *Store) ErrorEntries(ctx context.Context, limit int) ([]ErrorEntry, error) {
	var list []ErrorEntry
	err := s.db.SelectContext(ctx, &list, "SELECT id, at, operation, message, context FROM error_entry ORDER BY id DESC LIMIT ?", limit)
	return list, err
}

// InboundUpdate возвращает запись входящего обновления.
func (s *Store) InboundUpdate(ctx context.Context, updateID int64) (InboundUpdate, error) {
	var u InboundUpdate
	err := s.db.GetContext(ctx, &u, "SELECT "+updateCols+" FROM inbound_update WHERE update_id = ?", updateID)
	return u, err
}

// ErrNoRows сообщает, что запись не найдена.
func ErrNoRows(err error) bool {
	return err == sql.ErrNoRows
}
