package program

import (
	"fmt"
	"maps"
	"testing"
)

// boundShapesTree is a project of enough files that binding them and reading their shapes take a while beside each
// other, each holding functions, whose flags the binder writes.
func boundShapesTree(test *testing.T) *shapeTree {
	test.Helper()
	files := map[string]string{}
	for index := range 64 {
		files[fmt.Sprintf("module%d.ts", index)] = fmt.Sprintf(`/** Held. */
export function outer%[1]d(this: { value: number }): number {
    function inner(): number {
        return %[1]d;
    }
    return this.value + inner();
}
export class Made%[1]d {
    value = %[1]d;
    read(): number {
        return this.value;
    }
}
`, index)
	}
	return newShapeTree(test, files)
}

// A file is bound before its shape is read, since the checkers a run is making at that moment bind it too, and binding
// writes what the shape reads. A file whose shape is carried forward is not, so a run after an edit binds nothing for
// its shapes it would not have.
func TestAFileIsBoundBeforeItsShapeIsRead(test *testing.T) {
	test.Parallel()
	tree := boundShapesTree(test)
	first := tree.graph()
	for _, sourceFile := range first.ProjectFiles() {
		if sourceFile.IsBound() {
			test.Fatalf("%s is bound before anything asked, so this proves nothing", sourceFile.FileName())
		}
	}
	shapes, computed := first.FileShapes(nil)
	if computed != len(first.ProjectFiles()) || computed == 0 {
		test.Fatalf("computed %d shapes of %d files, want all of them", computed, len(first.ProjectFiles()))
	}
	for _, sourceFile := range first.ProjectFiles() {
		if !sourceFile.IsBound() {
			test.Errorf("%s had its shape read before it was bound, which races the checkers", sourceFile.FileName())
		}
	}

	second := tree.graph()
	if _, again := second.FileShapes(shapes); again != 0 {
		test.Fatalf("computed %d shapes again over unchanged files, want none", again)
	}
	for _, sourceFile := range second.ProjectFiles() {
		if sourceFile.IsBound() {
			test.Errorf("%s was bound though its shape was carried forward", sourceFile.FileName())
		}
	}
}

// Shapes read while the program is being bound are the shapes read alone. Under -race this fails on any read the
// binding isn't ordered before, however the two happen to interleave.
func TestShapesReadBesideTheBindingAreTheSame(test *testing.T) {
	test.Parallel()
	tree := boundShapesTree(test)
	alone, _ := tree.graph().FileShapes(nil)

	graph := tree.graph()
	bound := make(chan struct{})
	go func() {
		defer close(bound)
		graph.Program.BindSourceFiles()
	}()
	beside, _ := graph.FileShapes(nil)
	<-bound
	if len(alone) == 0 || !maps.Equal(alone, beside) {
		test.Errorf("the shapes read beside the binding differ from the %d read alone", len(alone))
	}
}
