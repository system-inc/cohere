package build

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// NameMeaning is what go/build reads from a file's name alone, in words, by go/build's own rules: that
// it skips a name opening with `_` or `.`, the extension that decides how a file is built and whether it is Go at
// all, a test file's `_test.go`, and every tag goodOSArchFile reads from the name's last segments, an operating system,
// an architecture or both. Two names of one meaning are selected alike by every build, so a file read at one and judged
// at the other is judged as go reads it (#b5shc3f).
func NameMeaning(name string) string {
	if strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") {
		return "skipped"
	}
	meaning := []string{"extension " + filepath.Ext(name)}
	if strings.HasSuffix(name, "_test.go") {
		meaning = append(meaning, "test")
	}
	// goodOSArchFile names every tag it reads in tags before it matches any, so a context with no target still has
	// each named, whatever it would match.
	tags := map[string]bool{}
	(&Context{}).goodOSArchFile(name, tags)
	if len(tags) > 0 {
		meaning = append(meaning, "tags "+strings.Join(slices.Sorted(maps.Keys(tags)), " "))
	}
	return strings.Join(meaning, ", ")
}
