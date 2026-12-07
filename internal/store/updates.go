package store

import (
	"context"
	"time"
)

// AcceptUpdate сохраняет входящее обновление; false означает повтор.
func (s *Store) AcceptUpdate(ctx context.Context, updateID int64, typ string, payload []byte) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO inbound_update (update_id, received_at, type, payload, status, attempts, error_id)
		 VALUES (?, ?, ?, ?, 'new', 0, NULL)
		 ON CONFLICT(update_id) DO NOTHING`,
		updateID, time.Now().Unix(), typ, payload)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

// FinishUpdate отмечает обновление обработанным или сбойным.
func (s *Store) FinishUpdate(ctx context.Context, updateID int64, status string, errorID int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE inbound_update SET status = ?, error_id = ?, attempts = attempts + CASE WHEN ? = 'failed' THEN 1 ELSE 0 END WHERE update_id = ?`,
		status, nullInt(errorID), status, updateID)
	return err
}

// PendingUpdates возвращает необработанные и сбойные обновления.
func (s *Store) PendingUpdates(ctx context.Context) ([]InboundUpdate, error) {
	var list []InboundUpdate
	err := s.db.SelectContext(ctx, &list,
		"SELECT "+updateCols+" FROM inbound_update WHERE status IN ('new', 'failed') ORDER BY update_id")
	return list, err
}

// SaveDialog сохраняет состояние диалога.
func (s *Store) SaveDialog(ctx context.Context, state DialogState) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO dialog_state (user_tg_id, flow, step, meeting_id, updated_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(user_tg_id) DO UPDATE SET
		     flow = excluded.flow,
		     step = excluded.step,
		     meeting_id = excluded.meeting_id,
		     updated_at = excluded.updated_at`,
		state.UserTGID, state.Flow, state.Step, state.MeetingID, time.Now().Unix())
	return err
}

// Dialog возвращает состояние диалога; отсутствие записи — пустое состояние.
func (s *Store) Dialog(ctx context.Context, userTGID int64) (DialogState, error) {
	var state DialogState
	err := s.db.GetContext(ctx, &state, "SELECT "+dialogCols+" FROM dialog_state WHERE user_tg_id = ?", userTGID)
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
	_, err := s.db.ExecContext(ctx, "DELETE FROM dialog_state WHERE user_tg_id = ?", userTGID)
	return err
}

func nullInt(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}
