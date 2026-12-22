package bot_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	botpkg "misk-club-bot/internal/bot"
	"misk-club-bot/internal/store"
	"misk-club-bot/internal/telegram"
	"misk-club-bot/internal/texts"
)

type sentText struct {
	chatID int64
	text   string
	markup telegram.Markup
}

type sentPhoto struct {
	chatID  int64
	photo   telegram.Photo
	caption string
}

type captionEdit struct {
	chatID    int64
	messageID int64
	caption   string
}

type mediaEdit struct {
	chatID    int64
	messageID int64
	photo     telegram.Photo
	caption   string
}

type deletedMessage struct {
	chatID    int64
	messageID int64
}

type sentPoll struct {
	chatID   int64
	question string
	options  []string
}

type sentURLMessage struct {
	chatID int64
	text   string
	button string
	url    string
}

type fakeTelegram struct {
	admins       map[int64][]int64
	adminErr     error
	adminHook    func(int64)
	members      map[int64]map[int64]telegram.MemberState
	memberErr    error
	sendErr      map[int64]error
	texts        []sentText
	photos       []sentPhoto
	captions     []captionEdit
	medias       []mediaEdit
	deleted      []deletedMessage
	answered     int
	nextID       int64
	nextUpdate   int64
	captionErr   error
	mediaErr     error
	deleteErr    error
	photoErr     func(telegram.Photo) error
	polls        []sentPoll
	pollCalls    int
	pollHook     func()
	pollErr      error
	stopped      []deletedMessage
	stopErr      error
	pinned       []deletedMessage
	pinErr       error
	urlTexts     []sentURLMessage
	urlErr       error
	downloadData []byte
	downloadErr  error
}

func (f *fakeTelegram) SendMessage(_ context.Context, chatID int64, text string, markup telegram.Markup) (telegram.SentMessage, error) {
	if err := f.sendErr[chatID]; err != nil {
		return telegram.SentMessage{}, err
	}
	f.nextID++
	f.texts = append(f.texts, sentText{chatID: chatID, text: text, markup: markup})
	return telegram.SentMessage{ID: f.nextID}, nil
}

func (f *fakeTelegram) SendPhoto(_ context.Context, chatID int64, photo telegram.Photo, caption string) (telegram.SentMessage, error) {
	if f.photoErr != nil {
		if err := f.photoErr(photo); err != nil {
			return telegram.SentMessage{}, err
		}
	}
	f.nextID++
	f.photos = append(f.photos, sentPhoto{chatID: chatID, photo: photo, caption: caption})
	return telegram.SentMessage{ID: f.nextID, FileID: fmt.Sprintf("file-%d", f.nextID)}, nil
}

func (f *fakeTelegram) EditMessageText(_ context.Context, _ int64, _ int64, _ string, _ telegram.Markup) error {
	return nil
}

func (f *fakeTelegram) EditMessageCaption(_ context.Context, chatID, messageID int64, caption string) error {
	if f.captionErr != nil {
		return f.captionErr
	}
	f.captions = append(f.captions, captionEdit{chatID: chatID, messageID: messageID, caption: caption})
	return nil
}

func (f *fakeTelegram) EditMessageMedia(_ context.Context, chatID, messageID int64, photo telegram.Photo, caption string) error {
	if f.mediaErr != nil {
		return f.mediaErr
	}
	f.medias = append(f.medias, mediaEdit{chatID: chatID, messageID: messageID, photo: photo, caption: caption})
	return nil
}

func (f *fakeTelegram) DeleteMessage(_ context.Context, chatID, messageID int64) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deleted = append(f.deleted, deletedMessage{chatID: chatID, messageID: messageID})
	return nil
}

func (f *fakeTelegram) AnswerCallbackQuery(_ context.Context, _ string) error {
	f.answered++
	return nil
}

func (f *fakeTelegram) GetChatAdministrators(_ context.Context, chatID int64) ([]int64, error) {
	if f.adminHook != nil {
		f.adminHook(chatID)
	}
	if f.adminErr != nil {
		return nil, f.adminErr
	}
	return f.admins[chatID], nil
}

func (f *fakeTelegram) GetChatMember(_ context.Context, chatID, userID int64) (telegram.MemberState, error) {
	if f.memberErr != nil {
		return "", f.memberErr
	}
	if state, ok := f.members[chatID][userID]; ok {
		return state, nil
	}
	return telegram.MemberStateLeft, nil
}

func (f *fakeTelegram) DownloadFile(_ context.Context, _ string) ([]byte, error) {
	if f.downloadErr != nil {
		return nil, f.downloadErr
	}
	if f.downloadData != nil {
		return f.downloadData, nil
	}
	return []byte("jpegdata"), nil
}

func (f *fakeTelegram) SendPoll(_ context.Context, chatID int64, question string, options []string) (telegram.SentMessage, error) {
	f.pollCalls++
	if f.pollHook != nil {
		f.pollHook()
	}
	if f.pollErr != nil {
		return telegram.SentMessage{}, f.pollErr
	}
	f.nextID++
	f.polls = append(f.polls, sentPoll{chatID: chatID, question: question, options: options})
	return telegram.SentMessage{ID: f.nextID, PollID: fmt.Sprintf("poll-%d", f.nextID)}, nil
}

func (f *fakeTelegram) StopPoll(_ context.Context, chatID, messageID int64) error {
	if f.stopErr != nil {
		return f.stopErr
	}
	f.stopped = append(f.stopped, deletedMessage{chatID: chatID, messageID: messageID})
	return nil
}

func (f *fakeTelegram) PinChatMessage(_ context.Context, chatID, messageID int64) error {
	if f.pinErr != nil {
		return f.pinErr
	}
	f.pinned = append(f.pinned, deletedMessage{chatID: chatID, messageID: messageID})
	return nil
}

func (f *fakeTelegram) SendGroupURLMessage(_ context.Context, chatID int64, text, buttonText, url string) (telegram.SentMessage, error) {
	if f.urlErr != nil {
		return telegram.SentMessage{}, f.urlErr
	}
	f.nextID++
	f.urlTexts = append(f.urlTexts, sentURLMessage{chatID: chatID, text: text, button: buttonText, url: url})
	return telegram.SentMessage{ID: f.nextID}, nil
}

var testNow = time.Now

func newService(t *testing.T) (*store.Store, *fakeTelegram, *botpkg.Service) {
	t.Helper()
	st, fake, service, _ := newServiceWithPath(t)
	return st, fake, service
}

func newServiceWithClubs(t *testing.T, chatID, channelID int64) (*store.Store, *fakeTelegram, *botpkg.Service) {
	t.Helper()
	ctx := context.Background()
	testNow = time.Now
	st, err := store.Open(ctx, t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, st.Close()) })
	fake := &fakeTelegram{
		admins:  map[int64][]int64{},
		members: map[int64]map[int64]telegram.MemberState{},
	}
	service := botpkg.New(botpkg.Options{
		Store:         st,
		Texts:         texts.New(st),
		Telegram:      fake,
		ClubChatID:    chatID,
		ClubChannelID: channelID,
		BotUsername:   "misk_bot",
		Now:           func() time.Time { return testNow() },
	})
	return st, fake, service
}

func newServiceWithPath(t *testing.T) (*store.Store, *fakeTelegram, *botpkg.Service, string) {
	t.Helper()
	ctx := context.Background()
	testNow = time.Now
	dir := t.TempDir()
	st, err := store.Open(ctx, dir)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, st.Close()) })
	fake := &fakeTelegram{
		admins:  map[int64][]int64{-100: {100}, -200: {100}},
		members: map[int64]map[int64]telegram.MemberState{},
	}
	service := botpkg.New(botpkg.Options{
		Store:         st,
		Texts:         texts.New(st),
		Telegram:      fake,
		ClubChatID:    -100,
		ClubChannelID: -200,
		BotUsername:   "misk_bot",
		Now:           func() time.Time { return testNow() },
	})
	return st, fake, service, filepath.Join(dir, "misk.db")
}

func (f *fakeTelegram) messageUpdate(userID int64, text string) *models.Update {
	f.nextUpdate++
	name := "Посетитель"
	if userID == 100 {
		name = "Админ"
	}
	return &models.Update{
		ID: f.nextUpdate,
		Message: &models.Message{
			ID:   int(f.nextUpdate),
			From: &models.User{ID: userID, FirstName: name},
			Chat: models.Chat{ID: userID, Type: models.ChatTypePrivate},
			Text: text,
		},
	}
}

