package nexus

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// rewrittenImportLibraries is the bundled lib files, parsed once for every program typeErrorsOf builds.
var rewrittenImportLibraries = program.NewLibraryParses()

// typeErrorsOf is the code of every type error in a project of files, once each and in order, so a row can hold that
// the project works before a fix and what the fix would have done to it.
func typeErrorsOf(test *testing.T, files map[string]string) string {
	test.Helper()
	directory := test.TempDir()
	for name, contents := range files {
		filePath := filepath.Join(directory, name)
		if createError := os.MkdirAll(filepath.Dir(filePath), 0o755); createError != nil {
			test.Fatalf("creating the folder for %s: %v", name, createError)
		}
		if writeError := os.WriteFile(filePath, []byte(rule_testing.FixtureText(contents)), 0o644); writeError != nil {
			test.Fatalf("writing %s: %v", name, writeError)
		}
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
		CurrentDirectory:      directory,
		LibraryParses:         rewrittenImportLibraries,
		SingleThreaded:        true,
	})
	if buildError != nil {
		test.Fatalf("building the project: %v", buildError)
	}
	codes := map[string]bool{}
	for _, diagnostic := range graph.Program.GetSemanticDiagnostics(context.Background(), nil) {
		codes[fmt.Sprintf("TS%d", diagnostic.Code())] = true
	}
	return strings.Join(slices.Sorted(maps.Keys(codes)), " ")
}

// expectRewriteWouldBreak holds a row to its own claim: the project has no type error as it stands, and with rewritten
// at subject it has the ones breaks names. An empty breaks says the rewrite compiles, and means another module.
func expectRewriteWouldBreak(
	test *testing.T,
	files map[string]string,
	subject string,
	rewritten string,
	breaks string,
) {
	test.Helper()
	if errors := typeErrorsOf(test, files); errors != "" {
		test.Fatalf("the project doesn't work before the fix, so the row proves nothing: %s", errors)
	}
	after := maps.Clone(files)
	after[subject] = rewritten
	if errors := typeErrorsOf(test, after); errors != breaks {
		test.Fatalf("the rewrite has the type errors %q, and the row says %q", errors, breaks)
	}
}
