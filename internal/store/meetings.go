package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
	_ "golang.org/x/image/webp"
)

const visibleCondition = `(EXISTS (SELECT 1 FROM channel_publication p WHERE p.meeting_id = m.id AND p.state = 'active') OR m.source = 'manual')`

// CreateMeeting сохраняет встречу, темы, афишу и запись журнала одной транзакцией.
func (s *Store) CreateMeeting(ctx context.Context, m Meeting, topics []string, poster PosterAsset, audit AuditEntry) (Meeting, error) {
	err := s.inTx(ctx, func(tx *sqlx.Tx) error {
		now := time.Now().Unix()
		if m.CreatedAt == 0 {
			m.CreatedAt = now
		}
		if m.UpdatedAt == 0 {
			m.UpdatedAt = now
		}
		id, err := insertRow(ctx, tx, "meeting", map[string]any{
			"slug":             m.Slug,
			"starts_at":        m.StartsAt,
			"local_date":       m.LocalDate,
			"local_time":       m.LocalTime,
			"tz":               m.TZ,
			"place":            m.Place,
			"title":            m.Title,
			"description":      m.Description,
			"status":           m.Status,
			"source":           m.Source,
			"created_at":       m.CreatedAt,
			"updated_at":       m.UpdatedAt,
			"origin_update_id": nullInt64(m.OriginUpdateID),
		})
		if err != nil {
			return err
		}
		m.ID = id

		for i, text := range topics {
			if _, err := insertRow(ctx, tx, "meeting_topic", map[string]any{
				"meeting_id": m.ID,
				"position":   i + 1,
				"text":       text,
			}); err != nil {
				return err
			}
		}

		poster.MeetingID = m.ID
		poster.Role = PosterRoleTelegram
		if poster.CreatedAt == 0 {
			poster.CreatedAt = now
		}
		poster.IsCurrent = 1
		posterID, err := insertRow(ctx, tx, "poster_asset", posterRow(poster))
		if err != nil {
			return err
		}
		poster.ID = posterID

		audit.EntityType = "meeting"
		audit.EntityID = m.ID
		return addAudit(ctx, tx, audit)
	})
	if err != nil {
		return Meeting{}, err
	}
	return m, nil
}

// UpdateMeeting изменяет поля встречи и пишет журнал в той же транзакции.
func (s *Store) UpdateMeeting(ctx context.Context, id int64, changes map[string]any, audit AuditEntry) error {
	return s.inTx(ctx, func(tx *sqlx.Tx) error {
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
		return addAudit(ctx, tx, audit)
	})
}

// Meeting возвращает встречу по идентификатору.
func (s *Store) Meeting(ctx context.Context, id int64) (Meeting, error) {
	var m Meeting
	err := getSelect(ctx, s.db, &m, squirrel.Select(meetingColumns...).
		From("meeting").
		Where(squirrel.Eq{"id": id}))
	return m, err
}

// MeetingBySlug возвращает встречу по адресу страницы.
func (s *Store) MeetingBySlug(ctx context.Context, slug string) (Meeting, error) {
	var m Meeting
	err := getSelect(ctx, s.db, &m, squirrel.Select(meetingColumns...).
		From("meeting").
		Where(squirrel.Eq{"slug": slug}))
	return m, err
}

// MeetingByOriginUpdate возвращает встречу, созданную этим обновлением Telegram.
func (s *Store) MeetingByOriginUpdate(ctx context.Context, updateID int64) (Meeting, error) {
	var m Meeting
	err := getSelect(ctx, s.db, &m, squirrel.Select(meetingColumns...).
		From("meeting").
		Where(squirrel.Eq{"origin_update_id": updateID}))
	return m, err
}

// VisibleMeetingBySlug возвращает видимую встречу по адресу страницы.
func (s *Store) VisibleMeetingBySlug(ctx context.Context, slug string) (Meeting, error) {
	var m Meeting
	err := getSelect(ctx, s.db, &m, squirrel.Select(meetingColumnsPrefixed...).
		From("meeting m").
		Where(squirrel.Eq{"m.slug": slug}).
		Where(visibleCondition))
	return m, err
}

// NextScheduledMeeting возвращает ближайшую предстоящую видимую встречу.
func (s *Store) NextScheduledMeeting(ctx context.Context, now int64) (Meeting, error) {
	var m Meeting
	err := getSelect(ctx, s.db, &m, squirrel.Select(meetingColumnsPrefixed...).
		From("meeting m").
		Where(squirrel.Eq{"m.status": "scheduled"}).
		Where(squirrel.Gt{"m.starts_at": now}).
		Where(visibleCondition).
		OrderBy("m.starts_at ASC").
		Limit(1))
	return m, err
}