func (f *fakeTelegram) photoUpdate(userID int64) *models.Update {
	f.nextUpdate++
	return &models.Update{
		ID: f.nextUpdate,
		Message: &models.Message{
			ID:   int(f.nextUpdate),
			From: &models.User{ID: userID, FirstName: "Админ"},
			Chat: models.Chat{ID: userID, Type: models.ChatTypePrivate},
			Photo: []models.PhotoSize{
				{FileID: "small", Width: 10, Height: 10},
				{FileID: "big", Width: 100, Height: 100},
			},
		},
	}
}

func (f *fakeTelegram) documentUpdate(userID int64, mimeType string, size int64) *models.Update {
	f.nextUpdate++
	return &models.Update{
		ID: f.nextUpdate,
		Message: &models.Message{
			ID:   int(f.nextUpdate),
			From: &models.User{ID: userID, FirstName: "Админ"},
			Chat: models.Chat{ID: userID, Type: models.ChatTypePrivate},
			Document: &models.Document{
				FileID:   "doc-1",
				FileName: "illustration.png",
				MimeType: mimeType,
				FileSize: size,
			},
		},
	}
}

func (f *fakeTelegram) callbackUpdate(userID int64, data string) *models.Update {
	f.nextUpdate++
	return &models.Update{
		ID: f.nextUpdate,
		CallbackQuery: &models.CallbackQuery{
			ID:   fmt.Sprintf("cb-%d", f.nextUpdate),
			From: models.User{ID: userID, FirstName: "Админ"},
			Data: data,
		},
	}
}

func (f *fakeTelegram) send(service *botpkg.Service, userID int64, text string) {
	service.HandleUpdate(context.Background(), f.messageUpdate(userID, text))
}

func (f *fakeTelegram) callback(service *botpkg.Service, userID int64, data string) {
	service.HandleUpdate(context.Background(), f.callbackUpdate(userID, data))
}

func (f *fakeTelegram) lastText() sentText {
	return f.texts[len(f.texts)-1]
}

func tomorrow() string {
	return time.Now().In(texts.Location()).AddDate(0, 0, 1).Format("02.01.2006")
}

func createMeeting(t *testing.T, st *store.Store, fake *fakeTelegram, service *botpkg.Service) store.Meeting {
	t.Helper()
	fake.send(service, 100, "Новая встреча")
	fake.send(service, 100, tomorrow())
	m, err := st.NextScheduledMeeting(context.Background(), time.Now().Unix())
	require.NoError(t, err)
	require.NotZero(t, m.ID)
	return m
}

func TestAdminRights(t *testing.T) {
	_, fake, service := newService(t)

	fake.send(service, 999, "/start")
	last := fake.lastText()
	assert.Contains(t, last.text, "Здравствуйте")
	require.NotNil(t, last.markup.Reply)
	require.Len(t, last.markup.Reply.Rows, 1)
	assert.Contains(t, last.markup.Reply.Rows[0], "Подать заявку")

	fake.send(service, 999, "Отмена")
	assert.Contains(t, fake.lastText().text, "Здравствуйте")

	fake.send(service, 100, "/start")
	last = fake.lastText()
	assert.Contains(t, last.text, "Здравствуйте")
	require.NotNil(t, last.markup.Reply)
	require.NotEmpty(t, last.markup.Reply.Rows)
	var adminButtons []string
	for _, row := range last.markup.Reply.Rows {
		adminButtons = append(adminButtons, row...)
	}
	assert.Contains(t, adminButtons, "Новая встреча")
	assert.Contains(t, adminButtons, "Заявки")
}

func TestNonAdminCannotRunAdminActions(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	meeting := createMeeting(t, st, fake, service)

	// Текстовое меню администратора посетителю недоступно.
	fake.send(service, 999, "/start")
	assert.Contains(t, fake.lastText().text, "бот клуба")
	fake.send(service, 999, "Новая встреча")
	state, err := st.Dialog(ctx, 999)
	require.NoError(t, err)
	assert.Empty(t, state.Flow, "посетитель не должен попасть в сценарий создания встречи")
	assert.Contains(t, fake.lastText().text, "бот клуба")

	// Кнопки администратора отклоняются, встреча и заявка не меняются.
	fake.callback(service, 999, fmt.Sprintf("mtg:open:%d", meeting.ID))
	assert.Contains(t, fake.lastText().text, "предназначен для администраторов клуба")

	fake.callback(service, 999, fmt.Sprintf("mtg:cancelyes:%d", meeting.ID))
	unchanged, err := st.Meeting(ctx, meeting.ID)
	require.NoError(t, err)
	assert.Equal(t, "scheduled", unchanged.Status)

	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: 998, FirstName: "Заявитель"}))
	app, err := st.SubmitApplication(ctx, store.Application{UserTGID: 998, Message: "Хочу вступить"}, time.Now().Unix(), store.AuditEntry{})
	require.NoError(t, err)
	fake.callback(service, 999, fmt.Sprintf("app:approve:%d", app.ID))
	assert.Contains(t, fake.lastText().text, "предназначен для администраторов клуба")
	pending, err := st.LatestApplication(ctx, 998)
	require.NoError(t, err)
	assert.Equal(t, "pending", pending.Status)

	fake.callback(service, 999, "srv:list")
	assert.Contains(t, fake.lastText().text, "предназначен для администраторов клуба")

	fake.callback(service, 999, "rsvp:rmyes:1:1")
	assert.Contains(t, fake.lastText().text, "предназначен для администраторов клуба")

	// Администратор те же действия выполняет.
	fake.callback(service, 100, fmt.Sprintf("app:approve:%d", app.ID))
	approved, err := st.LatestApplication(ctx, 998)
	require.NoError(t, err)
	assert.Equal(t, "approved_waiting", approved.Status)

	fake.callback(service, 100, fmt.Sprintf("mtg:open:%d", meeting.ID))
	assert.NotContains(t, fake.lastText().text, "предназначен для администраторов клуба")
}

func TestDialogStatePersistsAndInvalidDatesAreRejected(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	fake.send(service, 100, "Новая встреча")
	state, err := st.Dialog(ctx, 100)
	require.NoError(t, err)
	assert.Equal(t, "new_meeting", state.Flow)
	assert.Equal(t, "datetime", state.Step)

	fake.send(service, 100, "не дата")
	assert.Contains(t, fake.lastText().text, "Не удалось разобрать дату")

	past := time.Now().In(texts.Location()).AddDate(0, 0, -2).Format("02.01.2006")
	fake.send(service, 100, past)
	assert.Contains(t, fake.lastText().text, "Не удалось разобрать дату")

	meetings, err := st.UpcomingMeetings(ctx, time.Now().Unix())
	require.NoError(t, err)
	assert.Empty(t, meetings)
	assert.Empty(t, fake.photos)
}

func TestCreateMeetingPublishesOnceAndIgnoresDuplicateUpdate(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	fake.send(service, 100, "Новая встреча")
	update := fake.messageUpdate(100, tomorrow())
	service.HandleUpdate(ctx, update)

	require.Len(t, fake.photos, 1)
	assert.Equal(t, int64(-200), fake.photos[0].chatID)
	assert.Contains(t, fake.photos[0].caption, "Чердак Чая")
	assert.Contains(t, fake.photos[0].caption, "Цена: 500rsd")

	m, err := st.NextScheduledMeeting(ctx, time.Now().Unix())
	require.NoError(t, err)
	assert.Equal(t, "created", m.Source)
	assert.Equal(t, "scheduled", m.Status)

	publication, err := st.Publication(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, "active", publication.State)
	assert.Equal(t, fake.photos[0].caption, publication.Caption)

	audit, err := st.AuditEntries(ctx, 10)
	require.NoError(t, err)
	actions := make([]string, 0, len(audit))
	for _, entry := range audit {
		actions = append(actions, entry.Action)
	}
	assert.Contains(t, actions, "meeting.created")
	assert.Contains(t, actions, "announcement.published")

	service.HandleUpdate(ctx, update)
	assert.Len(t, fake.photos, 1)
}

