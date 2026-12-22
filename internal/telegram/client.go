// Package telegram оборачивает Telegram Bot API и проверяет среду отправки.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Button — кнопка инлайн-клавиатуры. Data задаёт callback, URL — обычную ссылку.
type Button struct {
	Text string
	Data string
	URL  string
}

// InlineKeyboard — инлайн-клавиатура.
type InlineKeyboard struct {
	Rows [][]Button
}

// ReplyKeyboard — клавиатура ответа.
type ReplyKeyboard struct {
	Rows [][]string
}

// Markup — разметка сообщения.
type Markup struct {
	Inline *InlineKeyboard
	Reply  *ReplyKeyboard
	// RemoveReply убирает клавиатуру ответа, оставшуюся от прошлых сообщений.
	RemoveReply bool
}

// Photo — изображение для отправки или ссылка на уже загруженный файл.
type Photo struct {
	Data     []byte
	Filename string
	FileID   string
}

// SentMessage — результат отправки сообщения.
type SentMessage struct {
	ID     int64
	FileID string
	PollID string
}

// MemberState — подтверждённое состояние членства в клубном ресурсе.
type MemberState string

const (
	// MemberStateMember — пользователь состоит в ресурсе.
	MemberStateMember MemberState = "member"
	// MemberStateLeft — пользователь вышел или заблокирован.
	MemberStateLeft MemberState = "left"
)

// GuardError — запрещённая среда отправки.
type GuardError struct {
	ChatID    int64
	Operation string
}

func (e *GuardError) Error() string {
	return fmt.Sprintf("telegram: %s rejected for chat %d by environment guard", e.Operation, e.ChatID)
}

// Client — обёртка над ботом.
type Client struct {
	api           *tgbot.Bot
	token         string
	clubChatID    int64
	clubChannelID int64
	webhookSecret string
	guardReporter func(ctx context.Context, chatID int64, operation string)
	httpClient    *http.Client

	errorHandler   func(error)
	debugHandler   func(method, payload string)
	defaultHandler func(ctx context.Context, update *models.Update)
}

// allowedUpdateTypes — типы обновлений, на которые подписан бот.
var allowedUpdateTypes = []string{
	string(models.AllowedUpdateMessage),
	string(models.AllowedUpdateCallbackQuery),
	string(models.AllowedUpdateChatMember),
	string(models.AllowedUpdateMyChatMember),
	string(models.AllowedUpdatePoll),
	string(models.AllowedUpdatePollAnswer),
}

// New создаёт клиента с подпиской на обновления message, callback_query,
// chat_member, my_chat_member, poll и poll_answer.
// webhookSecret задаёт secret_token для приёма обновлений по webhook;
// при long polling он не используется. debug включает подробный разбор
// запросов библиотекой только при MISK_LOG_LEVEL=debug.
func New(token string, clubChatID, clubChannelID int64, webhookSecret string, debug bool, guardReporter func(ctx context.Context, chatID int64, operation string)) (*Client, error) {
	c := &Client{token: token, clubChatID: clubChatID, clubChannelID: clubChannelID, webhookSecret: webhookSecret, guardReporter: guardReporter, httpClient: &http.Client{Timeout: downloadTimeout}}
	opts := []tgbot.Option{
		tgbot.WithAllowedUpdates(tgbot.AllowedUpdates{
			models.AllowedUpdateMessage,
			models.AllowedUpdateCallbackQuery,
			models.AllowedUpdateChatMember,
			models.AllowedUpdateMyChatMember,
			models.AllowedUpdatePoll,
			models.AllowedUpdatePollAnswer,
		}),
		// Секрет дополнительно передаётся библиотеке: guardWebhook в main.go
		// уже проверяет его до разбора тела запроса, это дублирование безопасно.
		tgbot.WithWebhookSecretToken(webhookSecret),
		tgbot.WithNotAsyncHandlers(),
		tgbot.WithWorkers(1),
		tgbot.WithErrorsHandler(func(err error) {
			if c.errorHandler != nil {
				c.errorHandler(err)
			}
		}),
		tgbot.WithDebugHandler(func(format string, args ...any) {
			if c.debugHandler == nil {
				return
			}
			msg := fmt.Sprintf(format, args...)
			if strings.HasPrefix(msg, "request url: ") {
				rest := strings.TrimPrefix(msg, "request url: ")
				parts := strings.SplitN(rest, ", payload: ", 2)
				url := parts[0]
				payload := ""
				if len(parts) == 2 {
					payload = parts[1]
				}
				method := path.Base(strings.SplitN(url, "?", 2)[0])
				c.debugHandler(method, redactPayload(payload))
				return
			}
			c.debugHandler("", "<redacted>")
		}),
		tgbot.WithDefaultHandler(func(ctx context.Context, _ *tgbot.Bot, update *models.Update) {
			if c.defaultHandler != nil {
				c.defaultHandler(ctx, update)
			}
		}),
	}
	if debug {
		opts = append(opts, tgbot.WithDebug())
	}
	api, err := tgbot.New(token, opts...)
	if err != nil {
		return nil, c.redact(err)
	}
	c.api = api
	return c, nil
}

