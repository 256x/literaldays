package main

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	ghtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

var md = goldmark.New(
	goldmark.WithExtensions(
		extension.GFM, extension.Footnote, extension.DefinitionList, extension.Typographer,
		highlighting.NewHighlighting(
			highlighting.WithStyle("monokai"),
			highlighting.WithFormatOptions(chromahtml.TabWidth(4)),
			highlighting.WithWrapperRenderer(func(w util.BufWriter, c highlighting.CodeBlockContext, entering bool) {
				switch {
				case entering && c.Highlighted():
					w.WriteString(`<div class="highlight">`)
				case c.Highlighted():
					w.WriteString("</div>\n")
				case entering:
					w.WriteString("<pre><code")
					if lang, ok := c.Language(); ok {
						fmt.Fprintf(w, ` class="language-%s"`, html.EscapeString(string(lang)))
					}
					w.WriteString(">")
				default:
					w.WriteString("</code></pre>\n")
				}
			}),
		),
	),
	goldmark.WithParserOptions(parser.WithAutoHeadingID(), parser.WithAttribute()),
	goldmark.WithRendererOptions(ghtml.WithUnsafe()),
)

var linkDestRe = regexp.MustCompile(`\]\([^)]*\)`)

// headingIDs keeps non-ASCII letters in heading anchors (GitHub style).
type headingIDs struct{ used map[string]int }

func (h *headingIDs) Generate(value []byte, _ ast.NodeKind) []byte {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(linkDestRe.ReplaceAllString(string(value), "]"))) {
		switch {
		case unicode.IsLetter(r), unicode.IsNumber(r), unicode.IsMark(r), r == '_', r == '-':
			b.WriteRune(r)
		case unicode.IsSpace(r):
			b.WriteByte('-')
		}
	}
	id := strings.Trim(b.String(), "-")
	if id == "" {
		id = "heading"
	}
	n := h.used[id]
	h.used[id] = n + 1
	if n > 0 {
		id += "-" + strconv.Itoa(n)
	}
	return []byte(id)
}

func (h *headingIDs) Put(value []byte) { h.used[string(value)]++ }

// A directive is a line such as "@card https://example.com/ Title".
var directiveRe = regexp.MustCompile(`^@([A-Za-z]\w*)(?:[ \t]+(.*?))?[ \t\r]*$`)

// Shortcode is the data given to templates/shortcodes/<name>.html.
type Shortcode struct {
	Name  string
	Page  *Page
	named map[string]string
	pos   []string
}

// Get returns a parameter by name (string) or position (int), "" if absent.
func (s *Shortcode) Get(key any) string {
	switch k := key.(type) {
	case string:
		return s.named[k]
	case int:
		if k >= 0 && k < len(s.pos) {
			return s.pos[k]
		}
	}
	return ""
}

func isLink(s string) bool {
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "/")
}

// parseDirective turns the arguments of a directive into named parameters.
// Titles are always last and run to the end of the line.
func parseDirective(name, args string, page *Page) *Shortcode {
	sc := &Shortcode{Name: name, Page: page, named: map[string]string{}, pos: strings.Fields(args)}
	f := sc.pos
	at := func(i int) string { return sc.Get(i) }
	// rest returns what follows the first n fields, keeping its spacing.
	rest := func(n int) string {
		s := strings.TrimSpace(args)
		for ; n > 0 && s != ""; n-- {
			i := strings.IndexAny(s, " \t")
			if i < 0 {
				return ""
			}
			s = strings.TrimSpace(s[i:])
		}
		return s
	}
	switch name {
	case "card", "amazon": // URL [image] title
		sc.named["url"] = at(0)
		if isLink(at(1)) {
			sc.named["image"], sc.named["title"] = at(1), rest(2)
		} else {
			sc.named["title"] = rest(1)
		}
	case "mixi2": // URL title
		sc.named["url"], sc.named["title"] = at(0), rest(1)
	case "tiktok", "twitter":
		sc.named["url"] = at(0)
	case "video": // src [autoplay] [loop]
		sc.named["src"] = at(0)
		for _, o := range f[min(1, len(f)):] {
			sc.named[o] = o
		}
	case "youtube": // ID or URL
		sc.named["id"] = youtubeID(at(0))
	case "spotify": // type ID, or URL
		sc.named["type"], sc.named["id"] = at(0), at(1)
		if u, err := url.Parse(at(0)); err == nil && u.Host == "open.spotify.com" {
			seg := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(seg) >= 2 {
				sc.named["type"], sc.named["id"] = seg[len(seg)-2], seg[len(seg)-1]
			}
		}
	case "img": // name (webp under /img) or name.ext
		n := at(0)
		ext := path.Ext(n)
		sc.named["alt"] = strings.TrimSuffix(n, ext)
		if ext == "" {
			n, sc.named["border"] = n+".webp", "2"
		}
		if !isLink(n) {
			n = "/img/" + n
		}
		sc.named["src"] = n
	}
	return sc
}

func youtubeID(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return s
	}
	if v := u.Query().Get("v"); v != "" {
		return v
	}
	return path.Base(u.Path)
}

// directives replaces every directive line outside code fences with the result
// of fn.
func directives(src string, fn func(name, args string) string) string {
	lines := strings.Split(src, "\n")
	fence := ""
	for i, line := range lines {
		t := strings.TrimSpace(line)
		switch {
		case fence != "":
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
		case strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~"):
			fence = t[:3]
		default:
			if g := directiveRe.FindStringSubmatch(line); g != nil {
				lines[i] = fn(g[1], g[2])
			}
		}
	}
	return strings.Join(lines, "\n")
}

// renderMarkdown expands directives around the markdown conversion so that
// their HTML is never touched by the markdown parser.
func renderMarkdown(p *Page, run func(*Shortcode) (string, error)) (string, error) {
	var outputs []string
	var err error
	src := p.Raw
	// Hoge posts are typed on a phone: "@someone" there is just text.
	if !p.IsHoge() {
		src = directives(src, func(name, args string) string {
			out, e := run(parseDirective(name, args, p))
			if e != nil && err == nil {
				err = e
			}
			outputs = append(outputs, out)
			return fmt.Sprintf("LDSC%dX", len(outputs)-1)
		})
	}
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	ctx := parser.NewContext(parser.WithIDs(&headingIDs{used: map[string]int{}}))
	if err := md.Convert([]byte(src), &buf, parser.WithContext(ctx)); err != nil {
		return "", err
	}
	res := buf.String()
	for i := len(outputs) - 1; i >= 0; i-- {
		token := fmt.Sprintf("LDSC%dX", i)
		res = strings.ReplaceAll(res, "<p>"+token+"</p>", outputs[i])
		res = strings.ReplaceAll(res, token, outputs[i])
	}
	return res, nil
}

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
