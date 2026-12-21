package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"misk-club-bot/internal/logx"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

// Telegram — отправка сообщений и данные Telegram, нужные боту.
type Telegram interface {
	SendMessage(ctx context.Context, chatID int64, text string, markup telegram.Markup) (telegram.SentMessage, error)
	SendPhoto(ctx context.Context, chatID int64, photo telegram.Photo, caption string) (telegram.SentMessage, error)
	EditMessageText(ctx context.Context, chatID, messageID int64, text string, markup telegram.Markup) error
	EditMessageCaption(ctx context.Context, chatID, messageID int64, caption string) error
	EditMessageMedia(ctx context.Context, chatID, messageID int64, photo telegram.Photo, caption string) error
	DeleteMessage(ctx context.Context, chatID, messageID int64) error
	AnswerCallbackQuery(ctx context.Context, callbackID string) error
	GetChatAdministrators(ctx context.Context, chatID int64) ([]int64, error)
	GetChatMember(ctx context.Context, chatID, userID int64) (telegram.MemberState, error)
	DownloadFile(ctx context.Context, fileID string) ([]byte, error)
	SendPoll(ctx context.Context, chatID int64, question string, options []string) (telegram.SentMessage, error)
	StopPoll(ctx context.Context, chatID, messageID int64) error
	PinChatMessage(ctx context.Context, chatID, messageID int64) error
	SendGroupURLMessage(ctx context.Context, chatID int64, text, buttonText, url string) (telegram.SentMessage, error)
}

// Service обрабатывает обновления Telegram.
type Service struct {
	store         *store.Store
	texts         *texts.Texts
	tg            Telegram
	clubChatID    int64
	clubChannelID int64
	env           string
	admins        *adminCache
	now           func() time.Time
	botUsername   string
	// telegramGate сериализует обращения к Telegram: processStored держит
	// блокировку на одно обновление, RunSchedulerOnce — на весь проход.
	// Вложенные захваты внутри этих путей запрещены.
	telegramGate sync.Mutex
	pruneMu      sync.Mutex
	lastPrune    time.Time
	buttonMu     sync.Mutex
	buttons      map[string]buttonCacheEntry
}

const (
	// buttonCacheTTL — срок кэширования текстов кнопок меню.
	buttonCacheTTL = time.Minute
	// buttonCacheMaxEntries ограничивает размер кэша кнопок.
	buttonCacheMaxEntries = 256
)

type buttonCacheEntry struct {
	text    string
	expires time.Time
}

// Options — зависимости и настройки службы бота.
type Options struct {
	Store         *store.Store
	Texts         *texts.Texts
	Telegram      Telegram
	ClubChatID    int64
	ClubChannelID int64
	Env           string
	BotUsername   string
	Now           func() time.Time
}

// New создаёт службу бота.
func New(opts Options) *Service {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Service{
		store:         opts.Store,
		texts:         opts.Texts,
		tg:            opts.Telegram,
		clubChatID:    opts.ClubChatID,
		clubChannelID: opts.ClubChannelID,
		env:           opts.Env,
		botUsername:   opts.BotUsername,
		admins:        newAdminCache(5*time.Minute, now),
		now:           now,
		buttons:       map[string]buttonCacheEntry{},
	}
}

// Install подключает обработчики к клиенту Telegram.
func (s *Service) Install(client *telegram.Client) {
	client.SetErrorHandler(s.onPollingError)
	client.SetDebugHandler(func(method, payload string) {
		ctx := logx.With(context.Background(), logx.From(context.Background()).With("request_id", "telegram"))
		logx.From(ctx).Debug("telegram.request", "method", method, "payload", payload)
	})
	client.SetDefaultHandler(s.handleDefault)
	client.RegisterHandlerMatchFunc(func(u *models.Update) bool {
		return u.Message != nil || u.CallbackQuery != nil || u.ChatMember != nil
	}, s.HandleUpdate)
}

func (s *Service) onPollingError(err error) {
	ctx := logx.With(context.Background(), logx.From(context.Background()).With("request_id", "telegram"))
	if errors.Is(err, tgbot.ErrorUnauthorized) || errors.Is(err, tgbot.ErrorForbidden) {
		logx.Fail(ctx, s.store, "telegram.polling_failed", err)
		return
	}
	logx.From(ctx).Debug("telegram.polling_retry", "error", err.Error())
}