func TestEditMeetingUpdatesPublicationOnce(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	m := createMeeting(t, st, fake, service)

	fake.callback(service, 100, fmt.Sprintf("mtg:dt:%d", m.ID))
	fake.send(service, 100, time.Now().In(texts.Location()).AddDate(0, 0, 2).Format("02.01.2006"))

	// Дата и время изменились — заглушка пересобралась и заменила медиа.
	require.Len(t, fake.medias, 1)
	updated, err := st.Meeting(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, m.Slug, updated.Slug)
	assert.NotEqual(t, m.StartsAt, updated.StartsAt)

	before := updated.Place
	fake.callback(service, 100, fmt.Sprintf("mtg:place:%d", m.ID))
	fake.send(service, 100, strings.Repeat("а", 1100))
	assert.Contains(t, fake.lastText().text, "длиннее 1024")
	after, err := st.Meeting(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, before, after.Place)
	assert.Empty(t, fake.captions)

	fake.callback(service, 100, fmt.Sprintf("mtg:topic:%d", m.ID))
	fake.send(service, 100, "Новая тема")
	topics, err := st.Topics(ctx, m.ID)
	require.NoError(t, err)
	require.Len(t, topics, 1)
	assert.Equal(t, "Новая тема", topics[0].Text)
	assert.Len(t, fake.captions, 1)

	fake.callback(service, 100, fmt.Sprintf("mtg:deltopics:%d", m.ID))
	fake.callback(service, 100, fmt.Sprintf("mtg:dtopic:%d:%d", m.ID, topics[0].ID))
	topics, err = st.Topics(ctx, m.ID)
	require.NoError(t, err)
	assert.Empty(t, topics)
	assert.Len(t, fake.captions, 2)

	oldPoster, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	fake.callback(service, 100, fmt.Sprintf("mtg:tgposter:%d", m.ID))
	service.HandleUpdate(ctx, fake.photoUpdate(100))
	require.Len(t, fake.medias, 2)
	assert.Equal(t, "big", fake.medias[1].photo.FileID)
	newPoster, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.NotEqual(t, oldPoster.ID, newPoster.ID)
}

func TestCancelDeleteAndRepublish(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	m := createMeeting(t, st, fake, service)
	require.Len(t, fake.photos, 1)

	fake.callback(service, 100, fmt.Sprintf("mtg:cancel:%d", m.ID))
	fake.callback(service, 100, fmt.Sprintf("mtg:cancelyes:%d", m.ID))
	cancelled, err := st.Meeting(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, "cancelled", cancelled.Status)
	require.Len(t, fake.captions, 1)
	assert.Contains(t, fake.captions[0].caption, "отменена")

	fake.callback(service, 100, fmt.Sprintf("mtg:delete:%d", m.ID))
	fake.callback(service, 100, fmt.Sprintf("mtg:deleteyes:%d", m.ID))
	require.Len(t, fake.deleted, 1)
	publication, err := st.Publication(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, "deleted", publication.State)

	fake.callback(service, 100, fmt.Sprintf("mtg:publish:%d", m.ID))
	require.Len(t, fake.photos, 2)
	publication, err = st.Publication(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, "active", publication.State)

	fake.callback(service, 100, fmt.Sprintf("mtg:publish:%d", m.ID))
	assert.Len(t, fake.photos, 2)
}

func TestNextMeetingShowsUnpublishedMeeting(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	start := time.Now().Add(2 * time.Hour)
	_, err := st.CreateMeeting(ctx, store.Meeting{
		Slug:      "unpublished",
		StartsAt:  start.Unix(),
		LocalDate: start.Format("2006-01-02"),
		LocalTime: start.Format("15:04"),
		TZ:        "Europe/Belgrade",
		Status:    "scheduled",
		Source:    "created",
	}, nil, store.PosterAsset{Source: "placeholder", MimeType: "image/png", Data: []byte("png")},
		store.AuditEntry{Action: "meeting.created", ActorType: "admin", ActorTGID: 100, ActorName: "Админ"})
	require.NoError(t, err)

	fake.send(service, 100, "Ближайшая встреча")
	last := fake.lastText()
	assert.Contains(t, last.text, "Публикация: нет")
	require.NotNil(t, last.markup.Inline)
	found := false
	for _, row := range last.markup.Inline.Rows {
		for _, button := range row {
			if button.Text == "Опубликовать анонс" {
				found = true
			}
		}
	}
	assert.True(t, found)
}

func TestAdminCheckErrorShowsCommonError(t *testing.T) {
	st, fake, service := newService(t)
	fake.adminErr = errors.New("forbidden")
	fake.send(service, 100, "/start")
	assert.Equal(t, "Не удалось выполнить действие. Ошибка записана в журнал.", fake.lastText().text)
	entries, err := st.ErrorEntries(context.Background(), 10)
	require.NoError(t, err)
	require.Len(t, entries, 1, "на один сбой создаётся одна запись error_entry")
	assert.Equal(t, "update.processing_failed", entries[0].Operation)

	service = botpkg.New(botpkg.Options{
		Store:         st,
		Texts:         texts.New(st),
		Telegram:      fake,
		ClubChatID:    -100,
		ClubChannelID: -200,
		Env:           "test",
		BotUsername:   "misk_bot",
		Now:           func() time.Time { return testNow() },
	})
	fake.send(service, 100, "/start")
	assert.Equal(t, "Не удалось выполнить действие. Ошибка записана в журнал.\n\nforbidden", fake.lastText().text)
	entries, err = st.ErrorEntries(context.Background(), 10)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Equal(t, "update.processing_failed", entries[0].Operation)
}

func TestPendingUpdateIsProcessedAfterRestart(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	update := fake.messageUpdate(100, "/start")
	payload, err := json.Marshal(update)
	require.NoError(t, err)
	fresh, err := st.AcceptUpdate(ctx, update.ID, "message", payload)
	require.NoError(t, err)
	require.True(t, fresh)
	assert.Empty(t, fake.texts)

	require.NoError(t, service.ProcessPending(ctx))
	require.NotEmpty(t, fake.texts)
	assert.Contains(t, fake.lastText().text, "Здравствуйте")

	record, err := st.InboundUpdate(ctx, update.ID)
	require.NoError(t, err)
	assert.Equal(t, "done", record.Status)
}

func TestPendingUpdateFailuresAndStaleUpdatesAreNotReprocessed(t *testing.T) {
	st, fake, service, path := newServiceWithPath(t)
	ctx := context.Background()

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, texts.Location())
	setClock(service, &now)

	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	// Сбойное обновление остаётся failed и не обрабатывается повторно.
	failed := fake.messageUpdate(100, "/start")
	payload, err := json.Marshal(failed)
	require.NoError(t, err)
	_, err = st.AcceptUpdate(ctx, failed.ID, "message", payload)
	require.NoError(t, err)
	require.NoError(t, st.FinishUpdate(ctx, failed.ID, "failed", 1))

	// Свежее прерванное обновление обрабатывается.
	fresh := fake.messageUpdate(100, "/start")
	payload, err = json.Marshal(fresh)
	require.NoError(t, err)
	_, err = st.AcceptUpdate(ctx, fresh.ID, "message", payload)
	require.NoError(t, err)

	// Старое прерванное обновление истекает без вызовов Telegram.
	stale := fake.messageUpdate(100, "/start")
	payload, err = json.Marshal(stale)
	require.NoError(t, err)
	_, err = st.AcceptUpdate(ctx, stale.ID, "message", payload)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE inbound_update SET received_at = ? WHERE update_id = ?", now.Add(-11*time.Minute).Unix(), stale.ID)
	require.NoError(t, err)

	require.NoError(t, service.ProcessPending(ctx))
	require.Len(t, fake.texts, 1)
	assert.Contains(t, fake.lastText().text, "Здравствуйте")

	failedRecord, err := st.InboundUpdate(ctx, failed.ID)
	require.NoError(t, err)
	assert.Equal(t, "failed", failedRecord.Status)
	freshRecord, err := st.InboundUpdate(ctx, fresh.ID)
	require.NoError(t, err)
	assert.Equal(t, "done", freshRecord.Status)
	staleRecord, err := st.InboundUpdate(ctx, stale.ID)
	require.NoError(t, err)
	assert.Equal(t, "expired", staleRecord.Status)
}

