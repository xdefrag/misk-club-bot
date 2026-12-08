package store

import (
	"context"
	"errors"
	"time"

	"github.com/Masterminds/squirrel"
)

var (
	// ErrRSVPRoundClosed — раунд уже завершён, голос не меняет отметку.
	ErrRSVPRoundClosed = errors.New("store: rsvp round is closed")
	// ErrRSVPNotYes — снять можно только актуальную отметку «Буду».
	ErrRSVPNotYes = errors.New("store: attendance mark is not yes")
	// ErrRSVPTooEarly — снимать отметку можно только после начала встречи.
	ErrRSVPTooEarly = errors.New("store: attendance correction is allowed only after the meeting starts")
)

// CreateRSVPRound сохраняет раунд и два отложенных действия одной транзакцией.
func (s *Store) CreateRSVPRound(ctx context.Context, round RSVPRound, audit AuditEntry) (RSVPRound, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return RSVPRound{}, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().Unix()
	if round.CreatedAt == 0 {
		round.CreatedAt = now
	}
	if round.UpdatedAt == 0 {
		round.UpdatedAt = now
	}
	round.State = "scheduled"
	round.EndReason = ""
	round.PollID = ""
	round.ChatID = 0
	round.MessageID = 0
	id, err := insertRow(ctx, tx, "rsvp_round", map[string]any{
		"meeting_id":  round.MeetingID,
		"starts_at":   round.StartsAt,
		"local_date":  round.LocalDate,
		"local_time":  round.LocalTime,
		"tz":          round.TZ,
		"place":       round.Place,
		"publish_at":  round.PublishAt,
		"deadline_at": round.DeadlineAt,
		"state":       round.State,
		"end_reason":  round.EndReason,
		"poll_id":     round.PollID,
		"chat_id":     round.ChatID,
		"message_id":  round.MessageID,
		"created_at":  round.CreatedAt,
		"updated_at":  round.UpdatedAt,
	})
	if err != nil {
		return RSVPRound{}, err
	}
	round.ID = id

	for _, action := range []struct {
		kind  string
		runAt int64
	}{
		{"rsvp_publish", round.PublishAt},
		{"rsvp_close", round.DeadlineAt},
	} {
		if _, err := insertRow(ctx, tx, "scheduled_action", map[string]any{
			"meeting_id": round.MeetingID,
			"round_id":   round.ID,
			"kind":       action.kind,
			"run_at":     action.runAt,
			"state":      "scheduled",
			"attempts":   0,
			"error_id":   nil,
			"created_at": now,
			"updated_at": now,
		}); err != nil {
			return RSVPRound{}, err
		}
	}

	audit.EntityType = "rsvp_round"
	audit.EntityID = round.ID
	if err := addAudit(ctx, tx, audit); err != nil {
		return RSVPRound{}, err
	}
	if err := tx.Commit(); err != nil {
		return RSVPRound{}, err
	}
	return round, nil
}

// RSVPRound возвращает раунд по идентификатору.
func (s *Store) RSVPRound(ctx context.Context, id int64) (RSVPRound, error) {
	var round RSVPRound
	err := getSelect(ctx, s.db, &round, squirrel.Select(rsvpRoundColumns...).
		From("rsvp_round").
		Where(squirrel.Eq{"id": id}))
	return round, err
}

// LatestRSVPRound возвращает последний раунд встречи.
func (s *Store) LatestRSVPRound(ctx context.Context, meetingID int64) (RSVPRound, error) {
	var round RSVPRound
	err := getSelect(ctx, s.db, &round, squirrel.Select(rsvpRoundColumns...).
		From("rsvp_round").
		Where(squirrel.Eq{"meeting_id": meetingID}).
		OrderBy("id DESC").
		Limit(1))
	return round, err
}

