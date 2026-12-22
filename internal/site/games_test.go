package site_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/site"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

const fictionalGameJSON = `{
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

type gameClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *gameClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *gameClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

func newGameSite(t *testing.T) (*store.Store, http.Handler, *gameClock) {
	t.Helper()
	checker := &fakeMembership{states: map[int64]map[int64]telegram.MemberState{
		-100: {42: telegram.MemberStateMember},
		-200: {},
	}}
	st, err := store.Open(context.Background(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, st.Close()) })
	clock := &gameClock{now: fixedNow()}
	server, err := site.New(st, texts.New(st), site.Options{
		Env:         "test",
		PublicURL:   "https://misk.club",
		BotUsername: "misk_bot",
		Now:         clock.Now,
	}, site.MiniAppDependencies{
		Verifier:   site.NewInitDataVerifier(testBotToken, fixedNow),
		Membership: checker,
		ChatID:     -100,
		ChannelID:  -200,
	})
	require.NoError(t, err)
	return st, server.Handler(), clock
}

func seedFictionalGame(t *testing.T, st *store.Store) {
	t.Helper()
	content, err := store.ParseGameContent([]byte(fictionalGameJSON))
	require.NoError(t, err)
	_, _, err = st.ImportGameContent(context.Background(), content)
	require.NoError(t, err)
}

func gameRequest(t *testing.T, handler http.Handler, method, path, initData, runKey, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, reader)
	if initData != "" {
		req.Header.Set("X-Telegram-Init-Data", initData)
	}
	if runKey != "" {
		req.Header.Set("X-Game-Run", runKey)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func startGameRunAPI(t *testing.T, handler http.Handler) (string, struct {
	Run      string `json:"run"`
	TypeMS   int64  `json:"type_ms"`
	MaxScore int64  `json:"max_score"`
	Lines    []struct {
		Position int64  `json:"position"`
		Speaker  string `json:"speaker"`
		Text     string `json:"text"`
		HoldMS   int64  `json:"hold_ms"`
	} `json:"lines"`
}) {
	t.Helper()
	rec := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/knowledge/levels/demo/runs", validInitData(t), "", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var payload struct {
		Run      string `json:"run"`
		TypeMS   int64  `json:"type_ms"`
		MaxScore int64  `json:"max_score"`
		Lines    []struct {
			Position int64  `json:"position"`
			Speaker  string `json:"speaker"`
			Text     string `json:"text"`
			HoldMS   int64  `json:"hold_ms"`
		} `json:"lines"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	return payload.Run, payload
}