// SetErrorHandler задаёт обработчик ошибок опроса.
func (c *Client) SetErrorHandler(h func(error)) { c.errorHandler = h }

// SetDebugHandler задаёт обработчик отладочных сообщений.
func (c *Client) SetDebugHandler(h func(method, payload string)) { c.debugHandler = h }

// SetDefaultHandler задаёт обработчик обновлений без совпадения.
func (c *Client) SetDefaultHandler(h func(ctx context.Context, update *models.Update)) {
	c.defaultHandler = h
}

// RegisterHandlerMatchFunc регистрирует обработчик обновлений.
func (c *Client) RegisterHandlerMatchFunc(match func(*models.Update) bool, h func(ctx context.Context, update *models.Update)) {
	c.api.RegisterHandlerMatchFunc(match, func(ctx context.Context, _ *tgbot.Bot, update *models.Update) {
		h(ctx, update)
	})
}

// Start запускает long polling.
func (c *Client) Start(ctx context.Context) {
	c.api.Start(ctx)
}

// StartWebhook запускает обработку обновлений, принятых по webhook.
func (c *Client) StartWebhook(ctx context.Context) {
	c.api.StartWebhook(ctx)
}

// WebhookHandler отдаёт HTTP-обработчик обновлений Telegram.
func (c *Client) WebhookHandler() http.HandlerFunc {
	return c.api.WebhookHandler()
}

// SetWebhook регистрирует публичный адрес приёма обновлений.
func (c *Client) SetWebhook(ctx context.Context, url string) error {
	_, err := c.api.SetWebhook(ctx, &tgbot.SetWebhookParams{
		URL:            url,
		SecretToken:    c.webhookSecret,
		AllowedUpdates: allowedUpdateTypes,
	})
	return c.redact(err)
}

// DeleteWebhook снимает webhook, чтобы long polling не получал конфликт.
func (c *Client) DeleteWebhook(ctx context.Context) error {
	_, err := c.api.DeleteWebhook(ctx, &tgbot.DeleteWebhookParams{})
	return c.redact(err)
}

// GetMe возвращает имя бота.
func (c *Client) GetMe(ctx context.Context) (string, error) {
	me, err := c.api.GetMe(ctx)
	if err != nil {
		return "", c.redact(err)
	}
	return me.Username, nil
}

// allowed проверяет, разрешена ли отправка в чат.
func (c *Client) allowed(chatID int64) bool {
	return chatID > 0 || chatID == c.clubChatID || chatID == c.clubChannelID
}

func (c *Client) guard(ctx context.Context, chatID int64, operation string) error {
	if c.allowed(chatID) {
		return nil
	}
	if c.guardReporter != nil {
		c.guardReporter(ctx, chatID, operation)
	}
	return &GuardError{ChatID: chatID, Operation: operation}
}

