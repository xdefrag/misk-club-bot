package store

import (
	"context"
	"time"
)

// SaveUser сохраняет пользователя и обновляет снимок его профиля без дубликата.
func (s *Store) SaveUser(ctx context.Context, user ClubUser) error {
	if user.SeenAt == 0 {
		user.SeenAt = time.Now().Unix()
	}
	//nolint:forbidigo // club_user has a non-id key and needs an upsert.
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO club_user (tg_id, username, first_name, last_name, seen_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(tg_id) DO UPDATE SET
		     username = excluded.username,
		     first_name = excluded.first_name,
		     last_name = excluded.last_name,
		     seen_at = excluded.seen_at`,
		user.TGID, user.Username, user.FirstName, user.LastName, user.SeenAt)
	return err
}

// SaveMembershipObservation записывает наблюдение членства.
func (s *Store) SaveMembershipObservation(ctx context.Context, obs MembershipObservation) error {
	if obs.ObservedAt == 0 {
		obs.ObservedAt = time.Now().Unix()
	}
	_, err := insertRow(ctx, s.db, "membership_observation", map[string]any{
		"user_id":     obs.UserID,
		"resource":    obs.Resource,
		"state":       obs.State,
		"source":      obs.Source,
		"observed_at": obs.ObservedAt,
	})
	return err
}
