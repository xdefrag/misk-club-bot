package site_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/poster"
	"misk-club-bot/internal/site"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

func newSite(t *testing.T, env string) (*store.Store, *texts.Texts, http.Handler) {
	t.Helper()
	return newSiteWithBot(t, env, "misk_bot")
}

func newSiteWithBot(t *testing.T, env, botUsername string) (*store.Store, *texts.Texts, http.Handler) {
	t.Helper()
	return newSiteWithMiniApp(t, env, botUsername, site.MiniAppDependencies{})
}

func newSiteWithMiniApp(t *testing.T, env, botUsername string, miniapp site.MiniAppDependencies) (*store.Store, *texts.Texts, http.Handler) {
	t.Helper()
	st, err := store.Open(context.Background(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, st.Close()) })
	tx := texts.New(st)
	server, err := site.New(st, tx, site.Options{
		Env:         env,
		PublicURL:   "https://misk.club",
		BotUsername: botUsername,
	}, miniapp)
	require.NoError(t, err)
	return st, tx, server.Handler()
}

func seedMeeting(t *testing.T, st *store.Store, tx *texts.Texts, slug string, start time.Time, source string, publish bool, topics []string) store.Meeting {
	t.Helper()
	ctx := context.Background()
	image, err := poster.Generate(start)
	require.NoError(t, err)
	m, err := st.CreateMeeting(ctx, store.Meeting{
		Slug:      slug,
		StartsAt:  start.Unix(),
		LocalDate: start.Format("2006-01-02"),
		LocalTime: start.Format("15:04"),
		TZ:        "Europe/Belgrade",
		Place:     "Белград",
		Status:    "scheduled",
		Source:    source,
	}, topics, store.PosterAsset{
		Source:   "placeholder",
		MimeType: "image/png",
		Data:     image,
	}, store.AuditEntry{Action: "meeting.created", ActorType: "admin", ActorTGID: 1, ActorName: "Админ"})
	require.NoError(t, err)
	if !publish {
		return m
	}
	asset, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	version, err := st.ActiveTemplate(ctx, "announcement")
	require.NoError(t, err)
	caption, err := tx.Render(ctx, "announcement", map[string]any{
		"ClubName":    "Институт Мискатоник",
		"Weekday":     texts.Weekday(start),
		"Date":        texts.Date(start),
		"DateNumeric": start.Format("02.01.2006"),
		"Time":        texts.Clock(start),
		"Place":       "Белград",
		"Topics":      texts.TopicsList(topics),
		"Title":       "",
		"Description": "",
	})
	require.NoError(t, err)
	_, err = st.SavePublication(ctx, store.ChannelPublication{
		MeetingID:         m.ID,
		TGChatID:          -200,
		TGMessageID:       10,
		State:             "active",
		TemplateKey:       "announcement",
		TemplateVersionID: version.ID,
		Caption:           caption.Text,
		PosterID:          asset.ID,
	}, store.AuditEntry{Action: "announcement.published", ActorType: "admin", ActorTGID: 1, ActorName: "Админ"})
	require.NoError(t, err)
	return m
}

func request(t *testing.T, handler http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestHomePageShowsNextMeeting(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	loc := texts.Location()
	next := time.Now().In(loc).AddDate(0, 0, 2).Truncate(time.Minute)
	m := seedMeeting(t, st, tx, "2026-12-12", next, "created", true, []string{"Первая тема", "Вторая тема"})
	past := seedMeeting(t, st, tx, "2024-01-20", time.Now().In(loc).AddDate(0, -1, 0), "manual", false, []string{"Архивная тема"})

	rec := request(t, handler, http.MethodGet, "/")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "noindex", rec.Header().Get("X-Robots-Tag"))
	assert.NotEmpty(t, rec.Header().Get("X-Request-Id"))
	body := rec.Body.String()
	assert.Contains(t, body, "Первая тема")
	assert.Contains(t, body, texts.Date(next))
	assert.Contains(t, body, texts.Clock(next))
	assert.Contains(t, body, "https://misk.club/")
	assert.Contains(t, body, "https://t.me/misk_bot")
	assert.Contains(t, body, "Участвовать →")
	// Под превью архива — ссылка на весь архив с числом прошедших встреч.
	assert.Contains(t, body, `<a class="home-archive__all" href="/archive" aria-label="Архив встреч">`)
	assert.Contains(t, body, "Все 001 →")
	assert.NotContains(t, body, "Архив встреч →")
	assert.Contains(t, body, `application/ld+json`)
	assert.Contains(t, body, `https://misk.club/archive/`+m.Slug)
	// Превью архива: последние прошедшие встречи со ссылками на их страницы.
	assert.Contains(t, body, `id="home-archive-heading"`)
	assert.Contains(t, body, "Архивная тема")
	assert.Contains(t, body, `https://misk.club/archive/`+past.Slug)

	asset, err := st.TelegramPoster(context.Background(), m.ID)
	require.NoError(t, err)
	posterRec := request(t, handler, http.MethodGet, fmt.Sprintf("/media/posters/%d", asset.ID))
	require.Equal(t, http.StatusOK, posterRec.Code)
	assert.Equal(t, "image/png", posterRec.Header().Get("Content-Type"))
	assert.Equal(t, "public, max-age=31536000, immutable", posterRec.Header().Get("Cache-Control"))
}

