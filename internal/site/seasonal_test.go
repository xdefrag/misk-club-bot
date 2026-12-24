package site_test

import (
	"context"
	"image/png"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/persona"
	"misk-club-bot/internal/site"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/texts"
)

func newSiteAt(t *testing.T, now time.Time) (*store.Store, *texts.Texts, http.Handler) {
	t.Helper()
	st, err := store.Open(context.Background(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, st.Close()) })
	tx := texts.New(st)
	server, err := site.New(st, tx, site.Options{
		Env:         "test",
		PublicURL:   "https://misk.club",
		BotUsername: "misk_bot",
		Now:         func() time.Time { return now },
	}, site.MiniAppDependencies{})
	require.NoError(t, err)
	return st, tx, server.Handler()
}

func TestSeasonalPersonaOnHomePages(t *testing.T) {
	const figure = `<div class="seasonal" role="img" aria-label="Младенец Иисус в короне благословляет"></div>`
	christmas := time.Date(2026, 12, 25, 12, 0, 0, 0, texts.Location())

	t.Run("in season without a meeting", func(t *testing.T) {
		_, _, handler := newSiteAt(t, christmas)
		catalog, err := persona.Builtin()
		require.NoError(t, err)
		p, ok := catalog.Get("infant-jesus")
		require.True(t, ok)
		for _, path := range []string{"/", "/app"} {
			body := request(t, handler, http.MethodGet, path).Body.String()
			assert.Contains(t, body, figure, path)
			_, frames, found := strings.Cut(body, "@keyframes seasonal {")
			require.True(t, found, path)
			frames, _, _ = strings.Cut(frames, "}\n}")
			assert.Equal(t, len(p.Clips["idle"].MS), strings.Count(frames, "background-position"), path)
			sheet := regexp.MustCompile(`/static/personas/infant-jesus/anims\.png\?v=[0-9a-f]{8}`).FindString(body)
			require.NotEmpty(t, sheet, path)
			assert.Equal(t, http.StatusOK, request(t, handler, http.MethodGet, sheet).Code)
		}
	})

	t.Run("hidden when a meeting is scheduled", func(t *testing.T) {
		st, tx, handler := newSiteAt(t, christmas)
		seedMeeting(t, st, tx, "2026-12-27", christmas.Add(48*time.Hour), "created", true, nil)
		for _, path := range []string{"/", "/app"} {
			assert.NotContains(t, request(t, handler, http.MethodGet, path).Body.String(), "infant-jesus", path)
		}
	})

	t.Run("hidden out of season", func(t *testing.T) {
		_, _, handler := newSiteAt(t, time.Date(2027, 1, 11, 0, 0, 0, 0, texts.Location()))
		for _, path := range []string{"/", "/app"} {
			assert.NotContains(t, request(t, handler, http.MethodGet, path).Body.String(), "infant-jesus", path)
		}
	})
}

func TestHomeLinkPreviewWithoutMeeting(t *testing.T) {
	for path, now := range map[string]time.Time{
		"/static/personas/infant-jesus/preview.png": time.Date(2026, 12, 25, 12, 0, 0, 0, texts.Location()),
		"/static/preview.png":                       time.Date(2027, 2, 1, 12, 0, 0, 0, texts.Location()),
	} {
		t.Run(path, func(t *testing.T) {
			st, tx, handler := newSiteAt(t, now)
			// Афиша прошедшей встречи в превью не попадает.
			past := seedMeeting(t, st, tx, "past", now.Add(-48*time.Hour), "created", true, nil)
			addPoster(t, st, past.ID, store.PosterRoleTelegram, "uploaded", 1080, 1350)
			body := request(t, handler, http.MethodGet, "/").Body.String()
			match := regexp.MustCompile(`property="og:image" content="https://misk\.club(` + regexp.QuoteMeta(path) + `\?v=[0-9a-f]{8})"`).FindStringSubmatch(body)
			require.Len(t, match, 2)
			rec := request(t, handler, http.MethodGet, match[1])
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, "image/png", rec.Header().Get("Content-Type"))
			config, err := png.DecodeConfig(rec.Body)
			require.NoError(t, err)
			assert.Equal(t, []int{1200, 630}, []int{config.Width, config.Height})
		})
	}
	_, _, handler := newSiteAt(t, time.Now())
	assert.Equal(t, http.StatusNotFound, request(t, handler, http.MethodGet, "/static/personas/mission/preview.png").Code)
}
