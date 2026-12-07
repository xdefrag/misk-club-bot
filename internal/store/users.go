package store

import (
	"context"
	"time"

	"github.com/Masterminds/squirrel"
)

// SaveUser сохраняет пользователя, если он ещё не известен.
func (s *Store) SaveUser(ctx context.Context, user ClubUser) error {
	var exists int64
	if err := getSelect(ctx, s.db, &exists, squirrel.Select("COUNT(*)").
		From("club_user").
		Where(squirrel.Eq{"tg_id": user.TGID})); err != nil {
		return err
	}
	if exists > 0 {
		return nil
	}
	if user.SeenAt == 0 {
		user.SeenAt = time.Now().Unix()
	}
	_, err := insertRow(ctx, s.db, "club_user", map[string]any{
		"tg_id":      user.TGID,
		"username":   user.Username,
		"first_name": user.FirstName,
		"last_name":  user.LastName,
		"seen_at":    user.SeenAt,
	})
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
