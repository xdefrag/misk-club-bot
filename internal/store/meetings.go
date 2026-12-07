package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

const meetingColsPrefixed = "m.id, m.slug, m.starts_at, m.local_date, m.local_time, m.tz, m.place, m.status, m.source, m.created_at, m.updated_at"

const visibleCondition = `(EXISTS (SELECT 1 FROM channel_publication p WHERE p.meeting_id = m.id AND p.state = 'active') OR m.source = 'manual')`

// CreateMeeting сохраняет встречу, темы, афишу и запись журнала одной транзакцией.
func (s *Store) CreateMeeting(ctx context.Context, m Meeting, topics []string, poster PosterAsset, audit AuditEntry) (Meeting, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Meeting{}, err
	}
	defer tx.Rollback()

	now := time.Now().Unix()
	if m.CreatedAt == 0 {
		m.CreatedAt = now
	}
	if m.UpdatedAt == 0 {
		m.UpdatedAt = now
	}
	id, err := insertRow(ctx, tx, "meeting", map[string]any{
		"slug":       m.Slug,
		"starts_at":  m.StartsAt,
		"local_date": m.LocalDate,
		"local_time": m.LocalTime,
		"tz":         m.TZ,
		"place":      m.Place,
		"status":     m.Status,
		"source":     m.Source,
		"created_at": m.CreatedAt,
		"updated_at": m.UpdatedAt,
	})
	if err != nil {
		return Meeting{}, err
	}
	m.ID = id

	for i, text := range topics {
		if _, err := insertRow(ctx, tx, "meeting_topic", map[string]any{
			"meeting_id": m.ID,
			"position":   i + 1,
			"text":       text,
		}); err != nil {
			return Meeting{}, err
		}
	}

	poster.MeetingID = m.ID
	if poster.CreatedAt == 0 {
		poster.CreatedAt = now
	}
	poster.IsCurrent = 1
	posterID, err := insertRow(ctx, tx, "poster_asset", map[string]any{
		"meeting_id": m.ID,
		"source":     poster.Source,
		"mime_type":  poster.MimeType,
		"data":       poster.Data,
		"tg_file_id": poster.TGFileID,
		"is_current": 1,
		"created_at": poster.CreatedAt,
	})
	if err != nil {
		return Meeting{}, err
	}
	poster.ID = posterID

	audit.EntityType = "meeting"
	audit.EntityID = m.ID
	if err := addAudit(ctx, tx, audit); err != nil {
		return Meeting{}, err
	}
	if err := tx.Commit(); err != nil {
		return Meeting{}, err
	}
	return m, nil
}

// UpdateMeeting изменяет поля встречи и пишет журнал в той же транзакции.
func (s *Store) UpdateMeeting(ctx context.Context, id int64, changes map[string]any, audit AuditEntry) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if changes == nil {
		changes = map[string]any{}
	}
	if _, ok := changes["updated_at"]; !ok {
		changes["updated_at"] = time.Now().Unix()
	}
	if err := updateRow(ctx, tx, "meeting", id, changes); err != nil {
		return err
	}
	audit.EntityType = "meeting"
	audit.EntityID = id
	if err := addAudit(ctx, tx, audit); err != nil {
		return err
	}
	return tx.Commit()
}

// Meeting возвращает встречу по идентификатору.
func (s *Store) Meeting(ctx context.Context, id int64) (Meeting, error) {
	var m Meeting
	err := s.db.GetContext(ctx, &m, "SELECT "+meetingCols+" FROM meeting WHERE id = ?", id)
	return m, err
}

// MeetingBySlug возвращает встречу по адресу страницы.
func (s *Store) MeetingBySlug(ctx context.Context, slug string) (Meeting, error) {
	var m Meeting
	err := s.db.GetContext(ctx, &m, "SELECT "+meetingCols+" FROM meeting WHERE slug = ?", slug)
	return m, err
}

