package store_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/persona"
	"misk-club-bot/internal/store"
)

const fictionalGame = `{
  "game": "knowledge",
  "beacons": ["мар", "тпро"],
  "levels": [{
    "slug": "demo", "title": "Пример", "position": 1, "type_ms": 35, "hold_ms": 1000,
    "lines": [
      {"speaker": "burroughs", "text": "Дом арка", "answer": "мар", "label": "zigzag"},
      {"speaker": "mission", "text": "Кот проснулся", "answer": "тпро", "label": "quasar", "hold_ms": 500}
    ]
  }]
}`

func builtinPersonas(t *testing.T) *persona.Catalog {
	t.Helper()
	catalog, err := persona.Builtin()
	require.NoError(t, err)
	return catalog
}

func importFictional(t *testing.T, st *store.Store) store.GameLevel {
	t.Helper()
	ctx := context.Background()
	content, err := store.ParseGameContent([]byte(fictionalGame), builtinPersonas(t))
	require.NoError(t, err)
	created, updated, err := st.ImportGameContent(ctx, content)
	require.NoError(t, err)
	assert.Equal(t, 1, created)
	assert.Zero(t, updated)
	level, err := st.GameLevelBySlug(ctx, "knowledge", "demo")
	require.NoError(t, err)
	return level
}

func seedPlayer(t *testing.T, st *store.Store, id int64, firstName, username string) {
	t.Helper()
	require.NoError(t, st.SaveUser(context.Background(), store.ClubUser{
		TGID:      id,
		FirstName: firstName,
		Username:  username,
		SeenAt:    1,
	}))
}

func startRun(t *testing.T, st *store.Store, userID int64, token string, startedAt int64) (store.GameLevel, []store.GameLine, store.GameRun) {
	t.Helper()
	level, lines, run, err := st.StartGameRun(context.Background(), "knowledge", "demo", token, userID, startedAt)
	require.NoError(t, err)
	return level, lines, run
}

func TestParseGameContentFindsBeaconBounds(t *testing.T) {
	content, err := store.ParseGameContent([]byte(fictionalGame), builtinPersonas(t))
	require.NoError(t, err)
	require.Len(t, content.Levels, 1)
	level := content.Levels[0]
	assert.Equal(t, int64(35), level.TypeMS)
	assert.Equal(t, int64(1000), level.HoldMS)
	require.Len(t, level.Lines, 2)
	assert.Equal(t, int64(1), level.Lines[0].Position)
	assert.Equal(t, int64(2), level.Lines[0].AnswerStart)
	assert.Equal(t, int64(6), level.Lines[0].AnswerEnd)
	assert.Nil(t, level.Lines[0].HoldMS)
	assert.Equal(t, int64(2), level.Lines[1].Position)
	assert.Equal(t, int64(2), level.Lines[1].AnswerStart)
	assert.Equal(t, int64(7), level.Lines[1].AnswerEnd)
	require.NotNil(t, level.Lines[1].HoldMS)
	assert.Equal(t, int64(500), *level.Lines[1].HoldMS)
}

