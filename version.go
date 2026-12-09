package main

import (
	"runtime/debug"
	"strings"
)

const modulePath = "github.com/256x/literaldays"

// version is the release this binary was built from, such as "v0.3.1". It is
// "dev" for a build from a working copy, where Go records no release.
//
// A binary made by go install has the module as its main module. One made by
// go tool is a dependency of the site's module, so look there as well.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	v := info.Main.Version
	if info.Main.Path != modulePath {
		v = ""
		for _, d := range info.Deps {
			if d.Path == modulePath {
				if d.Replace != nil {
					break // a local replace is a working copy
				}
				v = d.Version
				break
			}
		}
	}
	if v == "" || v == "(devel)" || strings.Contains(v, "+dirty") {
		return "dev"
	}
	return v
}
