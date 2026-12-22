package go_language

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/system-inc/cohere/internal/go_language/cgo_testing"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/testing/written_repository"
)

// nativeSource is a file that imports "C", with a finding of a house rule at 19:9, an `else` after a return, and one
// of vet's printf at 28:27, in lines before and after what the cgo tool rewrites. Release passes C a pointer, so the
// tool wraps its call in a function literal of its own, and the preamble is C, whose macro is no word of ours.
const nativeSource = `// Package native calls C.
package native

// #include <stdlib.h>
// #define WIDE 1
import "C"

import (
	"fmt"
	"unsafe"
)

// Absolute is the magnitude of value, from C's abs.
func Absolute(value int) int {
	if value == int(C.WIDE) {
		return 1

		// The branch below follows a return.
	} else {
		return int(C.abs(C.int(value)))
	}
}

// Release frees pointer and says so.
func Release(pointer unsafe.Pointer) error {
	C.free(pointer)

	return fmt.Errorf("freed %s", 1)
}
`

// nativeFindings are the findings planted in nativeSource, as cgoFindings gives them.
var nativeFindings = []string{
	"native.go:19:9 cohere-go/consistency-no-else-return",
	"native.go:28:27 cohere-go/printf",
}

// taggedFile is a file of cgoModule's package that only a build with a tag compiles, so a run judges one beside the
// host's.
var taggedFile = map[string]string{
	"tagged.go": "//go:build special\n\npackage native\n\n// Special is only in a build with the tag.\n" +
		"const Special = true\n",
}