func TestNonAdminCannotUseCallback(t *testing.T) {
	st, fake, service := newService(t)
	m := createMeeting(t, st, fake, service)

	fake.callback(service, 999, fmt.Sprintf("mtg:deleteyes:%d", m.ID))
	assert.Empty(t, fake.deleted)
	assert.Equal(t, "Этот бот предназначен для администраторов клуба.", fake.lastText().text)
}

func TestCancelDoesNotClaimSuccessWhenCaptionFails(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	m := createMeeting(t, st, fake, service)
	fake.captionErr = errors.New("network failure")

	fake.callback(service, 100, fmt.Sprintf("mtg:cancel:%d", m.ID))
	fake.callback(service, 100, fmt.Sprintf("mtg:cancelyes:%d", m.ID))

	cancelled, err := st.Meeting(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, "cancelled", cancelled.Status)

	success := false
	commonError := false
	for _, message := range fake.texts {
		if strings.Contains(message.text, "Анонс в канале заменён") {
			success = true
		}
		if message.text == "Не удалось выполнить действие. Ошибка записана в журнал." {
			commonError = true
		}
	}
	assert.False(t, success, "бот не должен подтверждать неудачную замену подписи")
	assert.True(t, commonError)
}

func TestDeleteAnnouncementToleratesAlreadyDeletedMessage(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	m := createMeeting(t, st, fake, service)
	fake.deleteErr = fmt.Errorf("%w, message to delete not found", tgbot.ErrorBadRequest)

	fake.callback(service, 100, fmt.Sprintf("mtg:deleteyes:%d", m.ID))

	publication, err := st.Publication(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, "deleted", publication.State)
}

func TestRetryOfMeetingCreationDoesNotDuplicate(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	start := time.Now().Add(24 * time.Hour).Truncate(time.Minute)
	_, err := st.CreateMeeting(ctx, store.Meeting{
		Slug:           "retry-meeting",
		StartsAt:       start.Unix(),
		LocalDate:      start.Format("2006-01-02"),
		LocalTime:      start.Format("15:04"),
		TZ:             "Europe/Belgrade",
		Status:         "scheduled",
		Source:         "created",
		OriginUpdateID: sql.NullInt64{Int64: 700, Valid: true},
	}, nil, store.PosterAsset{Source: "placeholder", MimeType: "image/png", Data: []byte("png")},
		store.AuditEntry{Action: "meeting.created", ActorType: "admin", ActorTGID: 100, ActorName: "Админ"})
	require.NoError(t, err)
	require.NoError(t, st.SaveDialog(ctx, store.DialogState{
		UserTGID: 100, Flow: "new_meeting", Step: "datetime",
	}))

	update := fake.messageUpdate(100, tomorrow())
	update.ID = 700
	service.HandleUpdate(ctx, update)

	meetings, err := st.UpcomingScheduled(ctx, time.Now().Unix())
	require.NoError(t, err)
	assert.Len(t, meetings, 1)
	assert.Empty(t, fake.photos)
	record, err := st.InboundUpdate(ctx, 700)
	require.NoError(t, err)
	assert.Equal(t, "done", record.Status)
}

func TestForeignChatMembershipIgnored(t *testing.T) {
	st, _, service := newService(t)
	ctx := context.Background()

	service.HandleUpdate(ctx, chatMemberUpdate(800, -999, 200))
	observations, err := st.MembershipObservations(ctx, 10)
	require.NoError(t, err)
	assert.Empty(t, observations)

	service.HandleUpdate(ctx, chatMemberUpdate(801, -100, 200))
	observations, err = st.MembershipObservations(ctx, 10)
	require.NoError(t, err)
	require.Len(t, observations, 1)
	assert.Equal(t, "chat", observations[0].Resource)
	assert.Equal(t, int64(200), observations[0].UserID)
}

func TestStoredUpdateIsNotStartedAfterCancelWhileWaitingForGate(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	blocked := make(chan struct{})
	release := make(chan struct{})
	var blockOnce sync.Once
	fake.adminHook = func(chatID int64) {
		if chatID != -100 {
			return
		}
		blockOnce.Do(func() {
			close(blocked)
			<-release
		})
	}

	firstDone := make(chan struct{})
	go func() {
		defer close(firstDone)
		service.HandleUpdate(ctx, fake.messageUpdate(100, "/start"))
	}()
	<-blocked

	secondCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	second := fake.messageUpdate(999, "/start")
	secondDone := make(chan struct{})
	go func() {
		defer close(secondDone)
		service.HandleUpdate(secondCtx, second)
	}()
	require.Eventually(t, func() bool {
		record, err := st.InboundUpdate(ctx, second.ID)
		return err == nil && record.Status == "new"
	}, time.Second, 10*time.Millisecond)

	cancel()
	close(release)
	<-firstDone
	<-secondDone

	record, err := st.InboundUpdate(ctx, second.ID)
	require.NoError(t, err)
	assert.Equal(t, "new", record.Status, "отменённое обновление остаётся для ProcessPending")
	for _, message := range fake.texts {
		assert.NotEqual(t, int64(999), message.chatID)
	}
}

func TestPollAndMyChatMemberAreStored(t *testing.T) {
	st, _, service := newService(t)
	ctx := context.Background()

	myChatMember := &models.Update{
		ID: 900,
		MyChatMember: &models.ChatMemberUpdated{
			Chat: models.Chat{ID: -200, Type: models.ChatTypeChannel},
			OldChatMember: models.ChatMember{
				Type:   models.ChatMemberTypeMember,
				Member: &models.ChatMemberMember{User: &models.User{ID: 1}},
			},
			NewChatMember: models.ChatMember{
				Type:          models.ChatMemberTypeAdministrator,
				Administrator: &models.ChatMemberAdministrator{User: models.User{ID: 1}},
			},
		},
	}
	service.HandleUpdate(ctx, myChatMember)
	record, err := st.InboundUpdate(ctx, 900)
	require.NoError(t, err)
	assert.Equal(t, "done", record.Status)

	poll := &models.Update{ID: 901, Poll: &models.Poll{}}
	service.HandleUpdate(ctx, poll)
	record, err = st.InboundUpdate(ctx, 901)
	require.NoError(t, err)
	assert.Equal(t, "done", record.Status)
}

func chatMemberUpdateWithState(updateID, chatID, userID int64, oldType, newType models.ChatMemberType) *models.Update {
	return &models.Update{
		ID: updateID,
		ChatMember: &models.ChatMemberUpdated{
			Chat:          models.Chat{ID: chatID, Type: models.ChatTypeSupergroup},
			OldChatMember: chatMemberOf(userID, oldType),
			NewChatMember: chatMemberOf(userID, newType),
		},
	}
}

func chatMemberOf(userID int64, typ models.ChatMemberType) models.ChatMember {
	user := &models.User{ID: userID, FirstName: "Участник"}
	switch typ {
	case models.ChatMemberTypeMember:
		return models.ChatMember{Type: typ, Member: &models.ChatMemberMember{User: user}}
	case models.ChatMemberTypeLeft:
		return models.ChatMember{Type: typ, Left: &models.ChatMemberLeft{User: user}}
	case models.ChatMemberTypeBanned:
		return models.ChatMember{Type: typ, Banned: &models.ChatMemberBanned{User: user}}
	default:
		return models.ChatMember{Type: typ}
	}
}

func chatMemberUpdate(updateID, chatID, userID int64) *models.Update {
	return &models.Update{
		ID: updateID,
		ChatMember: &models.ChatMemberUpdated{
			Chat: models.Chat{ID: chatID, Type: models.ChatTypeSupergroup},
			OldChatMember: models.ChatMember{
				Type: models.ChatMemberTypeLeft,
				Left: &models.ChatMemberLeft{User: &models.User{ID: userID, FirstName: "Участник"}},
			},
			NewChatMember: models.ChatMember{
				Type:   models.ChatMemberTypeMember,
				Member: &models.ChatMemberMember{User: &models.User{ID: userID, FirstName: "Участник"}},
			},
		},
	}
}

func TestInputCancelButtonReturnsToMeetingMenu(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	m := createMeeting(t, st, fake, service)

	fake.callback(service, 100, fmt.Sprintf("mtg:topic:%d", m.ID))
	last := fake.lastText()
	require.NotNil(t, last.markup.Inline)
	cancelFound := false
	for _, row := range last.markup.Inline.Rows {
		for _, button := range row {
			if button.Text == "Отмена" && button.Data == "mtg:cancelinput" {
				cancelFound = true
			}
		}
	}
	assert.True(t, cancelFound)

	fake.callback(service, 100, "mtg:cancelinput")
	state, err := st.Dialog(ctx, 100)
	require.NoError(t, err)
	assert.Empty(t, state.Flow)
	assert.Empty(t, state.Step)
	assert.Contains(t, fake.lastText().text, "Публикация")
}

