package rule

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"weak"

	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
	"github.com/system-inc/cohere/internal/testing/collected_memory"
)

// What one program's design system read survives another program asking for its own. "Not loaded" has to
// mean no rule asked on this program, because the findings cache records a program whose design system was
// never loaded as independent of every stylesheet. When this was one slot, a second program took it and the
// first then read as never loaded (#35nqkwc, @system_cohere_lint's review).
func TestDesignSystemReadsAreKeptPerProgram(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	theme := filepath.Join(directory, "theme.css")
	if writeError := os.WriteFile(theme, []byte("@theme {}\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	first, second, neither := &compiler.Program{}, &compiler.Program{}, &compiler.Program{}

	firstRecorder := NewRecordingFileSystem(osvfs.FS())
	recordDesignSystemFileSystem(first, firstRecorder)
	firstRecorder.ReadFile(tspath.RootedFilePath(theme))
	secondRecorder := NewRecordingFileSystem(osvfs.FS())
	recordDesignSystemFileSystem(second, secondRecorder)
	secondRecorder.FileExists(tspath.RootedFilePath(filepath.Join(directory, "missing.css")))

	reads, loaded := DesignSystemReads(first)
	if !loaded || len(reads) != 1 || reads[0].Path != theme || reads[0].Kinds != FileThere {
		test.Errorf(
			"the first program's reads after a second program asked: %v, loaded %v; want theme.css present",
			reads,
			loaded,
		)
	}
	reads, loaded = DesignSystemReads(second)
	if !loaded || len(reads) != 1 || reads[0].Kinds&FileThere != 0 {
		test.Errorf("the second program's reads: %v, loaded %v; want missing.css absent", reads, loaded)
	}
	if reads, loaded := DesignSystemReads(neither); loaded || len(reads) != 0 {
		test.Errorf("a program that never asked reads as loaded: %v", reads)
	}
	runtime.KeepAlive(first)
	runtime.KeepAlive(second)
}

// A path one load found missing and the next found there has no one state every finding was made under, and neither has
// a file whose text two loads were given differently, so a key over either is refused. Kept as the later load found it,
// a finding made under the earlier one replayed as if it had been made under this (#p6en9km's reviewer).
func TestDesignSystemReadsJoinEveryLoadsAnswers(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	write := func(name string, contents string) {
		if writeError := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	program := &compiler.Program{}
	load := func() {
		recorder := NewRecordingFileSystem(osvfs.FS())
		recordDesignSystemFileSystem(program, recorder)
		for _, name := range []string{"theme.css", "saved.css"} {
			recorder.ReadFile(tspath.RootedFilePath(filepath.Join(directory, name)))
		}
		recorder.FileExists(tspath.RootedFilePath(filepath.Join(directory, "late.css")))
	}
	write("theme.css", "@theme {}\n")
	write("saved.css", "@theme {}\n")
	load()
	write("saved.css", "@theme[]\n\n")
	write("late.css", "@theme {}\n")
	load()
	reads, _ := DesignSystemReads(program)
	var got []string
	for _, read := range reads {
		got = append(got, fmt.Sprintf("%s %03b", filepath.Base(read.Path), read.Kinds))
	}
	if want := []string{"late.css 000", "saved.css 000", "theme.css 010"}; !slices.Equal(got, want) {
		test.Errorf("two loads read %q, want %q", got, want)
	}
	runtime.KeepAlive(program)
}

// An entry does not keep its program alive, and an entry whose program is gone is swept on the next
// registration, so a test process that builds thousands of programs does not hold them all.
func TestDesignSystemReadsDoNotHoldTheirProgram(test *testing.T) {
	test.Parallel()
	gone := weak.Make(func() *compiler.Program {
		program := &compiler.Program{}
		recordDesignSystemFileSystem(program, NewRecordingFileSystem(osvfs.FS()))
		return program
	}())
	if !collected_memory.IsLetGo(func() bool { return gone.Value() == nil }) {
		test.Fatal("a program held only by its design system entry was not collected")
	}
	kept := &compiler.Program{}
	recordDesignSystemFileSystem(kept, NewRecordingFileSystem(osvfs.FS()))
	designSystemRecordings.Lock()
	_, stillThere := designSystemRecordings.byProgram[gone]
	designSystemRecordings.Unlock()
	if stillThere {
		test.Error("the entry of a collected program was not swept by the next registration")
	}
	runtime.KeepAlive(kept)
}