func (s *Service) handleDefault(ctx context.Context, u *models.Update) {
	// Обновления остальных типов тоже проходят через общий конвейер:
	// сохраняются в inbound_update и получают request_id tg-<update_id>.
	s.HandleUpdate(ctx, u)
}

// HandleUpdate сохраняет обновление и обрабатывает его ровно один раз.
func (s *Service) HandleUpdate(ctx context.Context, u *models.Update) {
	ctx = s.requestContext(ctx, u)
	types := updateTypes(u)
	logx.From(ctx).Debug("update.received", "update_id", u.ID, "types", strings.Join(types, ","))

	payload, err := json.Marshal(u)
	if err != nil {
		logx.Fail(ctx, s.store, "database.request_failed", err, "operation", "marshal_update")
		return
	}
	fresh, err := s.store.AcceptUpdate(ctx, u.ID, strings.Join(types, ","), payload)
	if err != nil {
		logx.Fail(ctx, s.store, "database.request_failed", err, "operation", "accept_update")
		return
	}
	if !fresh {
		return
	}
	s.processStored(ctx, u)
}

// pendingUpdateMaxAge — после этого срока прерванное обновление при старте
// не обрабатывается, а помечается expired.
const pendingUpdateMaxAge = 10 * time.Minute

// ProcessPending повторно обрабатывает обновления, оставшиеся после перезапуска.
func (s *Service) ProcessPending(ctx context.Context) error {
	expired, err := s.store.ExpireUpdates(ctx, s.now().Add(-pendingUpdateMaxAge).Unix())
	if err != nil {
		return err
	}
	if expired > 0 {
		logx.From(ctx).Info("update.expired", "count", expired)
	}
	pending, err := s.store.PendingUpdates(ctx)
	if err != nil {
		return err
	}
	for _, record := range pending {
		var u models.Update
		if err := json.Unmarshal(record.Payload, &u); err != nil {
			if id := logx.Fail(ctx, s.store, "update.processing_failed", err, "update_id", record.UpdateID); id != 0 {
				_ = s.store.FinishUpdate(ctx, record.UpdateID, "failed", id)
			}
			continue
		}
		s.processStored(s.requestContext(ctx, &u), &u)
	}
	return nil
}

type updateIDKey struct{}

func (s *Service) requestContext(ctx context.Context, u *models.Update) context.Context {
	ctx = context.WithValue(ctx, updateIDKey{}, u.ID)
	logger := logx.From(ctx).With("request_id", fmt.Sprintf("tg-%d", u.ID))
	return logx.With(ctx, logger)
}

func updateIDFromContext(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(updateIDKey{}).(int64)
	return id, ok
}

// processStored обрабатывает одно сохранённое обновление. Ошибка обработчика
// журналируется здесь один раз; в тестовом окружении её текст добавляется к
// общему сообщению пользователю.
func (s *Service) processStored(ctx context.Context, u *models.Update) {
	s.telegramGate.Lock()
	defer s.telegramGate.Unlock()
	// Остановка процесса: не начинаем обработку, если контекст отменён ещё до
	// входа в критическую секцию. Запись остаётся new для ProcessPending.
	if ctx.Err() != nil {
		return
	}
	// Обработка одного обновления, уже сохранённого в базе, должна завершиться
	// и записать состояние даже при остановке процесса.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), backgroundActionTimeout)
	defer cancel()
	err := s.processSafely(ctx, u)
	if err != nil {
		id := logx.Fail(ctx, s.store, "update.processing_failed", err, "update_id", u.ID)
		if finishErr := s.store.FinishUpdate(ctx, u.ID, "failed", id); finishErr != nil {
			logx.Fail(ctx, s.store, "database.request_failed", finishErr, "operation", "finish_update")
		}
		if chatID := updateAuthorChatID(u); chatID != 0 {
			s.sendCommonErrorCause(ctx, chatID, err)
		}
		return
	}
	if err := s.store.FinishUpdate(ctx, u.ID, "done", 0); err != nil {
		logx.Fail(ctx, s.store, "database.request_failed", err, "operation", "finish_update")
	}
}

