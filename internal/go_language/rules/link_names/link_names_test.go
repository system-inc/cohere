package link_names_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/link_names"
)

// parsedContextOf is a context holding sources parsed as one package, each source its own file, with its comments.
func parsedContextOf(test *testing.T, sources ...string) *rule.Context {
	test.Helper()
	fileSet := token.NewFileSet()
	var files []*ast.File
	for index, source := range sources {
		file, parseError := parser.ParseFile(fileSet, "case"+strings.Repeat("_", index)+".go", source,
			parser.ParseComments)
		if parseError != nil {
			test.Fatalf("parsing the case: %v", parseError)
		}
		files = append(files, file)
	}
	return &rule.Context{FileSet: fileSet, Files: files}
}

// A linkname gives its local name wherever it sits: beside the declaration, or in another file of the package than
// the declaration's. A comment that only mentions the directive gives none, and neither does a directive with no name.
func TestLocalNamesReadsEveryFile(test *testing.T) {
	test.Parallel()
	context := parsedContextOf(test,
		"package linked\n\nfunc farClock() int64\n",
		"package linked\n\nimport _ \"unsafe\"\n\n//go:linkname farClock runtime.nanotime\n\n"+
			"//go:linkname nearClock runtime.nanotime\nfunc nearClock() int64\n\n"+
			"// A sentence about //go:linkname mentioned names nothing.\n\n//go:linkname\n")
	names := link_names.LocalNames(context)
	if want := []string{"farClock", "nearClock"}; !slices.Equal(names, want) {
		test.Fatalf("local names %q, want %q", names, want)
	}
}

// LocalNames asks a comment's prefix before splitting it, so its allocations do not grow with the comments that are
// no directive (#k8e189q).
//
// Not parallel: testing.AllocsPerRun reads the process's allocation counters, which a test running beside it would
// add to.
func TestLocalNamesSplitsOnlyDirectives(test *testing.T) {
	plain := func(comments int) *rule.Context {
		return parsedContextOf(test, "package linked\n\n"+strings.Repeat("// A comment that is no directive at all.\n",
			comments)+"// Value is one.\nfunc Value() int { return 1 }\n")
	}
	one, many := plain(1), plain(200)
	oneAllocations := testing.AllocsPerRun(10, func() { link_names.LocalNames(one) })
	manyAllocations := testing.AllocsPerRun(10, func() { link_names.LocalNames(many) })
	if manyAllocations != oneAllocations {
		test.Errorf("LocalNames allocated %.0f times over one plain comment and %.0f over two hundred: it splits "+
			"comments that are no directive", oneAllocations, manyAllocations)
	}
}
