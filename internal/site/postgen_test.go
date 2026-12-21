package site_test

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/store"
	"misk-club-bot/internal/texts"
)

var postgenScriptPattern = regexp.MustCompile(`/static/postgen\.js\?v=[0-9a-f]{8}`)

func TestPostgenPageIsNoindexAndUsesVersionedScript(t *testing.T) {
	_, _, handler := newSite(t, "production")

	rec := request(t, handler, http.MethodGet, "/postgen")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "noindex, nofollow", rec.Header().Get("X-Robots-Tag"))
	assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
	body := rec.Body.String()
	assert.Contains(t, body, `data-postgen`)
	assert.Contains(t, body, "Генератор иллюстраций")
	assert.Contains(t, body, "Поиск на Wikimedia Commons")
	assert.Contains(t, body, ">Скачать PNG</button>")
	assert.Contains(t, body, "Строка атрибуции")
	assert.Contains(t, body, "Красный &#43; жёлтый")
	assert.NotContains(t, body, "Контрастность")
	assert.NotContains(t, body, "Светлость")
	assert.Contains(t, body, "Гамма")
	assert.Contains(t, body, "Алгоритм")
	assert.NotContains(t, body, "Скачать для Telegram")
	assert.NotContains(t, body, "data-postgen-download-telegram")
	assert.Contains(t, body, "data-postgen-format=\"2x3\"")
	assert.Contains(t, body, "data-postgen-format=\"1x1\"")
	assert.Contains(t, body, "В Telegram")
	assert.Contains(t, body, "Пробное название")
	assert.Contains(t, body, "На сайте")
	assert.Contains(t, body, "data-postgen-tg-title")
	assert.Contains(t, body, "data-postgen-tg-canvas")
	assert.Contains(t, body, "data-postgen-safe")
	assert.Contains(t, body, "Источник")
	assert.Contains(t, body, "Свой файл")
	assert.Contains(t, body, "Экспорт")
	assert.Contains(t, body, "Тяните, чтобы сдвинуть кадр")
	assert.Contains(t, body, "Результат обработки")
	assert.Contains(t, body, `role="tablist"`)
	assert.Contains(t, body, `data-postgen-zoom-value>100%</output>`)
	assert.Equal(t, 6, strings.Count(body, `role="tab"`))
	assert.Equal(t, 6, strings.Count(body, `role="tabpanel"`))
	markup := body[strings.Index(body, "<body>"):]
	assert.NotContains(t, markup, "site-footer")
	assert.NotContains(t, markup, "site-header")
	match := postgenScriptPattern.FindString(body)
	require.NotEmpty(t, match, "URL postgen.js должен содержать хэш содержимого")

	script := request(t, handler, http.MethodGet, match)
	require.Equal(t, http.StatusOK, script.Code)
	assert.Contains(t, script.Body.String(), "commons.wikimedia.org")
}

func TestPostgenRouteIsDirectOnly(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	start := time.Now().In(texts.Location()).AddDate(0, 0, 2).Truncate(time.Minute)
	seedMeeting(t, st, tx, "2026-12-27", start, "created", true, []string{"Тема"})

	home := request(t, handler, http.MethodGet, "/")
	require.Equal(t, http.StatusOK, home.Code)
	assert.NotContains(t, home.Body.String(), `href="/postgen"`)

	archive := request(t, handler, http.MethodGet, "/archive")
	require.Equal(t, http.StatusOK, archive.Code)
	assert.NotContains(t, archive.Body.String(), `href="/postgen"`)

	sitemap := request(t, handler, http.MethodGet, "/sitemap.xml")
	require.Equal(t, http.StatusOK, sitemap.Code)
	assert.NotContains(t, sitemap.Body.String(), "/postgen")

	robots := request(t, handler, http.MethodGet, "/robots.txt")
	require.Equal(t, http.StatusOK, robots.Code)
	assert.NotContains(t, robots.Body.String(), "/postgen")
}

func TestPostgenPreviewUsesNextMeeting(t *testing.T) {
	st, tx, handler := newSite(t, "test")
	start := time.Now().In(texts.Location()).AddDate(0, 0, 3).Truncate(time.Minute)
	m := seedMeeting(t, st, tx, "2026-12-28", start, "created", true, []string{"Тема"})
	require.NoError(t, st.UpdateMeeting(context.Background(), m.ID, map[string]any{
		"title": "Название для предпросмотра",
	}, store.AuditEntry{Action: "meeting.title_changed"}))

	rec := request(t, handler, http.MethodGet, "/postgen")
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Название для предпросмотра")
	assert.Contains(t, body, start.Format("02.01"))
	assert.Contains(t, body, texts.Weekday(start))
	assert.Contains(t, body, `postgen__poster postgen__poster--cover`)
}