func TestHomeShowsMeetingIntroBeforeTopics(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	start := time.Now().In(texts.Location()).AddDate(0, 0, 2).Truncate(time.Minute)
	m := seedMeeting(t, st, tx, "2026-12-22", start, "created", true, []string{"Тема"})
	require.NoError(t, st.UpdateMeeting(context.Background(), m.ID, map[string]any{
		"title":       "Название встречи",
		"description": "Описание встречи",
	}, store.AuditEntry{Action: "meeting.title_changed"}))

	rec := request(t, handler, http.MethodGet, "/")
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	titleAt := strings.Index(body, "Название встречи")
	descriptionAt := strings.Index(body, "Описание встречи")
	topicsAt := strings.Index(body, `id="topics-heading"`)
	require.NotEqual(t, -1, titleAt)
	require.NotEqual(t, -1, descriptionAt)
	require.NotEqual(t, -1, topicsAt)
	assert.Less(t, titleAt, descriptionAt)
	assert.Less(t, descriptionAt, topicsAt)
}

func TestMeetingCardShowsWhenWhereThenTitleDescriptionTopics(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	start := time.Now().In(texts.Location()).AddDate(0, 0, 2).Truncate(time.Minute)
	m := seedMeeting(t, st, tx, "2026-12-23", start, "created", true, []string{"Первая тема"})
	require.NoError(t, st.UpdateMeeting(context.Background(), m.ID, map[string]any{
		"title":       "Название встречи",
		"description": "Описание встречи",
	}, store.AuditEntry{Action: "meeting.title_changed"}))

	// Дата крупно и строка «день недели / время / место» идут перед названием.
	when := `class="dateline"`
	checkOrder := func(t *testing.T, path string) {
		t.Helper()
		rec := request(t, handler, http.MethodGet, path)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		body = body[strings.Index(body, "<body>"):]
		whenAt := strings.Index(body, when)
		titleAt := strings.Index(body, "Название встречи")
		descriptionAt := strings.Index(body, "Описание встречи")
		topicsAt := strings.Index(body, `id="topics-heading"`)
		require.NotEqual(t, -1, whenAt, path)
		require.NotEqual(t, -1, titleAt, path)
		require.NotEqual(t, -1, descriptionAt, path)
		require.NotEqual(t, -1, topicsAt, path)
		assert.Less(t, whenAt, titleAt, path)
		assert.Less(t, titleAt, descriptionAt, path)
		assert.Less(t, descriptionAt, topicsAt, path)
	}

	checkOrder(t, "/")
	checkOrder(t, "/archive/"+m.Slug)
}

func TestEmptyHomeShowsWaitingAndArchiveLinks(t *testing.T) {
	_, _, handler := newSite(t, "test")

	rec := request(t, handler, http.MethodGet, "/")
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "В ожидании встречи...")
	assert.Contains(t, body, "https://t.me/misk_bot")
	assert.Contains(t, body, `href="/archive"`)
	assert.NotContains(t, body, "Участвовать →")
	assert.NotContains(t, body, "application/ld+json")
}

func TestMissingBotUsernameHidesJoinLink(t *testing.T) {
	st, tx, handler := newSiteWithBot(t, "test", "")
	loc := texts.Location()
	start := time.Now().In(loc).AddDate(0, 0, 2).Truncate(time.Minute)
	seedMeeting(t, st, tx, "2026-12-12", start, "created", true, []string{"Тема"})

	rec := request(t, handler, http.MethodGet, "/")
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.NotContains(t, body, "Участвовать →")
	assert.NotContains(t, body, "https://t.me/")
	assert.Contains(t, body, "Тема")
}

func TestArchivePageShowsPastMeetings(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	loc := texts.Location()
	next := time.Now().In(loc).AddDate(0, 0, 2).Truncate(time.Minute)
	nextMeeting := seedMeeting(t, st, tx, "2026-12-12", next, "created", true, []string{"Будущая тема"})
	pastStart := time.Now().In(loc).AddDate(0, -1, 0).Truncate(time.Minute)
	past := seedMeeting(t, st, tx, "2024-01-20", pastStart, "manual", false, []string{"Архивная тема"})
	noTopics := seedMeeting(t, st, tx, "2024-02-20", pastStart.AddDate(0, 0, 1), "manual", false, nil)
	titled := seedMeeting(t, st, tx, "2024-03-20", pastStart.AddDate(0, 0, 2), "manual", false, []string{"Глава 1"})
	require.NoError(t, st.UpdateMeeting(context.Background(), titled.ID, map[string]any{
		"title":       "Читаем Magnifica Humanitas",
		"description": "Введение и первая глава",
	}, store.AuditEntry{Action: "meeting.title_changed"}))

	rec := request(t, handler, http.MethodGet, "/archive")
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Архив встреч")
	assert.Contains(t, body, "Архивная тема")
	assert.Contains(t, body, past.Slug)
	assert.Contains(t, body, noTopics.Slug)
	assert.Contains(t, body, "Темы не указаны")
	assert.Contains(t, body, "Читаем Magnifica Humanitas")
	assert.Contains(t, body, "Глава 1")
	assert.Contains(t, body, pastStart.Format("02.01.2006"))
	assert.NotContains(t, body, "Будущая тема")
	assert.NotContains(t, body, nextMeeting.Slug)
	assert.Contains(t, body, "https://misk.club/archive")
}

