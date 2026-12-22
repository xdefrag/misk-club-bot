package site

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"misk-club-bot/internal/store"
)

const (
	gameKnowledge = "knowledge"
	gameBodyLimit = 4 << 10
)

type gameStartLine struct {
	Position int64  `json:"position"`
	Speaker  string `json:"speaker"`
	Text     string `json:"text"`
	HoldMS   int64  `json:"hold_ms"`
}

type gameStartResponse struct {
	Run      string          `json:"run"`
	TypeMS   int64           `json:"type_ms"`
	MaxScore int64           `json:"max_score"`
	Lines    []gameStartLine `json:"lines"`
}

type gameTapPayload struct {
	Position  *int64 `json:"position"`
	CharIndex *int64 `json:"char_index"`
}

type gameTapResponse struct {
	Hit    bool    `json:"hit"`
	Score  int64   `json:"score"`
	Points *int64  `json:"points,omitempty"`
	Start  *int64  `json:"start,omitempty"`
	End    *int64  `json:"end,omitempty"`
	Label  *string `json:"label,omitempty"`
}

type gameFinishResponse struct {
	Score       int64                 `json:"score"`
	MaxScore    int64                 `json:"max_score"`
	Hits        int64                 `json:"hits"`
	LinesTotal  int64                 `json:"lines_total"`
	Found       []string              `json:"found"`
	Leaderboard store.GameLeaderboard `json:"leaderboard"`
}

// miniAppGameLevels отдаёт список уровней с лучшим результатом игрока.
func (s *Server) miniAppGameLevels(w http.ResponseWriter, r *http.Request) {
	user, ok := s.miniappSurveyMember(w, r)
	if !ok {
		return
	}
	levels, err := s.store.GameLevels(r.Context(), gameKnowledge, user.ID)
	if err != nil {
		s.failJSON(w, r, "database.request_failed", err)
		return
	}
	if levels == nil {
		levels = []store.GameLevelSummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"levels": levels})
}

// miniAppGameStart создаёт попытку и отдаёт реплики без ответов и границ маячков.
func (s *Server) miniAppGameStart(w http.ResponseWriter, r *http.Request) {
	user, ok := s.miniappSurveyMember(w, r)
	if !ok {
		return
	}
	slug := chi.URLParam(r, "level")
	token, err := newGameRunToken()
	if err != nil {
		s.failJSON(w, r, "internal_error", err)
		return
	}
	level, lines, _, err := s.store.StartGameRun(r.Context(), gameKnowledge, slug, hashGameRunToken(token), user.ID, s.now().Unix())
	if err != nil {
		if store.ErrNoRows(err) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
			return
		}
		s.failJSON(w, r, "database.request_failed", err)
		return
	}
	response := gameStartResponse{
		Run:      token,
		TypeMS:   level.TypeMS,
		MaxScore: int64(len(lines)) * store.GamePointValue,
		Lines:    make([]gameStartLine, 0, len(lines)),
	}
	for _, line := range lines {
		response.Lines = append(response.Lines, gameStartLine{
			Position: line.Position,
			Speaker:  line.Speaker,
			Text:     line.Text,
			HoldMS:   line.EffectiveHoldMS(level),
		})
	}
	writeJSON(w, http.StatusOK, response)
}

// miniAppGameLeaderboard отдаёт первые 20 мест и свою строку отдельно.
func (s *Server) miniAppGameLeaderboard(w http.ResponseWriter, r *http.Request) {
	user, ok := s.miniappSurveyMember(w, r)
	if !ok {
		return
	}
	level, err := s.store.GameLevelBySlug(r.Context(), gameKnowledge, chi.URLParam(r, "level"))
	if err != nil {
		if store.ErrNoRows(err) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
			return
		}
		s.failJSON(w, r, "database.request_failed", err)
		return
	}
	leaderboard, err := s.store.GameLeaderboard(r.Context(), level.ID, user.ID, 20)
	if err != nil {
		s.failJSON(w, r, "database.request_failed", err)
		return
	}
	writeJSON(w, http.StatusOK, leaderboard)
}