func TestInputCancelForNewMeetingReturnsMainMenu(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	fake.send(service, 100, "Новая встреча")
	last := fake.lastText()
	require.NotNil(t, last.markup.Inline)
	require.Len(t, last.markup.Inline.Rows, 1)
	assert.Equal(t, "mtg:cancelinput", last.markup.Inline.Rows[0][0].Data)

	fake.callback(service, 100, "mtg:cancelinput")
	state, err := st.Dialog(ctx, 100)
	require.NoError(t, err)
	assert.Empty(t, state.Flow)
	assert.Empty(t, state.Step)
	assert.Contains(t, fake.lastText().text, "Здравствуйте")
}

func TestMeetingCardIsMultiline(t *testing.T) {
	st, fake, service := newService(t)
	createMeeting(t, st, fake, service)

	text := fake.lastText().text
	assert.Contains(t, text, "\n")
	assert.Contains(t, text, "📅")
	assert.Contains(t, text, "Темы")
	assert.Contains(t, text, "TBD")
	assert.Contains(t, text, "Публикация:")
	assert.Contains(t, text, "Чердак Чая")
}

func TestSyncPublicationRepublishesMissingMessage(t *testing.T) {
	for name, editErr := range map[string]error{
		"message gone": fmt.Errorf("%w, message to edit not found", tgbot.ErrorBadRequest),
		"guard":        &telegram.GuardError{ChatID: -1003121631961, Operation: "edit_message_caption"},
	} {
		t.Run(name, func(t *testing.T) {
			st, fake, service := newService(t)
			ctx := context.Background()
			m := createMeeting(t, st, fake, service)
			require.Len(t, fake.photos, 1)
			publication, err := st.Publication(ctx, m.ID)
			require.NoError(t, err)
			oldMessageID := publication.TGMessageID

			fake.captionErr = editErr
			fake.callback(service, 100, fmt.Sprintf("mtg:sync:%d", m.ID))

			require.Len(t, fake.photos, 2)
			publication, err = st.Publication(ctx, m.ID)
			require.NoError(t, err)
			assert.Equal(t, "active", publication.State)
			assert.NotEqual(t, oldMessageID, publication.TGMessageID)
			assert.Contains(t, fake.photos[1].caption, "TBD")
		})
	}
}

func TestSyncPublicationReuploadsInvalidPosterFileID(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	m := createMeeting(t, st, fake, service)
	require.Len(t, fake.photos, 1)

	fake.photoErr = func(photo telegram.Photo) error {
		if photo.FileID != "" {
			return fmt.Errorf("%w, Bad Request: wrong file identifier/HTTP URL specified", tgbot.ErrorBadRequest)
		}
		return nil
	}
	oldPoster, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	fake.captionErr = fmt.Errorf("%w, message to edit not found", tgbot.ErrorBadRequest)
	fake.callback(service, 100, fmt.Sprintf("mtg:sync:%d", m.ID))

	require.Len(t, fake.photos, 2)
	poster, err := st.TelegramPoster(ctx, m.ID)
	require.NoError(t, err)
	assert.NotEqual(t, oldPoster.TGFileID, poster.TGFileID)
	assert.Equal(t, "", fake.photos[1].photo.FileID)
}

func TestEditTitleAndDescription(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	m := createMeeting(t, st, fake, service)

	fake.callback(service, 100, fmt.Sprintf("mtg:title:%d", m.ID))
	fake.send(service, 100, "Название встречи")
	updated, err := st.Meeting(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, "Название встречи", updated.Title)
	require.NotEmpty(t, fake.captions)
	assert.Contains(t, fake.captions[len(fake.captions)-1].caption, "Название встречи")
	assert.Contains(t, fake.lastText().text, "Название встречи")

	fake.callback(service, 100, fmt.Sprintf("mtg:description:%d", m.ID))
	fake.send(service, 100, "Описание встречи")
	updated, err = st.Meeting(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, "Описание встречи", updated.Description)
	assert.Contains(t, fake.captions[len(fake.captions)-1].caption, "Описание встречи")
	card := fake.lastText().text
	assert.Contains(t, card, "Название встречи\n\n📅")
	date := strings.Index(card, "📅")
	place := strings.Index(card, "📍")
	description := strings.Index(card, "Описание встречи")
	assert.True(t, date < place && place < description)
}

func TestVisitorSubmitsApplication(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	fake.send(service, 999, "/start")
	fake.send(service, 999, "Подать заявку")
	state, err := st.Dialog(ctx, 999)
	require.NoError(t, err)
	assert.Equal(t, "application", state.Flow)
	assert.Equal(t, "message", state.Step)
	assert.Contains(t, fake.lastText().text, "Отправьте текст заявки")

	fake.send(service, 999, "   ")
	assert.Contains(t, fake.lastText().text, "не может быть пустой")
	state, err = st.Dialog(ctx, 999)
	require.NoError(t, err)
	assert.Equal(t, "application", state.Flow)

	text := "Хочу вступить в клуб, читаю мистику и хожу на встречи."
	fake.send(service, 999, text)
	assert.Contains(t, fake.lastText().text, "Заявка принята")

	app, err := st.LatestApplication(ctx, 999)
	require.NoError(t, err)
	assert.Equal(t, text, app.Message)
	assert.Equal(t, "pending", app.Status)
	assert.Equal(t, "Посетитель", app.ApplicantName)

	state, err = st.Dialog(ctx, 999)
	require.NoError(t, err)
	assert.Empty(t, state.Flow)

	audit, err := st.AuditEntries(ctx, 10)
	require.NoError(t, err)
	require.NotEmpty(t, audit)
	assert.Equal(t, "application.submitted", audit[0].Action)
	assert.Equal(t, "applicant", audit[0].ActorType)

	fake.send(service, 999, "Подать заявку")
	assert.Contains(t, fake.lastText().text, "На рассмотрении")

	_, err = st.SubmitApplication(ctx, store.Application{UserTGID: 999, Message: "Ещё"}, time.Now().Unix(), store.AuditEntry{})
	assert.ErrorIs(t, err, store.ErrActiveApplication)

	entries, err := st.ErrorEntries(ctx, 10)
	require.NoError(t, err)
	noRecipients := false
	for _, entry := range entries {
		if entry.Operation == "application.no_recipients" {
			noRecipients = true
		}
	}
	assert.True(t, noRecipients)
}

func TestVisitorCancelTextDoesNotSubmitApplication(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	fake.send(service, 999, "/start")
	fake.send(service, 999, "Подать заявку")
	fake.send(service, 999, "Отмена")

	state, err := st.Dialog(ctx, 999)
	require.NoError(t, err)
	assert.Empty(t, state.Flow)
	_, err = st.LatestApplication(ctx, 999)
	assert.True(t, store.ErrNoRows(err))

	audit, err := st.AuditEntries(ctx, 10)
	require.NoError(t, err)
	assert.Empty(t, audit)
	for _, message := range fake.texts {
		assert.NotContains(t, message.text, "Заявка принята")
	}
}

func TestStartApplyDeepLinkStartsApplication(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	fake.send(service, 999, "/start apply")
	state, err := st.Dialog(ctx, 999)
	require.NoError(t, err)
	assert.Equal(t, "application", state.Flow)
	assert.Equal(t, "message", state.Step)
	assert.Contains(t, fake.lastText().text, "Отправьте текст заявки")
	assert.NotContains(t, fake.lastText().text, "Здравствуйте")
}

func TestStartApplyDeepLinkWithBotSuffixSubmitsApplication(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	fake.send(service, 999, "/start@misk_bot apply")
	assert.Contains(t, fake.lastText().text, "Отправьте текст заявки")

	fake.send(service, 999, "Хочу вступить в клуб")
	assert.Contains(t, fake.lastText().text, "Заявка принята")
	app, err := st.LatestApplication(ctx, 999)
	require.NoError(t, err)
	assert.Equal(t, "pending", app.Status)
}