// updateAuthorChatID возвращает личный чат автора обновления, если он известен.
func updateAuthorChatID(u *models.Update) int64 {
	if u.Message != nil && u.Message.Chat.Type == models.ChatTypePrivate {
		return u.Message.Chat.ID
	}
	if u.CallbackQuery != nil && u.CallbackQuery.From.ID != 0 {
		return u.CallbackQuery.From.ID
	}
	return 0
}

func (s *Service) processSafely(ctx context.Context, u *models.Update) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = fmt.Errorf("panic: %v", value)
		}
	}()
	switch {
	case u.Message != nil:
		return s.handleMessage(ctx, u.Message)
	case u.CallbackQuery != nil:
		return s.handleCallback(ctx, u.CallbackQuery)
	case u.ChatMember != nil:
		return s.handleChatMember(ctx, u.ChatMember)
	case u.MyChatMember != nil:
		return s.handleMyChatMember(ctx, u.MyChatMember)
	case u.Poll != nil:
		return s.handlePoll(ctx, u.Poll)
	case u.PollAnswer != nil:
		return s.handlePollAnswer(ctx, u.PollAnswer)
	default:
		logx.From(ctx).Debug("update.ignored", "update_id", u.ID, "types", updateTypes(u))
		return nil
	}
}

func (s *Service) handleChatMember(ctx context.Context, update *models.ChatMemberUpdated) error {
	resource := ""
	switch update.Chat.ID {
	case s.clubChatID:
		resource = "chat"
	case s.clubChannelID:
		resource = "channel"
	}
	if resource == "" {
		logx.From(ctx).Debug("membership.foreign_chat", "chat_id", update.Chat.ID)
		return nil
	}
	member := chatMemberUser(update.NewChatMember)
	if member == nil {
		return nil
	}
	if err := s.store.SaveUser(ctx, s.clubUser(*member)); err != nil {
		return fmt.Errorf("save user: %w", err)
	}
	state := membershipState(update.NewChatMember)
	oldState := membershipState(update.OldChatMember)
	if state != "member" && state != "left" {
		logx.From(ctx).Debug("membership.unknown_state", "user_id", member.ID, "resource", resource)
		return nil
	}
	who := actorFromUser(*member)
	now := s.now().Unix()

	if state == "member" {
		obs := store.MembershipObservation{
			UserID:   member.ID,
			Resource: resource,
			State:    state,
			Source:   "event",
		}
		audit := auditEntry(who, "application.closed_membership", "application", 0, map[string]any{"resource": resource})
		audit.ActorType = "system"
		closed, err := s.store.CloseActiveApplicationMembership(ctx, member.ID, obs, now, audit)
		if err != nil {
			return fmt.Errorf("close application by membership: %w", err)
		}
		if closed {
			logx.From(ctx).Info("application.closed_membership", "user_id", member.ID, "resource", resource)
		}
		if resource == "chat" && oldState != "member" {
			s.welcomeMember(ctx, *member, who)
		}
	} else {
		if err := s.store.SaveMembershipObservation(ctx, store.MembershipObservation{
			UserID:   member.ID,
			Resource: resource,
			State:    state,
			Source:   "event",
		}); err != nil {
			return fmt.Errorf("save membership observation: %w", err)
		}
	}
	logx.From(ctx).Debug("membership.observed", "user_id", member.ID, "resource", resource, "state", state)
	return nil
}

// membershipState применяет правило проекта: всё кроме left/banned — членство.
func membershipState(member models.ChatMember) string {
	switch member.Type {
	case models.ChatMemberTypeLeft, models.ChatMemberTypeBanned:
		return "left"
	case models.ChatMemberTypeOwner, models.ChatMemberTypeAdministrator,
		models.ChatMemberTypeMember, models.ChatMemberTypeRestricted:
		return "member"
	default:
		return "unknown"
	}
}

