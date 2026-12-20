//go:build cohere_rules

package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// TestALibraryIsFormattedFromItsOwnRootAndCheckedFromItsProject is a run inside a library end to end, through the
// binary: the project's check reports the library's drift and its fix and writes nothing; a run started inside the
// library formats and fixes the library and writes nothing in the project above it (#wzmrf71); and the project's
// check is then clean of it.
func TestALibraryIsFormattedFromItsOwnRootAndCheckedFromItsProject(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"tsconfig.json": fixScopeTsconfig,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends":"./NexusCohere.jsonc","rules":{"no-debugger":"error"}}`,
		),
		"NexusCohere.jsonc": `{"format":{"ignore":[]}}`,
		// The project's own files: a fixable finding and a formatting one, which no run inside the
		// library may touch.
		"Producer.ts":  "export function value(): number {\n  debugger;\n  return 1;\n}\n",
		"Ugly.ts":      "export const ugly   =   1\n",
		".gitmodules":  "[submodule \"library\"]\n\tpath = library\n\turl = ../library\n",
		"library/.git": "gitdir: ../.git/modules/library\n",
		// The library keeps no Cohere.ts, so it formats with the standard format, four spaces, never with the project's
		// options (#r1wsj43): Inner.ts is its one formatting drift, and Debugged.ts only carries a fix.
		"library/Inner.ts":    "export const inner   =   1\n",
		"library/Debugged.ts": "export function debugged(): number {\n    debugger;\n    return 1;\n}\n",
	})
	project := func() map[string]string {
		snapshot := treeSnapshot(test, root)
		for path := range snapshot {
			if strings.HasPrefix(path, filepath.Join(root, "library")+string(filepath.Separator)) {
				delete(snapshot, path)
			}
		}
		return snapshot
	}
	library := filepath.Join(root, "library")

	// The project's check reads the library and reports the file its formatter would rewrite, writing
	// nothing anywhere. The library's fixable finding is the fix phase's, as the project's own are (#s1jv8bs).
	before := treeSnapshot(test, root)
	output, code := runCohereInProcess(test, root, "--no-fix", "--format")
	if code == 0 || !strings.Contains(
		output,
		"nested repositories: 1 read, 2 files: 2 checked by the formatter, 1 would change under their own run",
	) ||
		strings.Contains(output, "not applied: in") ||
		!strings.Contains(output, filepath.Join(library, "Debugged.ts")+":1:1 - --fix would rewrite this file") ||
		!strings.Contains(output, filepath.Join(library, "Inner.ts")+
			":1:1 - the formatter would rewrite this file in nested repository library") {
		test.Fatalf("the project's check did not report the library's drift, exit %d:\n%s", code, output)
	}
	assertTreeUnchanged(test, root, before, output)

	// A run started inside the library walks the library and writes only there.
	projectBefore := project()
	output, code = runCohereInProcess(test, library, "--fix", "--format")
	if code != 0 {
		test.Fatalf("the library's run exited %d:\n%s", code, output)
	}
	if !strings.Contains(output, "walked "+library) {
		test.Fatalf("the library's run did not walk the library:\n%s", output)
	}
	if got := readForTest(test, filepath.Join(library, "Inner.ts")); got != "export const inner = 1;\n" {
		test.Fatalf("the library's run did not format the library:\n%s\noutput:\n%s", got, output)
	}
	if got := readForTest(test, filepath.Join(library, "Debugged.ts")); strings.Contains(got, "debugger") {
		test.Fatalf("the library's run did not fix the library:\n%s", got)
	}
	projectAfter := project()
	for path, contents := range projectBefore {
		if projectAfter[path] != contents {
			test.Errorf("the library's run wrote %s in the project above it:\n%s", path, projectAfter[path])
		}
	}
	for path := range projectAfter {
		if _, existed := projectBefore[path]; !existed {
			test.Errorf("the library's run created %s in the project above it", path)
		}
	}

	// The project's check now reads the library clean, and its own files are still its own to fix.
	// The library's run left its record in the library, and the project's check reads it, so nothing in
	// the library is formatted again.
	output, _ = runCohereInProcess(test, root, "--no-fix", "--format")
	if !strings.Contains(
		output,
		"nested repositories: 1 read, 2 files: none checked by the formatter, all 2 taken on their record's word as formatted at their current bytes",
	) {
		test.Fatalf("the library is still reported, or formatted again, after its own run formatted it:\n%s", output)
	}

	// `--format-all` reads every nested file whatever the record says.
	output, _ = runCohereInProcess(test, root, "--no-fix", "--format-all")
	if !strings.Contains(
		output,
		"nested repositories: 1 read, 2 files: 2 checked by the formatter, 0 would change under their own run\n",
	) {
		test.Fatalf("--format-all took the library's record's word:\n%s", output)
	}
	if !strings.Contains(output, filepath.Join(root, "Producer.ts")+":1:1 - --fix would rewrite this file") {
		test.Fatalf("the project's own drift went missing:\n%s", output)
	}

	// The positive control, right after a check that read the file clean from the record: a misformat
	// planted in it is drift again, on this check and the next. The next may replay this one, since no input
	// moved, and its line then says so between the label and the counts: the walk no longer enters the run's own
	// .cache, whose writes made every run's inputs change (#fe4vr5s).
	writeTree(test, root, map[string]string{"library/Inner.ts": "export const inner   =   1;\n"})
	for _, label := range []string{"the check after the plant", "the check after that"} {
		output, code = runCohereInProcess(test, root, "--no-fix", "--format")
		if code == 0 || !strings.Contains(
			output,
			": 1 read, 2 files: 1 checked by the formatter, 1 would change under their own run; 1 taken on their record's word as formatted at their current bytes",
		) ||
			!strings.Contains(output, filepath.Join(library, "Inner.ts")+
				":1:1 - the formatter would rewrite this file in nested repository library") {
			test.Fatalf("%s did not report the planted misformat, exit %d:\n%s", label, code, output)
		}
	}
}