func TestMeetingPageAndNotFound(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	loc := texts.Location()
	start := time.Now().In(loc).AddDate(0, 0, 3).Truncate(time.Minute)
	m := seedMeeting(t, st, tx, "2026-12-15", start, "created", true, []string{"Тема встречи"})

	rec := request(t, handler, http.MethodGet, "/archive/"+m.Slug)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Тема встречи")
	assert.Contains(t, rec.Body.String(), "Встреча "+texts.Date(start))
	assert.Contains(t, rec.Body.String(), "← Архив встреч")
	asset, err := st.TelegramPoster(context.Background(), m.ID)
	require.NoError(t, err)
	assert.NotContains(t, rec.Body.String(), fmt.Sprintf("/media/posters/%d", asset.ID))
	assert.Contains(t, rec.Body.String(), `class="meeting__poster meeting__poster--empty"`)

	legacy := request(t, handler, http.MethodGet, "/meetings/"+m.Slug)
	assert.Equal(t, http.StatusMovedPermanently, legacy.Code)
	assert.Equal(t, "/archive/"+m.Slug, legacy.Header().Get("Location"))

	missing := request(t, handler, http.MethodGet, "/archive/unknown")
	assert.Equal(t, http.StatusNotFound, missing.Code)
	assert.Contains(t, missing.Body.String(), "Страница не найдена")

	missingPoster := request(t, handler, http.MethodGet, "/media/posters/9999")
	assert.Equal(t, http.StatusNotFound, missingPoster.Code)
}

func TestHiddenMeetingIsNotShown(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	loc := texts.Location()
	start := time.Now().In(loc).AddDate(0, 0, 4).Truncate(time.Minute)
	hidden := seedMeeting(t, st, tx, "2026-12-16", start, "created", false, []string{"Скрытая тема"})

	home := request(t, handler, http.MethodGet, "/")
	assert.NotContains(t, home.Body.String(), hidden.Slug)
	assert.NotContains(t, home.Body.String(), "Скрытая тема")

	archive := request(t, handler, http.MethodGet, "/archive")
	assert.NotContains(t, archive.Body.String(), "Скрытая тема")

	page := request(t, handler, http.MethodGet, "/archive/"+hidden.Slug)
	assert.Equal(t, http.StatusNotFound, page.Code)

	asset, err := st.TelegramPoster(context.Background(), hidden.ID)
	require.NoError(t, err)
	posterRec := request(t, handler, http.MethodGet, fmt.Sprintf("/media/posters/%d", asset.ID))
	assert.Equal(t, http.StatusNotFound, posterRec.Code)

	sitemap := request(t, handler, http.MethodGet, "/sitemap.xml")
	assert.NotContains(t, sitemap.Body.String(), hidden.Slug)
}

func TestSitemapAndRobots(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	loc := texts.Location()
	start := time.Now().In(loc).AddDate(0, 0, 5).Truncate(time.Minute)
	visible := seedMeeting(t, st, tx, "2026-12-17", start, "created", true, []string{"Тема"})
	manual := seedMeeting(t, st, tx, "2026-12-18", start.Add(24*time.Hour), "manual", false, nil)

	sitemap := request(t, handler, http.MethodGet, "/sitemap.xml")
	require.Equal(t, http.StatusOK, sitemap.Code)
	assert.Contains(t, sitemap.Body.String(), "https://misk.club/archive/"+visible.Slug)
	assert.Contains(t, sitemap.Body.String(), "https://misk.club/archive/"+manual.Slug)
	assert.Contains(t, sitemap.Body.String(), "https://misk.club/archive</loc>")
	assert.NotContains(t, sitemap.Body.String(), "/meetings/")

	robots := request(t, handler, http.MethodGet, "/robots.txt")
	require.Equal(t, http.StatusOK, robots.Code)
	assert.Contains(t, robots.Body.String(), "Disallow: /")
}

