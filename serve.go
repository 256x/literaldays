package main

import (
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// latestMod returns the newest modification time among the site sources.
func latestMod(dir string) time.Time {
	var t time.Time
	for _, sub := range []string{"content", "templates", "assets", "data", "site.toml"} {
		filepath.WalkDir(filepath.Join(dir, sub), func(_ string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if i, err := d.Info(); err == nil && i.ModTime().After(t) {
				t = i.ModTime()
			}
			return nil
		})
	}
	return t
}

// useColor is true when stdout is a terminal that should get colors.
func useColor() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	i, err := os.Stdout.Stat()
	return err == nil && i.Mode()&os.ModeCharDevice != 0
}

// paint wraps s in an ANSI style when color is on.
func paint(color bool, code, s string) string {
	if !color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

// banner is what serve prints once it is ready.
func banner(version, url string, pages int, took time.Duration, color bool) string {
	return fmt.Sprintf("\n  %s  %s\n\n  %s  %s\n  %s  %d pages in %s\n  %s  content, templates, assets, data, site.toml\n\n  Ctrl+C to stop\n\n",
		paint(color, "1", "literaldays"), paint(color, "2", version),
		paint(color, "2", "Local"), paint(color, "36", url),
		paint(color, "2", "Built"), pages, took.Round(time.Millisecond),
		paint(color, "2", "Watch"))
}

func serve(dir, addr string) error {
	tmp, err := os.MkdirTemp("", "literaldays-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	out := filepath.Join(tmp, "public")

	// Shared across rebuilds so that uncached webcards are fetched only once.
	memo := newFetchMemo()
	var mu sync.RWMutex // write: rebuilding; read: serving the output
	var seen time.Time  // newest source time the last build attempt covered
	var buildErr error  // how that attempt ended
	var lastErr string
	color := useColor()
	stamp := func() string { return paint(color, "2", time.Now().Format("15:04:05")) }
	// rebuild builds when a source changed since the last attempt and tells the
	// terminal how it went. A failed build is not retried until a file changes
	// again, and the same error is printed only once.
	rebuild := func(first bool) error {
		m := latestMod(dir)
		mu.Lock()
		defer mu.Unlock()
		if !seen.IsZero() && !m.After(seen) {
			return buildErr
		}
		start := time.Now()
		n, err := buildSite(dir, out, false, memo)
		took := time.Since(start)
		seen, buildErr = m, err
		if err != nil {
			if msg := err.Error(); msg != lastErr && !first {
				fmt.Printf("%s  %s %s\n", stamp(), paint(color, "31;1", "error"), msg)
				lastErr = msg
			}
			return err
		}
		lastErr = ""
		if first {
			fmt.Print(banner(version(), "http://"+addr+"/", n, took, color))
		} else {
			fmt.Printf("%s  %s %d pages in %s\n", stamp(), paint(color, "32", "rebuilt"), n, took.Round(time.Millisecond))
		}
		return nil
	}
	if err := rebuild(true); err != nil {
		return err
	}
	// Watch the sources, so that a change is built and reported when it is
	// saved, not when the browser next asks.
	go func() {
		for range time.Tick(700 * time.Millisecond) {
			rebuild(false)
		}
	}()

	pages := http.FileServer(http.Dir(out))
	static := http.FileServer(http.Dir(filepath.Join(dir, "static")))
	return http.ListenAndServe(addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := rebuild(false); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		mu.RLock()
		defer mu.RUnlock()
		p := filepath.Join(dir, "static", filepath.FromSlash(filepath.Clean("/"+r.URL.Path)))
		if i, err := os.Stat(p); err == nil && !i.IsDir() {
			static.ServeHTTP(w, r)
			return
		}
		pages.ServeHTTP(w, r)
	}))
}
