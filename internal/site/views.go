package site

import (
	"context"
	"fmt"
	"html/template"
	"time"

	"misk-club-bot/internal/store"
	"misk-club-bot/internal/texts"
)

type meetingView struct {
	Slug            string
	Title           string
	Description     string
	DescriptionHTML template.HTML
	Date            string
	DateNumeric     string
	DayMonth        string
	Year            string
	Weekday         string
	Time            string
	TimeISO         string
	Place           string
	Topics          []string
	TopicsShort     string
	PosterID        int64
	HasPoster       bool
	Cancelled       bool
	Past            bool
	Status          string
	URL             string
	// Link — адрес строки архива: страница сайта или экран Mini App.
	Link string
	// Number — порядковый номер встречи в архиве, начиная с самой ранней.
	Number int
	// YearBreak отмечает первую в списке встречу своего года.
	YearBreak bool
}

// homeArchivePreview — сколько прошедших встреч показывает главная.
const homeArchivePreview = 3

type homePage struct {
	Title           string
	Description     string
	Canonical       string
	CSS             template.CSS
	PageHeading     string
	FooterText      string
	TopicsHeading   string
	JoinText        string
	JoinURL         string
	BotURL          string
	ArchiveLinkText string
	WaitingText     string
	ArchiveHeading  string
	NoTopics        string
	Next            *meetingView
	// Recent — превью архива: последние прошедшие встречи.
	Recent  []meetingView
	OGImage string
	JSONLD  template.JS
}

type archivePage struct {
	Title       string
	Description string
	Canonical   string
	CSS         template.CSS
	Heading     string
	Empty       string
	NoTopics    string
	FooterText  string
	Meetings    []meetingView
	OGImage     string
	JSONLD      template.JS
}

type meetingPage struct {
	Title         string
	Description   string
	Canonical     string
	CSS           template.CSS
	Meeting       meetingView
	TimeHeading   string
	PlaceHeading  string
	TopicsHeading string
	BackText      string
	FooterText    string
	OGImage       string
	JSONLD        template.JS
}

type simplePage struct {
	Title       string
	Description string
	Canonical   string
	CSS         template.CSS
	Heading     string
	BackText    string
	FooterText  string
	OGImage     string
	JSONLD      template.JS
}

// appTexts — подписи Mini App, загруженные из версионируемых шаблонов.
type appTexts struct {
	NavLabel         string
	NavAfisha        string
	NavArchive       string
	NavMe            string
	FooterText       string
	ArchiveHeading   string
	NoTopics         string
	TimeHeading      string
	PlaceHeading     string
	TopicsHeading    string
	BackText         string
	ApplyText        string
	WaitingText      string
	ArchiveEmpty     string
	MeHeading        string
	GuestText        string
	CheckingText     string
	TelegramText     string
	ExpiredText      string
	AuthErrorText    string
	MemberText       string
	OwnerText        string
	AdminText        string
	NonMemberText    string
	RsvpTitle        string
	ResultsTitle     string
	UnauthorizedText string

	RsvpStateYes       string
	RsvpStateNo        string
	RsvpStateNone      string
	RsvpStateWithdrawn string
	RsvpStateRemoved   string
	SurveyOpen         string
	SurveyLink         string
	SummaryAvailable   string
	SummaryLocked      string

	SurveyTitle            string
	SurveyHeading          string
	SurveyChecking         string
	SurveyTelegram         string
	SurveyExpired          string
	SurveyError            string
	SurveyClosed           string
	SurveyAccepted         string
	SurveyMemberRequired   string
	SurveyTopicsLabel      string
	SurveyRatingLabel      string
	SurveyCommentLabel     string
	SurveySubmit           string
	SurveySending          string
	SurveyValidationTopics string
	SurveyValidationRating string
	SurveyTooLarge         string
	SurveySummaryTitle     string
	SurveySummaryTopics    string
	SurveySummaryRating    string
	SurveySummaryLocked    string
}