// miniAppGameTap принимает нажатие по реплике. Авторизация — ключ попытки,
// чтобы истечение initData не обрывало начатую игру.
func (s *Server) miniAppGameTap(w http.ResponseWriter, r *http.Request) {
	tokenHash, ok := s.gameRunKey(w, r)
	if !ok {
		return
	}
	var payload gameTapPayload
	if !decodeGameJSON(w, r, &payload) {
		return
	}
	if payload.Position == nil || payload.CharIndex == nil || *payload.Position <= 0 || *payload.CharIndex < 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid_tap"})
		return
	}
	result, err := s.store.TapGameLine(r.Context(), tokenHash, *payload.Position, *payload.CharIndex, s.now().Unix())
	if err != nil {
		switch {
		case store.ErrNoRows(err):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		case errors.Is(err, store.ErrGameRunExpired):
			writeJSON(w, http.StatusGone, map[string]string{"error": "run_expired"})
		case errors.Is(err, store.ErrGameRunFinished):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "run_finished"})
		case errors.Is(err, store.ErrGameLineTapped):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "line_tapped"})
		case errors.Is(err, store.ErrGameInvalidTap):
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "invalid_tap"})
		default:
			s.failJSON(w, r, "database.request_failed", err)
		}
		return
	}
	response := gameTapResponse{Hit: result.Hit, Score: result.Score}
	if result.Hit {
		points, start, end, label := result.Points, result.Start, result.End, result.Label
		response.Points = &points
		response.Start = &start
		response.End = &end
		response.Label = &label
	}
	writeJSON(w, http.StatusOK, response)
}

// miniAppGameFinish завершает попытку и возвращает результат с таблицей.
func (s *Server) miniAppGameFinish(w http.ResponseWriter, r *http.Request) {
	tokenHash, ok := s.gameRunKey(w, r)
	if !ok {
		return
	}
	result, err := s.store.FinishGameRun(r.Context(), tokenHash, s.now().Unix())
	if err != nil {
		switch {
		case store.ErrNoRows(err):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		case errors.Is(err, store.ErrGameRunExpired):
			writeJSON(w, http.StatusGone, map[string]string{"error": "run_expired"})
		default:
			s.failJSON(w, r, "database.request_failed", err)
		}
		return
	}
	found := result.Found
	if found == nil {
		found = []string{}
	}
	writeJSON(w, http.StatusOK, gameFinishResponse{
		Score:       result.Run.Score,
		MaxScore:    result.Run.LinesTotal * store.GamePointValue,
		Hits:        result.Run.Hits,
		LinesTotal:  result.Run.LinesTotal,
		Found:       found,
		Leaderboard: result.Leaderboard,
	})
}

// gameRunKey читает ключ попытки из заголовка и хэширует его.
// Если клиент всё же прислал valid initData другого пользователя, ключ
// чужой и запрос отклоняется; просроченный initData игре не мешает.
func (s *Server) gameRunKey(w http.ResponseWriter, r *http.Request) (string, bool) {
	token := strings.TrimSpace(r.Header.Get("X-Game-Run"))
	if token == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "run_required"})
		return "", false
	}
	tokenHash := hashGameRunToken(token)
	if raw := r.Header.Get("X-Telegram-Init-Data"); raw != "" {
		if user, err := s.miniapp.Verifier.Verify(raw); err == nil {
			owner, ownerErr := s.store.GameRunUser(r.Context(), tokenHash)
			if ownerErr == nil && owner != user.ID {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
				return "", false
			}
		}
	}
	return tokenHash, true
}

func newGameRunToken() (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf[:]), nil
}

func hashGameRunToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func decodeGameJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, gameBodyLimit)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(dest); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "payload_too_large"})
			return false
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_payload"})
		return false
	}
	return true
}
