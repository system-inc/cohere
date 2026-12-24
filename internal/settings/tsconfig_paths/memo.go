package tsconfig_paths

import (
	"sync"
)

// memo is every tsconfig this process has read, by absolute path. Every reader of a project's settings asks, several
// times a run, so a mapping is parsed once and then only its files are read back to confirm they still say the same
// (Mapping.stillReads).
var memo = struct {
	mutex  sync.Mutex
	byPath map[string]*Mapping
}{byPath: map[string]*Mapping{}}
