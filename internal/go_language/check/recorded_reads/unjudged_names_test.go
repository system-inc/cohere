package recorded_reads

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/steward-go/source/gotest"
)

// unjudgedNamesModule is a module whose one checked package dot-imports a package of the standard library, which a rule
// finds unless a staticcheck.conf above it allows it, and imports a module go.mod replaces, which a vendor directory at
// the root would have to hold.
var unjudgedNamesModule = map[string]string{
	"go.mod": "module example.com/unjudged\n\ngo 1.27\n\nrequire example.com/dependency v1.0.0\n\n" +
		"replace example.com/dependency => ./dependency\n",
	"checked/checked.go": "// Package checked is read.\npackage checked\n\n" +
		"import (\n\t\"example.com/dependency\"\n\n\t. \"math\"\n)\n\nvar _ = Abs(dependency.Value)\n",
	"dependency/go.mod": "module example.com/dependency\n\ngo 1.27\n",
	"dependency/dependency.go": "// Package dependency is imported.\npackage dependency\n\n" +
		"// Value is read.\nconst Value = 1.0\n",
}

// unjudgedNames is files whose names the reader's key passes by, its NamesJudged matching none and no package the child
// loads holding them: documents and data, one in a package's own directory, and a Go package nothing loaded imports.
var unjudgedNames = map[string]string{
	"notes/README.md":        "# notes\n",
	"notes/deeper/NOTES.MD":  "# NOTES\n",
	"checked/plan.txt":       "plan\n",
	"checked/data/data.json": "{}\n",
	"elsewhere/elsewhere.go": "// Package elsewhere is imported by nothing.\npackage elsewhere\n\n" +
		"import . \"math\"\n\nvar _ = Abs(1)\n",
}

// judgedControls are names the child acts on, one for each pattern of the reader's NamesJudged
// (command/steward's whole_tree_readers): a staticcheck.conf above a package, and a vendor directory at its module's
// root. Steward parses this list and holds each to the declaration.
var judgedControls = []string{"staticcheck.conf", "vendor"}

// unjudgedNamesAnswer is what a run of the child over a module comes to.
type unjudgedNamesAnswer struct {
	Packages int
	Judged   int
	Findings map[string]int
	Failures int
}

// The names the reader's key leaves out move nothing the child answers, a document beside a loaded package and a Go
// package nothing loaded imports among them, and each of judgedControls does, so a pass replayed over a tree that
// gained one of the first is one a run would make.
func TestItsWalkPassesByUnjudgedNames(test *testing.T) {
	test.Parallel()
	_, _, failures := gotest.PlantUnjudgedNames(gotest.PlantedNames[unjudgedNamesAnswer]{
		Lay: func() (string, error) {
			root := test.TempDir()
			return root, writeModule(root, unjudgedNamesModule)
		},
		Read: func(root string) (unjudgedNamesAnswer, error) {
			heard := hear(test, request{Trees: []tree{{Root: root, Patterns: []string{"./checked/..."},
				Environment: []string{"GO111MODULE=on", "GOPROXY=off", "GOWORK=off"}}}})
			return unjudgedNamesAnswer{Packages: heard.Packages, Judged: heard.Judged.Packages,
				Findings: heard.Findings, Failures: len(heard.Failures)}, nil
		},
		Unjudged: unjudgedNames,
		Controls: judgedControls,
		Plant: func(root string, control string) error {
			if control == "vendor" {
				return os.Mkdir(filepath.Join(root, control), 0o755)
			}
			return os.WriteFile(filepath.Join(root, control), []byte("dot_import_whitelist = [\"math\"]\n"), 0o600)
		},
	})
	for _, failure := range failures {
		test.Error(failure)
	}
}

// writeModule writes each of files, a slash path to its contents, below root.
func writeModule(root string, files map[string]string) error {
	for name, contents := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(file), 0o755); makeError != nil {
			return makeError
		}
		if writeError := os.WriteFile(file, []byte(contents), 0o600); writeError != nil {
			return writeError
		}
	}
	return nil
}
