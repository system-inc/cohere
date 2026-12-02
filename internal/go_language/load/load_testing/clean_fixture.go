// Package load_testing holds the fixtures load's own tests share with the tests that hand a load to an analyzer,
// which live apart in load_analyzed so that load's test binary links nothing of the checker (#w6qcnfz): the modules
// written for a load, the environments they load under, and the txtar archives the language version tests extract.
// Each fixture has its one home here, and both packages read it from here.
package load_testing

import (
	"io/fs"
	"path/filepath"
)

// FixtureFiles are the modules the tests load. clean has a package with in-package and external tests, whose
// external tests reach it again through q (so go list builds "q [p.test]"), packages with no tests, and a file
// behind `//go:build ignore`; it requires outside, a module beside it that a pattern names, with an ignored file
// of its own. clean also has directories go list matches as no package: a windows-only package, a directory of
// `//go:build ignore` scripts, and _tools, which ./... skips by its name though go would build its file. Its
// tagged package builds only under the `-tags=special` the load's `GOFLAGS` sets. Two files import "C", which
// cgo being off leaves out though no build line does: one beside plain.go, which go list reports as ignored,
// and one alone in native, which go list matches as no package. broken has one package for each way a load
// fails.
var FixtureFiles = map[string]string{
	"clean/go.mod": "module example.com/clean\n\ngo 1.21\n\nrequire example.com/outside v0.0.0\n\n" +
		"replace example.com/outside => ../outside\n",
	"clean/p/p.go":      "package p\n\nfunc Double(value int) int { return value * 2 }\n",
	"clean/p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestDouble(test *testing.T) { _ = Double(2) }\n",
	"clean/p/external_test.go": "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/clean/p\"\n" +
		"\t\"example.com/clean/q\"\n)\n\nfunc TestQuadruple(test *testing.T) { _ = q.Quadruple(p.Double(1)) }\n",
	"clean/p/ignored.go": "//go:build ignore\n\npackage p\n",
	"clean/q/q.go": "package q\n\nimport \"example.com/clean/p\"\n\n" +
		"func Quadruple(value int) int { return p.Double(p.Double(value)) }\n",
	"clean/plain/plain.go":              "package plain\n\nconst Name = \"plain\"\n",
	"clean/windowsonly/only_windows.go": "package windowsonly\n",
	"clean/plain/native.go":             "package plain\n\nimport \"C\"\n",
	"clean/native/native.go":            "package native\n\nimport \"C\"\n",
	"clean/scripts/first.go":            "//go:build ignore\n\npackage main\n\nfunc main() {}\n",
	"clean/scripts/second.go":           "//go:build ignore\n\npackage main\n\nfunc main() {}\n",
	"clean/_tools/tool.go":              "package tools\n",
	"clean/tagged/tagged.go":            "//go:build special\n\npackage tagged\n",

	"outside/go.mod":     "module example.com/outside\n\ngo 1.21\n",
	"outside/outside.go": "package outside\n\nconst Name = \"outside\"\n",
	"outside/ignored.go": "//go:build ignore\n\npackage outside\n",

	"broken/go.mod":         "module example.com/broken\n\ngo 1.21\n",
	"broken/parse/parse.go": "package parse\n\nfunc Broken( {\n}\n",
	"broken/types/types.go": "package types\n\nvar Count int = \"text\"\n",
	"broken/types/types_test.go": "package types\n\nimport \"testing\"\n\n" +
		"func TestCount(test *testing.T) { _ = Count }\n",
	"broken/list/list.go": "package list\n\nimport \"example.com/broken/missing\"\n\n" +
		"var Value = missing.Value\n",
	"broken/signature/signature.go": "package signature\n",
	"broken/signature/signature_test.go": "package signature\n\nimport \"testing\"\n\n" +
		"func TestWrong(count int) {}\n\nfunc BenchmarkWrong(test *testing.T) {}\n",
}

// CleanEnvironment is what clean is loaded under: linux/amd64, so a target that is not the host's shows the
// load's environment reaches every go command it runs, cgo off, and a tag only `GOFLAGS` sets.
var CleanEnvironment = []string{"GOWORK=off", "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0", "GOFLAGS=-tags=special"}

// GoFilesUnder is every .go file below directory, absolute: clean's census, as the project's census would list it.
func GoFilesUnder(directory string) ([]string, error) {
	var files []string
	walkError := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, entryError error) error {
		if entryError != nil {
			return entryError
		}
		if !entry.IsDir() && filepath.Ext(path) == ".go" {
			files = append(files, path)
		}
		return nil
	})
	return files, walkError
}
