package bot_test

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

func testPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 5), G: uint8(y * 7), B: 80, A: 255})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func hasInlineButton(markup telegram.Markup, data string) bool {
	if markup.Inline == nil {
		return false
	}
	for _, row := range markup.Inline.Rows {
		for _, button := range row {
			if button.Data == data {
				return true
			}
		}
	}
	return false
}

func hasText(fake *fakeTelegram, substr string) bool {
	for _, item := range fake.texts {
		if strings.Contains(item.text, substr) {
			return true
		}
	}
	return false
}

func TestCreateMeetingCreatesTelegramPlaceholder(t *testing.T) {
	st, fake, service := newService(t)
	m := createMeeting(t, st, fake, service)
	poster, err := st.TelegramPoster(context.Background(), m.ID)
	require.NoError(t, err)
	assert.Equal(t, store.PosterRoleTelegram, poster.Role)
	assert.Equal(t, "placeholder", poster.Source)
	assert.NotEmpty(t, poster.RenderKey)
	assert.Equal(t, int64(1080), poster.Width)
	assert.Equal(t, int64(1080), poster.Height)
}

func TestIllustrationUploadFlowAndRebuilds(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	m := createMeeting(t, st, fake, service)
	require.Len(t, fake.photos, 1)

	fake.callback(service, 100, fmt.Sprintf("mtg:poster:%d", m.ID))
	assert.Contains(t, fake.lastText().text, "иллюстрацию")
	illustration := testPNG(t, 40, 60)
	fake.downloadData = illustration
	service.HandleUpdate(ctx, fake.documentUpdate(100, "image/png", int64(len(illustration))))

	site, err := st.SitePoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, store.PosterRoleSite, site.Role)
	assert.Equal(t, int64(40), site.Width)
	assert.Equal(t, int64(60), site.Height)
	assert.Equal(t, illustration, site.Data)

	// Без названия для Telegram остаётся заглушка, публикация не меняется.
	tg, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, "placeholder", tg.Source)
	assert.Empty(t, fake.medias)
	assert.Len(t, fake.photos, 1, "без названия собранная афиша не появляется")

	fake.callback(service, 100, fmt.Sprintf("mtg:title:%d", m.ID))
	fake.send(service, 100, "Астролябия")
	tg, err = st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, store.PosterRoleTelegram, tg.Role)
	assert.Equal(t, "uploaded", tg.Source)
	assert.NotEmpty(t, tg.RenderKey)
	assert.Equal(t, int64(1080), tg.Width)
	assert.Equal(t, int64(1350), tg.Height)
	require.Len(t, fake.medias, 1)
	assert.Equal(t, tg.ID, mustPublication(t, st, m.ID).PosterID)

	// Повторная синхронизация ничего не пересобирает и не меняет медиа.
	mediasBefore := len(fake.medias)
	fake.callback(service, 100, fmt.Sprintf("mtg:sync:%d", m.ID))
	same, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, tg.ID, same.ID)
	assert.Len(t, fake.medias, mediasBefore)

	// Правка места пересобирает афишу и заменяет медиа.
	fake.callback(service, 100, fmt.Sprintf("mtg:place:%d", m.ID))
	fake.send(service, 100, "Новый зал, Город")
	moved, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.NotEqual(t, tg.ID, moved.ID)
	assert.NotEqual(t, tg.RenderKey, moved.RenderKey)
	assert.Len(t, fake.medias, mediasBefore+1)

	// Правка даты и времени тоже пересобирает афишу.
	mediasBefore = len(fake.medias)
	fake.callback(service, 100, fmt.Sprintf("mtg:dt:%d", m.ID))
	newDate := time.Now().In(texts.Location()).AddDate(0, 0, 3).Format("02.01.2006")
	fake.send(service, 100, newDate)
	rescheduled, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.NotEqual(t, moved.ID, rescheduled.ID)
	assert.NotEqual(t, moved.RenderKey, rescheduled.RenderKey)
	assert.Len(t, fake.medias, mediasBefore+1)
}

