package go_language

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// savedLongCall is a file whose one call is past the long-line rule's limit and reads an import.
const savedLongCall = "package saved\n\nimport \"strings\"\n\nfunc report(context string, description string, " +
	"first int, second int) {\n}\n\n// Report reports.\nfunc Report() {\n\treport(strings.ToUpper(\"context\"), " +
	"\"the description of what went wrong here, in a sentence, a much longer one than before\", 1, 2)\n}\n"

// Where go list lists the module, as a godebug line in go.mod has it, a save that adds an import can't wrap yet, since
// go list reads the disk, which has no such import. With that save on disk the next one wraps, and so does each after
// it: go list's older answer is never read as the new file's (#xx48xca).
func TestASaveOfANewImportWrapsOnceItIsOnDisk(test *testing.T) {
	test.Parallel()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	writeFixtureFiles(test, root, map[string]string{
		"go.mod":   "module example.com/saved\n\ngo 1.23\n\ngodebug panicnil=1\n",
		"saved.go": "// Package saved is on disk only.\npackage saved\n",
	})
	saved := filepath.Join(root, "saved.go")
	wrapped := "\treport(\n\t\tstrings.ToUpper(\"context\"),\n"

	first := saveRun(test, root, saved, []byte(savedLongCall))
	if strings.Contains(first.text, wrapped) || !strings.Contains(first.said, "the load found type errors") {
		test.Fatalf("the first save wrapped the call or held it for another reason, so go list never read a disk "+
			"without the import, and this proves nothing:\n%s\nstderr:\n%s", first.text, first.said)
	}
	writeFixtureFiles(test, root, map[string]string{"saved.go": first.text})
	for _, name := range []string{"second", "third"} {
		if again := saveRun(test, root, saved, []byte(first.text)); !strings.Contains(again.text, wrapped) {
			test.Errorf("the %s save, with the import on disk, left the long call:\n%s\nstderr:\n%s", name,
				again.text, again.said)
		}
	}
}

// A save formats every file a fixing run formats, to the same bytes, and says nothing of it: one only another platform
// builds, and one the settings place in a package of its own. It loads nothing for either, since no load of the host's
// build holds it and an editor waits on the save (#xx48xca).
func TestASaveFormatsTheFilesTheHostsBuildLeavesOut(test *testing.T) {
	test.Parallel()
	for _, each := range []struct {
		name string
		file string
	}{
		// A system no test runs on, so its file is never the host's.
		{name: "another platform's", file: "saved_plan9.go"},
		{name: "placed", file: filepath.Join("oracles", "rules", "alpha", "oracle.go")},
	} {
		test.Run(each.name, func(test *testing.T) {
			test.Parallel()
			root := copyFixture(test, placedFixture)
			writeFixtureFiles(test, root, map[string]string{"saved_plan9.go": "package placed\n"})
			file := filepath.Join(root, each.file)
			held, readError := os.ReadFile(file)
			if readError != nil {
				test.Fatal(readError)
			}
			buffer := append(held, "\n// Saved is nine.\nfunc  Saved( )  int { return 9 }\n"...)

			saved := saveRun(test, root, file, buffer)
			if !strings.Contains(saved.text, "\nfunc Saved() int { return 9 }\n") || saved.said != "" || saved.loaded {
				test.Errorf("want the buffer formatted, nothing said and nothing loaded, got loaded %t:\n%s\n"+
					"stderr:\n%s", saved.loaded, saved.text, saved.said)
			}
			writeFixtureFiles(test, root, map[string]string{each.file: string(buffer)})
			plainRun(test, root)
			written, writtenError := os.ReadFile(file)
			if writtenError != nil {
				test.Fatal(writtenError)
			}
			if string(written) != saved.text {
				test.Errorf("the save and a fixing run disagree\n--- run\n%s--- save\n%s", written, saved.text)
			}
		})
	}
}
