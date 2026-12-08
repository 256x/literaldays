package main

import (
	"cmp"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// isOwnHost reports whether host serves this site.
func isOwnHost(baseURL, host string) bool {
	own := strings.TrimPrefix(hostOf(baseURL), "www.")
	return host == own || host == "www."+own
}

// Card is the data behind @card.
type Card struct {
	URL, Title, Description, Image string
	Host, ShowURL                  string
}

var (
	imgRe     = regexp.MustCompile(`(?m)^@img[ \t]+([^\s.]+)[ \t\r]*$`)
	headingRe = regexp.MustCompile(`(?m)^###[ \t]+.+$`)
)

func (b *builder) webcard(s *Shortcode) Card {
	c := Card{URL: s.Get("url"), Title: s.Get("title"), Image: s.Get("image")}
	u, err := url.Parse(c.URL)
	if err != nil {
		return c
	}
	c.Host = u.Host
	c.ShowURL = u.Host + strings.TrimSuffix(u.Path, "/")

	switch {
	case isOwnHost(b.site.BaseURL, u.Host):
		b.fillFromPage(&c, u.Path)
	case u.Host != "":
		o := b.ogp.lookup(c.URL)
		c.Image = cmp.Or(c.Image, o.Image)
		c.Description = o.Description
		c.Title = cmp.Or(c.Title, o.Title)
	}
	c.Title = cmp.Or(c.Title, c.Host)
	return c
}

// fillFromPage describes a link to one of our own posts with its first heading
// and image, without any network access.
func (b *builder) fillFromPage(c *Card, urlPath string) {
	p := b.byURL[strings.ToLower(strings.TrimSuffix(urlPath, "/"))+"/"]
	if p == nil {
		return
	}
	if m := imgRe.FindStringSubmatch(p.Raw); c.Image == "" && m != nil {
		if _, err := os.Stat(filepath.Join(b.dir, "static", "img", m[1]+".webp")); err == nil {
			c.Image = "/img/" + m[1] + ".webp"
		}
	}
	if h := headingRe.FindString(p.Raw); h != "" {
		h = strings.TrimSpace(tagRe.ReplaceAllString(strings.TrimLeft(h, "# \t"), ""))
		c.Title = fmt.Sprintf("%s | %s %s", h, p.Title, p.Date.Format("January 2006"))
	}
}

// Amazon is the data behind @amazon.
type Amazon struct{ URL, Image, Title, Sub string }

var (
	amzNoiseRe = regexp.MustCompile(`(?i)^(amazon(\.co\.jp)?|本|.*通販.*)$`)
	amzBarRe   = regexp.MustCompile(`\s*\|\s*`)
	amzImageRe = regexp.MustCompile(`^(https://m\.media-amazon\.com/images/I/[^./]+)\..*?\.(jpg|png)(\?.*)?$`)
)

func amzcard(s *Shortcode) Amazon {
	a := Amazon{URL: s.Get("url"), Title: s.Get("title")}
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
		if len(parts) > 1 {
			a.Sub = parts[1]
		}
	}
	return a
}
