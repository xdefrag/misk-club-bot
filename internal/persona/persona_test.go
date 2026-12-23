package persona_test

import (
	"bytes"
	"image"
	"image/png"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"misk-club-bot/internal/persona"
)

func TestBuiltinCatalog(t *testing.T) {
	catalog, err := persona.Builtin()
	require.NoError(t, err)

	all := catalog.All()
	require.Len(t, all, 4)
	assert.Equal(t, []string{"burroughs", "infant-jesus", "lemur", "mission"}, []string{all[0].Slug, all[1].Slug, all[2].Slug, all[3].Slug})

	burroughs, ok := catalog.Get("burroughs")
	require.True(t, ok)
	assert.Equal(t, persona.Frame{W: 128, H: 128}, burroughs.Frame)
	require.NotNil(t, burroughs.Eyes)
	assert.Equal(t, persona.Point{X: 62, Y: 52}, *burroughs.Eyes)
	require.NotNil(t, burroughs.Voice)
	assert.Equal(t, "sawtooth", burroughs.Voice.Type)
	assert.Len(t, burroughs.Clips["idle"].MS, 14)
	require.NoError(t, burroughs.CheckActor())

	mission, ok := catalog.Get("mission")
	require.True(t, ok)
	assert.Equal(t, persona.Frame{W: 128, H: 128}, mission.Frame)
	require.NotNil(t, mission.Eyes)
	assert.Equal(t, persona.Point{X: 60, Y: 38}, *mission.Eyes)
	require.NotNil(t, mission.Voice)
	assert.Equal(t, "triangle", mission.Voice.Type)
	assert.Len(t, mission.Clips["camera"].MS, 9)
	require.NoError(t, mission.CheckActor())

	lemur, ok := catalog.Get("lemur")
	require.True(t, ok)
	assert.Equal(t, persona.Frame{W: 50, H: 42}, lemur.Frame)
	assert.Nil(t, lemur.Eyes)
	assert.Nil(t, lemur.Voice)
	require.Contains(t, lemur.Clips, "idle")
	assert.Len(t, lemur.Clips["idle"].MS, 16)
	for _, duration := range lemur.Clips["idle"].MS {
		assert.Equal(t, 150, duration)
	}
	err = lemur.CheckActor()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "lemur")
	assert.Contains(t, err.Error(), "eyes")
	assert.Contains(t, err.Error(), "talk")

	for _, slug := range []string{"burroughs", "mission", "lemur"} {
		for _, name := range []string{"still.png", "anims.png"} {
			data, ok := catalog.File(slug, name)
			require.True(t, ok, "%s/%s", slug, name)
			assert.NotEmpty(t, data)
		}
		for _, name := range []string{"persona.json", "clips.json", "../still.png", "other.png"} {
			_, ok := catalog.File(slug, name)
			assert.False(t, ok, "%s/%s", slug, name)
		}
	}
	_, ok = catalog.File("unknown", "still.png")
	assert.False(t, ok)
	_, ok = catalog.Get("unknown")
	assert.False(t, ok)

	// Возвращённые значения не меняют каталог.
	burroughs.Clips["idle"].MS[0] = -1
	burroughs.Eyes.X = -1
	again, ok := catalog.Get("burroughs")
	require.True(t, ok)
	assert.Equal(t, 700, again.Clips["idle"].MS[0])
	assert.Equal(t, 62, again.Eyes.X)
}

func testPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, width, height))))
	return buf.Bytes()
}

func validPersonaFS(t *testing.T) fstest.MapFS {
	t.Helper()
	return fstest.MapFS{
		"demo/persona.json": {Data: []byte(`{"frame":{"w":2,"h":2}}`)},
		"demo/clips.json":   {Data: []byte(`{"idle":{"from":0,"ms":[100,200]}}`)},
		"demo/still.png":    {Data: testPNG(t, 2, 2)},
		"demo/anims.png":    {Data: testPNG(t, 4, 2)},
	}
}