func TestStaticAssetsAreServed(t *testing.T) {
	_, _, handler := newSite(t, "test")
	for _, path := range []string{"/static/logo.png", "/static/favicon-64.png", "/static/apple-touch-icon.png", "/static/ibm-plex-mono-cyrillic.woff2"} {
		rec := request(t, handler, http.MethodGet, path)
		require.Equal(t, http.StatusOK, rec.Code, path)
		assert.Equal(t, "public, max-age=86400", rec.Header().Get("Cache-Control"), path)
		assert.NotEmpty(t, rec.Body.Bytes(), path)
	}
}

func TestSecurityHeaders(t *testing.T) {
	_, _, handler := newSite(t, "test")

	home := request(t, handler, http.MethodGet, "/")
	require.Equal(t, http.StatusOK, home.Code)
	assert.Equal(t, "nosniff", home.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "strict-origin-when-cross-origin", home.Header().Get("Referrer-Policy"))
	assert.Equal(t, "DENY", home.Header().Get("X-Frame-Options"))

	app := request(t, handler, http.MethodGet, "/app")
	require.Equal(t, http.StatusOK, app.Code)
	assert.Equal(t, "nosniff", app.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "strict-origin-when-cross-origin", app.Header().Get("Referrer-Policy"))
	assert.Empty(t, app.Header().Get("X-Frame-Options"), "Mini App открывается во фрейме Telegram")

	archive := request(t, handler, http.MethodGet, "/app/archive")
	require.Equal(t, http.StatusOK, archive.Code)
	assert.Empty(t, archive.Header().Get("X-Frame-Options"))
}

func TestPosterContentTypeWhitelist(t *testing.T) {
	st, _, handler := newSite(t, "test")
	ctx := context.Background()
	start := time.Now().In(texts.Location()).AddDate(0, 0, 2).Truncate(time.Minute)
	m, err := st.CreateMeeting(ctx, store.Meeting{
		Slug:      "poster-mime",
		StartsAt:  start.Unix(),
		LocalDate: start.Format("2006-01-02"),
		LocalTime: start.Format("15:04"),
		TZ:        "Europe/Belgrade",
		Status:    "scheduled",
		Source:    "manual",
	}, nil, store.PosterAsset{Source: "placeholder", MimeType: "text/html", Data: []byte("<script>")},
		store.AuditEntry{Action: "meeting.created"})
	require.NoError(t, err)
	asset, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)

	rec := request(t, handler, http.MethodGet, fmt.Sprintf("/media/posters/%d", asset.ID))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/octet-stream", rec.Header().Get("Content-Type"))
}

func TestEmptyArchive(t *testing.T) {
	_, _, handler := newSite(t, "test")
	rec := request(t, handler, http.MethodGet, "/archive")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "В архиве пока нет встреч.")
}

func TestMeetingWithoutTopicsHidesTopicsBar(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	start := time.Now().In(texts.Location()).AddDate(0, 0, 2).Truncate(time.Minute)
	m := seedMeeting(t, st, tx, "2026-12-21", start, "created", true, nil)

	home := request(t, handler, http.MethodGet, "/")
	assert.NotContains(t, home.Body.String(), `id="topics-heading"`)

	page := request(t, handler, http.MethodGet, "/archive/"+m.Slug)
	require.Equal(t, http.StatusOK, page.Code)
	assert.NotContains(t, page.Body.String(), `id="topics-heading"`)
}

func TestProductionAllowsIndexing(t *testing.T) {
	_, _, handler := newSite(t, "production")
	home := request(t, handler, http.MethodGet, "/")
	require.Equal(t, http.StatusOK, home.Code)
	assert.Empty(t, home.Header().Get("X-Robots-Tag"))

	robots := request(t, handler, http.MethodGet, "/robots.txt")
	assert.Contains(t, robots.Body.String(), "Allow: /")
	assert.Contains(t, robots.Body.String(), "https://misk.club/sitemap.xml")
}

func TestHealthz(t *testing.T) {
	_, _, handler := newSite(t, "test")
	rec := request(t, handler, http.MethodGet, "/healthz")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "ok", rec.Body.String())
}

func TestPastMeetingHasNoStatus(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	loc := texts.Location()
	past := seedMeeting(t, st, tx, "2024-01-21", time.Now().In(loc).AddDate(0, -1, 0), "manual", false, []string{"Архивная тема"})

	page := request(t, handler, http.MethodGet, "/archive/"+past.Slug)
	require.Equal(t, http.StatusOK, page.Code)
	assert.NotContains(t, page.Body.String(), "Встреча прошла")

	home := request(t, handler, http.MethodGet, "/")
	assert.NotContains(t, home.Body.String(), "Встреча прошла")
}

func TestCancelledMeetingShowsStatus(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	loc := texts.Location()
	start := time.Now().In(loc).AddDate(0, 0, 7).Truncate(time.Minute)
	m := seedMeeting(t, st, tx, "2026-12-20", start, "created", true, []string{"Тема"})
	require.NoError(t, st.UpdateMeeting(context.Background(), m.ID, map[string]any{
		"status": "cancelled",
	}, store.AuditEntry{Action: "meeting.cancelled"}))

	page := request(t, handler, http.MethodGet, "/archive/"+m.Slug)
	require.Equal(t, http.StatusOK, page.Code)
	assert.Contains(t, page.Body.String(), "Встреча отменена")
}

