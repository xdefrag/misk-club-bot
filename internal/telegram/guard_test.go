package telegram

import (
	"context"
	"errors"
	"fmt"
	"testing"

	tgbot "github.com/go-telegram/bot"
	"github.com/stretchr/testify/assert"
)

func TestEnvironmentGuard(t *testing.T) {
	var rejectedChat int64
	var rejectedOperation string
	client := &Client{
		clubChatID:    -100,
		clubChannelID: -200,
		guardReporter: func(_ context.Context, chatID int64, operation string) {
			rejectedChat = chatID
			rejectedOperation = operation
		},
	}

	ctx := context.Background()
	assert.NoError(t, client.guard(ctx, -100, "send_message"))
	assert.NoError(t, client.guard(ctx, -200, "send_photo"))
	assert.NoError(t, client.guard(ctx, 42, "send_message"))

	err := client.guard(ctx, -300, "send_message")
	assert.Error(t, err)
	assert.True(t, IsGuardError(err))
	assert.Equal(t, int64(-300), rejectedChat)
	assert.Equal(t, "send_message", rejectedOperation)
}

func TestGetChatMemberGuardRejectsForeignChat(t *testing.T) {
	var rejectedChat int64
	client := &Client{
		clubChatID:    -100,
		clubChannelID: -200,
		guardReporter: func(_ context.Context, chatID int64, _ string) {
			rejectedChat = chatID
		},
	}

	state, err := client.GetChatMember(context.Background(), 42, 7)
	assert.Error(t, err)
	assert.True(t, IsGuardError(err))
	assert.Empty(t, state)
	assert.Equal(t, int64(42), rejectedChat)
}

func TestRedactPayload(t *testing.T) {
	payload := `{"chat_id":1,"text":"секретная тема","caption":"секретное место","nested":{"text":"ещё текст"}}`
	got := redactPayload(payload)
	assert.NotContains(t, got, "секрет")
	assert.NotContains(t, got, "ещё текст")
	assert.Contains(t, got, "<redacted>")
}

func TestRedactToken(t *testing.T) {
	client := &Client{token: "123:secret"}
	err := client.redact(errors.New("Get https://api.telegram.org/bot123:secret/getFile: dial tcp"))
	assert.NotContains(t, err.Error(), "123:secret")
	assert.Contains(t, err.Error(), "***")
}

func TestRedactPreservesTelegramErrorChain(t *testing.T) {
	client := &Client{token: "123:secret"}

	gone := fmt.Errorf("%w, message to delete not found for https://api.telegram.org/bot123:secret/deleteMessage", tgbot.ErrorBadRequest)
	redactedGone := client.redact(gone)
	assert.NotContains(t, redactedGone.Error(), "123:secret")
	assert.True(t, errors.Is(redactedGone, tgbot.ErrorBadRequest))
	assert.True(t, IsMessageGone(redactedGone))

	notModified := fmt.Errorf("%w, message is not modified", tgbot.ErrorBadRequest)
	redactedNotModified := client.redact(notModified)
	assert.True(t, errors.Is(redactedNotModified, tgbot.ErrorBadRequest))
	assert.True(t, IsMessageNotModified(redactedNotModified))

	assert.False(t, IsMessageGone(client.redact(errors.New("network failure"))))
	assert.False(t, IsMessageNotModified(client.redact(errors.New("network failure"))))
}