func TestGameAPILevelsAndStartDoNotLeakAnswers(t *testing.T) {
	st, handler, _ := newGameSite(t)

	empty := gameRequest(t, handler, http.MethodGet, "/api/miniapp/games/knowledge", validInitData(t), "", "")
	require.Equal(t, http.StatusOK, empty.Code)
	assert.Equal(t, "no-store", empty.Header().Get("Cache-Control"))
	assert.Equal(t, "noindex, nofollow", empty.Header().Get("X-Robots-Tag"))
	assert.Contains(t, empty.Body.String(), `"levels":[]`)

	seedFictionalGame(t, st)
	levelsRec := gameRequest(t, handler, http.MethodGet, "/api/miniapp/games/knowledge", validInitData(t), "", "")
	require.Equal(t, http.StatusOK, levelsRec.Code)
	var levelsPayload struct {
		Levels []struct {
			Slug       string `json:"slug"`
			Title      string `json:"title"`
			LinesTotal int64  `json:"lines_total"`
			BestScore  int64  `json:"best_score"`
		} `json:"levels"`
	}
	require.NoError(t, json.Unmarshal(levelsRec.Body.Bytes(), &levelsPayload))
	require.Len(t, levelsPayload.Levels, 1)
	assert.Equal(t, "demo", levelsPayload.Levels[0].Slug)
	assert.Equal(t, "Пример", levelsPayload.Levels[0].Title)
	assert.Equal(t, int64(2), levelsPayload.Levels[0].LinesTotal)
	assert.Equal(t, int64(0), levelsPayload.Levels[0].BestScore)

	startRec := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/knowledge/levels/demo/runs", validInitData(t), "", "")
	require.Equal(t, http.StatusOK, startRec.Code, startRec.Body.String())
	var raw map[string]any
	require.NoError(t, json.Unmarshal(startRec.Body.Bytes(), &raw))
	assert.Equal(t, float64(35), raw["type_ms"])
	assert.Equal(t, float64(200), raw["max_score"])
	token, ok := raw["run"].(string)
	require.True(t, ok)
	assert.GreaterOrEqual(t, len(token), 22, "ключ несёт не меньше 128 бит случайности")
	lines, ok := raw["lines"].([]any)
	require.True(t, ok)
	require.Len(t, lines, 2)
	allowed := map[string]bool{"position": true, "speaker": true, "text": true, "hold_ms": true}
	for _, item := range lines {
		line, ok := item.(map[string]any)
		require.True(t, ok)
		for key := range line {
			assert.True(t, allowed[key], "лишнее поле в строке старта: %s", key)
		}
	}
	assert.Equal(t, float64(1000), lines[0].(map[string]any)["hold_ms"])
	assert.Equal(t, float64(500), lines[1].(map[string]any)["hold_ms"])
	assert.Equal(t, "Дом арка", lines[0].(map[string]any)["text"])
	assert.NotContains(t, startRec.Body.String(), `"zigzag"`)
	assert.NotContains(t, startRec.Body.String(), `"quasar"`)
	assert.NotContains(t, startRec.Body.String(), "answer_start")
	assert.NotContains(t, startRec.Body.String(), "answer_end")
	assert.NotContains(t, startRec.Body.String(), `"label"`)

	missingLevel := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/knowledge/levels/unknown/runs", validInitData(t), "", "")
	assert.Equal(t, http.StatusNotFound, missingLevel.Code)
}

