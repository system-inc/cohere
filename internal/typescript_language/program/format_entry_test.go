package program_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// Each part of a signature is asked. The inode is the only one that tells two files of one size written in the same
// tick of a coarse clock, as a script writes a folder of them, when a link that led to one is pointed at the other.
func TestASignatureHoldsOnlyWhileEveryPartOfItDoes(test *testing.T) {
	test.Parallel()
	path := filepath.Join(test.TempDir(), "index.ts")
	if writeError := os.WriteFile(path, []byte("export const index = 1;\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	information, statError := os.Stat(path)
	if statError != nil {
		test.Fatal(statError)
	}
	unsigned := program.FormatEntry{Sum: "sum", Options: "options"}
	signed := unsigned.Signed(path, information)
	if !signed.IsSignedAs(path, information) {
		test.Fatalf("an untouched file is not the one signed: %+v", signed)
	}
	if signed.Sum != unsigned.Sum || signed.Options != unsigned.Options {
		test.Errorf("signing changed what the entry says of the text: %+v", signed)
	}
	for name, change := range map[string]func(*program.FormatEntry){
		"no signature":           func(entry *program.FormatEntry) { *entry = unsigned },
		"another size":           func(entry *program.FormatEntry) { entry.Size++ },
		"another time":           func(entry *program.FormatEntry) { entry.ModifiedNanoseconds-- },
		"another change time":    func(entry *program.FormatEntry) { entry.ChangedNanoseconds-- },
		"another file, by inode": func(entry *program.FormatEntry) { entry.Inode++ },
	} {
		entry := signed
		change(&entry)
		if entry.IsSignedAs(path, information) {
			test.Errorf("%s: the file is still taken for the one signed", name)
		}
	}
}

// A file put in place a moment ago has moved a moment ago, however old its modification time says it is, so a run knows
// not to sign it yet.
func TestAFileWithItsOldTimePutBackHasMovedJustNow(test *testing.T) {
	test.Parallel()
	path := filepath.Join(test.TempDir(), "index.ts")
	if writeError := os.WriteFile(path, []byte("export const index = 1;\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	written, statError := os.Stat(path)
	if statError != nil {
		test.Fatal(statError)
	}
	old := written.ModTime().Add(-time.Hour)
	if changeTimesError := os.Chtimes(path, old, old); changeTimesError != nil {
		test.Fatal(changeTimesError)
	}
	information, statError := os.Stat(path)
	if statError != nil {
		test.Fatal(statError)
	}
	if moved := (program.FormatEntry{}).Signed(path, information).LastMoved(); moved.Before(written.ModTime()) {
		test.Errorf("a file written at %v is said to have moved last at %v", written.ModTime(), moved)
	}
}
