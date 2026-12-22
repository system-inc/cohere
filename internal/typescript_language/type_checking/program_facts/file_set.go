package program_facts

import "math/bits"

// FileSet is some of a program's files, a bit for each by its place in the program (LoadOrder.Place).
type FileSet []uint

// Add puts the file at place in set.
func (set FileSet) Add(place int) { set[place/bits.UintSize] |= 1 << (place % bits.UintSize) }

// Join puts every file of other, a set of the same program's, in set.
func (set FileSet) Join(other FileSet) {
	for word, files := range other {
		set[word] |= files
	}
}
