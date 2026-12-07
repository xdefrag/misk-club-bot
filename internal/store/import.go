package store

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
)

// ImportArchiveMeeting создаёт или обновляет архивную встречу.
// Возвращает true, если встреча создана, и false, если обновлена.
func (s *Store) ImportArchiveMeeting(ctx context.Context, m Meeting, topics []string, poster *PosterAsset) (bool, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().Unix()
	m.Source = "manual"
	if m.Status == "" {
		m.Status = "scheduled"
	}

	var existing Meeting
	err = getSelect(ctx, tx, &existing, squirrel.Select(meetingColumns...).
		From("meeting").
		Where(squirrel.Eq{"slug": m.Slug}))
	created := false
	switch {
	case err == nil:
		if existing.Source != "manual" {
			return false, fmt.Errorf("meeting %q already exists with source %q", m.Slug, existing.Source)
		}
		m.ID = existing.ID
		m.CreatedAt = existing.CreatedAt
		m.UpdatedAt = now
		if err := updateRow(ctx, tx, "meeting", m.ID, map[string]any{
			"starts_at":   m.StartsAt,
			"local_date":  m.LocalDate,
			"local_time":  m.LocalTime,
			"tz":          m.TZ,
			"place":       m.Place,
			"title":       m.Title,
			"description": m.Description,
			"status":      m.Status,
			"updated_at":  m.UpdatedAt,
		}); err != nil {
			return false, err
		}
	case ErrNoRows(err):
		created = true
		m.CreatedAt = now
		m.UpdatedAt = now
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
			"origin_update_id": nil,
		})
		if err != nil {
			return false, err
		}
		m.ID = id
	default:
		return false, err
	}

	if err := replaceArchiveTopics(ctx, tx, m.ID, topics, now); err != nil {
		return false, err
	}
	if poster != nil {
		if err := replaceArchivePoster(ctx, tx, m.ID, poster, now); err != nil {
			return false, err
		}
	}

	action := "archive.updated"
	if created {
		action = "archive.imported"
	}
	if err := addAudit(ctx, tx, AuditEntry{
		Action:     action,
		EntityType: "meeting",
		EntityID:   m.ID,
		ActorType:  "system",
		ActorName:  "archive",
		Details:    `{"source":"archive"}`,
	}); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return created, nil
}

func replaceArchiveTopics(ctx context.Context, tx *sqlx.Tx, meetingID int64, topics []string, now int64) error {
	var current []MeetingTopic
	if err := selectSelect(ctx, tx, &current, squirrel.Select(topicColumns...).
		From("meeting_topic").
		Where(squirrel.Eq{"meeting_id": meetingID}).
		Where("deleted_at IS NULL").
		OrderBy("position")); err != nil {
		return err
	}
	currentTexts := make([]string, 0, len(current))
	for _, topic := range current {
		currentTexts = append(currentTexts, topic.Text)
	}
	if slices.Equal(currentTexts, topics) {
		return nil
	}
	for _, topic := range current {
		if err := updateRow(ctx, tx, "meeting_topic", topic.ID, map[string]any{"deleted_at": now}); err != nil {
			return err
		}
	}
	for i, text := range topics {
		if _, err := insertRow(ctx, tx, "meeting_topic", map[string]any{
			"meeting_id": meetingID,
			"position":   i + 1,
			"text":       text,
		}); err != nil {
			return err
		}
	}
	return nil
}

func replaceArchivePoster(ctx context.Context, tx *sqlx.Tx, meetingID int64, poster *PosterAsset, now int64) error {
	var current PosterAsset
	err := getSelect(ctx, tx, &current, squirrel.Select(posterColumns...).
		From("poster_asset").
		Where(squirrel.Eq{"meeting_id": meetingID, "is_current": 1}))
	if err != nil && !ErrNoRows(err) {
		return err
	}
	if err == nil && bytes.Equal(current.Data, poster.Data) {
		return nil
	}
	if current.ID != 0 {
		if err := updateRow(ctx, tx, "poster_asset", current.ID, map[string]any{"is_current": 0}); err != nil {
			return err
		}
	}
	poster.MeetingID = meetingID
	poster.Source = "uploaded"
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
		return err
	}
	poster.ID = id
	return nil
}
