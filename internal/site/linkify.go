package site

import (
	"html"
	"html/template"
	"regexp"
	"strings"
)

var urlPattern = regexp.MustCompile(`https?://[^\s<>"']+`)

// linkify экранирует текст и превращает http(s)-ссылки в кликабельные.
func linkify(text string) template.HTML {
	if text == "" {
		return ""
	}
	var b strings.Builder
	last := 0
	for _, loc := range urlPattern.FindAllStringIndex(text, -1) {
		url, suffix := trimURLSuffix(text[loc[0]:loc[1]])
		if url == "" {
			continue
		}
		b.WriteString(html.EscapeString(text[last:loc[0]]))
		b.WriteString(`<a href="`)
		b.WriteString(html.EscapeString(url))
		b.WriteString(`" rel="nofollow noopener">`)
		b.WriteString(html.EscapeString(url))
		b.WriteString(`</a>`)
		b.WriteString(html.EscapeString(suffix))
		last = loc[1]
	}
	b.WriteString(html.EscapeString(text[last:]))
	return template.HTML(b.String())
}

// trimURLSuffix отделяет знаки препинания, которые не относятся к адресу.
func trimURLSuffix(raw string) (string, string) {
	var suffix string
	for len(raw) > 0 {
		last := raw[len(raw)-1]
		if strings.ContainsRune(".,;:!?»”\"'", rune(last)) {
			suffix = string(last) + suffix
			raw = raw[:len(raw)-1]
			continue
		}
		if (last == ')' || last == ']' || last == '}') && unbalanced(raw, last) {
			suffix = string(last) + suffix
			raw = raw[:len(raw)-1]
			continue
		}
		break
	}
	return raw, suffix
}

func unbalanced(s string, closing byte) bool {
	var opening byte
	switch closing {
	case ')':
		opening = '('
	case ']':
		opening = '['
	case '}':
		opening = '{'
	default:
		return false
	}
	return strings.Count(s, string(closing)) > strings.Count(s, string(opening))
}
