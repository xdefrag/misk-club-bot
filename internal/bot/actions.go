package bot

import (
	"context"
	"database/sql"
	"fmt"
	"html"
	"strings"

	"github.com/go-telegram/bot/models"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/poster"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

func (s *Service) createMeeting(ctx context.Context, user models.User, raw string) error {
	who := actorFromUser(user)
	originUpdateID, hasOrigin := updateIDFromContext(ctx)

	if hasOrigin {
		existing, err := s.store.MeetingByOriginUpdate(ctx, originUpdateID)
		if err == nil {
			s.finishAction(ctx, user.ID, existing.ID)
			return nil
		}
		if !store.ErrNoRows(err) {
			s.failDB(ctx, "meeting_by_origin_update", err)
			s.sendCommonError(ctx, user.ID)
			return err
		}
	}

	defaultTime, err := s.setting(ctx, "meeting.default_time", "19:00")
	if err != nil {
		s.sendCommonError(ctx, user.ID)
		return err
	}
	start, err := parseMeetingTime(raw, defaultTime, s.now())
	if err != nil {
		s.sendInputKey(ctx, user.ID, "bot.meeting.invalid_datetime", nil)
		return nil
	}
	loc := texts.Location()
	image, err := poster.Generate(start)
	if err != nil {
		s.failDB(ctx, "poster_generate", err)
		s.sendCommonError(ctx, user.ID)
		return nil
	}
	slug, err := s.uniqueSlug(ctx, s.now())
	if err != nil {
		s.failDB(ctx, "unique_slug", err)
		s.sendCommonError(ctx, user.ID)
		return nil
	}
	m := store.Meeting{
		Slug:      slug,
		StartsAt:  start.Unix(),
		LocalDate: start.Format("2006-01-02"),
		LocalTime: start.Format("15:04"),
		TZ:        loc.String(),
		Place:     "",
		Status:    "scheduled",
		Source:    "created",
	}
	if hasOrigin {
		m.OriginUpdateID = sql.NullInt64{Int64: originUpdateID, Valid: true}
	}
	caption, err := s.renderAnnouncement(ctx, m, nil, "")
	if err != nil {
		s.sendCommonError(ctx, user.ID)
		return err
	}
	if !captionFits(caption.Text) {
		s.sendInputKey(ctx, user.ID, "bot.meeting.too_long", nil)
		return nil
	}

	details := map[string]any{
		"slug":      slug,
		"starts_at": start.Unix(),
	}
	if hasOrigin {
		details["origin_update_id"] = originUpdateID
	}
	created, err := s.store.CreateMeeting(ctx, m, nil, store.PosterAsset{
		Source:   "placeholder",
		MimeType: "image/png",
		Data:     image,
	}, auditEntry(who, "meeting.created", "meeting", 0, details))
	if err != nil {
		if hasOrigin {
			if existing, findErr := s.store.MeetingByOriginUpdate(ctx, originUpdateID); findErr == nil {
				s.finishAction(ctx, user.ID, existing.ID)
				return nil
			}
		}
		s.failDB(ctx, "create_meeting", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	logx.From(ctx).Info("meeting.created", "meeting_id", created.ID, "slug", created.Slug, "admin_id", who.ID)

	posterAsset, err := s.store.CurrentPoster(ctx, created.ID)
	if err != nil {
		s.failDB(ctx, "current_poster", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}

	s.publishNew(ctx, created, posterAsset, caption, who, "announcement.published")

	if _, _, err := s.scheduleRSVPForMeeting(ctx, created, who); err != nil {
		s.notifyFailure(ctx, "rsvp.schedule_round", err, 0, "scheduler_error", "meeting_id", created.ID)
	}

	s.finishAction(ctx, user.ID, created.ID)
	return nil
}

// publishNew отправляет анонс в канал и сохраняет публикацию.
func (s *Service) publishNew(ctx context.Context, m store.Meeting, p store.PosterAsset, caption texts.Rendered, who actor, auditAction string) bool {
	if s.clubChannelID == 0 {
		return false
	}
	sent, err := s.sendPhoto(ctx, p, caption.Text)
	if err != nil {
		s.failTelegram(ctx, "send_announcement", err)
		s.sendCommonError(ctx, who.ID)
		return false
	}
	if sent.FileID != "" {
		if err := s.store.SetPosterFileID(ctx, p.ID, sent.FileID); err != nil {
			s.failDB(ctx, "set_poster_file_id", err)
		}
	}
	if _, err := s.store.SavePublication(ctx, store.ChannelPublication{
		MeetingID:         m.ID,
		TGChatID:          s.clubChannelID,
		TGMessageID:       sent.ID,
		State:             "active",
		TemplateKey:       caption.TemplateKey,
		TemplateVersionID: caption.TemplateVersionID,
		Caption:           caption.Text,
		PosterID:          p.ID,
	}, auditEntry(who, auditAction, "publication", 0, mergeTemplate(map[string]any{"meeting_id": m.ID}, caption))); err != nil {
		s.failDB(ctx, "save_publication", err)
		s.sendCommonError(ctx, who.ID)
		return false
	}
	logx.From(ctx).Info(auditAction, "meeting_id", m.ID, "message_id", sent.ID)
	return true
}

// sendPhoto отправляет афишу, а если сохранённый Telegram file_id не подходит
// текущему боту, загружает изображение заново.
func (s *Service) sendPhoto(ctx context.Context, p store.PosterAsset, caption string) (telegram.SentMessage, error) {
	photo := telegram.Photo{
		Data:     p.Data,
		Filename: filenameFor(p),
		FileID:   p.TGFileID,
	}
	sent, err := s.tg.SendPhoto(ctx, s.clubChannelID, photo, caption)
	if err != nil && p.TGFileID != "" && telegram.IsInvalidFileID(err) {
		photo.FileID = ""
		sent, err = s.tg.SendPhoto(ctx, s.clubChannelID, photo, caption)
	}
	return sent, err
}

func (s *Service) changeDatetime(ctx context.Context, user models.User, meetingID int64, raw string) error {
	who := actorFromUser(user)
	m, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "meeting", err)
		return err
	}
	if !s.ensureEditable(ctx, user.ID, m) {
		return nil
	}
	defaultTime, err := s.setting(ctx, "meeting.default_time", "19:00")
	if err != nil {
		s.sendCommonError(ctx, user.ID)
		return err
	}
	start, err := parseMeetingTime(raw, defaultTime, s.now())
	if err != nil {
		s.sendInputKey(ctx, user.ID, "bot.meeting.invalid_datetime", nil)
		return nil
	}
	loc := texts.Location()
	updated := m
	updated.StartsAt = start.Unix()
	updated.LocalDate = start.Format("2006-01-02")
	updated.LocalTime = start.Format("15:04")
	updated.TZ = loc.String()
	topics, err := s.store.Topics(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "topics", err)
		return err
	}
	caption, err := s.renderAnnouncement(ctx, updated, topicTexts(topics), updated.Place)
	if err != nil {
		s.sendCommonError(ctx, user.ID)
		return err
	}
	if !captionFits(caption.Text) {
		s.sendInputKey(ctx, user.ID, "bot.meeting.too_long", nil)
		return nil
	}
	if err := s.store.UpdateMeeting(ctx, meetingID, map[string]any{
		"starts_at":  updated.StartsAt,
		"local_date": updated.LocalDate,
		"local_time": updated.LocalTime,
		"tz":         updated.TZ,
	}, auditEntry(who, "meeting.datetime_changed", "meeting", meetingID, mergeTemplate(map[string]any{
		"old_starts_at": m.StartsAt,
		"new_starts_at": updated.StartsAt,
	}, caption))); err != nil {
		s.failDB(ctx, "update_datetime", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	logx.From(ctx).Info("meeting.datetime_changed",
		"meeting_id", meetingID, "old_starts_at", m.StartsAt, "new_starts_at", updated.StartsAt)

	if err := s.recalcRSVPForMeeting(ctx, updated, who, "rescheduled"); err != nil {
		s.notifyFailure(ctx, "rsvp.reschedule_round", err, 1, "round_not_rescheduled", "meeting_id", meetingID)
	}

	s.syncPublication(ctx, updated, who, "")

	s.finishAction(ctx, user.ID, meetingID)
	return nil
}

func (s *Service) addTopic(ctx context.Context, user models.User, meetingID int64, text string) error {
	who := actorFromUser(user)
	m, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "meeting", err)
		return err
	}
	if !s.ensureEditable(ctx, user.ID, m) {
		return nil
	}
	topics, err := s.store.Topics(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "topics", err)
		return err
	}
	for _, topic := range topics {
		if topic.Text == text {
			s.finishAction(ctx, user.ID, meetingID)
			return nil
		}
	}
	names := append(topicTexts(topics), text)
	caption, err := s.renderAnnouncement(ctx, m, names, m.Place)
	if err != nil {
		s.sendCommonError(ctx, user.ID)
		return err
	}
	if !captionFits(caption.Text) {
		s.sendInputKey(ctx, user.ID, "bot.meeting.too_long", nil)
		return nil
	}
	topic, err := s.store.AddTopic(ctx, meetingID, text, auditEntry(who, "meeting.topic_added", "topic", 0, mergeTemplate(map[string]any{"meeting_id": meetingID}, caption)))
	if err != nil {
		s.failDB(ctx, "add_topic", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	logx.From(ctx).Info("meeting.topic_added", "meeting_id", meetingID, "topic_id", topic.ID)
	s.syncPublication(ctx, m, who, "")
	s.finishAction(ctx, user.ID, meetingID)
	return nil
}

func (s *Service) deleteTopic(ctx context.Context, user models.User, meetingID, topicID int64) error {
	who := actorFromUser(user)
	m, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "meeting", err)
		return err
	}
	if !s.ensureEditable(ctx, user.ID, m) {
		return nil
	}
	topics, err := s.store.Topics(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "topics", err)
		return err
	}
	names := make([]string, 0, len(topics))
	for _, topic := range topics {
		if topic.ID != topicID {
			names = append(names, topic.Text)
		}
	}
	caption, err := s.renderAnnouncement(ctx, m, names, m.Place)
	if err != nil {
		s.sendCommonError(ctx, user.ID)
		return err
	}
	if !captionFits(caption.Text) {
		s.sendInputKey(ctx, user.ID, "bot.meeting.too_long", nil)
		return nil
	}
	if err := s.store.DeleteTopic(ctx, topicID, auditEntry(who, "meeting.topic_removed", "topic", topicID, mergeTemplate(map[string]any{"meeting_id": meetingID}, caption))); err != nil {
		s.failDB(ctx, "delete_topic", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	logx.From(ctx).Info("meeting.topic_removed", "meeting_id", meetingID, "topic_id", topicID)
	s.syncPublication(ctx, m, who, "")
	s.finishAction(ctx, user.ID, meetingID)
	return nil
}

func (s *Service) changePlace(ctx context.Context, user models.User, meetingID int64, place string) error {
	who := actorFromUser(user)
	m, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "meeting", err)
		return err
	}
	if !s.ensureEditable(ctx, user.ID, m) {
		return nil
	}
	topics, err := s.store.Topics(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "topics", err)
		return err
	}
	updated := m
	updated.Place = place
	caption, err := s.renderAnnouncement(ctx, updated, topicTexts(topics), place)
	if err != nil {
		s.sendCommonError(ctx, user.ID)
		return err
	}
	if !captionFits(caption.Text) {
		s.sendInputKey(ctx, user.ID, "bot.meeting.too_long", nil)
		return nil
	}
	if err := s.store.UpdateMeeting(ctx, meetingID, map[string]any{"place": place}, auditEntry(who, "meeting.place_changed", "meeting", meetingID, mergeTemplate(nil, caption))); err != nil {
		s.failDB(ctx, "update_place", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	logx.From(ctx).Info("meeting.place_changed", "meeting_id", meetingID)
	s.syncPublication(ctx, updated, who, "")
	s.finishAction(ctx, user.ID, meetingID)
	return nil
}

func (s *Service) updateTitle(ctx context.Context, user models.User, meetingID int64, raw string) error {
	title := strings.TrimSpace(raw)
	if title == "" {
		s.sendInputKey(ctx, user.ID, "bot.meeting.title_required", nil)
		return nil
	}
	who := actorFromUser(user)
	m, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "meeting", err)
		return err
	}
	if !s.ensureEditable(ctx, user.ID, m) {
		return nil
	}
	topics, err := s.store.Topics(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "topics", err)
		return err
	}
	updated := m
	updated.Title = title
	caption, err := s.renderAnnouncement(ctx, updated, topicTexts(topics), updated.Place)
	if err != nil {
		s.sendCommonError(ctx, user.ID)
		return err
	}
	if !captionFits(caption.Text) {
		s.sendInputKey(ctx, user.ID, "bot.meeting.too_long", nil)
		return nil
	}
	if err := s.store.UpdateMeeting(ctx, meetingID, map[string]any{"title": title}, auditEntry(who, "meeting.title_changed", "meeting", meetingID, mergeTemplate(nil, caption))); err != nil {
		s.failDB(ctx, "update_title", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	logx.From(ctx).Info("meeting.title_changed", "meeting_id", meetingID)
	s.syncPublication(ctx, updated, who, "")
	s.finishAction(ctx, user.ID, meetingID)
	return nil
}

func (s *Service) updateDescription(ctx context.Context, user models.User, meetingID int64, raw string) error {
	description := strings.TrimSpace(raw)
	who := actorFromUser(user)
	m, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "meeting", err)
		return err
	}
	if !s.ensureEditable(ctx, user.ID, m) {
		return nil
	}
	topics, err := s.store.Topics(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "topics", err)
		return err
	}
	updated := m
	updated.Description = description
	caption, err := s.renderAnnouncement(ctx, updated, topicTexts(topics), updated.Place)
	if err != nil {
		s.sendCommonError(ctx, user.ID)
		return err
	}
	if !captionFits(caption.Text) {
		s.sendInputKey(ctx, user.ID, "bot.meeting.too_long", nil)
		return nil
	}
	if err := s.store.UpdateMeeting(ctx, meetingID, map[string]any{"description": description}, auditEntry(who, "meeting.description_changed", "meeting", meetingID, mergeTemplate(nil, caption))); err != nil {
		s.failDB(ctx, "update_description", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	logx.From(ctx).Info("meeting.description_changed", "meeting_id", meetingID)
	s.syncPublication(ctx, updated, who, "")
	s.finishAction(ctx, user.ID, meetingID)
	return nil
}

func (s *Service) replacePoster(ctx context.Context, user models.User, meetingID int64, msg *models.Message) error {
	who := actorFromUser(user)
	m, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "meeting", err)
		return err
	}
	if !s.ensureEditable(ctx, user.ID, m) {
		return nil
	}
	if len(msg.Photo) == 0 {
		s.sendKey(ctx, user.ID, "bot.meeting.ask_poster", nil, telegram.Markup{})
		return nil
	}
	var largest models.PhotoSize
	for _, size := range msg.Photo {
		if size.Width*size.Height > largest.Width*largest.Height {
			largest = size
		}
	}
	current, err := s.store.CurrentPoster(ctx, meetingID)
	if err != nil && !store.ErrNoRows(err) {
		s.failDB(ctx, "current_poster", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	if current.TGFileID != "" && current.TGFileID == largest.FileID {
		s.finishAction(ctx, user.ID, meetingID)
		return nil
	}
	data, err := s.tg.DownloadFile(ctx, largest.FileID)
	if err != nil {
		s.failTelegram(ctx, "download_poster", err)
		s.sendCommonError(ctx, user.ID)
		return nil
	}
	asset, err := s.store.ReplacePoster(ctx, meetingID, store.PosterAsset{
		Source:   "uploaded",
		MimeType: "image/jpeg",
		Data:     data,
		TGFileID: largest.FileID,
	}, auditEntry(who, "meeting.poster_replaced", "poster", 0, map[string]any{"meeting_id": meetingID}))
	if err != nil {
		s.failDB(ctx, "replace_poster", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	logx.From(ctx).Info("meeting.poster_replaced", "meeting_id", meetingID, "poster_id", asset.ID)

	s.syncPublication(ctx, m, who, "")
	s.finishAction(ctx, user.ID, meetingID)
	return nil
}

func (s *Service) cancelMeeting(ctx context.Context, user models.User, meetingID int64) error {
	who := actorFromUser(user)
	m, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "meeting", err)
		return err
	}
	caption, err := s.cancelledCaption(ctx, m)
	if err != nil {
		s.sendCommonError(ctx, user.ID)
		return err
	}
	if m.Status != "cancelled" {
		if err := s.store.UpdateMeeting(ctx, meetingID, map[string]any{"status": "cancelled"}, auditEntry(who, "meeting.cancelled", "meeting", meetingID, mergeTemplate(nil, caption))); err != nil {
			s.failDB(ctx, "cancel_meeting", err)
			s.sendCommonError(ctx, user.ID)
			return err
		}
		logx.From(ctx).Info("meeting.cancelled", "meeting_id", meetingID)
		m.Status = "cancelled"
	}

	if err := s.stopRSVPForMeeting(ctx, meetingID, "cancelled", who); err != nil {
		s.notifyFailure(ctx, "rsvp.cancel_round", err, 1, "round_not_stopped", "meeting_id", meetingID)
	}

	publication, err := s.store.Publication(ctx, meetingID)
	if err != nil {
		if !store.ErrNoRows(err) {
			s.failDB(ctx, "publication", err)
			s.sendCommonError(ctx, user.ID)
			return err
		}
	} else if publication.State == "active" {
		if err := s.tg.EditMessageCaption(ctx, publication.TGChatID, publication.TGMessageID, caption.Text); err != nil {
			if !telegram.IsMessageNotModified(err) {
				s.failTelegram(ctx, "edit_cancelled_caption", err)
				s.sendCommonError(ctx, user.ID)
				_ = s.resetDialog(ctx, user.ID)
				s.meetingMenu(ctx, user.ID, meetingID)
				return nil
			}
		}
		if err := s.store.UpdatePublication(ctx, publication.ID, map[string]any{
			"caption":             caption.Text,
			"template_key":        caption.TemplateKey,
			"template_version_id": caption.TemplateVersionID,
		}, store.AuditEntry{}); err != nil {
			s.failDB(ctx, "update_publication", err)
			s.sendCommonError(ctx, user.ID)
			return err
		}
	}

	s.sendKey(ctx, user.ID, "bot.meeting.cancelled", nil, telegram.Markup{})
	s.finishAction(ctx, user.ID, meetingID)
	return nil
}

func (s *Service) deleteAnnouncement(ctx context.Context, user models.User, meetingID int64) error {
	who := actorFromUser(user)
	publication, err := s.store.Publication(ctx, meetingID)
	if err != nil {
		if store.ErrNoRows(err) {
			_ = s.openMeeting(ctx, user.ID, meetingID)
			return nil
		}
		s.failDB(ctx, "publication", err)
		return err
	}
	if publication.State != "active" {
		_ = s.openMeeting(ctx, user.ID, meetingID)
		return nil
	}
	if err := s.tg.DeleteMessage(ctx, publication.TGChatID, publication.TGMessageID); err != nil && !telegram.IsMessageGone(err) {
		s.failTelegram(ctx, "delete_announcement", err)
		s.sendCommonError(ctx, user.ID)
		return nil
	}
	if err := s.store.UpdatePublication(ctx, publication.ID, map[string]any{
		"state":      "deleted",
		"deleted_at": s.now().Unix(),
	}, auditEntry(who, "announcement.deleted", "publication", publication.ID, map[string]any{"meeting_id": meetingID})); err != nil {
		s.failDB(ctx, "mark_publication_deleted", err)
		s.sendCommonError(ctx, user.ID)
		return err
	}
	logx.From(ctx).Info("announcement.deleted", "meeting_id", meetingID)
	s.sendKey(ctx, user.ID, "bot.meeting.announcement_deleted", nil, telegram.Markup{})
	s.finishAction(ctx, user.ID, meetingID)
	return nil
}

func (s *Service) publishAnnouncement(ctx context.Context, user models.User, meetingID int64) error {
	who := actorFromUser(user)
	publication, err := s.store.Publication(ctx, meetingID)
	if err != nil && !store.ErrNoRows(err) {
		s.failDB(ctx, "publication", err)
		return err
	}
	if err == nil && publication.State == "active" {
		_ = s.openMeeting(ctx, user.ID, meetingID)
		return nil
	}
	m, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "meeting", err)
		return err
	}
	topics, err := s.store.Topics(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "topics", err)
		return err
	}
	asset, err := s.store.CurrentPoster(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "current_poster", err)
		return err
	}
	caption, err := s.renderAnnouncement(ctx, m, topicTexts(topics), m.Place)
	if err != nil {
		s.sendCommonError(ctx, user.ID)
		return err
	}
	if !captionFits(caption.Text) {
		s.sendInputKey(ctx, user.ID, "bot.meeting.too_long", nil)
		return nil
	}
	action := "announcement.published"
	messageKey := "bot.meeting.published"
	if publication.ID != 0 {
		action = "announcement.restored"
		messageKey = "bot.meeting.announcement_restored"
	}
	if !s.publishNew(ctx, m, asset, caption, who, action) {
		s.finishAction(ctx, user.ID, meetingID)
		return nil
	}
	s.sendKey(ctx, user.ID, messageKey, nil, telegram.Markup{})
	s.finishAction(ctx, user.ID, meetingID)
	return nil
}