func TestParseGameContentDefaultsAndErrors(t *testing.T) {
	base := `{"game":"knowledge","beacons":["мар"],"levels":[{"slug":"demo","title":"Пример","position":1,"lines":[%s]}]}`
	line := `{"speaker":"burroughs","text":"Дом арка","answer":"мар","label":"zigzag"}`
	// Без type_ms/hold_ms действуют значения по умолчанию.
	content, err := store.ParseGameContent([]byte(fmt.Sprintf(base, line)), builtinPersonas(t))
	require.NoError(t, err)
	assert.Equal(t, int64(store.DefaultGameTypeMS), content.Levels[0].TypeMS)
	assert.Equal(t, int64(store.DefaultGameHoldMS), content.Levels[0].HoldMS)

	level := func(fields string, lines string) string {
		return fmt.Sprintf(`{"game":"knowledge","beacons":["мар","дом"],"levels":[{"slug":"demo","title":"Пример","position":1,%s"lines":[%s]}]}`, fields, lines)
	}
	manyLines := make([]string, 0, 9)
	for i := 0; i < 9; i++ {
		manyLines = append(manyLines, line)
	}
	cases := map[string]struct {
		data    string
		message string
	}{
		"no levels":                 {`{"game":"knowledge","levels":[]}`, "no levels"},
		"empty game":                {`{"game":"","levels":[]}`, "game is required"},
		"no lines":                  {level("", ""), "between 1 and 8"},
		"too many lines":            {level("", strings.Join(manyLines, ",")), "between 1 and 8"},
		"unknown speaker":           {level("", `{"speaker":"ghost","text":"Дом арка","answer":"мар","label":"zigzag"}`), "unknown speaker"},
		"type not positive":         {level(`"type_ms":0,`, line), "type_ms must be positive"},
		"hold negative":             {level(`"hold_ms":-1,`, line), "hold_ms must be positive"},
		"line hold zero":            {level("", `{"speaker":"burroughs","text":"Дом арка","answer":"мар","label":"zigzag","hold_ms":0}`), "hold_ms must be positive"},
		"answer missing":            {level("", `{"speaker":"burroughs","text":"Дом арка","answer":"ку","label":"zigzag"}`), "answer is not found"},
		"answer twice":              {level("", `{"speaker":"burroughs","text":"Дом арка мар","answer":"мар","label":"zigzag"}`), "more than once"},
		"not across words":          {level("", `{"speaker":"burroughs","text":"Дом арка","answer":"дом","label":"zigzag"}`), "does not cross"},
		"other beacon word":         {level("", `{"speaker":"burroughs","text":"Дом арка","answer":"мар","label":"zigzag"}`), "another beacon"},
		"other beacon across words": {`{"game":"knowledge","beacons":["мар","каа"],"levels":[{"slug":"demo","title":"Пример","position":1,"lines":[{"speaker":"burroughs","text":"Дом арка арфа","answer":"мар","label":"zigzag"}]}]}`, "another beacon"},
		"bad json":                  {`{`, "decode game content"},
		"duplicate slug": {
			`{"game":"knowledge","beacons":["мар"],"levels":[
				{"slug":"demo","title":"А","position":1,"lines":[` + line + `]},
				{"slug":"demo","title":"Б","position":2,"lines":[` + line + `]}
			]}`,
			"duplicate slug",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if name == "not across words" {
				tc.data = `{"game":"knowledge","beacons":["мар"],"levels":[{"slug":"demo","title":"Пример","position":1,"lines":[{"speaker":"burroughs","text":"Дом арка","answer":"дом","label":"zigzag"}]}]}`
			}
			if name == "other beacon word" {
				tc.data = `{"game":"knowledge","beacons":["дом"],"levels":[{"slug":"demo","title":"Пример","position":1,"lines":[{"speaker":"burroughs","text":"Дом арка","answer":"мар","label":"zigzag"}]}]}`
			}
			_, err := store.ParseGameContent([]byte(tc.data), builtinPersonas(t))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.message)
			assert.NotContains(t, err.Error(), "Дом арка")
			assert.NotContains(t, err.Error(), "zigzag")
		})
	}
}

func TestParseGameContentCastDefaultsAliasesAndErrors(t *testing.T) {
	catalog := builtinPersonas(t)
	parse := func(level string) (store.GameContent, error) {
		data := fmt.Sprintf(`{"game":"knowledge","beacons":["мар"],"levels":[{"slug":"demo","title":"Пример","position":1,%s"lines":[{"speaker":"burroughs","text":"Дом арка","answer":"мар","label":"zigzag"}]}]}`, level)
		return store.ParseGameContent([]byte(data), catalog)
	}

	content, err := parse("")
	require.NoError(t, err)
	require.Len(t, content.Levels, 1)
	assert.Equal(t, map[string]string{"left": "burroughs", "right": "mission"}, content.Levels[0].Cast)
	assert.Equal(t, "left", content.Levels[0].Lines[0].Role)

	// В файле допустимы роли left/right и старые псевдонимы.
	aliases := `{"game":"knowledge","beacons":["мар"],"levels":[{"slug":"demo","title":"Пример","position":1,"lines":[
		{"speaker":"burroughs","text":"Дом арка","answer":"мар","label":"one"},
		{"speaker":"mission","text":"Дом арка","answer":"мар","label":"two"},
		{"speaker":"left","text":"Дом арка","answer":"мар","label":"three"},
		{"speaker":"right","text":"Дом арка","answer":"мар","label":"four"}]}]}`
	content, err = store.ParseGameContent([]byte(aliases), catalog)
	require.NoError(t, err)
	roles := make([]string, 0, len(content.Levels[0].Lines))
	for _, line := range content.Levels[0].Lines {
		roles = append(roles, line.Role)
	}
	assert.Equal(t, []string{"left", "right", "left", "right"}, roles)

	// Замена одной роли оставляет вторую по умолчанию.
	content, err = parse(`"cast":{"left":"mission"},`)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"left": "mission", "right": "mission"}, content.Levels[0].Cast)

	// Одна персона разрешена в обеих ролях.
	content, err = parse(`"cast":{"left":"mission","right":"mission"},`)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"left": "mission", "right": "mission"}, content.Levels[0].Cast)

	cases := []struct {
		name   string
		level  string
		role   string
		substr string
	}{
		{"unknown cast role", `"cast":{"middle":"burroughs"},`, "", "middle"},
		{"unknown persona", `"cast":{"left":"ghost"},`, "left", "ghost"},
		{"not an actor", `"cast":{"left":"lemur"},`, "left", "lemur"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parse(tc.level)
			require.Error(t, err)
			assert.Contains(t, err.Error(), `"demo"`)
			if tc.role != "" {
				assert.Contains(t, err.Error(), tc.role)
			}
			assert.Contains(t, err.Error(), tc.substr)
		})
	}
}

