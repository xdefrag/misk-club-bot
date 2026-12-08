package site

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
)

// MemberChecker — минимальная проверка членства через Telegram.
type MemberChecker interface {
	GetChatMember(ctx context.Context, chatID, userID int64) (telegram.MemberState, error)
}

// MiniAppDependencies — закрытые зависимости Mini App. Секрет бота остаётся
// внутри verifier и не попадает в представления или ответы.
type MiniAppDependencies struct {
	Verifier   *InitDataVerifier
	Membership MemberChecker
	ChatID     int64
	ChannelID  int64
}

type miniAppMeResponse struct {
	Member                bool `json:"member"`
	PersonalDataAvailable bool `json:"personal_data_available"`
}

// miniAppMe отдаёт только состояние текущего пользователя после проверки
// подписи initData и актуального членства в чате или канале.
func (s *Server) miniAppMe(w http.ResponseWriter, r *http.Request) {
	user, err := s.miniapp.Verifier.Verify(r.Header.Get("X-Telegram-Init-Data"))
	if err != nil {
		logx.Error(r.Context(), "mini_app.auth_failed", "reason", err.Error())
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	if err := s.store.SaveUser(r.Context(), store.ClubUser{
		TGID:      user.ID,
		Username:  user.Username,
		FirstName: user.FirstName,
		LastName:  user.LastName,
		SeenAt:    time.Now().Unix(),
	}); err != nil {
		logx.Fail(r.Context(), s.store, "database.request_failed", err, "operation", "save_user")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}

	writeJSON(w, http.StatusOK, miniAppMeResponse{
		Member:                s.miniAppMember(r.Context(), user.ID),
		PersonalDataAvailable: false,
	})
}

// miniAppMember проверяет членство в каждом настроенном ресурсе. Ошибка одного
// ресурса не отменяет подтверждение другого, но сама по себе не даёт доступа.
func (s *Server) miniAppMember(ctx context.Context, userID int64) bool {
	if s.miniapp.Membership == nil {
		logx.Fail(ctx, s.store, "mini_app.membership_not_configured",
			errors.New("telegram membership client is not configured"), "user_id", userID)
		return false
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
		return false
	}

	member := false
	for _, current := range resources {
		state, err := s.miniapp.Membership.GetChatMember(ctx, current.id, userID)
		if err != nil {
			logx.Fail(ctx, s.store, "mini_app.membership_lookup_failed", err,
				"resource", current.name, "user_id", userID)
			continue
		}
		if state != telegram.MemberStateMember && state != telegram.MemberStateLeft {
			logx.Error(ctx, "mini_app.membership_unknown_state",
				"resource", current.name, "user_id", userID)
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
			member = true
		}
	}
	return member
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