// RSVPRoundByPollID возвращает раунд по opaque Telegram poll ID.
func (s *Store) RSVPRoundByPollID(ctx context.Context, pollID string) (RSVPRound, error) {
	var round RSVPRound
	err := getSelect(ctx, s.db, &round, squirrel.Select(rsvpRoundColumns...).
		From("rsvp_round").
		Where(squirrel.Eq{"poll_id": pollID}).
		Limit(1))
	return round, err
}

// NextRSVPRound возвращает раунд ближайшей предстоящей встречи для личного раздела.
func (s *Store) NextRSVPRound(ctx context.Context, now int64) (RSVPRound, error) {
	var round RSVPRound
	err := getSelect(ctx, s.db, &round, squirrel.Select(rsvpRoundColumns...).
		From("rsvp_round").
		Where("meeting_id IN (SELECT id FROM meeting WHERE status = ? AND starts_at > ?)", "scheduled", now).
		Where(squirrel.Eq{"state": []string{"scheduled", "open", "closed"}}).
		OrderBy("starts_at ASC").
		Limit(1))
	return round, err
}

// RSVPMark возвращает текущую отметку пользователя в раунде.
func (s *Store) RSVPMark(ctx context.Context, roundID, userID int64) (AttendanceMark, error) {
	var mark AttendanceMark
	err := getSelect(ctx, s.db, &mark, squirrel.Select(attendanceMarkColumns...).
		From("attendance_mark").
		Where(squirrel.Eq{"round_id": roundID, "user_tg_id": userID}))
	return mark, err
}

