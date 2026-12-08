package store

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestApplicationsMigrationAppliesOverStage4Schema проверяет миграцию 00008
// поверх базы, созданной этапами 4–5, с сохранением существующих данных.
func TestApplicationsMigrationAppliesOverStage4Schema(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "stage4.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1&_txlock=immediate")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	sub, err := fs.Sub(migrationsFS, "migrations")
	require.NoError(t, err)
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, sub)
	require.NoError(t, err)
	_, err = provider.UpTo(ctx, 7)
	require.NoError(t, err)

	_, err = db.Exec(`INSERT INTO club_user (tg_id, username, first_name, last_name, seen_at) VALUES (77, 'old', 'Старый', '', 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO dialog_state (user_tg_id, flow, step, meeting_id, updated_at) VALUES (77, 'meeting', 'title', 5, 1)`)
	require.NoError(t, err)

	require.NoError(t, Migrate(ctx, db))

	var username string
	require.NoError(t, db.QueryRow(`SELECT username FROM club_user WHERE tg_id = 77`).Scan(&username))
	assert.Equal(t, "old", username)

	var meetingID int64
	require.NoError(t, db.QueryRow(`SELECT meeting_id FROM dialog_state WHERE user_tg_id = 77`).Scan(&meetingID))
	assert.Equal(t, int64(5), meetingID)

	var applicationID int64
	require.NoError(t, db.QueryRow(`SELECT application_id FROM dialog_state WHERE user_tg_id = 77`).Scan(&applicationID))
	assert.Equal(t, int64(0), applicationID)

	_, err = db.Exec(`INSERT INTO application (user_tg_id, message, status, submitted_at, updated_at) VALUES (77, 'текст', 'pending', 1, 1)`)
	require.NoError(t, err)
}
