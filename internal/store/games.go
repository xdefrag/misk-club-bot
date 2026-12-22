package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
)

// Ошибки игровых попыток.
var (
	// ErrGameRunExpired — попытка живёт дольше отведённых пяти минут.
	ErrGameRunExpired = errors.New("store: game run expired")
	// ErrGameRunFinished — попытка уже завершена.
	ErrGameRunFinished = errors.New("store: game run finished")
	// ErrGameLineTapped — по реплике уже было нажатие.
	ErrGameLineTapped = errors.New("store: game line already tapped")
	// ErrGameInvalidTap — позиция реплики или номер символа вне допустимых границ.
	ErrGameInvalidTap = errors.New("store: game tap is out of range")
)

// GameRunTTL — сколько живёт попытка от старта.
const GameRunTTL = 5 * time.Minute

// Очки за попадание: сотня сразу после появления слова, дальше равномерно
// меньше, в последний миг реплики — GamePointMin.
const (
	GamePointValue = 100
	GamePointMin   = 30
	// GamePointGraceMS — время на реакцию, за которое очки не убывают.
	GamePointGraceMS = 500
)

// gamePoints считает очки за попадание через elapsedMS от начала реплики.
func gamePoints(level GameLevel, line GameLine, elapsedMS int64) int64 {
	// Символ с номером i печатается через i*type_ms, слово видно целиком с последним.
	full := (line.AnswerEnd-1)*level.TypeMS + GamePointGraceMS
	end := int64(len([]rune(line.Text)))*level.TypeMS + line.EffectiveHoldMS(level)
	switch {
	case elapsedMS <= full:
		return GamePointValue
	case elapsedMS >= end:
		return GamePointMin
	default:
		return GamePointValue - (GamePointValue-GamePointMin)*(elapsedMS-full)/(end-full)
	}
}

// GameLevel — уровень игры.
type GameLevel struct {
	ID       int64  `db:"id"`
	Game     string `db:"game"`
	Slug     string `db:"slug"`
	Title    string `db:"title"`
	Position int64  `db:"position"`
	TypeMS   int64  `db:"type_ms"`
	HoldMS   int64  `db:"hold_ms"`
}

// GameLevelSummary — уровень для списка с числом реплик и лучшим результатом игрока.
type GameLevelSummary struct {
	Slug       string `db:"slug" json:"slug"`
	Title      string `db:"title" json:"title"`
	LinesTotal int64  `db:"lines_total" json:"lines_total"`
	BestScore  int64  `db:"best_score" json:"best_score"`
	MaxScore   int64  `db:"max_score" json:"max_score"`
	// Cast — персонажи ролей left и right.
	Cast map[string]string `json:"cast"`
	// Rank — место в таблице уровня, 0 — игрок ещё не закончил ни одной попытки.
	Rank    int `db:"rank" json:"rank"`
	Players int `db:"players" json:"players"`
}

// GameLine — реплика уровня вместе с границами спрятанного маячка.
type GameLine struct {
	LevelID     int64         `db:"level_id"`
	Position    int64         `db:"position"`
	Role        string        `db:"role"`
	Text        string        `db:"text"`
	HoldMS      sql.NullInt64 `db:"hold_ms"`
	AnswerStart int64         `db:"answer_start"`
	AnswerEnd   int64         `db:"answer_end"`
	Label       string        `db:"label"`
}

// EffectiveHoldMS возвращает время удержания реплики с учётом значения уровня.
func (l GameLine) EffectiveHoldMS(level GameLevel) int64 {
	if l.HoldMS.Valid {
		return l.HoldMS.Int64
	}
	return level.HoldMS
}

// GameRun — одна попытка пройти уровень.
type GameRun struct {
	ID         int64         `db:"id"`
	TokenHash  string        `db:"token_hash"`
	LevelID    int64         `db:"level_id"`
	UserTGID   int64         `db:"user_tg_id"`
	LinesTotal int64         `db:"lines_total"`
	StartedAt  int64         `db:"started_at"`
	FinishedAt sql.NullInt64 `db:"finished_at"`
	Score      int64         `db:"score"`
	Hits       int64         `db:"hits"`
}

