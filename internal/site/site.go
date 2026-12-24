// Package site обслуживает публичный сайт клуба.
package site

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/persona"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/texts"
)

//go:embed templates/*.html static/*
var assets embed.FS

// Options — настройки сайта.
type Options struct {
	Env         string
	PublicURL   string
	BotUsername string
	Now         func() time.Time
}

// loaderPersona — персонаж заставки медленной загрузки.
const loaderPersona = "lemur"

// personaAsset — адреса картинок персоны с хэшем содержимого.
type personaAsset struct {
	Still string
	Anims string
}

// Server — HTTP-обработчики сайта.
type Server struct {
	store          *store.Store
	texts          *texts.Texts
	opts           Options
	tmpl           *template.Template
	styles         template.CSS
	appStyles      template.CSS
	appJS          string
	personaJS      string
	postgenJS      string
	gameJS         string
	personas       *persona.Catalog
	personaAssets  map[string]personaAsset
	seasonStyles   map[string]template.CSS
	logoPreview    linkPreview
	seasonPreviews map[string]linkPreview
	static         http.Handler
	miniapp        MiniAppDependencies
	membership     *membershipCache
	now            func() time.Time
}

// New создаёт сайт. Закрытые зависимости Mini App остаются только в памяти сервера.
func New(st *store.Store, tx *texts.Texts, opts Options, miniapp MiniAppDependencies) (*Server, error) {
	tmpl, err := template.New("site").Funcs(template.FuncMap{
		"runes": utf8.RuneCountInString,
		"dict":  templateDict,
	}).ParseFS(assets, "templates/*.html")
	if err != nil {
		return nil, err
	}
	personas, err := persona.Builtin()
	if err != nil {
		return nil, fmt.Errorf("load builtin personas: %w", err)
	}
	personaAssets := make(map[string]personaAsset, len(personas.All()))
	for _, p := range personas.All() {
		still, ok := personas.File(p.Slug, "still.png")
		if !ok {
			return nil, fmt.Errorf("persona %q: missing still.png", p.Slug)
		}
		anims, ok := personas.File(p.Slug, "anims.png")
		if !ok {
			return nil, fmt.Errorf("persona %q: missing anims.png", p.Slug)
		}
		stillSum := sha256.Sum256(still)
		animsSum := sha256.Sum256(anims)
		personaAssets[p.Slug] = personaAsset{
			Still: "/static/personas/" + p.Slug + "/still.png?v=" + hex.EncodeToString(stillSum[:4]),
			Anims: "/static/personas/" + p.Slug + "/anims.png?v=" + hex.EncodeToString(animsSum[:4]),
		}
	}
	seasonal, err := seasonStyles(seasons, personas, personaAssets)
	if err != nil {
		return nil, err
	}
	logoPreview, err := newLogoPreview()
	if err != nil {
		return nil, err
	}
	seasonalPreviews, err := seasonPreviews(seasons, personas)
	if err != nil {
		return nil, err
	}
	css, err := readCSS("static/base.css", "static/style.css")
	if err != nil {
		return nil, err
	}
	appCSS, err := readCSS("static/base.css", "static/miniapp.css")
	if err != nil {
		return nil, err
	}
	loaderAnims, ok := personas.File(loaderPersona, "anims.png")
	if !ok {
		return nil, fmt.Errorf("persona %q: missing anims.png", loaderPersona)
	}
	loaderRule := []byte("\n:root { --loader: url(data:image/png;base64," + base64.StdEncoding.EncodeToString(loaderAnims) + ") }\n")
	css = append(css, loaderRule...)
	appCSS = append(appCSS, loaderRule...)
	appJS, err := assets.ReadFile("static/miniapp.js")
	if err != nil {
		return nil, err
	}
	appJSSum := sha256.Sum256(appJS)
	personaJS, err := assets.ReadFile("static/persona.js")
	if err != nil {
		return nil, err
	}
	personaJSSum := sha256.Sum256(personaJS)
	postgenJS, err := assets.ReadFile("static/postgen.js")
	if err != nil {
		return nil, err
	}
	postgenJSSum := sha256.Sum256(postgenJS)
	gameJS, err := assets.ReadFile("static/game.js")
	if err != nil {
		return nil, err
	}
	gameJSSum := sha256.Sum256(gameJS)
	staticFS, err := fs.Sub(assets, "static")
	if err != nil {
		return nil, err
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Server{
		store:          st,
		texts:          tx,
		opts:           opts,
		tmpl:           tmpl,
		styles:         template.CSS(css),
		appStyles:      template.CSS(appCSS),
		appJS:          "/static/miniapp.js?v=" + hex.EncodeToString(appJSSum[:4]),
		personaJS:      "/static/persona.js?v=" + hex.EncodeToString(personaJSSum[:4]),
		postgenJS:      "/static/postgen.js?v=" + hex.EncodeToString(postgenJSSum[:4]),
		gameJS:         "/static/game.js?v=" + hex.EncodeToString(gameJSSum[:4]),
		personas:       personas,
		personaAssets:  personaAssets,
		seasonStyles:   seasonal,
		logoPreview:    logoPreview,
		seasonPreviews: seasonalPreviews,
		static:         http.FileServer(http.FS(staticFS)),
		miniapp:        miniapp,
		membership:     newMembershipCache(membershipCacheTTL, now),
		now:            now,
	}, nil
}

// templateDict собирает map из пар ключ-значение для передачи во вложенный шаблон.
func templateDict(pairs ...any) (map[string]any, error) {
	if len(pairs)%2 != 0 {
		return nil, errors.New("dict: нечётное число аргументов")
	}
	out := make(map[string]any, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if !ok {
			return nil, fmt.Errorf("dict: ключ %v не строка", pairs[i])
		}
		out[key] = pairs[i+1]
	}
	return out, nil
}

// readCSS склеивает встроенные таблицы стилей в одну строку для инлайна в HTML.
func readCSS(paths ...string) ([]byte, error) {
	var out []byte
	for _, path := range paths {
		data, err := assets.ReadFile(path)
		if err != nil {
			return nil, err
		}
		out = append(out, data...)
		out = append(out, '\n')
	}
	return out, nil
}

// Handler возвращает маршрутизатор сайта.
func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(s.withLogger)
	r.Use(s.recoverer)
	r.Use(securityHeaders)
	r.Get("/", s.home)
	r.Get("/archive", s.archive)
	r.Get("/archive/{slug}", s.meeting)
	r.Get("/meetings/{slug}", s.legacyMeeting)
	r.Get("/media/posters/{id}", s.poster)
	r.Get("/static/personas/{slug}/{file}", s.personaFile)
	r.Head("/static/personas/{slug}/{file}", s.personaFile)
	r.Get(logoPreviewPath, s.logoPreviewFile)
	r.Head(logoPreviewPath, s.logoPreviewFile)
	r.Handle("/static/*", s.staticFiles())
	r.Get("/robots.txt", s.robots)
	r.Get("/sitemap.xml", s.sitemap)
	r.Get("/healthz", s.healthz)
	r.Group(func(r chi.Router) {
		r.Use(noindexNofollow)
		r.Get("/app", s.appHome)
		r.Get("/app/archive", s.appArchive)
		r.Get("/app/meetings/{slug}", s.appMeeting)
		r.Get("/app/me", s.appMe)
		r.Get("/app/me/meetings", s.appMeetings)
		r.Get("/app/games", s.appGames)
		r.Get("/app/games/knowledge", s.appKnowledge)
		r.Get("/app/survey/{id}", s.appSurvey)
		r.Get("/postgen", s.postgen)
		r.Group(func(r chi.Router) {
			r.Use(noStore)
			r.Get("/api/miniapp/me", s.miniAppMe)
			r.Get("/api/miniapp/me/meetings", s.miniAppMeetings)
			r.Get("/api/miniapp/survey/{id}", s.miniAppSurvey)
			r.Post("/api/miniapp/survey/{id}", s.miniAppSurveySubmit)
			r.Get("/api/miniapp/games/knowledge", s.miniAppGameLevels)
			r.Post("/api/miniapp/games/knowledge/levels/{level}/runs", s.miniAppGameStart)
			r.Get("/api/miniapp/games/knowledge/levels/{level}/leaderboard", s.miniAppGameLeaderboard)
			r.Post("/api/miniapp/games/taps", s.miniAppGameTap)
			r.Post("/api/miniapp/games/finish", s.miniAppGameFinish)
			r.Post("/api/miniapp/games/name", s.miniAppGameName)
		})
	})
	r.NotFound(s.notFound)
	return r
}

