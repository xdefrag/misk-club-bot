// Package texts рендерит шаблоны из базы и форматирует русские даты.
package texts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"text/template"
	"time"

	"misk-club-bot/internal/store"
)

// Texts получает шаблоны из базы.
type Texts struct {
	store *store.Store
}

// Rendered — готовый текст и сведения о версии шаблона.
type Rendered struct {
	Text              string
	TemplateKey       string
	TemplateVersionID int64
}

// New создаёт службу шаблонов.
func New(st *store.Store) *Texts {
	return &Texts{store: st}
}

// Render получает активную версию шаблона и подставляет переменные.
func (t *Texts) Render(ctx context.Context, key string, vars map[string]any) (Rendered, error) {
	version, err := t.store.ActiveTemplate(ctx, key)
	if err != nil {
		return Rendered{}, fmt.Errorf("load template %q: %w", key, err)
	}
	text, err := execute(key, version.Text, vars)
	if err != nil {
		return Rendered{}, err
	}
	return Rendered{Text: text, TemplateKey: key, TemplateVersionID: version.ID}, nil
}

// ValidateAll разбирает все активные шаблоны при старте.
func (t *Texts) ValidateAll(ctx context.Context) error {
	versions, err := t.store.ActiveTemplates(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, version := range versions {
		if _, err := template.New(version.TemplateKey).Option("missingkey=error").Parse(version.Text); err != nil {
			errs = append(errs, fmt.Errorf("template %q: %w", version.TemplateKey, err))
		}
	}
	return errors.Join(errs...)
}

func execute(key, source string, vars map[string]any) (string, error) {
	tmpl, err := template.New(key).Option("missingkey=error").Parse(source)
	if err != nil {
		return "", fmt.Errorf("parse template %q: %w", key, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, vars); err != nil {
		return "", fmt.Errorf("render template %q: %w", key, err)
	}
	return buf.String(), nil
}

var months = [...]string{
	"января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря",
}

var weekdays = [...]string{
	"воскресенье", "понедельник", "вторник", "среда",
	"четверг", "пятница", "суббота",
}

// DefaultPlace — место встречи по умолчанию.
const DefaultPlace = "Чердак Чая, Белград"

var belgradeLocation = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		return time.FixedZone("CET", 60*60)
	}
	return loc
}()

// Location возвращает часовой пояс Белграда.
func Location() *time.Location {
	return belgradeLocation
}

// Date форматирует дату как «12 декабря 2026».
func Date(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), months[int(t.Month())-1], t.Year())
}

// Weekday возвращает день недели как «суббота».
func Weekday(t time.Time) string {
	return weekdays[int(t.Weekday())]
}

// Clock форматирует время как «19:00».
func Clock(t time.Time) string {
	return t.Format("15:04")
}

// TopicsList форматирует темы списком с чередующимися точками-эмодзи.
func TopicsList(topics []string) string {
	if len(topics) == 0 {
		return ""
	}
	var b strings.Builder
	for i, topic := range topics {
		if i > 0 {
			b.WriteByte('\n')
		}
		bullet := "●"
		if i%2 == 1 {
			bullet = "○"
		}
		fmt.Fprintf(&b, "%s %s", bullet, topic)
	}
	return b.String()
}

// TopicsShort форматирует темы через запятую.
func TopicsShort(topics []string) string {
	if len(topics) == 0 {
		return "темы уточняются"
	}
	return strings.Join(topics, ", ")
}
