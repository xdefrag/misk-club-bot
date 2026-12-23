package site

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
)

// MemberChecker — минимальная проверка членства через Telegram.
type MemberChecker interface {
	GetChatMemberRole(ctx context.Context, chatID, userID int64) (telegram.ChatMember, error)
}

// MiniAppDependencies — закрытые зависимости Mini App. Секрет бота остаётся
// внутри verifier и не попадает в представления или ответы.
type MiniAppDependencies struct {
	Verifier   *InitDataVerifier
	Membership MemberChecker
	ChatID     int64
	ChannelID  int64
}

type miniAppMemberStatus string

const (
	// miniAppMember — членство подтверждено хотя бы одним ресурсом.
	miniAppMember miniAppMemberStatus = "member"
	// miniAppNonMember — все настроенные проверки успешно показали отсутствие членства.
	miniAppNonMember miniAppMemberStatus = "non_member"
	// miniAppUnavailable — членство не удалось проверить или ресурсы не настроены.
	miniAppUnavailable miniAppMemberStatus = "unavailable"
)

type miniAppMeResponse struct {
	Status                miniAppMemberStatus `json:"status"`
	Role                  telegram.MemberRole `json:"role,omitempty"`
	PersonalDataAvailable bool                `json:"personal_data_available"`
	RSVP                  *miniAppRSVPState   `json:"rsvp,omitempty"`
	// Survey — открытая анкета, Results — последние итоги; только встречи, где участник был.
	Survey  *miniAppAttendedMeeting `json:"survey,omitempty"`
	Results *miniAppAttendedMeeting `json:"results,omitempty"`
	Games   *miniAppGamesState      `json:"games,omitempty"`
}

// verifiedMiniAppUser проверяет подпись initData и сохраняет профиль при
// промахе кэша членства.
func (s *Server) verifiedMiniAppUser(r *http.Request) (VerifiedTelegramUser, error) {
	user, err := s.miniapp.Verifier.Verify(r.Header.Get("X-Telegram-Init-Data"))
	if err != nil {
		return VerifiedTelegramUser{}, err
	}
	if _, cached := s.membership.get(user.ID); cached {
		return user, nil
	}
	if err := s.store.SaveUser(r.Context(), store.ClubUser{
		TGID:      user.ID,
		Username:  user.Username,
		FirstName: user.FirstName,
		LastName:  user.LastName,
		SeenAt:    s.now().Unix(),
	}); err != nil {
		return VerifiedTelegramUser{}, err
	}
	return user, nil
}

// miniAppMe отдаёт только состояние текущего пользователя после проверки
// подписи initData и актуального членства в чате или канале.
func (s *Server) miniAppMe(w http.ResponseWriter, r *http.Request) {
	user, err := s.verifiedMiniAppUser(r)
	if err != nil {
		logx.From(r.Context()).Debug("mini_app.auth_failed", "reason", err.Error())
		s.writeMiniAppAuthError(w, r, err)
		return
	}

	status, role := s.miniAppMembership(r.Context(), user.ID)
	code := http.StatusOK
	if status == miniAppUnavailable {
		code = http.StatusServiceUnavailable
	}
	response := miniAppMeResponse{
		Status:                status,
		Role:                  role,
		PersonalDataAvailable: status == miniAppMember,
	}
	if status == miniAppMember {
		response.RSVP = s.memberRSVP(r.Context(), user.ID)
		survey, results, err := s.memberMeetings(r.Context(), user.ID)
		if err != nil {
			s.logMeetingsFailure(r.Context(), err)
		}
		response.Survey, response.Results = survey, results
		response.Games = s.memberGames(r.Context(), user.ID)
	}
	writeJSON(w, code, response)
}

// writeMiniAppAuthError различает ошибку подписи/профиля и сбой базы.
func (s *Server) writeMiniAppAuthError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrInitDataMissing) || errors.Is(err, ErrInitDataInvalid) || errors.Is(err, ErrInitDataExpired) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	logx.Fail(r.Context(), s.store, "database.request_failed", err, "operation", "save_user")
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
}

// miniAppMember проверяет членство в каждом настроенном ресурсе. Ошибка одного
// ресурса не отменяет подтверждение другого, но неопределённый статус не
// превращается в подтверждённое отсутствие членства.
func (s *Server) miniAppMember(ctx context.Context, userID int64) miniAppMemberStatus {
	status, _ := s.miniAppMembership(ctx, userID)
	return status
}