func TestUnknownStartPayloadFallsBackToVisitorMenu(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	fake.send(service, 999, "/start unknown")
	assert.Contains(t, fake.lastText().text, "Подайте заявку")
	state, err := st.Dialog(ctx, 999)
	require.NoError(t, err)
	assert.Empty(t, state.Flow)
}

func TestAdminStartApplyDoesNotStartApplication(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	fake.send(service, 100, "/start apply")
	last := fake.lastText()
	assert.Contains(t, last.text, "администратор")
	assert.NotContains(t, last.text, "Отправьте текст заявки")
	require.NotNil(t, last.markup.Reply)
	var buttons []string
	for _, row := range last.markup.Reply.Rows {
		buttons = append(buttons, row...)
	}
	assert.Contains(t, buttons, "Новая встреча")
	state, err := st.Dialog(ctx, 100)
	require.NoError(t, err)
	assert.Empty(t, state.Flow)
}

func TestMissingClubIDsAreReportedAndApplicationIsAccepted(t *testing.T) {
	st, fake, service := newServiceWithClubs(t, 0, 0)
	ctx := context.Background()

	fake.send(service, 999, "/start")
	fake.send(service, 999, "Подать заявку")
	fake.send(service, 999, "Заявка без настроенных клубных ID")

	app, err := st.LatestApplication(ctx, 999)
	require.NoError(t, err)
	assert.Equal(t, "pending", app.Status)

	entries, err := st.ErrorEntries(ctx, 10)
	require.NoError(t, err)
	found := false
	for _, entry := range entries {
		if entry.Operation == "membership.not_configured" {
			found = true
		}
	}
	assert.True(t, found)

	observations, err := st.MembershipObservations(ctx, 10)
	require.NoError(t, err)
	assert.Empty(t, observations)
}

func TestChannelMembershipBlocksApplication(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	fake.send(service, 998, "/start")
	fake.send(service, 998, "Подать заявку")
	// Вступил, пока писал заявку.
	fake.members[-200] = map[int64]telegram.MemberState{998: telegram.MemberStateMember}
	fake.send(service, 998, "Заявка")

	assert.Contains(t, fake.lastText().text, "уже состоите в клубе")
	_, err := st.LatestApplication(ctx, 998)
	assert.True(t, store.ErrNoRows(err))
}

func TestNotificationDeliveryFailureKeepsApplication(t *testing.T) {
	st, fake, service, path := newServiceWithPath(t)
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Exec("UPDATE setting SET value = '[300]' WHERE key = 'application.notification_recipients'")
	require.NoError(t, err)
	fake.sendErr = map[int64]error{300: errors.New("recipient is unavailable")}

	fake.send(service, 999, "/start")
	fake.send(service, 999, "Подать заявку")
	fake.send(service, 999, "Заявка при сбое уведомления")

	app, err := st.LatestApplication(ctx, 999)
	require.NoError(t, err)
	assert.Equal(t, "pending", app.Status)

	entries, err := st.ErrorEntries(ctx, 10)
	require.NoError(t, err)
	found := false
	for _, entry := range entries {
		if entry.Operation == "application.notify_failed" {
			found = true
		}
	}
	assert.True(t, found)
}

func TestVisitorAlreadyMemberIsRejected(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	fake.send(service, 999, "/start")
	fake.send(service, 999, "Подать заявку")
	// Вступил, пока писал заявку.
	fake.members[-100] = map[int64]telegram.MemberState{999: telegram.MemberStateMember}
	fake.send(service, 999, "Пусть примут")

	assert.Contains(t, fake.lastText().text, "уже состоите в клубе")
	_, err := st.LatestApplication(ctx, 999)
	assert.True(t, store.ErrNoRows(err))

	observations, err := st.MembershipObservations(ctx, 10)
	require.NoError(t, err)
	require.NotEmpty(t, observations)
	foundMember := false
	for _, observation := range observations {
		assert.Equal(t, "lookup", observation.Source)
		if observation.Resource == "chat" && observation.State == "member" {
			foundMember = true
		}
	}
	assert.True(t, foundMember)
}

func TestMembershipLookupErrorAcceptsApplication(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	fake.memberErr = errors.New("telegram is unavailable")

	fake.send(service, 999, "/start")
	fake.send(service, 999, "Подать заявку")
	fake.send(service, 999, "Заявка при недоступной проверке")

	app, err := st.LatestApplication(ctx, 999)
	require.NoError(t, err)
	assert.Equal(t, "pending", app.Status)

	errorsLogged, err := st.ErrorEntries(ctx, 10)
	require.NoError(t, err)
	found := false
	for _, entry := range errorsLogged {
		if entry.Operation == "membership.lookup_failed" {
			found = true
		}
	}
	assert.True(t, found)
}

func TestRepeatSubmissionWaitsForDelay(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	fake.send(service, 999, "/start")
	fake.send(service, 999, "Подать заявку")
	fake.send(service, 999, "Первая заявка")
	app, err := st.LatestApplication(ctx, 999)
	require.NoError(t, err)
	_, err = st.DecideApplication(ctx, app.ID, "rejected", "Пока рано", time.Now().Add(72*time.Hour).Unix(), time.Now().Unix(), store.AuditEntry{
		Action: "application.rejected", ActorTGID: 100, ActorName: "Админ",
	})
	require.NoError(t, err)

	fake.send(service, 999, "Подать заявку")
	assert.Contains(t, fake.lastText().text, "Повторная заявка будет доступна")

	latest, err := st.LatestApplication(ctx, 999)
	require.NoError(t, err)
	assert.Equal(t, app.ID, latest.ID)
	assert.Equal(t, "rejected", latest.Status)
}

func TestApplicationNotificationUsesPreview(t *testing.T) {
	st, fake, service, path := newServiceWithPath(t)
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+path+"?_foreign_keys=1")
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Exec("UPDATE setting SET value = '[300]' WHERE key = 'application.notification_recipients'")
	require.NoError(t, err)

	fake.send(service, 999, "/start")
	fake.send(service, 999, "Подать заявку")
	long := strings.Repeat("очень длинный текст заявки ", 40)
	fake.send(service, 999, long)

	notification := ""
	for _, message := range fake.texts {
		if message.chatID == 300 {
			notification = message.text
		}
	}
	require.NotEmpty(t, notification)
	assert.Contains(t, notification, "#")
	assert.Contains(t, notification, "Посетитель")
	assert.NotContains(t, notification, long)

	app, err := st.LatestApplication(ctx, 999)
	require.NoError(t, err)
	assert.Equal(t, strings.TrimSpace(long), app.Message)
}

func seedApplication(t *testing.T, st *store.Store, userID int64, text string, now int64) store.Application {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, st.SaveUser(ctx, store.ClubUser{TGID: userID, FirstName: fmt.Sprintf("Гость %d", userID)}))
	app, err := st.SubmitApplication(ctx, store.Application{
		UserTGID:      userID,
		Message:       text,
		ApplicantName: fmt.Sprintf("Гость %d", userID),
	}, now, store.AuditEntry{Action: "application.submitted", ActorType: "applicant", ActorTGID: userID})
	require.NoError(t, err)
	return app
}

func TestApplicationQueueShowsActiveAndHistory(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	active := seedApplication(t, st, 901, "Активная заявка", time.Now().Unix())
	approved := seedApplication(t, st, 902, "Одобренная заявка", time.Now().Unix())
	_, err := st.DecideApplication(ctx, approved.ID, "approved", "", 0, time.Now().Unix(), store.AuditEntry{
		Action: "application.approved", ActorTGID: 100, ActorName: "Админ",
	})
	require.NoError(t, err)
	rejected := seedApplication(t, st, 903, "Отклонённая заявка", time.Now().Unix())
	_, err = st.DecideApplication(ctx, rejected.ID, "rejected", "Не сейчас", time.Now().Add(24*time.Hour).Unix(), time.Now().Unix(), store.AuditEntry{
		Action: "application.rejected", ActorTGID: 100, ActorName: "Админ",
	})
	require.NoError(t, err)

	fake.callback(service, 100, "app:list:active:0")
	activeText := fake.lastText()
	assert.Contains(t, activeText.text, "Активные заявки (2)")
	require.NotNil(t, activeText.markup.Inline)
	activeOpened := map[int64]bool{}
	for _, row := range activeText.markup.Inline.Rows {
		for _, button := range row {
			if id, ok := testCallbackID(button.Data, "app:open:"); ok {
				activeOpened[id] = true
			}
		}
	}
	assert.True(t, activeOpened[active.ID])
	assert.True(t, activeOpened[approved.ID])
	assert.False(t, activeOpened[rejected.ID])

	fake.callback(service, 100, "app:list:history:0")
	historyText := fake.lastText()
	assert.Contains(t, historyText.text, "История заявок (1)")
	historyOpened := map[int64]bool{}
	for _, row := range historyText.markup.Inline.Rows {
		for _, button := range row {
			if id, ok := testCallbackID(button.Data, "app:open:"); ok {
				historyOpened[id] = true
			}
		}
	}
	assert.True(t, historyOpened[rejected.ID])
	assert.False(t, historyOpened[active.ID])
}

