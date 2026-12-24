package program

import (
	"crypto/sha256"
	"maps"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// Fixes nobody has applied, and what a run knows of them.
//
// A run says whether `--fix` would make each fix, so it type-checks the project with every fix in, before any is
// written. A project that leaves a few for later paid for that second program on every run, more than all the rest of a
// run with one file edited (#ska25tj). A run that finds no error in any file of that program keeps the FixesKey of the
// fixes, and a later one that has the same key takes the answer.
//
// The answer rests on two things: the texts the fixes make, and every type the files that can see them depend on. No
// other file can have an error the fixes brought. FixesKey holds both, each file by the fingerprint its own diagnostics
// are kept under (TypesSection), so an edit that reaches none of them leaves it as it was.
//
// It is made from the program before the fixes, the one program a run that asks has. What it can't say is a fix that
// changes who imports whom, or a package saved between the two builds, so a run keeps a key only when the program it
// checked differs from this one by the fixed texts alone (DiffersByTextsAlone).

// fixesCheckedKept is how many keys the types section holds, newest first. Runs over parts of a project take turns, and
// each has fixes of its own.
const fixesCheckedKept = 8

// FixesKey is the key of what a type check finds with texts, by file name, in place of the project files' own, and
// false for a graph with no shapes, which has no fingerprints to make it of.
func (graph *Graph) FixesKey(texts map[string]string) ([sha256.Size]byte, bool) {
	if graph.Shapes == nil {
		return [sha256.Size]byte{}, false
	}
	parts, fingerprints := graph.typeGraph(), graph.ComponentFingerprints()
	fixed := map[tspath.PathKey]bool{}
	var lines []string
	for _, sourceFile := range graph.ProjectFiles() {
		text, isGiven := texts[sourceFile.FileName().AsString()]
		if !isGiven || text == sourceFile.Text() {
			continue
		}
		fixed[sourceFile.PathKey()] = true
		sum := sha256.Sum256([]byte(text))
		lines = append(lines, "fixed\x00"+graph.Anchor.Stable(string(sourceFile.PathKey()))+"\x00"+string(sum[:]))
	}
	for _, path := range parts.seeing(fixed) {
		component, own := fingerprints.ByFile[path], parts.contents[path]
		lines = append(lines,
			"seeing\x00"+graph.Anchor.Stable(string(path))+"\x00"+string(component[:])+string(own[:]))
	}
	slices.Sort(lines)
	return sha256.Sum256([]byte(strings.Join(lines, "\n"))), true
}

// DiffersByTextsAlone is whether fixed is this program but for the texts of project files: the same files loaded in the
// same order, those outside the project with the same text, each import and augmentation leading where it did, and the
// same files seen by all. Only then do this program's fingerprints say all that fixed's types can depend on.
func (graph *Graph) DiffersByTextsAlone(fixed *Graph) bool {
	samePath := func(own *ast.SourceFile, other *ast.SourceFile) bool { return own.PathKey() == other.PathKey() }
	if !slices.EqualFunc(graph.Program.GetSourceFiles(), fixed.Program.GetSourceFiles(), samePath) {
		return false
	}
	// The compiler keeps a file's resolutions in a map, so its edges come in any order.
	sameFiles := func(own []tspath.PathKey, other []tspath.PathKey) bool {
		return slices.Equal(slices.Sorted(slices.Values(own)), slices.Sorted(slices.Values(other)))
	}
	own, other := graph.typeGraph(), fixed.typeGraph()
	isProject := map[tspath.PathKey]bool{}
	for _, sourceFile := range graph.ProjectFiles() {
		isProject[sourceFile.PathKey()] = true
	}
	for path, contents := range own.contents {
		if !isProject[path] && other.contents[path] != contents {
			return false
		}
	}
	return maps.Equal(own.resolutions, other.resolutions) && maps.Equal(own.shared, other.shared) &&
		maps.EqualFunc(own.edges, other.edges, sameFiles)
}