func TestIllustrationUploadSendsPreview(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	m := createMeeting(t, st, fake, service)
	fake.callback(service, 100, fmt.Sprintf("mtg:title:%d", m.ID))
	fake.send(service, 100, "Астролябия")

	fake.callback(service, 100, fmt.Sprintf("mtg:poster:%d", m.ID))
	illustration := testPNG(t, 50, 50)
	fake.downloadData = illustration
	service.HandleUpdate(ctx, fake.documentUpdate(100, "image/png", int64(len(illustration))))

	require.Len(t, fake.photos, 2)
	preview := fake.photos[1]
	assert.Equal(t, int64(100), preview.chatID)
	require.NotEmpty(t, preview.photo.Data)
	img, err := png.Decode(bytes.NewReader(preview.photo.Data))
	require.NoError(t, err)
	assert.Equal(t, 1080, img.Bounds().Dx())
	assert.Equal(t, 1350, img.Bounds().Dy())
	require.Len(t, fake.medias, 1)
}

func TestManualPosterNotOverwrittenAndRebuild(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	m := createMeeting(t, st, fake, service)
	fake.callback(service, 100, fmt.Sprintf("mtg:title:%d", m.ID))
	fake.send(service, 100, "Астролябия")
	fake.callback(service, 100, fmt.Sprintf("mtg:poster:%d", m.ID))
	illustration := testPNG(t, 40, 60)
	fake.downloadData = illustration
	service.HandleUpdate(ctx, fake.documentUpdate(100, "image/png", int64(len(illustration))))
	assembled, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, assembled.RenderKey)

	fake.callback(service, 100, fmt.Sprintf("mtg:tgposter:%d", m.ID))
	manualData := testPNG(t, 30, 30)
	fake.downloadData = manualData
	service.HandleUpdate(ctx, fake.documentUpdate(100, "image/png", int64(len(manualData))))
	manual, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, store.PosterRoleTelegram, manual.Role)
	assert.Equal(t, "uploaded", manual.Source)
	assert.Empty(t, manual.RenderKey)
	assert.Equal(t, manualData, manual.Data)
	assert.True(t, hasInlineButton(fake.lastText().markup, fmt.Sprintf("mtg:rebuildposter:%d", m.ID)))

	mediaCount := len(fake.medias)
	fake.callback(service, 100, fmt.Sprintf("mtg:title:%d", m.ID))
	fake.send(service, 100, "Новое название")
	stillManual, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, manual.ID, stillManual.ID)
	assert.Len(t, fake.medias, mediaCount, "ручная афиша не заменяется при правках")

	fake.callback(service, 100, fmt.Sprintf("mtg:rebuildposter:%d", m.ID))
	rebuilt, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.NotEqual(t, manual.ID, rebuilt.ID)
	assert.Equal(t, "uploaded", rebuilt.Source)
	assert.NotEmpty(t, rebuilt.RenderKey)
	assert.Len(t, fake.medias, mediaCount+1)
}

func TestOldBothPosterIsNotReplacedByPlaceholder(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	m := createMeeting(t, st, fake, service)
	require.NoError(t, st.RemoveCurrentPoster(ctx, m.ID, store.PosterRoleTelegram, store.AuditEntry{}))
	bothData := testPNG(t, 20, 20)
	both, err := st.ReplacePoster(ctx, m.ID, store.PosterAsset{
		Role:     store.PosterRoleBoth,
		Source:   "uploaded",
		MimeType: "image/png",
		Data:     bothData,
	}, store.AuditEntry{Action: "poster.replaced"})
	require.NoError(t, err)
	pub := mustPublication(t, st, m.ID)
	require.NoError(t, st.UpdatePublication(ctx, pub.ID, map[string]any{"poster_id": both.ID}, store.AuditEntry{}))

	fake.callback(service, 100, fmt.Sprintf("mtg:sync:%d", m.ID))
	current, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, both.ID, current.ID)
	assert.Equal(t, store.PosterRoleBoth, current.Role)
	assert.Empty(t, fake.medias)
}