func TestImportGameContentReplacesCast(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	seedPlayer(t, st, 42, "Тест", "tester")
	catalog := builtinPersonas(t)

	makeContent := func(cast string, title string) store.GameContent {
		data := fmt.Sprintf(`{"game":"knowledge","beacons":["мар"],"levels":[
			{"slug":"demo","title":%q,"position":1,%s"lines":[{"speaker":"left","text":"Дом арка","answer":"мар","label":"one"}]},
			{"slug":"other","title":"Другой","position":2,"cast":{"left":"mission","right":"mission"},"lines":[{"speaker":"right","text":"Дом арка","answer":"мар","label":"two"}]}
		]}`, title, cast)
		content, err := store.ParseGameContent([]byte(data), catalog)
		require.NoError(t, err)
		return content
	}

	content := makeContent(`"cast":{"left":"mission","right":"burroughs"},`, "Первый")
	created, updated, err := st.ImportGameContent(ctx, content)
	require.NoError(t, err)
	assert.Equal(t, 2, created)
	assert.Zero(t, updated)
	level, err := st.GameLevelBySlug(ctx, "knowledge", "demo")
	require.NoError(t, err)
	_, _, _ = startRun(t, st, 42, "cast-run", 1000)
	_, err = st.TapGameLine(ctx, "cast-run", 1, 2, 0, 1001)
	require.NoError(t, err)
	_, err = st.FinishGameRun(ctx, "cast-run", 1002)
	require.NoError(t, err)

	levels, err := st.GameLevels(ctx, "knowledge", 42)
	require.NoError(t, err)
	require.Len(t, levels, 2)
	assert.Equal(t, map[string]string{"left": "mission", "right": "burroughs"}, levels[0].Cast)
	assert.Equal(t, map[string]string{"left": "mission", "right": "mission"}, levels[1].Cast)

	// Повторный импорт заменяет состав и реплики в той же транзакции.
	content = makeContent(`"cast":{"left":"mission","right":"mission"},`, "Второй")
	created, updated, err = st.ImportGameContent(ctx, content)
	require.NoError(t, err)
	assert.Zero(t, created)
	assert.Equal(t, 2, updated)
	sameLevel, err := st.GameLevelBySlug(ctx, "knowledge", "demo")
	require.NoError(t, err)
	assert.Equal(t, level.ID, sameLevel.ID)
	assert.Equal(t, "Второй", sameLevel.Title)
	levels, err = st.GameLevels(ctx, "knowledge", 42)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"left": "mission", "right": "mission"}, levels[0].Cast)
	lines, err := st.GameLevelLines(ctx, level.ID)
	require.NoError(t, err)
	require.Len(t, lines, 1)
	assert.Equal(t, "left", lines[0].Role)

	leaderboard, err := st.GameLeaderboard(ctx, level.ID, 42, 20)
	require.NoError(t, err)
	require.Len(t, leaderboard.Rows, 1)
	assert.Equal(t, int64(100), leaderboard.Rows[0].Score)
}

