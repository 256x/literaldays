package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFrontMatterAndOrder(t *testing.T) {
	var pages []*Page
	for base, src := range map[string]string{
		"a": "+++\t\ndate = \"2020-01-01T00:00:00Z\"\ntags = [\"hoge\"]\n+++\nx",
		"b": "+++\ndate = \"2020-01-02\"\nTags = [\"hoge\"]\n+++\ny",
		"c": "---\ntitle: c\ndate: 2020-01-03\n---\nz",
	} {
		p, publish, err := parsePage("of", base, src)
		if err != nil || !publish {
			t.Fatal(base, publish, err)
		}
		pages = append(pages, p)
	}
	sortPages(pages)
	numberHoge(pages)
	if pages[0].Base != "c" || pages[1].HogeNum != 2 || pages[2].HogeNum != 1 {
		t.Errorf("order/numbering: %+v %+v %+v", *pages[0], *pages[1], *pages[2])
	}
	if d := postsIn(pages, "of"); len(d) != 1 || d[0].Base != "c" {
		t.Error("hoge must be excluded from the posts")
	}
}

func TestDirectives(t *testing.T) {
	p := &Page{Raw: strings.Join([]string{
		"### 見出し", "",
		"@img 20200101_1", "",
		"@card https://x.test/?a=1 say \"hi\"  |  <b>", "",
		"@card https://x.test/ https://x.test/i.png T", "",
		"@spotify https://open.spotify.com/track/abc?si=1", "",
		"@youtube https://youtu.be/xyz", "",
		"```", "@img literal", "```", "mail@example.com",
	}, "\r\n")}
	var got []string
	out, err := renderMarkdown(p, func(s *Shortcode) (string, error) {
		got = append(got, strings.Join([]string{s.Name, s.Get("src"), s.Get("url"), s.Get("image"), s.Get("type"), s.Get("id"), s.Get("title")}, ";"))
		return "<i></i>", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"img;/img/20200101_1.webp;;;;;",
		"card;;https://x.test/?a=1;;;;say \"hi\"  |  <b>",
		"card;;https://x.test/;https://x.test/i.png;;;T",
		"spotify;;;;track;abc;",
		"youtube;;;;;xyz;",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
	if !strings.Contains(out, "@img literal") || !strings.Contains(out, `<h3 id="見出し">`) {
		t.Error(out)
	}
	hoge := &Page{Raw: "@someone hello", Tags: []string{"hoge"}}
	if out, err := renderMarkdown(hoge, nil); err != nil || !strings.Contains(out, "@someone") {
		t.Error(out, err)
	}
}

func TestBanner(t *testing.T) {
	plain := banner("v1.2.3", "http://localhost:1313/", 5, 343*time.Millisecond, false)
	for _, want := range []string{"literaldays  v1.2.3", "http://localhost:1313/", "5 pages in 343ms", "Ctrl+C"} {
		if !strings.Contains(plain, want) {
			t.Errorf("banner lacks %q:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, "\x1b") {
		t.Error("plain banner has escape codes")
	}
	if !strings.Contains(banner("v1", "u", 1, time.Second, true), "\x1b[") {
		t.Error("colored banner has no escape codes")
	}
}

func TestHTMLFile(t *testing.T) {
	for url, want := range map[string]string{
		"/":              "out/index.html",
		"/posts/a/":      "out/posts/a/index.html",
		"/x.html":        "out/x.html",
		"/posts/a":       "",
		"/index.xml":     "",
		"/css/style.css": "",
		"/a/index.html":  "",
		"/../../etc/":    "out/etc/index.html",
	} {
		if got := htmlFile("out", url); got != filepath.FromSlash(want) {
			t.Errorf("htmlFile(%q) = %q, want %q", url, got, want)
		}
	}
}
