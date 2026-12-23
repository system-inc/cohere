package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// A load whose packages hold their whole graph gives it, and one that holds only the names of its imports has the graph
// listed, whole or not at all: a package that can't be listed is an error, never one that says nothing of itself.
func TestDependenciesAreWholeOrAnError(test *testing.T) {
	test.Parallel()
	third := &packages.Package{PkgPath: "third", Name: "third"}
	second := &packages.Package{
		PkgPath: "second", Name: "second", Imports: map[string]*packages.Package{"third": third},
	}
	reached, problem := Dependencies(&Workspace{Roots: []*packages.Package{
		{PkgPath: "first", Name: "first", Imports: map[string]*packages.Package{"second": second}},
	}})
	if problem != nil || len(reached) != 2 || reached["second"] != second || reached["third"] != third {
		test.Errorf("a whole graph gave %v, %v", reached, problem)
	}

	for name, row := range map[string]struct {
		imported string
		// more is a second file's text.
		more string
		want string
	}{
		"listed":          {imported: "text/template", more: "package a\n"},
		"not listed":      {imported: "example.com/missing", more: "package a\n", want: "example.com/missing"},
		"listed in error": {imported: "text/template", more: "package a\n\nimport 5\n", want: "b.go"},
	} {
		root := test.TempDir()
		for file, contents := range map[string]string{
			"go.work": "go 1.27\n\nuse .\n",
			"go.mod":  "module fixture\n\ngo 1.27\n",
			"a.go":    "package a\n\nimport _ \"" + row.imported + "\"\n",
			"b.go":    row.more,
		} {
			if writeError := os.WriteFile(filepath.Join(root, file), []byte(contents), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
		onlyNamed := &packages.Package{
			PkgPath: "fixture", Name: "a", Imports: map[string]*packages.Package{row.imported: {ID: row.imported}},
		}
		reached, problem := Dependencies(&Workspace{Root: root, Roots: []*packages.Package{onlyNamed}})
		if row.want != "" {
			if problem == nil || !strings.Contains(problem.Error(), row.want) {
				test.Errorf("%s: %v, want an error naming %s", name, problem, row.want)
			}
			continue
		}
		if problem != nil || reached["text/template"] == nil || reached["reflect"] == nil {
			test.Errorf("%s: %d packages, %v", name, len(reached), problem)
		}
	}
}
