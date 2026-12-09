package main

import (
	"cmp"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // zone names work on hosts without a zoneinfo database

	"github.com/BurntSushi/toml"
	"gopkg.in/yaml.v3"
)

func loadConfig(dir string) (Config, error) {
	c := Config{RSSLimit: 20, HogePerPage: 12, PostsDir: "posts", Lang: "en", Timezone: "UTC"}
	if _, err := toml.DecodeFile(filepath.Join(dir, "site.toml"), &c); err != nil {
		return c, err
	}
	c.BaseURL = strings.TrimSuffix(c.BaseURL, "/")
	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		return c, fmt.Errorf("site.toml: timezone must be a name such as \"UTC\" or \"Asia/Tokyo\": %v", err)
	}
	c.Loc = loc
	switch {
	case hostOf(c.BaseURL) == "":
		return c, fmt.Errorf("site.toml: base_url must be an absolute URL")
	case c.HogePerPage < 1:
		return c, fmt.Errorf("site.toml: hoge_per_page must be at least 1")
	case c.PostsDir == "" || strings.ContainsAny(c.PostsDir, "/\\") || slices.Contains([]string{".", "..", "hoge", "archive", "archives"}, c.PostsDir):
		return c, fmt.Errorf("site.toml: posts_dir must be a plain directory name under content/, not %q", c.PostsDir)
	case c.RSSLimit < 0:
		return c, fmt.Errorf("site.toml: rss_limit must not be negative")
	}
	for i, m := range c.Menu {
		if m.Name == "" || m.URL == "" {
			return c, fmt.Errorf("site.toml: menu entry %d needs both name and url", i+1)
		}
	}
	return c, nil
}

// Config is site.toml.
type Config struct {
	Title       string     `toml:"title"`
	BaseURL     string     `toml:"base_url"` // without trailing slash
	RSSLimit    int        `toml:"rss_limit"`
	HogePerPage int        `toml:"hoge_per_page"`
	PostsDir    string     `toml:"posts_dir"` // directory under content/ that holds the posts
	Menu        []MenuItem `toml:"menu"`
	Lang        string     `toml:"lang"`     // language code of the site, for <html lang> and the feed
	Timezone    string     `toml:"timezone"` // IANA name; the clock of the footer year and the feed

	Loc *time.Location `toml:"-"` // Timezone, loaded
}

// MenuItem is one [[menu]] entry of site.toml, for the templates to list.
type MenuItem struct {
	Name string `toml:"name"` // text, and the label of an icon
	URL  string `toml:"url"`
	Icon string `toml:"icon"` // class names of an icon font, such as "fa-solid fa-house"
}

// Page is one markdown file under content/.
type Page struct {
	Path    string // source file, relative to the site directory
	Section string // directory under content/: the posts, "hoge", or "" (top level)
	Base    string // file name without .md
	Title   string
	Date    time.Time
	Tags    []string
	Series  []string // "archive" taxonomy
	Layout  string
	Image   string
	URL     string // root relative
	Raw     string // markdown body

	Content  template.HTML
	Plain    string // tags stripped, entities kept
	Subtitle string // text of the first h3
	HogeNum  int
}

// IsHoge reports whether the page is a hoge post: it lives in content/hoge/, or
// it has the tag "hoge" (the older way).
func (p *Page) IsHoge() bool { return p.Section == "hoge" || slices.Contains(p.Tags, "hoge") }

func splitFrontMatter(src string) (map[string]any, string, error) {
	src = strings.TrimPrefix(src, "\ufeff")
	first, rest, _ := strings.Cut(src, "\n")
	fence := strings.TrimSpace(first)
	meta := map[string]any{}
	if fence != "+++" && fence != "---" {
		return meta, src, nil
	}
	var head strings.Builder
	for {
		line, tail, more := strings.Cut(rest, "\n")
		rest = tail
		if strings.TrimSpace(line) == fence {
			break
		}
		if !more {
			return nil, "", fmt.Errorf("unterminated front matter")
		}
		head.WriteString(line + "\n")
	}
	var err error
	if fence == "+++" {
		_, err = toml.Decode(head.String(), &meta)
	} else {
		err = yaml.Unmarshal([]byte(head.String()), &meta)
	}
	if err != nil {
		return nil, "", err
	}
	low := make(map[string]any, len(meta))
	for k, v := range meta {
		low[strings.ToLower(k)] = v
	}
	return low, rest, nil
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func list(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, e := range x {
			out = append(out, fmt.Sprint(e))
		}
		return out
	}
	return nil
}

