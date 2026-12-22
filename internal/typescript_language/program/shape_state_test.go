package program

import (
	"path/filepath"
	"testing"
)

// shapeState is one build's shapes and both fingerprints, keyed by base name.
type shapeState struct {
	shapes   map[string]FileShape
	computed int
	byShape,
	byContent map[string]string
}

// syntax is the shape of the file whose base name is name.
func (state shapeState) syntax(test *testing.T, name string) string {
	test.Helper()
	for fileName, shape := range state.shapes {
		if filepath.Base(fileName) == name {
			return shape.Syntax
		}
	}
	test.Fatalf("no shape for %s", name)
	return ""
}
