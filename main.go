// literaldays is a small static site generator for a diary or any dated posts.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

const usage = `usage: literaldays <init|build|serve|fetch|version> [-C dir] [-o out] [-addr host:port]
  init   create a new site in the given directory: init [dir]
  build  generate the site
  serve  preview locally, rebuilding on change
  fetch  fill data/ogp.json for webcard URLs that are not cached yet
  version  print the version`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	cmd := os.Args[1]
	if cmd == "-v" || cmd == "--version" {
		cmd = "version"
	}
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
	case "version":
		fmt.Println("literaldays", version())
	case "init":
		// The directory may be given as an argument: literaldays init mysite
		target := *dir
		if fl.NArg() > 0 {
			target = fl.Arg(0)
		}
		err = initSite(target)
	case "build":
		err = build(*dir, outDir, true, newFetchMemo())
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