func TestGameAPITapFinishFlowAndErrors(t *testing.T) {
	st, handler, clock := newGameSite(t)
	seedFictionalGame(t, st)
	token, _ := startGameRunAPI(t, handler)
	initData := validInitData(t)

	// Промах и попадание считает сервер; ключ попытки работает без initData.
	hitRec := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/taps", "", token, `{"position":1,"char_index":2,"elapsed_ms":0}`)
	require.Equal(t, http.StatusOK, hitRec.Code, hitRec.Body.String())
	var hit map[string]any
	require.NoError(t, json.Unmarshal(hitRec.Body.Bytes(), &hit))
	assert.Equal(t, true, hit["hit"])
	assert.Equal(t, float64(100), hit["score"])
	assert.Equal(t, float64(100), hit["points"])
	assert.Equal(t, float64(2), hit["start"])
	assert.Equal(t, float64(6), hit["end"])
	assert.Equal(t, "zigzag", hit["label"])

	repeatRec := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/taps", "", token, `{"position":1,"char_index":2,"elapsed_ms":0}`)
	assert.Equal(t, http.StatusConflict, repeatRec.Code)

	// Неверные позиция и номер символа не тратят реплику.
	for _, payload := range []string{
		`{"position":99,"char_index":2,"elapsed_ms":0}`,
		`{"position":2,"char_index":99,"elapsed_ms":0}`,
		`{"position":2,"char_index":-1,"elapsed_ms":0}`,
		`{}`,
		`{"position":2,"char_index":0}`,
	} {
		invalid := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/taps", "", token, payload)
		assert.Equal(t, http.StatusUnprocessableEntity, invalid.Code, payload)
	}

	missRec := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/taps", "", token, `{"position":2,"char_index":0,"elapsed_ms":0}`)
	require.Equal(t, http.StatusOK, missRec.Code, missRec.Body.String())
	var miss map[string]any
	require.NoError(t, json.Unmarshal(missRec.Body.Bytes(), &miss))
	assert.Equal(t, false, miss["hit"])
	assert.Equal(t, float64(100), miss["score"])
	for _, key := range []string{"points", "start", "end", "label"} {
		_, has := miss[key]
		assert.False(t, has, "при промахе не раскрывается %s", key)
	}

	badJSON := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/taps", "", token, `{`)
	assert.Equal(t, http.StatusBadRequest, badJSON.Code)
	tooLarge := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/taps", "", token, `{"position":1,"char_index":2,"elapsed_ms":0,"pad":"`+strings.Repeat("a", 5000)+`"}`)
	assert.Equal(t, http.StatusRequestEntityTooLarge, tooLarge.Code)

	finishRec := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/finish", "", token, "")
	require.Equal(t, http.StatusOK, finishRec.Code, finishRec.Body.String())
	var finished struct {
		Score       int64             `json:"score"`
		MaxScore    int64             `json:"max_score"`
		Hits        int64             `json:"hits"`
		LinesTotal  int64             `json:"lines_total"`
		Found       []store.GameFound `json:"found"`
		Leaderboard struct {
			Rows []struct {
				Rank  int    `json:"rank"`
				Name  string `json:"name"`
				Score int64  `json:"score"`
				Me    bool   `json:"me"`
			} `json:"rows"`
			Me *struct {
				Rank int `json:"rank"`
			} `json:"me"`
		} `json:"leaderboard"`
	}
	require.NoError(t, json.Unmarshal(finishRec.Body.Bytes(), &finished))
	assert.Equal(t, int64(100), finished.Score)
	assert.Equal(t, int64(200), finished.MaxScore)
	assert.Equal(t, int64(1), finished.Hits)
	assert.Equal(t, int64(2), finished.LinesTotal)
	assert.Equal(t, []store.GameFound{{Position: 1, Label: "zigzag", Points: 100}}, finished.Found)
	require.Len(t, finished.Leaderboard.Rows, 1)
	assert.Equal(t, 1, finished.Leaderboard.Rows[0].Rank)
	assert.Equal(t, "ТЕСТ", finished.Leaderboard.Rows[0].Name)
	assert.Equal(t, int64(100), finished.Leaderboard.Rows[0].Score)
	assert.True(t, finished.Leaderboard.Rows[0].Me)
	assert.Nil(t, finished.Leaderboard.Me)

	// Повторный finish возвращает тот же результат.
	repeatFinish := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/finish", "", token, "")
	require.Equal(t, http.StatusOK, repeatFinish.Code)
	var repeated struct {
		Score int64             `json:"score"`
		Found []store.GameFound `json:"found"`
	}
	require.NoError(t, json.Unmarshal(repeatFinish.Body.Bytes(), &repeated))
	assert.Equal(t, finished.Score, repeated.Score)
	assert.Equal(t, finished.Found, repeated.Found)

	tapAfterFinish := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/taps", "", token, `{"position":2,"char_index":0,"elapsed_ms":0}`)
	assert.Equal(t, http.StatusConflict, tapAfterFinish.Code)

	// Ключ истёкшей попытки: 5 минут от старта, дальше 410.
	expiringToken, _ := startGameRunAPI(t, handler)
	clock.Set(fixedNow().Add(300 * time.Second))
	atLimit := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/taps", "", expiringToken, `{"position":1,"char_index":0,"elapsed_ms":0}`)
	require.Equal(t, http.StatusOK, atLimit.Code, atLimit.Body.String())
	clock.Set(fixedNow().Add(301 * time.Second))
	expiredTap := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/taps", "", expiringToken, `{"position":2,"char_index":0,"elapsed_ms":0}`)
	assert.Equal(t, http.StatusGone, expiredTap.Code)
	expiredFinish := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/finish", "", expiringToken, "")
	assert.Equal(t, http.StatusGone, expiredFinish.Code)

	// Просроченный initData не мешает игре по ключу, а валидный чужой — отклоняется.
	clock.Set(fixedNow())
	foreignToken, _ := startGameRunAPI(t, handler)
	otherInit := signedInitData(t, testBotToken, map[string]string{
		"auth_date": strconv.FormatInt(fixedNow().Unix()-30, 10),
		"user":      `{"id":43,"first_name":"Другой","username":"other"}`,
	})
	foreignTap := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/taps", otherInit, foreignToken, `{"position":1,"char_index":2,"elapsed_ms":0}`)
	assert.Equal(t, http.StatusForbidden, foreignTap.Code)
	staleInit := signedInitData(t, testBotToken, map[string]string{
		"auth_date": strconv.FormatInt(fixedNow().Unix()-1000, 10),
		"user":      testUserJSON,
	})
	staleTap := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/taps", staleInit, foreignToken, `{"position":1,"char_index":2,"elapsed_ms":0}`)
	require.Equal(t, http.StatusOK, staleTap.Code, staleTap.Body.String())

	missingKey := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/taps", "", "", `{"position":1,"char_index":2,"elapsed_ms":0}`)
	assert.Equal(t, http.StatusUnauthorized, missingKey.Code)
	unknownKey := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/taps", "", "unknown-key", `{"position":1,"char_index":2,"elapsed_ms":0}`)
	assert.Equal(t, http.StatusNotFound, unknownKey.Code)
	unknownFinish := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/finish", "", "unknown-key", "")
	assert.Equal(t, http.StatusNotFound, unknownFinish.Code)
	_ = initData
}

