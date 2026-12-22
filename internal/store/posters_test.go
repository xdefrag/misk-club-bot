package store_test

import (
	"bytes"
	"context"
	"database/sql"
	"image"
	"image/png"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"misk-club-bot/internal/store"
)

func createTestMeeting(t *testing.T, st *store.Store, slug string) store.Meeting {
	t.Helper()
	m, err := st.CreateMeeting(context.Background(), store.Meeting{
		Slug:      slug,
		StartsAt:  1_800_000_000,
		LocalDate: "2027-01-15",
		LocalTime: "19:00",
		TZ:        "Europe/Belgrade",
		Status:    "scheduled",
		Source:    "created",
	}, nil, store.PosterAsset{
		Source:   "placeholder",
		MimeType: "image/png",
		Data:     []byte("placeholder"),
	}, store.AuditEntry{Action: "meeting.created"})
	require.NoError(t, err)
	return m
}

func TestPosterSelectionAndUniqueness(t *testing.T) {
	ctx := context.Background()
	st, path := openStore(t)
	m := createTestMeeting(t, st, "posters")

	// Пока есть только заглушка, для сайта афиши нет.
	_, err := st.SitePoster(ctx, m.ID)
	assert.True(t, store.ErrNoRows(err))
	tg, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, store.PosterRoleTelegram, tg.Role)
	assert.Equal(t, "placeholder", tg.Source)

	site, err := st.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role: store.PosterRoleSite, Source: "uploaded", MimeType: "image/png", Data: []byte("site"),
	}, store.AuditEntry{Action: "poster.replaced"})
	require.NoError(t, err)
	gotSite, err := st.SitePoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, site.ID, gotSite.ID)
	gotTG, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, tg.ID, gotTG.ID)

	// Повторная замена той же роли оставляет одну текущую строку.
	site2, err := st.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role: store.PosterRoleSite, Source: "uploaded", MimeType: "image/png", Data: []byte("site-2"),
	}, store.AuditEntry{Action: "poster.replaced"})
	require.NoError(t, err)
	gotSite, err = st.SitePoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, site2.ID, gotSite.ID)

	// Нельзя вставить вторую текущую строку той же роли напрямую.
	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1")
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO poster_asset (meeting_id, role, source, mime_type, data, is_current, created_at)
		VALUES (?, 'site', 'uploaded', 'image/png', X'00', 1, 1)`, m.ID)
	require.Error(t, err)
	require.NoError(t, db.Close())

	_, err = st.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role: store.PosterRoleSite, Source: "uploaded", MimeType: "image/png", Data: []byte("site-3"),
	}, store.AuditEntry{Action: "poster.replaced"})
	require.NoError(t, err)
	gotSite, err = st.SitePoster(ctx, m.ID)
	require.NoError(t, err)
	_, err = st.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role: store.PosterRoleSite, Source: "uploaded", MimeType: "image/png", Data: []byte("site-4"),
	}, store.AuditEntry{Action: "poster.replaced"})
	require.NoError(t, err)
	gotSite, err = st.SitePoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, []byte("site-4"), gotSite.Data)

	// Ручная афиша Telegram главнее сайта и заглушки.
	manual, err := st.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role: store.PosterRoleTelegram, Source: "uploaded", MimeType: "image/jpeg", Data: []byte("manual"),
	}, store.AuditEntry{Action: "poster.replaced"})
	require.NoError(t, err)
	gotTG, err = st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, manual.ID, gotTG.ID)

	// RemoveCurrentPoster снимает только свою роль.
	require.NoError(t, st.RemoveCurrentPoster(ctx, m.ID, store.PosterRoleTelegram, store.AuditEntry{Action: "poster.removed"}))
	_, err = st.TelegramPoster(ctx, m.ID)
	assert.True(t, store.ErrNoRows(err), "ручная снята, а прежняя заглушка уже не текущая")
	gotSite, err = st.SitePoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, []byte("site-4"), gotSite.Data)
}

func TestPosterSelectionFallsBackToBoth(t *testing.T) {
	ctx := context.Background()
	st, _ := openStore(t)
	m := createTestMeeting(t, st, "both")
	require.NoError(t, st.RemoveCurrentPoster(ctx, m.ID, store.PosterRoleTelegram, store.AuditEntry{Action: "poster.removed"}))

	both, err := st.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role: store.PosterRoleBoth, Source: "uploaded", MimeType: "image/jpeg", Data: []byte("both"),
	}, store.AuditEntry{Action: "poster.replaced"})
	require.NoError(t, err)

	for _, get := range []func(context.Context, int64) (store.PosterAsset, error){st.SitePoster, st.TelegramPoster} {
		got, err := get(ctx, m.ID)
		require.NoError(t, err)
		assert.Equal(t, both.ID, got.ID)
	}
}

func TestPruneAutoPosters(t *testing.T) {
	ctx := context.Background()
	st, _ := openStore(t)
	m := createTestMeeting(t, st, "prune")

	manual, err := st.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role: store.PosterRoleTelegram, Source: "uploaded", MimeType: "image/png", Data: []byte("manual"),
	}, store.AuditEntry{Action: "poster.replaced"})
	require.NoError(t, err)

	auto1, err := st.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role: store.PosterRoleTelegram, Source: "uploaded", MimeType: "image/png", Data: []byte("auto-1"), RenderKey: "key-1",
	}, store.AuditEntry{Action: "poster.replaced"})
	require.NoError(t, err)
	version, err := st.ActiveTemplate(ctx, "announcement")
	require.NoError(t, err)
	_, err = st.SavePublication(ctx, store.ChannelPublication{
		MeetingID:         m.ID,
		TGChatID:          -200,
		TGMessageID:       10,
		State:             "active",
		TemplateKey:       "announcement",
		TemplateVersionID: version.ID,
		Caption:           "caption",
		PosterID:          auto1.ID,
	}, store.AuditEntry{Action: "announcement.published"})
	require.NoError(t, err)

	auto2, err := st.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role: store.PosterRoleTelegram, Source: "uploaded", MimeType: "image/png", Data: []byte("auto-2"), RenderKey: "key-2",
	}, store.AuditEntry{Action: "poster.replaced"})
	require.NoError(t, err)
	siteCurrent, err := st.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role: store.PosterRoleSite, Source: "uploaded", MimeType: "image/png", Data: []byte("site-current"),
	}, store.AuditEntry{Action: "poster.replaced"})
	require.NoError(t, err)
	current, err := st.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role: store.PosterRoleTelegram, Source: "uploaded", MimeType: "image/png", Data: []byte("auto-3"), RenderKey: "key-3",
	}, store.AuditEntry{Action: "poster.replaced"})
	require.NoError(t, err)

	deleted, err := st.PruneAutoPosters(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), deleted)

	for _, id := range []int64{auto1.ID, current.ID, manual.ID, siteCurrent.ID} {
		_, err := st.Poster(ctx, id)
		assert.NoError(t, err, "строка %d должна остаться", id)
	}
	_, err = st.Poster(ctx, auto2.ID)
	assert.True(t, store.ErrNoRows(err))
}

func TestPosterMetaSkipsData(t *testing.T) {
	ctx := context.Background()
	st, _ := openStore(t)
	m := createTestMeeting(t, st, "poster-meta")

	img := image.NewRGBA(image.Rect(0, 0, 30, 45))
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	// Размеры не переданы, как у старых строк: их нужно вычислить из картинки.
	site, err := st.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role: store.PosterRoleSite, Source: "uploaded", MimeType: "image/png", Data: buf.Bytes(),
	}, store.AuditEntry{})
	require.NoError(t, err)

	meta, err := st.SitePosterMeta(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, site.ID, meta.ID)
	assert.Equal(t, store.PosterRoleSite, meta.Role)
	assert.Equal(t, int64(30), meta.Width)
	assert.Equal(t, int64(45), meta.Height)
	assert.Nil(t, meta.Data)

	tg, err := st.TelegramPosterMeta(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, "placeholder", tg.Source)
	assert.Nil(t, tg.Data)
}
