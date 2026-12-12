package main

import (
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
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

// isTerminal is true when stdout is a terminal.
func isTerminal() bool {
	i, err := os.Stdout.Stat()
	return err == nil && i.Mode()&os.ModeCharDevice != 0
}

// useColor is true when stdout is a terminal that should get colors.
func useColor() bool { return os.Getenv("NO_COLOR") == "" && isTerminal() }

// working says that something is going on, so that a long first build does not
// look like a hang. On a terminal it counts the seconds on one line, which the
// returned function wipes; elsewhere the line is printed once.
func working(label string, terminal bool) (done func()) {
	if !terminal {
		fmt.Println(label)
		return func() {}
	}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		frames := []rune(`|/-\`)
		start := time.Now()
		tick := time.NewTicker(150 * time.Millisecond)
		defer tick.Stop()
		for i := 0; ; i++ {
			fmt.Printf("\r  %c %s %ds ", frames[i%len(frames)], label, int(time.Since(start).Seconds()))
			select {
			case <-stop:
				fmt.Printf("\r%*s\r", len(label)+16, "")
				return
			case <-tick.C:
			}
		}
	}()
	return func() { close(stop); <-stopped }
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
	return fmt.Sprintf("\n  %s  %s\n\n  %s  %s\n  %s  %d pages in %s\n  %s  content, templates, assets, data, site.toml\n\n  Ctrl+C to terminate\n\n",
		paint(color, "1", "Literal Day"), paint(color, "2", version),
		paint(color, "2", "Local"), paint(color, "36", url),
		paint(color, "2", "Built"), pages, took.Round(time.Millisecond),
		paint(color, "2", "Watch"))
}

// revPath answers with the revision of the build being served.
const revPath = "/_literalday/rev"

// reloader is added to the HTML pages that serve sends, never to the output of
// build: it reloads the page once the revision is no longer rev.
func reloader(rev string) string {
	return `<script>setInterval(async()=>{try{const r=await fetch("` + revPath + `",{cache:"no-store"});if(r.ok&&await r.text()!=="` + rev + `")location.reload()}catch{}},1000)</script>`
}

// htmlFile returns the page under out that answers urlPath, or "" if the path
// is not an HTML page: those are left to the file server, redirects included.
func htmlFile(out, urlPath string) string {
	p := path.Clean("/" + urlPath)
	if strings.HasSuffix(urlPath, "/") {
		p = path.Join(p, "index.html")
	}
	if path.Ext(p) != ".html" || strings.HasSuffix(urlPath, "/index.html") {
		return ""
	}
	return filepath.Join(out, filepath.FromSlash(p))
}

// writeHTML sends a page with the reload script, uncached.
func writeHTML(w http.ResponseWriter, status int, body []byte, rev string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(body)
	io.WriteString(w, reloader(rev))
}

func serve(dir, addr string) error {
	tmp, err := os.MkdirTemp("", "literalday-")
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
		done := func() {}
		if first {
			done = working("building the site...", isTerminal())
		}
		start := time.Now()
		n, err := buildSite(dir, out, false, true, memo)
		done()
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
		err := rebuild(false)
		mu.RLock()
		defer mu.RUnlock()
		rev := strconv.FormatInt(seen.UnixNano(), 10)
		switch {
		case r.URL.Path == revPath:
			io.WriteString(w, rev)
			return
		case err != nil:
			writeHTML(w, http.StatusInternalServerError, []byte("<pre>"+html.EscapeString(err.Error())+"</pre>"), rev)
			return
		}
		p := filepath.Join(dir, "static", filepath.FromSlash(filepath.Clean("/"+r.URL.Path)))
		if i, err := os.Stat(p); err == nil && !i.IsDir() {
			static.ServeHTTP(w, r)
			return
		}
		if f := htmlFile(out, r.URL.Path); f != "" {
			if body, err := os.ReadFile(f); err == nil {
				writeHTML(w, http.StatusOK, body, rev)
				return
			}
		}
		pages.ServeHTTP(w, r)
	}))
}
