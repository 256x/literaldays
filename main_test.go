package main

import (
	"strings"
	"testing"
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
	if d := diary(pages); len(d) != 1 || d[0].Base != "c" {
		t.Error("hoge must be excluded from the diary")
	}
}

func TestShortcodes(t *testing.T) {
	p := &Page{Raw: "### ■ 見出し\n\n{{<daysimage 20200101_1>}}\n\n{{< card url=\"https://x.test/?a=1\"\n  title=\"say \\\"hi\\\"\" >}}\n\n{{</* raw 1 */>}}\n"}
	out, err := renderMarkdown(p, func(s *Shortcode) (string, error) {
		return "<i>" + s.Name + "|" + s.Get(0) + s.Get("url") + "|" + s.Get("title") + "</i>", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<h3 id="見出し">`,
		"<i>daysimage|20200101_1|</i>",
		`<i>card|https://x.test/?a=1|say "hi"</i>`,
		"{{&lt; raw 1 &gt;}}",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
}
