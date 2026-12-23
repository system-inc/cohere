package program

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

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