type appPage struct {
	appTexts
	Title        string
	Active       string
	AppCSS       template.CSS
	AppJS        string
	ApplyURL     string
	PosterAlt    string
	FallbackName string
	Next         *meetingView
	Meetings     []meetingView
	Meeting      *meetingView
	SurveyID     int64
}

// appTextFields связывает ключи шаблонов Mini App с полями представления.
func (s *Server) loadAppTexts(ctx context.Context) (appTexts, error) {
	var texts appTexts
	fields := []struct {
		key string
		dst *string
	}{
		{"site.miniapp.nav.label", &texts.NavLabel},
		{"site.miniapp.nav.afisha", &texts.NavAfisha},
		{"site.miniapp.nav.archive", &texts.NavArchive},
		{"site.miniapp.nav.me", &texts.NavMe},
		{"site.footer_text", &texts.FooterText},
		{"site.archive_heading", &texts.ArchiveHeading},
		{"site.archive.no_topics", &texts.NoTopics},
		{"site.time_heading", &texts.TimeHeading},
		{"site.place_heading", &texts.PlaceHeading},
		{"site.topics_heading", &texts.TopicsHeading},
		{"site.back_archive_text", &texts.BackText},
		{"site.miniapp.apply", &texts.ApplyText},
		{"site.miniapp.unauthorized", &texts.UnauthorizedText},
		{"site.waiting_link_text", &texts.WaitingText},
		{"site.archive.empty", &texts.ArchiveEmpty},
		{"site.miniapp.me.heading", &texts.MeHeading},
		{"site.miniapp.me.guest", &texts.GuestText},
		{"site.miniapp.me.checking", &texts.CheckingText},
		{"site.miniapp.me.telegram_required", &texts.TelegramText},
		{"site.miniapp.me.auth_expired", &texts.ExpiredText},
		{"site.miniapp.me.auth_error", &texts.AuthErrorText},
		{"site.miniapp.me.member", &texts.MemberText},
		{"site.miniapp.me.owner", &texts.OwnerText},
		{"site.miniapp.me.admin", &texts.AdminText},
		{"site.miniapp.me.nonmember", &texts.NonMemberText},
		{"site.miniapp.me.rsvp_title", &texts.RsvpTitle},
		{"site.miniapp.me.results_title", &texts.ResultsTitle},
		{"site.miniapp.me.rsvp_state_yes", &texts.RsvpStateYes},
		{"site.miniapp.me.rsvp_state_no", &texts.RsvpStateNo},
		{"site.miniapp.me.rsvp_state_none", &texts.RsvpStateNone},
		{"site.miniapp.me.rsvp_state_withdrawn", &texts.RsvpStateWithdrawn},
		{"site.miniapp.me.rsvp_state_removed", &texts.RsvpStateRemoved},
		{"site.miniapp.me.survey_open", &texts.SurveyOpen},
		{"site.miniapp.me.survey_link", &texts.SurveyLink},
		{"site.miniapp.me.summary_available", &texts.SummaryAvailable},
		{"site.miniapp.me.summary_locked", &texts.SummaryLocked},
		{"site.miniapp.survey.title", &texts.SurveyTitle},
		{"site.miniapp.survey.heading", &texts.SurveyHeading},
		{"site.miniapp.survey.checking", &texts.SurveyChecking},
		{"site.miniapp.survey.telegram_required", &texts.SurveyTelegram},
		{"site.miniapp.survey.expired", &texts.SurveyExpired},
		{"site.miniapp.survey.error", &texts.SurveyError},
		{"site.miniapp.survey.closed", &texts.SurveyClosed},
		{"site.miniapp.survey.accepted", &texts.SurveyAccepted},
		{"site.miniapp.survey.member_required", &texts.SurveyMemberRequired},
		{"site.miniapp.survey.topics_label", &texts.SurveyTopicsLabel},
		{"site.miniapp.survey.rating_label", &texts.SurveyRatingLabel},
		{"site.miniapp.survey.comment_label", &texts.SurveyCommentLabel},
		{"site.miniapp.survey.submit", &texts.SurveySubmit},
		{"site.miniapp.survey.sending", &texts.SurveySending},
		{"site.miniapp.survey.validation_topics", &texts.SurveyValidationTopics},
		{"site.miniapp.survey.validation_rating", &texts.SurveyValidationRating},
		{"site.miniapp.survey.too_large", &texts.SurveyTooLarge},
		{"site.miniapp.survey.summary_title", &texts.SurveySummaryTitle},
		{"site.miniapp.survey.summary_topics", &texts.SurveySummaryTopics},
		{"site.miniapp.survey.summary_locked", &texts.SurveySummaryLocked},
	}
	for _, field := range fields {
		value, err := s.text(ctx, field.key, nil)
		if err != nil {
			return appTexts{}, err
		}
		*field.dst = value
	}
	return texts, nil
}