// VisibleMeetingBySlug возвращает видимую встречу по адресу страницы.
func (s *Store) VisibleMeetingBySlug(ctx context.Context, slug string) (Meeting, error) {
	var m Meeting
	err := s.db.GetContext(ctx, &m,
		"SELECT "+meetingColsPrefixed+" FROM meeting m WHERE m.slug = ? AND "+visibleCondition, slug)
	return m, err
}

// NextScheduledMeeting возвращает ближайшую предстоящую видимую встречу.
func (s *Store) NextScheduledMeeting(ctx context.Context, now int64) (Meeting, error) {
	var m Meeting
	err := s.db.GetContext(ctx, &m,
		"SELECT "+meetingColsPrefixed+" FROM meeting m WHERE m.status = 'scheduled' AND m.starts_at > ? AND "+visibleCondition+" ORDER BY m.starts_at ASC LIMIT 1", now)
	return m, err
}

// UpcomingMeetings возвращает все предстоящие видимые встречи по возрастанию времени.
func (s *Store) UpcomingMeetings(ctx context.Context, now int64) ([]Meeting, error) {
	var list []Meeting
	err := s.db.SelectContext(ctx, &list,
		"SELECT "+meetingColsPrefixed+" FROM meeting m WHERE m.status = 'scheduled' AND m.starts_at > ? AND "+visibleCondition+" ORDER BY m.starts_at ASC", now)
	return list, err
}

// UpcomingScheduled возвращает все предстоящие встречи, включая встречи без публикации.
func (s *Store) UpcomingScheduled(ctx context.Context, now int64) ([]Meeting, error) {
	var list []Meeting
	err := s.db.SelectContext(ctx, &list,
		"SELECT "+meetingCols+" FROM meeting WHERE status = 'scheduled' AND starts_at > ? ORDER BY starts_at ASC", now)
	return list, err
}

// VisibleMeetings возвращает все видимые встречи от новых к старым.
func (s *Store) VisibleMeetings(ctx context.Context) ([]Meeting, error) {
	var list []Meeting
	err := s.db.SelectContext(ctx, &list,
		"SELECT "+meetingColsPrefixed+" FROM meeting m WHERE "+visibleCondition+" ORDER BY m.starts_at DESC")
	return list, err
}

// Topics возвращает активные темы встречи по порядку.
func (s *Store) Topics(ctx context.Context, meetingID int64) ([]MeetingTopic, error) {
	var list []MeetingTopic
	err := s.db.SelectContext(ctx, &list,
		"SELECT "+topicCols+" FROM meeting_topic WHERE meeting_id = ? AND deleted_at IS NULL ORDER BY position", meetingID)
	return list, err
}

// AddTopic добавляет тему встречи и пишет журнал.
func (s *Store) AddTopic(ctx context.Context, meetingID int64, text string, audit AuditEntry) (MeetingTopic, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return MeetingTopic{}, err
	}
	defer tx.Rollback()

	var max sql.NullInt64
	if err := tx.GetContext(ctx, &max, "SELECT MAX(position) FROM meeting_topic WHERE meeting_id = ?", meetingID); err != nil {
		return MeetingTopic{}, err
	}
	topic := MeetingTopic{MeetingID: meetingID, Position: max.Int64 + 1, Text: text}
	id, err := insertRow(ctx, tx, "meeting_topic", map[string]any{
		"meeting_id": meetingID,
		"position":   topic.Position,
		"text":       text,
	})
	if err != nil {
		return MeetingTopic{}, err
	}
	topic.ID = id
	audit.EntityType = "topic"
	audit.EntityID = id
	audit.Details = mergeDetails(audit.Details, map[string]any{"meeting_id": meetingID})
	if err := addAudit(ctx, tx, audit); err != nil {
		return MeetingTopic{}, err
	}
	if err := tx.Commit(); err != nil {
		return MeetingTopic{}, err
	}
	return topic, nil
}