func TestMeetingPageShowsTitleAndDescription(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	start := time.Now().In(texts.Location()).AddDate(0, 0, 6).Truncate(time.Minute)
	m := seedMeeting(t, st, tx, "2026-12-19", start, "created", true, []string{"Тема"})
	require.NoError(t, st.UpdateMeeting(context.Background(), m.ID, map[string]any{
		"title":       "Название встречи",
		"description": "Описание встречи",
	}, store.AuditEntry{Action: "meeting.title_changed"}))

	rec := request(t, handler, http.MethodGet, "/archive/"+m.Slug)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Название встречи")
	assert.Contains(t, body, "Описание встречи")
	titleAt := strings.Index(body, "Название встречи")
	descriptionAt := strings.Index(body, "Описание встречи")
	topicsAt := strings.Index(body, `id="topics-heading"`)
	require.NotEqual(t, -1, topicsAt)
	assert.Less(t, titleAt, descriptionAt)
	assert.Less(t, descriptionAt, topicsAt)
}

func TestMiniAppPublicPages(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	loc := texts.Location()
	nextStart := time.Now().In(loc).AddDate(0, 0, 2).Truncate(time.Minute)
	next := seedMeeting(t, st, tx, "2026-12-24", nextStart, "created", true, []string{"Будущая тема"})
	pastStart := time.Now().In(loc).AddDate(0, -1, 0).Truncate(time.Minute)
	past := seedMeeting(t, st, tx, "2024-11-20", pastStart, "manual", false, []string{"Архивная тема"})

	home := request(t, handler, http.MethodGet, "/app")
	require.Equal(t, http.StatusOK, home.Code)
	assert.Equal(t, "noindex, nofollow", home.Header().Get("X-Robots-Tag"))
	body := home.Body.String()
	assert.Contains(t, body, "Афиша")
	assert.Contains(t, body, "Архив")
	assert.Contains(t, body, "Моё")
	assert.Contains(t, body, "Будущая тема")
	assert.Contains(t, body, texts.Date(nextStart))
	assert.Contains(t, body, `href="/app/archive"`)
	assert.Contains(t, body, `href="/app/me"`)
	assert.Contains(t, body, `href="/app/meetings/`+next.Slug+`"`)
	assert.Contains(t, body, "https://t.me/misk_bot?start=apply")
	assert.Contains(t, body, "data-telegram-link")
	assert.Contains(t, body, "data-apply")
	assert.Contains(t, body, "/static/miniapp.js?v=")
	assert.Contains(t, body, "data-app-content")
	assert.Contains(t, body, "data-unauthorized")
	assert.Contains(t, body, "Афиша встречи "+texts.Date(nextStart))
	assert.NotContains(t, body, `rel="canonical"`)
	assert.NotContains(t, body, "Архивная тема")

	archive := request(t, handler, http.MethodGet, "/app/archive")
	require.Equal(t, http.StatusOK, archive.Code)
	assert.Equal(t, "noindex, nofollow", archive.Header().Get("X-Robots-Tag"))
	archiveBody := archive.Body.String()
	assert.Contains(t, archiveBody, "Архивная тема")
	assert.Contains(t, archiveBody, past.Slug)
	assert.Contains(t, archiveBody, pastStart.Format("02.01.2006"))
	assert.NotContains(t, archiveBody, "Будущая тема")
	assert.Contains(t, archiveBody, `href="/app/meetings/`+past.Slug+`"`)

	meeting := request(t, handler, http.MethodGet, "/app/meetings/"+next.Slug)
	require.Equal(t, http.StatusOK, meeting.Code)
	meetingBody := meeting.Body.String()
	assert.Contains(t, meetingBody, "Будущая тема")
	assert.Contains(t, meetingBody, "data-apply")
	assert.Contains(t, meetingBody, "Встреча "+texts.Date(nextStart))
	assert.Contains(t, meetingBody, `href="/app/archive"`)
	assert.NotContains(t, meetingBody, `rel="canonical"`)

	missing := request(t, handler, http.MethodGet, "/app/meetings/unknown")
	assert.Equal(t, http.StatusNotFound, missing.Code)

	sitemap := request(t, handler, http.MethodGet, "/sitemap.xml")
	assert.NotContains(t, sitemap.Body.String(), "/app")
	assert.Contains(t, sitemap.Body.String(), "/archive/"+next.Slug)
}

