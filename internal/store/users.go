package store

import (
	"context"
	"time"

	"github.com/Masterminds/squirrel"
)

// SaveUser сохраняет пользователя и обновляет снимок его профиля без дубликата.
func (s *Store) SaveUser(ctx context.Context, user ClubUser) error {
	if user.SeenAt == 0 {
		user.SeenAt = time.Now().Unix()
	}
	_, err := execSQL(ctx, s.db, squirrel.Insert("club_user").
		Columns("tg_id", "username", "first_name", "last_name", "seen_at").
		Values(user.TGID, user.Username, user.FirstName, user.LastName, user.SeenAt).
		Suffix(`ON CONFLICT(tg_id) DO UPDATE SET
			username = excluded.username,
			first_name = excluded.first_name,
			last_name = excluded.last_name,
			seen_at = excluded.seen_at`))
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