// logoPreviewFile отдаёт превью ссылки с логотипом.
func (s *Server) logoPreviewFile(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(s.logoPreview.PNG)
}

// personaFile отдаёт still.png и anims.png из каталога персон и готовое превью ссылки preview.png.
func (s *Server) personaFile(w http.ResponseWriter, r *http.Request) {
	slug, file := chi.URLParam(r, "slug"), chi.URLParam(r, "file")
	data, ok := s.personas.File(slug, file)
	if file == "preview.png" {
		var preview linkPreview
		preview, ok = s.seasonPreviews[slug]
		data = preview.PNG
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(data)
}

func (s *Server) staticFiles() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.StripPrefix("/static/", s.static).ServeHTTP(w, r)
	})
}

// noindexNofollow запрещает индексацию маршрутов Mini App в любой среде.
func noindexNofollow(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		next.ServeHTTP(w, r)
	})
}

// securityHeaders задаёт общие защитные заголовки. Страницы /app* открываются
// во фрейме web.telegram.org, поэтому X-Frame-Options на них не ставится.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		if r.URL.Path != "/app" && !strings.HasPrefix(r.URL.Path, "/app/") {
			w.Header().Set("X-Frame-Options", "DENY")
		}
		next.ServeHTTP(w, r)
	})
}

