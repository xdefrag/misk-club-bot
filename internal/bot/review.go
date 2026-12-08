package bot

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/go-telegram/bot/models"

	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
)

const applicationPageSize = 5

var (
	activeApplicationStatuses  = []string{"pending", "approved_waiting"}
	historyApplicationStatuses = []string{"rejected", "closed"}
)

func (s *Service) applicationsMenu(ctx context.Context, chatID int64) bool {
	title, ok := s.render(ctx, "bot.menu.applications", nil)
	if !ok {
		return false
	}
	active, ok := s.button(ctx, "bot.btn.applications_active")
	if !ok {
		return false
	}
	history, ok := s.button(ctx, "bot.btn.applications_history")
	if !ok {
		return false
	}
	rows := [][]telegram.Button{
		{
			{Text: active, Data: "app:list:active:0"},
			{Text: history, Data: "app:list:history:0"},
		},
	}
	if _, err := s.tg.SendMessage(ctx, chatID, title.Text, telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: rows}}); err != nil {
		s.failTelegram(ctx, "send_applications_menu", err)
		return false
	}
	return true
}

// applicationList показывает страницу активных заявок или истории.
func (s *Service) applicationList(ctx context.Context, chatID int64, kind string, offset int) bool {
	statuses := activeApplicationStatuses
	total, err := s.store.CountApplications(ctx, statuses)
	headingKey := "bot.app.queue.active"
	emptyKey := "bot.app.empty_active"
	if kind == "history" {
		statuses = historyApplicationStatuses
		headingKey = "bot.app.queue.history"
		emptyKey = "bot.app.empty_history"
	}
	if err != nil {
		s.failDB(ctx, "count_applications", err)
		s.sendCommonError(ctx, chatID)
		return false
	}
	if offset < 0 {
		offset = 0
	}

	apps, err := s.store.ApplicationsPage(ctx, statuses, applicationPageSize+1, offset)
	if err != nil {
		s.failDB(ctx, "applications_page", err)
		s.sendCommonError(ctx, chatID)
		return false
	}
	hasNext := len(apps) > applicationPageSize
	if hasNext {
		apps = apps[:applicationPageSize]
	}
	if len(apps) == 0 && offset == 0 {
		return s.sendKey(ctx, chatID, emptyKey, nil, s.applicationsBackMarkup(ctx, kind, offset))
	}

	heading, ok := s.render(ctx, headingKey, map[string]any{"Count": total})
	if !ok {
		return false
	}
	var rows [][]telegram.Button
	for _, app := range apps {
		label, ok := s.render(ctx, "bot.app.list_item", map[string]any{
			"ID":   app.ID,
			"Name": applicationName(app),
			"Date": applicationDate(app.SubmittedAt),
		})
		if !ok {
			return false
		}
		rows = append(rows, []telegram.Button{{
			Text: truncate(label.Text, 60),
			Data: fmt.Sprintf("app:open:%d", app.ID),
		}})
	}

	var paging []telegram.Button
	if offset > 0 {
		prev, ok := s.button(ctx, "bot.btn.prev")
		if !ok {
			return false
		}
		before := offset - applicationPageSize
		if before < 0 {
			before = 0
		}
		paging = append(paging, telegram.Button{
			Text: prev,
			Data: fmt.Sprintf("app:list:%s:%d", kind, before),
		})
	}
	if hasNext {
		next, ok := s.button(ctx, "bot.btn.next")
		if !ok {
			return false
		}
		paging = append(paging, telegram.Button{
			Text: next,
			Data: fmt.Sprintf("app:list:%s:%d", kind, offset+applicationPageSize),
		})
	}
	if len(paging) > 0 {
		rows = append(rows, paging)
	}
	back, ok := s.button(ctx, "bot.btn.back")
	if !ok {
		return false
	}
	rows = append(rows, []telegram.Button{{Text: back, Data: "app:menu"}})

	if _, err := s.tg.SendMessage(ctx, chatID, heading.Text, telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: rows}}); err != nil {
		s.failTelegram(ctx, "send_application_list", err)
		return false
	}
	return true
}

