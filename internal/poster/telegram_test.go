package poster_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/poster"
	"misk-club-bot/internal/texts"
)

func patternSquare(size int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 7) % 256),
				G: uint8((y * 11) % 256),
				B: uint8((x + y) % 256),
				A: 255,
			})
		}
	}
	return img
}

func patternImage(width, height int) image.Image {
	side := min(width, height)
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 1, G: 2, B: 3, A: 255})
		}
	}
	square := patternSquare(side)
	offsetX := (width - side) / 2
	offsetY := (height - side) / 2
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			img.SetRGBA(offsetX+x, offsetY+y, square.RGBAAt(x, y))
		}
	}
	return img
}

func TestRenderTelegramGolden(t *testing.T) {
	cases := []struct {
		name string
		meta poster.Meta
		file string
	}{
		{
			name: "one line",
			meta: poster.Meta{
				Title:   "Астролябия",
				Weekday: "ЧТ",
				Date:    "21.01",
				Time:    "19:00",
				Place:   "Чердак Чая, Белград",
			},
			file: "telegram-one-line.png",
		},
		{
			name: "two lines",
			meta: poster.Meta{
				Title:   "Кабаре вооружённого человека",
				Weekday: "ЧТ",
				Date:    "04.03",
				Time:    "19:00",
				Place:   "Чердак Чая",
			},
			file: "telegram-two-lines.png",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := poster.RenderTelegram(patternImage(120, 120), tc.meta)
			require.NoError(t, err)
			path := filepath.Join("testdata", tc.file)
			if os.Getenv("UPDATE_GOLDEN") != "" {
				require.NoError(t, os.MkdirAll("testdata", 0o755))
				require.NoError(t, os.WriteFile(path, data, 0o644))
			}
			expected, err := os.ReadFile(path)
			require.NoError(t, err)
			wantImg, err := png.Decode(bytes.NewReader(expected))
			require.NoError(t, err)
			img, err := png.Decode(bytes.NewReader(data))
			require.NoError(t, err)
			assert.Equal(t, 1080, img.Bounds().Dx())
			assert.Equal(t, 1350, img.Bounds().Dy())
			assertSameImage(t, wantImg, img)

			redRows := 0
			for y := 0; y < img.Bounds().Dy(); y++ {
				r, g, b, _ := img.At(540, y).RGBA()
				if r>>8 == 0xee && g>>8 == 0x08 && b>>8 == 0x0e {
					redRows++
				}
			}
			assert.Equal(t, 3, redRows)
		})
	}
}

func assertSameImage(t *testing.T, expected, actual image.Image) {
	t.Helper()
	require.Equal(t, expected.Bounds(), actual.Bounds())
	diffPixels := 0
	maxDiff := 0
	for y := expected.Bounds().Min.Y; y < expected.Bounds().Max.Y; y++ {
		for x := expected.Bounds().Min.X; x < expected.Bounds().Max.X; x++ {
			er, eg, eb, ea := expected.At(x, y).RGBA()
			ar, ag, ab, aa := actual.At(x, y).RGBA()
			diffs := []int{
				absDiff(int(er>>8), int(ar>>8)),
				absDiff(int(eg>>8), int(ag>>8)),
				absDiff(int(eb>>8), int(ab>>8)),
				absDiff(int(ea>>8), int(aa>>8)),
			}
			pixelDiff := 0
			for _, diff := range diffs {
				if diff > maxDiff {
					maxDiff = diff
				}
				if diff > pixelDiff {
					pixelDiff = diff
				}
			}
			if pixelDiff > 2 {
				diffPixels++
			}
		}
	}
	assert.LessOrEqual(t, maxDiff, 8, "пиксели эталона отличаются слишком сильно")
	assert.LessOrEqual(t, diffPixels, 100, "слишком много отличающихся пикселей")
}

func absDiff(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}

func TestRenderTelegramIsDeterministic(t *testing.T) {
	meta := poster.Meta{Title: "Астролябия", Weekday: "ЧТ", Date: "21.01", Time: "19:00", Place: "Чердак Чая"}
	first, err := poster.RenderTelegram(patternImage(90, 90), meta)
	require.NoError(t, err)
	second, err := poster.RenderTelegram(patternImage(90, 90), meta)
	require.NoError(t, err)
	assert.Equal(t, first, second)
}

func TestRenderTelegramPlaceRules(t *testing.T) {
	meta := poster.Meta{Title: "Астролябия", Weekday: "ЧТ", Date: "21.01", Time: "19:00"}
	withDefault, err := poster.RenderTelegram(patternImage(80, 80), meta)
	require.NoError(t, err)

	meta.Place = "Чердак Чая, Белград"
	withSuite, err := poster.RenderTelegram(patternImage(80, 80), meta)
	require.NoError(t, err)
	assert.Equal(t, withDefault, withSuite)

	meta.Place = "  ,  "
	withPunctuation, err := poster.RenderTelegram(patternImage(80, 80), meta)
	require.NoError(t, err)
	assert.Equal(t, withDefault, withPunctuation)

	defaultPlace := texts.DefaultPlace
	if before, _, ok := cutComma(defaultPlace); ok {
		defaultPlace = before
	}
	assert.NotEmpty(t, defaultPlace)
}

func cutComma(s string) (string, string, bool) {
	for i, r := range s {
		if r == ',' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

func TestRenderTelegramUsesCentralSquare(t *testing.T) {
	meta := poster.Meta{Title: "Астролябия", Weekday: "ЧТ", Date: "21.01", Time: "19:00", Place: "Чердак Чая"}
	square, err := poster.RenderTelegram(patternImage(60, 60), meta)
	require.NoError(t, err)
	portrait, err := poster.RenderTelegram(patternImage(60, 90), meta)
	require.NoError(t, err)
	landscape, err := poster.RenderTelegram(patternImage(90, 60), meta)
	require.NoError(t, err)
	assert.Equal(t, square, portrait)
	assert.Equal(t, square, landscape)
}

func TestTelegramRenderKeys(t *testing.T) {
	meta := poster.Meta{Title: "Астролябия", Weekday: "ЧТ", Date: "21.01", Time: "19:00", Place: "Чердак Чая"}
	key := poster.RenderKey(10, meta, poster.TelegramPosterVersion)
	assert.Equal(t, key, poster.RenderKey(10, meta, poster.TelegramPosterVersion))
	assert.NotEqual(t, key, poster.RenderKey(11, meta, poster.TelegramPosterVersion))
	assert.NotEqual(t, key, poster.RenderKey(10, meta, poster.TelegramPosterVersion+1))
	changed := meta
	changed.Time = "20:00"
	assert.NotEqual(t, key, poster.RenderKey(10, changed, poster.TelegramPosterVersion))

	placeholder := poster.PlaceholderKey("2027-01-21", "19:00")
	assert.Equal(t, placeholder, poster.PlaceholderKey("2027-01-21", "19:00"))
	assert.NotEqual(t, placeholder, poster.PlaceholderKey("2027-01-21", "20:00"))
}
