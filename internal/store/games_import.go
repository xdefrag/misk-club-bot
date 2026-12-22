package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"

	"misk-club-bot/internal/persona"
)

// Значения по умолчанию для содержания игры.
const (
	DefaultGameTypeMS = 35
	DefaultGameHoldMS = 3000
)

type gameImportFile struct {
	Game    string            `json:"game"`
	Beacons []string          `json:"beacons"`
	Levels  []gameImportLevel `json:"levels"`
}

type gameImportLevel struct {
	Slug     string            `json:"slug"`
	Title    string            `json:"title"`
	Position int64             `json:"position"`
	TypeMS   *int64            `json:"type_ms"`
	HoldMS   *int64            `json:"hold_ms"`
	Cast     map[string]string `json:"cast"`
	Lines    []gameImportLine  `json:"lines"`
}

type gameImportLine struct {
	Speaker string `json:"speaker"`
	Text    string `json:"text"`
	Answer  string `json:"answer"`
	Label   string `json:"label"`
	HoldMS  *int64 `json:"hold_ms"`
}

// GameContent — проверенное содержание для импорта.
type GameContent struct {
	Game   string
	Levels []GameLevelContent
}

// GameLevelContent — проверенный уровень.
type GameLevelContent struct {
	Slug     string
	Title    string
	Position int64
	TypeMS   int64
	HoldMS   int64
	Cast     map[string]string
	Lines    []GameLineContent
}

// GameLineContent — проверенная реплика с границами маячка.
type GameLineContent struct {
	Position    int64
	Role        string
	Text        string
	HoldMS      *int64
	AnswerStart int64
	AnswerEnd   int64
	Label       string
}