func (s *Service) syncAction(ctx context.Context, user models.User, meetingID int64) error {
	who := actorFromUser(user)
	m, err := s.store.Meeting(ctx, meetingID)
	if err != nil {
		s.failDB(ctx, "meeting", err)
		return err
	}
	s.syncPublication(ctx, m, who, "announcement.updated")
	s.finishAction(ctx, user.ID, meetingID)
	return nil
}

// syncPublication приводит сообщение канала к текущему состоянию встречи.
func (s *Service) syncPublication(ctx context.Context, m store.Meeting, who actor, auditAction string) {
	if s.clubChannelID == 0 {
		return
	}
	publication, err := s.store.Publication(ctx, m.ID)
	if err != nil {
		if !store.ErrNoRows(err) {
			s.failDB(ctx, "publication", err)
		}
		return
	}
	if publication.State != "active" {
		return
	}
	topics, err := s.store.Topics(ctx, m.ID)
	if err != nil {
		s.failDB(ctx, "topics", err)
		return
	}
	asset, err := s.store.CurrentPoster(ctx, m.ID)
	if err != nil {
		s.failDB(ctx, "current_poster", err)
		return
	}
	caption, err := s.renderAnnouncement(ctx, m, topicTexts(topics), m.Place)
	if err != nil {
		s.sendCommonError(ctx, who.ID)
		return
	}
	if !captionFits(caption.Text) {
		s.sendKey(ctx, who.ID, "bot.meeting.too_long", nil, telegram.Markup{})
		return
	}
	changed := false
	forceCheck := auditAction != ""
	if publication.PosterID != asset.ID {
		if err := s.tg.EditMessageMedia(ctx, publication.TGChatID, publication.TGMessageID, telegram.Photo{
			Data:     asset.Data,
			Filename: filenameFor(asset),
			FileID:   asset.TGFileID,
		}, caption.Text); err != nil && !telegram.IsMessageNotModified(err) {
			if telegram.IsMessageGone(err) || telegram.IsGuardError(err) {
				s.republishMissing(ctx, m, asset, caption, who, auditAction)
				return
			}
			s.failTelegram(ctx, "edit_message_media", err)
			return
		}
		changed = true
	} else if publication.Caption != caption.Text || forceCheck {
		// Принудительное обновление проверяет наличие сообщения в канале:
		// если его удалили, edit вернёт «message to edit not found».
		if err := s.tg.EditMessageCaption(ctx, publication.TGChatID, publication.TGMessageID, caption.Text); err != nil && !telegram.IsMessageNotModified(err) {
			if telegram.IsMessageGone(err) || telegram.IsGuardError(err) {
				s.republishMissing(ctx, m, asset, caption, who, auditAction)
				return
			}
			s.failTelegram(ctx, "edit_message_caption", err)
			return
		}
		changed = publication.Caption != caption.Text
	}
	if !changed {
		return
	}
	audit := store.AuditEntry{}
	if auditAction != "" {
		audit = auditEntry(who, auditAction, "publication", publication.ID, mergeTemplate(map[string]any{"meeting_id": m.ID}, caption))
	}
	if err := s.store.UpdatePublication(ctx, publication.ID, map[string]any{
		"caption":             caption.Text,
		"poster_id":           asset.ID,
		"template_key":        caption.TemplateKey,
		"template_version_id": caption.TemplateVersionID,
	}, audit); err != nil {
		s.failDB(ctx, "update_publication", err)
		return
	}
	logx.From(ctx).Info("announcement.updated", "meeting_id", m.ID, "message_id", publication.TGMessageID)
}