func parseDate(v any) (time.Time, error) {
	switch x := v.(type) {
	case nil:
		return time.Time{}, nil
	case time.Time:
		// TOML local datetimes carry a placeholder zone: read them as UTC.
		if strings.HasSuffix(x.Location().String(), "-local") {
			return time.Date(x.Year(), x.Month(), x.Day(), x.Hour(), x.Minute(), x.Second(), 0, time.UTC), nil
		}
		return x, nil
	case string:
		for _, l := range []string{time.RFC3339, "2006-01-02T15:04:05Z0700", "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
			if t, err := time.Parse(l, x); err == nil {
				return t, nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("bad date %v", v)
}

func parsePage(section, base, src string) (*Page, bool, error) {
	meta, body, err := splitFrontMatter(src)
	if err != nil {
		return nil, false, err
	}
	date, err := parseDate(meta["date"])
	if err != nil {
		return nil, false, err
	}
	p := &Page{
		Section: section, Base: base, Raw: body, Date: date,
		Title: str(meta["title"]), Layout: str(meta["layout"]), Image: str(meta["image"]),
		Tags: list(meta["tags"]), Series: list(meta["archive"]),
	}
	if p.Image != "" && !strings.Contains(p.Image, "://") {
		p.Image = "/" + strings.TrimPrefix(p.Image, "/")
	}
	switch {
	case str(meta["url"]) != "":
		p.URL = "/" + strings.Trim(str(meta["url"]), "/") + "/"
	case section == "":
		p.URL = "/" + strings.ToLower(base) + "/"
	default:
		p.URL = "/" + section + "/" + strings.ToLower(base) + "/"
	}
	draft, _ := meta["draft"].(bool)
	return p, !draft && !date.After(time.Now()), nil
}

// loadPages reads every page, newest first. Section index files are skipped.
func loadPages(dir string) ([]*Page, error) {
	root := filepath.Join(dir, "content")
	var pages []*Page
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") || d.Name() == "_index.md" {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		section := ""
		if before, _, ok := strings.Cut(filepath.ToSlash(rel), "/"); ok {
			section = before
		}
		p, publish, err := parsePage(section, strings.TrimSuffix(d.Name(), ".md"), string(b))
		if err != nil {
			return fmt.Errorf("content/%s: %w", filepath.ToSlash(rel), err)
		}
		p.Path = "content/" + filepath.ToSlash(rel)
		if publish {
			pages = append(pages, p)
		}
		return nil
	})
	sortPages(pages)
	numberHoge(pages)
	return pages, err
}

// compareTie orders pages that share a date, by title then file name.
func compareTie(a, b *Page) int {
	if a.Title != b.Title {
		return cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	}
	return cmp.Compare(a.Base, b.Base)
}

// sortPages puts the newest page first.
func sortPages(pages []*Page) {
	slices.SortStableFunc(pages, func(a, b *Page) int {
		return cmp.Or(b.Date.Compare(a.Date), compareTie(a, b))
	})
}

// listOrder is sortPages with same-day ties reversed, as list pages show them.
func listOrder(pages []*Page) []*Page {
	out := slices.Clone(pages)
	slices.SortStableFunc(out, func(a, b *Page) int {
		return cmp.Or(b.Date.Compare(a.Date), compareTie(b, a))
	})
	return out
}

// numberHoge numbers hoge posts from the oldest. pages must be newest first.
func numberHoge(pages []*Page) {
	n := 0
	for i := len(pages) - 1; i >= 0; i-- {
		if pages[i].IsHoge() {
			n++
			pages[i].HogeNum = n
		}
	}
}

// postsIn returns the posts in the given section without hoge, newest first.
func postsIn(pages []*Page, section string) []*Page {
	var out []*Page
	for _, p := range pages {
		if p.Section == section && !p.IsHoge() {
			out = append(out, p)
		}
	}
	return out
}
