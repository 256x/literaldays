package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tdewolff/minify/v2"
	"github.com/tdewolff/minify/v2/css"
)

type Site struct {
	Config
	Year      int
	CSS       string
	Integrity string
	Latest    *Page // newest hoge
}

type Month struct {
	Num, Key string
	Has      bool
}

type Year struct {
	Year   string
	Months []Month
}

// View is the data given to page templates.
type View struct {
	Site  *Site
	Title string // <title>, empty on the home page
	Page  *Page
	Prev  *Page // older
	Next  *Page // newer
	Pages []*Page
	Same  []*Page // same month and day in other years, newest first
	Years []Year
	Older string
	Newer string
}

type builder struct {
	local      bool // building for serve
	dir, out   string
	site       Site
	pages      []*Page
	byURL      map[string]*Page
	hoges      []*Page // oldest first
	layouts    map[string]*template.Template
	shortcodes *template.Template
	ogp        *ogpCache
}

func (b *builder) funcs() template.FuncMap {
	return template.FuncMap{
		"version": version, // the generator's release, for a badge
		"webcard": b.webcard,
		"amzcard": amzcard,
		"hoge": func(num string) *Page {
			n, _ := strconv.Atoi(num)
			if n >= 1 && n <= len(b.hoges) {
				return b.hoges[n-1]
			}
			return nil
		},
		"linkify":  linkify,
		"base":     path.Base,
		"dir":      path.Dir,
		"truncate": truncate,
		"num":      func(n int) string { return fmt.Sprintf("%04d", n) },
		"abs":      func(u string) string { return b.linkBase() + u },
		// srcattr keeps non-ASCII image URLs readable instead of re-escaping them.
		"srcattr": func(u string) template.HTMLAttr {
			return template.HTMLAttr(`src="` + html.EscapeString(u) + `"`)
		},
	}
}

// requiredLayouts must exist in templates/. The other layouts are used only
// when the site provides them.
var requiredLayouts = []string{"home", "single", "list"}

func (b *builder) loadTemplates() error {
	root := filepath.Join(b.dir, "templates")
	var err error
	b.shortcodes = template.New("").Funcs(b.funcs())
	// A site without directives needs no shortcodes.
	if found, _ := filepath.Glob(filepath.Join(root, "shortcodes", "*.html")); len(found) > 0 {
		if b.shortcodes, err = b.shortcodes.ParseFiles(found...); err != nil {
			return err
		}
	}
	b.layouts = map[string]*template.Template{}
	for _, n := range []string{"home", "single", "list", "hoge", "archives", "search", "about"} {
		if _, err := os.Stat(filepath.Join(root, n+".html")); errors.Is(err, fs.ErrNotExist) && !slices.Contains(requiredLayouts, n) {
			continue
		}
		t, err := template.New("base.html").Funcs(b.funcs()).ParseFiles(filepath.Join(root, "base.html"), filepath.Join(root, n+".html"))
		if err != nil {
			return err
		}
		b.layouts[n] = t
	}
	return nil
}

func (b *builder) shortcode(s *Shortcode) (string, error) {
	t := b.shortcodes.Lookup(s.Name + ".html")
	if t == nil {
		return "", fmt.Errorf("%s: unknown directive @%s (no templates/shortcodes/%s.html)", s.Page.Path, s.Name, s.Name)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, s); err != nil {
		return "", fmt.Errorf("%s: @%s: %w", s.Page.Path, s.Name, err)
	}
	return strings.TrimSpace(buf.String()) + "\n", nil
}

func (b *builder) renderPage(p *Page) error {
	c, err := renderMarkdown(p, b.shortcode)
	if err != nil {
		return err
	}
	p.Content = template.HTML(c)
	p.Plain = plain(c)
	p.Subtitle = subtitle(c)
	return nil
}

