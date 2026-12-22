// Package persona хранит встроенных персонажей приложения: рисунки, кадры
// анимаций, голос и параметры кадра.
package persona

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
)

//go:embed builtin
var builtinFS embed.FS

var slugPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

var voiceTypes = map[string]bool{
	"sine":     true,
	"square":   true,
	"sawtooth": true,
	"triangle": true,
}

// Frame — размер одного кадра персонажа.
type Frame struct {
	W int `json:"w"`
	H int `json:"h"`
}

// Point — точка на кадре в пикселях.
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Voice — параметры голоса персонажа.
type Voice struct {
	Type     string  `json:"type"`
	Pitch    float64 `json:"pitch"`
	Spread   float64 `json:"spread"`
	Duration float64 `json:"duration"`
	Volume   float64 `json:"volume"`
	Shift    float64 `json:"shift"`
	Q        float64 `json:"q"`
}

// Clip — клип анимации: с какого кадра начинается и сколько длится каждый кадр.
type Clip struct {
	From int   `json:"from"`
	MS   []int `json:"ms"`
}

// Persona — персонаж с кадром, глазами, голосом и клипами.
type Persona struct {
	Slug  string          `json:"slug"`
	Frame Frame           `json:"frame"`
	Eyes  *Point          `json:"eyes,omitempty"`
	Voice *Voice          `json:"voice,omitempty"`
	Clips map[string]Clip `json:"clips"`
}

// personaFile — содержимое persona.json: slug и клипы лежат в соседних файлах.
type personaFile struct {
	Frame Frame  `json:"frame"`
	Eyes  *Point `json:"eyes"`
	Voice *Voice `json:"voice"`
}

// Catalog — неизменяемый набор загруженных персонажей.
type Catalog struct {
	order    []string
	personas map[string]Persona
	files    map[string]map[string][]byte
}

// Load читает и проверяет персонажей из каталога fsys: по одному каталогу на slug.
func Load(fsys fs.FS) (*Catalog, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read persona catalog: %w", err)
	}
	catalog := &Catalog{
		personas: make(map[string]Persona, len(entries)),
		files:    make(map[string]map[string][]byte, len(entries)),
	}
	for _, entry := range entries {
		slug := entry.Name()
		if !entry.IsDir() {
			return nil, fmt.Errorf("persona %q: expected directory", slug)
		}
		if !slugPattern.MatchString(slug) {
			return nil, fmt.Errorf("persona %q: invalid slug", slug)
		}
		persona, files, err := loadPersona(fsys, slug)
		if err != nil {
			return nil, err
		}
		catalog.order = append(catalog.order, slug)
		catalog.personas[slug] = persona
		catalog.files[slug] = files
	}
	sort.Strings(catalog.order)
	return catalog, nil
}

// Builtin загружает встроенных персонажей.
func Builtin() (*Catalog, error) {
	sub, err := fs.Sub(builtinFS, "builtin")
	if err != nil {
		return nil, fmt.Errorf("open builtin personas: %w", err)
	}
	return Load(sub)
}