// GameTap — сохранённое нажатие по реплике.
type GameTap struct {
	RunID        int64  `db:"run_id"`
	LinePosition int64  `db:"line_position"`
	CharIndex    int64  `db:"char_index"`
	ElapsedMS    int64  `db:"elapsed_ms"`
	Hit          int64  `db:"hit"`
	Points       int64  `db:"points"`
	Label        string `db:"label"`
	CreatedAt    int64  `db:"created_at"`
}

// GameTapResult — результат нажатия для клиента.
type GameTapResult struct {
	Hit    bool
	Points int64
	Start  int64
	End    int64
	Label  string
	Score  int64
}

// GameLeaderboardRow — строка турнирной таблицы.
type GameLeaderboardRow struct {
	Rank  int    `json:"rank"`
	Name  string `json:"name"`
	Score int64  `json:"score"`
	Me    bool   `json:"me"`
}

// GameLeaderboard — первые места и своя строка отдельно, если она ниже их.
type GameLeaderboard struct {
	Rows []GameLeaderboardRow `json:"rows"`
	Me   *GameLeaderboardRow  `json:"me"`
}

// GameFound — найденное слово и очки за него.
type GameFound struct {
	Position int64  `db:"line_position" json:"position"`
	Label    string `db:"label" json:"label"`
	Points   int64  `db:"points" json:"points"`
}

// GameFinishResult — итог завершённой попытки.
type GameFinishResult struct {
	Run         GameRun
	Found       []GameFound
	Leaderboard GameLeaderboard
}

var (
	gameLevelColumns = []string{"id", "game", "slug", "title", "position", "type_ms", "hold_ms"}
	gameLineColumns  = []string{"level_id", "position", "role", "text", "hold_ms", "answer_start", "answer_end", "label"}
	gameRunColumns   = []string{"id", "token_hash", "level_id", "user_tg_id", "lines_total", "started_at", "finished_at", "score", "hits"}
)

// GameLevels возвращает уровни игры по порядку с лучшим результатом игрока.
func (s *Store) GameLevels(ctx context.Context, game string, userTGID int64) ([]GameLevelSummary, error) {
	var levels []GameLevel
	if err := selectSelect(ctx, s.db, &levels, squirrel.Select(gameLevelColumns...).
		From("game_level").
		Where(squirrel.Eq{"game": game}).
		OrderBy("position", "id")); err != nil {
		return nil, err
	}
	casts, err := gameCasts(ctx, s.db, game)
	if err != nil {
		return nil, err
	}
	out := make([]GameLevelSummary, 0, len(levels))
	for _, level := range levels {
		linesTotal, err := s.gameLineCount(ctx, level.ID)
		if err != nil {
			return nil, err
		}
		standings, err := gameStandings(ctx, s.db, level.ID)
		if err != nil {
			return nil, err
		}
		cast := casts[level.ID]
		if cast == nil {
			cast = map[string]string{}
		}
		summary := GameLevelSummary{
			Slug:       level.Slug,
			Title:      level.Title,
			LinesTotal: linesTotal,
			MaxScore:   linesTotal * GamePointValue,
			Cast:       cast,
			Players:    len(standings),
		}
		for index, entry := range standings {
			if entry.UserTGID == userTGID {
				summary.BestScore = entry.Score
				summary.Rank = index + 1
				break
			}
		}
		out = append(out, summary)
	}
	return out, nil
}

func (s *Store) gameLineCount(ctx context.Context, levelID int64) (int64, error) {
	var count int64
	err := getSelect(ctx, s.db, &count, squirrel.Select("COUNT(*)").
		From("game_line").
		Where(squirrel.Eq{"level_id": levelID}))
	return count, err
}

type gameCastRow struct {
	LevelID int64  `db:"level_id"`
	Role    string `db:"role"`
	Persona string `db:"persona"`
}

// gameCasts читает составы всех уровней игры одним запросом.
func gameCasts(ctx context.Context, db queryer, game string) (map[int64]map[string]string, error) {
	var rows []gameCastRow
	err := selectSelect(ctx, db, &rows, squirrel.Select("gc.level_id", "gc.role", "gc.persona").
		From("game_cast gc").
		Join("game_level gl ON gl.id = gc.level_id").
		Where(squirrel.Eq{"gl.game": game}))
	if err != nil {
		return nil, err
	}
	out := make(map[int64]map[string]string)
	for _, row := range rows {
		cast := out[row.LevelID]
		if cast == nil {
			cast = make(map[string]string, 2)
			out[row.LevelID] = cast
		}
		cast[row.Role] = row.Persona
	}
	return out, nil
}

