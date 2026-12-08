package main

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"net/url"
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

var (
	argPattern = `(?:[\w-]+=)?(?:"(?:\\.|[^"\\])*"|` + "`[^`]*`" + `|[^\s"` + "`" + `>]+)`
	scRe       = regexp.MustCompile(`\{\{<\s*([\w-]+)((?:\s*` + argPattern + `)*?)\s*/?>\}\}`)
	argRe      = regexp.MustCompile(argPattern)
	// {{</* name */>}} shows a shortcode literally instead of running it.
	scEscRe = regexp.MustCompile(`(?s)\{\{<\s*/\*(.*?)\*/\s*>\}\}`)
)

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

func (s *Shortcode) IsNamedParams() bool { return len(s.named) > 0 }

func parseShortcode(name, args string, page *Page) *Shortcode {
	sc := &Shortcode{Name: name, Page: page, named: map[string]string{}}
	for _, a := range argRe.FindAllString(args, -1) {
		key := ""
		if i := strings.IndexByte(a, '='); i > 0 && !strings.ContainsAny(a[:i], "\"`/:?.") {
			key, a = a[:i], a[i+1:]
		}
		if len(a) >= 2 && a[0] == '"' {
			a = strings.ReplaceAll(a[1:len(a)-1], `\"`, `"`)
		} else if len(a) >= 2 && a[0] == '`' {
			a = a[1 : len(a)-1]
		}
		if key == "" {
			sc.pos = append(sc.pos, a)
		} else {
			sc.named[key] = a
		}
	}
	return sc
}

// renderMarkdown expands shortcodes around the markdown conversion so that
// their HTML is never touched by the markdown parser.
func renderMarkdown(p *Page, run func(*Shortcode) (string, error)) (string, error) {
	var escaped, outputs []string
	src := scEscRe.ReplaceAllStringFunc(p.Raw, func(m string) string {
		escaped = append(escaped, "{{<"+scEscRe.FindStringSubmatch(m)[1]+">}}")
		return fmt.Sprintf("LDESC%dX", len(escaped)-1)
	})
	var err error
	src = scRe.ReplaceAllStringFunc(src, func(m string) string {
		g := scRe.FindStringSubmatch(m)
		out, e := run(parseShortcode(g[1], g[2], p))
		if e != nil && err == nil {
			err = e
		}
		outputs = append(outputs, out)
		return fmt.Sprintf("LDSC%dX", len(outputs)-1)
	})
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
	for i := len(escaped) - 1; i >= 0; i-- {
		res = strings.ReplaceAll(res, fmt.Sprintf("LDESC%dX", i), html.EscapeString(escaped[i]))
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
