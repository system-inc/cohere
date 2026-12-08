package load

import (
	"os"
	"path/filepath"
	"testing"
)

// A test process's reads of the Go installation keep only what succeeded (#s3c3fwf): a directory that could not be
// read is read again when next asked, so a passing error, as with too many files open at once, lasts one read, never
// the process, and once it reads it is read no more. A run's own reads keep the failure for the run, as ever.
func TestTheToolchainsReadsKeepOnlyWhatSucceeded(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	missing := filepath.Join(root, "src", "missing")
	toolchain := NewToolchainReads(root)
	shared := NewSharedReadsOver(toolchain)
	own := NewSharedReads()
	for range 2 {
		if _, readError := shared.readDirectory(missing); readError == nil {
			test.Fatalf("%s read before it was made", missing)
		}
	}
	if _, readError := own.readDirectory(missing); readError == nil {
		test.Fatalf("%s read before it was made", missing)
	}
	if makeError := os.MkdirAll(missing, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	for range 2 {
		if _, readError := shared.readDirectory(missing); readError != nil {
			test.Fatalf("%s, made, did not read: %v", missing, readError)
		}
	}
	if reads := toolchain.DiskReads()[ToolchainRead{Kind: DirectoryRead, Path: missing}]; reads != 3 {
		test.Errorf("%s was read from the disk %d times, want 3: twice failing and once made", missing, reads)
	}
	if _, readError := own.readDirectory(missing); readError == nil {
		test.Errorf("a run's own reads read %s again, where they keep its failure for the run", missing)
	}
}

// A run reads only the Go installation's paths through the process's reads, and never a file it holds: a directory
// outside the installation is the run's alone, and a held file below it reads from its held bytes, which the
// process's reads never see, so they hold no read of one run.
func TestARunReadsOnlyTheInstallationsUnheldPathsThroughTheToolchains(test *testing.T) {
	test.Parallel()
	root := filepath.Join(test.TempDir(), "goroot")
	outside := test.TempDir()
	held := filepath.Join(root, "src", "held.s")
	unheld := filepath.Join(root, "src", "unheld.s")
	if makeError := os.MkdirAll(filepath.Dir(held), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	for _, file := range []string{held, unheld} {
		if writeError := os.WriteFile(file, []byte("TEXT ·disk(SB),0,$0\n"), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	toolchain := NewToolchainReads(root)
	shared := NewSharedReadsOver(toolchain)
	holding := Held(func(file string) ([]byte, bool) { return []byte("TEXT ·held(SB),0,$0\n"), file == held })
	for _, file := range []string{held, unheld} {
		reader, openError := shared.openFile(holding)(file)
		if openError != nil {
			test.Fatal(openError)
		}
		if _, readError := readAllAndClose(reader); readError != nil {
			test.Fatal(readError)
		}
	}
	if _, readError := shared.readDirectory(outside); readError != nil {
		test.Fatal(readError)
	}
	reads := toolchain.DiskReads()
	if reads[ToolchainRead{Kind: HeadRead, Path: unheld}] != 1 ||
		reads[ToolchainRead{Kind: HeadRead, Path: held}] != 0 {
		test.Errorf("the toolchain's reads read %v, want %s's head alone, never the held %s", reads, unheld, held)
	}
	if reads[ToolchainRead{Kind: DirectoryRead, Path: outside}] != 0 || shared.directories[outside] == nil {
		test.Errorf("%s, outside the installation, was not the run's own read", outside)
	}
	if shared.toolchain.reads.files[held] != nil {
		test.Errorf("the toolchain's reads hold %s, which the run holds", held)
	}
}
