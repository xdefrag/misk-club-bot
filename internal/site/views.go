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
}

type homePage struct {
	Title          string
	Description    string
	Canonical      string
	CSS            template.CSS
	Intro          string
	NextHeading    string
	ArchiveHeading string
	TimeHeading    string
	PlaceHeading   string
	TopicsHeading  string
	Next           *meetingView
	Archive        []meetingView
	Empty          string
	BotURL         string
	ChannelURL     string
	BotText        string
	ChannelText    string
	OGImage        string
	JSONLD         template.JS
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
	OGImage       string
	JSONLD        template.JS
}

type simplePage struct {
	Title       string
	Description string
	Canonical   string
	CSS         template.CSS
	OGImage     string
	JSONLD      template.JS
}

func (s *Server) homeData(ctx context.Context, now time.Time, next store.Meeting, visible []store.Meeting) (homePage, error) {
	render := func(key string, vars map[string]any) (string, error) {
		out, err := s.texts.Render(ctx, key, vars)
		if err != nil {
			return "", err
		}
		return out.Text, nil
	}

	title, err := render("site.meta.home.title", nil)
	if err != nil {
		return homePage{}, err
	}
	description, err := render("site.meta.home.description", nil)
	if err != nil {
		return homePage{}, err
	}
	intro, err := render("site.home.intro", nil)
	if err != nil {
		return homePage{}, err
	}
	nextHeading, err := render("site.next_heading", nil)
	if err != nil {
		return homePage{}, err
	}
	archiveHeading, err := render("site.archive_heading", nil)
	if err != nil {
		return homePage{}, err
	}
	timeHeading, err := render("site.time_heading", nil)
	if err != nil {
		return homePage{}, err
	}
	placeHeading, err := render("site.place_heading", nil)
	if err != nil {
		return homePage{}, err
	}
	topicsHeading, err := render("site.topics_heading", nil)
	if err != nil {
		return homePage{}, err
	}
	empty, err := render("site.empty", nil)
	if err != nil {
		return homePage{}, err
	}
	botText, err := render("site.bot_link_text", nil)
	if err != nil {
		return homePage{}, err
	}
	channelText, err := render("site.channel_link_text", nil)
	if err != nil {
		return homePage{}, err
	}

	page := homePage{
		Title:          title,
		Description:    description,
		Canonical:      s.canonical("/"),
		CSS:            s.styles,
		Intro:          intro,
		NextHeading:    nextHeading,
		ArchiveHeading: archiveHeading,
		TimeHeading:    timeHeading,
		PlaceHeading:   placeHeading,
		TopicsHeading:  topicsHeading,
		Empty:          empty,
		BotText:        botText,
		ChannelText:    channelText,
	}
	if s.opts.BotUsername != "" {
		page.BotURL = "https://t.me/" + s.opts.BotUsername
	}
	channelURL, err := s.store.SettingOr(ctx, "site.channel_link", "")
	if err != nil {
		return homePage{}, err
	}
	page.ChannelURL = channelURL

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

	for _, m := range visible {
		if m.ID == next.ID {
			continue
		}
		view, err := s.meetingView(ctx, m, now)
		if err != nil {
			return homePage{}, err
		}
		page.Archive = append(page.Archive, view)
	}
	return page, nil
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
		URL:             s.canonical("/meetings/" + m.Slug),
	}
	switch {
	case view.Cancelled:
		status, err := s.texts.Render(ctx, "site.status.cancelled", nil)
		if err != nil {
			return meetingView{}, err
		}
		view.Status = status.Text
	case view.Past:
		status, err := s.texts.Render(ctx, "site.status.past", nil)
		if err != nil {
			return meetingView{}, err
		}
		view.Status = status.Text
	}
	return view, nil
}
