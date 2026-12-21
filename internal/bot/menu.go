package bot

import (
	"context"
	"fmt"
	"strings"

	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

func (s *Service) mainMenu(ctx context.Context, chatID int64, who actor) bool {
	newText, ok := s.button(ctx, "bot.menu.new_meeting")
	if !ok {
		return false
	}
	nextText, ok := s.button(ctx, "bot.menu.next_meeting")
	if !ok {
		return false
	}
	applicationsText, ok := s.button(ctx, "bot.menu.applications")
	if !ok {
		return false
	}
	surveysText, ok := s.button(ctx, "bot.menu.surveys")
	if !ok {
		return false
	}
	markup := telegram.Markup{Reply: &telegram.ReplyKeyboard{Rows: [][]string{
		{newText, nextText},
		{applicationsText, surveysText},
	}}}
	return s.sendKey(ctx, chatID, "bot.start.admin", map[string]any{"Name": who.Name}, markup)
}

func (s *Service) meetingMenu(ctx context.Context, chatID, meetingID int64) bool {
	m, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		if store.ErrNoRows(err) {
			s.sendKey(ctx, chatID, "bot.meeting.not_found", nil, telegram.Markup{})
			return false
		}
		s.failDB(ctx, "meeting", err)
		s.sendCommonErrorCause(ctx, chatID, err)
		return false
	}
	topics, err := s.store.Topics(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "topics", err)
		s.sendCommonErrorCause(ctx, chatID, err)
		return false
	}
	publication, err := s.store.Publication(ctx, meetingID)
	if err != nil && !store.ErrNoRows(err) {
		s.failDB(ctx, "publication", err)
		s.sendCommonErrorCause(ctx, chatID, err)
		return false
	}
	active := publication.ID != 0 && publication.State == "active"

	start := meetingStart(m)
	vars := dateVars(start)
	vars["DateNumeric"] = start.Format("02.01.2006")
	status := ""
	if m.Status == "cancelled" {
		status = "Встреча отменена"
	}
	place := m.Place
	if place == "" {
		place = texts.DefaultPlace
	}
	topicList := texts.TopicsList(topicTexts(topics))
	if topicList == "" {
		topicList = "TBD"
	}
	publicationText := "нет"
	if active {
		publicationText = "опубликовано"
	}
	vars["Status"] = status
	vars["Place"] = place
	vars["Title"] = m.Title
	vars["Description"] = m.Description
	vars["Topics"] = topicList
	vars["Publication"] = publicationText

	card, ok := s.render(ctx, "bot.meeting.card", vars)
	if !ok {
		return false
	}

	hasRSVP := false
	if round, err := s.store.LatestRSVPRound(ctx, meetingID); err == nil {
		hasRSVP = (round.State == "open" || round.State == "closed") && s.now().Unix() >= m.StartsAt
	} else if !store.ErrNoRows(err) {
		s.failDB(ctx, "latest_rsvp_round", err)
	}

	manualTelegram := false
	if p, err := s.store.TelegramPosterMeta(ctx, meetingID); err == nil {
		manualTelegram = p.Role == store.PosterRoleTelegram && p.Source == "uploaded" && p.RenderKey == ""
	} else if !store.ErrNoRows(err) {
		s.failDB(ctx, "telegram_poster", err)
	}
	rows, ok := s.meetingButtons(ctx, meetingID, m, len(topics) > 0, active, hasRSVP, manualTelegram)
	if !ok {
		return false
	}
	if _, err := s.tg.SendMessage(ctx, chatID, card.Text, telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: rows}}); err != nil {
		s.failTelegram(ctx, "send_meeting_menu", err)
		return false
	}
	return true
}