// DeleteTopic помечает тему удалённой и пишет журнал.
func (s *Store) DeleteTopic(ctx context.Context, topicID int64, audit AuditEntry) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var topic MeetingTopic
	if err := tx.GetContext(ctx, &topic, "SELECT "+topicCols+" FROM meeting_topic WHERE id = ?", topicID); err != nil {
		return err
	}
	if err := updateRow(ctx, tx, "meeting_topic", topicID, map[string]any{"deleted_at": time.Now().Unix()}); err != nil {
		return err
	}
	audit.EntityType = "topic"
	audit.EntityID = topicID
	audit.Details = mergeDetails(audit.Details, map[string]any{"meeting_id": topic.MeetingID})
	if err := addAudit(ctx, tx, audit); err != nil {
		return err
	}
	return tx.Commit()
}

// CurrentPoster возвращает текущую афишу встречи.
func (s *Store) CurrentPoster(ctx context.Context, meetingID int64) (PosterAsset, error) {
	var p PosterAsset
	err := s.db.GetContext(ctx, &p,
		"SELECT "+posterCols+" FROM poster_asset WHERE meeting_id = ? AND is_current = 1", meetingID)
	return p, err
}

// SetPosterFileID сохраняет идентификатор файла Telegram для афиши.
func (s *Store) SetPosterFileID(ctx context.Context, id int64, fileID string) error {
	return updateRow(ctx, s.db, "poster_asset", id, map[string]any{"tg_file_id": fileID})
}

// Poster возвращает афишу по идентификатору.
func (s *Store) Poster(ctx context.Context, id int64) (PosterAsset, error) {
	var p PosterAsset
	err := s.db.GetContext(ctx, &p, "SELECT "+posterCols+" FROM poster_asset WHERE id = ?", id)
	return p, err
}

// ReplacePoster сохраняет новую текущую афишу и пишет журнал.
func (s *Store) ReplacePoster(ctx context.Context, meetingID int64, poster PosterAsset, audit AuditEntry) (PosterAsset, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return PosterAsset{}, err
	}
	defer tx.Rollback()

	var currentID int64
	err = tx.GetContext(ctx, &currentID, "SELECT id FROM poster_asset WHERE meeting_id = ? AND is_current = 1", meetingID)
	if err != nil && !ErrNoRows(err) {
		return PosterAsset{}, err
	}
	if currentID != 0 {
		if err := updateRow(ctx, tx, "poster_asset", currentID, map[string]any{"is_current": 0}); err != nil {
			return PosterAsset{}, err
		}
	}

	now := time.Now().Unix()
	poster.MeetingID = meetingID
	poster.IsCurrent = 1
	poster.CreatedAt = now
	id, err := insertRow(ctx, tx, "poster_asset", map[string]any{
		"meeting_id": meetingID,
		"source":     poster.Source,
		"mime_type":  poster.MimeType,
		"data":       poster.Data,
		"tg_file_id": poster.TGFileID,
		"is_current": 1,
		"created_at": now,
	})
	if err != nil {
		return PosterAsset{}, err
	}
	poster.ID = id
	audit.EntityType = "poster"
	audit.EntityID = id
	audit.Details = mergeDetails(audit.Details, map[string]any{"meeting_id": meetingID})
	if err := addAudit(ctx, tx, audit); err != nil {
		return PosterAsset{}, err
	}
	if err := tx.Commit(); err != nil {
		return PosterAsset{}, err
	}
	return poster, nil
}

// Publication возвращает публикацию встречи.
func (s *Store) Publication(ctx context.Context, meetingID int64) (ChannelPublication, error) {
	var p ChannelPublication
	err := s.db.GetContext(ctx, &p,
		"SELECT "+pubCols+" FROM channel_publication WHERE meeting_id = ?", meetingID)
	return p, err
}

