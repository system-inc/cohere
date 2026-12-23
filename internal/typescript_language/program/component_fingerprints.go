package program

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// ComponentFingerprints says, for each file, what every type in it can depend on: a hash that moves whenever one of
// those types could. It is ShapeFingerprints before each file's own text is added, so a plain comment moves none.
//
// Files that import each other in a ring share one hash, so what is kept for a file is kept under its path too.
type ComponentFingerprints struct {
	// ByFile is by path, for every project file, and every module outside the project that its importers see the types
	// of. Each holds the file's own shape, the shape of every file it reaches, Outside's files, and the order the
	// program loaded all of those in.
	ByFile map[tspath.PathKey][sha256.Size]byte

	// Outside holds every file that isn't the project's and every project file that reaches beyond its imports, by
	// text, the files those reach through imports by what they show, and the order the program loaded them all in,
	// since the compiler merges a global's declarations by it.
	Outside [sha256.Size]byte
}

// Of is sourceFile's fingerprint, and Outside for a declaration file outside the project, which has none of its own.
func (fingerprints ComponentFingerprints) Of(sourceFile *ast.SourceFile) [sha256.Size]byte {
	if fingerprint, found := fingerprints.ByFile[sourceFile.PathKey()]; found {
		return fingerprint
	}
	return fingerprints.Outside
}

// ComponentFingerprints is the graph's own, over its Shapes, or over each file's text where the caller computed none,
// as Walk keys its rules. Made once and safe to ask from any worker. The callers only read it.
func (graph *Graph) ComponentFingerprints() ComponentFingerprints {
	if graph.Shapes != nil {
		graph.OwnShapeFingerprints()
		return graph.shapeComponents
	}
	graph.textComponentsOnce.Do(func() {
		parts := graph.typeGraph()
		graph.textComponents = parts.fingerprints(graph.Anchor, parts.contents)
	})
	return graph.textComponents
}

// componentFingerprint is what the walk hands rules as rule.Context.ComponentFingerprint.
func (graph *Graph) componentFingerprint(sourceFile *ast.SourceFile) [sha256.Size]byte {
	return graph.ComponentFingerprints().Of(sourceFile)
}
