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

// TestStage8MigrationAppliesOverStage7Schema проверяет миграцию 00013 поверх
// базы этапов 4–7 с сохранением существующих встреч, тем и пользователей.
// TestPosterRolesMigration проверяет миграцию 00025: заглушки получают роль
// telegram, загруженные афиши остаются both.
func TestPosterRolesMigration(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "posters.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1&_txlock=immediate")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	sub, err := fs.Sub(migrationsFS, "migrations")
	require.NoError(t, err)
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, sub)
	require.NoError(t, err)
	_, err = provider.UpTo(ctx, 24)
	require.NoError(t, err)

	_, err = db.Exec(`INSERT INTO meeting (id, slug, starts_at, local_date, local_time, tz, place, status, source, created_at, updated_at)
		VALUES (1, 'placeholder-meeting', 1800000000, '2027-01-15', '19:00', 'Europe/Belgrade', '', 'scheduled', 'created', 1, 1),
		       (2, 'uploaded-meeting', 1800000000, '2027-01-15', '19:00', 'Europe/Belgrade', '', 'scheduled', 'manual', 1, 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO poster_asset (meeting_id, source, mime_type, data, is_current, created_at)
		VALUES (1, 'placeholder', 'image/png', X'00', 1, 1),
		       (2, 'uploaded', 'image/jpeg', X'00', 1, 1)`)
	require.NoError(t, err)

	require.NoError(t, Migrate(ctx, db))

	var placeholderRole, uploadedRole string
	require.NoError(t, db.QueryRow(`SELECT role FROM poster_asset WHERE meeting_id = 1`).Scan(&placeholderRole))
	require.NoError(t, db.QueryRow(`SELECT role FROM poster_asset WHERE meeting_id = 2`).Scan(&uploadedRole))
	assert.Equal(t, PosterRoleTelegram, placeholderRole)
	assert.Equal(t, PosterRoleBoth, uploadedRole)
}

func TestStage8MigrationAppliesOverStage7Schema(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "stage7.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1&_txlock=immediate")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	sub, err := fs.Sub(migrationsFS, "migrations")
	require.NoError(t, err)
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, sub)
	require.NoError(t, err)
	_, err = provider.UpTo(ctx, 12)
	require.NoError(t, err)

	_, err = db.Exec(`INSERT INTO club_user (tg_id, username, first_name, last_name, seen_at) VALUES (88, 'member', 'Член', '', 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO meeting (id, slug, starts_at, local_date, local_time, tz, place, status, source, created_at, updated_at)
		VALUES (5, '2026-12-20', 1766250000, '2026-12-20', '19:00', 'Europe/Belgrade', 'Чердак Чая', 'scheduled', 'created', 1, 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO meeting_topic (id, meeting_id, position, text) VALUES (7, 5, 1, 'Старая тема')`)
	require.NoError(t, err)

	require.NoError(t, Migrate(ctx, db))

	var topic string
	require.NoError(t, db.QueryRow(`SELECT text FROM meeting_topic WHERE id = 7`).Scan(&topic))
	assert.Equal(t, "Старая тема", topic)

	_, err = db.Exec(`INSERT INTO rsvp_round (meeting_id, starts_at, local_date, local_time, tz, place, publish_at, deadline_at, state, created_at, updated_at)
		VALUES (5, 1766250000, '2026-12-20', '19:00', 'Europe/Belgrade', 'Чердак Чая', 1766120400, 1766246400, 'scheduled', 1, 1)`)
	require.NoError(t, err)

	_, err = db.Exec(`INSERT INTO feedback_survey (meeting_id, state, created_by, created_at, opened_at)
		VALUES (5, 'open', 88, 1, 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO feedback_survey (meeting_id, state, created_by, created_at, opened_at)
		VALUES (5, 'open', 88, 1, 1)`)
	require.Error(t, err, "должен быть только один открытый опрос")
}
