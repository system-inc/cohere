package rule_testing

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// TypeErrors is what the compiler says of a project of files, each error as `TS<code>` with its text, so a repair a
// message spells out can be followed to the letter and held to compiling. files names its tsconfig.json.
func TypeErrors(test *testing.T, files map[string]string) []string {
	test.Helper()
	directory := test.TempDir()
	for name, contents := range files {
		path := filepath.Join(directory, name)
		if createError := os.MkdirAll(filepath.Dir(path), 0o755); createError != nil {
			test.Fatal(createError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(directory, "tsconfig.json"), CurrentDirectory: directory,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	found := graph.AllDiagnostics(context.Background())
	errors := make([]string, 0, len(found))
	for _, diagnostic := range found {
		errors = append(errors, fmt.Sprintf("TS%d %s", diagnostic.Code(), diagnostic.String()))
	}
	return errors
}