// cgoModule is a module of one package whose native.go holds native, beside plain.go, which imports no "C", and what
// files names. It skips where go here translates no cgo.
func cgoModule(test *testing.T, native string, files map[string]string) string {
	test.Helper()
	cgo_testing.RequireTranslation(test)
	base, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	root := filepath.Join(base, "project")
	written := map[string]string{
		"go.mod":    "module example.com/native\n\ngo 1.27\n",
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"go": {"rules": {}}}`),
		"native.go": native,
		"plain.go":  "package native\n\n// Name is the package's name.\nconst Name = \"native\"\n",
	}
	for name, contents := range files {
		written[name] = contents
	}
	writeFixtureFiles(test, root, written)
	if writeError := written_repository.Write(root); writeError != nil {
		test.Fatal(writeError)
	}
	return root
}

// findingRecords are the stream's findings, in its order.
func findingRecords(test *testing.T, stream string) []contract.FindingRecord {
	test.Helper()
	var found []contract.FindingRecord
	for line := range strings.Lines(stream) {
		if !strings.HasPrefix(line, `{"kind":"finding"`) {
			continue
		}
		var finding contract.FindingRecord
		if decodeError := json.Unmarshal([]byte(line), &finding); decodeError != nil {
			test.Fatal(decodeError)
		}
		found = append(found, finding)
	}
	return found
}

// cgoFindings are the stream's findings, each as `file:line:column rule`, the file by its base name, sorted.
func cgoFindings(test *testing.T, stream string) []string {
	test.Helper()
	found := []string{}
	for _, finding := range findingRecords(test, stream) {
		found = append(found, fmt.Sprintf("%s:%d:%d %s", filepath.Base(finding.File), finding.Line, finding.Column,
			finding.Rule))
	}
	slices.Sort(found)
	return found
}

// A finding in a file that imports "C" is reported at the file's own line and column, a house rule's and vet's alike,
// cold and from the findings cache, though the rules judged the cgo tool's translation of the file. Nothing the tool
// wrote itself is reported, neither in its translation nor in the file it generates beside it, and the files counted
// as checked are the package's two.
func TestFindingsInACgoFileAreReportedAtTheirOwnLines(test *testing.T) {
	test.Parallel()
	root := cgoModule(test, nativeSource, nil)
	for _, name := range []string{"cold", "warm"} {
		_, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--host-build-only")
		if found := cgoFindings(test, stream); !slices.Equal(found, nativeFindings) {
			test.Errorf("the %s run found %q, want %q", name, found, nativeFindings)
		}
		for _, finding := range findingRecords(test, stream) {
			if finding.File != filepath.Join(root, "native.go") {
				test.Errorf("the %s run places %s in %s", name, finding.Rule, finding.File)
			}
			if len(finding.Suggestions) != 0 || len(finding.Fixes) != 0 {
				test.Errorf("the %s run offers %s's edits, whose offsets are into the translation: %+v", name,
					finding.Rule, finding.Suggestions)
			}
		}
		if lint := lintRecordOf(test, stream); lint.FilesWalked != 2 {
			test.Errorf("the %s run walked %d files, want native.go and plain.go", name, lint.FilesWalked)
		}
	}
}

// A //cohere:ignore in a file that imports "C" withholds the finding on its line and is counted, and one that
// withholds nothing is a finding.
func TestACohereIgnoreInACgoFileWithholdsAndIsHeldToUse(test *testing.T) {
	test.Parallel()
	ignored := strings.Replace(nativeSource, "\treturn fmt.Errorf(",
		"\t//cohere:ignore printf the wrong verb is planted here\n\treturn fmt.Errorf(", 1)
	ignored = strings.Replace(ignored, "\tC.free(pointer)\n",
		"\t//cohere:ignore printf nothing is wrong here\n\tC.free(pointer)\n", 1)
	root := cgoModule(test, ignored, nil)
	_, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	want := []string{
		"native.go:19:9 cohere-go/consistency-no-else-return",
		"native.go:26:2 cohere-go/consistency-no-unused-ignore",
	}
	if found := cgoFindings(test, stream); !slices.Equal(found, want) {
		test.Errorf("the run found %q, want %q", found, want)
	}
	if withheld := lintRecordOf(test, stream).WithheldBySuppression["cohere-go/printf"]; withheld != 1 {
		test.Errorf("the run withheld %d of printf's findings, want the planted one", withheld)
	}
}

// A file that imports "C" and says it was generated is a generated file as any other is: a house rule's finding there
// is withheld and counted, and vet's is reported.
func TestAGeneratedCgoFileIsJudgedAsGenerated(test *testing.T) {
	test.Parallel()
	root := cgoModule(test, "// Code generated by somebody's tool. DO NOT EDIT.\n\n"+nativeSource, nil)
	_, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	want := []string{"native.go:30:27 cohere-go/printf"}
	if found := cgoFindings(test, stream); !slices.Equal(found, want) {
		test.Errorf("the run found %q, want %q", found, want)
	}
	withheld := lintRecordOf(test, stream).WithheldAsGenerated
	if withheld["cohere-go/consistency-no-else-return"] != 1 {
		test.Errorf("the run withheld %v as generated, want the planted else among them", withheld)
	}
}

// The rules that judge a file as text judge the file as written: a line the cgo tool's comments take past the limit is
// not long, a line its author wrote past it is, at its own column, and a file at the line limit is not over it by the
// lines the tool puts above it. A file's name is the author's, never the build cache's.
func TestACgoFileIsJudgedAsTextAsItsAuthorWroteIt(test *testing.T) {
	test.Parallel()
	sum := "\tshort := " + strings.TrimSuffix(strings.Repeat("C.abs(1) + ", 9), " + ") + "\n"
	long := "\tlong := " + strings.TrimSuffix(strings.Repeat("Absolute(1) + ", 9), " + ") + "\n"
	native := nativeSource + "\n// Sum adds.\nfunc Sum() int {\n" + sum + long + "\treturn int(short) + long\n}\n"
	const lineLimit = 2000
	padding := lineLimit - strings.Count(native, "\n")
	root := cgoModule(test, native+"\n"+strings.Repeat("// Padding.\n", padding-1), nil)
	if renameError := os.Rename(filepath.Join(root, "native.go"),
		filepath.Join(root, "native_utils.go")); renameError != nil {
		test.Fatal(renameError)
	}
	_, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	want := []string{
		"native_utils.go:19:9 cohere-go/consistency-no-else-return",
		"native_utils.go:1:1 cohere-go/consistency-no-utils-file-name",
		"native_utils.go:28:27 cohere-go/printf",
		"native_utils.go:34:118 cohere-go/consistency-no-long-line",
	}
	if found := cgoFindings(test, stream); !slices.Equal(found, want) {
		test.Errorf("the run found %q, want %q", found, want)
	}
}

// A build beside the host's that keeps cgo reports the file as the host's does, though it takes the host's findings on
// each file both compile and judges the rest itself: a finding is written once, and none is lost for one build's saying
// nothing of a file the other named.
func TestABuildBesideTheHostsKeepsAFindingInACgoFile(test *testing.T) {
	test.Parallel()
	root := cgoModule(test, nativeSource, taggedFile)
	for _, name := range []string{"cold", "warm"} {
		_, stream := runOverRaw(test, root, exitFindings, "--no-fix")
		if reason := excludedReason(test, stream, "tagged.go"); !strings.Contains(reason, "special") {
			test.Fatalf("the %s run says tagged.go is %q, so no build with the tag ran", name, reason)
		}
		if found := cgoFindings(test, stream); !slices.Equal(found, nativeFindings) {
			test.Errorf("the %s run found %q, want %q", name, found, nativeFindings)
		}
	}
}

// The duplicates report names a function of a file that imports "C" at its own line, and never the function literals
// the cgo tool wraps calls in, which would be alike wherever C is handed the same types.
func TestADuplicateInACgoFileIsNamedAtItsOwnLine(test *testing.T) {
	test.Parallel()
	release := func(name string) string {
		return "\n// " + name + " frees each pointer.\nfunc " + name + "(pointers []unsafe.Pointer) int {\n" +
			"\tcount := 0\n\tfor _, pointer := range pointers {\n\t\tif pointer != nil {\n" +
			"\t\t\tC.free(pointer)\n\t\t\tcount++\n\t\t}\n\t}\n\treturn count\n}\n"
	}
	root := cgoModule(test, "// Package native calls C.\npackage native\n\n// #include <stdlib.h>\nimport \"C\"\n\n"+
		"import \"unsafe\"\n"+release("ReleaseOne")+release("ReleaseTwo"), nil)
	_, stream := runOverRaw(test, root, exitClean, "--no-fix", "--no-cache", "--host-build-only", "--duplicates")
	var report struct {
		Functions int `json:"functions"`
		Groups    []struct {
			Members []struct {
				File string `json:"file"`
				Line int    `json:"line"`
				Name string `json:"name"`
			} `json:"members"`
		} `json:"groups"`
	}
	for line := range strings.Lines(stream) {
		if strings.HasPrefix(line, `{"kind":"duplicates"`) {
			if decodeError := json.Unmarshal([]byte(line), &report); decodeError != nil {
				test.Fatal(decodeError)
			}
		}
	}
	named := []string{}
	for _, group := range report.Groups {
		for _, member := range group.Members {
			named = append(named, fmt.Sprintf("%s:%d %s", filepath.Base(member.File), member.Line, member.Name))
		}
	}
	if want := []string{"native.go:10 ReleaseOne", "native.go:22 ReleaseTwo"}; !slices.Equal(named, want) {
		test.Errorf("the report groups %q, want %q", named, want)
	}
	if report.Functions != 2 {
		test.Errorf("the report read %d functions, want the author's two and none of the tool's", report.Functions)
	}
}

// The C above an import of "C" is C: no rule reads it as our prose or our lines, and a run that writes leaves each of
// its bytes where it is, though a line of it is past our limit and would wrap as a comment.
func TestTheCgoPreambleIsLeftAlone(test *testing.T) {
	test.Parallel()
	preamble := "// static inline int widest(int first, int second) { const char *name = \"the widest of the two " +
		"values that were given\"; return name[0] ? first : second; }\n// // NULL IS NEVER GIVEN\n" +
		"// // TODO: widen it \u2014 later.\n// #define nolint\n//nolint\n"
	native := "// Package native calls C.\npackage native\n\n" + preamble + "import \"C\"\n\n" +
		"// Widest is the greater value.\nfunc Widest(first int, second int) int {\n" +
		"\treturn int(C.widest(C.int(first), C.int(second)))\n}\n"
	root := cgoModule(test, native, nil)
	_, stream := runOverRaw(test, root, exitClean, "--no-cache", "--host-build-only")
	if found := cgoFindings(test, stream); len(found) != 0 {
		test.Errorf("the run found %q in a file whose C is not ours to judge", found)
	}
	written, readError := os.ReadFile(filepath.Join(root, "native.go"))
	if readError != nil {
		test.Fatal(readError)
	}
	if string(written) != native {
		test.Errorf("the run wrote native.go as\n%s", written)
	}
}

// A rule that leaves generated files alone judges a file that imports "C", whose cgo translation opens with a generated
// header, as its author's own: vet's sibling staticcheck names a function nothing uses and a value compared with
// itself. A function only C calls is used, though its name is nobody's in Go.
func TestARuleThatSkipsGeneratedFilesJudgesACgoFile(test *testing.T) {
	test.Parallel()
	native := "// Package native calls C.\npackage native\n\n// extern void report(int value);\nimport \"C\"\n\n" +
		"// Same is always true, since a value is itself.\nfunc Same(value int) bool {\n" +
		"\treturn C.int(value) == 1 || value == value\n}\n\n" +
		"//export report\nfunc report(value C.int) {\n\tSame(int(value))\n}\n\n" +
		"func forgotten() {\n\tvar value C.int = 0\n\tC.report(value)\n}\n"
	root := cgoModule(test, native, nil)
	_, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	found := cgoFindings(test, stream)
	for _, want := range []string{"native.go:9:30 cohere-go/SA4000", "native.go:17:6 cohere-go/U1000"} {
		if !slices.Contains(found, want) {
			test.Errorf("the run found %q, want %q among them", found, want)
		}
	}
	for _, finding := range findingRecords(test, stream) {
		if strings.Contains(finding.Message, "_Ctype") {
			test.Errorf("%s names the cgo tool's type, not C's: %s", finding.Rule, finding.Message)
		}
	}
	for _, each := range found {
		if strings.HasPrefix(each, "native.go:13:") && strings.HasSuffix(each, "U1000") {
			test.Errorf("the run calls a function C calls unused: %q", each)
		}
	}
}

// callNamed is a rule of vet's that reports nativeSource's two calls in Release, the cgo tool's of C's free, by the
// name it gave it, and the author's of Errorf, and suggests an edit of each.
var callNamed = rule.Rule{
	Name:         "cohere-go/planted-call",
	Origin:       rule.OriginVet,
	UpstreamName: "plantedcall",
	Analyzer: &analysis.Analyzer{
		Name: "plantedcall",
		Doc:  "Flags each call the test names.",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, file := range pass.Files {
				ast.Inspect(file, func(node ast.Node) bool {
					name, isName := node.(*ast.Ident)
					if isName && (name.Name == "_Cfunc_free" || name.Name == "Errorf") {
						deleted := analysis.TextEdit{Pos: name.Pos(), End: name.End()}
						pass.Report(analysis.Diagnostic{Pos: name.Pos(), End: name.End(),
							Message: "planted beside _Cfunc_free",
							SuggestedFixes: []analysis.SuggestedFix{
								{Message: "Delete it", TextEdits: []analysis.TextEdit{deleted}}}})
					}
					return true
				})
			}
			return nil, nil
		},
	},
}

// What any rule finds in the text the cgo tool put in its translation is counted as withheld in generated code, a vet
// rule's too, so nothing found is dropped in silence, while the same rule's finding in the author's text beside it is
// reported, with none of the edits it suggests, whose offsets are the translation's. In the file the tool generates
// beside its translations a vet rule's finding is out of scope, as any file's of nobody's is.
//
// It holds on every road a run judges such a file by, each of which tells its rules' run where the tool's edits are
// itself: beside the load, after it where the run keeps a findings cache, from what that cache kept, and in a build
// beside the host's.
func TestAFindingInTheCgoToolsTextIsCounted(test *testing.T) {
	test.Parallel()
	for _, road := range []struct {
		name  string
		files map[string]string
		flags []string
		runs  []string
	}{
		{name: "beside the load", flags: []string{"--no-cache", "--host-build-only"}, runs: []string{"only"}},
		{name: "through the findings cache", flags: []string{"--host-build-only"}, runs: []string{"cold", "warm"}},
		{name: "in two builds", files: taggedFile, flags: []string{"--no-cache"}, runs: []string{"only"}},
	} {
		test.Run(road.name, func(test *testing.T) {
			test.Parallel()
			root := cgoModule(test, nativeSource, road.files)
			for _, name := range road.runs {
				_, stream, _ := runOverRegistered(test, root, exitFindings, []rule.Rule{callNamed}, nil,
					append([]string{"--no-fix"}, road.flags...)...)
				if road.files != nil && !strings.Contains(excludedReason(test, stream, "tagged.go"), "special") {
					test.Fatal("no build with the tag ran")
				}
				requireTheAuthorsCallAlone(test, name, stream)
			}
		})
	}
}

// requireTheAuthorsCallAlone fails unless stream, the run called name of callNamed over nativeSource, reports the
// author's call of Errorf as the author wrote it, and counts the tool's of free as withheld.
func requireTheAuthorsCallAlone(test *testing.T, name string, stream string) {
	test.Helper()
	if found := cgoFindings(test, stream); !slices.Equal(found, []string{"native.go:28:13 cohere-go/planted-call"}) {
		test.Errorf("the %s run found %q, want the call of Errorf alone", name, found)
	}
	for _, finding := range findingRecords(test, stream) {
		if len(finding.Suggestions) != 0 {
			test.Errorf("the %s run offers an edit into the translation: %+v", name, finding.Suggestions)
		}
		if finding.Message != "planted beside C.free" {
			test.Errorf("the %s run's finding reads %q, which names C's free as the tool does", name, finding.Message)
		}
	}
	if withheld := lintRecordOf(test, stream).WithheldAsGenerated["cohere-go/planted-call"]; withheld != 1 {
		test.Errorf("the %s run counts %d withheld as generated, want the tool's one call of free", name, withheld)
	}
}

// Every run of the rules this package starts is told where the cgo tool's edits are (check.Options.Translations). One
// that is not reports the tool's text as its author's and says nothing is amiss, so each place that makes the options
// is read here, those no file that imports "C" reaches today among them: a renamed tree, since a project with cgo of
// its own is refused a rename, and a placed package, whose files of ours never import it.
func TestEveryRunOfTheRulesIsToldOfTheCgoToolsEdits(test *testing.T) {
	test.Parallel()
	sources, globError := filepath.Glob("*.go")
	if globError != nil {
		test.Fatal(globError)
	}
	made := 0
	for _, source := range sources {
		if strings.HasSuffix(source, "_test.go") {
			continue
		}
		fileSet := token.NewFileSet()
		file, parseError := parser.ParseFile(fileSet, source, nil, parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			literal, isLiteral := node.(*ast.CompositeLit)
			if !isLiteral || types.ExprString(literal.Type) != "check.Options" {
				return true
			}
			made++
			if !slices.ContainsFunc(literal.Elts, func(element ast.Expr) bool {
				field, isField := element.(*ast.KeyValueExpr)
				return isField && types.ExprString(field.Key) == "Translations"
			}) {
				test.Errorf("%s runs the rules without the load's Translations", fileSet.Position(literal.Pos()))
			}
			return true
		})
	}
	if made == 0 {
		test.Error("no file of the package makes check.Options, so this read none")
	}
}