// guardClubChat разрешает действие только в настроенном клубном чате.
func (c *Client) guardClubChat(ctx context.Context, chatID int64, operation string) error {
	if c.clubChatID != 0 && chatID == c.clubChatID {
		return nil
	}
	if c.guardReporter != nil {
		c.guardReporter(ctx, chatID, operation)
	}
	return &GuardError{ChatID: chatID, Operation: operation}
}

// SendMessage отправляет текст.
func (c *Client) SendMessage(ctx context.Context, chatID int64, text string, markup Markup) (SentMessage, error) {
	if err := c.guard(ctx, chatID, "send_message"); err != nil {
		return SentMessage{}, err
	}
	msg, err := c.api.SendMessage(ctx, &tgbot.SendMessageParams{
		ChatID:      chatID,
		Text:        text,
		ReplyMarkup: replyMarkup(markup),
	})
	if err != nil {
		return SentMessage{}, c.redact(err)
	}
	return SentMessage{ID: int64(msg.ID)}, nil
}

// SendPoll отправляет открытый опрос только в настроенный клубный чат.
func (c *Client) SendPoll(ctx context.Context, chatID int64, question string, options []string) (SentMessage, error) {
	if err := c.guardClubChat(ctx, chatID, "send_poll"); err != nil {
		return SentMessage{}, err
	}
	inputs := make([]models.InputPollOption, 0, len(options))
	for _, option := range options {
		inputs = append(inputs, models.InputPollOption{Text: option})
	}
	anonymous := false
	msg, err := c.api.SendPoll(ctx, &tgbot.SendPollParams{
		ChatID:                chatID,
		Question:              question,
		Options:               inputs,
		IsAnonymous:           &anonymous,
		AllowsMultipleAnswers: false,
		AllowsRevoting:        true,
	})
	if err != nil {
		return SentMessage{}, c.redact(err)
	}
	pollID := ""
	if msg.Poll != nil {
		pollID = msg.Poll.ID
	}
	return SentMessage{ID: int64(msg.ID), PollID: pollID}, nil
}

// StopPoll закрывает опрос в настроенном клубном чате.
func (c *Client) StopPoll(ctx context.Context, chatID, messageID int64) error {
	if err := c.guardClubChat(ctx, chatID, "stop_poll"); err != nil {
		return err
	}
	_, err := c.api.StopPoll(ctx, &tgbot.StopPollParams{
		ChatID:    chatID,
		MessageID: int(messageID),
	})
	return c.redact(err)
}

// PinChatMessage закрепляет сообщение в настроенном клубном чате с уведомлением.
func (c *Client) PinChatMessage(ctx context.Context, chatID, messageID int64) error {
	if err := c.guardClubChat(ctx, chatID, "pin_chat_message"); err != nil {
		return err
	}
	_, err := c.api.PinChatMessage(ctx, &tgbot.PinChatMessageParams{
		ChatID:              chatID,
		MessageID:           int(messageID),
		DisableNotification: false,
	})
	return c.redact(err)
}

// SendGroupURLMessage отправляет сообщение с обычной URL-кнопкой в клубный чат.
// Кнопка web_app недоступна в группах, поэтому для Direct Link используется URL.
func (c *Client) SendGroupURLMessage(ctx context.Context, chatID int64, text, buttonText, url string) (SentMessage, error) {
	if err := c.guardClubChat(ctx, chatID, "send_group_url_message"); err != nil {
		return SentMessage{}, err
	}
	msg, err := c.api.SendMessage(ctx, &tgbot.SendMessageParams{
		ChatID: chatID,
		Text:   text,
		ReplyMarkup: models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{
			{Text: buttonText, URL: url},
		}}},
	})
	if err != nil {
		return SentMessage{}, c.redact(err)
	}
	return SentMessage{ID: int64(msg.ID)}, nil
}