// ParseGameContent разбирает и проверяет файл содержания игры.
// Ошибки называют только уровень и номер реплики, без текста и ответа.
func ParseGameContent(data []byte, personas *persona.Catalog) (GameContent, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var file gameImportFile
	if err := decoder.Decode(&file); err != nil {
		return GameContent{}, fmt.Errorf("decode game content: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return GameContent{}, fmt.Errorf("decode game content: trailing data")
	}
	game := strings.TrimSpace(file.Game)
	if game == "" {
		return GameContent{}, fmt.Errorf("game is required")
	}
	if len(file.Levels) == 0 {
		return GameContent{}, fmt.Errorf("game content has no levels")
	}

	beacons := make(map[string]bool, len(file.Beacons))
	for _, beacon := range file.Beacons {
		normalized := lowerLetters(beacon)
		if normalized != "" {
			beacons[normalized] = true
		}
	}

	content := GameContent{Game: game, Levels: make([]GameLevelContent, 0, len(file.Levels))}
	seenSlugs := make(map[string]bool, len(file.Levels))
	for levelIndex, rawLevel := range file.Levels {
		slug := strings.TrimSpace(rawLevel.Slug)
		if slug == "" {
			return GameContent{}, fmt.Errorf("level %d: slug is required", levelIndex+1)
		}
		if seenSlugs[slug] {
			return GameContent{}, fmt.Errorf("level %d: duplicate slug %q", levelIndex+1, slug)
		}
		seenSlugs[slug] = true
		title := strings.TrimSpace(rawLevel.Title)
		if title == "" {
			return GameContent{}, fmt.Errorf("level %q: title is required", slug)
		}
		typeMS, err := positiveOr(DefaultGameTypeMS, rawLevel.TypeMS)
		if err != nil {
			return GameContent{}, fmt.Errorf("level %q: type_ms must be positive", slug)
		}
		holdMS, err := positiveOr(DefaultGameHoldMS, rawLevel.HoldMS)
		if err != nil {
			return GameContent{}, fmt.Errorf("level %q: hold_ms must be positive", slug)
		}
		if len(rawLevel.Lines) == 0 || len(rawLevel.Lines) > 8 {
			return GameContent{}, fmt.Errorf("level %q: lines count must be between 1 and 8", slug)
		}
		cast, err := parseCast(slug, rawLevel.Cast, personas)
		if err != nil {
			return GameContent{}, err
		}

		level := GameLevelContent{
			Slug:     slug,
			Title:    title,
			Position: rawLevel.Position,
			TypeMS:   typeMS,
			HoldMS:   holdMS,
			Cast:     cast,
			Lines:    make([]GameLineContent, 0, len(rawLevel.Lines)),
		}
		for lineIndex, rawLine := range rawLevel.Lines {
			lineNo := lineIndex + 1
			role := ""
			switch strings.TrimSpace(rawLine.Speaker) {
			case "left", "burroughs":
				role = "left"
			case "right", "mission":
				role = "right"
			default:
				return GameContent{}, fmt.Errorf("level %q: line %d: unknown speaker", slug, lineNo)
			}
			var lineHold *int64
			if rawLine.HoldMS != nil {
				if *rawLine.HoldMS <= 0 {
					return GameContent{}, fmt.Errorf("level %q: line %d: hold_ms must be positive", slug, lineNo)
				}
				value := *rawLine.HoldMS
				lineHold = &value
			}
			text := rawLine.Text
			if text == "" {
				return GameContent{}, fmt.Errorf("level %q: line %d: text is required", slug, lineNo)
			}
			start, end, err := findBeaconBounds(text, rawLine.Answer)
			if err != nil {
				return GameContent{}, fmt.Errorf("level %q: line %d: %w", slug, lineNo, err)
			}
			if !crossesWordBoundary(text, start, end) {
				return GameContent{}, fmt.Errorf("level %q: line %d: answer does not cross a word boundary", slug, lineNo)
			}
			if err := checkOtherBeacons(text, rawLine.Answer, beacons); err != nil {
				return GameContent{}, fmt.Errorf("level %q: line %d: %w", slug, lineNo, err)
			}
			level.Lines = append(level.Lines, GameLineContent{
				Position:    int64(lineNo),
				Role:        role,
				Text:        text,
				HoldMS:      lineHold,
				AnswerStart: int64(start),
				AnswerEnd:   int64(end),
				Label:       strings.TrimSpace(rawLine.Label),
			})
		}
		content.Levels = append(content.Levels, level)
	}
	return content, nil
}

// parseCast проверяет роли и подставляет персонажей по умолчанию.
func parseCast(level string, raw map[string]string, personas *persona.Catalog) (map[string]string, error) {
	defaults := map[string]string{"left": "burroughs", "right": "mission"}
	for role := range raw {
		if role != "left" && role != "right" {
			return nil, fmt.Errorf("level %q: cast: unknown role %q", level, role)
		}
	}
	cast := make(map[string]string, 2)
	for _, role := range []string{"left", "right"} {
		slug := defaults[role]
		if value, ok := raw[role]; ok {
			slug = strings.TrimSpace(value)
		}
		p, ok := personas.Get(slug)
		if !ok {
			return nil, fmt.Errorf("level %q: cast role %q: unknown persona %q", level, role, slug)
		}
		if err := p.CheckActor(); err != nil {
			return nil, fmt.Errorf("level %q: cast role %q: %w", level, role, err)
		}
		cast[role] = slug
	}
	return cast, nil
}

func positiveOr(fallback int64, value *int64) (int64, error) {
	if value == nil {
		return fallback, nil
	}
	if *value <= 0 {
		return 0, fmt.Errorf("not positive")
	}
	return *value, nil
}

func lowerLetters(value string) string {
	var b strings.Builder
	for _, r := range value {
		if unicode.IsLetter(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// findBeaconBounds ищет answer среди букв реплики в нижнем регистре и
// переводит найденный отрезок обратно в номера символов исходного текста.
func findBeaconBounds(text, answer string) (int, int, error) {
	runes := []rune(text)
	letters := make([]rune, 0, len(runes))
	origins := make([]int, 0, len(runes))
	for index, r := range runes {
		if unicode.IsLetter(r) {
			letters = append(letters, unicode.ToLower(r))
			origins = append(origins, index)
		}
	}
	needle := []rune(lowerLetters(answer))
	if len(needle) == 0 {
		return 0, 0, fmt.Errorf("answer is not found")
	}
	first := -1
	count := 0
	for start := 0; start+len(needle) <= len(letters); start++ {
		match := true
		for offset := range needle {
			if letters[start+offset] != needle[offset] {
				match = false
				break
			}
		}
		if match {
			if first == -1 {
				first = start
			}
			count++
		}
	}
	switch count {
	case 0:
		return 0, 0, fmt.Errorf("answer is not found")
	case 1:
	default:
		return 0, 0, fmt.Errorf("answer occurs more than once")
	}
	start := origins[first]
	end := origins[first+len(needle)-1] + 1
	return start, end, nil
}

func crossesWordBoundary(text string, start, end int) bool {
	runes := []rune(text)
	for _, r := range runes[start:end] {
		if !unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

// checkOtherBeacons ищет остальные маячки среди букв реплики, то есть и на
// стыках слов: игрок не должен найти слово, за которое не дают очков.
func checkOtherBeacons(text, answer string, beacons map[string]bool) error {
	current := lowerLetters(answer)
	letters := lowerLetters(text)
	for beacon := range beacons {
		if beacon != current && strings.Contains(letters, beacon) {
			return fmt.Errorf("line contains another beacon word")
		}
	}
	return nil
}

// ImportGameContent одной транзакцией обновляет уровни по (game, slug) и
// заменяет реплики. История попыток и нажатий остаётся нетронутой.
func (s *Store) ImportGameContent(ctx context.Context, content GameContent) (created, updated int, err error) {
	err = s.inTx(ctx, func(tx *sqlx.Tx) error {
		for _, level := range content.Levels {
			var existing GameLevel
			findErr := getSelect(ctx, tx, &existing, squirrel.Select(gameLevelColumns...).
				From("game_level").
				Where(squirrel.Eq{"game": content.Game, "slug": level.Slug}))
			var levelID int64
			switch {
			case findErr == nil:
				levelID = existing.ID
				if err := updateRow(ctx, tx, "game_level", levelID, map[string]any{
					"title":    level.Title,
					"position": level.Position,
					"type_ms":  level.TypeMS,
					"hold_ms":  level.HoldMS,
				}); err != nil {
					return err
				}
				if _, err := execSQL(ctx, tx, squirrel.Delete("game_line").Where(squirrel.Eq{"level_id": levelID})); err != nil {
					return err
				}
				if _, err := execSQL(ctx, tx, squirrel.Delete("game_cast").Where(squirrel.Eq{"level_id": levelID})); err != nil {
					return err
				}
				updated++
			case ErrNoRows(findErr):
				id, err := insertRow(ctx, tx, "game_level", map[string]any{
					"game":     content.Game,
					"slug":     level.Slug,
					"title":    level.Title,
					"position": level.Position,
					"type_ms":  level.TypeMS,
					"hold_ms":  level.HoldMS,
				})
				if err != nil {
					return err
				}
				levelID = id
				created++
			default:
				return findErr
			}
			cast := map[string]string{"left": "burroughs", "right": "mission"}
			for role, value := range level.Cast {
				if role == "left" || role == "right" {
					cast[role] = value
				}
			}
			for _, role := range []string{"left", "right"} {
				if _, err := insertRow(ctx, tx, "game_cast", map[string]any{
					"level_id": levelID,
					"role":     role,
					"persona":  cast[role],
				}); err != nil {
					return err
				}
			}
			for _, line := range level.Lines {
				var hold any
				if line.HoldMS != nil {
					hold = *line.HoldMS
				}
				if _, err := insertRow(ctx, tx, "game_line", map[string]any{
					"level_id":     levelID,
					"position":     line.Position,
					"role":         line.Role,
					"text":         line.Text,
					"hold_ms":      hold,
					"answer_start": line.AnswerStart,
					"answer_end":   line.AnswerEnd,
					"label":        line.Label,
				}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	return created, updated, nil
}