func TestGameAPIAccessRules(t *testing.T) {
	st, handler, _ := newGameSite(t)
	seedFictionalGame(t, st)
	expiredInit := signedInitData(t, testBotToken, map[string]string{
		"auth_date": strconv.FormatInt(fixedNow().Unix()-901, 10),
		"user":      testUserJSON,
	})
	otherInit := signedInitData(t, testBotToken, map[string]string{
		"auth_date": strconv.FormatInt(fixedNow().Unix()-30, 10),
		"user":      `{"id":43,"first_name":"Другой","username":"other"}`,
	})
	routes := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/miniapp/games/knowledge"},
		{http.MethodPost, "/api/miniapp/games/knowledge/levels/demo/runs"},
		{http.MethodGet, "/api/miniapp/games/knowledge/levels/demo/leaderboard"},
	}
	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			missing := gameRequest(t, handler, route.method, route.path, "", "", "")
			assert.Equal(t, http.StatusUnauthorized, missing.Code, "без initData")
			assert.Contains(t, missing.Body.String(), "unauthorized")

			expired := gameRequest(t, handler, route.method, route.path, expiredInit, "", "")
			assert.Equal(t, http.StatusUnauthorized, expired.Code, "просроченный initData")

			nonMember := gameRequest(t, handler, route.method, route.path, otherInit, "", "")
			assert.Equal(t, http.StatusForbidden, nonMember.Code, "не участник")
			assert.Contains(t, nonMember.Body.String(), "member_required")
		})
	}
	unknown := gameRequest(t, handler, http.MethodGet, "/api/miniapp/games/knowledge/levels/unknown/leaderboard", validInitData(t), "", "")
	assert.Equal(t, http.StatusNotFound, unknown.Code)
}

