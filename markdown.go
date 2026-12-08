package main

import (
	"fmt"
	"html"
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
