package texts_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/store"
	"misk-club-bot/internal/texts"
)

func TestSeedTemplatesParseAndRender(t *testing.T) {
	st, err := store.Open(context.Background(), t.TempDir())
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	service := texts.New(st)
	require.NoError(t, service.ValidateAll(context.Background()))

	out, err := service.Render(context.Background(), "bot.start.admin", map[string]any{"Name": "Иван"})
	require.NoError(t, err)
	assert.Contains(t, out.Text, "Иван")
	assert.Equal(t, "bot.start.admin", out.TemplateKey)
	assert.NotZero(t, out.TemplateVersionID)

	announcement, err := service.Render(context.Background(), "announcement", map[string]any{
		"ClubName": "Институт Мискатоник",
		"Weekday":  "суббота",
		"Date":     "12 декабря 2026",
		"Time":     "19:00",
		"Place":    "Белград",
		"Topics":   "1. Тема",
	})
	require.NoError(t, err)
	assert.Contains(t, announcement.Text, "Институт Мискатоник")
	assert.Contains(t, announcement.Text, "Белград")
	assert.Contains(t, announcement.Text, "1. Тема")
}

func TestMissingVariableIsError(t *testing.T) {
	st, err := store.Open(context.Background(), t.TempDir())
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	service := texts.New(st)
	_, err = service.Render(context.Background(), "bot.start.admin", map[string]any{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Name")
}

func TestFormatting(t *testing.T) {
	loc := texts.Location()
	when := time.Date(2026, 12, 12, 19, 0, 0, 0, loc)
	assert.Equal(t, "12 декабря 2026", texts.Date(when))
	assert.Equal(t, "суббота", texts.Weekday(when))
	assert.Equal(t, "19:00", texts.Clock(when))
	assert.Equal(t, "1. Одна\n2. Две", texts.TopicsNumbered([]string{"Одна", "Две"}))
	assert.Equal(t, "темы уточняются", texts.TopicsShort(nil))
	assert.Equal(t, "Одна, Две", texts.TopicsShort([]string{"Одна", "Две"}))
}
