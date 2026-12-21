package poster

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"misk-club-bot/internal/texts"
)

//go:embed fonts/SofiaSansExtraCondensed-Black.otf
var sofiaBlack []byte

//go:embed fonts/IBMPlexMono-Regular.ttf
var ibmPlexMonoRegular []byte

// TelegramPosterVersion — версия вёрстки афиши для Telegram. Повышается при
// любой правке раскладки, чтобы бот пересобрал сохранённые афиши.
const TelegramPosterVersion = 1

// PlaceholderVersion — версия заглушки. Отдельно от TelegramPosterVersion:
// правка раскладки собранной афиши не должна пересобирать заглушки в канале.
const PlaceholderVersion = 1

const (
	telegramWidth   = 1080
	telegramHeight  = 1350
	telegramPadding = 48
	contentWidth    = 1080 - 2*telegramPadding
)

var (
	canvasColor = color.RGBA{R: 0x05, G: 0x0f, B: 0x04, A: 255}
	lineRed     = color.RGBA{R: 0xee, G: 0x08, B: 0x0e, A: 255}
	textWhite   = color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 255}
	textRed     = color.RGBA{R: 0xff, G: 0x1e, B: 0x24, A: 255}
)

// Meta — подписи собранной афиши для Telegram.
type Meta struct {
	Title   string
	Weekday string
	Date    string
	Time    string
	Place   string
}

// RenderTelegram собирает афишу для Telegram: центральный квадрат
// иллюстрации и тёмная полоса с названием и строкой даты, времени и места.
func RenderTelegram(illustration image.Image, meta Meta) ([]byte, error) {
	if illustration == nil {
		return nil, fmt.Errorf("telegram poster: nil illustration")
	}
	sofia, err := opentype.Parse(sofiaBlack)
	if err != nil {
		return nil, fmt.Errorf("parse title font: %w", err)
	}
	mono, err := opentype.Parse(ibmPlexMonoRegular)
	if err != nil {
		return nil, fmt.Errorf("parse data font: %w", err)
	}

	titleLines, titleSize := layoutTitle(sofia, meta.Title)
	dataLine := dataText(meta)

	titleHeight := float64(len(titleLines)) * float64(titleSize) * 0.86
	dataSize := fitDataSize(mono, dataLine)
	dataFace, err := openTypeFace(mono, dataSize)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dataFace.Close() }()
	dataMetrics := dataFace.Metrics()
	dataLineHeight := float64(dataMetrics.Height) / 64

	gap := 0.0
	if len(titleLines) > 0 {
		gap = 18
	}
	stripHeight := int(3 + 34 + titleHeight + gap + dataLineHeight + 38)
	stripTop := telegramHeight - stripHeight
	if stripTop < 0 {
		stripTop = 0
	}

	img := image.NewRGBA(image.Rect(0, 0, telegramWidth, telegramHeight))
	draw.Draw(img, img.Bounds(), image.NewUniform(canvasColor), image.Point{}, draw.Src)

	drawIllustration(img, illustration, stripTop)
	draw.Draw(img, image.Rect(0, stripTop, telegramWidth, stripTop+3), image.NewUniform(lineRed), image.Point{}, draw.Src)

	contentTop := float64(stripTop + 3 + 34)
	contentLeft := float64(telegramPadding)

	if len(titleLines) > 0 {
		titleFace, err := openTypeFace(sofia, titleSize)
		if err != nil {
			return nil, err
		}
		defer func() { _ = titleFace.Close() }()
		metrics := titleFace.Metrics()
		ascent := float64(metrics.Ascent) / 64
		descent := float64(metrics.Descent) / 64
		lineHeight := float64(titleSize) * 0.86
		halfLeading := (lineHeight - (ascent + descent)) / 2
		tracking := -0.01 * float64(titleSize)
		for i, line := range titleLines {
			lineTop := contentTop + float64(i)*lineHeight
			baseline := lineTop + halfLeading + ascent
			drawTracked(img, titleFace, line, contentLeft, baseline, tracking, func(rune) color.Color {
				return textWhite
			})
		}
	}

	dataTop := contentTop + titleHeight + gap
	dataAscent := float64(dataMetrics.Ascent) / 64
	dataDescent := float64(dataMetrics.Descent) / 64
	dataBaseline := dataTop + (dataLineHeight-(dataAscent+dataDescent))/2 + dataAscent
	drawTracked(img, dataFace, dataLine, contentLeft, dataBaseline, 0.04*float64(dataSize), func(r rune) color.Color {
		if r == '/' {
			return textWhite
		}
		return textRed
	})

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func openTypeFace(f *opentype.Font, size int) (font.Face, error) {
	face, err := opentype.NewFace(f, &opentype.FaceOptions{
		Size:    float64(size),
		DPI:     72,
		Hinting: font.HintingNone,
	})
	if err != nil {
		return nil, fmt.Errorf("open type face: %w", err)
	}
	return face, nil
}

