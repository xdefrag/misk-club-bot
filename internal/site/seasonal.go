package site

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"image"
	"strconv"
	"strings"
	"time"

	"misk-club-bot/internal/persona"
	"misk-club-bot/internal/texts"
)

// monthDay — день календаря без года: сезоны повторяются ежегодно.
type monthDay struct {
	month time.Month
	day   int
}

func (d monthDay) ordinal() int { return int(d.month)*100 + d.day }

// season — праздничная пасхалка: персона, которая стоит на главной сайта
// и Mini App, пока нет предстоящей встречи. Обе границы входят в период;
// если from позже to, период переходит через Новый год.
type season struct {
	persona  string
	from, to monthDay
}

// seasons — календарь пасхалок. Новая пасхалка — персона с клипом idle
// (docs/pixel-characters.md) и строка здесь; при пересечении дат побеждает первая.
var seasons = []season{
	{persona: "infant-jesus", from: monthDay{time.December, 20}, to: monthDay{time.January, 10}},
}

func (s season) covers(date time.Time) bool {
	day := monthDay{date.Month(), date.Day()}.ordinal()
	from, to := s.from.ordinal(), s.to.ordinal()
	if from <= to {
		return from <= day && day <= to
	}
	return day >= from || day <= to
}

// activeSeason выбирает пасхалку по дате в часовом поясе клуба.
func activeSeason(list []season, now time.Time) (season, bool) {
	date := now.In(texts.Location())
	for _, item := range list {
		if item.covers(date) {
			return item, true
		}
	}
	return season{}, false
}

// seasonalPersona — пасхалка в разметке страницы: подпись и стиль с анимацией.
type seasonalPersona struct {
	Alt string
	CSS template.CSS
	// Preview — адрес картинки превью ссылки.
	Preview string
}

// seasonal возвращает пасхалку на сегодня или nil вне сезонов.
func (s *Server) seasonal(ctx context.Context, now time.Time) (*seasonalPersona, error) {
	current, ok := activeSeason(seasons, now)
	if !ok {
		return nil, nil
	}
	alt, err := s.text(ctx, "persona."+current.persona+".alt", nil)
	if err != nil {
		return nil, err
	}
	return &seasonalPersona{Alt: alt, CSS: s.seasonStyles[current.persona], Preview: s.seasonPreviews[current.persona].URL}, nil
}

// seasonStyles готовит стили всех пасхалок календаря.
func seasonStyles(list []season, personas *persona.Catalog, assets map[string]personaAsset) (map[string]template.CSS, error) {
	styles := make(map[string]template.CSS, len(list))
	for _, item := range list {
		p, ok := personas.Get(item.persona)
		if !ok {
			return nil, fmt.Errorf("season persona %q is missing from catalog", item.persona)
		}
		anims, ok := personas.File(item.persona, "anims.png")
		if !ok {
			return nil, fmt.Errorf("persona %q: missing anims.png", item.persona)
		}
		sheet, _, err := image.DecodeConfig(bytes.NewReader(anims))
		if err != nil {
			return nil, fmt.Errorf("persona %q: decode anims.png: %w", item.persona, err)
		}
		styles[item.persona] = seasonCSS(p, assets[item.persona], sheet)
	}
	return styles, nil
}

// seasonCSS переводит клип idle в покадровую CSS-анимацию: публичный сайт работает без JS.
// При prefers-reduced-motion стоит неподвижный кадр still.png. Масштаб задаёт --seasonal-scale.
func seasonCSS(p persona.Persona, asset personaAsset, sheet image.Config) template.CSS {
	idle := p.Clips["idle"]
	columns := sheet.Width / p.Frame.W
	total := 0
	for _, ms := range idle.MS {
		total += ms
	}
	px := func(n int) string { return fmt.Sprintf("calc(var(--seasonal-scale) * %dpx)", n) }

	var b strings.Builder
	fmt.Fprintf(&b, "\n.seasonal { width: %s; height: %s; background: url(%s) 0 0 / 100%% 100%% no-repeat; }\n",
		px(p.Frame.W), px(p.Frame.H), asset.Still)
	fmt.Fprintf(&b, "@media (prefers-reduced-motion: no-preference) {\n.seasonal { background-image: url(%s); background-size: %s %s; animation: seasonal %dms step-end infinite; }\n",
		asset.Anims, px(sheet.Width), px(sheet.Height), total)
	b.WriteString("@keyframes seasonal {\n")
	elapsed := 0
	for i, ms := range idle.MS {
		cell := idle.From + i
		percent := strconv.FormatFloat(float64(elapsed)*100/float64(total), 'f', 4, 64)
		fmt.Fprintf(&b, "%s%% { background-position: %s %s; }\n",
			percent, px(-(cell%columns)*p.Frame.W), px(-(cell/columns)*p.Frame.H))
		elapsed += ms
	}
	b.WriteString("}\n}\n")
	return template.CSS(b.String())
}