func (s *Service) applicationsBackMarkup(ctx context.Context, kind string, offset int) telegram.Markup {
	back, ok := s.button(ctx, "bot.btn.back")
	if !ok {
		return telegram.Markup{}
	}
	return telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: [][]telegram.Button{{
		{Text: back, Data: fmt.Sprintf("app:list:%s:%d", kind, offset)},
	}}}}
}

// openApplication показывает полную карточку заявки.
func (s *Service) openApplication(ctx context.Context, chatID, id int64) bool {
	app, err := s.store.Application(ctx, id)
	if err != nil {
		if store.ErrNoRows(err) {
			s.sendKey(ctx, chatID, "bot.app.not_found", nil, telegram.Markup{})
			return false
		}
		s.failDB(ctx, "application", err)
		s.sendCommonError(ctx, chatID)
		return false
	}
	note := ""
	if app.Status == "approved_waiting" {
		if text, ok := s.button(ctx, "bot.app.approved_note"); ok {
			note = text
		}
	}
	card, ok := s.render(ctx, "bot.app.card", map[string]any{
		"Status":        s.applicationStatus(ctx, app.Status),
		"Name":          applicationName(app),
		"Username":      app.ApplicantUsername,
		"UserID":        app.UserTGID,
		"ApplicationID": app.ID,
		"Date":          applicationDate(app.SubmittedAt),
		"Message":       app.Message,
		"Note":          note,
	})
	if !ok {
		return false
	}
	rows, ok := s.applicationCardButtons(ctx, app)
	if !ok {
		return false
	}
	if _, err := s.tg.SendMessage(ctx, chatID, card.Text, telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: rows}}); err != nil {
		s.failTelegram(ctx, "send_application_card", err)
		return false
	}
	return true
}

func (s *Service) applicationCardButtons(ctx context.Context, app store.Application) ([][]telegram.Button, bool) {
	var rows [][]telegram.Button
	if app.Status == "pending" {
		approve, ok := s.button(ctx, "bot.btn.approve")
		if !ok {
			return nil, false
		}
		reject, ok := s.button(ctx, "bot.btn.reject")
		if !ok {
			return nil, false
		}
		rows = append(rows, []telegram.Button{
			{Text: approve, Data: fmt.Sprintf("app:approve:%d", app.ID)},
			{Text: reject, Data: fmt.Sprintf("app:reject:%d", app.ID)},
		})
	}
	back, ok := s.button(ctx, "bot.btn.back")
	if !ok {
		return nil, false
	}
	kind := "active"
	if app.Status == "rejected" || app.Status == "closed" {
		kind = "history"
	}
	rows = append(rows, []telegram.Button{{Text: back, Data: fmt.Sprintf("app:list:%s:0", kind)}})
	return rows, true
}

// handleApplicationCallback обслуживает навигацию по заявкам.
func (s *Service) handleApplicationCallback(ctx context.Context, user models.User, data string) error {
	switch {
	case data == "app:menu":
		s.applicationsMenu(ctx, user.ID)
	case strings.HasPrefix(data, "app:list:"):
		rest := strings.TrimPrefix(data, "app:list:")
		parts := strings.Split(rest, ":")
		if len(parts) != 2 {
			return nil
		}
		kind := parts[0]
		if kind != "active" && kind != "history" {
			return nil
		}
		offset, err := strconv.Atoi(parts[1])
		if err != nil {
			return nil
		}
		s.applicationList(ctx, user.ID, kind, offset)
	case strings.HasPrefix(data, "app:open:"):
		id, ok := callbackID(data, "app:open:")
		if !ok {
			return nil
		}
		s.openApplication(ctx, user.ID, id)
	case strings.HasPrefix(data, "app:approve:"):
		id, ok := callbackID(data, "app:approve:")
		if !ok {
			return nil
		}
		return s.approveApplication(ctx, user, id)
	case strings.HasPrefix(data, "app:reject:"):
		id, ok := callbackID(data, "app:reject:")
		if !ok {
			return nil
		}
		return s.startRejection(ctx, user, id)
	default:
		s.applicationsMenu(ctx, user.ID)
	}
	return nil
}

func applicationName(app store.Application) string {
	name := strings.TrimSpace(app.ApplicantName)
	if name != "" {
		return name
	}
	if app.ApplicantUsername != "" {
		return "@" + app.ApplicantUsername
	}
	return fmt.Sprintf("%d", app.UserTGID)
}