// republishMissing публикует анонс заново, если сохранённое сообщение канала
// уже удалено или недоступно в текущей среде.
func (s *Service) republishMissing(ctx context.Context, m store.Meeting, asset store.PosterAsset, caption texts.Rendered, who actor, auditAction string) {
	action := auditAction
	if action == "" {
		action = "announcement.republished"
	}
	s.publishNew(ctx, m, asset, caption, who, action)
}

func (s *Service) renderAnnouncement(ctx context.Context, m store.Meeting, topics []string, place string) (texts.Rendered, error) {
	if m.Status == "cancelled" {
		return s.cancelledCaption(ctx, m)
	}
	clubName, err := s.setting(ctx, "club.name", "Институт Мискатоник")
	if err != nil {
		return texts.Rendered{}, err
	}
	start := meetingStart(m)
	vars := dateVars(start)
	vars["DateNumeric"] = start.Format("02.01.2006")
	vars["ClubName"] = html.EscapeString(clubName)
	vars["Place"] = html.EscapeString(place)
	vars["Title"] = html.EscapeString(m.Title)
	vars["Description"] = html.EscapeString(m.Description)
	vars["Topics"] = html.EscapeString(texts.TopicsList(topics))
	out, ok := s.render(ctx, "announcement", vars)
	if !ok {
		return texts.Rendered{}, fmt.Errorf("render announcement")
	}
	return out, nil
}

func (s *Service) cancelledCaption(ctx context.Context, m store.Meeting) (texts.Rendered, error) {
	out, ok := s.render(ctx, "announcement.cancelled", map[string]any{
		"Date": texts.Date(meetingStart(m)),
	})
	if !ok {
		return texts.Rendered{}, fmt.Errorf("render cancelled announcement")
	}
	return out, nil
}