func TestMiniAppEmptyStatesAndGuestSection(t *testing.T) {
	_, _, handler := newSite(t, "test")

	home := request(t, handler, http.MethodGet, "/app")
	require.Equal(t, http.StatusOK, home.Code)
	assert.Contains(t, home.Body.String(), "В ожидании встречи...")

	archive := request(t, handler, http.MethodGet, "/app/archive")
	require.Equal(t, http.StatusOK, archive.Code)
	assert.Contains(t, archive.Body.String(), "В архиве пока нет встреч.")

	me := request(t, handler, http.MethodGet, "/app/me")
	require.Equal(t, http.StatusOK, me.Code)
	assert.Equal(t, "noindex, nofollow", me.Header().Get("X-Robots-Tag"))
	meBody := me.Body.String()
	assert.Contains(t, meBody, "Личные отметки и итоги доступны участникам клуба.")
	assert.Contains(t, meBody, "https://t.me/misk_bot?start=apply")
	assert.Contains(t, meBody, `data-state="guest"`)
	assert.Contains(t, meBody, `data-state="telegram-required"`)
	assert.Equal(t, 3, strings.Count(meBody, `href="https://t.me/misk_bot?start=apply"`))
	// Блоки без данных не выводятся текстом-заглушкой.
	assert.NotContains(t, meBody, "Данные появятся после запуска опросов.")
	assert.Contains(t, meBody, `data-role-label="owner"`)
	assert.Contains(t, meBody, `data-role-label="admin"`)
	assert.NotContains(t, meBody, `rel="canonical"`)
}

func TestMiniAppProductionRoutesStayNoindex(t *testing.T) {
	st, tx, handler := newSite(t, "production")
	seedMeeting(t, st, tx, "2026-12-26", time.Now().In(texts.Location()).AddDate(0, 0, 2), "created", true, []string{"Тема"})

	home := request(t, handler, http.MethodGet, "/app")
	require.Equal(t, http.StatusOK, home.Code)
	assert.Equal(t, "noindex, nofollow", home.Header().Get("X-Robots-Tag"))

	me := request(t, handler, http.MethodGet, "/app/me")
	require.Equal(t, http.StatusOK, me.Code)
	assert.Equal(t, "noindex, nofollow", me.Header().Get("X-Robots-Tag"))

	publicHome := request(t, handler, http.MethodGet, "/")
	require.Equal(t, http.StatusOK, publicHome.Code)
	assert.Empty(t, publicHome.Header().Get("X-Robots-Tag"))
}

type membershipCall struct {
	chatID int64
	userID int64
}

type fakeMembership struct {
	states map[int64]map[int64]telegram.MemberState
	roles  map[int64]map[int64]telegram.MemberRole
	errs   map[int64]error
	calls  []membershipCall
}

func (f *fakeMembership) GetChatMemberRole(_ context.Context, chatID, userID int64) (telegram.ChatMember, error) {
	f.calls = append(f.calls, membershipCall{chatID: chatID, userID: userID})
	if err := f.errs[chatID]; err != nil {
		return telegram.ChatMember{}, err
	}
	state, ok := f.states[chatID][userID]
	if !ok || state != telegram.MemberStateMember {
		return telegram.ChatMember{State: telegram.MemberStateLeft}, nil
	}
	role := telegram.MemberRoleMember
	if r, ok := f.roles[chatID][userID]; ok {
		role = r
	}
	return telegram.ChatMember{State: state, Role: role}, nil
}

func miniAppDeps(checker site.MemberChecker, chatID, channelID int64) site.MiniAppDependencies {
	return site.MiniAppDependencies{
		Verifier:   site.NewInitDataVerifier(testBotToken, fixedNow),
		Membership: checker,
		ChatID:     chatID,
		ChannelID:  channelID,
	}
}

func miniAppMeRequest(t *testing.T, handler http.Handler, path, initData string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if initData != "" {
		req.Header.Set("X-Telegram-Init-Data", initData)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestMiniAppMeRequiresValidInitData(t *testing.T) {
	checker := &fakeMembership{}
	_, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))

	missing := miniAppMeRequest(t, handler, "/api/miniapp/me", "")
	require.Equal(t, http.StatusUnauthorized, missing.Code)
	assert.Equal(t, "no-store", missing.Header().Get("Cache-Control"))
	assert.Equal(t, "noindex, nofollow", missing.Header().Get("X-Robots-Tag"))
	assert.Contains(t, missing.Body.String(), "unauthorized")
	assert.Empty(t, checker.calls)

	tampered, err := url.ParseQuery(validInitData(t))
	require.NoError(t, err)
	tampered.Set("user", `{"id":43,"first_name":"Другой"}`)
	invalid := miniAppMeRequest(t, handler, "/api/miniapp/me", tampered.Encode())
	require.Equal(t, http.StatusUnauthorized, invalid.Code)
	assert.Empty(t, checker.calls)

	stale := signedInitData(t, testBotToken, map[string]string{
		"auth_date": strconv.FormatInt(fixedNow().Unix()-901, 10),
		"user":      testUserJSON,
	})
	expired := miniAppMeRequest(t, handler, "/api/miniapp/me", stale)
	require.Equal(t, http.StatusUnauthorized, expired.Code)
	assert.Empty(t, checker.calls)
	assert.NotContains(t, expired.Body.String(), "42")
	assert.NotContains(t, expired.Body.String(), "Тест")
}

