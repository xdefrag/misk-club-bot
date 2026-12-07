package site_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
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
	st, err := store.Open(context.Background(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, st.Close()) })
	tx := texts.New(st)
	server, err := site.New(st, tx, site.Options{
		Env:         env,
		PublicURL:   "https://misk.club",
		BotUsername: "misk_bot",
	})
	require.NoError(t, err)
	return st, tx, server.Handler()
}

func seedMeeting(t *testing.T, st *store.Store, tx *texts.Texts, slug string, start time.Time, source string, publish bool, topics []string) store.Meeting {
	t.Helper()
	ctx := context.Background()
	image, err := poster.Placeholder("Институт Мискатоник", texts.Clock(start))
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

func TestHomePageShowsNextMeetingAndArchive(t *testing.T) {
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
	assert.Contains(t, body, "https://misk.club/")
	assert.Contains(t, body, "https://t.me/misk_bot")
	assert.Contains(t, body, `application/ld+json`)
	assert.Contains(t, body, "/meetings/"+m.Slug)
	assert.Contains(t, body, "Архивная тема")
	assert.Contains(t, body, "/meetings/"+past.Slug)

	asset, err := st.CurrentPoster(context.Background(), m.ID)
	require.NoError(t, err)
	posterRec := request(t, handler, http.MethodGet, fmt.Sprintf("/media/posters/%d", asset.ID))
	require.Equal(t, http.StatusOK, posterRec.Code)
	assert.Equal(t, "image/png", posterRec.Header().Get("Content-Type"))
	assert.Equal(t, "public, max-age=31536000, immutable", posterRec.Header().Get("Cache-Control"))
}

func TestMeetingPageAndNotFound(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	loc := texts.Location()
	start := time.Now().In(loc).AddDate(0, 0, 3).Truncate(time.Minute)
	m := seedMeeting(t, st, tx, "2026-12-15", start, "created", true, []string{"Тема встречи"})

	rec := request(t, handler, http.MethodGet, "/meetings/"+m.Slug)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Тема встречи")
	assert.Contains(t, rec.Body.String(), "Встреча "+texts.Date(start))
	asset, err := st.CurrentPoster(context.Background(), m.ID)
	require.NoError(t, err)
	assert.Contains(t, rec.Body.String(), fmt.Sprintf("/media/posters/%d", asset.ID))

	missing := request(t, handler, http.MethodGet, "/meetings/unknown")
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

	page := request(t, handler, http.MethodGet, "/meetings/"+hidden.Slug)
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
	assert.Contains(t, sitemap.Body.String(), "https://misk.club/meetings/"+visible.Slug)
	assert.Contains(t, sitemap.Body.String(), "https://misk.club/meetings/"+manual.Slug)

	robots := request(t, handler, http.MethodGet, "/robots.txt")
	require.Equal(t, http.StatusOK, robots.Code)
	assert.Contains(t, robots.Body.String(), "Disallow: /")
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

	page := request(t, handler, http.MethodGet, "/meetings/"+past.Slug)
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

	page := request(t, handler, http.MethodGet, "/meetings/"+m.Slug)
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

	rec := request(t, handler, http.MethodGet, "/meetings/"+m.Slug)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Название встречи")
	assert.Contains(t, rec.Body.String(), "Описание встречи")
}