func loadPersona(fsys fs.FS, slug string) (Persona, map[string][]byte, error) {
	base := path.Join(slug)
	read := func(name string) ([]byte, error) {
		data, err := fs.ReadFile(fsys, path.Join(base, name))
		if err != nil {
			return nil, fmt.Errorf("persona %q: read %s: %w", slug, name, err)
		}
		return data, nil
	}

	personaData, err := read("persona.json")
	if err != nil {
		return Persona{}, nil, err
	}
	var raw personaFile
	if err := decodeStrict(personaData, &raw); err != nil {
		return Persona{}, nil, fmt.Errorf("persona %q: decode persona.json: %w", slug, err)
	}
	if raw.Frame.W <= 0 || raw.Frame.H <= 0 {
		return Persona{}, nil, fmt.Errorf("persona %q: frame dimensions must be positive", slug)
	}
	if raw.Voice != nil {
		if err := validateVoice(slug, raw.Voice); err != nil {
			return Persona{}, nil, err
		}
	}

	clipsData, err := read("clips.json")
	if err != nil {
		return Persona{}, nil, err
	}
	var clips map[string]Clip
	if err := decodeStrict(clipsData, &clips); err != nil {
		return Persona{}, nil, fmt.Errorf("persona %q: decode clips.json: %w", slug, err)
	}

	stillData, err := read("still.png")
	if err != nil {
		return Persona{}, nil, err
	}
	still, format, err := image.DecodeConfig(bytes.NewReader(stillData))
	if err != nil {
		return Persona{}, nil, fmt.Errorf("persona %q: decode still.png: %w", slug, err)
	}
	if format != "png" {
		return Persona{}, nil, fmt.Errorf("persona %q: still.png must be PNG", slug)
	}
	if still.Width != raw.Frame.W || still.Height != raw.Frame.H {
		return Persona{}, nil, fmt.Errorf("persona %q: still.png must be one frame %dx%d, got %dx%d",
			slug, raw.Frame.W, raw.Frame.H, still.Width, still.Height)
	}

	animsData, err := read("anims.png")
	if err != nil {
		return Persona{}, nil, err
	}
	anims, animsFormat, err := image.DecodeConfig(bytes.NewReader(animsData))
	if err != nil {
		return Persona{}, nil, fmt.Errorf("persona %q: decode anims.png: %w", slug, err)
	}
	if animsFormat != "png" {
		return Persona{}, nil, fmt.Errorf("persona %q: anims.png must be PNG", slug)
	}
	if anims.Width%raw.Frame.W != 0 || anims.Height%raw.Frame.H != 0 {
		return Persona{}, nil, fmt.Errorf("persona %q: anims.png size %dx%d is not a multiple of frame %dx%d",
			slug, anims.Width, anims.Height, raw.Frame.W, raw.Frame.H)
	}
	cells := (anims.Width / raw.Frame.W) * (anims.Height / raw.Frame.H)

	names := make([]string, 0, len(clips))
	for name := range clips {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		clip := clips[name]
		if len(clip.MS) == 0 {
			return Persona{}, nil, fmt.Errorf("persona %q: clip %q has no frames", slug, name)
		}
		if clip.From < 0 {
			return Persona{}, nil, fmt.Errorf("persona %q: clip %q from must be non-negative", slug, name)
		}
		for _, duration := range clip.MS {
			if duration <= 0 {
				return Persona{}, nil, fmt.Errorf("persona %q: clip %q duration must be positive", slug, name)
			}
		}
		if clip.From+len(clip.MS) > cells {
			return Persona{}, nil, fmt.Errorf("persona %q: clip %q exceeds sheet cells", slug, name)
		}
	}
	if _, ok := clips["idle"]; !ok {
		return Persona{}, nil, fmt.Errorf("persona %q: idle clip is required", slug)
	}

	persona := Persona{
		Slug:  slug,
		Frame: raw.Frame,
		Eyes:  raw.Eyes,
		Voice: raw.Voice,
		Clips: clips,
	}
	files := map[string][]byte{
		"still.png": bytes.Clone(stillData),
		"anims.png": bytes.Clone(animsData),
	}
	return persona, files, nil
}

func validateVoice(slug string, voice *Voice) error {
	if !voiceTypes[voice.Type] {
		return fmt.Errorf("persona %q: voice.type must be sine, square, sawtooth or triangle", slug)
	}
	if voice.Spread < 0 {
		return fmt.Errorf("persona %q: voice.spread must be non-negative", slug)
	}
	for _, field := range []struct {
		name  string
		value float64
	}{
		{"pitch", voice.Pitch},
		{"duration", voice.Duration},
		{"volume", voice.Volume},
		{"shift", voice.Shift},
		{"q", voice.Q},
	} {
		if field.value <= 0 {
			return fmt.Errorf("persona %q: voice.%s must be positive", slug, field.name)
		}
	}
	return nil
}

func decodeStrict(data []byte, dest any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("trailing data")
	}
	return nil
}

// CheckActor проверяет, подходит ли персона для игр с диалогом.
func (p Persona) CheckActor() error {
	var missing []string
	if p.Frame.W != 128 || p.Frame.H != 128 {
		missing = append(missing, "frame 128×128")
	}
	if p.Eyes == nil {
		missing = append(missing, "eyes")
	}
	for _, name := range []string{"idle", "talk", "wink", "camera"} {
		if _, ok := p.Clips[name]; !ok {
			missing = append(missing, "clip "+name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("persona %q: not an actor: missing %s", p.Slug, strings.Join(missing, ", "))
	}
	return nil
}

// Get возвращает персонажа по slug.
func (c *Catalog) Get(slug string) (Persona, bool) {
	if c == nil {
		return Persona{}, false
	}
	persona, ok := c.personas[slug]
	if !ok {
		return Persona{}, false
	}
	return clonePersona(persona), true
}

// All возвращает всех персонажей по slug.
func (c *Catalog) All() []Persona {
	if c == nil {
		return nil
	}
	out := make([]Persona, 0, len(c.order))
	for _, slug := range c.order {
		out = append(out, clonePersona(c.personas[slug]))
	}
	return out
}

// File возвращает байты файла персонажа. Доступны только still.png и anims.png.
func (c *Catalog) File(slug, name string) ([]byte, bool) {
	if c == nil || (name != "still.png" && name != "anims.png") {
		return nil, false
	}
	files, ok := c.files[slug]
	if !ok {
		return nil, false
	}
	data, ok := files[name]
	if !ok {
		return nil, false
	}
	return bytes.Clone(data), true
}

func clonePersona(p Persona) Persona {
	out := p
	if p.Eyes != nil {
		eyes := *p.Eyes
		out.Eyes = &eyes
	}
	if p.Voice != nil {
		voice := *p.Voice
		out.Voice = &voice
	}
	if p.Clips != nil {
		out.Clips = make(map[string]Clip, len(p.Clips))
		for name, clip := range p.Clips {
			copyClip := clip
			copyClip.MS = append([]int(nil), clip.MS...)
			out.Clips[name] = copyClip
		}
	}
	return out
}
