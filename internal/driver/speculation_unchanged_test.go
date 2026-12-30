package driver

import (
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/testing/format_testing"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// The speculation formats a file from the program's own copy, reading nothing, when the content pack's stat
// says that copy is still the file's, and reads the disk when it is not (#q6dey77). Both halves on a real
// program read through a real pack:
//
// An unchanged file's kept result is the program's text itself, the same bytes in the same memory, so it was
// never read again. Rereading every file to compare it with the program's was 51 MB on a cold run of a large project.
//
// A file edited after the program read it, the walk's read, is read from the disk, its result is of the new
// bytes, and keepable discards it, since those are not the bytes the walk's findings are about. The edit is
// formatted, so the speculation keeps whichever copy it formats and only the stat can tell it the program's
// copy is stale: without the stat check, the stale copy is kept as formatted and the edit goes unnoticed.
//
// Both with a content pack and without one: a `--no-cache` run has none, and the program then keeps the stats
// it read under itself. The 51 MB was measured on that run.
func TestTheSpeculationFormatsTheProgramsCopyOnlyWhileItIsStillTheFiles(test *testing.T) {
	test.Parallel()
	for _, withPack := range []bool{true, false} {
		test.Run(map[bool]string{true: "with a content pack", false: "without one"}[withPack], func(test *testing.T) {
			test.Parallel()
			speculationFormatsTheProgramsCopyOnlyWhileItIsStillTheFiles(test, withPack)
		})
	}
}

func speculationFormatsTheProgramsCopyOnlyWhileItIsStillTheFiles(test *testing.T, withPack bool) {
	// Resolved, so the names are the program's own: on macOS the temporary directory is behind a symbolic link.
	directory, resolveSymlinksError := filepath.EvalSymlinks(test.TempDir())
	if resolveSymlinksError != nil {
		test.Fatal(resolveSymlinksError)
	}
	unchanged := filepath.Join(directory, "Unchanged.ts")
	edited := filepath.Join(directory, "Edited.ts")
	for _, fileName := range []string{unchanged, edited} {
		if writeError := os.WriteFile(fileName, []byte("export const alpha = 1;\n"), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	// Unchanged too, but behind a UTF-8 byte order mark, which the program's copy has dropped (#hkv1hgp).
	marked := filepath.Join(directory, "Marked.ts")
	if writeError := os.WriteFile(
		marked,
		append([]byte{0xEF, 0xBB, 0xBF}, "export const beta = 1;\n"...),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	configuration := `{"compilerOptions":{"strict":true,"module":"esnext","target":"esnext","moduleResolution":"bundler"},"include":["**/*.ts"]}`
	if writeError := os.WriteFile(
		filepath.Join(directory, "tsconfig.json"),
		[]byte(configuration),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	var pack *program.ContentPack
	if withPack {
		var openContentPackError error
		pack, openContentPackError = program.OpenContentPack(test.TempDir(), program.PathAnchor{})
		if openContentPackError != nil {
			test.Fatal(openContentPackError)
		}
	}
	graph, buildError := program.Build(
		program.Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory,
			ContentPack: pack},
	)
	if buildError != nil {
		test.Fatal(buildError)
	}
	// Bound, as the speculation requires of a tree before it takes one.
	_, release := graph.Program.GetTypeCheckerForFile(
		test.Context(),
		graph.Program.GetSourceFile(tspath.RootedFilePath(unchanged)),
	)
	release()

	// The edit lands after the program's read: new bytes, and an mtime a second later, so no clock tick can
	// leave its stat equal to the one the pack recorded.
	editedText := "export const alpha = 2;\n"
	if writeError := os.WriteFile(edited, []byte(editedText), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	later := time.Now().Add(time.Second)
	if changeTimesError := os.Chtimes(edited, later, later); changeTimesError != nil {
		test.Fatal(changeTimesError)
	}

	var programs programOffer
	programs.offer(graph)
	formatter := native.Formatter{Options: format_testing.StandardForPrinterTests()}
	transform := func(fileName string, text string, parsed *ast.SourceFile) (string, error) {
		return formatter.FormatParsed(fileName, text, parsed)
	}
	speculation := speculateFormatOn([]string{unchanged, edited, marked}, transform, 1, 2, true, &programs)
	speculation.wait()

	for _, fileName := range []string{unchanged, edited, marked} {
		if sourceFile := graph.Program.GetSourceFile(
			tspath.RootedFilePath(fileName),
		); sourceFile == nil || !sourceFile.IsBound() {
			test.Fatalf(
				"%s is not bound, so the speculation never offered it the program's copy",
				filepath.Base(fileName),
			)
		}
	}
	attempt, kept := speculation.attempts[unchanged]
	if !kept || attempt.formatError != nil || attempt.result.Changed {
		test.Fatalf("the unchanged file was not kept as formatted: kept %v, %+v", kept, attempt)
	}
	// Unsafe: each pointer is only compared, to tell one string's memory from another's, never followed.
	if unsafe.StringData(
		attempt.result.Text,
	) != unsafe.StringData(graph.Program.GetSourceFile(tspath.RootedFilePath(unchanged)).Text()) {
		test.Errorf("the unchanged file's result is not the program's copy, so it was read again")
	}

	if read := speculation.read[edited]; read != editedText {
		test.Errorf("the edited file was formatted from %q, not from the bytes now on disk", read)
	}
	// The marked file is judged on its bytes on disk, mark and all, never on the program's copy without it.
	if read, kept := speculation.read[marked]; kept &&
		read == graph.Program.GetSourceFile(tspath.RootedFilePath(marked)).Text() {
		test.Errorf("the marked file was formatted from the program's copy, which is not the file's bytes")
	}

	keepable := speculation.keepable(nil, graph)
	if _, has := keepable[edited]; has {
		test.Errorf("the edited file's attempt was kept, pairing the walk's findings with formatting of other bytes")
	}
	if _, has := keepable[unchanged]; !has {
		test.Errorf("the unchanged file's attempt was not kept")
	}
}
