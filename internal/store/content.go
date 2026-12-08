package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/Masterminds/squirrel"
)

// ActiveTemplate возвращает активную версию шаблона.
func (s *Store) ActiveTemplate(ctx context.Context, key string) (TemplateVersion, error) {
	var v TemplateVersion
	err := getSelect(ctx, s.db, &v, squirrel.Select(templateColumns...).
		From("template_version").
		Where(squirrel.Eq{"template_key": key, "is_active": 1}))
	return v, err
}

// ActiveTemplates возвращает все активные версии шаблонов.
func (s *Store) ActiveTemplates(ctx context.Context) ([]TemplateVersion, error) {
	var list []TemplateVersion
	err := selectSelect(ctx, s.db, &list, squirrel.Select(templateColumns...).
		From("template_version").
		Where(squirrel.Eq{"is_active": 1}).
		OrderBy("template_key"))
	return list, err
}

// Template возвращает описание шаблона.
func (s *Store) Template(ctx context.Context, key string) (Template, error) {
	var t Template
	err := getSelect(ctx, s.db, &t, squirrel.Select("key", "allowed_vars", "description").
		From("template").
		Where(squirrel.Eq{"key": key}))
	return t, err
}

// Setting возвращает значение настройки.
func (s *Store) Setting(ctx context.Context, key string) (string, error) {
	var value string
	err := getSelect(ctx, s.db, &value, squirrel.Select("value").
		From("setting").
		Where(squirrel.Eq{"key": key}))
	return value, err
}

// Settings возвращает все настройки.
func (s *Store) Settings(ctx context.Context) ([]Setting, error) {
	var list []Setting
	err := selectSelect(ctx, s.db, &list, squirrel.Select("key", "value", "updated_at").
		From("setting").
		OrderBy("key"))
	return list, err
}

// SetSetting сохраняет значение настройки и фиксирует ревизию.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	query, args, err := squirrel.Update("setting").
		Set("value", value).
		Set("updated_at", time.Now().Unix()).
		Where(squirrel.Eq{"key": key}).
		PlaceholderFormat(squirrel.Question).
		ToSql()
	if err != nil {
		return err
	}
	//nolint:forbidigo // setting has a non-id key; the update is built with Squirrel.
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		if _, err := insertRow(ctx, tx, "setting", map[string]any{
			"key":        key,
			"value":      value,
			"updated_at": time.Now().Unix(),
		}); err != nil {
			return err
		}
	}
	if _, err := insertRow(ctx, tx, "setting_revision", map[string]any{
		"setting_key": key,
		"value":       value,
		"author":      "test",
		"created_at":  time.Now().Unix(),
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// SettingOr возвращает значение настройки или запасное значение, если настройки нет.
func (s *Store) SettingOr(ctx context.Context, key, fallback string) (string, error) {
	value, err := s.Setting(ctx, key)
	if err != nil {
		if ErrNoRows(err) {
			return fallback, nil
		}
		return "", err
	}
	return value, nil
}

// AuditEntries возвращает последние записи журнала действий.
func (s *Store) AuditEntries(ctx context.Context, limit int) ([]AuditEntry, error) {
	var list []AuditEntry
	err := selectSelect(ctx, s.db, &list, squirrel.Select(auditColumns...).
		From("audit_entry").
		OrderBy("id DESC").
		Limit(uint64(limit)))
	return list, err
}

// ErrorEntries возвращает последние записи журнала ошибок.
func (s *Store) ErrorEntries(ctx context.Context, limit int) ([]ErrorEntry, error) {
	var list []ErrorEntry
	err := selectSelect(ctx, s.db, &list, squirrel.Select("id", "at", "operation", "message", "context").
		From("error_entry").
		OrderBy("id DESC").
		Limit(uint64(limit)))
	return list, err
}

// InboundUpdate возвращает запись входящего обновления.
func (s *Store) InboundUpdate(ctx context.Context, updateID int64) (InboundUpdate, error) {
	var u InboundUpdate
	err := getSelect(ctx, s.db, &u, squirrel.Select(updateColumns...).
		From("inbound_update").
		Where(squirrel.Eq{"update_id": updateID}))
	return u, err
}

// MembershipObservations возвращает последние наблюдения членства.
func (s *Store) MembershipObservations(ctx context.Context, limit int) ([]MembershipObservation, error) {
	var list []MembershipObservation
	err := selectSelect(ctx, s.db, &list, squirrel.Select("id", "user_id", "resource", "state", "source", "observed_at").
		From("membership_observation").
		OrderBy("id DESC").
		Limit(uint64(limit)))
	return list, err
}

// ErrNoRows сообщает, что запись не найдена.
func ErrNoRows(err error) bool {
	return err == sql.ErrNoRows
}