func TestImportGameContentKeepsRunsAndReplacesLines(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	seedPlayer(t, st, 42, "Тест", "tester")
	level := importFictional(t, st)
	lines, err := st.GameLevelLines(ctx, level.ID)
	require.NoError(t, err)
	require.Len(t, lines, 2)

	_, _, run := startRun(t, st, 42, "hash-1", 1000)
	result, err := st.TapGameLine(ctx, "hash-1", 1, 2, 0, 1001)
	require.NoError(t, err)
	assert.True(t, result.Hit)
	assert.Equal(t, int64(100), result.Score)
	finished, err := st.FinishGameRun(ctx, "hash-1", 1002)
	require.NoError(t, err)
	require.Len(t, finished.Found, 1)
	assert.Equal(t, "zigzag", finished.Found[0].Label)
	assert.Equal(t, run.ID, finished.Run.ID)

	updatedJSON := strings.Replace(fictionalGame, `"title": "Пример"`, `"title": "Новый пример"`, 1)
	updatedJSON = strings.Replace(updatedJSON, `"text": "Дом арка"`, `"text": "Сом арка"`, 1)
	updatedJSON = strings.Replace(updatedJSON, `"label": "zigzag"`, `"label": "zigzag2"`, 1)
	content, err := store.ParseGameContent([]byte(updatedJSON), builtinPersonas(t))
	require.NoError(t, err)
	created, updated, err := st.ImportGameContent(ctx, content)
	require.NoError(t, err)
	assert.Zero(t, created)
	assert.Equal(t, 1, updated)

	newLevel, err := st.GameLevelBySlug(ctx, "knowledge", "demo")
	require.NoError(t, err)
	assert.Equal(t, level.ID, newLevel.ID, "уровень обновляется на месте, ссылки попыток сохраняются")
	assert.Equal(t, "Новый пример", newLevel.Title)
	newLines, err := st.GameLevelLines(ctx, level.ID)
	require.NoError(t, err)
	require.Len(t, newLines, 2)
	assert.Equal(t, "Сом арка", newLines[0].Text)
	assert.Equal(t, "zigzag2", newLines[0].Label)

	// Завершённая попытка и её очки остались в истории и таблице.
	leaderboard, err := st.GameLeaderboard(ctx, level.ID, 42, 20)
	require.NoError(t, err)
	require.Len(t, leaderboard.Rows, 1)
	assert.Equal(t, int64(100), leaderboard.Rows[0].Score)
	assert.True(t, leaderboard.Rows[0].Me)

	// Новая попытка после импорта использует обновлённые реплики.
	_, _, _ = startRun(t, st, 42, "hash-2", 2000)
	tap, err := st.TapGameLine(ctx, "hash-2", 1, 2, 0, 2001)
	require.NoError(t, err)
	assert.True(t, tap.Hit)
}

func TestImportGameContentRollsBackWholeTransaction(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	importFictional(t, st)

	content := store.GameContent{
		Game: "knowledge",
		Levels: []store.GameLevelContent{
			{
				Slug: "good", Title: "Хороший", Position: 2, TypeMS: 35, HoldMS: 1000,
				Lines: []store.GameLineContent{{Position: 1, Role: "left", Text: "Дом арка", AnswerStart: 2, AnswerEnd: 6, Label: "one"}},
			},
			{
				Slug: "bad", Title: "Плохой", Position: 3, TypeMS: 35, HoldMS: 1000,
				Lines: []store.GameLineContent{{Position: 1, Role: "ghost", Text: "Дом арка", AnswerStart: 2, AnswerEnd: 6, Label: "two"}},
			},
		},
	}
	_, _, err := st.ImportGameContent(ctx, content)
	require.Error(t, err)

	levels, err := st.GameLevels(ctx, "knowledge", 42)
	require.NoError(t, err)
	require.Len(t, levels, 1)
	assert.Equal(t, "demo", levels[0].Slug)
}

