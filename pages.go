package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// singles writes one page per diary post, linked to its neighbours.
func (b *builder) singles() error {
	posts := diary(b.pages)
	index := map[*Page]int{}
	for i, p := range posts {
		index[p] = i
	}
	var of []*Page
	for _, p := range b.pages {
		if p.Section != "of" {
			continue
		}
		of = append(of, p)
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
	}
	return b.html("/of/", "list", View{Title: "Of", Pages: listOrder(of)})
}

// home shows the latest diary post.
func (b *builder) home() error {
	posts := diary(b.pages)
	v := View{}
	if len(posts) > 0 {
		v.Page = posts[0]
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

// archives writes a list per tag and the year/month table. It replaces the
// plain page that fixed wrote for the table.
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
		first, size := utf8.DecodeRuneInString(slug)
		title := string(unicode.ToUpper(first)) + slug[size:]
		if err := b.html("/archive/"+slug+"/", "list", View{Title: title, Pages: listOrder(pages)}); err != nil {
			return err
		}
	}

	for _, p := range b.pages {
		if p.Section == "" && p.Layout == "archives" {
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