// GameLevelBySlug находит уровень по игре и адресу.
func (s *Store) GameLevelBySlug(ctx context.Context, game, slug string) (GameLevel, error) {
	var level GameLevel
	err := getSelect(ctx, s.db, &level, squirrel.Select(gameLevelColumns...).
		From("game_level").
		Where(squirrel.Eq{"game": game, "slug": slug}))
	return level, err
}

// GameLevelLines возвращает реплики уровня по порядку.
func (s *Store) GameLevelLines(ctx context.Context, levelID int64) ([]GameLine, error) {
	var lines []GameLine
	err := selectSelect(ctx, s.db, &lines, squirrel.Select(gameLineColumns...).
		From("game_line").
		Where(squirrel.Eq{"level_id": levelID}).
		OrderBy("position"))
	return lines, err
}

// StartGameRun создаёт попытку и возвращает её вместе с уровнем и репликами.
func (s *Store) StartGameRun(ctx context.Context, game, slug, tokenHash string, userTGID, now int64) (GameLevel, []GameLine, GameRun, error) {
	var level GameLevel
	var lines []GameLine
	run := GameRun{
		TokenHash: tokenHash,
		UserTGID:  userTGID,
		StartedAt: now,
	}
	err := s.inTx(ctx, func(tx *sqlx.Tx) error {
		if err := getSelect(ctx, tx, &level, squirrel.Select(gameLevelColumns...).
			From("game_level").
			Where(squirrel.Eq{"game": game, "slug": slug})); err != nil {
			return err
		}
		if err := selectSelect(ctx, tx, &lines, squirrel.Select(gameLineColumns...).
			From("game_line").
			Where(squirrel.Eq{"level_id": level.ID}).
			OrderBy("position")); err != nil {
			return err
		}
		if len(lines) == 0 {
			return fmt.Errorf("store: game level %q has no lines", slug)
		}
		run.LevelID = level.ID
		run.LinesTotal = int64(len(lines))
		id, err := insertRow(ctx, tx, "game_run", map[string]any{
			"token_hash":  run.TokenHash,
			"level_id":    run.LevelID,
			"user_tg_id":  run.UserTGID,
			"lines_total": run.LinesTotal,
			"started_at":  run.StartedAt,
			"finished_at": nil,
			"score":       0,
			"hits":        0,
		})
		if err != nil {
			return err
		}
		run.ID = id
		return nil
	})
	if err != nil {
		return GameLevel{}, nil, GameRun{}, err
	}
	return level, lines, run, nil
}

func gameRunByTokenHash(ctx context.Context, tx *sqlx.Tx, tokenHash string) (GameRun, error) {
	var run GameRun
	err := getSelect(ctx, tx, &run, squirrel.Select(gameRunColumns...).
		From("game_run").
		Where(squirrel.Eq{"token_hash": tokenHash}))
	return run, err
}

// GameRunUser возвращает владельца попытки по хэшу ключа.
func (s *Store) GameRunUser(ctx context.Context, tokenHash string) (int64, error) {
	var owner int64
	err := getSelect(ctx, s.db, &owner, squirrel.Select("user_tg_id").
		From("game_run").
		Where(squirrel.Eq{"token_hash": tokenHash}))
	return owner, err
}

func gameRunExpired(run GameRun, now int64) bool {
	return now > run.StartedAt+int64(GameRunTTL/time.Second)
}