// UpcomingMeetings возвращает все предстоящие видимые встречи по возрастанию времени.
func (s *Store) UpcomingMeetings(ctx context.Context, now int64) ([]Meeting, error) {
	var list []Meeting
	err := selectSelect(ctx, s.db, &list, squirrel.Select(meetingColumnsPrefixed...).
		From("meeting m").
		Where(squirrel.Eq{"m.status": "scheduled"}).
		Where(squirrel.Gt{"m.starts_at": now}).
		Where(visibleCondition).
		OrderBy("m.starts_at ASC"))
	return list, err
}

// UpcomingScheduled возвращает все предстоящие встречи, включая встречи без публикации.
func (s *Store) UpcomingScheduled(ctx context.Context, now int64) ([]Meeting, error) {
	var list []Meeting
	err := selectSelect(ctx, s.db, &list, squirrel.Select(meetingColumns...).
		From("meeting").
		Where(squirrel.Eq{"status": "scheduled"}).
		Where(squirrel.Gt{"starts_at": now}).
		OrderBy("starts_at ASC"))
	return list, err
}

// VisibleMeetings возвращает все видимые встречи от новых к старым.
func (s *Store) VisibleMeetings(ctx context.Context) ([]Meeting, error) {
	var list []Meeting
	err := selectSelect(ctx, s.db, &list, squirrel.Select(meetingColumnsPrefixed...).
		From("meeting m").
		Where(visibleCondition).
		OrderBy("m.starts_at DESC"))
	return list, err
}

// Topics возвращает активные темы встречи по порядку.
func (s *Store) Topics(ctx context.Context, meetingID int64) ([]MeetingTopic, error) {
	var list []MeetingTopic
	err := selectSelect(ctx, s.db, &list, squirrel.Select(topicColumns...).
		From("meeting_topic").
		Where(squirrel.Eq{"meeting_id": meetingID}).
		Where("deleted_at IS NULL").
		OrderBy("position"))
	return list, err
}

// AddTopic добавляет тему встречи и пишет журнал.
func (s *Store) AddTopic(ctx context.Context, meetingID int64, text string, audit AuditEntry) (MeetingTopic, error) {
	var topic MeetingTopic
	err := s.inTx(ctx, func(tx *sqlx.Tx) error {
		var max sql.NullInt64
		if err := getSelect(ctx, tx, &max, squirrel.Select("MAX(position)").
			From("meeting_topic").
			Where(squirrel.Eq{"meeting_id": meetingID})); err != nil {
			return err
		}
		topic = MeetingTopic{MeetingID: meetingID, Position: max.Int64 + 1, Text: text}
		id, err := insertRow(ctx, tx, "meeting_topic", map[string]any{
			"meeting_id": meetingID,
			"position":   topic.Position,
			"text":       text,
		})
		if err != nil {
			return err
		}
		topic.ID = id
		audit.EntityType = "topic"
		audit.EntityID = id
		audit.Details = mergeDetails(audit.Details, map[string]any{"meeting_id": meetingID})
		return addAudit(ctx, tx, audit)
	})
	if err != nil {
		return MeetingTopic{}, err
	}
	return topic, nil
}

// DeleteTopic помечает тему удалённой и пишет журнал.
func (s *Store) DeleteTopic(ctx context.Context, topicID int64, audit AuditEntry) error {
	return s.inTx(ctx, func(tx *sqlx.Tx) error {
		var topic MeetingTopic
		if err := getSelect(ctx, tx, &topic, squirrel.Select(topicColumns...).
			From("meeting_topic").
			Where(squirrel.Eq{"id": topicID})); err != nil {
			return err
		}
		if err := updateRow(ctx, tx, "meeting_topic", topicID, map[string]any{"deleted_at": time.Now().Unix()}); err != nil {
			return err
		}
		audit.EntityType = "topic"
		audit.EntityID = topicID
		audit.Details = mergeDetails(audit.Details, map[string]any{"meeting_id": topic.MeetingID})
		return addAudit(ctx, tx, audit)
	})
}

// BothPoster возвращает текущую общую афишу старого формата (роль both).
func (s *Store) BothPoster(ctx context.Context, meetingID int64) (PosterAsset, error) {
	var p PosterAsset
	err := getSelect(ctx, s.db, &p, squirrel.Select(posterColumns...).
		From("poster_asset").
		Where(squirrel.Eq{"meeting_id": meetingID, "role": PosterRoleBoth, "is_current": 1}))
	if err != nil {
		return PosterAsset{}, err
	}
	fillPosterSize(&p)
	return p, nil
}

// SitePoster возвращает текущую афишу для сайта: роль site, иначе both.
func (s *Store) SitePoster(ctx context.Context, meetingID int64) (PosterAsset, error) {
	return s.posterByRole(ctx, meetingID, PosterRoleSite, posterColumns)
}

