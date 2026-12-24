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
	if !loaded || len(reads) != 1 || reads[0].Path != theme || !reads[0].Present {
		test.Errorf(
			"the first program's reads after a second program asked: %v, loaded %v; want theme.css present",
			reads,
			loaded,
		)
	}
	reads, loaded = DesignSystemReads(second)
	if !loaded || len(reads) != 1 || reads[0].Present {
		test.Errorf("the second program's reads: %v, loaded %v; want missing.css absent", reads, loaded)
	}
	if reads, loaded := DesignSystemReads(neither); loaded || len(reads) != 0 {
		test.Errorf("a program that never asked reads as loaded: %v", reads)
	}
	runtime.KeepAlive(first)
	runtime.KeepAlive(second)
}

// A path one load found missing and the next found there is handed back both ways, and one both found alike once, so a
// key over them sees that no one state of the path is what every finding was made under. Kept as there alone, a finding
// made while it was missing replayed as if it had been read (#p6en9km's reviewer).
func TestDesignSystemReadsKeepAPathThatAppearedBetweenTwoLoads(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	theme, late := filepath.Join(directory, "theme.css"), filepath.Join(directory, "late.css")
	write := func(path string) {
		if writeError := os.WriteFile(path, []byte("@theme {}\n"), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	program := &compiler.Program{}
	load := func() {
		recorder := NewRecordingFileSystem(osvfs.FS())
		recordDesignSystemFileSystem(program, recorder)
		recorder.ReadFile(tspath.RootedFilePath(theme))
		recorder.FileExists(tspath.RootedFilePath(late))
	}
	write(theme)
	load()
	write(late)
	load()
	reads, _ := DesignSystemReads(program)
	var got []string
	for _, read := range reads {
		got = append(got, fmt.Sprintf("%s %t", filepath.Base(read.Path), read.Present))
	}
	if want := []string{"late.css false", "late.css true", "theme.css true"}; !slices.Equal(got, want) {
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
