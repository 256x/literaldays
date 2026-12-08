// literaldays is the static site generator behind fumi.day.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const usage = `usage: literaldays <build|serve|fetch> [-C dir] [-o out] [-addr host:port]
  build  generate the site
  serve  preview locally, rebuilding on change
  fetch  fill data/ogp.json for webcard URLs that are not cached yet`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	cmd := os.Args[1]
	fl := flag.NewFlagSet(cmd, flag.ExitOnError)
	dir := fl.String("C", ".", "site directory")
	out := fl.String("o", "public", "output directory (relative to the site directory)")
	addr := fl.String("addr", "127.0.0.1:1313", "listen address for serve")
	fl.Parse(os.Args[2:])

	outDir := *out
	if !filepath.IsAbs(outDir) {
		outDir = filepath.Join(*dir, outDir)
	}

	var err error
	switch cmd {
	case "build":
		err = build(*dir, outDir, true)
	case "serve":
		err = serve(*dir, *addr)
	case "fetch":
		err = fetchAll(*dir)
	default:
		err = fmt.Errorf("unknown command %q\n%s", cmd, usage)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "literaldays:", err)
		os.Exit(1)
	}
}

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
		if err := build(dir, out, false); err != nil {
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