// TelegramPoster возвращает текущую афишу для Telegram: роль telegram, иначе both.
func (s *Store) TelegramPoster(ctx context.Context, meetingID int64) (PosterAsset, error) {
	return s.posterByRole(ctx, meetingID, PosterRoleTelegram, posterColumns)
}

// SitePosterMeta — как SitePoster, но без содержимого картинки: для страниц,
// которым нужны только идентификатор, роль и размеры.
func (s *Store) SitePosterMeta(ctx context.Context, meetingID int64) (PosterAsset, error) {
	return s.posterMetaByRole(ctx, meetingID, PosterRoleSite)
}

// TelegramPosterMeta — как TelegramPoster, но без содержимого картинки.
func (s *Store) TelegramPosterMeta(ctx context.Context, meetingID int64) (PosterAsset, error) {
	return s.posterMetaByRole(ctx, meetingID, PosterRoleTelegram)
}

func (s *Store) posterMetaByRole(ctx context.Context, meetingID int64, role string) (PosterAsset, error) {
	p, err := s.posterByRole(ctx, meetingID, role, posterMetaColumns)
	p.Data = nil
	return p, err
}

func (s *Store) posterByRole(ctx context.Context, meetingID int64, role string, columns []string) (PosterAsset, error) {
	var p PosterAsset
	err := getSelect(ctx, s.db, &p, squirrel.Select(columns...).
		From("poster_asset").
		Where(squirrel.Eq{"meeting_id": meetingID, "role": role, "is_current": 1}))
	if err != nil && ErrNoRows(err) && role != PosterRoleBoth {
		err = getSelect(ctx, s.db, &p, squirrel.Select(columns...).
			From("poster_asset").
			Where(squirrel.Eq{"meeting_id": meetingID, "role": PosterRoleBoth, "is_current": 1}))
	}
	if err != nil {
		return PosterAsset{}, err
	}
	fillPosterSize(&p)
	return p, nil
}

// SetPosterFileID сохраняет идентификатор файла Telegram для афиши.
func (s *Store) SetPosterFileID(ctx context.Context, id int64, fileID string) error {
	return updateRow(ctx, s.db, "poster_asset", id, map[string]any{"tg_file_id": fileID})
}

// Poster возвращает афишу по идентификатору.
func (s *Store) Poster(ctx context.Context, id int64) (PosterAsset, error) {
	var p PosterAsset
	err := getSelect(ctx, s.db, &p, squirrel.Select(posterColumns...).
		From("poster_asset").
		Where(squirrel.Eq{"id": id}))
	if err != nil {
		return PosterAsset{}, err
	}
	fillPosterSize(&p)
	return p, nil
}

// VisiblePoster возвращает афишу только видимой встречи.
func (s *Store) VisiblePoster(ctx context.Context, id int64) (PosterAsset, error) {
	var p PosterAsset
	err := getSelect(ctx, s.db, &p, squirrel.Select(posterColumnsPrefixed...).
		From("poster_asset p").
		Join("meeting m ON m.id = p.meeting_id").
		Where(squirrel.Eq{"p.id": id}).
		Where(visibleCondition))
	if err != nil {
		return PosterAsset{}, err
	}
	fillPosterSize(&p)
	return p, nil
}

// ReplacePoster сохраняет новую текущую афишу роли и пишет журнал.
func (s *Store) ReplacePoster(ctx context.Context, meetingID int64, poster PosterAsset, audit AuditEntry) (PosterAsset, error) {
	if poster.Role == "" {
		poster.Role = PosterRoleBoth
	}
	err := s.inTx(ctx, func(tx *sqlx.Tx) error {
		var currentID int64
		err := getSelect(ctx, tx, &currentID, squirrel.Select("id").
			From("poster_asset").
			Where(squirrel.Eq{"meeting_id": meetingID, "role": poster.Role, "is_current": 1}))
		if err != nil && !ErrNoRows(err) {
			return err
		}
		if currentID != 0 {
			if err := updateRow(ctx, tx, "poster_asset", currentID, map[string]any{"is_current": 0}); err != nil {
				return err
			}
		}

		poster.MeetingID = meetingID
		poster.IsCurrent = 1
		poster.CreatedAt = time.Now().Unix()
		id, err := insertRow(ctx, tx, "poster_asset", posterRow(poster))
		if err != nil {
			return err
		}
		poster.ID = id
		fillPosterSize(&poster)
		audit.EntityType = "poster"
		audit.EntityID = id
		audit.Details = mergeDetails(audit.Details, map[string]any{"meeting_id": meetingID})
		return addAudit(ctx, tx, audit)
	})
	if err != nil {
		return PosterAsset{}, err
	}
	return poster, nil
}