func TestLoadValidationErrors(t *testing.T) {
	cases := map[string]struct {
		edit   func(t *testing.T, files fstest.MapFS)
		slug   string
		substr string
	}{
		"unknown persona field": {
			edit: func(_ *testing.T, files fstest.MapFS) {
				files["demo/persona.json"].Data = []byte(`{"frame":{"w":2,"h":2},"slug":"demo"}`)
			},
			slug: "demo", substr: "unknown field",
		},
		"unknown clip field": {
			edit: func(_ *testing.T, files fstest.MapFS) {
				files["demo/clips.json"].Data = []byte(`{"idle":{"from":0,"ms":[100,200],"loop":true}}`)
			},
			slug: "demo", substr: "unknown field",
		},
		"frame not positive": {
			edit: func(_ *testing.T, files fstest.MapFS) {
				files["demo/persona.json"].Data = []byte(`{"frame":{"w":0,"h":2}}`)
			},
			slug: "demo", substr: "frame",
		},
		"still wrong size": {
			edit: func(t *testing.T, files fstest.MapFS) {
				files["demo/still.png"].Data = testPNG(t, 1, 2)
			},
			slug: "demo", substr: "still.png",
		},
		"anims not multiple": {
			edit: func(t *testing.T, files fstest.MapFS) {
				files["demo/anims.png"].Data = testPNG(t, 3, 2)
			},
			slug: "demo", substr: "multiple",
		},
		"clip without idle": {
			edit: func(_ *testing.T, files fstest.MapFS) {
				files["demo/clips.json"].Data = []byte(`{"talk":{"from":0,"ms":[100,200]}}`)
			},
			slug: "demo", substr: "idle",
		},
		"clip without frames": {
			edit: func(_ *testing.T, files fstest.MapFS) {
				files["demo/clips.json"].Data = []byte(`{"idle":{"from":0,"ms":[]}}`)
			},
			slug: "demo", substr: "no frames",
		},
		"clip zero duration": {
			edit: func(_ *testing.T, files fstest.MapFS) {
				files["demo/clips.json"].Data = []byte(`{"idle":{"from":0,"ms":[100,0]}}`)
			},
			slug: "demo", substr: "duration",
		},
		"clip negative from": {
			edit: func(_ *testing.T, files fstest.MapFS) {
				files["demo/clips.json"].Data = []byte(`{"idle":{"from":-1,"ms":[100,200]}}`)
			},
			slug: "demo", substr: "non-negative",
		},
		"clip beyond sheet": {
			edit: func(_ *testing.T, files fstest.MapFS) {
				files["demo/clips.json"].Data = []byte(`{"idle":{"from":1,"ms":[100,200]}}`)
			},
			slug: "demo", substr: "exceeds",
		},
		"voice type": {
			edit: func(_ *testing.T, files fstest.MapFS) {
				files["demo/persona.json"].Data = []byte(`{"frame":{"w":2,"h":2},"voice":{"type":"noise","pitch":1,"spread":0,"duration":1,"volume":1,"shift":1,"q":1}}`)
			},
			slug: "demo", substr: "voice.type",
		},
		"voice spread negative": {
			edit: func(_ *testing.T, files fstest.MapFS) {
				files["demo/persona.json"].Data = []byte(`{"frame":{"w":2,"h":2},"voice":{"type":"sine","pitch":1,"spread":-1,"duration":1,"volume":1,"shift":1,"q":1}}`)
			},
			slug: "demo", substr: "voice.spread",
		},
		"voice pitch zero": {
			edit: func(_ *testing.T, files fstest.MapFS) {
				files["demo/persona.json"].Data = []byte(`{"frame":{"w":2,"h":2},"voice":{"type":"sine","pitch":0,"spread":0,"duration":1,"volume":1,"shift":1,"q":1}}`)
			},
			slug: "demo", substr: "voice.pitch",
		},
		"voice q zero": {
			edit: func(_ *testing.T, files fstest.MapFS) {
				files["demo/persona.json"].Data = []byte(`{"frame":{"w":2,"h":2},"voice":{"type":"sine","pitch":1,"spread":0,"duration":1,"volume":1,"shift":1,"q":0}}`)
			},
			slug: "demo", substr: "voice.q",
		},
		"missing still": {
			edit: func(_ *testing.T, files fstest.MapFS) {
				delete(files, "demo/still.png")
			},
			slug: "demo", substr: "still.png",
		},
		"invalid slug": {
			edit: func(t *testing.T, files fstest.MapFS) {
				copyFiles := validPersonaFS(t)
				for name, file := range copyFiles {
					files["BadSlug/"+name[len("demo/"):]] = file
				}
			},
			slug: "BadSlug", substr: "slug",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			files := validPersonaFS(t)
			tc.edit(t, files)
			_, err := persona.Load(files)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.slug)
			assert.Contains(t, err.Error(), tc.substr)
		})
	}
}

func TestLoadAcceptsValidCatalog(t *testing.T) {
	catalog, err := persona.Load(validPersonaFS(t))
	require.NoError(t, err)
	p, ok := catalog.Get("demo")
	require.True(t, ok)
	assert.Equal(t, persona.Frame{W: 2, H: 2}, p.Frame)
	assert.Len(t, p.Clips["idle"].MS, 2)
}
