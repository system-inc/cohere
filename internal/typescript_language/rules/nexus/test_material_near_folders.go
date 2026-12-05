package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// testMaterialNearFolders are the folders a product file is near a candidate from: a candidate's parent, where its
// neighbours sit, and every folder above the parent.
type testMaterialNearFolders struct {
	parents map[string]bool
	above   map[string]bool
}

// testMaterialNearCandidates indexes the folders near the candidates.
func testMaterialNearCandidates(candidates map[string]bool) testMaterialNearFolders {
	near := testMaterialNearFolders{parents: map[string]bool{}, above: map[string]bool{}}
	for candidate := range candidates {
		parent := tspath.GetDirectoryPath(candidate)
		near.parents[parent] = true
		for directory := parent; ; {
			next := tspath.GetDirectoryPath(directory)
			if next == directory || near.above[next] {
				break
			}
			near.above[next] = true
			directory = next
		}
	}
	return near
}

// holds reports whether a file sits in a candidate's parent's tree, or in a folder above a candidate's parent.
func (near testMaterialNearFolders) holds(sourceFile *ast.SourceFile) bool {
	directory := tspath.GetDirectoryPath(sourceFile.FileName().AsString())
	if near.above[directory] {
		return true
	}
	for ; ; directory = tspath.GetDirectoryPath(directory) {
		if near.parents[directory] {
			return true
		}
		if tspath.GetDirectoryPath(directory) == directory {
			return false
		}
	}
}
