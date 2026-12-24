package site

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"

	"golang.org/x/image/draw"

	"misk-club-bot/internal/persona"
)

const (
	previewWidth  = 1200
	previewHeight = 630
	// previewMargin — наименьшее поле вокруг рисунка.
	previewMargin = 40
)

// Цвета превью — --color-bg и --color-accent из base.css.
var (
	previewBackground = color.RGBA{R: 0x05, G: 0x0f, B: 0x04, A: 0xff}
	previewAccent     = color.RGBA{R: 0xee, G: 0x08, B: 0x0e, A: 0xff}
)

// logoPreviewPath — превью с логотипом: главная без афиши и вне праздников.
const logoPreviewPath = "/static/preview.png"

// linkPreview — картинка превью ссылки (og:image).
type linkPreview struct {
	URL string
	PNG []byte
}

func newLinkPreview(path string, picture image.Image) (linkPreview, error) {
	data, err := renderPreview(picture)
	if err != nil {
		return linkPreview{}, err
	}
	sum := sha256.Sum256(data)
	return linkPreview{URL: path + "?v=" + hex.EncodeToString(sum[:4]), PNG: data}, nil
}

// newLogoPreview собирает превью с лемуром логотипа.
func newLogoPreview() (linkPreview, error) {
	data, err := assets.ReadFile("static/logo.png")
	if err != nil {
		return linkPreview{}, err
	}
	logo, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return linkPreview{}, fmt.Errorf("decode logo.png: %w", err)
	}
	return newLinkPreview(logoPreviewPath, logoOnAccent(logo))
}

// logoOnAccent повторяет .logo-img: логотип на красной плашке со смешением lighten.
func logoOnAccent(logo image.Image) image.Image {
	bounds := logo.Bounds()
	out := image.NewRGBA(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c := color.RGBAModel.Convert(logo.At(x, y)).(color.RGBA)
			out.SetRGBA(x, y, color.RGBA{
				R: max(c.R, previewAccent.R),
				G: max(c.G, previewAccent.G),
				B: max(c.B, previewAccent.B),
				A: 0xff,
			})
		}
	}
	return out
}

// seasonPreviews готовит превью с праздничными персонами.
func seasonPreviews(list []season, personas *persona.Catalog) (map[string]linkPreview, error) {
	out := make(map[string]linkPreview, len(list))
	for _, item := range list {
		data, ok := personas.File(item.persona, "still.png")
		if !ok {
			return nil, fmt.Errorf("persona %q: missing still.png", item.persona)
		}
		still, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("persona %q: decode still.png: %w", item.persona, err)
		}
		out[item.persona], err = newLinkPreview("/static/personas/"+item.persona+"/preview.png", still)
		if err != nil {
			return nil, fmt.Errorf("persona %q: render preview: %w", item.persona, err)
		}
	}
	return out, nil
}

// renderPreview ставит рисунок в центр фона сайта, увеличивая в целое число раз.
func renderPreview(src image.Image) ([]byte, error) {
	size := src.Bounds().Size()
	scale := max(1, min((previewWidth-2*previewMargin)/size.X, (previewHeight-2*previewMargin)/size.Y))
	dst := image.NewRGBA(image.Rect(0, 0, previewWidth, previewHeight))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(previewBackground), image.Point{}, draw.Src)
	corner := image.Pt((previewWidth-size.X*scale)/2, (previewHeight-size.Y*scale)/2)
	target := image.Rectangle{Min: corner, Max: corner.Add(size.Mul(scale))}
	draw.NearestNeighbor.Scale(dst, target, src, src.Bounds(), draw.Over, nil)
	var b bytes.Buffer
	if err := png.Encode(&b, dst); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