func TestMiniAppMeReturnsMemberStateWithEmptyPersonalBlocks(t *testing.T) {
	ctx := context.Background()
	checker := &fakeMembership{states: map[int64]map[int64]telegram.MemberState{
		-100: {42: telegram.MemberStateMember},
		-200: {},
	}}
	st, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))

	rec := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, "noindex, nofollow", rec.Header().Get("X-Robots-Tag"))
	var payload struct {
		Status                string `json:"status"`
		PersonalDataAvailable bool   `json:"personal_data_available"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	assert.Equal(t, "member", payload.Status)
	// С этапа 8 подтверждённый участник получает личные блоки; без данных они пусты.
	assert.True(t, payload.PersonalDataAvailable)
	assert.NotContains(t, rec.Body.String(), "42")
	assert.NotContains(t, rec.Body.String(), "tester")
	assert.NotContains(t, rec.Body.String(), "auth_date")

	require.Len(t, checker.calls, 2)
	assert.Equal(t, int64(42), checker.calls[0].userID)
	assert.Equal(t, int64(42), checker.calls[1].userID)
	assert.Contains(t, []int64{-100, -200}, checker.calls[0].chatID)
	assert.Contains(t, []int64{-100, -200}, checker.calls[1].chatID)

	observations, err := st.MembershipObservations(ctx, 10)
	require.NoError(t, err)
	require.Len(t, observations, 2)
	for _, observation := range observations {
		assert.Equal(t, "lookup", observation.Source)
		assert.Equal(t, int64(42), observation.UserID)
		assert.Contains(t, []string{"chat", "channel"}, observation.Resource)
	}
}

func decodeMiniAppState(t *testing.T, rec *httptest.ResponseRecorder) (string, bool) {
	t.Helper()
	var payload struct {
		Status                string `json:"status"`
		PersonalDataAvailable bool   `json:"personal_data_available"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	return payload.Status, payload.PersonalDataAvailable
}

