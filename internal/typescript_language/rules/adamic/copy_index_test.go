package adamic

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// fakeKeptParts is what a run kept of each file, by its name, and of the outside, with nothing more to keep.
type fakeKeptParts struct {
	rule.KeptParts
	parts   map[string][]byte
	outside []byte
}

func (kept *fakeKeptParts) Moved() []*ast.SourceFile { return nil }

func (kept *fakeKeptParts) Part(sourceFile *ast.SourceFile) ([]byte, bool) {
	part, isKept := kept.parts[sourceFile.FileName().AsString()]
	return part, isKept
}

func (kept *fakeKeptParts) Outside() ([]byte, bool) { return kept.outside, true }

// TestADamagedPartIsReadAgain cuts one kept part's bytes short, and the index reads that file and no other.
func TestADamagedPartIsReadAgain(test *testing.T) {
	test.Parallel()
	graph := indexGraph(test, keptCopyFiles(keptAccessor), indexBuild{checkers: 1})
	walkProbe(test, graph, func(ruleContext rule.Context) {
		reading := newFlowReading(ruleContext.TypeChecker, ruleContext.Program)
		kept := &fakeKeptParts{parts: map[string][]byte{}, outside: (&copyPart{}).encode()}
		for _, sourceFile := range graph.ProjectFiles() {
			part := reading.partOf(sourceFile)
			kept.parts[sourceFile.FileName().AsString()] = part.encode()
		}
		if reads := newCopyIndexBuild(ruleContext.Program, kept).reads.Files; len(reads) != 0 {
			test.Fatalf("with every part kept, %d files are read", len(reads))
		}
		damaged := graph.ProjectFiles()[0].FileName().AsString()
		kept.parts[damaged] = kept.parts[damaged][:len(kept.parts[damaged])-1]
		reads := newCopyIndexBuild(ruleContext.Program, kept).reads.Files
		if len(reads) != 1 || reads[0].FileName().AsString() != damaged {
			test.Errorf("with %s's part cut short, %d files are read", damaged, len(reads))
		}
		kept.outside = kept.outside[:len(kept.outside)-1]
		if reads := newCopyIndexBuild(ruleContext.Program, kept).reads.Files; len(reads) < 2 {
			test.Error("with the outside part cut short, nothing outside is read")
		}
	})
}
