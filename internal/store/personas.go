package store

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"

	"misk-club-bot/internal/persona"
)

// Ошибки персон и каталога вещей.
var (
	// ErrPersonaInvalidName — имя пустое, длиннее 32 символов или с управляющими символами.
	ErrPersonaInvalidName = errors.New("store: persona name is invalid")
	// ErrPersonaUnknownBase — основы нет в каталоге встроенных персон.
	ErrPersonaUnknownBase = errors.New("store: persona base is unknown")
	// ErrItemSlotChanged — слот существующей вещи менять нельзя.
	ErrItemSlotChanged = errors.New("store: item slot cannot change")
)

// UserPersona — персона владельца с надетой вещью в каждом слоте.
type UserPersona struct {
	ID        int64
	OwnerTGID int64
	Base      string
	Name      string
	Items     map[string]string
}

// Item — вещь каталога для пользовательских персон.
type Item struct {
	Slug  string
	Slot  string
	Title string
}

type userPersonaRow struct {
	ID        int64  `db:"id"`
	OwnerTGID int64  `db:"owner_tg_id"`
	Base      string `db:"base"`
	Name      string `db:"name"`
	CreatedAt int64  `db:"created_at"`
}

type personaItemRow struct {
	Slot string `db:"slot"`
	Item string `db:"item"`
}

func normalizePersonaName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if !utf8.ValidString(name) {
		return "", ErrPersonaInvalidName
	}
	length := utf8.RuneCountInString(name)
	if length < 1 || length > 32 {
		return "", ErrPersonaInvalidName
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", ErrPersonaInvalidName
		}
	}
	return name, nil
}

// SaveUserPersona создаёт или обновляет единственную персону владельца.
func (s *Store) SaveUserPersona(ctx context.Context, personas *persona.Catalog, ownerTGID int64, base, name string, now int64) (UserPersona, error) {
	cleanName, err := normalizePersonaName(name)
	if err != nil {
		return UserPersona{}, err
	}
	if _, ok := personas.Get(base); !ok {
		return UserPersona{}, ErrPersonaUnknownBase
	}
	var out UserPersona
	err = s.inTx(ctx, func(tx *sqlx.Tx) error {
		var existing userPersonaRow
		findErr := getSelect(ctx, tx, &existing, squirrel.Select("id", "owner_tg_id", "base", "name", "created_at").
			From("persona").
			Where(squirrel.Eq{"owner_tg_id": ownerTGID}))
		switch {
		case findErr == nil:
			if err := updateRow(ctx, tx, "persona", existing.ID, map[string]any{
				"base":       base,
				"name":       cleanName,
				"updated_at": now,
			}); err != nil {
				return err
			}
			out = UserPersona{
				ID:        existing.ID,
				OwnerTGID: ownerTGID,
				Base:      base,
				Name:      cleanName,
			}
		case ErrNoRows(findErr):
			id, err := insertRow(ctx, tx, "persona", map[string]any{
				"owner_tg_id": ownerTGID,
				"base":        base,
				"name":        cleanName,
				"created_at":  now,
				"updated_at":  now,
			})
			if err != nil {
				return err
			}
			out = UserPersona{
				ID:        id,
				OwnerTGID: ownerTGID,
				Base:      base,
				Name:      cleanName,
			}
		default:
			return findErr
		}
		items, err := loadPersonaItems(ctx, tx, out.ID)
		if err != nil {
			return err
		}
		out.Items = items
		return nil
	})
	if err != nil {
		return UserPersona{}, err
	}
	return out, nil
}

// UserPersona возвращает персону владельца; если её нет, ErrNoRows(err) истинно.
func (s *Store) UserPersona(ctx context.Context, ownerTGID int64) (UserPersona, error) {
	var row userPersonaRow
	err := getSelect(ctx, s.db, &row, squirrel.Select("id", "owner_tg_id", "base", "name", "created_at").
		From("persona").
		Where(squirrel.Eq{"owner_tg_id": ownerTGID}))
	if err != nil {
		return UserPersona{}, err
	}
	items, err := loadPersonaItems(ctx, s.db, row.ID)
	if err != nil {
		return UserPersona{}, err
	}
	return UserPersona{
		ID:        row.ID,
		OwnerTGID: row.OwnerTGID,
		Base:      row.Base,
		Name:      row.Name,
		Items:     items,
	}, nil
}

func loadPersonaItems(ctx context.Context, db queryer, personaID int64) (map[string]string, error) {
	var rows []personaItemRow
	if err := selectSelect(ctx, db, &rows, squirrel.Select("slot", "item").
		From("persona_item").
		Where(squirrel.Eq{"persona_id": personaID})); err != nil {
		return nil, err
	}
	items := make(map[string]string, len(rows))
	for _, row := range rows {
		items[row.Slot] = row.Item
	}
	return items, nil
}

// SaveItem добавляет вещь в каталог или обновляет её название.
func (s *Store) SaveItem(ctx context.Context, item Item) error {
	return s.inTx(ctx, func(tx *sqlx.Tx) error {
		var existing struct {
			Slot string `db:"slot"`
		}
		err := getSelect(ctx, tx, &existing, squirrel.Select("slot").
			From("item").
			Where(squirrel.Eq{"slug": item.Slug}))
		switch {
		case err == nil:
			if existing.Slot != item.Slot {
				return ErrItemSlotChanged
			}
			return updateRowBy(ctx, tx, "item", "slug", item.Slug, map[string]any{
				"title": item.Title,
			})
		case ErrNoRows(err):
			_, err := insertRow(ctx, tx, "item", map[string]any{
				"slug":  item.Slug,
				"slot":  item.Slot,
				"title": item.Title,
			})
			return err
		default:
			return err
		}
	})
}

// EquipItem надевает вещь на персону владельца, заменяя вещь того же слота.
func (s *Store) EquipItem(ctx context.Context, ownerTGID int64, item string, now int64) error {
	return s.inTx(ctx, func(tx *sqlx.Tx) error {
		var personaID int64
		if err := getSelect(ctx, tx, &personaID, squirrel.Select("id").
			From("persona").
			Where(squirrel.Eq{"owner_tg_id": ownerTGID})); err != nil {
			return err
		}
		var slot string
		if err := getSelect(ctx, tx, &slot, squirrel.Select("slot").
			From("item").
			Where(squirrel.Eq{"slug": item})); err != nil {
			return err
		}
		if _, err := execSQL(ctx, tx, squirrel.Insert("persona_item").
			Columns("persona_id", "slot", "item").
			Values(personaID, slot, item).
			Suffix("ON CONFLICT (persona_id, slot) DO UPDATE SET item = excluded.item")); err != nil {
			return err
		}
		return updateRow(ctx, tx, "persona", personaID, map[string]any{
			"updated_at": now,
		})
	})
}

// UnequipItem снимает вещь слота; повторный вызов не ошибка.
func (s *Store) UnequipItem(ctx context.Context, ownerTGID int64, slot string, now int64) error {
	return s.inTx(ctx, func(tx *sqlx.Tx) error {
		var personaID int64
		if err := getSelect(ctx, tx, &personaID, squirrel.Select("id").
			From("persona").
			Where(squirrel.Eq{"owner_tg_id": ownerTGID})); err != nil {
			return err
		}
		if _, err := execSQL(ctx, tx, squirrel.Delete("persona_item").
			Where(squirrel.Eq{"persona_id": personaID, "slot": slot})); err != nil {
			return err
		}
		return updateRow(ctx, tx, "persona", personaID, map[string]any{
			"updated_at": now,
		})
	})
}