func (s *Server) appPageBase(ctx context.Context, active string) (appPage, error) {
	texts, err := s.loadAppTexts(ctx)
	if err != nil {
		return appPage{}, err
	}
	return appPage{
		appTexts: texts,
		Active:   active,
		AppCSS:   s.appStyles,
		AppJS:    s.appJS,
		ApplyURL: s.applyURL(),
	}, nil
}

func (s *Server) appMeetingLabels(ctx context.Context, date string) (string, string, error) {
	vars := map[string]any{"Date": date}
	loaded, err := s.loadTexts(ctx,
		textSpec{key: "site.miniapp.poster_alt", vars: vars},
		textSpec{key: "site.miniapp.meeting_title", vars: vars},
	)
	if err != nil {
		return "", "", err
	}
	return loaded["site.miniapp.poster_alt"], loaded["site.miniapp.meeting_title"], nil
}

// applyURL ведёт в личный чат бота и запускает существующий сценарий заявки.
func (s *Server) applyURL() string {
	if s.opts.BotUsername == "" {
		return ""
	}
	return "https://t.me/" + s.opts.BotUsername + "?start=apply"
}

func (s *Server) homeData(ctx context.Context, now time.Time, next store.Meeting, visible []store.Meeting) (homePage, error) {
	loaded, err := s.loadTexts(ctx,
		textSpec{key: "site.meta.home.title"},
		textSpec{key: "site.meta.home.description"},
		textSpec{key: "site.home.heading"},
		textSpec{key: "site.footer_text"},
		textSpec{key: "site.topics_heading"},
		textSpec{key: "site.join_link_text"},
		textSpec{key: "site.archive_link_text"},
		textSpec{key: "site.waiting_link_text"},
		textSpec{key: "site.archive_heading"},
		textSpec{key: "site.archive.no_topics"},
	)
	if err != nil {
		return homePage{}, err
	}
	page := homePage{
		Title:           loaded["site.meta.home.title"],
		Description:     loaded["site.meta.home.description"],
		Canonical:       s.canonical("/"),
		CSS:             s.styles,
		PageHeading:     loaded["site.home.heading"],
		FooterText:      loaded["site.footer_text"],
		TopicsHeading:   loaded["site.topics_heading"],
		JoinText:        loaded["site.join_link_text"],
		JoinURL:         s.botURL(),
		BotURL:          s.botURL(),
		ArchiveLinkText: loaded["site.archive_link_text"],
		WaitingText:     loaded["site.waiting_link_text"],
		ArchiveHeading:  loaded["site.archive_heading"],
		NoTopics:        loaded["site.archive.no_topics"],
	}
	recent, err := s.pastViews(ctx, now, visible, homeArchivePreview, func(v meetingView) string { return v.URL })
	if err != nil {
		return homePage{}, err
	}
	page.Recent = recent
	if next.ID != 0 {
		view, err := s.meetingView(ctx, next, now)
		if err != nil {
			return homePage{}, err
		}
		page.Next = &view
		if view.HasPoster {
			page.OGImage = s.canonical(fmt.Sprintf("/media/posters/%d", view.PosterID))
		}
		page.JSONLD = s.eventJSONLD(view, now)
	}
	return page, nil
}

