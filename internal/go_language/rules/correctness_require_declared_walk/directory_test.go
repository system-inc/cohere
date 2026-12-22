package correctness_require_declared_walk

import (
	"go/parser"
	"go/token"
	"testing"

	"golang.org/x/tools/go/analysis"
)

// A walk starts in the directory of the package's own files, by their own names: where every one of them imports "C",
// the first file is what the cgo tool generated, in the build cache, and a //line directive names another file's.
func TestAWalkStartsWhereThePackagesOwnFilesAre(test *testing.T) {
	test.Parallel()
	for _, each := range []struct {
		name  string
		files []string
		want  string
	}{
		{"a plain package", []string{"/project/oracle/oracle.go"}, "/project/oracle"},
		{"a package all of cgo", []string{"/cache/9b/9bc80f83-d", "/project/oracle/oracle.go"}, "/project/oracle"},
	} {
		pass := &analysis.Pass{Fset: token.NewFileSet()}
		for _, name := range each.files {
			file, parseError := parser.ParseFile(pass.Fset, name, "//line /elsewhere/grammar.y:1\npackage oracle\n",
				parser.ParseComments)
			if parseError != nil {
				test.Fatal(parseError)
			}
			pass.Files = append(pass.Files, file)
		}
		if found := directoryOf(pass); found != each.want {
			test.Errorf("%s: a walk starts in %s, want %s", each.name, found, each.want)
		}
	}
}
