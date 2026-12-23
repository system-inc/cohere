package adamic

import "strings"

// packageClosure is an installed package and every package it depends on (packageReach.dependencyClosure), and whether
// each package.json on the way was read.
type packageClosure struct {
	reachable map[string]bool
	readable  bool
}

// holds is whether the package named name is in the closure, a `@types/` package under the name it types too. A
// closure that couldn't be read may hold any, so it fails closed.
func (closure packageClosure) holds(name string) bool {
	return !closure.readable || closure.reachable[name] || closure.reachable[strings.TrimPrefix(name, "@types/")]
}
