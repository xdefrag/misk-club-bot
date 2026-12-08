package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/Masterminds/squirrel"
)

// ErrActiveApplication — у пользователя уже есть заявка на рассмотрении или ожидающая добавления.
var ErrActiveApplication = errors.New("store: active application exists")

// ErrApplicationNotPending — заявку уже рассмотрели или закрыли.
var ErrApplicationNotPending = errors.New("store: application is not pending")

// RepeatTooEarlyError сообщает дату, с которой разрешена повторная подача.
type RepeatTooEarlyError struct {
	After int64
}

func (e *RepeatTooEarlyError) Error() string {
	return fmt.Sprintf("store: repeat application allowed after %d", e.After)
}

// SubmitApplication создаёт заявку и аудит одной транзакцией.
// Предыдущая заявка пользователя связывается с новой, но не переписывается.
func (s *Store) SubmitApplication(ctx context.Context, app Application, now int64, audit AuditEntry) (Application, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Application{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var activeID int64
	err = getSelect(ctx, tx, &activeID, squirrel.Select("id").
		From("application").
		Where(squirrel.Eq{"user_tg_id": app.UserTGID}).
		Where(squirrel.Eq{"status": []string{"pending", "approved_waiting"}}).
		Limit(1))
	if err != nil && !ErrNoRows(err) {
		return Application{}, err
	}
	if activeID != 0 {
		return Application{}, ErrActiveApplication
	}

	var previous sql.NullInt64
	var last Application
	err = getSelect(ctx, tx, &last, squirrel.Select(applicationColumns...).
		From("application").
		Where(squirrel.Eq{"user_tg_id": app.UserTGID}).
		OrderBy("submitted_at DESC, id DESC").
		Limit(1))
	switch {
	case err == nil:
		previous = sql.NullInt64{Int64: last.ID, Valid: true}
		if last.Status == "rejected" && last.RepeatAfter.Valid && last.RepeatAfter.Int64 > now {
			return Application{}, &RepeatTooEarlyError{After: last.RepeatAfter.Int64}
		}
	case ErrNoRows(err):
	default:
		return Application{}, err
	}

	app.Status = "pending"
	app.SubmittedAt = now
	app.UpdatedAt = now
	app.PreviousApplicationID = previous
	app.RepeatAfter = sql.NullInt64{}
	id, err := insertRow(ctx, tx, "application", map[string]any{
		"user_tg_id":              app.UserTGID,
		"message":                 app.Message,
		"applicant_name":          app.ApplicantName,
		"applicant_username":      app.ApplicantUsername,
		"status":                  app.Status,
		"submitted_at":            app.SubmittedAt,
		"updated_at":              app.UpdatedAt,
		"previous_application_id": nullInt64(app.PreviousApplicationID),
		"repeat_after":            nil,
	})
	if err != nil {
		return Application{}, err
	}
	app.ID = id

	audit.EntityType = "application"
	audit.EntityID = id
	if err := addAudit(ctx, tx, audit); err != nil {
		return Application{}, err
	}
	if err := tx.Commit(); err != nil {
		return Application{}, err
	}
	return app, nil
}

// Application возвращает заявку по идентификатору.
func (s *Store) Application(ctx context.Context, id int64) (Application, error) {
	var app Application
	err := getSelect(ctx, s.db, &app, squirrel.Select(applicationColumns...).
		From("application").
		Where(squirrel.Eq{"id": id}))
	return app, err
}

// ApplicationDecision возвращает решение по заявке.
func (s *Store) ApplicationDecision(ctx context.Context, applicationID int64) (ApplicationDecision, error) {
	var decision ApplicationDecision
	err := getSelect(ctx, s.db, &decision,
		squirrel.Select("id", "application_id", "decision", "admin_tg_id", "admin_name", "decided_at", "reason").
			From("application_decision").
			Where(squirrel.Eq{"application_id": applicationID}))
	return decision, err
}

// LatestApplication возвращает последнюю заявку пользователя.
func (s *Store) LatestApplication(ctx context.Context, userID int64) (Application, error) {
	var app Application
	err := getSelect(ctx, s.db, &app, squirrel.Select(applicationColumns...).
		From("application").
		Where(squirrel.Eq{"user_tg_id": userID}).
		OrderBy("submitted_at DESC, id DESC").
		Limit(1))
	return app, err
}

// ActiveApplication возвращает текущую активную заявку пользователя, если она есть.
func (s *Store) ActiveApplication(ctx context.Context, userID int64) (Application, error) {
	var app Application
	err := getSelect(ctx, s.db, &app, squirrel.Select(applicationColumns...).
		From("application").
		Where(squirrel.Eq{"user_tg_id": userID}).
		Where(squirrel.Eq{"status": []string{"pending", "approved_waiting"}}).
		Limit(1))
	return app, err
}

// ApplicationsPage возвращает заявки с указанными статусами от новых к старым.
func (s *Store) ApplicationsPage(ctx context.Context, statuses []string, limit, offset int) ([]Application, error) {
	var list []Application
	err := selectSelect(ctx, s.db, &list, squirrel.Select(applicationColumns...).
		From("application").
		Where(squirrel.Eq{"status": statuses}).
		OrderBy("submitted_at DESC, id DESC").
		Limit(uint64(limit)).
		Offset(uint64(offset)))
	return list, err
}

// CountApplications возвращает число заявок с указанными статусами.
func (s *Store) CountApplications(ctx context.Context, statuses []string) (int64, error) {
	var count int64
	err := getSelect(ctx, s.db, &count, squirrel.Select("COUNT(*)").
		From("application").
		Where(squirrel.Eq{"status": statuses}))
	return count, err
}

// DecideApplication атомарно сохраняет решение, статус заявки и аудит.
// Решение принимается только для заявки в статусе pending.
func (s *Store) DecideApplication(ctx context.Context, id int64, decision, reason string, repeatAfter, now int64, audit AuditEntry) (Application, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Application{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var app Application
	if err := getSelect(ctx, tx, &app, squirrel.Select(applicationColumns...).
		From("application").
		Where(squirrel.Eq{"id": id})); err != nil {
		return Application{}, err
	}
	if app.Status != "pending" {
		return Application{}, ErrApplicationNotPending
	}

	status := "approved_waiting"
	var repeat any
	if decision == "rejected" {
		status = "rejected"
		repeat = repeatAfter
	}
	query, args, err := squirrel.Update("application").
		SetMap(map[string]any{
			"status":       status,
			"updated_at":   now,
			"repeat_after": repeat,
		}).
		Where(squirrel.Eq{"id": id, "status": "pending"}).
		PlaceholderFormat(squirrel.Question).
		ToSql()
	if err != nil {
		return Application{}, err
	}
	//nolint:forbidigo // The update needs a guard on the current status together with squirrel-generated assignments.
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return Application{}, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return Application{}, err
	}
	if affected == 0 {
		return Application{}, ErrApplicationNotPending
	}

	app.Status = status
	app.UpdatedAt = now
	app.RepeatAfter = sql.NullInt64{}
	if decision == "rejected" {
		app.RepeatAfter = sql.NullInt64{Int64: repeatAfter, Valid: true}
	}

	var storedReason any
	if decision == "rejected" {
		storedReason = reason
	}
	if _, err := insertRow(ctx, tx, "application_decision", map[string]any{
		"application_id": id,
		"decision":       decision,
		"admin_tg_id":    audit.ActorTGID,
		"admin_name":     audit.ActorName,
		"decided_at":     now,
		"reason":         storedReason,
	}); err != nil {
		return Application{}, err
	}

	audit.EntityType = "application"
	audit.EntityID = id
	if err := addAudit(ctx, tx, audit); err != nil {
		return Application{}, err
	}
	if err := tx.Commit(); err != nil {
		return Application{}, err
	}
	return app, nil
}

// CloseActiveApplicationMembership сохраняет наблюдение членства и закрывает
// активную заявку пользователя в одной транзакции.
func (s *Store) CloseActiveApplicationMembership(ctx context.Context, userID int64, obs MembershipObservation, now int64, audit AuditEntry) (bool, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	if obs.ObservedAt == 0 {
		obs.ObservedAt = now
	}
	if _, err := insertRow(ctx, tx, "membership_observation", map[string]any{
		"user_id":     obs.UserID,
		"resource":    obs.Resource,
		"state":       obs.State,
		"source":      obs.Source,
		"observed_at": obs.ObservedAt,
	}); err != nil {
		return false, err
	}

	var app Application
	err = getSelect(ctx, tx, &app, squirrel.Select(applicationColumns...).
		From("application").
		Where(squirrel.Eq{"user_tg_id": userID}).
		Where(squirrel.Eq{"status": []string{"pending", "approved_waiting"}}).
		Limit(1))
	switch {
	case err == nil:
	case ErrNoRows(err):
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return false, nil
	default:
		return false, err
	}

	if err := updateRow(ctx, tx, "application", app.ID, map[string]any{
		"status":     "closed",
		"updated_at": now,
	}); err != nil {
		return false, err
	}
	audit.EntityType = "application"
	audit.EntityID = app.ID
	audit.Details = mergeDetails(audit.Details, map[string]any{"resource": obs.Resource})
	if err := addAudit(ctx, tx, audit); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// RecordAudit сохраняет запись журнала действий.
func (s *Store) RecordAudit(ctx context.Context, audit AuditEntry) error {
	return addAudit(ctx, s.db, audit)
}

// NotificationRecipients читает список Telegram ID адресатов уведомлений о заявках.
func (s *Store) NotificationRecipients(ctx context.Context) ([]int64, error) {
	raw, err := s.Setting(ctx, "application.notification_recipients")
	if err != nil {
		return nil, err
	}
	var ids []int64
	if err := json.Unmarshal([]byte(raw), &ids); err != nil {
		return nil, fmt.Errorf("parse application.notification_recipients: %w", err)
	}
	return ids, nil
}

// ResubmissionDelay возвращает настроенный срок повторной подачи в секундах.
func (s *Store) ResubmissionDelay(ctx context.Context, fallback int64) (int64, error) {
	raw, err := s.SettingOr(ctx, "application.resubmission_delay_seconds", strconv.FormatInt(fallback, 10))
	if err != nil {
		return 0, err
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("parse application.resubmission_delay_seconds: %q", raw)
	}
	return value, nil
}
