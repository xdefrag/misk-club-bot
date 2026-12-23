package store_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"misk-club-bot/internal/store"
)

func openStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(context.Background(), dir)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, st.Close()) })
	return st, filepath.Join(dir, "misk.db")
}

func TestSeedSettingsAndTemplates(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()

	name, err := st.Setting(ctx, "club.name")
	require.NoError(t, err)
	assert.Equal(t, "Институт Мискатоник", name)

	templates, err := st.ActiveTemplates(ctx)
	require.NoError(t, err)
	assert.Len(t, templates, 375)

	version, err := st.ActiveTemplate(ctx, "announcement")
	require.NoError(t, err)
	assert.Equal(t, int64(5), version.Version)
	assert.Equal(t, int64(1), version.IsActive)
}

func TestAcceptUpdateIgnoresDuplicates(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()

	fresh, err := st.AcceptUpdate(ctx, 42, "message", []byte(`{"update_id":42}`))
	require.NoError(t, err)
	assert.True(t, fresh)

	fresh, err = st.AcceptUpdate(ctx, 42, "message", []byte(`{"update_id":42}`))
	require.NoError(t, err)
	assert.False(t, fresh)

	pending, err := st.PendingUpdates(ctx)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	assert.Equal(t, int64(42), pending[0].UpdateID)
	assert.Equal(t, "new", pending[0].Status)

	require.NoError(t, st.FinishUpdate(ctx, 42, "done", 0))
	pending, err = st.PendingUpdates(ctx)
	require.NoError(t, err)
	assert.Empty(t, pending)

	require.NoError(t, st.FinishUpdate(ctx, 42, "failed", 5))
	pending, err = st.PendingUpdates(ctx)
	require.NoError(t, err)
	assert.Empty(t, pending, "сбойные обновления не повторяются после перезапуска")

	record, err := st.InboundUpdate(ctx, 42)
	require.NoError(t, err)
	assert.Equal(t, "failed", record.Status)
	assert.Equal(t, int64(1), record.Attempts)

	fresh, err = st.AcceptUpdate(ctx, 44, "message", []byte(`{"update_id":44}`))
	require.NoError(t, err)
	require.True(t, fresh)
	expired, err := st.ExpireUpdates(ctx, 100)
	require.NoError(t, err)
	assert.Zero(t, expired, "свежее обновление не истекает")

	fresh, err = st.AcceptUpdate(ctx, 43, "message", []byte(`{"update_id":43}`))
	require.NoError(t, err)
	require.True(t, fresh)
	expired, err = st.ExpireUpdates(ctx, 1<<62)
	require.NoError(t, err)
	assert.Equal(t, int64(2), expired)
	pending, err = st.PendingUpdates(ctx)
	require.NoError(t, err)
	assert.Empty(t, pending)
	record, err = st.InboundUpdate(ctx, 43)
	require.NoError(t, err)
	assert.Equal(t, "expired", record.Status)
}

func TestPruneUpdatesUsesTerminalStatusesAndTimeBoundary(t *testing.T) {
	st, path := openStore(t)
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	const cutoff = int64(1_800_000_000)
	cases := []struct {
		id         int64
		status     string
		receivedAt int64
	}{
		{1, "done", cutoff - 1},
		{2, "failed", cutoff - 1},
		{3, "expired", cutoff - 1},
		{4, "new", cutoff - 1},
		{5, "done", cutoff},
		{6, "done", cutoff + 1},
	}
	for _, tc := range cases {
		_, err := st.AcceptUpdate(ctx, tc.id, "message", []byte(`{}`))
		require.NoError(t, err)
		_, err = db.Exec("UPDATE inbound_update SET status = ?, received_at = ? WHERE update_id = ?",
			tc.status, tc.receivedAt, tc.id)
		require.NoError(t, err)
	}

	deleted, err := st.PruneUpdates(ctx, cutoff)
	require.NoError(t, err)
	assert.Equal(t, int64(3), deleted)

	for _, id := range []int64{1, 2, 3} {
		_, err := st.InboundUpdate(ctx, id)
		assert.True(t, store.ErrNoRows(err), "update %d должен быть удалён", id)
	}
	for _, id := range []int64{4, 5, 6} {
		_, err := st.InboundUpdate(ctx, id)
		assert.NoError(t, err, "update %d должен остаться", id)
	}
}