// SendPhoto отправляет фото с подписью.
func (c *Client) SendPhoto(ctx context.Context, chatID int64, photo Photo, caption string) (SentMessage, error) {
	if err := c.guard(ctx, chatID, "send_photo"); err != nil {
		return SentMessage{}, err
	}
	msg, err := c.api.SendPhoto(ctx, &tgbot.SendPhotoParams{
		ChatID:    chatID,
		Photo:     inputFile(photo),
		Caption:   caption,
		ParseMode: models.ParseModeHTML,
	})
	if err != nil {
		return SentMessage{}, c.redact(err)
	}
	return SentMessage{ID: int64(msg.ID), FileID: largestPhoto(msg.Photo)}, nil
}

// EditMessageText изменяет текст сообщения.
func (c *Client) EditMessageText(ctx context.Context, chatID, messageID int64, text string, markup Markup) error {
	if err := c.guard(ctx, chatID, "edit_message_text"); err != nil {
		return err
	}
	_, err := c.api.EditMessageText(ctx, &tgbot.EditMessageTextParams{
		ChatID:      chatID,
		MessageID:   int(messageID),
		Text:        text,
		ReplyMarkup: replyMarkup(markup),
	})
	return c.redact(err)
}

// EditMessageCaption изменяет подпись сообщения.
func (c *Client) EditMessageCaption(ctx context.Context, chatID, messageID int64, caption string) error {
	if err := c.guard(ctx, chatID, "edit_message_caption"); err != nil {
		return err
	}
	_, err := c.api.EditMessageCaption(ctx, &tgbot.EditMessageCaptionParams{
		ChatID:    chatID,
		MessageID: int(messageID),
		Caption:   caption,
		ParseMode: models.ParseModeHTML,
	})
	return c.redact(err)
}

// EditMessageMedia заменяет изображение и подпись сообщения.
func (c *Client) EditMessageMedia(ctx context.Context, chatID, messageID int64, photo Photo, caption string) error {
	if err := c.guard(ctx, chatID, "edit_message_media"); err != nil {
		return err
	}
	media := &models.InputMediaPhoto{Caption: caption, ParseMode: models.ParseModeHTML}
	if photo.FileID != "" {
		media.Media = photo.FileID
	} else {
		media.Media = "attach://" + photoName(photo)
		media.MediaAttachment = bytes.NewReader(photo.Data)
	}
	_, err := c.api.EditMessageMedia(ctx, &tgbot.EditMessageMediaParams{
		ChatID:    chatID,
		MessageID: int(messageID),
		Media:     media,
	})
	return c.redact(err)
}

// DeleteMessage удаляет сообщение.
func (c *Client) DeleteMessage(ctx context.Context, chatID, messageID int64) error {
	if err := c.guard(ctx, chatID, "delete_message"); err != nil {
		return err
	}
	_, err := c.api.DeleteMessage(ctx, &tgbot.DeleteMessageParams{ChatID: chatID, MessageID: int(messageID)})
	return c.redact(err)
}

// AnswerCallbackQuery отвечает на нажатие кнопки.
func (c *Client) AnswerCallbackQuery(ctx context.Context, callbackID string) error {
	_, err := c.api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: callbackID})
	return c.redact(err)
}

// MemberRole — роль пользователя в клубном чате или канале.
type MemberRole string

const (
	// MemberRoleOwner — создатель ресурса.
	MemberRoleOwner MemberRole = "owner"
	// MemberRoleAdmin — администратор ресурса.
	MemberRoleAdmin MemberRole = "admin"
	// MemberRoleMember — обычный участник, в том числе с ограничениями.
	MemberRoleMember MemberRole = "member"
)

// ChatMember — членство и роль пользователя; у вышедших роль пустая.
type ChatMember struct {
	State MemberState
	Role  MemberRole
}

// GetChatMember проверяет членство пользователя в клубном чате или канале.
// Любое состояние кроме left/banned считается членством по правилам проекта.
func (c *Client) GetChatMember(ctx context.Context, chatID, userID int64) (MemberState, error) {
	member, err := c.GetChatMemberRole(ctx, chatID, userID)
	return member.State, err
}