// noStore запрещает кэширование ответов с членским состоянием.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := s.now()
		reqID := middleware.GetReqID(r.Context())
		w.Header().Set("X-Request-Id", reqID)
		logger := logx.From(r.Context()).With("request_id", reqID)
		ctx := logx.With(r.Context(), logger)
		r = r.WithContext(ctx)
		if s.opts.Env == "test" {
			w.Header().Set("X-Robots-Tag", "noindex")
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		logger.Debug("http.request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", s.now().Sub(start).Milliseconds(),
		)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if value := recover(); value != nil {
				err := fmt.Errorf("panic: %v", value)
				logx.Fail(r.Context(), s.store, "http.handler_panic", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("unavailable"))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok"))
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	next, err := s.store.NextScheduledMeeting(r.Context(), now.Unix())
	if err != nil && !store.ErrNoRows(err) {
		s.fail(w, r, "database.request_failed", err)
		return
	}

	visible, err := s.store.VisibleMeetings(r.Context())
	if err != nil {
		s.fail(w, r, "database.request_failed", err)
		return
	}
	data, err := s.homeData(r.Context(), now, next, visible)
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	if data.BotURL == "" {
		logx.Error(r.Context(), "site.bot_link_missing", "reason", "telegram bot username is empty")
	}
	s.render(r.Context(), w, "home", data)
}

func (s *Server) archive(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	visible, err := s.store.VisibleMeetings(r.Context())
	if err != nil {
		s.fail(w, r, "database.request_failed", err)
		return
	}
	data, err := s.archiveData(r.Context(), now, visible)
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	s.render(r.Context(), w, "archive", data)
}

func (s *Server) meeting(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	m, err := s.store.VisibleMeetingBySlug(r.Context(), slug)
	if err != nil {
		if store.ErrNoRows(err) {
			s.notFound(w, r)
			return
		}
		s.fail(w, r, "database.request_failed", err)
		return
	}
	now := s.now()
	view, err := s.meetingView(r.Context(), m, now)
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	dateVars := map[string]any{
		"Date":        view.Date,
		"Weekday":     view.Weekday,
		"Time":        view.Time,
		"TopicsShort": view.TopicsShort,
	}
	loaded, err := s.loadTexts(r.Context(),
		textSpec{key: "site.meta.meeting.title", vars: dateVars},
		textSpec{key: "site.meta.meeting.description", vars: dateVars},
		textSpec{key: "site.time_heading"},
		textSpec{key: "site.place_heading"},
		textSpec{key: "site.topics_heading"},
		textSpec{key: "site.back_archive_text"},
		textSpec{key: "site.footer_text"},
	)
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	page := meetingPage{
		Title:         loaded["site.meta.meeting.title"],
		Description:   loaded["site.meta.meeting.description"],
		Canonical:     s.canonical("/archive/" + m.Slug),
		Meeting:       view,
		CSS:           s.styles,
		TimeHeading:   loaded["site.time_heading"],
		PlaceHeading:  loaded["site.place_heading"],
		TopicsHeading: loaded["site.topics_heading"],
		BackText:      loaded["site.back_archive_text"],
		FooterText:    loaded["site.footer_text"],
	}
	page.OGImage, err = s.ogImage(r.Context(), m.ID)
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	if !view.Past && !view.Cancelled {
		page.JSONLD = s.eventJSONLD(view, now)
	}
	s.render(r.Context(), w, "meeting", page)
}

func (s *Server) appHome(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	next, err := s.store.NextScheduledMeeting(r.Context(), now.Unix())
	if err != nil && !store.ErrNoRows(err) {
		s.fail(w, r, "database.request_failed", err)
		return
	}
	page, err := s.appPageBase(r.Context(), "afisha")
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	loaded, err := s.loadTexts(r.Context(), textSpec{key: "site.meta.home.title"})
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	page.Title = loaded["site.meta.home.title"]
	if next.ID != 0 {
		view, err := s.meetingView(r.Context(), next, now)
		if err != nil {
			s.fail(w, r, errorCode(err), err)
			return
		}
		page.PosterAlt, page.FallbackName, err = s.appMeetingLabels(r.Context(), view.Date)
		if err != nil {
			s.fail(w, r, errorCode(err), err)
			return
		}
		page.Next = &view
	} else {
		page.Seasonal, err = s.seasonal(r.Context(), now)
		if err != nil {
			s.fail(w, r, errorCode(err), err)
			return
		}
		if page.Seasonal != nil {
			page.AppCSS += page.Seasonal.CSS
		}
	}
	s.render(r.Context(), w, "app_home", page)
}

func (s *Server) appArchive(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	visible, err := s.store.VisibleMeetings(r.Context())
	if err != nil {
		s.fail(w, r, "database.request_failed", err)
		return
	}
	page, err := s.appPageBase(r.Context(), "archive")
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	loaded, err := s.loadTexts(r.Context(), textSpec{key: "site.meta.archive.title"})
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	page.Title = loaded["site.meta.archive.title"]
	page.Meetings, err = s.pastViews(r.Context(), now, visible, 0, func(v meetingView) string {
		return "/app/meetings/" + v.Slug
	})
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	s.render(r.Context(), w, "app_archive", page)
}

func (s *Server) appMeeting(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	m, err := s.store.VisibleMeetingBySlug(r.Context(), slug)
	if err != nil {
		if store.ErrNoRows(err) {
			s.notFound(w, r)
			return
		}
		s.fail(w, r, "database.request_failed", err)
		return
	}
	now := s.now()
	view, err := s.meetingView(r.Context(), m, now)
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	page, err := s.appPageBase(r.Context(), "archive")
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	date := map[string]any{"Date": view.Date}
	loaded, err := s.loadTexts(r.Context(),
		textSpec{key: "site.meta.meeting.title", vars: map[string]any{
			"Date":        view.Date,
			"Weekday":     view.Weekday,
			"Time":        view.Time,
			"TopicsShort": view.TopicsShort,
		}},
		textSpec{key: "site.miniapp.poster_alt", vars: date},
		textSpec{key: "site.miniapp.meeting_title", vars: date},
	)
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	page.Title = loaded["site.meta.meeting.title"]
	page.PosterAlt = loaded["site.miniapp.poster_alt"]
	page.FallbackName = loaded["site.miniapp.meeting_title"]
	page.Meeting = &view
	s.render(r.Context(), w, "app_meeting", page)
}

func (s *Server) appMe(w http.ResponseWriter, r *http.Request) {
	page, err := s.appPageBase(r.Context(), "me")
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	loaded, err := s.loadTexts(r.Context(), textSpec{key: "site.miniapp.me.title"})
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	page.Title = loaded["site.miniapp.me.title"]
	s.render(r.Context(), w, "app_me", page)
}

func (s *Server) appGames(w http.ResponseWriter, r *http.Request) {
	page, err := s.appPageBase(r.Context(), "games")
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	page.Title = page.GamesTitle
	banner, err := s.gameBanner(r.Context())
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	page.BannerLeft = banner[0]
	page.BannerRight = banner[1]
	s.render(r.Context(), w, "app_games", page)
}

func (s *Server) appKnowledge(w http.ResponseWriter, r *http.Request) {
	page, err := s.appPageBase(r.Context(), "games")
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	page.Title = page.KnowledgeTitle
	page.PersonaJS = s.personaJS
	page.GameJS = s.gameJS
	page.TutorialAlways = s.opts.Env == "test"
	s.render(r.Context(), w, "app_knowledge", page)
}

// legacyMeeting перенаправляет старые адреса страниц встреч на новый раздел.
func (s *Server) legacyMeeting(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if _, err := s.store.VisibleMeetingBySlug(r.Context(), slug); err != nil {
		if store.ErrNoRows(err) {
			s.notFound(w, r)
			return
		}
		s.fail(w, r, "database.request_failed", err)
		return
	}
	http.Redirect(w, r, "/archive/"+slug, http.StatusMovedPermanently)
}

func (s *Server) poster(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		s.notFound(w, r)
		return
	}
	p, err := s.store.VisiblePoster(r.Context(), id)
	if err != nil {
		if store.ErrNoRows(err) {
			s.notFound(w, r)
			return
		}
		s.fail(w, r, "database.request_failed", err)
		return
	}
	w.Header().Set("Content-Type", posterContentType(p.MimeType))
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(p.Data)
}

