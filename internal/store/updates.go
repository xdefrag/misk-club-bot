package store

import (
	"context"
	"time"

	"github.com/Masterminds/squirrel"
)

// AcceptUpdate сохраняет входящее обновление; false означает повтор.
func (s *Store) AcceptUpdate(ctx context.Context, updateID int64, typ string, payload []byte) (bool, error) {
	res, err := execSQL(ctx, s.db, squirrel.Insert("inbound_update").
		Columns("update_id", "received_at", "type", "payload", "status", "attempts", "error_id").
		Values(updateID, time.Now().Unix(), typ, payload, "new", 0, nil).
		Suffix("ON CONFLICT(update_id) DO NOTHING"))
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

// FinishUpdate отмечает обновление обработанным или сбойным и обнуляет payload.
func (s *Store) FinishUpdate(ctx context.Context, updateID int64, status string, errorID int64) error {
	increment := 0
	if status == "failed" {
		increment = 1
	}
	_, err := execSQL(ctx, s.db, squirrel.Update("inbound_update").
		Set("status", status).
		Set("error_id", nullInt(errorID)).
		Set("attempts", squirrel.Expr("attempts + ?", increment)).
		Set("payload", "").
		Where(squirrel.Eq{"update_id": updateID}))
	return err
}

// PendingUpdates возвращает обновления, прерванные остановкой процесса.
// Сбойные и просроченные обновления конечны и после перезапуска не повторяются.
func (s *Store) PendingUpdates(ctx context.Context) ([]InboundUpdate, error) {
	var list []InboundUpdate
	err := selectSelect(ctx, s.db, &list, squirrel.Select(updateColumns...).
		From("inbound_update").
		Where(squirrel.Eq{"status": "new"}).
		OrderBy("update_id"))
	return list, err
}

// ExpireUpdates переводит необработанные обновления старше порога в конечный
// статус expired и возвращает число затронутых записей.
func (s *Store) ExpireUpdates(ctx context.Context, before int64) (int64, error) {
	res, err := execSQL(ctx, s.db, squirrel.Update("inbound_update").
		Set("status", "expired").
		Set("payload", "").
		Where("status = ? AND received_at < ?", "new", before))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// PruneUpdates удаляет обработанные, сбойные и просроченные обновления
// старше указанного момента.
func (s *Store) PruneUpdates(ctx context.Context, before int64) (int64, error) {
	res, err := execSQL(ctx, s.db, squirrel.Delete("inbound_update").
		Where("status IN (?, ?, ?)", "done", "failed", "expired").
		Where("received_at < ?", before))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// PruneErrors удаляет записи журнала ошибок старше указанного момента,
// на которые не ссылаются обновления и отложенные действия.
func (s *Store) PruneErrors(ctx context.Context, before int64) (int64, error) {
	res, err := execSQL(ctx, s.db, squirrel.Delete("error_entry").
		Where("at < ?", before).
		Where("NOT EXISTS (SELECT 1 FROM inbound_update u WHERE u.error_id = error_entry.id)").
		Where("NOT EXISTS (SELECT 1 FROM scheduled_action a WHERE a.error_id = error_entry.id)"))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SaveDialog сохраняет состояние диалога.
func (s *Store) SaveDialog(ctx context.Context, state DialogState) error {
	_, err := execSQL(ctx, s.db, squirrel.Insert("dialog_state").
		Columns("user_tg_id", "flow", "step", "meeting_id", "application_id", "updated_at").
		Values(state.UserTGID, state.Flow, state.Step, state.MeetingID, state.ApplicationID, time.Now().Unix()).
		Suffix(`ON CONFLICT(user_tg_id) DO UPDATE SET
			flow = excluded.flow,
			step = excluded.step,
			meeting_id = excluded.meeting_id,
			application_id = excluded.application_id,
			updated_at = excluded.updated_at`))
	return err
}

// Dialog возвращает состояние диалога; отсутствие записи — пустое состояние.
func (s *Store) Dialog(ctx context.Context, userTGID int64) (DialogState, error) {
	var state DialogState
	err := getSelect(ctx, s.db, &state, squirrel.Select(dialogColumns...).
		From("dialog_state").
		Where(squirrel.Eq{"user_tg_id": userTGID}))
	if err != nil {
		if ErrNoRows(err) {
			return DialogState{UserTGID: userTGID}, nil
		}
		return DialogState{}, err
	}
	return state, nil
}

// ResetDialog удаляет состояние диалога.
func (s *Store) ResetDialog(ctx context.Context, userTGID int64) error {
	_, err := execSQL(ctx, s.db, squirrel.Delete("dialog_state").Where(squirrel.Eq{"user_tg_id": userTGID}))
	return err
}

func nullInt(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}
