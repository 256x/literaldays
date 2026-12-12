package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// writeSite creates a site from path -> content.
func writeSite(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func testSite() map[string]string {
	post := func(date, extra, body string) string {
		return "+++\ndate = \"" + date + "\"\ntitle = \"T" + date[8:10] + "\"\n" + extra + "\n+++\n\n" + body + "\n"
	}
	files := map[string]string{
		"site.toml":            "title = \"s\"\nbase_url = \"https://example.test\"\nposts_dir = \"of\"\nhoge_per_page = 1\nrss_limit = 1\n",
		"assets/css/style.css": "a { color: red; }",
		"static/img/a.webp":    "x",
		"content/of/a.md":      post("2020-01-01", `tags = ["202001"]`, "### First\n\n@img a"),
		"content/of/b.md":      post("2020-01-02", `tags = ["202001"]`, "@card https://www.example.test/of/a/\n\n[x](/about/)"),
		"content/hoge/h1.md":   post("2020-01-03", `tags = ["hoge"]`, "one"),
		"content/hoge/h2.md":   post("2020-01-04", `tags = ["hoge"]`, "@two https://h.test/"),
		"content/of/z.md":      post("2019-11-01", `tags = ["201911"]`, "old"),
		"content/about.md":     "---\ntitle: about\nlayout: about\n---\nhi",
		"content/archives.md":  "---\ntitle: archives\nlayout: archives\nurl: /archives\n---\n",
		"templates/base.html":  `{{ .Title }}|{{ template "main" . }}|{{ with .Site.Latest }}latest={{ .HogeNum }}{{ end }}`,

		"templates/shortcodes/img.html":  `<img src="{{ .Get "src" }}">`,
		"templates/shortcodes/card.html": `{{ with webcard . }}card={{ .Title }};{{ .Image }}{{ end }}`,
	}
	for name, body := range map[string]string{
		"home":     `{{ .Page.Base }} prev={{ with .Prev }}{{ .Base }}{{ end }}`,
		"single":   `prev={{ with .Prev }}{{ .Base }}{{ end }} next={{ with .Next }}{{ .Base }}{{ end }} {{ .Page.Content }}`,
		"list":     `{{ range .Pages }}{{ .Base }},{{ end }} older={{ .Older }} newer={{ .Newer }}`,
		"hoge":     `{{ range .Pages }}#{{ .HogeNum }} {{ .Plain }}{{ end }} older={{ .Older }}`,
		"archives": `{{ range .Years }}{{ .Year }}:{{ range .Months }}{{ if .Has }}{{ .Key }}{{ end }}{{ end }}{{ end }}`,
		"search":   ``,
		"about":    `{{ .Page.Content }}`,
	} {
		files["templates/"+name+".html"] = `{{ define "main" }}` + body + `{{ end }}`
	}
	return files
}

func TestBuild(t *testing.T) {
	dir := writeSite(t, testSite())
	out := filepath.Join(dir, "public")
	// Twice: the second run must be able to replace the first.
	for range 2 {
		if err := build(dir, out, true, newFetchMemo()); err != nil {
			t.Fatal(err)
		}
	}
	for file, wants := range map[string][]string{
		"index.html":                {"b prev=a", "latest=2"},
		"of/a/index.html":           {"prev=z next=b", `<img src="/img/a.webp">`},
		"of/b/index.html":           {"prev=a next=", "card=First | T01 January 2020;/img/a.webp"},
		"of/index.html":             {"b,a,z,"},
		"about/index.html":          {"<p>hi</p>"},
		"archives/index.html":       {"2020:202001", "2019:201911"},
		"archive/202001/index.html": {"202001|b,a,", "older=/archive/201911/ newer=|"},
		"archive/201911/index.html": {"older= newer=/archive/202001/"},
		"hoge/index.html":           {"#2 @two", "older=/hoge/page/2/"},
		"hoge/page/2/index.html":    {"#1 one"},
		"index.xml":                 {"<guid>https://example.test/of/b/</guid>", "https://example.test/about/"},
		"index.json":                {`"slug":"a"`},
		"sitemap.xml":               {"<loc>https://example.test/of/a/</loc>", "<loc>https://example.test/about/</loc>"},
		"img/a.webp":                {"x"},
	} {
		b, err := os.ReadFile(filepath.Join(out, file))
		if err != nil {
			t.Error(err)
			continue
		}
		for _, want := range wants {
			if !strings.Contains(string(b), want) {
				t.Errorf("%s: missing %q in %s", file, want, b)
			}
		}
	}
	if b, _ := os.ReadFile(filepath.Join(out, "index.xml")); strings.Count(string(b), "<item>") != 1 {
		t.Error("rss_limit not applied")
	}
}

func TestBuildErrors(t *testing.T) {
	for want, change := range map[string][2]string{
		"unknown directive @nope": {"content/of/c.md", "+++\n+++\n@nope x\n"},
		"content/of/c.md":         {"content/of/c.md", "+++\ndate = \"soon\"\n+++\n"},
		"unterminated":            {"content/of/c.md", "+++\ntitle = \"x\"\n"},
		"hoge_per_page":           {"site.toml", "base_url = \"https://example.test\"\nhoge_per_page = 0\n"},
		"base_url":                {"site.toml", "title = \"s\"\n"},
	} {
		files := testSite()
		files[change[0]] = change[1]
		dir := writeSite(t, files)
		err := build(dir, filepath.Join(dir, "public"), false, newFetchMemo())
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want error %q, got %v", want, err)
		}
	}
}