func (s *Service) meetingButtons(ctx context.Context, meetingID int64, m store.Meeting, hasTopics, active, hasRSVP, manualTelegram bool) ([][]telegram.Button, bool) {
	add := func(key, data string, row *[]telegram.Button) bool {
		text, ok := s.button(ctx, key)
		if !ok {
			return false
		}
		*row = append(*row, telegram.Button{Text: text, Data: data})
		return true
	}
	var rows [][]telegram.Button

	var row []telegram.Button
	if !add("bot.btn.edit_datetime", fmt.Sprintf(cbMeetingDatetime+"%d", meetingID), &row) {
		return nil, false
	}
	rows = append(rows, row)

	row = nil
	if !add("bot.btn.edit_title", fmt.Sprintf(cbMeetingTitle+"%d", meetingID), &row) {
		return nil, false
	}
	if !add("bot.btn.edit_description", fmt.Sprintf(cbMeetingDescription+"%d", meetingID), &row) {
		return nil, false
	}
	rows = append(rows, row)

	row = nil
	if !add("bot.btn.add_topic", fmt.Sprintf(cbMeetingTopic+"%d", meetingID), &row) {
		return nil, false
	}
	if hasTopics {
		if !add("bot.btn.del_topic", fmt.Sprintf(cbMeetingDeleteTopics+"%d", meetingID), &row) {
			return nil, false
		}
	}
	rows = append(rows, row)

	row = nil
	if !add("bot.btn.edit_place", fmt.Sprintf(cbMeetingPlace+"%d", meetingID), &row) {
		return nil, false
	}
	rows = append(rows, row)

	row = nil
	if !add("bot.btn.replace_poster", fmt.Sprintf(cbMeetingPoster+"%d", meetingID), &row) {
		return nil, false
	}
	rows = append(rows, row)

	row = nil
	if !add("bot.btn.tg_poster", fmt.Sprintf(cbMeetingTGPoster+"%d", meetingID), &row) {
		return nil, false
	}
	rows = append(rows, row)

	if manualTelegram {
		row = nil
		if !add("bot.btn.rebuild_poster", fmt.Sprintf(cbMeetingRebuildPoster+"%d", meetingID), &row) {
			return nil, false
		}
		rows = append(rows, row)
	}

	row = nil
	if active {
		if !add("bot.btn.sync", fmt.Sprintf(cbMeetingSync+"%d", meetingID), &row) {
			return nil, false
		}
		if m.Status == "scheduled" {
			if !add("bot.btn.cancel_meeting", fmt.Sprintf(cbMeetingCancel+"%d", meetingID), &row) {
				return nil, false
			}
		}
		if !add("bot.btn.delete_announcement", fmt.Sprintf(cbMeetingDelete+"%d", meetingID), &row) {
			return nil, false
		}
	} else {
		if !add("bot.btn.publish_announcement", fmt.Sprintf(cbMeetingPublish+"%d", meetingID), &row) {
			return nil, false
		}
	}
	rows = append(rows, row)

	if hasRSVP {
		row = nil
		if !add("bot.btn.rsvp", fmt.Sprintf(cbRSVPList+"%d", meetingID), &row) {
			return nil, false
		}
		rows = append(rows, row)
	}

	row = nil
	if !add("bot.btn.back", cbMeetingBack, &row) {
		return nil, false
	}
	rows = append(rows, row)
	return rows, true
}

func (s *Service) nextMeetingList(ctx context.Context, chatID int64) bool {
	meetings, err := s.store.UpcomingScheduled(ctx, s.now().Unix())
	if err != nil {
		s.failDB(ctx, "upcoming_meetings", err)
		s.sendCommonErrorCause(ctx, chatID, err)
		return false
	}
	if len(meetings) == 0 {
		return s.sendKey(ctx, chatID, "bot.meeting.not_found", nil, telegram.Markup{})
	}
	if len(meetings) == 1 {
		return s.meetingMenu(ctx, chatID, meetings[0].ID)
	}

	heading, ok := s.render(ctx, "bot.menu.next_meeting", nil)
	if !ok {
		return false
	}
	var rows [][]telegram.Button
	for _, m := range meetings {
		start := meetingStart(m)
		label := fmt.Sprintf("%s, %s", texts.Date(start), texts.Clock(start))
		rows = append(rows, []telegram.Button{{Text: label, Data: fmt.Sprintf(cbMeetingOpen+"%d", m.ID)}})
	}
	if _, err := s.tg.SendMessage(ctx, chatID, heading.Text, telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: rows}}); err != nil {
		s.failTelegram(ctx, "send_next_meetings", err)
		return false
	}
	return true
}

func (s *Service) topicsList(ctx context.Context, chatID, meetingID int64) bool {
	topics, err := s.store.Topics(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "topics", err)
		s.sendCommonErrorCause(ctx, chatID, err)
		return false
	}
	if len(topics) == 0 {
		return s.sendKey(ctx, chatID, "bot.meeting.no_topics", nil, telegram.Markup{})
	}
	heading, ok := s.render(ctx, "bot.btn.del_topic", nil)
	if !ok {
		return false
	}
	var rows [][]telegram.Button
	for _, topic := range topics {
		label := truncate(topic.Text, 60)
		rows = append(rows, []telegram.Button{{
			Text: label,
			Data: fmt.Sprintf("%s%d:%d", cbMeetingDeleteTopic, meetingID, topic.ID),
		}})
	}
	if _, err := s.tg.SendMessage(ctx, chatID, heading.Text, telegram.Markup{Inline: &telegram.InlineKeyboard{Rows: rows}}); err != nil {
		s.failTelegram(ctx, "send_topics", err)
		return false
	}
	return true
}

func truncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return strings.TrimSpace(string(runes[:limit-1])) + "…"
}
