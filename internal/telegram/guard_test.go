package telegram

import (
	"context"
	"errors"
	"testing"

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