// roleRank упорядочивает роли: владелец старше администратора, тот — участника.
var roleRank = map[telegram.MemberRole]int{
	telegram.MemberRoleMember: 1,
	telegram.MemberRoleAdmin:  2,
	telegram.MemberRoleOwner:  3,
}

// miniAppMembership возвращает членство и старшую роль пользователя по всем ресурсам.
func (s *Server) miniAppMembership(ctx context.Context, userID int64) (miniAppMemberStatus, telegram.MemberRole) {
	if entry, ok := s.membership.get(userID); ok {
		return entry.status, entry.role
	}
	if s.miniapp.Membership == nil {
		logx.Fail(ctx, s.store, "mini_app.membership_not_configured",
			errors.New("telegram membership client is not configured"), "user_id", userID)
		return miniAppUnavailable, ""
	}
	type resource struct {
		id   int64
		name string
	}
	resources := make([]resource, 0, 2)
	if s.miniapp.ChatID != 0 {
		resources = append(resources, resource{id: s.miniapp.ChatID, name: "chat"})
	}
	if s.miniapp.ChannelID != 0 {
		resources = append(resources, resource{id: s.miniapp.ChannelID, name: "channel"})
	}
	if len(resources) == 0 {
		logx.Fail(ctx, s.store, "mini_app.membership_not_configured",
			errors.New("CLUB_CHAT_ID and CLUB_CHANNEL_ID are empty"), "user_id", userID)
		return miniAppUnavailable, ""
	}

	var role telegram.MemberRole
	confirmed := false
	failed := false
	for _, current := range resources {
		member, err := s.miniapp.Membership.GetChatMemberRole(ctx, current.id, userID)
		state := member.State
		if err != nil {
			logx.Fail(ctx, s.store, "mini_app.membership_lookup_failed", err,
				"resource", current.name, "user_id", userID)
			failed = true
			continue
		}
		if state != telegram.MemberStateMember && state != telegram.MemberStateLeft {
			logx.Error(ctx, "mini_app.membership_unknown_state",
				"resource", current.name, "user_id", userID)
			failed = true
			continue
		}
		if err := s.store.SaveMembershipObservation(ctx, store.MembershipObservation{
			UserID:   userID,
			Resource: current.name,
			State:    string(state),
			Source:   "lookup",
		}); err != nil {
			logx.Fail(ctx, s.store, "database.request_failed", err, "operation", "save_membership")
		}
		if state == telegram.MemberStateMember {
			confirmed = true
			if roleRank[member.Role] > roleRank[role] {
				role = member.Role
			}
		}
	}
	var status miniAppMemberStatus
	switch {
	case confirmed:
		status = miniAppMember
	case failed:
		status = miniAppUnavailable
	default:
		status = miniAppNonMember
	}
	if status != miniAppMember {
		role = ""
	}
	s.membership.set(userID, status, role)
	return status, role
}

// membershipCache кэширует окончательное членство пользователя Mini App.
type membershipCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	now     func() time.Time
	entries map[int64]membershipCacheEntry
}

type membershipCacheEntry struct {
	status  miniAppMemberStatus
	role    telegram.MemberRole
	expires time.Time
}

const (
	// membershipCacheTTL — срок жизни записи о членстве в памяти.
	membershipCacheTTL = 2 * time.Minute
	// membershipCacheMaxEntries — при превышении кэш очищается целиком.
	membershipCacheMaxEntries = 10000
)

func newMembershipCache(ttl time.Duration, now func() time.Time) *membershipCache {
	if now == nil {
		now = time.Now
	}
	return &membershipCache{ttl: ttl, now: now, entries: map[int64]membershipCacheEntry{}}
}

func (c *membershipCache) get(userID int64) (membershipCacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[userID]
	if !ok || !c.now().Before(entry.expires) {
		return membershipCacheEntry{}, false
	}
	return entry, true
}

func (c *membershipCache) set(userID int64, status miniAppMemberStatus, role telegram.MemberRole) {
	if status != miniAppMember && status != miniAppNonMember {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= membershipCacheMaxEntries {
		clear(c.entries)
	}
	c.entries[userID] = membershipCacheEntry{status: status, role: role, expires: c.now().Add(c.ttl)}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
