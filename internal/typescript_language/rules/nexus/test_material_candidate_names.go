package nexus

import (
	"maps"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// testMaterialPathBoundaries are the bytes that can end a path segment written in a literal.
var testMaterialPathBoundaries = [256]bool{'/': true, '\'': true, '"': true, '`': true}

// testMaterialNamesSearchedAlone is how many names are searched for one by one rather than in one pass over the
// segments. A search for one name skips ahead at the speed of a byte search, and the pass reads every byte once
// whatever the names: on a project's 53 MB of TypeScript one name searched alone took 9 ms and the pass 34 ms, and six
// names 112 ms against the pass's 34 ms.
const testMaterialNamesSearchedAlone = 3

// testMaterialHoldsSegment reports whether text holds name as a whole path segment.
func testMaterialHoldsSegment(text string, name string) bool {
	for offset := 0; ; {
		found := strings.Index(text[offset:], name)
		if found < 0 {
			return false
		}
		start := offset + found
		end := start + len(name)
		if start > 0 && testMaterialPathBoundaries[text[start-1]] && end < len(text) &&
			testMaterialPathBoundaries[text[end]] {
			return true
		}
		offset = start + 1
	}
}

// testMaterialCandidateNames are the candidate folders' names, each once, with the shortest and longest, so a product
// file is read for all of them in one pass rather than once per folder.
type testMaterialCandidateNames struct {
	names    map[string]bool
	list     []string
	shortest int
	longest  int
}

// testMaterialCandidateNamesOf indexes the candidates' names.
func testMaterialCandidateNamesOf(candidates map[string]bool) testMaterialCandidateNames {
	index := testMaterialCandidateNames{names: map[string]bool{}}
	for candidate := range candidates {
		name := tspath.GetBaseFileName(candidate)
		index.names[name] = true
		if index.shortest == 0 || len(name) < index.shortest {
			index.shortest = len(name)
		}
		index.longest = max(index.longest, len(name))
	}
	index.list = slices.Sorted(maps.Keys(index.names))
	return index
}

// mayName reports whether a product file could name a path into a candidate folder: it sits inside one, or its text
// holds one's name as a whole path segment, between two of a quote, a backquote and a slash, since a path from
// outside a folder passes through its name and a literal ends at its quotes. `light` in `lightness` or in a comment
// names nothing. A few names are searched for one by one, and more are read for in one pass over the text's segments
// (testMaterialNamesSearchedAlone): reading the text once per name was most of the rule's cost on a large project, and
// walking every product file's every literal would cost more.
func (index testMaterialCandidateNames) mayName(sourceFile *ast.SourceFile, candidates map[string]bool) bool {
	fileName := sourceFile.FileName().AsString()
	for directory := tspath.GetDirectoryPath(fileName); ; {
		if candidates[directory] {
			return true
		}
		parent := tspath.GetDirectoryPath(directory)
		if parent == directory {
			break
		}
		directory = parent
	}
	return index.holdsAny(sourceFile.Text())
}

// holdsAny reports whether text holds one of the names as a whole path segment.
func (index testMaterialCandidateNames) holdsAny(text string) bool {
	if len(index.list) <= testMaterialNamesSearchedAlone {
		for _, name := range index.list {
			if testMaterialHoldsSegment(text, name) {
				return true
			}
		}
		return false
	}
	previous := -1
	for position := 0; position < len(text); position++ {
		if !testMaterialPathBoundaries[text[position]] {
			continue
		}
		if length := position - previous - 1; previous >= 0 && length >= index.shortest && length <= index.longest &&
			index.names[text[previous+1:position]] {
			return true
		}
		previous = position
	}
	return false
}
