package store_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"misk-club-bot/internal/store"
)

func TestSaveUserPersonaValidationAndSingleOwner(t *testing.T) {
	st, path := openStore(t)
	ctx := context.Background()
	seedPlayer(t, st, 42, "Тест", "tester")
	catalog := builtinPersonas(t)

	persona, err := st.SaveUserPersona(ctx, catalog, 42, "burroughs", "  Лис  ", 100)
	require.NoError(t, err)
	assert.NotZero(t, persona.ID)
	assert.Equal(t, int64(42), persona.OwnerTGID)
	assert.Equal(t, "burroughs", persona.Base)
	assert.Equal(t, "Лис", persona.Name)
	assert.Empty(t, persona.Items)
	firstID := persona.ID

	updated, err := st.SaveUserPersona(ctx, catalog, 42, "mission", "Новое имя", 200)
	require.NoError(t, err)
	assert.Equal(t, firstID, updated.ID)
	assert.Equal(t, "mission", updated.Base)
	assert.Equal(t, "Новое имя", updated.Name)

	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	var count, createdAt, updatedAt int64
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM persona WHERE owner_tg_id = 42`).Scan(&count))
	assert.Equal(t, int64(1), count)
	require.NoError(t, db.QueryRow(`SELECT created_at, updated_at FROM persona WHERE owner_tg_id = 42`).Scan(&createdAt, &updatedAt))
	assert.Equal(t, int64(100), createdAt)
	assert.Equal(t, int64(200), updatedAt)

	long := strings.Repeat("я", 32)
	valid, err := st.SaveUserPersona(ctx, catalog, 42, "lemur", long, 250)
	require.NoError(t, err)
	assert.Equal(t, long, valid.Name)

	for _, raw := range []string{"", "   ", strings.Repeat("я", 33), "a\x00b", "a\nb", "a\tb", "\x7f"} {
		_, err := st.SaveUserPersona(ctx, catalog, 42, "burroughs", raw, 300)
		assert.ErrorIs(t, err, store.ErrPersonaInvalidName, "%q", raw)
	}
	_, err = st.SaveUserPersona(ctx, catalog, 42, "ghost", "Имя", 300)
	assert.ErrorIs(t, err, store.ErrPersonaUnknownBase)

	current, err := st.UserPersona(ctx, 42)
	require.NoError(t, err)
	assert.Equal(t, firstID, current.ID)
	assert.Equal(t, "lemur", current.Base)
	assert.Equal(t, long, current.Name)

	_, err = st.UserPersona(ctx, 999)
	require.Error(t, err)
	assert.True(t, store.ErrNoRows(err))
}

func TestPersonaItemsReplaceAndOwnership(t *testing.T) {
	st, path := openStore(t)
	ctx := context.Background()
	seedPlayer(t, st, 42, "Первый", "")
	seedPlayer(t, st, 43, "Второй", "")
	catalog := builtinPersonas(t)

	own, err := st.SaveUserPersona(ctx, catalog, 42, "burroughs", "Первый", 100)
	require.NoError(t, err)
	foreign, err := st.SaveUserPersona(ctx, catalog, 43, "mission", "Чужой", 100)
	require.NoError(t, err)

	require.NoError(t, st.SaveItem(ctx, store.Item{Slug: "hat", Slot: "head", Title: "Шляпа"}))
	require.NoError(t, st.SaveItem(ctx, store.Item{Slug: "hat", Slot: "head", Title: "Новая шляпа"}))
	err = st.SaveItem(ctx, store.Item{Slug: "hat", Slot: "face", Title: "Другая"})
	assert.ErrorIs(t, err, store.ErrItemSlotChanged)
	require.NoError(t, st.SaveItem(ctx, store.Item{Slug: "glasses", Slot: "face", Title: "Очки"}))
	require.NoError(t, st.SaveItem(ctx, store.Item{Slug: "hat2", Slot: "head", Title: "Вторая шляпа"}))

	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	var title string
	require.NoError(t, db.QueryRow(`SELECT title FROM item WHERE slug = 'hat'`).Scan(&title))
	assert.Equal(t, "Новая шляпа", title)

	require.NoError(t, st.EquipItem(ctx, 42, "hat", 200))
	got, err := st.UserPersona(ctx, 42)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"head": "hat"}, got.Items)
	var updatedAt int64
	require.NoError(t, db.QueryRow(`SELECT updated_at FROM persona WHERE owner_tg_id = 42`).Scan(&updatedAt))
	assert.Equal(t, int64(200), updatedAt)

	require.NoError(t, st.EquipItem(ctx, 42, "glasses", 210))
	require.NoError(t, st.EquipItem(ctx, 42, "hat2", 220))
	got, err = st.UserPersona(ctx, 42)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"head": "hat2", "face": "glasses"}, got.Items)

	// Сохранение персоны сохраняет id, created_at и надетые вещи.
	saved, err := st.SaveUserPersona(ctx, catalog, 42, "mission", "Обновлённый", 230)
	require.NoError(t, err)
	assert.Equal(t, own.ID, saved.ID)
	assert.Equal(t, map[string]string{"head": "hat2", "face": "glasses"}, saved.Items)
	var createdAt int64
	require.NoError(t, db.QueryRow(`SELECT created_at FROM persona WHERE owner_tg_id = 42`).Scan(&createdAt))
	assert.Equal(t, int64(100), createdAt)

	foreignAfter, err := st.UserPersona(ctx, 43)
	require.NoError(t, err)
	assert.Equal(t, foreign.ID, foreignAfter.ID)
	assert.Equal(t, "mission", foreignAfter.Base)
	assert.Equal(t, "Чужой", foreignAfter.Name)
	assert.Empty(t, foreignAfter.Items)

	require.NoError(t, st.UnequipItem(ctx, 42, "head", 300))
	got, err = st.UserPersona(ctx, 42)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"face": "glasses"}, got.Items)
	require.NoError(t, db.QueryRow(`SELECT updated_at FROM persona WHERE owner_tg_id = 42`).Scan(&updatedAt))
	assert.Equal(t, int64(300), updatedAt)

	require.NoError(t, st.UnequipItem(ctx, 42, "head", 310))
	require.NoError(t, db.QueryRow(`SELECT updated_at FROM persona WHERE owner_tg_id = 42`).Scan(&updatedAt))
	assert.Equal(t, int64(310), updatedAt)

	err = st.EquipItem(ctx, 42, "unknown", 320)
	require.Error(t, err)
	assert.True(t, store.ErrNoRows(err))
	err = st.EquipItem(ctx, 999, "hat", 320)
	require.Error(t, err)
	assert.True(t, store.ErrNoRows(err))
	err = st.UnequipItem(ctx, 999, "head", 320)
	require.Error(t, err)
	assert.True(t, store.ErrNoRows(err))
}