// SavePublication сохраняет или обновляет публикацию встречи.
func (s *Store) SavePublication(ctx context.Context, p ChannelPublication, audit AuditEntry) (ChannelPublication, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return ChannelPublication{}, err
	}
	defer tx.Rollback()

	now := time.Now().Unix()
	if p.PublishedAt == 0 {
		p.PublishedAt = now
	}
	p.UpdatedAt = now
	p.DeletedAt = sql.NullInt64{}

	var existingID int64
	err = tx.GetContext(ctx, &existingID, "SELECT id FROM channel_publication WHERE meeting_id = ?", p.MeetingID)
	if err != nil && !ErrNoRows(err) {
		return ChannelPublication{}, err
	}
	if existingID != 0 {
		p.ID = existingID
		if err := updateRow(ctx, tx, "channel_publication", existingID, publicationChanges(p)); err != nil {
			return ChannelPublication{}, err
		}
	} else {
		id, err := insertRow(ctx, tx, "channel_publication", map[string]any{
			"meeting_id":          p.MeetingID,
			"tg_chat_id":          p.TGChatID,
			"tg_message_id":       p.TGMessageID,
			"state":               p.State,
			"template_key":        p.TemplateKey,
			"template_version_id": p.TemplateVersionID,
			"caption":             p.Caption,
			"poster_id":           p.PosterID,
			"published_at":        p.PublishedAt,
			"updated_at":          p.UpdatedAt,
			"deleted_at":          nil,
		})
		if err != nil {
			return ChannelPublication{}, err
		}
		p.ID = id
	}

	audit.EntityType = "publication"
	audit.EntityID = p.ID
	audit.Details = mergeDetails(audit.Details, map[string]any{"meeting_id": p.MeetingID})
	if err := addAudit(ctx, tx, audit); err != nil {
		return ChannelPublication{}, err
	}
	if err := tx.Commit(); err != nil {
		return ChannelPublication{}, err
	}
	return p, nil
}

// UpdatePublication изменяет поля публикации; пустой audit.Action не пишет журнал.
func (s *Store) UpdatePublication(ctx context.Context, id int64, changes map[string]any, audit AuditEntry) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, ok := changes["updated_at"]; !ok {
		changes["updated_at"] = time.Now().Unix()
	}
	if err := updateRow(ctx, tx, "channel_publication", id, changes); err != nil {
		return err
	}
	if audit.Action != "" {
		audit.EntityType = "publication"
		audit.EntityID = id
		if err := addAudit(ctx, tx, audit); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func publicationChanges(p ChannelPublication) map[string]any {
	changes := map[string]any{
		"tg_chat_id":          p.TGChatID,
		"tg_message_id":       p.TGMessageID,
		"state":               p.State,
		"template_key":        p.TemplateKey,
		"template_version_id": p.TemplateVersionID,
		"caption":             p.Caption,
		"poster_id":           p.PosterID,
		"published_at":        p.PublishedAt,
		"updated_at":          p.UpdatedAt,
	}
	if p.DeletedAt.Valid {
		changes["deleted_at"] = p.DeletedAt.Int64
	} else {
		changes["deleted_at"] = nil
	}
	return changes
}

func addAudit(ctx context.Context, db execer, audit AuditEntry) error {
	if audit.Action == "" {
		return nil
	}
	if audit.At == 0 {
		audit.At = time.Now().Unix()
	}
	if audit.ActorType == "" {
		audit.ActorType = "admin"
	}
	if audit.Details == "" {
		audit.Details = "{}"
	}
	_, err := insertRow(ctx, db, "audit_entry", map[string]any{
		"at":          audit.At,
		"action":      audit.Action,
		"entity_type": audit.EntityType,
		"entity_id":   audit.EntityID,
		"actor_type":  audit.ActorType,
		"actor_tg_id": audit.ActorTGID,
		"actor_name":  audit.ActorName,
		"details":     audit.Details,
	})
	return err
}

func mergeDetails(encoded string, extra map[string]any) string {
	base := map[string]any{}
	if encoded != "" {
		_ = json.Unmarshal([]byte(encoded), &base)
	}
	for k, v := range extra {
		base[k] = v
	}
	out, err := json.Marshal(base)
	if err != nil {
		return encoded
	}
	return string(out)
}
