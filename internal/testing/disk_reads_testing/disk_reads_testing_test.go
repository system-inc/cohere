package disk_reads_testing

import (
	"go/parser"
	"go/token"
	"slices"
	"testing"
)

// Every way a file asks the disk without naming it is found, under an import's own name or another, called or handed
// on as a value, and nothing else is: a method of the same name, a parse of bytes already read, and a function of the
// same package that asks nothing.
func TestDirectReadsFindsEachWayAndNothingElse(test *testing.T) {
	test.Parallel()
	const source = `package sample

import (
	"go/parser"
	"go/token"
	system "os"
	"path/filepath"
)

func sample(reads reader, contents []byte) {
	system.ReadFile("a")
	look := system.Lstat
	look("b")
	filepath.WalkDir("c", nil)
	parser.ParseFile(token.NewFileSet(), "d", nil, 0)
	parser.ParseFile(token.NewFileSet(), "e", contents, 0)
	reads.ReadFile("f")
	filepath.Join("g", "h")
	system.Getenv("i")
}
`
	syntax, parseError := parser.ParseFile(token.NewFileSet(), "sample.go", source, 0)
	if parseError != nil {
		test.Fatal(parseError)
	}
	var names []string
	for _, found := range DirectReads(syntax) {
		names = append(names, found.Name)
	}
	want := []string{"system.ReadFile", "system.Lstat", "filepath.WalkDir", "parser.ParseFile with no source"}
	if !slices.Equal(names, want) {
		test.Errorf("the direct reads are %q, want %q", names, want)
	}
}
