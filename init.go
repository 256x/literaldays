package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed all:starter
var starter embed.FS

// initSite writes a minimal working site into dir. It never overwrites: if any
// file of the starter already exists, nothing is written.
func initSite(dir string) error {
	root, err := fs.Sub(starter, "starter")
	if err != nil {
		return err
	}
	var files []string
	err = fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, p)
		}
		return err
	})
	if err != nil {
		return err
	}
	for _, f := range files {
		if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(f))); err == nil {
			return fmt.Errorf("%s already exists; init writes only into a site that has none of its files", filepath.Join(dir, filepath.FromSlash(f)))
		}
	}
	for _, f := range files {
		data, err := fs.ReadFile(root, f)
		if err != nil {
			return err
		}
		to := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(to, data, 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("created a site in %s (%d files)\n", dir, len(files))
	if dir == "." {
		fmt.Println("next: edit site.toml, then run: literaldays serve")
	} else {
		fmt.Printf("next: cd %s, edit site.toml, then run: literaldays serve\n", dir)
	}
	return nil
}