// GetChatMemberRole возвращает членство и роль пользователя в клубном чате или канале.
func (c *Client) GetChatMemberRole(ctx context.Context, chatID, userID int64) (ChatMember, error) {
	if chatID != c.clubChatID && chatID != c.clubChannelID {
		if c.guardReporter != nil {
			c.guardReporter(ctx, chatID, "get_chat_member")
		}
		return ChatMember{}, &GuardError{ChatID: chatID, Operation: "get_chat_member"}
	}
	member, err := c.api.GetChatMember(ctx, &tgbot.GetChatMemberParams{ChatID: chatID, UserID: userID})
	if err != nil {
		return ChatMember{}, c.redact(err)
	}
	switch member.Type {
	case models.ChatMemberTypeLeft, models.ChatMemberTypeBanned:
		return ChatMember{State: MemberStateLeft}, nil
	case models.ChatMemberTypeOwner:
		return ChatMember{State: MemberStateMember, Role: MemberRoleOwner}, nil
	case models.ChatMemberTypeAdministrator:
		return ChatMember{State: MemberStateMember, Role: MemberRoleAdmin}, nil
	default:
		return ChatMember{State: MemberStateMember, Role: MemberRoleMember}, nil
	}
}

// GetChatAdministrators возвращает идентификаторы администраторов.
func (c *Client) GetChatAdministrators(ctx context.Context, chatID int64) ([]int64, error) {
	if err := c.guard(ctx, chatID, "get_chat_administrators"); err != nil {
		return nil, err
	}
	members, err := c.api.GetChatAdministrators(ctx, &tgbot.GetChatAdministratorsParams{ChatID: chatID})
	if err != nil {
		return nil, c.redact(err)
	}
	ids := make([]int64, 0, len(members))
	for _, member := range members {
		switch member.Type {
		case models.ChatMemberTypeOwner:
			if member.Owner != nil && member.Owner.User != nil {
				ids = append(ids, member.Owner.User.ID)
			}
		case models.ChatMemberTypeAdministrator:
			if member.Administrator != nil {
				ids = append(ids, member.Administrator.User.ID)
			}
		}
	}
	return ids, nil
}

const (
	// downloadTimeout ограничивает скачивание файла из Telegram.
	downloadTimeout = 30 * time.Second
	// maxDownloadSize — лимит Bot API на размер скачиваемого файла (20 МиБ).
	maxDownloadSize = 20 << 20
)

// DownloadFile скачивает файл Telegram.
func (c *Client) DownloadFile(ctx context.Context, fileID string) ([]byte, error) {
	file, err := c.api.GetFile(ctx, &tgbot.GetFileParams{FileID: fileID})
	if err != nil {
		return nil, c.redact(err)
	}
	if file.FileSize > maxDownloadSize {
		return nil, c.redact(fmt.Errorf("download file: size %d exceeds limit %d", file.FileSize, maxDownloadSize))
	}
	return c.downloadURL(ctx, c.api.FileDownloadLink(file))
}

func (c *Client) downloadURL(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, c.redact(err)
	}
	client := c.httpClient
	if client == nil {
		client = &http.Client{Timeout: downloadTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, c.redact(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, c.redact(fmt.Errorf("download file: status %s", resp.Status))
	}
	if resp.ContentLength > maxDownloadSize {
		return nil, c.redact(fmt.Errorf("download file: size %d exceeds limit %d", resp.ContentLength, maxDownloadSize))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadSize+1))
	if err != nil {
		return nil, c.redact(err)
	}
	if len(data) > maxDownloadSize {
		return nil, c.redact(fmt.Errorf("download file: size exceeds limit %d", maxDownloadSize))
	}
	return data, nil
}

type redactedError struct {
	err     error
	message string
}

func (e *redactedError) Error() string { return e.message }

func (e *redactedError) Unwrap() error { return e.err }

// Redacted сообщает, что текст ошибки уже очищен от токена.
func (e *redactedError) Redacted() bool { return true }

func (c *Client) redact(err error) error {
	if err == nil {
		return nil
	}
	message := err.Error()
	if c.token != "" {
		message = strings.ReplaceAll(message, c.token, "***")
	}
	return &redactedError{err: err, message: message}
}

