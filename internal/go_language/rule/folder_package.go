package rule

import (
	"fmt"

	"golang.org/x/tools/go/analysis"
)

// FolderPackage keys, in the ResultOf of a pass of an external test package, a bool: whether this build compiles at
// least one file of the package the external tests are for, the package of their folder. cohere-go's checker sets it
// when its checker.Options.FolderPackage is this key, and leaves it off every other pass.
//
// A folder holding package x and its external test package x_test is one folder, so a rule that judges a folder
// reports it from x's pass, which holds x's files, and from x_test's only where this is false, the folder holding no
// file of x in this build. A pass that holds nothing under the key was run by a host that does not set it, and a rule
// reading it then judges the folder as though the bit were false, so it never loses a finding. The bit is part of
// what an external test package's findings rest on, so cohere-go's cache keys the package by it too.
//
// It is a key and never runs: no analyzer requires it, so it is in no graph. One that required it would fail on every
// package, naming it.
var FolderPackage = &analysis.Analyzer{
	Name: "folder_package",
	Doc:  "keys whether a build compiles a file of an external test package's folder package, and never runs",
	Run: func(pass *analysis.Pass) (any, error) {
		return nil, fmt.Errorf("an analyzer on %s requires %s, which is the key of a bit the checker hands an "+
			"external test package's passes, never an analyzer to run", pass.Pkg.Path(), pass.Analyzer.Name)
	},
}

// FolderHoldsPackage is the bit FolderPackage keys in pass's ResultOf, and whether pass holds it at all.
func FolderHoldsPackage(pass *analysis.Pass) (holds bool, known bool) {
	value, present := pass.ResultOf[FolderPackage]
	if !present {
		return false, false
	}
	holds, isBool := value.(bool)
	return holds, isBool
}
