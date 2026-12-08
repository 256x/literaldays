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

func serve(dir, addr string) error {
	tmp, err := os.MkdirTemp("", "literaldays-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	out := filepath.Join(tmp, "public")

	// Shared across rebuilds so that uncached webcards are fetched only once.
	memo := newFetchMemo()
	var mu sync.Mutex
	var built time.Time
	rebuild := func() error {
		mu.Lock()
		defer mu.Unlock()
		m := latestMod(dir)
		if !built.IsZero() && !m.After(built) {
			return nil
		}
		start := time.Now()
		if err := build(dir, out, false, memo); err != nil {
			return err
		}
		built = m
		fmt.Printf("built in %s\n", time.Since(start).Round(time.Millisecond))
		return nil
	}
	if err := rebuild(); err != nil {
		return err
	}

	pages := http.FileServer(http.Dir(out))
	static := http.FileServer(http.Dir(filepath.Join(dir, "static")))
	fmt.Printf("http://%s/\n", addr)
	return http.ListenAndServe(addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := rebuild(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		p := filepath.Join(dir, "static", filepath.FromSlash(filepath.Clean("/"+r.URL.Path)))
		if i, err := os.Stat(p); err == nil && !i.IsDir() {
			static.ServeHTTP(w, r)
			return
		}
		pages.ServeHTTP(w, r)
	}))
}
