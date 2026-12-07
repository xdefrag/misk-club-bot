// Package poster рисует автоафишу встречи по макету.
package poster

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed fonts/Inter-SemiBold.ttf
var interSemiBold []byte

const (
	// Размер и координаты из макета PANARCHY NOW, 1080×1080.
	size      = 1080
	topRight  = 890
	topY      = 418
	bottomX   = 296
	bottomY   = 755
	smallSize = 48
	bigSize   = 96
	topGap    = 12
)

var green = color.RGBA{R: 47, G: 255, B: 109, A: 255}

// Generate рисует афишу по макету: дата и время на чёрном фоне.
func Generate(start time.Time) ([]byte, error) {
	ft, err := opentype.Parse(interSemiBold)
	if err != nil {
		return nil, err
	}
	small, err := opentype.NewFace(ft, &opentype.FaceOptions{Size: smallSize, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, err
	}
	defer func() { _ = small.Close() }()
	big, err := opentype.NewFace(ft, &opentype.FaceOptions{Size: bigSize, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, err
	}
	defer func() { _ = big.Close() }()

	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.Black), image.Point{}, draw.Src)

	smallMetrics := small.Metrics()
	bigMetrics := big.Metrics()
	smallAscent := float64(smallMetrics.Ascent) / 64
	smallLine := float64(smallMetrics.Height) / 64
	bigAscent := float64(bigMetrics.Ascent) / 64
	bigLine := float64(bigMetrics.Height) / 64

	topBaseline := float64(topY) + smallAscent
	drawRight(img, small, "Новый сезон ", topRight, topBaseline, color.White)
	drawRight(img, small, "института", topRight, topBaseline+smallLine, color.White)
	drawRight(img, big, "МИСКАТОНИК", topRight, float64(topY)+2*smallLine+topGap+bigAscent, green)

	bottomBaseline := float64(bottomY) + bigAscent
	drawLeft(img, big, start.Format("02.01.2006"), bottomX, bottomBaseline, color.White)
	drawLeft(img, big, start.Format("15:04")+" в ЋЋ", bottomX, bottomBaseline+bigLine, color.White)

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func drawRight(dst *image.RGBA, face font.Face, text string, right, baseline float64, c color.Color) {
	d := &font.Drawer{Dst: dst, Src: image.NewUniform(c), Face: face}
	d.Dot = fixed.Point26_6{
		X: fixed.Int26_6(math.Round(right*64)) - d.MeasureString(text),
		Y: fixed.Int26_6(math.Round(baseline * 64)),
	}
	d.DrawString(text)
}

func drawLeft(dst *image.RGBA, face font.Face, text string, left, baseline float64, c color.Color) {
	d := &font.Drawer{Dst: dst, Src: image.NewUniform(c), Face: face}
	d.Dot = fixed.Point26_6{
		X: fixed.Int26_6(math.Round(left * 64)),
		Y: fixed.Int26_6(math.Round(baseline * 64)),
	}
	d.DrawString(text)
}
