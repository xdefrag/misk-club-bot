package texts_test

import (
	"context"
	"strings"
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
		"ClubName":    "Институт Мискатоник",
		"Weekday":     "суббота",
		"Date":        "12 декабря 2026",
		"DateNumeric": "12.12.2026",
		"Time":        "19:00",
		"Place":       "Белград",
		"Topics":      "● Тема",
		"Title":       "Тестовая встреча",
		"Description": "Описание встречи",
	})
	require.NoError(t, err)
	assert.Contains(t, announcement.Text, "Тестовая встреча")
	assert.Contains(t, announcement.Text, "Описание встречи")
	assert.Contains(t, announcement.Text, "12.12.2026")
	assert.Contains(t, announcement.Text, "Белград")
	assert.Contains(t, announcement.Text, "● Тема")
	assert.Contains(t, announcement.Text, "Цена: 500rsd")
	title := strings.Index(announcement.Text, "Тестовая встреча")
	date := strings.Index(announcement.Text, "12.12.2026")
	place := strings.Index(announcement.Text, "Белград")
	description := strings.Index(announcement.Text, "Описание встречи")
	topics := strings.Index(announcement.Text, "● Тема")
	assert.True(t, title < date && date < place && place < description && description < topics)
	assert.Contains(t, announcement.Text, "Тестовая встреча\n\n📅 12.12.2026 19:00")
}

func TestAnnouncementDefaults(t *testing.T) {
	st, err := store.Open(context.Background(), t.TempDir())
	require.NoError(t, err)
	defer func() { _ = st.Close() }()

	service := texts.New(st)
	announcement, err := service.Render(context.Background(), "announcement", map[string]any{
		"ClubName":    "Институт Мискатоник",
		"Weekday":     "среда",
		"Date":        "9 декабря 2026",
		"DateNumeric": "09.12.2026",
		"Time":        "19:00",
		"Place":       "",
		"Topics":      "",
		"Title":       "",
		"Description": "",
	})
	require.NoError(t, err)
	assert.Contains(t, announcement.Text, "TBD")
	assert.Contains(t, announcement.Text, "09.12.2026 19:00")
	assert.Contains(t, announcement.Text, `<a href="https://t.me/cardak_caja/670">Чердак Чая</a>`)
	assert.Contains(t, announcement.Text, "Темы\n\nTBD")
	assert.Contains(t, announcement.Text, `<a href="https://t.me/cardak_caja/645?single">чай</a>`)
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
	assert.Equal(t, "● Одна\n○ Две", texts.TopicsList([]string{"Одна", "Две"}))
	assert.Equal(t, "темы уточняются", texts.TopicsShort(nil))
	assert.Equal(t, "Одна, Две", texts.TopicsShort([]string{"Одна", "Две"}))
}