// renderContent converts hoge posts first because other posts can embed them.
func (b *builder) renderContent() error {
	for _, p := range b.hoges {
		if err := b.renderPage(p); err != nil {
			return err
		}
	}
	var wg sync.WaitGroup
	var once sync.Once
	var first error
	sem := make(chan struct{}, runtime.NumCPU()*2)
	for _, p := range b.pages {
		if p.IsHoge() {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(p *Page) {
			defer func() { <-sem; wg.Done() }()
			if err := b.renderPage(p); err != nil {
				once.Do(func() { first = err })
			}
		}(p)
	}
	wg.Wait()
	return first
}

func (b *builder) write(rel string, data []byte) error {
	p := filepath.Join(b.out, filepath.FromSlash(rel))
	if !strings.HasPrefix(p, filepath.Clean(b.out)+string(filepath.Separator)) {
		return fmt.Errorf("refusing to write outside the output directory: %s", rel)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

func (b *builder) html(u, layout string, v View) error {
	v.Site = &b.site
	var buf bytes.Buffer
	if err := b.layouts[layout].Execute(&buf, v); err != nil {
		return fmt.Errorf("%s: %w", u, err)
	}
	return b.write(strings.TrimPrefix(u, "/")+"index.html", buf.Bytes())
}

func (b *builder) stylesheet() error {
	src, err := os.ReadFile(filepath.Join(b.dir, "assets", "css", "style.css"))
	if err != nil {
		return err
	}
	m := minify.New()
	m.AddFunc("text/css", css.Minify)
	out, err := m.Bytes("text/css", src)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(out)
	b.site.CSS = fmt.Sprintf("/css/style.min.%x.css", sum)
	b.site.Integrity = "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
	return b.write(strings.TrimPrefix(b.site.CSS, "/"), out)
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(to)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}

func newBuilder(dir, out string, memo *fetchMemo) (*builder, error) {
	conf, err := loadConfig(dir)
	if err != nil {
		return nil, err
	}
	b := &builder{dir: dir, out: filepath.Clean(out), byURL: map[string]*Page{}}
	b.site = Site{Config: conf, Year: time.Now().In(conf.Loc).Year()}
	if b.pages, err = loadPages(dir); err != nil {
		return nil, err
	}
	for _, p := range b.pages {
		b.byURL[p.URL] = p
		if p.IsHoge() {
			b.hoges = append(b.hoges, p)
		}
	}
	slices.Reverse(b.hoges)
	if n := len(b.hoges); n > 0 {
		b.site.Latest = b.hoges[n-1]
	}
	if b.ogp, err = loadOGP(dir, memo); err != nil {
		return nil, err
	}
	return b, b.loadTemplates()
}

// linkBase is what goes in front of a link to another page of the site. A
// preview has nothing in front, so that its links stay on the preview server.
func (b *builder) linkBase() string {
	if b.local {
		return ""
	}
	return b.site.BaseURL
}

// cleanOutput empties the output directory. It only ever deletes a directory
// that is missing, empty, or a previous build.
func (b *builder) cleanOutput() error {
	if ents, err := os.ReadDir(b.out); err == nil && len(ents) > 0 {
		if _, err := os.Stat(filepath.Join(b.out, "index.html")); err != nil {
			return fmt.Errorf("%s is not empty and does not look like a build output", b.out)
		}
	}
	if err := os.RemoveAll(b.out); err != nil {
		return err
	}
	return os.MkdirAll(b.out, 0o755)
}

// build generates the site in dir into out and reports how it went.
func build(dir, out string, withStatic bool, memo *fetchMemo) error {
	start := time.Now()
	n, err := buildSite(dir, out, withStatic, false, memo)
	if err != nil {
		return err
	}
	fmt.Printf("%d pages in %s\n", n, time.Since(start).Round(time.Millisecond))
	return nil
}

// buildSite is build without the report; it returns the number of pages.
// serve skips the static files and reads them from the source directory
// instead, and sets local.
func buildSite(dir, out string, withStatic, local bool, memo *fetchMemo) (int, error) {
	b, err := newBuilder(dir, out, memo)
	if err != nil {
		return 0, err
	}
	b.local = local
	if err := b.cleanOutput(); err != nil {
		return 0, err
	}
	if err := b.writeAll(dir, withStatic); err != nil {
		// A half-written output has no index.html, so the next build would
		// not recognize it as its own: take it away.
		os.RemoveAll(b.out)
		return 0, err
	}
	return len(b.pages), nil
}

// writeAll fills the emptied output directory.
func (b *builder) writeAll(dir string, withStatic bool) error {
	if withStatic {
		if err := copyTree(filepath.Join(dir, "static"), b.out); err != nil {
			return err
		}
	}
	for _, step := range []func() error{b.stylesheet, b.renderContent, b.singles, b.home, b.fixed, b.archives, b.hogePages, b.feeds} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}
