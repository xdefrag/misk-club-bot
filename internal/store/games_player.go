package store

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
)

// GameNameMaxLength — длина имени игрока, как в аркадных автоматах.
const GameNameMaxLength = 4

// ErrGameInvalidName — имя пустое, слишком длинное или содержит лишние символы.
var ErrGameInvalidName = errors.New("store: game name is invalid")

// NormalizeGameName приводит имя к верхнему регистру и проверяет его.
// Разрешены кириллица, латиница и цифры.
func NormalizeGameName(raw string) (string, error) {
	name := strings.ToUpper(strings.TrimSpace(raw))
	length := 0
	for _, r := range name {
		if !gameNameRune(r) {
			return "", ErrGameInvalidName
		}
		length++
	}
	if length == 0 || length > GameNameMaxLength {
		return "", ErrGameInvalidName
	}
	return name, nil
}

func gameNameRune(r rune) bool {
	return r >= 'А' && r <= 'Я' || r == 'Ё' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

// SuggestGameName собирает имя из первых подходящих символов профиля Telegram.
// Его видят в таблице, пока игрок не набрал своё.
func SuggestGameName(firstName, username string) string {
	for _, source := range []string{firstName, username} {
		var out []rune
		for _, r := range source {
			if r = unicode.ToUpper(r); gameNameRune(r) && len(out) < GameNameMaxLength {
				out = append(out, r)
			}
		}
		if len(out) > 0 {
			return string(out)
		}
	}
	return "????"
}

// SaveGameName сохраняет имя игрока и возвращает его в том виде, в каком оно записано.
func (s *Store) SaveGameName(ctx context.Context, userTGID int64, raw string, now int64) (string, error) {
	name, err := NormalizeGameName(raw)
	if err != nil {
		return "", err
	}
	err = s.inTx(ctx, func(tx *sqlx.Tx) error {
		_, err := execSQL(ctx, tx, squirrel.Insert("game_player").
			Columns("user_tg_id", "name", "updated_at").
			Values(userTGID, name, now).
			Suffix("ON CONFLICT (user_tg_id) DO UPDATE SET name = excluded.name, updated_at = excluded.updated_at"))
		return err
	})
	return name, err
}

// GamePlayerName возвращает сохранённое имя (пустое, если его ещё нет) и
// предложение для первого набора.
func (s *Store) GamePlayerName(ctx context.Context, userTGID int64) (name, suggested string, err error) {
	var row struct {
		FirstName string `db:"first_name"`
		Username  string `db:"username"`
		Name      string `db:"name"`
	}
	err = getSelect(ctx, s.db, &row, squirrel.Select(
		"COALESCE(u.first_name, '') AS first_name",
		"COALESCE(u.username, '') AS username",
		"COALESCE(p.name, '') AS name",
	).From("club_user u").
		LeftJoin("game_player p ON p.user_tg_id = u.tg_id").
		Where(squirrel.Eq{"u.tg_id": userTGID}))
	if err != nil {
		return "", "", err
	}
	return row.Name, SuggestGameName(row.FirstName, row.Username), nil
}
