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
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var exists int64
	if err := getSelect(ctx, tx, &exists, squirrel.Select("COUNT(*)").
		From("club_user").
		Where(squirrel.Eq{"tg_id": user.TGID})); err != nil {
		return err
	}
	changes := map[string]any{
		"username":   user.Username,
		"first_name": user.FirstName,
		"last_name":  user.LastName,
		"seen_at":    user.SeenAt,
	}
	if exists > 0 {
		if err := updateRowBy(ctx, tx, "club_user", "tg_id", user.TGID, changes); err != nil {
			return err
		}
		return tx.Commit()
	}
	changes["tg_id"] = user.TGID
	if _, err := insertRow(ctx, tx, "club_user", changes); err != nil {
		return err
	}
	return tx.Commit()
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