// ApplyPollAnswer атомарно обновляет текущую отметку и добавляет историю и аудит.
// false означает, что ответ не изменил состояние (повтор, неизвестный раунд или
// терминальная административная коррекция).
func (s *Store) ApplyPollAnswer(ctx context.Context, roundID, userID int64, newState, actorName string, updateID, now int64, audit AuditEntry) (bool, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var round RSVPRound
	if err := getSelect(ctx, tx, &round, squirrel.Select(rsvpRoundColumns...).
		From("rsvp_round").
		Where(squirrel.Eq{"id": roundID})); err != nil {
		return false, err
	}
	if round.State != "open" || now >= round.DeadlineAt {
		return false, ErrRSVPRoundClosed
	}

	if updateID != 0 {
		var seen int64
		if err := getSelect(ctx, tx, &seen, squirrel.Select("COUNT(*)").
			From("attendance_history").
			Where(squirrel.Eq{"update_id": updateID})); err != nil {
			return false, err
		}
		if seen > 0 {
			return false, nil
		}
	}

	var previous string
	var markID int64
	var mark AttendanceMark
	err = getSelect(ctx, tx, &mark, squirrel.Select(attendanceMarkColumns...).
		From("attendance_mark").
		Where(squirrel.Eq{"round_id": roundID, "user_tg_id": userID}))
	switch {
	case err == nil:
		if mark.State == "removed_by_admin" {
			return false, nil
		}
		previous = mark.State
		markID = mark.ID
	case ErrNoRows(err):
	default:
		return false, err
	}
	if previous == newState {
		return false, nil
	}

	changes := map[string]any{
		"state":      newState,
		"source":     "poll",
		"updated_at": now,
	}
	if markID == 0 {
		if _, err := insertRow(ctx, tx, "attendance_mark", map[string]any{
			"round_id":   roundID,
			"user_tg_id": userID,
			"state":      newState,
			"source":     "poll",
			"updated_at": now,
		}); err != nil {
			return false, err
		}
	} else if err := updateRow(ctx, tx, "attendance_mark", markID, changes); err != nil {
		return false, err
	}

	action := "vote"
	switch {
	case newState == "withdrawn":
		action = "withdraw"
	case previous != "":
		action = "change"
	}
	var update any
	if updateID != 0 {
		update = updateID
	}
	if _, err := insertRow(ctx, tx, "attendance_history", map[string]any{
		"round_id":       roundID,
		"user_tg_id":     userID,
		"previous_state": previous,
		"new_state":      newState,
		"action":         action,
		"actor_type":     "member",
		"actor_tg_id":    userID,
		"actor_name":     actorName,
		"update_id":      update,
		"at":             now,
	}); err != nil {
		return false, err
	}

	audit.EntityType = "rsvp_round"
	audit.EntityID = roundID
	audit.ActorType = "member"
	audit.ActorTGID = userID
	audit.ActorName = actorName
	audit.Action = "rsvp." + action
	audit.Details = mergeDetails(audit.Details, map[string]any{
		"user_tg_id":     userID,
		"previous_state": previous,
		"new_state":      newState,
		"update_id":      updateID,
	})
	if err := addAudit(ctx, tx, audit); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// AdminRemoveMark снимает актуальную отметку «Буду» и сохраняет историю и аудит.
func (s *Store) AdminRemoveMark(ctx context.Context, roundID, userID int64, now int64, audit AuditEntry) (bool, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var round RSVPRound
	if err := getSelect(ctx, tx, &round, squirrel.Select(rsvpRoundColumns...).
		From("rsvp_round").
		Where(squirrel.Eq{"id": roundID})); err != nil {
		return false, err
	}
	if round.State != "open" && round.State != "closed" {
		return false, ErrRSVPRoundClosed
	}
	var meeting Meeting
	if err := getSelect(ctx, tx, &meeting, squirrel.Select(meetingColumns...).
		From("meeting").
		Where(squirrel.Eq{"id": round.MeetingID})); err != nil {
		return false, err
	}
	if now < meeting.StartsAt {
		return false, ErrRSVPTooEarly
	}

	var mark AttendanceMark
	if err := getSelect(ctx, tx, &mark, squirrel.Select(attendanceMarkColumns...).
		From("attendance_mark").
		Where(squirrel.Eq{"round_id": roundID, "user_tg_id": userID})); err != nil {
		if ErrNoRows(err) {
			return false, ErrRSVPNotYes
		}
		return false, err
	}
	if mark.State == "removed_by_admin" {
		return false, nil
	}
	if mark.State != "yes" {
		return false, ErrRSVPNotYes
	}

	if err := updateRow(ctx, tx, "attendance_mark", mark.ID, map[string]any{
		"state":      "removed_by_admin",
		"source":     "admin",
		"updated_at": now,
	}); err != nil {
		return false, err
	}
	if _, err := insertRow(ctx, tx, "attendance_history", map[string]any{
		"round_id":       roundID,
		"user_tg_id":     userID,
		"previous_state": "yes",
		"new_state":      "removed_by_admin",
		"action":         "remove_admin",
		"actor_type":     "admin",
		"actor_tg_id":    audit.ActorTGID,
		"actor_name":     audit.ActorName,
		"update_id":      nil,
		"at":             now,
	}); err != nil {
		return false, err
	}
	audit.EntityType = "rsvp_round"
	audit.EntityID = roundID
	audit.Action = "rsvp.mark_removed"
	audit.Details = mergeDetails(audit.Details, map[string]any{
		"user_tg_id":     userID,
		"previous_state": "yes",
		"new_state":      "removed_by_admin",
	})
	if err := addAudit(ctx, tx, audit); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// AttendanceMarkList возвращает отметки раунда с профилем участника.
func (s *Store) AttendanceMarkList(ctx context.Context, roundID int64, state string) ([]AttendanceMarkView, error) {
	var list []AttendanceMarkView
	builder := squirrel.Select(
		"m.round_id", "m.user_tg_id", "m.state",
		"u.first_name", "u.last_name", "u.username",
	).
		From("attendance_mark m").
		Join("club_user u ON u.tg_id = m.user_tg_id").
		Where(squirrel.Eq{"m.round_id": roundID}).
		OrderBy("u.first_name, u.last_name, m.user_tg_id")
	if state != "" {
		builder = builder.Where(squirrel.Eq{"m.state": state})
	}
	err := selectSelect(ctx, s.db, &list, builder)
	return list, err
}

// AttendanceHistoryList возвращает неизменяемую историю раунда по порядку.
func (s *Store) AttendanceHistoryList(ctx context.Context, roundID int64) ([]AttendanceHistory, error) {
	var list []AttendanceHistory
	err := selectSelect(ctx, s.db, &list, squirrel.Select(attendanceHistoryColumns...).
		From("attendance_history").
		Where(squirrel.Eq{"round_id": roundID}).
		OrderBy("id"))
	return list, err
}

// RoundYesCount возвращает число актуальных отметок «Буду» в раунде.
func (s *Store) RoundYesCount(ctx context.Context, roundID int64) (int64, error) {
	var count int64
	err := getSelect(ctx, s.db, &count, squirrel.Select("COUNT(*)").
		From("attendance_mark").
		Where(squirrel.Eq{"round_id": roundID, "state": "yes"}))
	return count, err
}

// DueScheduledActions возвращает действия, время которых наступило.
func (s *Store) DueScheduledActions(ctx context.Context, now int64, limit int) ([]ScheduledAction, error) {
	var list []ScheduledAction
	err := selectSelect(ctx, s.db, &list, squirrel.Select(scheduledActionColumns...).
		From("scheduled_action").
		Where(squirrel.Eq{"state": "scheduled"}).
		Where(squirrel.LtOrEq{"run_at": now}).
		OrderBy("run_at, id").
		Limit(uint64(limit)))
	return list, err
}

// ClaimScheduledAction атомарно переводит действие из scheduled в running.
func (s *Store) ClaimScheduledAction(ctx context.Context, id, now int64) (bool, error) {
	query, args, err := squirrel.Update("scheduled_action").
		Set("state", "running").
		Set("attempts", squirrel.Expr("attempts + 1")).
		Set("updated_at", now).
		Where(squirrel.Eq{"id": id, "state": "scheduled"}).
		PlaceholderFormat(squirrel.Question).
		ToSql()
	if err != nil {
		return false, err
	}
	//nolint:forbidigo // The claim needs a combined id/state guard with squirrel assignments.
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

// FinishScheduledAction фиксирует итоговое состояние действия.
func (s *Store) FinishScheduledAction(ctx context.Context, id int64, state string, errorID int64, now int64) error {
	return updateRow(ctx, s.db, "scheduled_action", id, map[string]any{
		"state":      state,
		"error_id":   nullInt(errorID),
		"updated_at": now,
	})
}

// RequeueScheduledAction возвращает действие в очередь с новым временем запуска.
// Используется для безопасного повтора идемпотентной остановки опроса.
func (s *Store) RequeueScheduledAction(ctx context.Context, id int64, runAt, errorID, now int64) error {
	return updateRow(ctx, s.db, "scheduled_action", id, map[string]any{
		"state":      "scheduled",
		"run_at":     runAt,
		"error_id":   nullInt(errorID),
		"updated_at": now,
	})
}

// InterruptedActions возвращает действия, оставшиеся в running после остановки
// процесса. Решение о безопасном повторе принимает вызывающий код.
func (s *Store) InterruptedActions(ctx context.Context) ([]ScheduledAction, error) {
	var list []ScheduledAction
	err := selectSelect(ctx, s.db, &list, squirrel.Select(scheduledActionColumns...).
		From("scheduled_action").
		Where(squirrel.Eq{"state": "running"}).
		OrderBy("id"))
	return list, err
}

// MarkRoundOpen сохраняет идентификаторы Telegram и открывает раунд.
func (s *Store) MarkRoundOpen(ctx context.Context, roundID int64, pollID string, chatID, messageID, now int64) error {
	return updateRow(ctx, s.db, "rsvp_round", roundID, map[string]any{
		"state":      "open",
		"poll_id":    pollID,
		"chat_id":    chatID,
		"message_id": messageID,
		"updated_at": now,
	})
}

// CompletePollPublication фиксирует результат успешной публикации одной
// транзакцией: идентификаторы Telegram, открытый раунд, завершённое действие и
// обязательный аудит. Частичное состояние при ошибке не сохраняется.
func (s *Store) CompletePollPublication(ctx context.Context, roundID int64, pollID string, chatID, messageID, actionID, now int64, audit AuditEntry) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := updateRow(ctx, tx, "rsvp_round", roundID, map[string]any{
		"state":      "open",
		"poll_id":    pollID,
		"chat_id":    chatID,
		"message_id": messageID,
		"updated_at": now,
	}); err != nil {
		return err
	}
	if err := updateRow(ctx, tx, "scheduled_action", actionID, map[string]any{
		"state":      "done",
		"error_id":   nil,
		"updated_at": now,
	}); err != nil {
		return err
	}
	audit.EntityType = "rsvp_round"
	audit.EntityID = roundID
	if audit.Action == "" {
		audit.Action = "rsvp.poll_published"
	}
	if err := addAudit(ctx, tx, audit); err != nil {
		return err
	}
	return tx.Commit()
}

// MarkRoundSkipped помечает раунд пропущенным без публикации.
func (s *Store) MarkRoundSkipped(ctx context.Context, roundID int64, reason string, now int64, audit AuditEntry) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := updateRow(ctx, tx, "rsvp_round", roundID, map[string]any{
		"state":      "skipped",
		"end_reason": reason,
		"updated_at": now,
	}); err != nil {
		return err
	}
	audit.EntityType = "rsvp_round"
	audit.EntityID = roundID
	if audit.Action == "" {
		audit.Action = "rsvp.round_skipped"
	}
	if err := addAudit(ctx, tx, audit); err != nil {
		return err
	}
	return tx.Commit()
}

// CloseRound закрывает раунд по дедлайну. Повторное закрытие идемпотентно.
func (s *Store) CloseRound(ctx context.Context, roundID int64, reason string, now int64, audit AuditEntry) (bool, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var round RSVPRound
	if err := getSelect(ctx, tx, &round, squirrel.Select(rsvpRoundColumns...).
		From("rsvp_round").
		Where(squirrel.Eq{"id": roundID})); err != nil {
		return false, err
	}
	if round.State == "closed" {
		return false, nil
	}
	if round.State != "open" {
		return false, nil
	}
	if err := updateRow(ctx, tx, "rsvp_round", roundID, map[string]any{
		"state":      "closed",
		"end_reason": reason,
		"updated_at": now,
	}); err != nil {
		return false, err
	}
	audit.EntityType = "rsvp_round"
	audit.EntityID = roundID
	if audit.Action == "" {
		audit.Action = "rsvp.round_closed"
	}
	if err := addAudit(ctx, tx, audit); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// StopActiveRounds останавливает запланированный или открытый раунд встречи.
// Одна транзакция отменяет публикацию и оставляет восстанавливаемое действие
// закрытия опубликованного Telegram-опроса. Ответы сохраняются, но в статистике
// не участвуют.
func (s *Store) StopActiveRounds(ctx context.Context, meetingID int64, reason string, now int64, audit AuditEntry) ([]RSVPRound, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var rounds []RSVPRound
	if err := selectSelect(ctx, tx, &rounds, squirrel.Select(rsvpRoundColumns...).
		From("rsvp_round").
		Where(squirrel.Eq{"meeting_id": meetingID}).
		Where(squirrel.Eq{"state": []string{"scheduled", "open"}}).
		OrderBy("id")); err != nil {
		return nil, err
	}
	for _, round := range rounds {
		if err := updateRow(ctx, tx, "rsvp_round", round.ID, map[string]any{
			"state":      "stopped",
			"end_reason": reason,
			"updated_at": now,
		}); err != nil {
			return nil, err
		}
		cancelQuery, cancelArgs, err := squirrel.Update("scheduled_action").
			Set("state", "cancelled").
			Set("updated_at", now).
			Where(squirrel.Eq{"round_id": round.ID, "state": []string{"scheduled", "running"}}).
			PlaceholderFormat(squirrel.Question).
			ToSql()
		if err != nil {
			return nil, err
		}
		//nolint:forbidigo // The cancellation updates all non-terminal actions of one round.
		if _, err := tx.ExecContext(ctx, cancelQuery, cancelArgs...); err != nil {
			return nil, err
		}
		if round.ChatID != 0 && round.MessageID != 0 {
			// Опрос уже опубликован: остановка Telegram-опроса становится
			// восстанавливаемым действием и не теряется при сбое.
			query, args, err := squirrel.Update("scheduled_action").
				Set("state", "scheduled").
				Set("run_at", now).
				Set("updated_at", now).
				Where(squirrel.Eq{"round_id": round.ID, "kind": "rsvp_close"}).
				PlaceholderFormat(squirrel.Question).
				ToSql()
			if err != nil {
				return nil, err
			}
			//nolint:forbidigo // The requeue targets the round/kind pair of one action.
			if _, err := tx.ExecContext(ctx, query, args...); err != nil {
				return nil, err
			}
		}
		roundAudit := audit
		roundAudit.EntityType = "rsvp_round"
		roundAudit.EntityID = round.ID
		if roundAudit.Action == "" {
			roundAudit.Action = "rsvp.round_stopped"
		}
		if err := addAudit(ctx, tx, roundAudit); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return rounds, nil
}

// PendingRoundClosure сообщает, ждёт ли встреча подтверждённой остановки
// Telegram-опроса ранее остановленного раунда.
func (s *Store) PendingRoundClosure(ctx context.Context, meetingID int64) (bool, error) {
	var count int64
	err := getSelect(ctx, s.db, &count, squirrel.Select("COUNT(*)").
		From("scheduled_action a").
		Join("rsvp_round r ON r.id = a.round_id").
		Where(squirrel.Eq{"a.meeting_id": meetingID, "a.kind": "rsvp_close"}).
		Where(squirrel.Eq{"a.state": []string{"scheduled", "running"}}).
		Where(squirrel.Eq{"r.state": "stopped"}))
	return count > 0, err
}

// RequeueStoppedRoundClosures восстанавливает действия закрытия остановленных
// раундов, ошибочно оставленные в cancelled до обновления. Возвращает число
// восстановленных действий.
func (s *Store) RequeueStoppedRoundClosures(ctx context.Context, now int64) (int64, error) {
	query, args, err := squirrel.Update("scheduled_action").
		Set("state", "scheduled").
		Set("run_at", now).
		Set("updated_at", now).
		Where(squirrel.Eq{"kind": "rsvp_close", "state": "cancelled"}).
		Where("round_id IN (SELECT id FROM rsvp_round WHERE state = ? AND chat_id <> 0 AND message_id <> 0)", "stopped").
		PlaceholderFormat(squirrel.Question).
		ToSql()
	if err != nil {
		return 0, err
	}
	//nolint:forbidigo // The recovery updates all matching stopped rounds at once.
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ActiveRSVPRounds возвращает все запланированные и открытые раунды.
func (s *Store) ActiveRSVPRounds(ctx context.Context) ([]RSVPRound, error) {
	var list []RSVPRound
	err := selectSelect(ctx, s.db, &list, squirrel.Select(rsvpRoundColumns...).
		From("rsvp_round").
		Where(squirrel.Eq{"state": []string{"scheduled", "open"}}).
		OrderBy("id"))
	return list, err
}

// LatestValidRSVPRound возвращает последний незавершённый административно
// раунд встречи, по которому считается число пришедших.
func (s *Store) LatestValidRSVPRound(ctx context.Context, meetingID int64) (RSVPRound, error) {
	var round RSVPRound
	err := getSelect(ctx, s.db, &round, squirrel.Select(rsvpRoundColumns...).
		From("rsvp_round").
		Where(squirrel.Eq{"meeting_id": meetingID}).
		Where(squirrel.Eq{"state": []string{"open", "closed"}}).
		OrderBy("id DESC").
		Limit(1))
	return round, err
}
