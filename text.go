package main

import (
	"html"
	"html/template"
	"net/url"
	"regexp"
	"strings"
)

var (
	tagRe    = regexp.MustCompile(`(?s)<!--.*?-->|<script\b.*?</script>|<style\b.*?</style>|<[^>]*>`)
	spaceRe  = regexp.MustCompile(`[ \t]+`)
	blankRe  = regexp.MustCompile(`\n\s*\n+`)
	h3Re     = regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`)
	linkRe   = regexp.MustCompile(`(https?://[^\s]+)`)
	rootedRe = regexp.MustCompile(`((?:src|href)=")/([^/"][^"]*"|")`)
)

func plain(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.NewReplacer("</p>", "\n", "<br>", "\n", "<br />", "\n").Replace(s)
	s = tagRe.ReplaceAllString(s, "")
	s = spaceRe.ReplaceAllString(s, " ")
	return strings.TrimLeft(blankRe.ReplaceAllString(s, "\n"), " \n")
}

func subtitle(content string) string {
	if m := h3Re.FindStringSubmatch(content); m != nil {
		return strings.TrimSpace(html.UnescapeString(tagRe.ReplaceAllString(m[1], "")))
	}
	return ""
}

func linkify(s string) template.HTML {
	return template.HTML(linkRe.ReplaceAllString(s, `<a href="$1" target="_blank">$1</a>`))
}

func truncate(n int, s string) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := string(r[:n])
	if i := strings.LastIndexAny(cut, " \n"); i > len(cut)*3/4 {
		cut = cut[:i]
	}
	return cut + "…"
}

// absolutize turns root relative links into absolute ones (for feeds).
func absolutize(base, s string) string {
	return rootedRe.ReplaceAllString(s, "${1}"+base+"/${2}")
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Host
}
