package poster_test

import (
	"bytes"
	"image/png"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/poster"
)

func TestGenerate(t *testing.T) {
	start := time.Date(2026, 12, 9, 19, 0, 0, 0, time.UTC)
	data, err := poster.Generate(start)
	require.NoError(t, err)
	require.NotEmpty(t, data)

	img, err := png.Decode(bytes.NewReader(data))
	require.NoError(t, err)
	assert.Equal(t, 1080, img.Bounds().Dx())
	assert.Equal(t, 1080, img.Bounds().Dy())

	r, g, b, _ := img.At(0, 0).RGBA()
	assert.Equal(t, uint32(0), r)
	assert.Equal(t, uint32(0), g)
	assert.Equal(t, uint32(0), b)

	whiteTop, whiteBottom, green := 0, 0, 0
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			switch {
			case r == 0xffff && g == 0xffff && b == 0xffff:
				if y < 700 {
					whiteTop++
				} else {
					whiteBottom++
				}
			case r>>8 < 120 && g>>8 > 200 && b>>8 < 180:
				green++
			}
		}
	}
	assert.Greater(t, whiteTop, 1000)
	assert.Greater(t, green, 1000)
	assert.Greater(t, whiteBottom, 1000)

	other, err := poster.Generate(start.AddDate(0, 0, 1))
	require.NoError(t, err)
	assert.NotEqual(t, data, other)
}

func TestGenerateIsDeterministic(t *testing.T) {
	start := time.Date(2026, 12, 9, 19, 0, 0, 0, time.UTC)
	first, err := poster.Generate(start)
	require.NoError(t, err)
	second, err := poster.Generate(start)
	require.NoError(t, err)
	assert.Equal(t, first, second)
}
