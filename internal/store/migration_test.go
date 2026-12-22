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

func TestPersonaMigrationMovesGamesAndCopiesName(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "persona.db")
	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1&_txlock=immediate")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	sub, err := fs.Sub(migrationsFS, "migrations")
	require.NoError(t, err)
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, sub)
	require.NoError(t, err)
	_, err = provider.UpTo(ctx, 33)
	require.NoError(t, err)

	_, err = db.Exec(`INSERT INTO club_user (tg_id, username, first_name, last_name, seen_at) VALUES (42, 'tester', 'Тест', '', 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO game_level (id, game, slug, title, position, type_ms, hold_ms)
		VALUES (7, 'knowledge', 'demo', 'Пример', 1, 35, 3000)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO game_line (level_id, position, speaker, text, hold_ms, answer_start, answer_end, label)
		VALUES (7, 1, 'burroughs', 'Дом арка', NULL, 2, 6, 'zigzag'),
		       (7, 2, 'mission', 'Кот проснулся', 500, 2, 7, 'quasar')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO game_run (id, token_hash, level_id, user_tg_id, lines_total, started_at, finished_at, score, hits)
		VALUES (3, 'hash', 7, 42, 2, 1000, 1002, 100, 1)`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO game_tap (run_id, line_position, char_index, hit, points, label, created_at)
		VALUES (3, 1, 2, 1, 100, 'zigzag', 1001)`)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE template_version SET is_active = 0
		WHERE template_key = 'site.miniapp.games.speaker_burroughs' AND version = 1`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO template_version (template_key, version, text, author, created_at, is_active)
		VALUES ('site.miniapp.games.speaker_burroughs', 2, 'Изменённый Берроуз', 'admin', unixepoch(), 1)`)
	require.NoError(t, err)

	_, err = provider.UpTo(ctx, 34)
	require.NoError(t, err)

	rows, err := db.Query(`SELECT role, persona FROM game_cast WHERE level_id = 7 ORDER BY role`)
	require.NoError(t, err)
	var cast []string
	for rows.Next() {
		var role, persona string
		require.NoError(t, rows.Scan(&role, &persona))
		cast = append(cast, role+"="+persona)
	}
	require.NoError(t, rows.Close())
	assert.Equal(t, []string{"left=burroughs", "right=mission"}, cast)

	rows, err = db.Query(`SELECT role FROM game_line WHERE level_id = 7 ORDER BY position`)
	require.NoError(t, err)
	var roles []string
	for rows.Next() {
		var role string
		require.NoError(t, rows.Scan(&role))
		roles = append(roles, role)
	}
	require.NoError(t, rows.Close())
	assert.Equal(t, []string{"left", "right"}, roles)

	var score, hits int64
	require.NoError(t, db.QueryRow(`SELECT score, hits FROM game_run WHERE id = 3`).Scan(&score, &hits))
	assert.Equal(t, int64(100), score)
	assert.Equal(t, int64(1), hits)
	var taps int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM game_tap WHERE run_id = 3`).Scan(&taps))
	assert.Equal(t, 1, taps)

	var name string
	require.NoError(t, db.QueryRow(`SELECT text FROM template_version
		WHERE template_key = 'persona.burroughs.name' AND is_active = 1`).Scan(&name))
	assert.Equal(t, "Изменённый Берроуз", name)

	_, err = provider.DownTo(ctx, 33)
	require.NoError(t, err)

	rows, err = db.Query(`SELECT speaker FROM game_line WHERE level_id = 7 ORDER BY position`)
	require.NoError(t, err)
	var speakers []string
	for rows.Next() {
		var speaker string
		require.NoError(t, rows.Scan(&speaker))
		speakers = append(speakers, speaker)
	}
	require.NoError(t, rows.Close())
	assert.Equal(t, []string{"burroughs", "mission"}, speakers)

	var newTables int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM sqlite_master
		WHERE type = 'table' AND name IN ('game_cast', 'persona', 'item', 'persona_item')`).Scan(&newTables))
	assert.Equal(t, 0, newTables)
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