func (s *Server) archiveData(ctx context.Context, now time.Time, meetings []store.Meeting) (archivePage, error) {
	loaded, err := s.loadTexts(ctx,
		textSpec{key: "site.meta.archive.title"},
		textSpec{key: "site.meta.archive.description"},
		textSpec{key: "site.archive_heading"},
		textSpec{key: "site.archive.empty"},
		textSpec{key: "site.archive.no_topics"},
		textSpec{key: "site.footer_text"},
	)
	if err != nil {
		return archivePage{}, err
	}
	page := archivePage{
		Title:       loaded["site.meta.archive.title"],
		Description: loaded["site.meta.archive.description"],
		Canonical:   s.canonical("/archive"),
		CSS:         s.styles,
		Heading:     loaded["site.archive_heading"],
		Empty:       loaded["site.archive.empty"],
		NoTopics:    loaded["site.archive.no_topics"],
		FooterText:  loaded["site.footer_text"],
	}
	page.Meetings, err = s.pastViews(ctx, now, meetings, 0, func(v meetingView) string { return v.URL })
	if err != nil {
		return archivePage{}, err
	}
	return page, nil
}

// pastViews собирает строки архива из прошедших встреч (список идёт от новых
// к старым): нумерует их с самой ранней и отмечает начало каждого года.
// limit > 0 ограничивает число строк, нумерация при этом остаётся сквозной.
func (s *Server) pastViews(ctx context.Context, now time.Time, meetings []store.Meeting, limit int, link func(meetingView) string) ([]meetingView, error) {
	past := make([]store.Meeting, 0, len(meetings))
	for _, m := range meetings {
		if m.StartsAt < now.Unix() {
			past = append(past, m)
		}
	}
	shown := past
	if limit > 0 && len(shown) > limit {
		shown = shown[:limit]
	}
	views := make([]meetingView, 0, len(shown))
	for i, m := range shown {
		view, err := s.meetingView(ctx, m, now)
		if err != nil {
			return nil, err
		}
		view.Link = link(view)
		view.Number = len(past) - i
		view.YearBreak = i == 0 || view.Year != views[i-1].Year
		views = append(views, view)
	}
	return views, nil
}

func (s *Server) meetingView(ctx context.Context, m store.Meeting, now time.Time) (meetingView, error) {
	loc := texts.Location()
	start := time.Unix(m.StartsAt, 0).In(loc)
	topics, err := s.store.Topics(ctx, m.ID)
	if err != nil {
		return meetingView{}, err
	}
	names := make([]string, 0, len(topics))
	for _, topic := range topics {
		names = append(names, topic.Text)
	}
	poster, err := s.store.CurrentPoster(ctx, m.ID)
	if err != nil && !store.ErrNoRows(err) {
		return meetingView{}, err
	}
	place := m.Place
	if place == "" {
		place = texts.DefaultPlace
	}
	view := meetingView{
		Slug:            m.Slug,
		Title:           m.Title,
		Description:     m.Description,
		DescriptionHTML: linkify(m.Description),
		Date:            texts.Date(start),
		DateNumeric:     start.Format("02.01.2006"),
		DayMonth:        start.Format("02.01"),
		Year:            start.Format("2006"),
		Weekday:         texts.Weekday(start),
		Time:            texts.Clock(start),
		TimeISO:         start.Format(time.RFC3339),
		Place:           place,
		Topics:          names,
		TopicsShort:     texts.TopicsShort(names),
		HasPoster:       poster.ID != 0,
		PosterID:        poster.ID,
		Cancelled:       m.Status == "cancelled",
		Past:            !start.After(now),
		URL:             s.canonical("/archive/" + m.Slug),
	}
	if view.Cancelled {
		status, err := s.texts.Render(ctx, "site.status.cancelled", nil)
		if err != nil {
			return meetingView{}, err
		}
		view.Status = status.Text
	}
	return view, nil
}