func TestGameTapsHitToleranceMissAndValidation(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	seedPlayer(t, st, 42, "Тест", "tester")
	importFictional(t, st)
	_, lines, run := startRun(t, st, 42, "hash-taps", 1000)
	require.Equal(t, "hash-taps", run.TokenHash)
	line := lines[0]
	require.Equal(t, int64(2), line.AnswerStart)
	require.Equal(t, int64(6), line.AnswerEnd)

	// Допуск один символ в каждую сторону: 1 и 6 попадают, 0 и 7 — нет.
	for _, hitIndex := range []int64{1, 2, 5, 6} {
		t.Run(fmt.Sprintf("hit boundary %d", hitIndex), func(t *testing.T) {
			s, _ := openStore(t)
			seedPlayer(t, s, 42, "Тест", "tester")
			importFictional(t, s)
			_, _, _ = startRun(t, s, 42, "hash-boundary", 1000)
			tap, err := s.TapGameLine(context.Background(), "hash-boundary", 1, hitIndex, 0, 1001)
			require.NoError(t, err)
			assert.True(t, tap.Hit)
			assert.Equal(t, int64(100), tap.Points)
			assert.Equal(t, int64(2), tap.Start)
			assert.Equal(t, int64(6), tap.End)
			assert.Equal(t, "zigzag", tap.Label)
		})
	}
	for _, missIndex := range []int64{0, 7} {
		t.Run(fmt.Sprintf("miss boundary %d", missIndex), func(t *testing.T) {
			s, _ := openStore(t)
			seedPlayer(t, s, 42, "Тест", "tester")
			importFictional(t, s)
			_, _, _ = startRun(t, s, 42, "hash-miss", 1000)
			tap, err := s.TapGameLine(context.Background(), "hash-miss", 1, missIndex, 0, 1001)
			require.NoError(t, err)
			assert.False(t, tap.Hit)
			assert.Zero(t, tap.Points)
			assert.Zero(t, tap.Score)
			assert.Empty(t, tap.Label)
		})
	}

	// Неверная позиция или номер символа не тратит реплику.
	for _, tc := range []struct {
		position  int64
		charIndex int64
	}{
		{0, 2},
		{99, 2},
		{1, -1},
		{1, 9},
	} {
		_, err := st.TapGameLine(ctx, "hash-taps", tc.position, tc.charIndex, 0, 1001)
		assert.ErrorIs(t, err, store.ErrGameInvalidTap)
	}
	tap, err := st.TapGameLine(ctx, "hash-taps", 1, 2, 0, 1002)
	require.NoError(t, err)
	assert.True(t, tap.Hit)
	assert.Equal(t, int64(100), tap.Score)

	// Повторное нажатие по той же реплике запрещено.
	_, err = st.TapGameLine(ctx, "hash-taps", 1, 2, 0, 1003)
	assert.ErrorIs(t, err, store.ErrGameLineTapped)

	// Промах по второй реплике не меняет счёт.
	miss, err := st.TapGameLine(ctx, "hash-taps", 2, 0, 0, 1004)
	require.NoError(t, err)
	assert.False(t, miss.Hit)
	assert.Equal(t, int64(100), miss.Score)

	_, err = st.TapGameLine(ctx, "missing-token", 1, 2, 0, 1004)
	assert.True(t, store.ErrNoRows(err))

	finished, err := st.FinishGameRun(ctx, "hash-taps", 1005)
	require.NoError(t, err)
	assert.Equal(t, int64(100), finished.Run.Score)
	assert.Equal(t, int64(1), finished.Run.Hits)
	assert.Equal(t, int64(2), finished.Run.LinesTotal)
	_, err = st.FinishGameRun(ctx, "missing-token", 1005)
	assert.True(t, store.ErrNoRows(err))

	_, err = st.TapGameLine(ctx, "hash-taps", 2, 0, 0, 1006)
	assert.ErrorIs(t, err, store.ErrGameRunFinished)
}

