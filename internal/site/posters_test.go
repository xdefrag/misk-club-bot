package site_test

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/store"
	"misk-club-bot/internal/texts"
)

func posterPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func addPoster(t *testing.T, st *store.Store, meetingID int64, role, source string, width, height int) store.PosterAsset {
	t.Helper()
	asset, err := st.ReplacePoster(context.Background(), meetingID, store.PosterAsset{
		Role:     role,
		Source:   source,
		MimeType: "image/png",
		Data:     posterPNG(t, width, height),
	}, store.AuditEntry{Action: "poster.replaced"})
	require.NoError(t, err)
	return asset
}

func TestMeetingPosterMarkupRoles(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	start := time.Now().In(texts.Location()).AddDate(0, 0, 2).Truncate(time.Minute)
	legacy := seedMeeting(t, st, tx, "2026-12-30", start, "created", true, []string{"Тема"})
	both := addPoster(t, st, legacy.ID, store.PosterRoleBoth, "uploaded", 60, 90)

	paths := []string{"/", "/archive/" + legacy.Slug, "/app", "/app/meetings/" + legacy.Slug}
	for _, path := range paths {
		rec := request(t, handler, http.MethodGet, path)
		require.Equal(t, http.StatusOK, rec.Code, path)
		body := rec.Body.String()
		markup := body[strings.Index(body, "<body"):]
		assert.Contains(t, markup, fmt.Sprintf("/media/posters/%d", both.ID), path)
		assert.Contains(t, markup, `width="60" height="90"`, path)
		assert.NotContains(t, markup, "--cover", path)
	}

	coverMeeting := seedMeeting(t, st, tx, "2026-12-31", start.Add(24*time.Hour), "created", true, []string{"Тема"})
	cover := addPoster(t, st, coverMeeting.ID, store.PosterRoleSite, "uploaded", 1080, 1620)
	page := request(t, handler, http.MethodGet, "/archive/"+coverMeeting.Slug)
	require.Equal(t, http.StatusOK, page.Code)
	body := page.Body.String()
	assert.Contains(t, body, `class="meeting__poster meeting__poster--cover"`)
	assert.Contains(t, body, fmt.Sprintf(`src="/media/posters/%d"`, cover.ID))
	assert.Contains(t, body, `width="1080" height="1620"`)
	assert.Contains(t, body, ".meeting__poster--cover img")
	assert.Contains(t, body, "aspect-ratio: 4 / 5")

	appPage := request(t, handler, http.MethodGet, "/app/meetings/"+coverMeeting.Slug)
	require.Equal(t, http.StatusOK, appPage.Code)
	appBody := appPage.Body.String()
	assert.Contains(t, appBody, `class="app-meeting__poster app-meeting__poster--cover"`)
	assert.Contains(t, appBody, fmt.Sprintf(`src="/media/posters/%d"`, cover.ID))
	assert.Contains(t, appBody, ".app-meeting__poster--cover")
}

func TestPlaceholderIsNotVisibleOnSiteAndMiniApp(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	start := time.Now().In(texts.Location()).AddDate(0, 0, 2).Truncate(time.Minute)
	m := seedMeeting(t, st, tx, "2027-01-01", start, "manual", false, []string{"Тема"})
	placeholder, err := st.TelegramPoster(context.Background(), m.ID)
	require.NoError(t, err)
	assert.Equal(t, "placeholder", placeholder.Source)

	for _, path := range []string{"/", "/archive/" + m.Slug, "/app", "/app/meetings/" + m.Slug} {
		rec := request(t, handler, http.MethodGet, path)
		require.Equal(t, http.StatusOK, rec.Code, path)
		body := rec.Body.String()
		markup := body[strings.Index(body, "<body"):]
		assert.NotContains(t, markup, fmt.Sprintf("/media/posters/%d", placeholder.ID), path)
		assert.NotContains(t, markup, "--cover", path)
	}
	home := request(t, handler, http.MethodGet, "/").Body.String()
	assert.Contains(t, home, `class="meeting__poster meeting__poster--empty"`)
	app := request(t, handler, http.MethodGet, "/app").Body.String()
	assert.Contains(t, app, `class="app-meeting__poster-empty"`)
}

func TestOGImageSelection(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	start := time.Now().In(texts.Location()).AddDate(0, 0, 2).Truncate(time.Minute)
	m := seedMeeting(t, st, tx, "2027-01-02", start, "created", true, []string{"Тема"})

	checkNoOG := func() {
		t.Helper()
		assert.NotContains(t, request(t, handler, http.MethodGet, "/archive/"+m.Slug).Body.String(), `property="og:image"`)
		assert.Contains(t, request(t, handler, http.MethodGet, "/").Body.String(), "https://misk.club/static/preview.png?v=")
	}
	checkOG := func(id int64) {
		t.Helper()
		expected := fmt.Sprintf(`<meta property="og:image" content="https://misk.club/media/posters/%d">`, id)
		for _, path := range []string{"/", "/archive/" + m.Slug} {
			body := request(t, handler, http.MethodGet, path).Body.String()
			assert.Contains(t, body, expected, path)
		}
	}

	checkNoOG()

	sitePoster := addPoster(t, st, m.ID, store.PosterRoleSite, "uploaded", 40, 60)
	checkOG(sitePoster.ID)

	telegramPoster := addPoster(t, st, m.ID, store.PosterRoleTelegram, "uploaded", 1080, 1350)
	checkOG(telegramPoster.ID)

	// Старая общая афиша тоже подходит для og:image, если Telegram-афиши нет.
	legacyMeeting := seedMeeting(t, st, tx, "2027-01-03", start.Add(24*time.Hour), "manual", false, []string{"Тема"})
	legacy := addPoster(t, st, legacyMeeting.ID, store.PosterRoleBoth, "uploaded", 30, 30)
	body := request(t, handler, http.MethodGet, "/archive/"+legacyMeeting.Slug).Body.String()
	assert.Contains(t, body, fmt.Sprintf(`content="https://misk.club/media/posters/%d"`, legacy.ID))
}
