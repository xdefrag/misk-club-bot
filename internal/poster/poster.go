// Package poster рисует афишу-заглушку.
package poster

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Placeholder создаёт PNG 1000×1000 с названием клуба и временем встречи.
func Placeholder(clubName, clock string) ([]byte, error) {
	const size = 1000
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.Black), image.Point{}, draw.Src)

	ft, err := opentype.Parse(gomono.TTF)
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(ft, &opentype.FaceOptions{Size: 44, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}
	defer func() { _ = face.Close() }()
	d := &font.Drawer{Dst: img, Src: image.NewUniform(color.White), Face: face}

	lines := []string{clubName, clock}
	lineHeight := face.Metrics().Height.Ceil() * 3 / 2
	y := size/2 - (len(lines)-1)*lineHeight/2
	for _, line := range lines {
		x := (size - d.MeasureString(line).Ceil()) / 2
		d.Dot = fixed.P(x, y+face.Metrics().Ascent.Ceil())
		d.DrawString(line)
		y += lineHeight
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