func TestGameLeaderboardAPI(t *testing.T) {
	st, handler, _ := newGameSite(t)
	ctx := context.Background()
	seedFictionalGame(t, st)
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 42, FirstName: "Тест", Username: "tester", SeenAt: 1}))
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 43, Username: "other", SeenAt: 1}))

	start := func(user int64, token string, startedAt int64) store.GameLine {
		level, lines, _, err := st.StartGameRun(ctx, "knowledge", "demo", token, user, startedAt)
		require.NoError(t, err)
		_ = level
		return lines[0]
	}
	finish := func(token string, user int64, startedAt int64, hit bool) {
		line := start(user, token, startedAt)
		if hit {
			_, err := st.TapGameLine(ctx, token, line.Position, line.AnswerStart, 0, startedAt+1)
			require.NoError(t, err)
		} else {
			_, err := st.TapGameLine(ctx, token, line.Position, 0, 0, startedAt+1)
			require.NoError(t, err)
		}
		_, err := st.FinishGameRun(ctx, token, startedAt+2)
		require.NoError(t, err)
	}
	finish("other-win", 43, 100, true)
	finish("me-lose", 42, 200, false)
	_, _, _, err := st.StartGameRun(ctx, "knowledge", "demo", "unfinished", 42, 300)
	require.NoError(t, err)

	rec := gameRequest(t, handler, http.MethodGet, "/api/miniapp/games/knowledge/levels/demo/leaderboard", validInitData(t), "", "")
	require.Equal(t, http.StatusOK, rec.Code)
	var payload struct {
		Rows []struct {
			Rank  int    `json:"rank"`
			Name  string `json:"name"`
			Score int64  `json:"score"`
			Me    bool   `json:"me"`
		} `json:"rows"`
		Me *struct {
			Rank  int    `json:"rank"`
			Name  string `json:"name"`
			Score int64  `json:"score"`
			Me    bool   `json:"me"`
		} `json:"me"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	require.Len(t, payload.Rows, 2)
	assert.Equal(t, "OTHE", payload.Rows[0].Name, "без имени показывается начало username")
	assert.Equal(t, int64(100), payload.Rows[0].Score)
	assert.False(t, payload.Rows[0].Me)
	assert.Equal(t, "ТЕСТ", payload.Rows[1].Name)
	assert.Equal(t, int64(0), payload.Rows[1].Score)
	assert.True(t, payload.Rows[1].Me)
	assert.Nil(t, payload.Me)
	assert.NotContains(t, rec.Body.String(), `"43"`)
	assert.NotContains(t, rec.Body.String(), "tester")
}

func TestGamePagesNavigationAndVersionedAssets(t *testing.T) {
	_, _, handler := newSite(t, "test")

	games := request(t, handler, http.MethodGet, "/app/games")
	require.Equal(t, http.StatusOK, games.Code)
	assert.Equal(t, "noindex, nofollow", games.Header().Get("X-Robots-Tag"))
	gamesBody := games.Body.String()
	for _, expected := range []string{
		`href="/app"`, `href="/app/archive"`, `href="/app/games"`, `href="/app/me"`,
	} {
		assert.Contains(t, gamesBody, expected)
	}
	positions := []int{
		strings.Index(gamesBody, `class="app-nav__link" href="/app"`),
		strings.Index(gamesBody, `class="app-nav__link" href="/app/archive"`),
		strings.Index(gamesBody, `class="app-nav__link" href="/app/games"`),
		strings.Index(gamesBody, `class="app-nav__link" href="/app/me"`),
	}
	for i := 1; i < len(positions); i += 1 {
		assert.Less(t, positions[i-1], positions[i], "порядок разделов навигации")
	}
	for _, label := range []string{"Афиша", "Архив", "Игры", "Моё"} {
		assert.Contains(t, gamesBody, `<span class="visually-hidden">`+label+`</span>`)
	}
	assert.Contains(t, gamesBody, `href="/app/games" aria-current="page"`)
	assert.Contains(t, gamesBody, `href="/app/games/knowledge"`)
	assert.Contains(t, gamesBody, "Секретные знания")
	assert.Contains(t, gamesBody, "Играть")
	assert.Contains(t, gamesBody, `viewBox="0 0 32 32"`)
	assert.Contains(t, gamesBody, `shape-rendering="crispEdges"`)
	characterPattern := regexp.MustCompile(`/static/games/knowledge/(burroughs-chan|captain-mission)\.png\?v=[0-9a-f]{8}`)
	matches := characterPattern.FindAllString(gamesBody, -1)
	require.GreaterOrEqual(t, len(matches), 2)
	assert.NotContains(t, gamesBody, "/static/game.js")

	knowledge := request(t, handler, http.MethodGet, "/app/games/knowledge")
	require.Equal(t, http.StatusOK, knowledge.Code)
	assert.Equal(t, "noindex, nofollow", knowledge.Header().Get("X-Robots-Tag"))
	knowledgeBody := knowledge.Body.String()
	assert.Contains(t, knowledgeBody, `href="/app/games" aria-current="page"`)
	scriptPattern := regexp.MustCompile(`/static/game\.js\?v=[0-9a-f]{8}`)
	scriptMatch := scriptPattern.FindString(knowledgeBody)
	require.NotEmpty(t, scriptMatch)
	assert.Contains(t, knowledgeBody, "/static/miniapp.js?v=")
	for _, state := range []string{"loading", "error", "expired", "nonmember", "empty", "telegram"} {
		assert.Contains(t, knowledgeBody, `data-game-view="`+state+`"`)
	}
	assert.Contains(t, knowledgeBody, "data-game-paper")
	assert.Contains(t, knowledgeBody, "data-game-levels")
	assert.GreaterOrEqual(t, len(characterPattern.FindAllString(knowledgeBody, -1)), 2)

	for _, attr := range []string{"data-burroughs-anims", "data-captain-anims"} {
		match := regexp.MustCompile(attr + `="(/static/games/knowledge/[a-z-]+-anims\.png\?v=[0-9a-f]{8})"`).FindStringSubmatch(knowledgeBody)
		require.Len(t, match, 2, attr)
		require.Equal(t, http.StatusOK, request(t, handler, http.MethodGet, match[1]).Code)
	}

	// Статика с версионированным URL отдаётся.
	script := request(t, handler, http.MethodGet, scriptMatch)
	require.Equal(t, http.StatusOK, script.Code)
	assert.Contains(t, script.Body.String(), "data-game")
	imageURL := characterPattern.FindString(knowledgeBody)
	image := request(t, handler, http.MethodGet, imageURL)
	require.Equal(t, http.StatusOK, image.Code)
	assert.Equal(t, "image/png", image.Header().Get("Content-Type"))
}

func TestGameNameAPIAndProfile(t *testing.T) {
	st, handler, _ := newGameSite(t)
	me := func() map[string]any {
		rec := gameRequest(t, handler, http.MethodGet, "/api/miniapp/me", validInitData(t), "", "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var payload map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
		games, _ := payload["games"].(map[string]any)
		return games
	}
	assert.Nil(t, me(), "без импортированных уровней блока нет")
	seedFictionalGame(t, st)
	games := me()
	assert.Equal(t, "", games["name"])
	assert.Equal(t, "ТЕСТ", games["suggested_name"])
	level := games["levels"].([]any)[0].(map[string]any)
	assert.Equal(t, float64(0), level["rank"])
	assert.Equal(t, float64(200), level["max_score"])

	const path = "/api/miniapp/games/name"
	token, _ := startGameRunAPI(t, handler)
	// После игры хватает ключа попытки, из профиля — initData.
	rec := gameRequest(t, handler, http.MethodPost, path, "", token, `{"name":"лис"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"name":"ЛИС"}`, rec.Body.String())
	rec = gameRequest(t, handler, http.MethodPost, path, validInitData(t), "", `{"name":"fox1"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusUnprocessableEntity, gameRequest(t, handler, http.MethodPost, path, "", token, `{"name":"слишком"}`).Code)
	assert.Equal(t, http.StatusUnauthorized, gameRequest(t, handler, http.MethodPost, path, "", "", `{"name":"FOX"}`).Code)
	assert.Equal(t, http.StatusNotFound, gameRequest(t, handler, http.MethodPost, path, "", "nope", `{"name":"FOX"}`).Code)

	finish := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/finish", "", token, "")
	require.Equal(t, http.StatusOK, finish.Code)
	assert.Contains(t, finish.Body.String(), `"name":"FOX1"`)
	level = me()["levels"].([]any)[0].(map[string]any)
	assert.Equal(t, float64(1), level["rank"])
	assert.Equal(t, float64(1), level["players"])
}