func redactPayload(payload string) string {
	var value any
	decoder := json.NewDecoder(strings.NewReader(payload))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return "<redacted>"
	}
	redactValue(value)
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "<redacted>"
	}
	return strings.TrimSpace(buf.String())
}

func redactValue(value any) {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			switch strings.ToLower(key) {
			case "text", "caption", "question", "explanation":
				typed[key] = "<redacted>"
			default:
				redactValue(item)
			}
		}
	case []any:
		for _, item := range typed {
			redactValue(item)
		}
	}
}

func inputFile(photo Photo) models.InputFile {
	if photo.FileID != "" {
		return &models.InputFileString{Data: photo.FileID}
	}
	return &models.InputFileUpload{Filename: photoName(photo), Data: bytes.NewReader(photo.Data)}
}

func photoName(photo Photo) string {
	if photo.Filename != "" {
		return photo.Filename
	}
	return "poster.png"
}

func replyMarkup(markup Markup) models.ReplyMarkup {
	if markup.Inline != nil {
		rows := make([][]models.InlineKeyboardButton, 0, len(markup.Inline.Rows))
		for _, row := range markup.Inline.Rows {
			buttons := make([]models.InlineKeyboardButton, 0, len(row))
			for _, button := range row {
				buttons = append(buttons, models.InlineKeyboardButton{
					Text:         button.Text,
					CallbackData: button.Data,
					URL:          button.URL,
				})
			}
			rows = append(rows, buttons)
		}
		return models.InlineKeyboardMarkup{InlineKeyboard: rows}
	}
	if markup.Reply != nil {
		rows := make([][]models.KeyboardButton, 0, len(markup.Reply.Rows))
		for _, row := range markup.Reply.Rows {
			buttons := make([]models.KeyboardButton, 0, len(row))
			for _, text := range row {
				buttons = append(buttons, models.KeyboardButton{Text: text})
			}
			rows = append(rows, buttons)
		}
		return models.ReplyKeyboardMarkup{Keyboard: rows, ResizeKeyboard: true}
	}
	if markup.RemoveReply {
		return models.ReplyKeyboardRemove{RemoveKeyboard: true}
	}
	return nil
}

func largestPhoto(sizes []models.PhotoSize) string {
	var best models.PhotoSize
	for _, size := range sizes {
		if size.Width*size.Height > best.Width*best.Height {
			best = size
		}
	}
	return best.FileID
}

// IsGuardError сообщает, что отправка запрещена проверкой среды.
func IsGuardError(err error) bool {
	var guard *GuardError
	return errors.As(err, &guard)
}

// IsMessageNotModified сообщает, что Telegram уже имеет такое содержимое сообщения.
func IsMessageNotModified(err error) bool {
	return errors.Is(err, tgbot.ErrorBadRequest) && strings.Contains(err.Error(), "message is not modified")
}

// IsMessageGone сообщает, что сообщение уже удалено или недоступно.
func IsMessageGone(err error) bool {
	if !errors.Is(err, tgbot.ErrorBadRequest) {
		return false
	}
	message := err.Error()
	return strings.Contains(message, "message to delete not found") ||
		strings.Contains(message, "message to edit not found") ||
		strings.Contains(message, "message not found")
}

// IsInvalidFileID сообщает, что Telegram не принимает сохранённый file_id
// (например, после смены бота или в другом окружении).
func IsInvalidFileID(err error) bool {
	if !errors.Is(err, tgbot.ErrorBadRequest) {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "wrong file identifier") ||
		strings.Contains(message, "wrong remote file identifier") ||
		strings.Contains(message, "invalid file_id")
}

// IsPollClosed сообщает, что Telegram уже закрыл опрос.
func IsPollClosed(err error) bool {
	if err == nil {
		return false
	}
	message := err.Error()
	return strings.Contains(message, "poll has already been closed") ||
		strings.Contains(message, "poll is closed") ||
		strings.Contains(message, "poll was closed")
}