func layoutTitle(sofia *opentype.Font, raw string) ([]string, int) {
	words := strings.Fields(strings.ToUpper(strings.TrimSpace(raw)))
	if len(words) == 0 {
		return nil, 150
	}
	single := strings.Join(words, " ")
	size := 150
	for size > 2 && measureTitle(sofia, single, size) > contentWidth {
		size -= 2
	}
	if size >= 93 || len(words) == 1 {
		return []string{single}, size
	}

	bestSize := 0
	var bestLines []string
	for breakAt := 1; breakAt < len(words); breakAt++ {
		first := strings.Join(words[:breakAt], " ")
		second := strings.Join(words[breakAt:], " ")
		candidate := 86
		for candidate > 2 && (measureTitle(sofia, first, candidate) > contentWidth || measureTitle(sofia, second, candidate) > contentWidth) {
			candidate -= 2
		}
		if candidate > bestSize {
			bestSize = candidate
			bestLines = []string{first, second}
		}
	}
	if bestSize == 0 {
		return []string{single}, size
	}
	return bestLines, bestSize
}

func measureTitle(f *opentype.Font, text string, size int) float64 {
	face, err := openTypeFace(f, size)
	if err != nil {
		return math.Inf(1)
	}
	defer func() { _ = face.Close() }()
	return measureTracked(face, text, -0.01*float64(size))
}

func fitDataSize(mono *opentype.Font, text string) int {
	size := 52
	for size > 2 {
		face, err := openTypeFace(mono, size)
		if err != nil {
			break
		}
		width := measureTracked(face, text, 0.04*float64(size))
		_ = face.Close()
		if width <= contentWidth {
			break
		}
		size -= 2
	}
	return size
}

func measureTracked(face font.Face, text string, tracking float64) float64 {
	var pen float64
	var prev rune
	for i, r := range []rune(text) {
		if i > 0 {
			pen += float64(face.Kern(prev, r)) / 64
			pen += tracking
		}
		advance, _ := face.GlyphAdvance(r)
		pen += float64(advance) / 64
		prev = r
	}
	return pen
}

func drawTracked(dst *image.RGBA, face font.Face, text string, x, baseline, tracking float64, colorFor func(rune) color.Color) float64 {
	drawer := &font.Drawer{Dst: dst, Face: face}
	pen := x
	var prev rune
	for i, r := range []rune(text) {
		if i > 0 {
			pen += float64(face.Kern(prev, r)) / 64
			pen += tracking
		}
		drawer.Src = image.NewUniform(colorFor(r))
		drawer.Dot = fixed.Point26_6{
			X: fixed.Int26_6(math.Round(pen * 64)),
			Y: fixed.Int26_6(math.Round(baseline * 64)),
		}
		drawer.DrawString(string(r))
		advance, _ := face.GlyphAdvance(r)
		pen += float64(advance) / 64
		prev = r
	}
	return pen - x
}

func dataText(meta Meta) string {
	weekday := strings.ToUpper(strings.TrimSpace(meta.Weekday))
	date := strings.TrimSpace(meta.Date)
	clock := strings.TrimSpace(meta.Time)
	place := normalizePlace(meta.Place)
	return weekday + " " + date + " / " + clock + " / " + place
}

func normalizePlace(place string) string {
	place = strings.TrimSpace(place)
	if place == "" {
		place = texts.DefaultPlace
	}
	if before, _, ok := strings.Cut(place, ","); ok {
		place = strings.TrimSpace(before)
	}
	if place == "" {
		place = texts.DefaultPlace
		if before, _, ok := strings.Cut(place, ","); ok {
			place = strings.TrimSpace(before)
		}
	}
	return strings.ToUpper(place)
}

func drawIllustration(dst *image.RGBA, src image.Image, areaHeight int) {
	if areaHeight <= 0 {
		return
	}
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return
	}
	side := min(width, height)
	left := bounds.Min.X + (width-side)/2
	top := bounds.Min.Y + (height-side)/2

	targetSide := max(telegramWidth, areaHeight)
	offsetX := (telegramWidth - targetSide) / 2
	offsetY := (areaHeight - targetSide) / 2
	for y := 0; y < areaHeight; y++ {
		sy := (y - offsetY) * side / targetSide
		if sy < 0 {
			sy = 0
		} else if sy >= side {
			sy = side - 1
		}
		for x := 0; x < telegramWidth; x++ {
			sx := (x - offsetX) * side / targetSide
			if sx < 0 {
				sx = 0
			} else if sx >= side {
				sx = side - 1
			}
			dst.Set(x, y, src.At(left+sx, top+sy))
		}
	}
}

// RenderKey — хеш всех входных данных собранной афиши и версии вёрстки.
func RenderKey(illustrationID int64, meta Meta, version int) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "v=%d\x00id=%d\x00title=%s\x00weekday=%s\x00date=%s\x00time=%s\x00place=%s",
		version, illustrationID, meta.Title, meta.Weekday, meta.Date, meta.Time, meta.Place)
	return hex.EncodeToString(h.Sum(nil))
}

// PlaceholderKey — хеш входных данных заглушки и версии вёрстки.
func PlaceholderKey(date, clock string) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "placeholder\x00%s\x00%s\x00%d", date, clock, PlaceholderVersion)
	return hex.EncodeToString(h.Sum(nil))
}
