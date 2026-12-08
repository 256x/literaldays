package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"html/template"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/BurntSushi/toml"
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
	Site   *Site
	Title  string // <title>, empty on the home page
	Page   *Page
	Prev   *Page // older
	Next   *Page // newer
	Pages  []*Page
	Years  []Year
	Older  string
	Newer  string
	Anchor bool
}

type builder struct {
	dir, out   string
	site       Site
	pages      []*Page
	byURL      map[string]*Page
	hoges      []*Page // oldest first
	layouts    map[string]*template.Template
	shortcodes *template.Template
	ogp        *ogpCache
	urls       []*Page // for the sitemap
}

func isOwnHost(h string) bool { return h == "fumi.day" || h == "www.fumi.day" }

type Card struct {
	URL, Title, Description, Host, ShowURL string
	Image                                  string
}

var daysimageRe = regexp.MustCompile(`\{\{<\s*daysimage\s+([^\s>]+)\s*>\}\}`)
var headingRe = regexp.MustCompile(`(?m)^###[ \t]+.+$`)

func (b *builder) webcard(s *Shortcode) Card {
	c := Card{URL: s.Get("url"), Title: s.Get("title"), Image: s.Get("image"), Description: s.Get("description")}
	u, err := url.Parse(c.URL)
	if err != nil {
		return c
	}
	c.Host = u.Host
	c.ShowURL = u.Host + strings.TrimSuffix(u.Path, "/")

	if isOwnHost(u.Host) {
		if p := b.byURL[strings.ToLower(strings.TrimSuffix(u.Path, "/"))+"/"]; p != nil {
			if c.Image == "" {
				if m := daysimageRe.FindStringSubmatch(p.Raw); m != nil {
					if _, err := os.Stat(filepath.Join(b.dir, "static", "img", m[1]+".webp")); err == nil {
						c.Image = "/img/" + m[1] + ".webp"
					}
				}
			}
			if h := headingRe.FindString(p.Raw); h != "" {
				h = strings.TrimSpace(tagRe.ReplaceAllString(strings.TrimLeft(h, "# \t"), ""))
				c.Title = fmt.Sprintf("%s | %s %s", h, p.Title, p.Date.Format("January 2006"))
			}
		}
	} else if u.Host != "" && (c.Image == "" || c.Description == "" || c.Title == "") {
		o := b.ogp.lookup(c.URL)
		if c.Image == "" {
			c.Image = o.Image
		}
		if c.Description == "" {
			c.Description = o.Description
		}
		if c.Title == "" {
			c.Title = o.Title
		}
	}
	if c.Title == "" {
		c.Title = c.Host
	}
	return c
}

type Amazon struct{ URL, Image, Title, Sub string }

var (
	amzNoiseRe = regexp.MustCompile(`(?i)^(amazon(\.co\.jp)?|本|.*通販.*)$`)
	amzBarRe   = regexp.MustCompile(`\s*\|\s*`)
	amzImageRe = regexp.MustCompile(`^(https://m\.media-amazon\.com/images/I/[^./]+)\..*?\.(jpg|png)(\?.*)?$`)
)

func amzcard(s *Shortcode) Amazon {
	a := Amazon{URL: s.Get("url"), Title: s.Get("title"), Sub: s.Get("sub_info")}
	// Replace the full size product image with a display sized one.
	a.Image = amzImageRe.ReplaceAllString(s.Get("image"), "${1}._SL320_.${2}")
	var parts []string
	for _, p := range strings.Split(amzBarRe.ReplaceAllString(a.Title, "|"), "|") {
		if p != "" && !amzNoiseRe.MatchString(p) {
			parts = append(parts, p)
		}
	}
	if len(parts) > 0 {
		a.Title = parts[0]
		if a.Sub == "" && len(parts) > 1 {
			a.Sub = parts[1]
		}
	}
	return a
}

func (b *builder) funcs() template.FuncMap {
	return template.FuncMap{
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
		"abs":      func(u string) string { return b.site.BaseURL + u },
		// img keeps non-ASCII image URLs readable instead of re-escaping them.
		"srcattr": func(u string) template.HTMLAttr {
			return template.HTMLAttr(`src="` + html.EscapeString(u) + `"`)
		},
	}
}