// TapGameLine фиксирует одно нажатие по реплике и считает очки на сервере.
// elapsedMS — время от начала реплики по часам клиента: сервер не видит, когда
// реплика появилась на экране.
//
// TODO: защитить очки от накрутки. Клиент может прислать заниженное elapsed_ms
// и получить 100 очков за любое найденное слово. Нижнюю границу можно считать
// по часам сервера: время с начала попытки минус длительность прошлых реплик,
// с запасом на сеть.
func (s *Store) TapGameLine(ctx context.Context, tokenHash string, linePosition, charIndex, elapsedMS, now int64) (GameTapResult, error) {
	var result GameTapResult
	err := s.inTx(ctx, func(tx *sqlx.Tx) error {
		run, err := gameRunByTokenHash(ctx, tx, tokenHash)
		if err != nil {
			return err
		}
		if run.FinishedAt.Valid {
			return ErrGameRunFinished
		}
		if gameRunExpired(run, now) {
			return ErrGameRunExpired
		}
		var line GameLine
		err = getSelect(ctx, tx, &line, squirrel.Select(gameLineColumns...).
			From("game_line").
			Where(squirrel.Eq{"level_id": run.LevelID, "position": linePosition}))
		if err != nil {
			if ErrNoRows(err) {
				return ErrGameInvalidTap
			}
			return err
		}
		runeTotal := int64(len([]rune(line.Text)))
		if charIndex < 0 || charIndex >= runeTotal || elapsedMS < 0 {
			return ErrGameInvalidTap
		}
		hit := charIndex >= line.AnswerStart-1 && charIndex <= line.AnswerEnd
		points := int64(0)
		label := ""
		if hit {
			var level GameLevel
			if err := getSelect(ctx, tx, &level, squirrel.Select(gameLevelColumns...).
				From("game_level").
				Where(squirrel.Eq{"id": run.LevelID})); err != nil {
				return err
			}
			points = gamePoints(level, line, elapsedMS)
			label = line.Label
		}
		hitValue := int64(0)
		if hit {
			hitValue = 1
		}
		res, err := execSQL(ctx, tx, squirrel.Insert("game_tap").
			Options("OR IGNORE").
			SetMap(map[string]any{
				"run_id":        run.ID,
				"line_position": linePosition,
				"char_index":    charIndex,
				"elapsed_ms":    elapsedMS,
				"hit":           hitValue,
				"points":        points,
				"label":         label,
				"created_at":    now,
			}))
		if err != nil {
			return err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return ErrGameLineTapped
		}
		score := run.Score + points
		hits := run.Hits + hitValue
		if err := updateRow(ctx, tx, "game_run", run.ID, map[string]any{
			"score": score,
			"hits":  hits,
		}); err != nil {
			return err
		}
		result = GameTapResult{
			Hit:   hit,
			Score: score,
		}
		if hit {
			result.Points = points
			result.Start = line.AnswerStart
			result.End = line.AnswerEnd
			result.Label = label
		}
		return nil
	})
	if err != nil {
		return GameTapResult{}, err
	}
	return result, nil
}

// FinishGameRun завершает попытку. Повторный вызов возвращает тот же результат.
func (s *Store) FinishGameRun(ctx context.Context, tokenHash string, now int64) (GameFinishResult, error) {
	var result GameFinishResult
	err := s.inTx(ctx, func(tx *sqlx.Tx) error {
		run, err := gameRunByTokenHash(ctx, tx, tokenHash)
		if err != nil {
			return err
		}
		if !run.FinishedAt.Valid {
			if gameRunExpired(run, now) {
				return ErrGameRunExpired
			}
			if err := updateRow(ctx, tx, "game_run", run.ID, map[string]any{
				"finished_at": now,
			}); err != nil {
				return err
			}
			run.FinishedAt = sql.NullInt64{Int64: now, Valid: true}
		}
		if err := selectSelect(ctx, tx, &result.Found, squirrel.Select("line_position", "label", "points").
			From("game_tap").
			Where(squirrel.Eq{"run_id": run.ID, "hit": 1}).
			OrderBy("line_position")); err != nil {
			return err
		}
		if result.Found == nil {
			result.Found = []GameFound{}
		}
		leaderboard, err := gameLeaderboard(ctx, tx, run.LevelID, run.UserTGID, 20)
		if err != nil {
			return err
		}
		result.Run = run
		result.Leaderboard = leaderboard
		return nil
	})
	if err != nil {
		return GameFinishResult{}, err
	}
	return result, nil
}

