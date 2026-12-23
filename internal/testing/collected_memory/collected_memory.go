// Package collected_memory tells a test whether memory it holds weakly was let go, so a test of what a run releases
// reads the collector the same way everywhere.
package collected_memory

import "runtime"

// IsLetGo runs the collector until gone reports true, 20 times at most, and reports whether it did. gone reads the
// weak pointers a test made. One collection can spare what nothing holds: a released syntax tree outlived the first and
// went at the second in 1 of 13,197 graphs made side by side on a busy machine (#6z4x1aw). What something still holds
// outlives every one.
func IsLetGo(gone func() bool) bool {
	for range 20 {
		runtime.GC()
		if gone() {
			return true
		}
	}
	return false
}