func TestPruneErrorsKeepsReferencedAndBoundaryEntries(t *testing.T) {
	st, path := openStore(t)
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	const cutoff = int64(1_800_000_000)
	insertError := func(at int64) int64 {
		id, err := st.LogError(ctx, "test", assert.AnError, nil)
		require.NoError(t, err)
		_, err = db.Exec("UPDATE error_entry SET at = ? WHERE id = ?", at, id)
		require.NoError(t, err)
		return id
	}

	unreferenced := insertError(cutoff - 1)
	referencedByUpdate := insertError(cutoff - 1)
	referencedByAction := insertError(cutoff - 1)
	atBoundary := insertError(cutoff)
	fresh := insertError(cutoff + 1)

	_, err = st.AcceptUpdate(ctx, 500, "message", []byte(`{}`))
	require.NoError(t, err)
	require.NoError(t, st.FinishUpdate(ctx, 500, "failed", referencedByUpdate))

	m, err := st.CreateMeeting(ctx, store.Meeting{
		Slug:      "prune-errors",
		StartsAt:  cutoff,
		LocalDate: "2027-01-15",
		LocalTime: "19:00",
		TZ:        "Europe/Belgrade",
		Status:    "scheduled",
		Source:    "manual",
	}, nil, store.PosterAsset{Source: "placeholder", MimeType: "image/png", Data: []byte("png")},
		store.AuditEntry{Action: "meeting.created"})
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO scheduled_action (meeting_id, round_id, kind, run_at, state, attempts, error_id, created_at, updated_at)
		VALUES (?, NULL, 'rsvp_publish', ?, 'needs_attention', 1, ?, ?, ?)`,
		m.ID, cutoff, referencedByAction, cutoff, cutoff)
	require.NoError(t, err)

	deleted, err := st.PruneErrors(ctx, cutoff)
	require.NoError(t, err)
	assert.Equal(t, int64(1), deleted)

	entries, err := st.ErrorEntries(ctx, 100)
	require.NoError(t, err)
	remaining := map[int64]bool{}
	for _, entry := range entries {
		remaining[entry.ID] = true
	}
	assert.False(t, remaining[unreferenced])
	assert.True(t, remaining[referencedByUpdate])
	assert.True(t, remaining[referencedByAction])
	assert.True(t, remaining[atBoundary])
	assert.True(t, remaining[fresh])
}

func TestCreateMeetingWritesAuditAndTopics(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()

	m, err := st.CreateMeeting(ctx, store.Meeting{
		Slug:      "2026-12-12",
		StartsAt:  1_800_000_000,
		LocalDate: "2026-12-12",
		LocalTime: "19:00",
		TZ:        "Europe/Belgrade",
		Status:    "scheduled",
		Source:    "created",
	}, []string{"Первая тема", "Вторая тема"}, store.PosterAsset{
		Source:   "placeholder",
		MimeType: "image/png",
		Data:     []byte("png"),
	}, store.AuditEntry{Action: "meeting.created", ActorType: "admin", ActorTGID: 100, ActorName: "Админ"})
	require.NoError(t, err)
	require.NotZero(t, m.ID)

	topics, err := st.Topics(ctx, m.ID)
	require.NoError(t, err)
	require.Len(t, topics, 2)
	assert.Equal(t, int64(1), topics[0].Position)
	assert.Equal(t, "Первая тема", topics[0].Text)

	audit, err := st.AuditEntries(ctx, 10)
	require.NoError(t, err)
	require.Len(t, audit, 1)
	assert.Equal(t, "meeting.created", audit[0].Action)
	assert.Equal(t, m.ID, audit[0].EntityID)
	assert.Equal(t, "Админ", audit[0].ActorName)

	poster, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, store.PosterRoleTelegram, poster.Role)
	assert.Equal(t, int64(1), poster.IsCurrent)
}

func TestBackupAndRestore(t *testing.T) {
	ctx := context.Background()
	sourceDir := t.TempDir()
	st, err := store.Open(ctx, sourceDir)
	require.NoError(t, err)

	_, err = st.CreateMeeting(ctx, store.Meeting{
		Slug:      "2026-12-14",
		StartsAt:  1_800_000_000,
		LocalDate: "2026-12-14",
		LocalTime: "19:00",
		TZ:        "Europe/Belgrade",
		Status:    "scheduled",
		Source:    "manual",
	}, []string{"Архивная тема"}, store.PosterAsset{Source: "placeholder", MimeType: "image/png", Data: []byte("png")},
		store.AuditEntry{Action: "meeting.created", ActorType: "admin", ActorTGID: 100, ActorName: "Админ"})
	require.NoError(t, err)

	backupPath := filepath.Join(t.TempDir(), "backup.db")
	require.NoError(t, st.Backup(ctx, backupPath))
	require.NoError(t, st.Close())

	data, err := os.ReadFile(backupPath)
	require.NoError(t, err)
	require.NotEmpty(t, data)

	restoreDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(restoreDir, "misk.db"), data, 0o600))
	restored, err := store.Open(ctx, restoreDir)
	require.NoError(t, err)
	defer func() { _ = restored.Close() }()

	m, err := restored.MeetingBySlug(ctx, "2026-12-14")
	require.NoError(t, err)
	assert.Equal(t, "manual", m.Source)
	topics, err := restored.Topics(ctx, m.ID)
	require.NoError(t, err)
	require.Len(t, topics, 1)
	assert.Equal(t, "Архивная тема", topics[0].Text)
}

func TestAppendOnlyTriggers(t *testing.T) {
	st, path := openStore(t)
	ctx := context.Background()

	_, err := st.CreateMeeting(ctx, store.Meeting{
		Slug:      "2026-12-13",
		StartsAt:  1_800_000_000,
		LocalDate: "2026-12-13",
		LocalTime: "19:00",
		TZ:        "Europe/Belgrade",
		Status:    "scheduled",
		Source:    "created",
	}, nil, store.PosterAsset{Source: "placeholder", MimeType: "image/png", Data: []byte("png")},
		store.AuditEntry{Action: "meeting.created", ActorType: "admin", ActorTGID: 100, ActorName: "Админ"})
	require.NoError(t, err)

	_, err = st.LogError(ctx, "test", assert.AnError, nil)
	require.NoError(t, err)
	_, err = st.AcceptUpdate(ctx, 77, "message", []byte(`{}`))
	require.NoError(t, err)
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 100}))
	require.NoError(t, st.SaveMembershipObservation(ctx, store.MembershipObservation{
		UserID: 100, Resource: "chat", State: "member", Source: "event",
	}))

	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	for _, query := range []string{
		"UPDATE audit_entry SET action = 'changed'",
		"DELETE FROM audit_entry",
		"UPDATE template_version SET text = 'changed'",
		"DELETE FROM template_version",
		"DELETE FROM audit_entry",
		"DELETE FROM membership_observation",
	} {
		_, err := db.Exec(query)
		assert.Error(t, err, query)
	}

	_, err = db.Exec("UPDATE template_version SET is_active = 0 WHERE id = 1")
	assert.NoError(t, err)
}

func TestSettingOrDistinguishesMissingAndError(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()

	value, err := st.SettingOr(ctx, "missing.setting", "fallback")
	require.NoError(t, err)
	assert.Equal(t, "fallback", value)

	closed, err := store.Open(ctx, t.TempDir())
	require.NoError(t, err)
	require.NoError(t, closed.Close())
	_, err = closed.SettingOr(ctx, "club.name", "")
	assert.Error(t, err)
}

func TestMeetingByOriginUpdateAndVisiblePoster(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()

	m, err := st.CreateMeeting(ctx, store.Meeting{
		Slug:           "origin",
		StartsAt:       1_800_000_000,
		LocalDate:      "2026-12-20",
		LocalTime:      "19:00",
		TZ:             "Europe/Belgrade",
		Status:         "scheduled",
		Source:         "created",
		OriginUpdateID: sql.NullInt64{Int64: 555, Valid: true},
	}, nil, store.PosterAsset{Source: "placeholder", MimeType: "image/png", Data: []byte("png")},
		store.AuditEntry{Action: "meeting.created", ActorType: "admin", ActorTGID: 100, ActorName: "Админ"})
	require.NoError(t, err)

	found, err := st.MeetingByOriginUpdate(ctx, 555)
	require.NoError(t, err)
	assert.Equal(t, m.ID, found.ID)

	poster, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	_, err = st.VisiblePoster(ctx, poster.ID)
	assert.True(t, store.ErrNoRows(err))

	require.NoError(t, st.UpdateMeeting(ctx, m.ID, map[string]any{"source": "manual"}, store.AuditEntry{Action: "meeting.source_changed"}))
	_, err = st.VisiblePoster(ctx, poster.ID)
	assert.NoError(t, err)
}

func TestImportArchiveMeetingIsIdempotent(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()

	m := store.Meeting{
		Slug:        "2025-07-22",
		StartsAt:    1_753_210_800,
		LocalDate:   "2025-07-22",
		LocalTime:   "19:00",
		TZ:          "Europe/Belgrade",
		Place:       "Чайный Чел",
		Title:       "Первое собрание",
		Description: "Описание",
		Status:      "scheduled",
		Source:      "manual",
	}
	poster := &store.PosterAsset{MimeType: "image/jpeg", Data: []byte("jpeg")}

	created, err := st.ImportArchiveMeeting(ctx, m, []string{"Первая тема"}, poster)
	require.NoError(t, err)
	assert.True(t, created)

	created, err = st.ImportArchiveMeeting(ctx, m, []string{"Первая тема"}, poster)
	require.NoError(t, err)
	assert.False(t, created)

	found, err := st.MeetingBySlug(ctx, m.Slug)
	require.NoError(t, err)
	assert.Equal(t, "manual", found.Source)
	topics, err := st.Topics(ctx, found.ID)
	require.NoError(t, err)
	require.Len(t, topics, 1)
	assert.Equal(t, "Первая тема", topics[0].Text)

	current, err := st.SitePoster(ctx, found.ID)
	require.NoError(t, err)
	assert.Equal(t, []byte("jpeg"), current.Data)

	created, err = st.ImportArchiveMeeting(ctx, m, []string{"Обновлённая тема"}, nil)
	require.NoError(t, err)
	assert.False(t, created)
	topics, err = st.Topics(ctx, found.ID)
	require.NoError(t, err)
	require.Len(t, topics, 1)
	assert.Equal(t, "Обновлённая тема", topics[0].Text)
}

func TestImportArchiveMeetingRejectsCreatedSlug(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()

	_, err := st.CreateMeeting(ctx, store.Meeting{
		Slug:      "2026-12-21",
		StartsAt:  1_800_000_000,
		LocalDate: "2026-12-21",
		LocalTime: "19:00",
		TZ:        "Europe/Belgrade",
		Status:    "scheduled",
		Source:    "created",
	}, nil, store.PosterAsset{Source: "placeholder", MimeType: "image/png", Data: []byte("png")},
		store.AuditEntry{Action: "meeting.created"})
	require.NoError(t, err)

	_, err = st.ImportArchiveMeeting(ctx, store.Meeting{
		Slug:      "2026-12-21",
		StartsAt:  1_800_000_000,
		LocalDate: "2026-12-21",
		LocalTime: "19:00",
		TZ:        "Europe/Belgrade",
		Place:     "Чердак Чая",
		Status:    "scheduled",
		Source:    "manual",
	}, []string{"Тема"}, nil)
	assert.Error(t, err)
}