// GameLeaderboard возвращает первые места уровня и строку игрока, если он ниже них.
func (s *Store) GameLeaderboard(ctx context.Context, levelID, userTGID int64, limit int) (GameLeaderboard, error) {
	return gameLeaderboard(ctx, s.db, levelID, userTGID, limit)
}

type gameLeaderboardRun struct {
	ID         int64  `db:"id"`
	UserTGID   int64  `db:"user_tg_id"`
	Score      int64  `db:"score"`
	FinishedAt int64  `db:"finished_at"`
	FirstName  string `db:"first_name"`
	Username   string `db:"username"`
	PlayerName string `db:"player_name"`
}

type gameLeaderboardEntry struct {
	UserTGID   int64
	Name       string
	Score      int64
	Attempts   int
	FinishedAt int64
}

type queryer interface {
	GetContext(ctx context.Context, dest any, query string, args ...any) error
	SelectContext(ctx context.Context, dest any, query string, args ...any) error
}

// gameStandings возвращает всех игроков уровня по местам.
func gameStandings(ctx context.Context, db queryer, levelID int64) ([]gameLeaderboardEntry, error) {
	var runs []gameLeaderboardRun
	err := selectSelect(ctx, db, &runs, squirrel.Select(
		"r.id",
		"r.user_tg_id",
		"r.score",
		"r.finished_at",
		"COALESCE(u.first_name, '') AS first_name",
		"COALESCE(u.username, '') AS username",
		"COALESCE(p.name, '') AS player_name",
	).From("game_run r").
		LeftJoin("club_user u ON u.tg_id = r.user_tg_id").
		LeftJoin("game_player p ON p.user_tg_id = r.user_tg_id").
		Where(squirrel.Eq{"r.level_id": levelID}).
		Where("r.finished_at IS NOT NULL").
		OrderBy("r.finished_at", "r.id"))
	if err != nil {
		return nil, err
	}

	attempts := make(map[int64]int)
	best := make(map[int64]gameLeaderboardEntry)
	order := make([]int64, 0)
	for _, run := range runs {
		attempts[run.UserTGID]++
		current, exists := best[run.UserTGID]
		if !exists {
			order = append(order, run.UserTGID)
		}
		if exists && run.Score <= current.Score {
			continue
		}
		name := run.PlayerName
		if name == "" {
			name = SuggestGameName(run.FirstName, run.Username)
		}
		best[run.UserTGID] = gameLeaderboardEntry{
			UserTGID:   run.UserTGID,
			Name:       name,
			Score:      run.Score,
			Attempts:   attempts[run.UserTGID],
			FinishedAt: run.FinishedAt,
		}
	}

	entries := make([]gameLeaderboardEntry, 0, len(order))
	for _, id := range order {
		entries = append(entries, best[id])
	}
	sort.Slice(entries, func(i, j int) bool {
		left, right := entries[i], entries[j]
		if left.Score != right.Score {
			return left.Score > right.Score
		}
		if left.Attempts != right.Attempts {
			return left.Attempts < right.Attempts
		}
		if left.FinishedAt != right.FinishedAt {
			return left.FinishedAt < right.FinishedAt
		}
		return left.UserTGID < right.UserTGID
	})
	return entries, nil
}

func gameLeaderboard(ctx context.Context, db queryer, levelID, userTGID int64, limit int) (GameLeaderboard, error) {
	if limit <= 0 {
		limit = 20
	}
	entries, err := gameStandings(ctx, db, levelID)
	if err != nil {
		return GameLeaderboard{}, err
	}
	leaderboard := GameLeaderboard{
		Rows: make([]GameLeaderboardRow, 0, min(limit, len(entries))),
	}
	for index, entry := range entries {
		rank := index + 1
		row := GameLeaderboardRow{
			Rank:  rank,
			Name:  entry.Name,
			Score: entry.Score,
			Me:    entry.UserTGID == userTGID,
		}
		if index < limit {
			leaderboard.Rows = append(leaderboard.Rows, row)
			continue
		}
		if entry.UserTGID == userTGID {
			copyRow := row
			leaderboard.Me = &copyRow
		}
	}
	// Своя строка в пределах первых мест уже помечена в Rows.
	for _, row := range leaderboard.Rows {
		if row.Me {
			leaderboard.Me = nil
			break
		}
	}
	return leaderboard, nil
}