// RemoveCurrentPoster снимает is_current у текущей афиши указанной роли.
func (s *Store) RemoveCurrentPoster(ctx context.Context, meetingID int64, role string, audit AuditEntry) error {
	return s.inTx(ctx, func(tx *sqlx.Tx) error {
		var currentID int64
		err := getSelect(ctx, tx, &currentID, squirrel.Select("id").
			From("poster_asset").
			Where(squirrel.Eq{"meeting_id": meetingID, "role": role, "is_current": 1}))
		if err != nil {
			if ErrNoRows(err) {
				return nil
			}
			return err
		}
		if err := updateRow(ctx, tx, "poster_asset", currentID, map[string]any{"is_current": 0}); err != nil {
			return err
		}
		audit.EntityType = "poster"
		audit.EntityID = currentID
		audit.Details = mergeDetails(audit.Details, map[string]any{"meeting_id": meetingID, "role": role})
		return addAudit(ctx, tx, audit)
	})
}

// PruneAutoPosters удаляет неактуальные автоматически собранные афиши встречи,
// на которые не ссылается публикация.
func (s *Store) PruneAutoPosters(ctx context.Context, meetingID int64) (int64, error) {
	res, err := execSQL(ctx, s.db, squirrel.Delete("poster_asset").
		Where(squirrel.Eq{"meeting_id": meetingID, "is_current": 0}).
		Where("render_key <> ''").
		Where("NOT EXISTS (SELECT 1 FROM channel_publication p WHERE p.poster_id = poster_asset.id)"))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func posterRow(poster PosterAsset) map[string]any {
	if poster.Width == 0 || poster.Height == 0 {
		if width, height, ok := decodePosterSize(poster.Data); ok {
			poster.Width, poster.Height = width, height
		}
	}
	return map[string]any{
		"meeting_id": poster.MeetingID,
		"role":       poster.Role,
		"source":     poster.Source,
		"mime_type":  poster.MimeType,
		"data":       poster.Data,
		"width":      poster.Width,
		"height":     poster.Height,
		"render_key": poster.RenderKey,
		"tg_file_id": poster.TGFileID,
		"is_current": poster.IsCurrent,
		"created_at": poster.CreatedAt,
	}
}

func fillPosterSize(poster *PosterAsset) {
	if poster.Width != 0 && poster.Height != 0 {
		return
	}
	if width, height, ok := decodePosterSize(poster.Data); ok {
		poster.Width, poster.Height = width, height
	}
}

func decodePosterSize(data []byte) (int64, int64, bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, false
	}
	return int64(cfg.Width), int64(cfg.Height), true
}

// Publication возвращает публикацию встречи.
func (s *Store) Publication(ctx context.Context, meetingID int64) (ChannelPublication, error) {
	var p ChannelPublication
	err := getSelect(ctx, s.db, &p, squirrel.Select(publicationColumns...).
		From("channel_publication").
		Where(squirrel.Eq{"meeting_id": meetingID}))
	return p, err
}

// SavePublication сохраняет или обновляет публикацию встречи.
func (s *Store) SavePublication(ctx context.Context, p ChannelPublication, audit AuditEntry) (ChannelPublication, error) {
	err := s.inTx(ctx, func(tx *sqlx.Tx) error {
		now := time.Now().Unix()
		if p.PublishedAt == 0 {
			p.PublishedAt = now
		}
		p.UpdatedAt = now
		p.DeletedAt = sql.NullInt64{}

		var existingID int64
		err := getSelect(ctx, tx, &existingID, squirrel.Select("id").
			From("channel_publication").
			Where(squirrel.Eq{"meeting_id": p.MeetingID}))
		if err != nil && !ErrNoRows(err) {
			return err
		}
		if existingID != 0 {
			p.ID = existingID
			if err := updateRow(ctx, tx, "channel_publication", existingID, publicationChanges(p)); err != nil {
				return err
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
				return err
			}
			p.ID = id
		}

		audit.EntityType = "publication"
		audit.EntityID = p.ID
		audit.Details = mergeDetails(audit.Details, map[string]any{"meeting_id": p.MeetingID})
		return addAudit(ctx, tx, audit)
	})
	if err != nil {
		return ChannelPublication{}, err
	}
	return p, nil
}

// UpdatePublication изменяет поля публикации; пустой audit.Action не пишет журнал.
func (s *Store) UpdatePublication(ctx context.Context, id int64, changes map[string]any, audit AuditEntry) error {
	return s.inTx(ctx, func(tx *sqlx.Tx) error {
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
		return nil
	})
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

func nullInt64(v sql.NullInt64) any {
	if v.Valid {
		return v.Int64
	}
	return nil
}
