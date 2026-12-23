package edit

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Atomicity is the one guard whose absence is invisible in a single-threaded test: writing in place
// produces the same final bytes as temp-plus-rename, so every assertion about the result passes
// either way. The difference only appears to a concurrent reader, which is exactly the situation
// this repo is in: several agents editing one tree, where a half-written file failing to build and
// then healing two minutes later was observed rather than imagined.
//
// So the test reads the file continuously while it is rewritten, and asserts that every read saw a
// complete version. An in-place write fails this: os.WriteFile truncates and then fills, so a
// reader landing in that window sees a prefix, or nothing.
//
// Confirmed to fail: replacing WriteAtomically's body with os.WriteFile makes this test report
// torn reads. That mutation passes every other test in this package, which is why this one exists.
func TestConcurrentReadersNeverSeeAPartialFile(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	fileName := filepath.Join(directory, "contended.ts")

	// Large enough that a non-atomic write cannot complete between two reads. A small file is
	// written in one syscall on most systems and would hide the defect.
	oldBody := strings.Repeat("const alpha = 'old';\n", 4000)
	newBody := strings.Repeat("const alpha = 'new';\n", 4000)

	if writeError := os.WriteFile(fileName, []byte(oldBody), 0o644); writeError != nil {
		test.Fatal(writeError)
	}

	stop := make(chan struct{})
	var waitGroup sync.WaitGroup
	var mutex sync.Mutex
	torn := []string{}

	// Several readers, because one reader polling is unlikely to land inside a narrow window.
	for reader := range 4 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				contents, readError := os.ReadFile(fileName)
				if readError != nil {
					mutex.Lock()
					torn = append(torn, "reader "+string(rune('a'+reader))+": "+readError.Error())
					mutex.Unlock()
					continue
				}
				text := string(contents)
				// A complete file is exactly one of the two versions. Anything else (a prefix, a
				// mixture, an empty file) is a partial write reaching a reader.
				if text != oldBody && text != newBody {
					mutex.Lock()
					torn = append(torn, describeTear(text, len(oldBody)))
					mutex.Unlock()
				}
			}
		}()
	}

	// Rewrite repeatedly while the readers run, alternating so both directions are exercised.
	for round := range 40 {
		held, body := oldBody, newBody
		if round%2 == 1 {
			held, body = newBody, oldBody
		}
		if writeAtomicallyError := WriteAtomically(
			rootOf(test, fileName),
			fileName,
			held,
			body,
		); writeAtomicallyError != nil {
			close(stop)
			waitGroup.Wait()
			test.Fatalf("write failed on round %d: %v", round, writeAtomicallyError)
		}
	}

	close(stop)
	waitGroup.Wait()

	if len(torn) > 0 {
		shown := torn
		if len(shown) > 5 {
			shown = shown[:5]
		}
		test.Fatalf("%d readers saw a partial file (writes are not atomic):\n  %s",
			len(torn), strings.Join(shown, "\n  "))
	}
}

// describeTear summarizes a partial read without dumping eighty kilobytes into the failure output.
func describeTear(text string, expectedLength int) string {
	switch {
	case len(text) == 0:
		return "read an empty file"
	case len(text) < expectedLength:
		return "read a truncated file: " + itoa(len(text)) + " of " + itoa(expectedLength) + " bytes"
	default:
		return "read a file of unexpected length: " + itoa(len(text))
	}
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := []byte{}
	remaining := value
	for remaining > 0 {
		digits = append([]byte{byte('0' + remaining%10)}, digits...)
		remaining /= 10
	}
	return string(digits)
}