func TestApplicationQueuePaginates(t *testing.T) {
	st, fake, service := newService(t)
	now := time.Now().Unix()
	for i := int64(0); i < 6; i++ {
		seedApplication(t, st, 910+i, fmt.Sprintf("Заявка %d", i), now+int64(i))
	}

	fake.callback(service, 100, "app:list:active:0")
	first := fake.lastText()
	require.NotNil(t, first.markup.Inline)
	opened := 0
	nextFound := false
	for _, row := range first.markup.Inline.Rows {
		for _, button := range row {
			if strings.HasPrefix(button.Data, "app:open:") {
				opened++
			}
			if button.Data == "app:list:active:5" {
				nextFound = true
			}
		}
	}
	assert.Equal(t, 5, opened)
	assert.True(t, nextFound)

	fake.callback(service, 100, "app:list:active:5")
	second := fake.lastText()
	opened = 0
	prevFound := false
	for _, row := range second.markup.Inline.Rows {
		for _, button := range row {
			if strings.HasPrefix(button.Data, "app:open:") {
				opened++
			}
			if button.Data == "app:list:active:0" {
				prevFound = true
			}
		}
	}
	assert.Equal(t, 1, opened)
	assert.True(t, prevFound)
}

func TestApplicationCardShowsFullMessageAndDecisionButtons(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	text := "Полный текст заявки, который должен быть виден администратору целиком."
	app := seedApplication(t, st, 920, text, time.Now().Unix())

	fake.callback(service, 100, fmt.Sprintf("app:open:%d", app.ID))
	card := fake.lastText()
	assert.Contains(t, card.text, text)
	assert.Contains(t, card.text, "На рассмотрении")
	assert.Contains(t, card.text, "Telegram ID: 920")
	require.NotNil(t, card.markup.Inline)
	hasApprove := false
	hasReject := false
	for _, row := range card.markup.Inline.Rows {
		for _, button := range row {
			if button.Data == fmt.Sprintf("app:approve:%d", app.ID) {
				hasApprove = true
			}
			if button.Data == fmt.Sprintf("app:reject:%d", app.ID) {
				hasReject = true
			}
		}
	}
	assert.True(t, hasApprove)
	assert.True(t, hasReject)

	_, err := st.DecideApplication(ctx, app.ID, "approved", "", 0, time.Now().Unix(), store.AuditEntry{
		Action: "application.approved", ActorTGID: 100, ActorName: "Админ",
	})
	require.NoError(t, err)
	fake.callback(service, 100, fmt.Sprintf("app:open:%d", app.ID))
	approvedCard := fake.lastText()
	assert.Contains(t, approvedCard.text, "Одобрена, ожидает добавления")
	assert.Contains(t, approvedCard.text, "не истекает")
	for _, row := range approvedCard.markup.Inline.Rows {
		for _, button := range row {
			assert.NotEqual(t, "app:approve:"+strconv.FormatInt(app.ID, 10), button.Data)
			assert.NotEqual(t, "app:reject:"+strconv.FormatInt(app.ID, 10), button.Data)
		}
	}
}

func TestNonAdminCannotOpenApplicationCard(t *testing.T) {
	st, fake, service := newService(t)
	app := seedApplication(t, st, 930, "Заявка", time.Now().Unix())

	fake.callback(service, 999, fmt.Sprintf("app:open:%d", app.ID))
	assert.Equal(t, "Этот бот предназначен для администраторов клуба.", fake.lastText().text)
}

func messageUnits(text string) int {
	return len(utf16.Encode([]rune(text)))
}

func chatMessages(fake *fakeTelegram, chatID int64) []string {
	var messages []string
	for _, message := range fake.texts {
		if message.chatID == chatID {
			messages = append(messages, message.text)
		}
	}
	return messages
}

func TestLongApplicationCardIsDeliveredInParts(t *testing.T) {
	st, fake, service := newService(t)
	text := strings.Repeat("Длинная заявка с подробностями. ", 500)
	app := seedApplication(t, st, 960, text, time.Now().Unix())

	fake.callback(service, 100, fmt.Sprintf("app:open:%d", app.ID))

	messages := chatMessages(fake, 100)
	require.Greater(t, len(messages), 1)
	var joined strings.Builder
	for _, message := range messages {
		assert.LessOrEqual(t, messageUnits(message), 4096)
		joined.WriteString(message)
	}
	assert.Contains(t, joined.String(), text)
	assert.Contains(t, messages[0], fmt.Sprintf("Заявка #%d", app.ID))
	require.NotNil(t, fake.texts[0].markup.Inline)
}

func TestLongRejectionReasonIsDeliveredInParts(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	app := seedApplication(t, st, 961, "Заявка", time.Now().Unix())
	reason := strings.Repeat("Причина отказа с объяснением. ", 400)

	fake.callback(service, 100, fmt.Sprintf("app:reject:%d", app.ID))
	fake.send(service, 100, reason)

	rejected, err := st.Application(ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "rejected", rejected.Status)

	messages := chatMessages(fake, 961)
	require.Greater(t, len(messages), 1)
	var joined strings.Builder
	for _, message := range messages {
		assert.LessOrEqual(t, messageUnits(message), 4096)
		joined.WriteString(message)
	}
	assert.Contains(t, joined.String(), strings.TrimSpace(reason))
	assert.Contains(t, joined.String(), "Повторная заявка доступна")
}

func applicantMessages(fake *fakeTelegram, userID int64) []string {
	var messages []string
	for _, message := range fake.texts {
		if message.chatID == userID {
			messages = append(messages, message.text)
		}
	}
	return messages
}

func TestApproveApplicationIsIdempotent(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	app := seedApplication(t, st, 940, "Прошу одобрить", time.Now().Unix())

	fake.callback(service, 100, fmt.Sprintf("app:approve:%d", app.ID))
	approved, err := st.Application(ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "approved_waiting", approved.Status)

	messages := applicantMessages(fake, 940)
	require.Len(t, messages, 1)
	assert.Contains(t, messages[0], "одобрена")

	fake.callback(service, 100, fmt.Sprintf("app:approve:%d", app.ID))
	assert.Contains(t, fake.lastText().text, "Решение уже принято")

	approved, err = st.Application(ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "approved_waiting", approved.Status)
	assert.Len(t, applicantMessages(fake, 940), 1)

	audit, err := st.AuditEntries(ctx, 10)
	require.NoError(t, err)
	approvedAudits := 0
	for _, entry := range audit {
		if entry.Action == "application.approved" {
			approvedAudits++
		}
	}
	assert.Equal(t, 1, approvedAudits)
}

func TestRejectApplicationRequiresReasonAndSetsRepeatDate(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	app := seedApplication(t, st, 941, "Заявка на отказ", time.Now().Unix())

	fake.callback(service, 100, fmt.Sprintf("app:reject:%d", app.ID))
	assert.Contains(t, fake.lastText().text, "Отправьте причину отказа")
	state, err := st.Dialog(ctx, 100)
	require.NoError(t, err)
	assert.Equal(t, "application_review", state.Flow)
	assert.Equal(t, app.ID, state.ApplicationID)

	fake.send(service, 100, "")
	assert.Contains(t, fake.lastText().text, "не может быть пустой")
	stillPending, err := st.Application(ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "pending", stillPending.Status)

	fake.send(service, 100, "Сейчас клуб не набирает участников")
	rejected, err := st.Application(ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "rejected", rejected.Status)
	require.True(t, rejected.RepeatAfter.Valid)
	assert.InDelta(t, time.Now().Add(7*24*time.Hour).Unix(), rejected.RepeatAfter.Int64, 120)

	messages := applicantMessages(fake, 941)
	require.Len(t, messages, 1)
	assert.Contains(t, messages[0], "Сейчас клуб не набирает участников")
	assert.Contains(t, messages[0], "Повторная заявка доступна")

	state, err = st.Dialog(ctx, 100)
	require.NoError(t, err)
	assert.Empty(t, state.Flow)

	// Повторная stale-кнопка не меняет решение и не дублирует ответ.
	fake.callback(service, 100, fmt.Sprintf("app:reject:%d", app.ID))
	assert.Contains(t, fake.lastText().text, "Решение уже принято")
	assert.Len(t, applicantMessages(fake, 941), 1)
}

