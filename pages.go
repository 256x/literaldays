package main

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// daily matches the file names of posts written for one particular day. The
// monthly compilations and other pages are not.
var daily = regexp.MustCompile(`^\d{8}($|_)`)

// sameDay returns one post per other year written on p's month and day.
// posts is newest first. Of several in a year, the first written wins.
func sameDay(p *Page, posts []*Page) []*Page {
	if !daily.MatchString(p.Base) {
		return nil
	}
	var out []*Page
	for _, q := range posts {
		if !daily.MatchString(q.Base) || q.Date.Year() == p.Date.Year() ||
			q.Date.Month() != p.Date.Month() || q.Date.Day() != p.Date.Day() {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Date.Year() == q.Date.Year() {
			if q.Base < out[n-1].Base {
				out[n-1] = q
			}
			continue
		}
		out = append(out, q)
	}
	return out
}

// singles writes one page per post, linked to its neighbours.
func (b *builder) singles() error {
	posts := b.posts()
	index := map[*Page]int{}
	for i, p := range posts {
		index[p] = i
	}
	var of []*Page
	for _, p := range b.pages {
		if p.Section != b.site.PostsDir {
			continue
		}
		of = append(of, p)
		v := View{Title: p.Title, Page: p}
		if i, ok := index[p]; ok {
			v.Same = sameDay(p, posts)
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
	}
	return b.html("/"+b.site.PostsDir+"/", "list", View{Title: capitalize(b.site.PostsDir), Pages: listOrder(of)})
}

// home shows the latest post.
func (b *builder) home() error {
	posts := b.posts()
	v := View{}
	if len(posts) > 0 {
		v.Page = posts[0]
		v.Same = sameDay(posts[0], posts)
	}
	if len(posts) > 1 {
		v.Prev = posts[1]
	}
	return b.html("/", "home", v)
}

// fixed writes the top level pages such as about and search.
func (b *builder) fixed() error {
	for _, p := range b.pages {
		if p.Section != "" {
			continue
		}
		layout := p.Layout
		if b.layouts[layout] == nil {
			layout = "single"
		}
		if err := b.html(p.URL, layout, View{Title: p.Title, Page: p}); err != nil {
			return err
		}
	}
	return nil
}

// archives writes a list per month (and per tag, if posts have tags) and the
// year/month table. It replaces the plain page that fixed wrote for the table.
func (b *builder) archives() error {
	terms := map[string][]*Page{}
	for _, p := range b.pages {
		for _, t := range slices.Concat(p.Tags, p.Series) {
			if t != "hoge" && t != "" {
				slug := strings.ReplaceAll(strings.ToLower(t), " ", "-")
				terms[slug] = append(terms[slug], p)
			}
		}
	}
	// Every post belongs to the archive of its month, tagged or not.
	for _, p := range b.posts() {
		if p.Date.IsZero() {
			continue
		}
		slug := p.Date.Format("200601")
		if !slices.Contains(terms[slug], p) {
			terms[slug] = append(terms[slug], p)
		}
	}
	// Month tags, oldest first, so that each can link to its neighbours.
	// The table links exactly the months that have a page.
	var monthly []string
	months := map[string]bool{}
	for slug := range terms {
		if _, err := time.Parse("200601", slug); err == nil {
			monthly = append(monthly, slug)
			months[slug] = true
		}
	}
	slices.Sort(monthly)

	for slug, pages := range terms {
		v := View{Title: capitalize(slug), Pages: listOrder(pages)}
		if i, ok := slices.BinarySearch(monthly, slug); ok {
			if i > 0 {
				v.Older = "/archive/" + monthly[i-1] + "/"
			}
			if i+1 < len(monthly) {
				v.Newer = "/archive/" + monthly[i+1] + "/"
			}
		}
		if err := b.html("/archive/"+slug+"/", "list", v); err != nil {
			return err
		}
	}

	for _, p := range b.pages {
		if p.Section == "" && p.Layout == "archives" && b.layouts["archives"] != nil {
			return b.html(p.URL, "archives", View{Title: p.Title, Page: p, Years: yearTable(months)})
		}
	}
	return nil
}

// yearTable lists every year that has posts, newest first. months holds the
// "200601" keys that have posts.
func yearTable(months map[string]bool) []Year {
	seen := map[string]bool{}
	for m := range months {
		seen[m[:4]] = true
	}
	years := slices.Sorted(maps.Keys(seen))
	slices.Reverse(years)
	var table []Year
	for _, y := range years {
		row := Year{Year: y}
		for i := 1; i <= 12; i++ {
			n := fmt.Sprintf("%02d", i)
			row.Months = append(row.Months, Month{Num: n, Key: y + n, Has: months[y+n]})
		}
		table = append(table, row)
	}
	return table
}

// hasHoge reports whether the site has hoge posts and a template to list them.
func (b *builder) hasHoge() bool {
	return len(b.hoges) > 0 && b.layouts["hoge"] != nil
}

func (b *builder) hogePages() error {
	if !b.hasHoge() {
		return nil
	}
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

// capitalize upper-cases the first letter, for page titles made from a name.
func capitalize(s string) string {
	first, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(first)) + s[size:]
}

// posts returns the posts without hoge, newest first.
func (b *builder) posts() []*Page { return postsIn(b.pages, b.site.PostsDir) }