func TestGameTapConcurrentRequestOnlyOneWins(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	seedPlayer(t, st, 42, "Тест", "tester")
	importFictional(t, st)
	_, _, _ = startRun(t, st, 42, "hash-concurrent", 1000)

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	scores := make(chan int64, 2)
	for i := 0; i < 2; i += 1 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tap, err := st.TapGameLine(ctx, "hash-concurrent", 1, 2, 0, 1001)
			if err == nil {
				scores <- tap.Score
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	close(scores)

	successes, conflicts := 0, 0
	for err := range errs {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, store.ErrGameLineTapped):
			conflicts++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	assert.Equal(t, 1, successes)
	assert.Equal(t, 1, conflicts)
	for score := range scores {
		assert.Equal(t, int64(100), score)
	}
}

func TestGameRunExpiresAndFinishIsIdempotent(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	seedPlayer(t, st, 42, "Тест", "tester")
	importFictional(t, st)
	_, _, _ = startRun(t, st, 42, "hash-ttl", 1000)

	// Ровно через пять минут попытка ещё жива, дальше — 410.
	_, err := st.TapGameLine(ctx, "hash-ttl", 1, 0, 0, 1000+300)
	require.NoError(t, err)
	_, err = st.TapGameLine(ctx, "hash-ttl", 2, 0, 0, 1000+301)
	assert.ErrorIs(t, err, store.ErrGameRunExpired)
	_, err = st.FinishGameRun(ctx, "hash-ttl", 1000+301)
	assert.ErrorIs(t, err, store.ErrGameRunExpired)
	_, _, _ = startRun(t, st, 42, "hash-finish-ttl", 2000)
	_, err = st.FinishGameRun(ctx, "hash-finish-ttl", 2301)
	assert.ErrorIs(t, err, store.ErrGameRunExpired)

	// Завершённая попытка не истекает для повторного finish.
	finished, err := st.FinishGameRun(ctx, "hash-ttl", 1000+300)
	require.NoError(t, err)
	repeat, err := st.FinishGameRun(ctx, "hash-ttl", 1000+999)
	require.NoError(t, err)
	assert.Equal(t, finished.Run.Score, repeat.Run.Score)
	assert.Equal(t, finished.Run.FinishedAt, repeat.Run.FinishedAt)
	assert.Equal(t, finished.Found, repeat.Found)
	_, err = st.TapGameLine(ctx, "hash-ttl", 2, 0, 0, 1000+303)
	assert.ErrorIs(t, err, store.ErrGameRunFinished)
}

func TestGameLeaderboardRules(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	importFictional(t, st)
	// Игроки: Анна (person 1), ник (person 2), Макс (person 3), Прочие.
	seedPlayer(t, st, 1, "Анна", "anna")
	seedPlayer(t, st, 2, "", "nick")
	seedPlayer(t, st, 3, "Макс", "max")

	finishScore := func(token string, user int64, startedAt int64, hitLines []int64) {
		t.Helper()
		startRun(t, st, user, token, startedAt)
		for _, pos := range hitLines {
			_, err := st.TapGameLine(ctx, token, pos, 2, 0, startedAt+1)
			require.NoError(t, err)
		}
		_, err := st.FinishGameRun(ctx, token, startedAt+2)
		require.NoError(t, err)
	}

	// Анна: первая попытка — 0 очков, вторая — 100 (две попытки до результата).
	finishScore("anna-1", 1, 100, nil)
	finishScore("anna-2", 1, 200, []int64{1})
	// ник: 100 очков с первой попытки, но позже Макса.
	finishScore("nick-1", 2, 300, []int64{1})
	// Макс: 100 очков с первой попытки раньше ника.
	finishScore("max-1", 3, 150, []int64{1})
	// Незавершённая попытка не участвует.
	startRun(t, st, 2, "nick-unfinished", 50)
	// Более поздний худший результат не заменяет лучший.
	finishScore("max-2", 3, 400, nil)

	leaderboard, err := st.GameLeaderboard(ctx, 1, 2, 20)
	require.NoError(t, err)
	require.Len(t, leaderboard.Rows, 3)
	assert.Equal(t, "МАКС", leaderboard.Rows[0].Name)
	assert.Equal(t, int64(100), leaderboard.Rows[0].Score)
	assert.Equal(t, "NICK", leaderboard.Rows[1].Name)
	assert.True(t, leaderboard.Rows[1].Me)
	assert.Equal(t, "АННА", leaderboard.Rows[2].Name)
	assert.Equal(t, int64(100), leaderboard.Rows[2].Score)
	assert.Nil(t, leaderboard.Me, "своя строка уже в первых местах")
}

func TestGameLeaderboardShowsOwnRowBelowTop20(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	level := importFictional(t, st)
	seedPlayer(t, st, 42, "Я", "me")
	for i := 1; i <= 21; i += 1 {
		user := int64(100 + i)
		seedPlayer(t, st, user, fmt.Sprintf("Игрок %d", i), "")
		token := fmt.Sprintf("high-%d", i)
		_, _, _ = startRun(t, st, user, token, int64(i))
		_, err := st.TapGameLine(ctx, token, 1, 2, 0, int64(i)+1)
		require.NoError(t, err)
		_, err = st.FinishGameRun(ctx, token, int64(i)+2)
		require.NoError(t, err)
	}
	_, _, _ = startRun(t, st, 42, "low", 1000)
	_, err := st.TapGameLine(ctx, "low", 1, 0, 0, 1001)
	require.NoError(t, err)
	_, err = st.FinishGameRun(ctx, "low", 1002)
	require.NoError(t, err)

	leaderboard, err := st.GameLeaderboard(ctx, level.ID, 42, 20)
	require.NoError(t, err)
	require.Len(t, leaderboard.Rows, 20)
	for _, row := range leaderboard.Rows {
		assert.False(t, row.Me)
	}
	require.NotNil(t, leaderboard.Me)
	assert.Equal(t, 22, leaderboard.Me.Rank)
	assert.Equal(t, int64(0), leaderboard.Me.Score)
	assert.True(t, leaderboard.Me.Me)

	levels, err := st.GameLevels(ctx, "knowledge", 42)
	require.NoError(t, err)
	require.Len(t, levels, 1)
	assert.Equal(t, int64(2), levels[0].LinesTotal)
	assert.Equal(t, int64(0), levels[0].BestScore)
}

func TestGamePointsDecayWithTime(t *testing.T) {
	// «Дом арка»: 8 символов по 35 мс, слово целиком видно через 5*35 мс,
	// реплика живёт 8*35+1000 мс.
	const seen, end = 5*35 + store.GamePointGraceMS, 8*35 + 1000
	for elapsed, want := range map[int64]int64{
		0:                100,
		seen:             100,
		(seen + end) / 2: 65,
		end:              30,
		end + 60_000:     30,
	} {
		t.Run(fmt.Sprint(elapsed), func(t *testing.T) {
			st, _ := openStore(t)
			seedPlayer(t, st, 42, "Тест", "")
			importFictional(t, st)
			startRun(t, st, 42, "hash-speed", 1000)
			tap, err := st.TapGameLine(context.Background(), "hash-speed", 1, 2, elapsed, 1001)
			require.NoError(t, err)
			assert.InDelta(t, want, tap.Points, 1)
			assert.Equal(t, tap.Points, tap.Score)
		})
	}
	st, _ := openStore(t)
	seedPlayer(t, st, 42, "Тест", "")
	importFictional(t, st)
	startRun(t, st, 42, "hash-negative", 1000)
	_, err := st.TapGameLine(context.Background(), "hash-negative", 1, 2, -1, 1001)
	assert.ErrorIs(t, err, store.ErrGameInvalidTap)
}

func TestGameNames(t *testing.T) {
	for raw, want := range map[string]string{"joan": "JOAN", " ёж ": "ЁЖ", "a1": "A1"} {
		name, err := store.NormalizeGameName(raw)
		require.NoError(t, err)
		assert.Equal(t, want, name)
	}
	for _, raw := range []string{"", "  ", "ABCDE", "A B", "<b>", "ß", "😀"} {
		_, err := store.NormalizeGameName(raw)
		assert.ErrorIs(t, err, store.ErrGameInvalidName, raw)
	}
	assert.Equal(t, "КОНС", store.SuggestGameName("Константин", "kon"))
	assert.Equal(t, "KON", store.SuggestGameName("😀", "kon"))
	assert.Equal(t, "????", store.SuggestGameName("", ""))

	st, _ := openStore(t)
	ctx := context.Background()
	seedPlayer(t, st, 42, "Тест", "")
	level := importFictional(t, st)
	name, suggested, err := st.GamePlayerName(ctx, 42)
	require.NoError(t, err)
	assert.Empty(t, name)
	assert.Equal(t, "ТЕСТ", suggested)
	for _, raw := range []string{"abc", "лис"} {
		_, err = st.SaveGameName(ctx, 42, raw, 1)
		require.NoError(t, err)
	}
	startRun(t, st, 42, "hash-name", 1000)
	_, err = st.FinishGameRun(ctx, "hash-name", 1001)
	require.NoError(t, err)
	board, err := st.GameLeaderboard(ctx, level.ID, 42, 20)
	require.NoError(t, err)
	assert.Equal(t, "ЛИС", board.Rows[0].Name)
	levels, err := st.GameLevels(ctx, "knowledge", 42)
	require.NoError(t, err)
	assert.Equal(t, 1, levels[0].Rank)
	assert.Equal(t, 1, levels[0].Players)
	assert.Equal(t, int64(200), levels[0].MaxScore)
}