// welcomeMember фиксирует шаблон и отправляет приветствие в клубный чат.
// Ошибка отправки не отменяет членство и закрытие заявки.
func (s *Service) welcomeMember(ctx context.Context, member models.User, who actor) {
	welcome, ok := s.render(ctx, "welcome", map[string]any{"Name": who.Name})
	if !ok {
		return
	}
	audit := auditEntry(who, "application.welcome_rendered", "user", member.ID,
		mergeTemplate(map[string]any{"resource": "chat"}, welcome))
	audit.ActorType = "system"
	if err := s.store.RecordAudit(ctx, audit); err != nil {
		logx.Fail(ctx, s.store, "database.request_failed", err, "operation", "record_welcome")
		return
	}
	if _, err := s.tg.SendMessage(ctx, s.clubChatID, welcome.Text, telegram.Markup{}); err != nil {
		logx.Fail(ctx, s.store, "application.welcome_failed", err, "user_id", member.ID)
		return
	}
	logx.From(ctx).Info("application.welcome_sent", "user_id", member.ID)
}

func (s *Service) handleMyChatMember(ctx context.Context, update *models.ChatMemberUpdated) error {
	chat := update.Chat
	logx.From(ctx).Info("telegram.chat_member",
		"chat_id", chat.ID,
		"chat_type", string(chat.Type),
		"status", string(update.NewChatMember.Type),
	)
	return nil
}

func chatMemberUser(member models.ChatMember) *models.User {
	switch member.Type {
	case models.ChatMemberTypeOwner:
		if member.Owner != nil {
			return member.Owner.User
		}
	case models.ChatMemberTypeAdministrator:
		if member.Administrator != nil {
			return &member.Administrator.User
		}
	case models.ChatMemberTypeMember:
		if member.Member != nil {
			return member.Member.User
		}
	case models.ChatMemberTypeRestricted:
		if member.Restricted != nil {
			return member.Restricted.User
		}
	case models.ChatMemberTypeLeft:
		if member.Left != nil {
			return member.Left.User
		}
	case models.ChatMemberTypeBanned:
		if member.Banned != nil {
			return member.Banned.User
		}
	}
	return nil
}

func updateTypes(u *models.Update) []string {
	var types []string
	if u.Message != nil {
		types = append(types, "message")
	}
	if u.CallbackQuery != nil {
		types = append(types, "callback_query")
	}
	if u.ChatMember != nil {
		types = append(types, "chat_member")
	}
	if u.MyChatMember != nil {
		types = append(types, "my_chat_member")
	}
	if u.Poll != nil {
		types = append(types, "poll")
	}
	if u.PollAnswer != nil {
		types = append(types, "poll_answer")
	}
	if len(types) == 0 {
		types = append(types, "other")
	}
	return types
}

type actor struct {
	ID   int64
	Name string
}

func actorFromUser(user models.User) actor {
	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if name == "" {
		name = user.Username
	}
	if name == "" {
		name = fmt.Sprintf("%d", user.ID)
	}
	return actor{ID: user.ID, Name: name}
}

func (s *Service) clubUser(user models.User) store.ClubUser {
	return store.ClubUser{
		TGID:      user.ID,
		Username:  user.Username,
		FirstName: user.FirstName,
		LastName:  user.LastName,
		SeenAt:    s.now().Unix(),
	}
}

// isAdmin проверяет права в чате и канале клуба.
func (s *Service) isAdmin(ctx context.Context, userID int64) (bool, error) {
	var resources []int64
	if s.clubChatID != 0 {
		resources = append(resources, s.clubChatID)
	}
	if s.clubChannelID != 0 {
		resources = append(resources, s.clubChannelID)
	}
	if len(resources) == 0 {
		return false, nil
	}
	for _, chatID := range resources {
		ids, err := s.admins.administrators(ctx, chatID, s.tg)
		if err != nil {
			return false, err
		}
		if slices.Contains(ids, userID) {
			return true, nil
		}
	}
	return false, nil
}

type adminCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	now     func() time.Time
	entries map[int64]adminEntry
}

type adminEntry struct {
	ids     []int64
	expires time.Time
}

func newAdminCache(ttl time.Duration, now func() time.Time) *adminCache {
	return &adminCache{ttl: ttl, now: now, entries: map[int64]adminEntry{}}
}

func (c *adminCache) administrators(ctx context.Context, chatID int64, tg Telegram) ([]int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry, ok := c.entries[chatID]; ok && c.now().Before(entry.expires) {
		return entry.ids, nil
	}
	ids, err := tg.GetChatAdministrators(ctx, chatID)
	if err != nil {
		return nil, err
	}
	c.entries[chatID] = adminEntry{ids: ids, expires: c.now().Add(c.ttl)}
	return ids, nil
}