func (b *builder) loadTemplates() error {
	root := filepath.Join(b.dir, "templates")
	var err error
	b.shortcodes, err = template.New("").Funcs(b.funcs()).ParseGlob(filepath.Join(root, "shortcodes", "*.html"))
	if err != nil {
		return err
	}
	b.layouts = map[string]*template.Template{}
	for _, n := range []string{"home", "single", "list", "hoge", "archives", "search", "about"} {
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
		return "", fmt.Errorf("%s: unknown shortcode %q", s.Page.Base, s.Name)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, s); err != nil {
		return "", fmt.Errorf("%s: %w", s.Page.Base, err)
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

func (b *builder) singles() error {
	var of []*Page
	for _, p := range b.pages {
		switch p.Section {
		case "of":
			of = append(of, p)
		case "":
			layout := p.Layout
			if b.layouts[layout] == nil {
				layout = "single"
			}
			if err := b.html(p.URL, layout, View{Title: p.Title, Page: p}); err != nil {
				return err
			}
			b.urls = append(b.urls, p)
		}
	}
	posts := diary(b.pages)
	index := map[*Page]int{}
	for i, p := range posts {
		index[p] = i
	}
	for _, p := range of {
		v := View{Title: p.Title, Page: p}
		if i, ok := index[p]; ok {
			if i+1 < len(posts) {
				v.Prev = posts[i+1]
			}
			if i > 0 {
				v.Next = posts[i-1]
			}
		}
		if err := b.html(p.URL, "single", v); err != nil {
			return err
		}
		b.urls = append(b.urls, p)
	}

	home := View{}
	if len(posts) > 0 {
		home.Page = posts[0]
	}
	if len(posts) > 1 {
		home.Prev = posts[1]
	}
	if err := b.html("/", "home", home); err != nil {
		return err
	}
	return b.html("/of/", "list", View{Title: "Of", Pages: listOrder(of)})
}

func (b *builder) archives() error {
	terms := map[string][]*Page{}
	months := map[string]bool{}
	for _, p := range b.pages {
		for _, t := range slices.Concat(p.Tags, p.Series) {
			if t != "hoge" && t != "" {
				slug := strings.ReplaceAll(strings.ToLower(t), " ", "-")
				terms[slug] = append(terms[slug], p)
			}
		}
		if !p.Date.IsZero() {
			months[p.Date.Format("200601")] = true
		}
	}
	for slug, pages := range terms {
		title := []rune(slug)
		title[0] = []rune(strings.ToUpper(string(title[0])))[0]
		if err := b.html("/archive/"+slug+"/", "list", View{Title: string(title), Pages: listOrder(pages)}); err != nil {
			return err
		}
	}

	seen := map[string]bool{}
	var years []string
	for m := range months {
		if !seen[m[:4]] {
			seen[m[:4]] = true
			years = append(years, m[:4])
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(years)))
	var table []Year
	for _, y := range years {
		row := Year{Year: y}
		for i := 1; i <= 12; i++ {
			n := fmt.Sprintf("%02d", i)
			row.Months = append(row.Months, Month{Num: n, Key: y + n, Has: months[y+n]})
		}
		table = append(table, row)
	}
	for _, p := range b.pages {
		if p.Section == "" && p.Layout == "archives" {
			return b.html(p.URL, "archives", View{Title: p.Title, Page: p, Years: table})
		}
	}
	return nil
}

func (b *builder) hogePages() error {
	newest := slices.Clone(b.hoges)
	slices.Reverse(newest)
	per := b.site.HogePerPage
	total := max(1, (len(newest)+per-1)/per)
	link := func(n int) string {
		if n == 1 {
			return "/hoge/"
		}
		return fmt.Sprintf("/hoge/page/%d/", n)
	}
	for n := 1; n <= total; n++ {
		v := View{Title: "過去ほげ", Pages: newest[min((n-1)*per, len(newest)):min(n*per, len(newest))]}
		if n < total {
			v.Older = link(n + 1)
		}
		if n > 1 {
			v.Newer = link(n - 1)
		}
		if err := b.html(link(n), "hoge", v); err != nil {
			return err
		}
	}
	return b.write("hoge/page/1/index.html", []byte(`<!DOCTYPE html><meta charset="utf-8"><meta http-equiv="refresh" content="0; url=/hoge/">`))
}

func xmlText(s string) string {
	var buf bytes.Buffer
	xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func (b *builder) feeds() error {
	var rss strings.Builder
	base := b.site.BaseURL
	fmt.Fprintf(&rss, `<?xml version="1.0" encoding="utf-8"?>
<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom">
  <channel>
    <title>%[1]s</title>
    <link>%[2]s/</link>
    <description>Recent content on %[1]s</description>
    <generator>literaldays</generator>
    <language>ja</language>
    <lastBuildDate>%[3]s</lastBuildDate>
    <atom:link href="%[2]s/index.xml" rel="self" type="application/rss+xml" />
`, xmlText(b.site.Title), base, time.Now().In(jst).Format(time.RFC1123Z))

	type entry struct {
		Title     string `json:"title"`
		Subtitle  string `json:"subtitle"`
		Contents  string `json:"contents"`
		Permalink string `json:"permalink"`
		Date      string `json:"date"`
		Slug      string `json:"slug"`
	}
	var index []entry
	n := 0
	for _, p := range b.pages {
		if p.Section != "of" {
			continue
		}
		index = append(index, entry{p.Title, p.Subtitle, html.UnescapeString(p.Plain), base + p.URL, p.Date.Format("20060102"), p.Base})
		if n >= b.site.RSSLimit {
			continue
		}
		n++
		title := p.Title
		if p.Subtitle != "" {
			title += " | " + p.Subtitle
		}
		fmt.Fprintf(&rss, `    <item>
      <title>%s</title>
      <link>%s</link>
      <pubDate>%s</pubDate>
      <guid>%s</guid>
      <description>%s</description>
    </item>
`, xmlText(title), base+p.URL, p.Date.Format(time.RFC1123Z), base+p.URL, xmlText(absolutize(base, string(p.Content))))
	}
	rss.WriteString("  </channel>\n</rss>\n")
	if err := b.write("index.xml", []byte(rss.String())); err != nil {
		return err
	}
	j, err := json.Marshal(index)
	if err != nil {
		return err
	}
	if err := b.write("index.json", j); err != nil {
		return err
	}

	var sm strings.Builder
	sm.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	fmt.Fprintf(&sm, "<url><loc>%s/</loc></url>\n<url><loc>%s/hoge/</loc></url>\n", base, base)
	for _, p := range b.urls {
		mod := ""
		if !p.Date.IsZero() {
			mod = "<lastmod>" + p.Date.Format(time.RFC3339) + "</lastmod>"
		}
		fmt.Fprintf(&sm, "<url><loc>%s</loc>%s</url>\n", xmlText(base+p.URL), mod)
	}
	sm.WriteString("</urlset>\n")
	return b.write("sitemap.xml", []byte(sm.String()))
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

func build(dir, out string, withStatic bool) error {
	start := time.Now()
	b := &builder{dir: dir, out: filepath.Clean(out), byURL: map[string]*Page{}}
	b.site = Site{Config: Config{RSSLimit: 20, HogePerPage: 12}, Year: time.Now().In(jst).Year()}
	if _, err := toml.DecodeFile(filepath.Join(dir, "site.toml"), &b.site.Config); err != nil {
		return err
	}
	b.site.BaseURL = strings.TrimSuffix(b.site.BaseURL, "/")

	var err error
	if b.pages, err = loadPages(dir); err != nil {
		return err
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
	if b.ogp, err = loadOGP(dir); err != nil {
		return err
	}
	if err := b.loadTemplates(); err != nil {
		return err
	}

	// Only ever delete a directory that is empty, missing, or a previous build.
	if ents, err := os.ReadDir(b.out); err == nil && len(ents) > 0 {
		if _, err := os.Stat(filepath.Join(b.out, "index.html")); err != nil {
			return fmt.Errorf("%s is not empty and does not look like a build output", b.out)
		}
	}
	if err := os.RemoveAll(b.out); err != nil {
		return err
	}
	if err := os.MkdirAll(b.out, 0o755); err != nil {
		return err
	}
	if withStatic {
		if err := copyTree(filepath.Join(dir, "static"), b.out); err != nil {
			return err
		}
	}
	for _, step := range []func() error{b.stylesheet, b.renderContent, b.singles, b.archives, b.hogePages, b.feeds} {
		if err := step(); err != nil {
			return err
		}
	}
	fmt.Printf("%d pages in %s\n", len(b.pages), time.Since(start).Round(time.Millisecond))
	return nil
}