func TestPosterPhotoWarnsAndInvalidUploadsFail(t *testing.T) {
	t.Run("photo warns about recompression", func(t *testing.T) {
		st, fake, service := newService(t)
		m := createMeeting(t, st, fake, service)
		fake.callback(service, 100, fmt.Sprintf("mtg:tgposter:%d", m.ID))
		service.HandleUpdate(context.Background(), fake.photoUpdate(100))
		assert.True(t, hasText(fake, "пережал"))
		poster, err := st.TelegramPoster(context.Background(), m.ID)
		require.NoError(t, err)
		assert.Equal(t, "uploaded", poster.Source)
		assert.Empty(t, poster.RenderKey)
	})

	t.Run("unsupported mime", func(t *testing.T) {
		st, fake, service := newService(t)
		ctx := context.Background()
		m := createMeeting(t, st, fake, service)
		fake.callback(service, 100, fmt.Sprintf("mtg:poster:%d", m.ID))
		service.HandleUpdate(ctx, fake.documentUpdate(100, "image/gif", 10))
		assert.Contains(t, fake.lastText().text, "Неподдерживаемый формат")
		_, err := st.SitePoster(ctx, m.ID)
		assert.True(t, store.ErrNoRows(err))
		state, err := st.Dialog(ctx, 100)
		require.NoError(t, err)
		assert.Equal(t, "illustration", state.Step)
	})

	t.Run("too large file", func(t *testing.T) {
		st, fake, service := newService(t)
		ctx := context.Background()
		m := createMeeting(t, st, fake, service)
		fake.callback(service, 100, fmt.Sprintf("mtg:poster:%d", m.ID))
		service.HandleUpdate(ctx, fake.documentUpdate(100, "image/png", (10<<20)+1))
		assert.Contains(t, fake.lastText().text, "больше 10 МБ")
		_, err := st.SitePoster(ctx, m.ID)
		assert.True(t, store.ErrNoRows(err))
	})

	t.Run("non admin is rejected", func(t *testing.T) {
		st, fake, service := newService(t)
		m := createMeeting(t, st, fake, service)
		fake.callback(service, 999, fmt.Sprintf("mtg:tgposter:%d", m.ID))
		assert.Contains(t, fake.lastText().text, "предназначен для администраторов")
		_, err := st.SitePoster(context.Background(), m.ID)
		assert.True(t, store.ErrNoRows(err))
	})
}

func mustPublication(t *testing.T, st *store.Store, meetingID int64) store.ChannelPublication {
	t.Helper()
	pub, err := st.Publication(context.Background(), meetingID)
	require.NoError(t, err)
	return pub
}

func TestPosterUploadDetectsFormatByContent(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	m := createMeeting(t, st, fake, service)
	fake.callback(service, 100, fmt.Sprintf("mtg:poster:%d", m.ID))
	illustration := testPNG(t, 40, 60)
	fake.downloadData = illustration
	// Клиент не указал MIME: формат определяется по содержимому.
	service.HandleUpdate(ctx, fake.documentUpdate(100, "", int64(len(illustration))))

	site, err := st.SitePoster(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, "image/png", site.MimeType)
	assert.Equal(t, int64(40), site.Width)
	assert.Equal(t, int64(60), site.Height)
}

func TestPosterUploadRejectsDimensions(t *testing.T) {
	cases := []struct {
		name     string
		callback string
		width    int
		height   int
		accepted bool
	}{
		{name: "side over limit", callback: "mtg:poster:%d", width: 8001, height: 1},
		{name: "telegram ratio over 20", callback: "mtg:tgposter:%d", width: 2100, height: 100},
		{name: "same ratio is fine for site", callback: "mtg:poster:%d", width: 2100, height: 100, accepted: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, fake, service := newService(t)
			ctx := context.Background()
			m := createMeeting(t, st, fake, service)
			fake.callback(service, 100, fmt.Sprintf(tc.callback, m.ID))
			data := testPNG(t, tc.width, tc.height)
			fake.downloadData = data
			service.HandleUpdate(ctx, fake.documentUpdate(100, "image/png", int64(len(data))))

			site, siteErr := st.SitePoster(ctx, m.ID)
			if tc.accepted {
				require.NoError(t, siteErr)
				assert.Equal(t, int64(tc.width), site.Width)
				return
			}
			assert.Contains(t, fake.lastText().text, "слишком большая или слишком вытянутая")
			assert.True(t, store.ErrNoRows(siteErr))
			tg, err := st.TelegramPoster(ctx, m.ID)
			require.NoError(t, err)
			assert.Equal(t, "placeholder", tg.Source)
		})
	}
}
