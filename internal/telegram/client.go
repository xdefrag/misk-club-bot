// Package telegram оборачивает Telegram Bot API и проверяет среду отправки.
package telegram

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Button — кнопка инлайн-клавиатуры.
type Button struct {
	Text string
	Data string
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
}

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
	clubChatID    int64
	clubChannelID int64
	guardReporter func(ctx context.Context, chatID int64, operation string)

	errorHandler   func(error)
	debugHandler   func(method, payload string)
	defaultHandler func(ctx context.Context, update *models.Update)
}

// New создаёт клиента с подпиской на обновления этапов 4–5.
func New(token string, clubChatID, clubChannelID int64, guardReporter func(ctx context.Context, chatID int64, operation string)) (*Client, error) {
	c := &Client{clubChatID: clubChatID, clubChannelID: clubChannelID, guardReporter: guardReporter}
	opts := []tgbot.Option{
		tgbot.WithAllowedUpdates(tgbot.AllowedUpdates{
			models.AllowedUpdateMessage,
			models.AllowedUpdateCallbackQuery,
			models.AllowedUpdateChatMember,
			models.AllowedUpdateMyChatMember,
			models.AllowedUpdatePoll,
			models.AllowedUpdatePollAnswer,
		}),
		tgbot.WithNotAsyncHandlers(),
		tgbot.WithWorkers(1),
		tgbot.WithDebug(),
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
				c.debugHandler(method, payload)
				return
			}
			c.debugHandler("", msg)
		}),
		tgbot.WithDefaultHandler(func(ctx context.Context, _ *tgbot.Bot, update *models.Update) {
			if c.defaultHandler != nil {
				c.defaultHandler(ctx, update)
			}
		}),
	}
	api, err := tgbot.New(token, opts...)
	if err != nil {
		return nil, err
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

// GetMe возвращает имя бота.
func (c *Client) GetMe(ctx context.Context) (string, error) {
	me, err := c.api.GetMe(ctx)
	if err != nil {
		return "", err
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
		return SentMessage{}, err
	}
	return SentMessage{ID: int64(msg.ID)}, nil
}

// SendPhoto отправляет фото с подписью.
func (c *Client) SendPhoto(ctx context.Context, chatID int64, photo Photo, caption string) (SentMessage, error) {
	if err := c.guard(ctx, chatID, "send_photo"); err != nil {
		return SentMessage{}, err
	}
	msg, err := c.api.SendPhoto(ctx, &tgbot.SendPhotoParams{
		ChatID:  chatID,
		Photo:   inputFile(photo),
		Caption: caption,
	})
	if err != nil {
		return SentMessage{}, err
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
	return err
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
	})
	return err
}

// EditMessageMedia заменяет изображение и подпись сообщения.
func (c *Client) EditMessageMedia(ctx context.Context, chatID, messageID int64, photo Photo, caption string) error {
	if err := c.guard(ctx, chatID, "edit_message_media"); err != nil {
		return err
	}
	media := &models.InputMediaPhoto{Caption: caption}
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
	return err
}

// DeleteMessage удаляет сообщение.
func (c *Client) DeleteMessage(ctx context.Context, chatID, messageID int64) error {
	if err := c.guard(ctx, chatID, "delete_message"); err != nil {
		return err
	}
	_, err := c.api.DeleteMessage(ctx, &tgbot.DeleteMessageParams{ChatID: chatID, MessageID: int(messageID)})
	return err
}

// AnswerCallbackQuery отвечает на нажатие кнопки.
func (c *Client) AnswerCallbackQuery(ctx context.Context, callbackID string) error {
	_, err := c.api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: callbackID})
	return err
}

// GetChatAdministrators возвращает идентификаторы администраторов.
func (c *Client) GetChatAdministrators(ctx context.Context, chatID int64) ([]int64, error) {
	if err := c.guard(ctx, chatID, "get_chat_administrators"); err != nil {
		return nil, err
	}
	members, err := c.api.GetChatAdministrators(ctx, &tgbot.GetChatAdministratorsParams{ChatID: chatID})
	if err != nil {
		return nil, err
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

// DownloadFile скачивает файл Telegram.
func (c *Client) DownloadFile(ctx context.Context, fileID string) ([]byte, error) {
	file, err := c.api.GetFile(ctx, &tgbot.GetFileParams{FileID: fileID})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api.FileDownloadLink(file), nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download file: status %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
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
				buttons = append(buttons, models.InlineKeyboardButton{Text: button.Text, CallbackData: button.Data})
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