// posterContentType отдаёт только разрешённые типы изображений.
func posterContentType(mimeType string) string {
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "image/png", "image/jpeg", "image/webp":
		return strings.ToLower(strings.TrimSpace(mimeType))
	default:
		return "application/octet-stream"
	}
}

func (s *Server) robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if s.opts.Env == "test" {
		_, _ = w.Write([]byte("User-agent: *\nDisallow: /\n"))
		return
	}
	var b strings.Builder
	b.WriteString("User-agent: *\nAllow: /\n")
	if s.opts.PublicURL != "" {
		fmt.Fprintf(&b, "Sitemap: %s/sitemap.xml\n", s.opts.PublicURL)
	}
	_, _ = w.Write([]byte(b.String()))
}

func (s *Server) sitemap(w http.ResponseWriter, r *http.Request) {
	visible, err := s.store.VisibleMeetings(r.Context())
	if err != nil {
		s.fail(w, r, "database.request_failed", err)
		return
	}
	urls := []sitemapURL{
		{Loc: s.canonical("/")},
		{Loc: s.canonical("/archive")},
	}
	for _, m := range visible {
		urls = append(urls, sitemapURL{Loc: s.canonical("/archive/" + m.Slug), LastMod: time.Unix(m.UpdatedAt, 0).UTC().Format("2006-01-02")})
	}
	doc := sitemapDoc{URLs: urls}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write([]byte(xml.Header))
	_ = xml.NewEncoder(w).Encode(doc)
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	heading, err := s.text(r.Context(), "site.not_found_title", nil)
	if err != nil {
		heading = "Страница не найдена"
	}
	backText, err := s.text(r.Context(), "site.back_home_text", nil)
	if err != nil {
		backText = "← На главную"
	}
	footerText, err := s.text(r.Context(), "site.footer_text", nil)
	if err != nil {
		footerText = "ИНСТИТУТ МИСКАТОНИК"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	if err := s.tmpl.ExecuteTemplate(w, "notfound", simplePage{
		Title:       heading + " — Институт Мискатоник",
		Description: heading + ".",
		Canonical:   s.canonical(r.URL.Path),
		CSS:         s.styles,
		Heading:     heading,
		BackText:    backText,
		FooterText:  footerText,
	}); err != nil {
		logx.Fail(r.Context(), s.store, "template.render_failed", err, "template_key", "notfound")
	}
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, code string, err error) {
	logx.Fail(r.Context(), s.store, code, err)
	http.Error(w, "internal server error", http.StatusInternalServerError)
}

// templateError отмечает ошибки рендера шаблонов, чтобы журнал не путал их
// со сбоями базы данных.
type templateError struct {
	err error
}

func (e *templateError) Error() string { return e.err.Error() }
func (e *templateError) Unwrap() error { return e.err }

func errorCode(err error) string {
	var templateErr *templateError
	if errors.As(err, &templateErr) {
		return "template.render_failed"
	}
	return "database.request_failed"
}

func (s *Server) render(ctx context.Context, w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tmpl.ExecuteTemplate(w, name, data); err != nil {
		logx.Fail(ctx, s.store, "template.render_failed", err, "template_key", name)
	}
}

func (s *Server) canonical(path string) string {
	return s.opts.PublicURL + path
}

func (s *Server) text(ctx context.Context, key string, vars map[string]any) (string, error) {
	rendered, err := s.texts.Render(ctx, key, vars)
	if err != nil {
		return "", &templateError{err: err}
	}
	return rendered.Text, nil
}

// textSpec описывает один шаблон для пакетной загрузки текстов страницы.
type textSpec struct {
	key  string
	vars map[string]any
}

// loadTexts загружает список текстов за один вызов и возвращает первую ошибку.
func (s *Server) loadTexts(ctx context.Context, specs ...textSpec) (map[string]string, error) {
	out := make(map[string]string, len(specs))
	for _, spec := range specs {
		value, err := s.text(ctx, spec.key, spec.vars)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", spec.key, err)
		}
		out[spec.key] = value
	}
	return out, nil
}

func (s *Server) botURL() string {
	if s.opts.BotUsername == "" {
		return ""
	}
	return "https://t.me/" + s.opts.BotUsername
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

type sitemapDoc struct {
	XMLName xml.Name     `xml:"urlset"`
	XMLNS   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

func (s *Server) eventJSONLD(view meetingView, now time.Time) template.JS {
	name := "Встреча клуба Институт Мискатоник"
	if view.Title != "" {
		name = view.Title
	}
	event := map[string]any{
		"@context":    "https://schema.org",
		"@type":       "Event",
		"name":        name,
		"startDate":   view.TimeISO,
		"eventStatus": "https://schema.org/EventScheduled",
		"url":         s.canonical("/archive/" + view.Slug),
	}
	if view.Place != "" {
		event["location"] = map[string]any{"@type": "Place", "name": view.Place}
	}
	if view.Cancelled {
		event["eventStatus"] = "https://schema.org/EventCancelled"
	}
	encoded, err := json.Marshal(event)
	if err != nil {
		return ""
	}
	return template.JS(encoded)
}