func TestBuildKeepsForeignDirectory(t *testing.T) {
	dir := writeSite(t, testSite())
	if err := build(dir, filepath.Join(dir, "content"), false, newFetchMemo()); err == nil {
		t.Fatal("must refuse to delete a directory that is not a build output")
	}
	if _, err := os.Stat(filepath.Join(dir, "content", "about.md")); err != nil {
		t.Fatal(err)
	}
}

func TestAmazon(t *testing.T) {
	a := amzcard(parseDirective("amazon", "https://a.test https://m.media-amazon.com/images/I/ab12._AC_SX679_.jpg Book | Author | 本 | 通販 | Amazon", nil))
	if a.Title != "Book" || a.Sub != "Author" || a.Image != "https://m.media-amazon.com/images/I/ab12._SL320_.jpg" {
		t.Errorf("%+v", a)
	}
}

func TestParseOGP(t *testing.T) {
	o := parseOGP("https://x.test/a/b", `<meta property="og:title" content="A &amp; B"><meta content='d' name="description"><meta property="og:image" content="/i.png">`)
	if o != (OGP{Title: "A & B", Description: "d", Image: "https://x.test/i.png"}) {
		t.Errorf("%+v", o)
	}
}

func TestSameDay(t *testing.T) {
	post := func(base string) *Page {
		d, _ := time.Parse("20060102", (base + "01")[:8])
		return &Page{Base: base, Date: d}
	}
	posts := []*Page{post("20260301"), post("20250301_2"), post("20250301"), post("20240302"), post("20230301_ramen"), post("200303")}
	var got []string
	for _, p := range sameDay(posts[0], posts) {
		got = append(got, p.Base)
	}
	if want := []string{"20250301", "20230301_ramen"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if n := len(sameDay(posts[4], posts)); n != 2 {
		t.Errorf("later years must be listed too, got %d", n)
	}
	if sameDay(post("200303"), posts) != nil {
		t.Error("a monthly compilation has no same day")
	}
}

func TestMessageText(t *testing.T) {
	for args, want := range map[string]string{"": "", "なんか 買った？": "なんか 買った？"} {
		if got := parseDirective("message", args, nil).Get("text"); got != want {
			t.Errorf("%q: got %q", args, got)
		}
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The starter site must build as it is, offline, and use all four directives.
func TestInitStarter(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	if err := initSite(dir); err != nil {
		t.Fatal(err)
	}
	// init never overwrites.
	if err := initSite(dir); err == nil {
		t.Fatal("init over an existing site should fail")
	}
	// Seed the webcard cache so that the test does not touch the network.
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	cache := `{"https://go.dev/": {"title": "CardTitle", "description": "CardDesc"}}`
	if err := os.WriteFile(filepath.Join(dir, "data", "ogp.json"), []byte(cache), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "public")
	if err := build(dir, out, true, newFetchMemo()); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"index.html", "about/index.html", "posts/index.html", "search/index.html", "index.xml", "sitemap.xml", "img/jellyfish.jpg", "favicon.svg"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	first := read(t, filepath.Join(out, "posts/20260101/index.html"))
	second := read(t, filepath.Join(out, "posts/20260102/index.html"))
	third := read(t, filepath.Join(out, "posts/20260103/index.html"))
	for _, want := range []string{"<del>", "<table>", "<blockquote>", `type="checkbox"`, `class="highlight"`, `<a href="https://go.dev/">`, `<img src="https://i.ytimg.com/vi/PT2_F-1esPk/hqdefault.jpg"`} {
		if !strings.Contains(first, want) {
			t.Errorf("the Markdown sample lacks %q", want)
		}
	}
	for _, want := range []string{`src="/img/jellyfish.jpg"`, "CardTitle", "CardDesc"} {
		if !strings.Contains(second, want) {
			t.Errorf("20260102 lacks %q", want)
		}
	}
	for _, want := range []string{"youtube-nocookie.com/embed/PT2_F-1esPk", "open.spotify.com/embed/track/7BKLCZ1jbUBVqRi2FVlTVw", `class="twitter-tweet"`, "https://x.com/jack/status/20"} {
		if !strings.Contains(third, want) {
			t.Errorf("20260103 lacks %q", want)
		}
	}
	about := read(t, filepath.Join(out, "about/index.html"))
	if !strings.Contains(about, ">literalday</text>") || !strings.Contains(about, ">"+version()+"</text>") {
		t.Errorf("the about page lacks the version badge:\n%s", about)
	}
	home := read(t, filepath.Join(out, "index.html"))
	for _, want := range []string{`href="/search/"`, `aria-label="Search"`, `class="fa-solid fa-magnifying-glass"`} {
		if !strings.Contains(home, want) {
			t.Errorf("the menu lacks %q", want)
		}
	}
	if !strings.Contains(read(t, filepath.Join(out, "archive/202601/index.html")), "20260102") {
		t.Error("the month archive does not list its posts")
	}
	if !strings.Contains(read(t, filepath.Join(out, "archives/index.html")), `/archive/202601/`) {
		t.Error("the archive table does not link the month")
	}
	searchPage := read(t, filepath.Join(out, "search/index.html"))
	if !strings.Contains(searchPage, "/index.json") {
		t.Error("the search page does not load the index")
	}
	if !strings.Contains(searchPage, "isComposing") || !strings.Contains(searchPage, "compositionend") {
		t.Error("the search page does not wait for IME conversion")
	}
	if !strings.Contains(read(t, filepath.Join(out, "index.json")), "is one post, and its file name") {
		t.Error("the search index lacks the post text")
	}
	// The directive lines shown inside code blocks stay as written.
	if !strings.Contains(third, "@youtube https://www.youtube.com/watch?v=PT2_F-1esPk") {
		t.Error("the written form of @youtube is missing from the sample")
	}
	if strings.Contains(first+second+third, "LDSC") {
		t.Error("a directive was left unexpanded")
	}
	if strings.Contains(read(t, filepath.Join(out, "sitemap.xml")), "/hoge/") {
		t.Error("sitemap lists /hoge/ although the site has no hoge posts")
	}
	if _, err := os.Stat(filepath.Join(out, "hoge")); err == nil {
		t.Error("hoge pages were written for a site without hoge posts")
	}
}

// Only home, single and list are required; a site with no posts still builds.
func TestMinimalSite(t *testing.T) {
	files := map[string]string{
		"site.toml":            "title = \"s\"\nbase_url = \"https://example.test\"\n",
		"assets/css/style.css": "a { color: red; }",
		"static/.keep":         "",
		"content/.keep":        "",
		"templates/base.html":  `{{ template "main" . }}`,
	}
	for _, n := range []string{"home", "single", "list"} {
		files["templates/"+n+".html"] = `{{ define "main" }}` + n + `{{ end }}`
	}
	dir := writeSite(t, files)
	out := filepath.Join(dir, "public")
	if err := build(dir, out, true, newFetchMemo()); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(out, "index.html")); got != "home" {
		t.Errorf("home = %q", got)
	}
	if err := os.Remove(filepath.Join(dir, "templates", "list.html")); err != nil {
		t.Fatal(err)
	}
	if err := build(dir, out, true, newFetchMemo()); err == nil {
		t.Error("a missing required template should fail the build")
	}
}

func TestPostsDir(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) {
		if err := os.WriteFile(filepath.Join(dir, "site.toml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("base_url = \"https://example.test\"\n")
	if c, err := loadConfig(dir); err != nil || c.PostsDir != "posts" {
		t.Errorf("default posts_dir = %q, %v", c.PostsDir, err)
	}
	for _, bad := range []string{"", "a/b", "hoge", "archive", ".."} {
		write("base_url = \"https://example.test\"\nposts_dir = \"" + bad + "\"\n")
		if _, err := loadConfig(dir); err == nil {
			t.Errorf("posts_dir %q should be rejected", bad)
		}
	}
}

func TestVersion(t *testing.T) {
	if version() == "" {
		t.Error("version is empty")
	}
	// Directives and templates can show it.
	files := map[string]string{
		"site.toml":                     "title = \"s\"\nbase_url = \"https://example.test\"\n",
		"assets/css/style.css":          "a { color: red; }",
		"static/.keep":                  "",
		"templates/base.html":           `{{ template "main" . }}`,
		"templates/shortcodes/ver.html": `v={{ version }}`,
		"content/posts/a.md":            "+++\ndate = \"2020-01-01\"\n+++\n@ver\n",
		"content/posts/_index.md":       "",
		"templates/home.html":           `{{ define "main" }}{{ .Page.Content }}{{ end }}`,
		"templates/single.html":         `{{ define "main" }}{{ .Page.Content }}{{ end }}`,
		"templates/list.html":           `{{ define "main" }}{{ end }}`,
	}
	dir := writeSite(t, files)
	out := filepath.Join(dir, "public")
	if err := build(dir, out, true, newFetchMemo()); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(out, "posts/a/index.html")); !strings.Contains(got, "v="+version()) {
		t.Errorf("page = %q", got)
	}
}

func TestMenuConfig(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) {
		if err := os.WriteFile(filepath.Join(dir, "site.toml"), []byte("base_url = \"https://example.test\"\n"+body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("[[menu]]\nname = \"A\"\nurl = \"/a/\"\nicon = \"fa-solid fa-a\"\n\n[[menu]]\nname = \"B\"\nurl = \"/b/\"\n")
	c, err := loadConfig(dir)
	if err != nil || len(c.Menu) != 2 || c.Menu[0].Icon != "fa-solid fa-a" || c.Menu[1].Icon != "" {
		t.Errorf("menu = %+v, %v", c.Menu, err)
	}
	write("[[menu]]\nname = \"A\"\n")
	if _, err := loadConfig(dir); err == nil {
		t.Error("a menu entry without url should be rejected")
	}
	write("")
	if c, err := loadConfig(dir); err != nil || len(c.Menu) != 0 {
		t.Errorf("no menu: %+v, %v", c.Menu, err)
	}
}

// Hoge posts are recognized by their folder, and a month that has only hoge
// posts gets no archive page and no link in the table.
func TestHogeByFolder(t *testing.T) {
	post := func(date string) string { return "+++\ndate = \"" + date + "\"\n+++\n\ntext " + date + "\n" }
	files := map[string]string{
		"site.toml":            "title = \"s\"\nbase_url = \"https://example.test\"\n",
		"assets/css/style.css": "a { color: red; }",
		"static/.keep":         "",
		"templates/base.html":  `{{ template "main" . }}`,
		"content/posts/a.md":   post("2020-01-01"),
		"content/hoge/h1.md":   post("2020-02-01"),
		"content/hoge/h2.md":   post("2020-02-02"),
		"content/archives.md":  "---\ntitle: a\nlayout: archives\nurl: /archives\n---\n",
	}
	for name, body := range map[string]string{
		"home":     `latest={{ with .Page }}{{ .Base }}{{ end }}`,
		"single":   `{{ .Page.Content }}`,
		"list":     `{{ range .Pages }}{{ .Base }},{{ end }}`,
		"hoge":     `{{ range .Pages }}#{{ .HogeNum }}{{ end }}`,
		"archives": `{{ range .Years }}{{ range .Months }}{{ if .Has }}{{ .Key }};{{ end }}{{ end }}{{ end }}`,
	} {
		files["templates/"+name+".html"] = `{{ define "main" }}` + body + `{{ end }}`
	}
	dir := writeSite(t, files)
	out := filepath.Join(dir, "public")
	if err := build(dir, out, true, newFetchMemo()); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(out, "hoge/index.html")); got != "#2#1" {
		t.Errorf("hoge page = %q", got)
	}
	if got := read(t, filepath.Join(out, "index.html")); got != "latest=a" {
		t.Errorf("home = %q: a hoge post must not be a diary post", got)
	}
	if got := read(t, filepath.Join(out, "archives/index.html")); got != "202001;" {
		t.Errorf("archive table = %q", got)
	}
	if _, err := os.Stat(filepath.Join(out, "archive/202002/index.html")); err == nil {
		t.Error("a month with only hoge posts should have no archive page")
	}
}

func TestLangTimezone(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) {
		if err := os.WriteFile(filepath.Join(dir, "site.toml"), []byte("base_url = \"https://example.test\"\n"+body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("")
	if c, err := loadConfig(dir); err != nil || c.Lang != "en" || c.Loc.String() != "UTC" {
		t.Errorf("defaults: lang %q, zone %v, %v", c.Lang, c.Loc, err)
	}
	write("lang = \"ja\"\ntimezone = \"Asia/Tokyo\"\n")
	if c, err := loadConfig(dir); err != nil || c.Lang != "ja" || c.Loc.String() != "Asia/Tokyo" {
		t.Errorf("set: lang %q, zone %v, %v", c.Lang, c.Loc, err)
	}
	write("timezone = \"Mars/Olympus\"\n")
	if _, err := loadConfig(dir); err == nil {
		t.Error("an unknown time zone should be rejected")
	}
}

// A failed build must not leave an output that the next build refuses.
func TestBuildRecovers(t *testing.T) {
	dir := t.TempDir()
	if err := initSite(dir); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "content", "posts", "bad.md")
	if err := os.WriteFile(bad, []byte("@nosuch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "public")
	if err := build(dir, out, true, newFetchMemo()); err == nil {
		t.Fatal("an unknown directive should fail the build")
	}
	if err := os.Remove(bad); err != nil {
		t.Fatal(err)
	}
	if err := build(dir, out, true, newFetchMemo()); err != nil {
		t.Fatal(err)
	}
}

// A preview must not link to the published site.
func TestLocalLinks(t *testing.T) {
	dir := t.TempDir()
	if err := initSite(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "data", "ogp.json"), []byte(`{"https://go.dev/": {"title": "x"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "public")
	if _, err := buildSite(dir, out, false, true, newFetchMemo()); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"index.html", "posts/index.html", "posts/20260102/index.html", "index.json"} {
		if strings.Contains(read(t, filepath.Join(out, f)), "https://example.com/posts/") {
			t.Errorf("%s links to the published site", f)
		}
	}
}