func TestGameTutorialShowsFirstWordOnlyOnRequest(t *testing.T) {
	st, handler, _ := newGameSite(t)
	seedFictionalGame(t, st)
	start := func(query string) map[string]any {
		rec := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/knowledge/levels/demo/runs"+query, validInitData(t), "", "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return body
	}

	assert.NotContains(t, start(""), "tutorial")
	assert.NotContains(t, start("?tutorial=0"), "tutorial")

	body := start("?tutorial=1")
	level, err := st.GameLevelBySlug(context.Background(), "knowledge", "demo")
	require.NoError(t, err)
	hint := body["tutorial"].(map[string]any)
	assert.Len(t, hint, 2)
	result := gameRequest(t, handler, http.MethodPost, "/api/miniapp/games/taps", "", body["run"].(string),
		fmt.Sprintf(`{"position":1,"char_index":%d,"elapsed_ms":%d}`, int64(hint["start"].(float64)), (int64(hint["end"].(float64))-1)*level.TypeMS))
	require.Equal(t, http.StatusOK, result.Code, result.Body.String())
	assert.Contains(t, result.Body.String(), `"points":100`)
}

func TestGameTutorialAlwaysOnlyInTestEnvironment(t *testing.T) {
	for env, always := range map[string]bool{"test": true, "production": false} {
		_, _, handler := newSite(t, env)
		rec := gameRequest(t, handler, http.MethodGet, "/app/games/knowledge", "", "", "")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, always, strings.Contains(rec.Body.String(), "data-tutorial-always"), env)
	}
}
