package go_language

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/cgo_testing"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/testing/written_repository"
)

// nativeSource is a file that imports "C", with a finding of a house rule at 19:4, an `else` after a return, and one
// of vet's printf at 28:2, in lines before and after what the cgo tool rewrites. Release passes C a pointer, so the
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
func Release(pointer unsafe.Pointer) {
	C.free(pointer)

	fmt.Printf("freed %s\n", 1)
}
`

// nativeFindings are the findings planted in nativeSource, as cgoFindings gives them.
var nativeFindings = []string{
	"native.go:19:4 cohere-go/consistency-no-else-return",
	"native.go:28:2 cohere-go/printf",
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
func TestFindingsInAFileImportingCAreReportedAtTheirOwnLines(test *testing.T) {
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
func TestACohereIgnoreInAFileImportingCWithholdsAndIsHeldToUse(test *testing.T) {
	test.Parallel()
	ignored := strings.Replace(nativeSource, "\tfmt.Printf(",
		"\t//cohere:ignore printf the wrong verb is planted here\n\tfmt.Printf(", 1)
	ignored = strings.Replace(ignored, "\tC.free(pointer)\n",
		"\t//cohere:ignore printf nothing is wrong here\n\tC.free(pointer)\n", 1)
	root := cgoModule(test, ignored, nil)
	_, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	want := []string{
		"native.go:19:4 cohere-go/consistency-no-else-return",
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
func TestAGeneratedFileImportingCIsJudgedAsGenerated(test *testing.T) {
	test.Parallel()
	root := cgoModule(test, "// Code generated by somebody's tool. DO NOT EDIT.\n\n"+nativeSource, nil)
	_, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	want := []string{"native.go:30:2 cohere-go/printf"}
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
func TestAFileImportingCIsJudgedAsTextAsItsAuthorWroteIt(test *testing.T) {
	test.Parallel()
	sum := "\tshort := " + strings.TrimSuffix(strings.Repeat("C.abs(1) + ", 9), " + ") + "\n"
	long := "\tlong := " + strings.TrimSuffix(strings.Repeat("Absolute(1) + ", 9), " + ") + "\n"
	native := nativeSource + "\n// Sum adds.\nfunc Sum() int {\n" + sum + long + "\treturn int(short) + long\n}\n"
	const lineLimit = 2000
	padding := lineLimit - strings.Count(native, "\n")
	root := cgoModule(test, native+strings.Repeat("\n", 1)+strings.Repeat("// Padding.\n", padding-1), nil)
	if renameError := os.Rename(filepath.Join(root, "native.go"),
		filepath.Join(root, "native_utils.go")); renameError != nil {
		test.Fatal(renameError)
	}
	_, stream := runOverRaw(test, root, exitFindings, "--no-fix", "--no-cache", "--host-build-only")
	want := []string{
		"native_utils.go:19:4 cohere-go/consistency-no-else-return",
		"native_utils.go:1:1 cohere-go/consistency-no-utils-file-name",
		"native_utils.go:28:2 cohere-go/printf",
		"native_utils.go:34:117 cohere-go/consistency-no-long-line",
	}
	if found := cgoFindings(test, stream); !slices.Equal(found, want) {
		test.Errorf("the run found %q, want %q", found, want)
	}
}
