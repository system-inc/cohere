package guard

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// diskReaders are the packages below internal/go_language's rules that read a file's contents from the disk themselves,
// each with why it may. Any other reads through its pass.
var diskReaders = map[string]string{
	"rules/vet/cgo_call": "it reads the author's file behind a cgo tool's translation, which the tool made from the " +
		"disk and the pass refuses to read by the author's name",
	"rules/staticcheck_wants": "it reads the wants of a test's fixtures, and no pass runs it",
}

// contentReads are the functions of os that open a file or a tree of them for its contents.
var contentReads = []string{"DirFS", "Open", "OpenFile", "OpenInRoot", "OpenRoot", "ReadFile"}

// What a pass runs reads a file's contents through the pass's ReadFile, never from the disk (#vam74sb). An editor's
// save lints a buffer the disk does not hold yet, and any run lints the bytes it holds, and both keep what they find
// under those bytes' digest. So a rule that opens the file itself judges other bytes than the ones its findings are
// kept under, and every later run over the file answers from them: a save that deleted a generated file's marker left
// plain runs clean over the file's findings. Read here are the rules and the reader of generated markers. A reader
// named without a read is a stale entry, and fails too.
func TestWhatAPassRunsReadsThroughThePass(test *testing.T) {
	test.Parallel()
	engine := filepath.Join("..", "..", "go_language")
	seen := map[string]bool{}
	readers := map[string]bool{}
	for _, home := range []string{"rules", "generated_markers"} {
		for _, file := range goSourceFilesUnder(test, filepath.Join(engine, home)) {
			slashed := filepath.ToSlash(file)
			if strings.Contains(slashed, "/testdata/") || strings.Contains(slashed, "/tools/") {
				continue
			}
			contents, readError := os.ReadFile(file)
			if readError != nil {
				test.Fatal(readError)
			}
			fileSet := token.NewFileSet()
			parsed, parseError := parser.ParseFile(fileSet, file, contents, parser.SkipObjectResolution)
			if parseError != nil {
				test.Fatal(parseError)
			}
			seen[home] = true
			// Ignored: both paths start at engine, so one is always relative to the other.
			relative, _ := filepath.Rel(engine, filepath.Dir(file))
			reader := filepath.ToSlash(relative)
			for position, read := range diskReadsIn(parsed) {
				readers[reader] = true
				if _, declared := diskReaders[reader]; !declared {
					test.Errorf("%s: %s reads the disk, where a save's buffer is not yet: read the file through "+
						"pass.ReadFile", fileSet.Position(position), read)
				}
			}
		}
	}
	for _, home := range []string{"rules", "generated_markers"} {
		if !seen[home] {
			test.Errorf("no Go file was read below %s, so this test judged nothing there", home)
		}
	}
	for _, declared := range slices.Sorted(maps.Keys(diskReaders)) {
		if !readers[declared] {
			test.Errorf("%s reads nothing from the disk, so its entry in diskReaders goes", declared)
		}
	}
}

// diskReadsIn is each place file reads another file's contents from the disk, to the words that say how: any mention of
// a function of contentReads, called or handed on as a value, and a parse by go/parser given no source, which opens
// the file it is named.
func diskReadsIn(file *ast.File) map[token.Pos]string {
	reads := map[token.Pos]string{}
	for node := range ast.Preorder(file) {
		switch visited := node.(type) {
		case *ast.SelectorExpr:
			if isQualified(visited, "os") && slices.Contains(contentReads, visited.Sel.Name) {
				reads[visited.Pos()] = "os." + visited.Sel.Name
			}
			if isQualified(visited, "parser") && visited.Sel.Name == "ParseDir" {
				reads[visited.Pos()] = "parser.ParseDir"
			}
		case *ast.CallExpr:
			called, isSelector := visited.Fun.(*ast.SelectorExpr)
			if !isSelector || !isQualified(called, "parser") || called.Sel.Name != "ParseFile" ||
				len(visited.Args) != 4 {
				continue
			}
			if source, isName := visited.Args[2].(*ast.Ident); isName && source.Name == "nil" {
				reads[visited.Pos()] = "parser.ParseFile given no source"
			}
		}
	}
	return reads
}

// isQualified reports whether selector is written qualifier.<name>.
func isQualified(selector *ast.SelectorExpr, qualifier string) bool {
	written, isName := selector.X.(*ast.Ident)
	return isName && written.Name == qualifier
}

// The guard sees each way of reading the disk it names, a function handed on as a value among them, and passes a parse
// of bytes the caller holds.
func TestTheGuardSeesEachReadOfTheDisk(test *testing.T) {
	test.Parallel()
	for statement, sees := range map[string]bool{
		`_, _ = os.ReadFile("a.go")`:                        true,
		`_, _ = os.Open("a.go")`:                            true,
		`read := os.ReadFile; _, _ = read("a.go")`:          true,
		`_, _ = parser.ParseFile(nil, "a.go", nil, 0)`:      true,
		`_, _ = parser.ParseDir(nil, ".", nil, 0)`:          true,
		`_, _ = parser.ParseFile(nil, "a.go", contents, 0)`: false,
		`_, _ = pass.ReadFile("a.go")`:                      false,
		`_ = os.TempDir()`:                                  false,
	} {
		parsed, parseError := parser.ParseFile(token.NewFileSet(), "planted.go",
			"package planted\n\nfunc planted() {\n\t"+statement+"\n}\n", parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		if saw := len(diskReadsIn(parsed)) > 0; saw != sees {
			test.Errorf("`%s` was seen as a read of the disk %t, want %t", statement, saw, sees)
		}
	}
}
