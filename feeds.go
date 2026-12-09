package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"slices"
	"strings"
	"time"
)

func xmlText(s string) string {
	var buf bytes.Buffer
	xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

// section returns the pages of one section, newest first.
func (b *builder) section(name string) []*Page {
	var out []*Page
	for _, p := range b.pages {
		if p.Section == name {
			out = append(out, p)
		}
	}
	return out
}

func (b *builder) feeds() error {
	for _, step := range []func() error{b.rss, b.searchIndex, b.sitemap} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) rss() error {
	var rss strings.Builder
	base := b.site.BaseURL
	fmt.Fprintf(&rss, `<?xml version="1.0" encoding="utf-8"?>
<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom">
  <channel>
    <title>%[1]s</title>
    <link>%[2]s/</link>
    <description>Recent content on %[1]s</description>
    <generator>literaldays</generator>
    <language>%[4]s</language>
    <lastBuildDate>%[3]s</lastBuildDate>
    <atom:link href="%[2]s/index.xml" rel="self" type="application/rss+xml" />
`, xmlText(b.site.Title), base, time.Now().In(b.site.Loc).Format(time.RFC1123Z), xmlText(b.site.Lang))

	posts := b.section(b.site.PostsDir)
	for _, p := range posts[:min(b.site.RSSLimit, len(posts))] {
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
	return b.write("index.xml", []byte(rss.String()))
}

// searchIndex is the data the search page filters in the browser.
func (b *builder) searchIndex() error {
	type entry struct {
		Title     string `json:"title"`
		Subtitle  string `json:"subtitle"`
		Contents  string `json:"contents"`
		Permalink string `json:"permalink"`
		Date      string `json:"date"`
		Slug      string `json:"slug"`
	}
	var index []entry
	for _, p := range b.section(b.site.PostsDir) {
		index = append(index, entry{p.Title, p.Subtitle, html.UnescapeString(p.Plain), b.site.BaseURL + p.URL, p.Date.Format("20060102"), p.Base})
	}
	j, err := json.Marshal(index)
	if err != nil {
		return err
	}
	return b.write("index.json", j)
}

func (b *builder) sitemap() error {
	base := b.site.BaseURL
	var sm strings.Builder
	sm.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	fmt.Fprintf(&sm, "<url><loc>%s/</loc></url>\n", base)
	if b.hasHoge() {
		fmt.Fprintf(&sm, "<url><loc>%s/hoge/</loc></url>\n", base)
	}
	// Top level pages first, then posts, each newest first.
	urls := slices.Concat(b.section(""), b.section(b.site.PostsDir))
	for _, p := range urls {
		mod := ""
		if !p.Date.IsZero() {
			mod = "<lastmod>" + p.Date.Format(time.RFC3339) + "</lastmod>"
		}
		fmt.Fprintf(&sm, "<url><loc>%s</loc>%s</url>\n", xmlText(base+p.URL), mod)
	}
	sm.WriteString("</urlset>\n")
	return b.write("sitemap.xml", []byte(sm.String()))
}
