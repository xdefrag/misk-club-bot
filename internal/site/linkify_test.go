package site

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLinkify(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "empty",
			in:   "",
			want: "",
		},
		{
			name: "plain text",
			in:   "Пьем чай и обсуждаем <темы>",
			want: "Пьем чай и обсуждаем &lt;темы&gt;",
		},
		{
			name: "url",
			in:   "Текст: https://example.com/page",
			want: `Текст: <a href="https://example.com/page" rel="nofollow noopener">https://example.com/page</a>`,
		},
		{
			name: "trailing period",
			in:   "Ссылка https://example.com/page.",
			want: `Ссылка <a href="https://example.com/page" rel="nofollow noopener">https://example.com/page</a>.`,
		},
		{
			name: "trailing parenthesis",
			in:   "Ссылка (https://example.com/page)",
			want: `Ссылка (<a href="https://example.com/page" rel="nofollow noopener">https://example.com/page</a>)`,
		},
		{
			name: "query string",
			in:   "https://example.com/?book=1&page=2",
			want: `<a href="https://example.com/?book=1&amp;page=2" rel="nofollow noopener">https://example.com/?book=1&amp;page=2</a>`,
		},
		{
			name: "html injection",
			in:   `<script>alert(1)</script> https://example.com/"><b>`,
			want: `&lt;script&gt;alert(1)&lt;/script&gt; <a href="https://example.com/" rel="nofollow noopener">https://example.com/</a>&#34;&gt;&lt;b&gt;`,
		},
		{
			name: "two urls",
			in:   "https://a.example/ и https://b.example/",
			want: `<a href="https://a.example/" rel="nofollow noopener">https://a.example/</a> и <a href="https://b.example/" rel="nofollow noopener">https://b.example/</a>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, string(linkify(tt.in)))
		})
	}
}
