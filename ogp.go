package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type OGP struct {
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Image       string `json:"image,omitempty"`
}

type ogpCache struct {
	dir     string
	mu      sync.Mutex
	entries map[string]OGP
	client  *http.Client
}

func loadOGP(dir string) (*ogpCache, error) {
	c := &ogpCache{dir: dir, entries: map[string]OGP{}, client: &http.Client{Timeout: 15 * time.Second}}
	b, err := os.ReadFile(filepath.Join(dir, "data", "ogp.json"))
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	return c, json.Unmarshal(b, &c.entries)
}

func (c *ogpCache) save() error {
	b, err := json.MarshalIndent(c.entries, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(c.dir, "data"), 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.dir, "data", "ogp.json"), append(b, '\n'), 0o644)
}

// lookup uses the cache and fetches unknown URLs without storing them on disk.
func (c *ogpCache) lookup(u string) OGP {
	c.mu.Lock()
	o, ok := c.entries[u]
	c.mu.Unlock()
	if ok {
		return o
	}
	o, err := c.fetch(u)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: webcard %s: %v\n", u, err)
	}
	if strings.HasPrefix(o.Image, "http://") {
		o.Image = "" // mixed content
	}
	c.mu.Lock()
	c.entries[u] = o
	c.mu.Unlock()
	return o
}

type statusError struct {
	code   int
	status string
}

func (e statusError) Error() string { return "status " + e.status }

// transient reports errors worth retrying on a later fetch.
func transient(err error) bool {
	var s statusError
	if errors.As(err, &s) {
		return s.code == http.StatusTooManyRequests || s.code >= 500
	}
	return err != nil
}

func (c *ogpCache) get(u string, limit int64) ([]byte, string, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "literaldays")
	res, err := c.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, "", statusError{res.StatusCode, res.Status}
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit))
	return b, res.Header.Get("Content-Type"), err
}

var (
	metaRe    = regexp.MustCompile(`(?i)<meta\s[^>]*>`)
	keyRe     = regexp.MustCompile(`(?i)(?:property|name)\s*=\s*["']([^"']+)["']`)
	contentRe = regexp.MustCompile(`(?i)content\s*=\s*(?:"([^"]*)"|'([^']*)')`)
)

func parseOGP(pageURL, body string) OGP {
	meta := map[string]string{}
	for _, tag := range metaRe.FindAllString(body, -1) {
		k, v := keyRe.FindStringSubmatch(tag), contentRe.FindStringSubmatch(tag)
		if k == nil || v == nil {
			continue
		}
		key := strings.ToLower(k[1])
		if _, ok := meta[key]; !ok && utf8.ValidString(v[1]+v[2]) {
			meta[key] = v[1] + v[2]
		}
	}
	first := func(keys ...string) string {
		for _, k := range keys {
			if meta[k] != "" {
				return meta[k]
			}
		}
		return ""
	}
	o := OGP{
		Title:       html.UnescapeString(first("og:title")),
		Description: strings.TrimSpace(tagRe.ReplaceAllString(html.UnescapeString(first("og:description", "description")), "")),
	}
	if img := html.UnescapeString(first("og:image", "twitter:image")); img != "" {
		base, err1 := url.Parse(pageURL)
		ref, err2 := url.Parse(img)
		if err1 == nil && err2 == nil {
			o.Image = base.ResolveReference(ref).String()
		}
	}
	return o
}

func (c *ogpCache) fetch(u string) (OGP, error) {
	b, _, err := c.get(u, 4<<20)
	if err != nil {
		return OGP{}, err
	}
	return parseOGP(u, string(b)), nil
}

// localize stores an http image under static/ogp so https pages can show it.
func (c *ogpCache) localize(img string) (string, error) {
	b, ctype, err := c.get(img, 8<<20)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(ctype, "image/") {
		return "", fmt.Errorf("not an image: %s", ctype)
	}
	u, err := url.Parse(img)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(path.Ext(u.Path))
	if ext == "" {
		ext = "." + strings.TrimPrefix(strings.Split(ctype, ";")[0], "image/")
	}
	name := fmt.Sprintf("%x%s", sha256.Sum256(b), ext)[:16] + ext
	if err := os.MkdirAll(filepath.Join(c.dir, "static", "ogp"), 0o755); err != nil {
		return "", err
	}
	return "/ogp/" + name, os.WriteFile(filepath.Join(c.dir, "static", "ogp", name), b, 0o644)
}

// fetchAll adds every uncached external webcard URL to data/ogp.json.
func fetchAll(dir string) error {
	pages, err := loadPages(dir)
	if err != nil {
		return err
	}
	c, err := loadOGP(dir)
	if err != nil {
		return err
	}
	todo := map[string]bool{}
	for _, p := range pages {
		for _, m := range scRe.FindAllStringSubmatch(p.Raw, -1) {
			if m[1] != "webcard" {
				continue
			}
			u := parseShortcode(m[1], m[2], p).Get("url")
			if _, ok := c.entries[u]; !ok && u != "" && hostOf(u) != "" && !isOwnHost(hostOf(u)) {
				todo[u] = true
			}
		}
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for u := range todo {
		wg.Add(1)
		sem <- struct{}{}
		go func(u string) {
			defer func() { <-sem; wg.Done() }()
			o, err := c.fetch(u)
			if err != nil {
				fmt.Printf("failed %s: %v\n", u, err)
			}
			if transient(err) {
				return
			}
			if strings.HasPrefix(o.Image, "http://") {
				local, err := c.localize(o.Image)
				if err != nil {
					fmt.Printf("failed image %s: %v\n", o.Image, err)
				}
				o.Image = local
			}
			c.mu.Lock()
			c.entries[u] = o
			c.mu.Unlock()
		}(u)
	}
	wg.Wait()
	fmt.Printf("fetched %d, cached %d\n", len(todo), len(c.entries))
	return c.save()
}
