package site_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/poster"
	"misk-club-bot/internal/site"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/texts"
)

func newSite(t *testing.T, env string) (*store.Store, *texts.Texts, http.Handler) {
	t.Helper()
	return newSiteWithBot(t, env, "misk_bot")
}

func newSiteWithBot(t *testing.T, env, botUsername string) (*store.Store, *texts.Texts, http.Handler) {
	t.Helper()
	st, err := store.Open(context.Background(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, st.Close()) })
	tx := texts.New(st)
	server, err := site.New(st, tx, site.Options{
		Env:         env,
		PublicURL:   "https://misk.club",
		BotUsername: botUsername,
	})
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
	asset, err := st.CurrentPoster(ctx, m.ID)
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
	assert.Contains(t, body, `href="/archive"`)
	assert.Contains(t, body, "Архив встреч →")
	assert.Contains(t, body, `application/ld+json`)
	assert.Contains(t, body, `https://misk.club/archive/`+m.Slug)
	// Главная самодостаточна: прошлых встреч и ссылок на страницы встреч в ней нет.
	assert.NotContains(t, body, "Архивная тема")
	assert.NotContains(t, body, past.Slug)

	asset, err := st.CurrentPoster(context.Background(), m.ID)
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
	asset, err := st.CurrentPoster(context.Background(), m.ID)
	require.NoError(t, err)
	assert.Contains(t, rec.Body.String(), fmt.Sprintf("/media/posters/%d", asset.ID))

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

	asset, err := st.CurrentPoster(context.Background(), hidden.ID)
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
	assert.Contains(t, body, "https://t.me/misk_bot?start=apply")
	assert.Contains(t, body, "data-telegram-link")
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
	assert.Contains(t, meBody, "Данные появятся после запуска опросов.")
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