// The temp file must be created beside the target rather than in the system temp directory. A
// rename across filesystems is not atomic (it degrades to copy-and-delete), so a temp file on
// another device silently removes the guarantee this function exists to provide.
//
// The target's name is as long as a file name may be, so the longer temp name built from it is refused
// wherever it is created, and the error names the path the write tried. That shows where the temp file
// goes without having to catch it there. A folder that refuses new files would not do: root and Windows
// create files in it anyway.
//
// Confirmed to fail: a write straight to the target succeeds, and a temp file in os.TempDir is named by
// the error in that folder.
func TestTemporaryFileIsCreatedBesideTheTarget(test *testing.T) {
	test.Parallel()
	// The error names the real path, so every symbolic link above the folder is resolved here too.
	directory, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	nested := filepath.Join(directory, "nested")
	if createDirectoryError := os.Mkdir(nested, 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	// 255 characters, the longest name the usual file systems of Linux, macOS and Windows hold.
	longestName := strings.Repeat("a", 252) + ".ts"
	fileName := filepath.Join(nested, longestName)
	original := "const a = 1;\n"
	if writeError := os.WriteFile(fileName, []byte(original), 0o644); writeError != nil {
		test.Fatal(writeError)
	}

	writeAtomicallyError := WriteAtomically(rootOf(test, fileName), fileName, original, "const a = 2;\n")
	if writeAtomicallyError == nil {
		test.Fatal("the write succeeded though its temp file's name is too long, so no temp file was beside the target")
	}
	var pathError *os.PathError
	if !errors.As(writeAtomicallyError, &pathError) {
		test.Fatalf("the write failed somewhere other than creating its temp file: %v", writeAtomicallyError)
	}
	if filepath.Dir(pathError.Path) != nested ||
		!strings.HasPrefix(filepath.Base(pathError.Path), "."+longestName+".cohere-") {
		test.Fatalf("the temp file was not created beside the target in %s: %v", nested, writeAtomicallyError)
	}
	contents, readError := os.ReadFile(fileName)
	if readError != nil {
		test.Fatal(readError)
	}
	if string(contents) != original {
		test.Fatalf("a write that failed changed the target to %q", contents)
	}
}

// A write that succeeds leaves the target with its new text and no temp file beside it.
func TestNoTemporaryFileSurvivesAWrite(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	fileName := filepath.Join(directory, "target.ts")
	if writeError := os.WriteFile(fileName, []byte("const a = 1;\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if writeAtomicallyError := WriteAtomically(
		rootOf(test, fileName),
		fileName,
		"const a = 1;\n",
		"const a = 2;\n",
	); writeAtomicallyError != nil {
		test.Fatal(writeAtomicallyError)
	}

	contents, readError := os.ReadFile(fileName)
	if readError != nil {
		test.Fatal(readError)
	}
	if string(contents) != "const a = 2;\n" {
		test.Fatalf("the target holds %q after the write", contents)
	}
	entries, readDirectoryError := os.ReadDir(directory)
	if readDirectoryError != nil {
		test.Fatal(readDirectoryError)
	}
	for _, entry := range entries {
		if entry.Name() != "target.ts" {
			test.Fatalf("a temp file survived the write: %s", entry.Name())
		}
	}
}

// A write into a directory that does not exist must fail loudly rather than silently doing nothing.
func TestWriteIntoAMissingDirectoryFails(test *testing.T) {
	test.Parallel()
	missing := filepath.Join(test.TempDir(), "absent", "target.ts")
	if writeAtomicallyError := WriteAtomically(
		rootOf(test, filepath.Dir(missing)),
		missing,
		"",
		"const a = 1;\n",
	); writeAtomicallyError == nil {
		test.Fatalf("expected an error writing into a directory that does not exist")
	}
}

// The parse guard must only judge files the TypeScript parser owns.
//
// The guard is a TypeScript parser, so it answers a question about TypeScript. Pointed at css, json
// or markdown it reports TS1128 and TS1434 and refuses the file, which is a correct answer to a
// question nobody asked: those files are not malformed, they are not TypeScript.
//
// This was live rather than theoretical. When the format phase's universe became the working tree
// rather than the type graph, five files in a six-file fixture came back "could not be processed"
// with TypeScript syntax errors against css, json and markdown. Before that split every file
// reaching this package was TypeScript by construction, so the guard's scope was adequate by
// accident, in exactly the way the type graph was an adequate format universe by accident.
func TestTheParseGuardOnlyJudgesTypeScript(test *testing.T) {
	test.Parallel()
	// Real content in each language, none of which is valid TypeScript.
	for _, testCase := range []struct{ fileName, text string }{
		{"styles.css", ".foo{color:red;background:blue}\n"},
		{"data.json", "{\"b\":2, \"a\":1}\n"},
		{"notes.md", "# heading\n\nsome text\n"},
		{"config.yaml", "key: value\nlist:\n  - one\n"},
	} {
		if parses, reason := Parses(testCase.fileName, testCase.text); !parses {
			test.Fatalf("%s was refused by a TypeScript parser: %s", testCase.fileName, reason)
		}
	}
}

// And the guard must still fire on the languages it does own, or scoping it would have disabled it.
//
// This is the half that makes the change safe rather than merely permissive: a broken .ts is still
// refused, so the discipline that lets autofix write to source at all is intact.
func TestTheParseGuardStillFiresOnTypeScript(test *testing.T) {
	test.Parallel()
	for _, fileName := range []string{"a.ts", "b.tsx", "c.js", "d.jsx", "e.mjs", "f.cjs", "g.mts", "h.cts"} {
		if parses, _ := Parses(fileName, "export function alpha( {\n"); parses {
			test.Fatalf("%s: a broken file was accepted, so the guard is off for a language it owns", fileName)
		}
	}
}

// TypeScriptParsable must discriminate, not merely answer. A predicate that said yes to everything
// would restore the bug; one that said no to everything would disable the guard entirely.
func TestTypeScriptParsableDiscriminates(test *testing.T) {
	test.Parallel()
	for _, fileName := range []string{"a.ts", "b.tsx", "c.js", "d.mjs"} {
		if !TypeScriptParsable(fileName) {
			test.Fatalf("%s is TypeScript-family and was not recognized", fileName)
		}
	}
	for _, fileName := range []string{"a.css", "b.json", "c.md", "d.yaml", "Makefile", "e.rb"} {
		if TypeScriptParsable(fileName) {
			test.Fatalf("%s is not TypeScript-family and was claimed", fileName)
		}
	}
}

// An Adamic `.a` file is TypeScript to the guard (#6mhafvb): it is parsable, valid TypeScript in it parses, and
// a broken one is refused with a reason, which is the refusal that lets autofix write a `.a` at all. Dropping
// source_name.TreatedAs from TypeScriptParsable passes the broken text through unguarded, and this fails.
func TestTheParseGuardJudgesAnAdamicFileAsTypeScript(test *testing.T) {
	test.Parallel()
	if !TypeScriptParsable("/repo/geometry.a") {
		test.Fatal("an Adamic .a file is not TypeScript to the guard")
	}
	if parses, reason := Parses(
		"/repo/geometry.a",
		"const widened = <number>value;\nexport const area = (width: number): number => width;\n",
	); !parses {
		test.Fatalf("valid TypeScript in a .a file was refused: %s", reason)
	}
	parses, reason := Parses("/repo/geometry.a", "export function alpha( {\n")
	if parses || reason == "" {
		test.Fatalf("a broken .a file was accepted (reason %q), so the guard is off for it", reason)
	}
}
