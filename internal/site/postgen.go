package site

import (
	"context"
	"html/template"
	"net/http"
	"time"

	"misk-club-bot/internal/store"
	"misk-club-bot/internal/texts"
)

// postgenPage — страница генератора иллюстраций. Вся обработка картинок
// происходит в браузере; сервер отдаёт только разметку и скрипт.
type postgenPage struct {
	appTexts
	Title       string
	Description string
	Canonical   string
	CSS         template.CSS
	PostgenJS   string
	FooterText  string
	Preview     meetingView
	OGImage     string
	JSONLD      template.JS
}

func (s *Server) postgen(w http.ResponseWriter, r *http.Request) {
	siteTexts, err := s.loadAppTexts(r.Context())
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	footerText, err := s.text(r.Context(), "site.footer_text", nil)
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	now := s.now()
	preview, err := s.postgenPreview(r.Context(), now, siteTexts.PostgenPreviewTitle)
	if err != nil {
		s.fail(w, r, errorCode(err), err)
		return
	}
	s.render(r.Context(), w, "postgen", postgenPage{
		appTexts:    siteTexts,
		Title:       siteTexts.PostgenTitle,
		Description: siteTexts.PostgenDescription,
		Canonical:   s.canonical("/postgen"),
		CSS:         s.styles,
		PostgenJS:   s.postgenJS,
		FooterText:  footerText,
		Preview:     preview,
	})
}

// postgenPreview берёт ближайшую встречу для предпросмотра в разметке главной,
// а если её нет — собирает нейтральный пример.
func (s *Server) postgenPreview(ctx context.Context, now time.Time, fallbackTitle string) (meetingView, error) {
	next, err := s.store.NextScheduledMeeting(ctx, now.Unix())
	if err == nil {
		view, viewErr := s.meetingView(ctx, next, now)
		if viewErr != nil {
			return meetingView{}, viewErr
		}
		if view.Title == "" {
			view.Title = fallbackTitle
		}
		return view, nil
	}
	if !store.ErrNoRows(err) {
		return meetingView{}, err
	}
	start := now.In(texts.Location())
	return meetingView{
		DayMonth: start.Format("02.01"),
		Year:     start.Format("2006"),
		Weekday:  texts.Weekday(start),
		Time:     texts.Clock(start),
		TimeISO:  start.Format(time.RFC3339),
		Place:    texts.DefaultPlace,
		Title:    fallbackTitle,
	}, nil
}