func TestMiniAppMeMembershipRules(t *testing.T) {
	ctx := context.Background()

	t.Run("all checks succeed and show nonmember", func(t *testing.T) {
		checker := &fakeMembership{}
		_, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))
		rec := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
		require.Equal(t, http.StatusOK, rec.Code)
		status, personal := decodeMiniAppState(t, rec)
		assert.Equal(t, "non_member", status)
		assert.False(t, personal)
	})

	t.Run("membership in channel only is enough", func(t *testing.T) {
		checker := &fakeMembership{states: map[int64]map[int64]telegram.MemberState{
			-100: {},
			-200: {42: telegram.MemberStateMember},
		}}
		_, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))
		rec := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
		require.Equal(t, http.StatusOK, rec.Code)
		status, _ := decodeMiniAppState(t, rec)
		assert.Equal(t, "member", status)
	})

	t.Run("highest role across chat and channel wins", func(t *testing.T) {
		checker := &fakeMembership{
			states: map[int64]map[int64]telegram.MemberState{
				-100: {42: telegram.MemberStateMember},
				-200: {42: telegram.MemberStateMember},
			},
			roles: map[int64]map[int64]telegram.MemberRole{
				-100: {42: telegram.MemberRoleAdmin},
				-200: {42: telegram.MemberRoleOwner},
			},
		}
		_, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))
		rec := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
		require.Equal(t, http.StatusOK, rec.Code)
		var body struct {
			Status string `json:"status"`
			Role   string `json:"role"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "member", body.Status)
		assert.Equal(t, "owner", body.Role)

		cached := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
		require.NoError(t, json.Unmarshal(cached.Body.Bytes(), &body))
		assert.Equal(t, "owner", body.Role, "роль хранится в кэше членства")
	})

	t.Run("nonmember has no role", func(t *testing.T) {
		checker := &fakeMembership{}
		_, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))
		rec := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
		assert.NotContains(t, rec.Body.String(), `"role"`)
	})

	t.Run("one resource error does not close access", func(t *testing.T) {
		checker := &fakeMembership{
			states: map[int64]map[int64]telegram.MemberState{-200: {42: telegram.MemberStateMember}},
			errs:   map[int64]error{-100: errors.New("telegram unavailable")},
		}
		st, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))
		rec := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
		require.Equal(t, http.StatusOK, rec.Code)
		status, _ := decodeMiniAppState(t, rec)
		assert.Equal(t, "member", status)

		observations, err := st.MembershipObservations(ctx, 10)
		require.NoError(t, err)
		require.Len(t, observations, 1)
		assert.Equal(t, "channel", observations[0].Resource)
		assert.Equal(t, "member", observations[0].State)
		assert.Equal(t, "lookup", observations[0].Source)
	})

	t.Run("one success and one error is unavailable", func(t *testing.T) {
		checker := &fakeMembership{errs: map[int64]error{
			-200: errors.New("telegram unavailable"),
		}}
		st, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))
		rec := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
		require.Equal(t, http.StatusServiceUnavailable, rec.Code)
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		status, personal := decodeMiniAppState(t, rec)
		assert.Equal(t, "unavailable", status)
		assert.False(t, personal)

		observations, err := st.MembershipObservations(ctx, 10)
		require.NoError(t, err)
		require.Len(t, observations, 1)
		assert.Equal(t, "chat", observations[0].Resource)
		assert.Equal(t, "left", observations[0].State)
	})

	t.Run("all resources failing is unavailable", func(t *testing.T) {
		checker := &fakeMembership{errs: map[int64]error{
			-100: errors.New("telegram unavailable"),
			-200: errors.New("telegram unavailable"),
		}}
		st, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))
		rec := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
		require.Equal(t, http.StatusServiceUnavailable, rec.Code)
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		status, _ := decodeMiniAppState(t, rec)
		assert.Equal(t, "unavailable", status)

		observations, err := st.MembershipObservations(ctx, 10)
		require.NoError(t, err)
		assert.Empty(t, observations)
	})

	t.Run("membership cache avoids repeated Telegram calls and writes", func(t *testing.T) {
		ctx := context.Background()
		checker := &fakeMembership{states: map[int64]map[int64]telegram.MemberState{
			-100: {42: telegram.MemberStateMember},
			-200: {},
		}}
		st, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))

		first := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
		require.Equal(t, http.StatusOK, first.Code)
		require.Len(t, checker.calls, 2)
		observations, err := st.MembershipObservations(ctx, 10)
		require.NoError(t, err)
		require.Len(t, observations, 2)

		second := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
		require.Equal(t, http.StatusOK, second.Code)
		status, _ := decodeMiniAppState(t, second)
		assert.Equal(t, "member", status)
		assert.Len(t, checker.calls, 2, "второй запрос в пределах TTL не вызывает GetChatMember")
		observations, err = st.MembershipObservations(ctx, 10)
		require.NoError(t, err)
		assert.Len(t, observations, 2, "повторного наблюдения при попадании в кэш нет")
	})

	t.Run("unavailable membership is not cached", func(t *testing.T) {
		checker := &fakeMembership{errs: map[int64]error{
			-100: errors.New("telegram unavailable"),
			-200: errors.New("telegram unavailable"),
		}}
		_, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))
		for range 2 {
			rec := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
			require.Equal(t, http.StatusServiceUnavailable, rec.Code)
		}
		assert.Len(t, checker.calls, 4, "неопределённый статус не кэшируется")
	})

	t.Run("missing club ids is unavailable", func(t *testing.T) {
		checker := &fakeMembership{}
		_, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, 0, 0))
		rec := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
		require.Equal(t, http.StatusServiceUnavailable, rec.Code)
		status, _ := decodeMiniAppState(t, rec)
		assert.Equal(t, "unavailable", status)
		assert.Empty(t, checker.calls)
	})

	t.Run("missing membership client is unavailable", func(t *testing.T) {
		_, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(nil, -100, -200))
		rec := miniAppMeRequest(t, handler, "/api/miniapp/me", validInitData(t))
		require.Equal(t, http.StatusServiceUnavailable, rec.Code)
		status, _ := decodeMiniAppState(t, rec)
		assert.Equal(t, "unavailable", status)
	})

	t.Run("query user id cannot override init data", func(t *testing.T) {
		checker := &fakeMembership{states: map[int64]map[int64]telegram.MemberState{
			-100: {42: telegram.MemberStateMember},
		}}
		_, _, handler := newSiteWithMiniApp(t, "test", "misk_bot", miniAppDeps(checker, -100, -200))
		rec := miniAppMeRequest(t, handler, "/api/miniapp/me?user_id=999", validInitData(t))
		require.Equal(t, http.StatusOK, rec.Code)
		status, _ := decodeMiniAppState(t, rec)
		assert.Equal(t, "member", status)
		require.NotEmpty(t, checker.calls)
		assert.Equal(t, int64(42), checker.calls[0].userID)
	})
}

func TestHomeArchivePreviewShowsLatestThree(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	loc := texts.Location()
	base := time.Now().In(loc).Truncate(time.Minute)
	slugs := []string{"2025-01-01", "2025-02-01", "2025-03-01", "2025-04-01"}
	for i, slug := range slugs {
		seedMeeting(t, st, tx, slug, base.AddDate(0, -(len(slugs)-i), 0), "manual", false, []string{"Тема " + slug})
	}

	rec := request(t, handler, http.MethodGet, "/")
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Equal(t, 3, strings.Count(body, `class="archive__item"`))
	assert.Contains(t, body, "№004")
	assert.Contains(t, body, "№002")
	assert.NotContains(t, body, "№001")
	assert.NotContains(t, body, "/archive/"+slugs[0])
	assert.Contains(t, body, `href="/archive"`)
}
