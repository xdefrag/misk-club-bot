package bot

import (
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
)

func units(text string) int {
	return len(utf16.Encode([]rune(text)))
}

func TestSplitMessageRespectsLimitAndPreservesText(t *testing.T) {
	cases := []string{
		"",
		"короткий текст",
		strings.Repeat("а", 10_000),
		strings.Repeat("😀", 3_000),
		"первая строка\n" + strings.Repeat("б", 8_000),
	}
	for _, source := range cases {
		chunks := splitMessage(source, 4096)
		if source == "" {
			assert.Equal(t, []string{""}, chunks)
			continue
		}
		var joined strings.Builder
		for _, chunk := range chunks {
			assert.LessOrEqual(t, units(chunk), 4096)
			assert.NotEmpty(t, chunk)
			joined.WriteString(chunk)
		}
		assert.Equal(t, source, joined.String())
	}
}

func TestSplitMessageBoundaries(t *testing.T) {
	assert.Len(t, splitMessage(strings.Repeat("а", 4096), 4096), 1)
	assert.Len(t, splitMessage(strings.Repeat("а", 4097), 4096), 2)
	assert.Len(t, splitMessage(strings.Repeat("😀", 2048), 4096), 1)
	assert.Len(t, splitMessage(strings.Repeat("😀", 2049), 4096), 2)
}

func TestSplitMessagePrefersNewlineBoundary(t *testing.T) {
	source := strings.Repeat("б", 4_000) + "\n" + strings.Repeat("в", 3_000)
	chunks := splitMessage(source, 4096)
	if len(chunks) < 2 {
		t.Fatalf("expected several chunks, got %d", len(chunks))
	}
	assert.True(t, strings.HasSuffix(chunks[0], "\n"))
}