func TestCancelRejectReasonKeepsApplication(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	app := seedApplication(t, st, 942, "Заявка", time.Now().Unix())

	fake.callback(service, 100, fmt.Sprintf("app:reject:%d", app.ID))
	fake.callback(service, 100, "mtg:cancelinput")

	stillPending, err := st.Application(ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "pending", stillPending.Status)
	state, err := st.Dialog(ctx, 100)
	require.NoError(t, err)
	assert.Empty(t, state.Flow)
	assert.Contains(t, fake.lastText().text, "Текст заявки")
}

func TestApplicantDeliveryFailureDoesNotRollbackDecision(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	app := seedApplication(t, st, 943, "Заявка", time.Now().Unix())
	fake.sendErr = map[int64]error{943: errors.New("bot was blocked by the user")}

	fake.callback(service, 100, fmt.Sprintf("app:approve:%d", app.ID))

	approved, err := st.Application(ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "approved_waiting", approved.Status)
	assert.Empty(t, applicantMessages(fake, 943))

	entries, err := st.ErrorEntries(ctx, 10)
	require.NoError(t, err)
	found := false
	for _, entry := range entries {
		if entry.Operation == "application.applicant_notify_failed" {
			found = true
			assert.NotContains(t, entry.Context, "Заявка")
		}
	}
	assert.True(t, found)
}

func welcomeMessages(fake *fakeTelegram) []string {
	var messages []string
	for _, message := range fake.texts {
		if message.chatID == -100 && strings.Contains(message.text, "Добро пожаловать") {
			messages = append(messages, message.text)
		}
	}
	return messages
}

func TestChannelMembershipClosesApplicationWithoutWelcome(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	app := seedApplication(t, st, 950, "Заявка", time.Now().Unix())

	service.HandleUpdate(ctx, chatMemberUpdateWithState(7001, -200, 950, models.ChatMemberTypeLeft, models.ChatMemberTypeMember))

	closed, err := st.Application(ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "closed", closed.Status)
	assert.Empty(t, welcomeMessages(fake))

	audit, err := st.AuditEntries(ctx, 10)
	require.NoError(t, err)
	actions := make([]string, 0, len(audit))
	for _, entry := range audit {
		actions = append(actions, entry.Action)
	}
	assert.Contains(t, actions, "application.closed_membership")
}

func TestChatMembershipClosesApplicationAndWelcomes(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	app := seedApplication(t, st, 951, "Заявка", time.Now().Unix())

	service.HandleUpdate(ctx, chatMemberUpdateWithState(7002, -100, 951, models.ChatMemberTypeLeft, models.ChatMemberTypeMember))

	closed, err := st.Application(ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "closed", closed.Status)

	welcome := welcomeMessages(fake)
	require.Len(t, welcome, 1)
	assert.Contains(t, welcome[0], "Участник")

	audit, err := st.AuditEntries(ctx, 10)
	require.NoError(t, err)
	welcomeAudit := false
	for _, entry := range audit {
		if entry.Action == "application.welcome_rendered" {
			welcomeAudit = true
			assert.Contains(t, entry.Details, `"template_key":"welcome"`)
			assert.Contains(t, entry.Details, `"text":"Добро пожаловать в клуб, Участник!"`)
			assert.Equal(t, "system", entry.ActorType)
		}
	}
	assert.True(t, welcomeAudit)
}

func TestLeaveDoesNotCloseApplicationOrWelcome(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	app := seedApplication(t, st, 952, "Заявка", time.Now().Unix())

	service.HandleUpdate(ctx, chatMemberUpdateWithState(7003, -100, 952, models.ChatMemberTypeMember, models.ChatMemberTypeLeft))

	pending, err := st.Application(ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "pending", pending.Status)
	assert.Empty(t, welcomeMessages(fake))

	observations, err := st.MembershipObservations(ctx, 10)
	require.NoError(t, err)
	require.NotEmpty(t, observations)
	assert.Equal(t, "left", observations[0].State)
}

func TestDuplicateMembershipUpdateDoesNotRepeatWelcome(t *testing.T) {
	_, fake, service := newService(t)
	ctx := context.Background()
	update := chatMemberUpdateWithState(7004, -100, 953, models.ChatMemberTypeLeft, models.ChatMemberTypeMember)

	service.HandleUpdate(ctx, update)
	service.HandleUpdate(ctx, update)

	assert.Len(t, welcomeMessages(fake), 1)
}

func TestChatMemberWithoutApplicationWelcomes(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()

	service.HandleUpdate(ctx, chatMemberUpdateWithState(7005, -100, 954, models.ChatMemberTypeLeft, models.ChatMemberTypeMember))

	assert.Len(t, welcomeMessages(fake), 1)
	observations, err := st.MembershipObservations(ctx, 10)
	require.NoError(t, err)
	require.Len(t, observations, 1)
	assert.Equal(t, int64(954), observations[0].UserID)
	assert.Equal(t, "member", observations[0].State)
}

func TestWelcomeDeliveryFailureKeepsMembership(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	app := seedApplication(t, st, 955, "Заявка", time.Now().Unix())
	fake.sendErr = map[int64]error{-100: errors.New("chat not found")}

	service.HandleUpdate(ctx, chatMemberUpdateWithState(7006, -100, 955, models.ChatMemberTypeLeft, models.ChatMemberTypeMember))

	closed, err := st.Application(ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "closed", closed.Status)
	observations, err := st.MembershipObservations(ctx, 10)
	require.NoError(t, err)
	require.Len(t, observations, 1)

	entries, err := st.ErrorEntries(ctx, 10)
	require.NoError(t, err)
	found := false
	for _, entry := range entries {
		if entry.Operation == "application.welcome_failed" {
			found = true
			assert.NotContains(t, entry.Context, "Участник")
		}
	}
	assert.True(t, found)
}

func TestSkipDescriptionKeepsExistingValue(t *testing.T) {
	st, fake, service := newService(t)
	ctx := context.Background()
	m := createMeeting(t, st, fake, service)

	require.NoError(t, st.UpdateMeeting(ctx, m.ID, map[string]any{"description": "Старое описание"}, store.AuditEntry{Action: "meeting.description_changed"}))
	fake.callback(service, 100, fmt.Sprintf("mtg:description:%d", m.ID))
	fake.callback(service, 100, "mtg:skipdescription")

	updated, err := st.Meeting(ctx, m.ID)
	require.NoError(t, err)
	assert.Equal(t, "Старое описание", updated.Description)
}

func testCallbackID(data, prefix string) (int64, bool) {
	rest, ok := strings.CutPrefix(data, prefix)
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

func TestMemberIsNotOfferedApplication(t *testing.T) {
	for name, resource := range map[string]int64{"chat only": -100, "channel only": -200} {
		t.Run(name, func(t *testing.T) {
			st, fake, service := newService(t)
			ctx := context.Background()
			fake.members[resource] = map[int64]telegram.MemberState{999: telegram.MemberStateMember}

			for _, text := range []string{"/start", "привет"} {
				fake.send(service, 999, text)
				last := fake.lastText()
				assert.Contains(t, last.text, "Вы участник клуба")
				assert.Nil(t, last.markup.Reply)
				assert.True(t, last.markup.RemoveReply)
			}

			for _, text := range []string{"/start apply", "Подать заявку"} {
				fake.send(service, 999, text)
				assert.Contains(t, fake.lastText().text, "уже состоите в клубе")
				state, err := st.Dialog(ctx, 999)
				require.NoError(t, err)
				assert.Empty(t, state.Flow)
			}
			_, err := st.LatestApplication(ctx, 999)
			assert.True(t, store.ErrNoRows(err))
		})
	}
}
