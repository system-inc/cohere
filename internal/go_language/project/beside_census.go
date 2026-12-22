package project

import (
	"path/filepath"
	"slices"
)

// BesideCensus is every file of one kind other than Go that go would see in the packages of a workspace's modules, as
// absolute paths in order, and which are ours. One in a directory with no Go file is in no package, so go never reads
// it and it is not counted.
type BesideCensus struct {
	Files    []string
	Ours     []string
	Excluded []Exclusion
}

// Holds reports whether the census counts file.
func (beside BesideCensus) Holds(file string) bool {
	_, isHeld := slices.BinarySearch(beside.Files, file)
	return isHeld
}

// inPackagesOf is beside without the files whose directory holds none of goFiles.
func (beside BesideCensus) inPackagesOf(goFiles []string) BesideCensus {
	if len(beside.Files) == 0 {
		return beside
	}
	packages := map[string]bool{}
	for _, file := range goFiles {
		packages[filepath.Dir(file)] = true
	}
	outside := func(file string) bool { return !packages[filepath.Dir(file)] }
	return BesideCensus{
		Files:    slices.DeleteFunc(beside.Files, outside),
		Ours:     slices.DeleteFunc(beside.Ours, outside),
		Excluded: slices.DeleteFunc(beside.Excluded, func(each Exclusion) bool { return outside(each.File) }),
	}
}
