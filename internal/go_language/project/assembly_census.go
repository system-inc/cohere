package project

import (
	"path/filepath"
	"slices"
)

// AssemblyCensus is every `.s` file go would see in the packages of a workspace's modules, as absolute paths in order,
// and which are ours. One in a directory with no Go file is in no package, so go never reads it and it is not counted.
type AssemblyCensus struct {
	Files    []string
	Ours     []string
	Excluded []Exclusion
}

// Holds reports whether the census counts file.
func (assembly AssemblyCensus) Holds(file string) bool {
	_, isHeld := slices.BinarySearch(assembly.Files, file)
	return isHeld
}

// inPackagesOf is assembly without the files whose directory holds none of goFiles.
func (assembly AssemblyCensus) inPackagesOf(goFiles []string) AssemblyCensus {
	if len(assembly.Files) == 0 {
		return assembly
	}
	packages := map[string]bool{}
	for _, file := range goFiles {
		packages[filepath.Dir(file)] = true
	}
	outside := func(file string) bool { return !packages[filepath.Dir(file)] }
	return AssemblyCensus{
		Files:    slices.DeleteFunc(assembly.Files, outside),
		Ours:     slices.DeleteFunc(assembly.Ours, outside),
		Excluded: slices.DeleteFunc(assembly.Excluded, func(each Exclusion) bool { return outside(each.File) }),
	}
}
