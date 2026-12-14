package go_language

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rules"
)

// Two runs of one test process read the Go installation once (#s3c3fwf): the second run reads from the disk no
// directory, file head or Go file header of the installation that the first run read, since both read it through the
// process's reads of it. A run reading through reads of its own leaves the process's empty, and a test binary's
// hundreds of runs each read half the standard library again. A path's links and kind are left out of the count: a
// path the installation lacks, which go/build asks after, is no read that succeeded, so it is asked again.
func TestTwoRunsReadTheGoInstallationOnce(test *testing.T) {
	test.Parallel()
	// Reads of this test's own, at the process's root, so no other test's run reads through them between the two.
	toolchain := load.NewToolchainReads(testsToolchainReads.Root())
	root := copyFixture(test, standardLibraryFixture)
	source := standardLibrarySource{toolchainReads: toolchain}
	runWith(test, root, source, rules.All(), "--no-cache")
	first := toolchain.DiskReads()
	runWith(test, root, source, rules.All(), "--no-cache")
	second := toolchain.DiskReads()

	counted := map[load.ToolchainReadKind]int{}
	for read, count := range first {
		if read.Kind == load.LinksRead || read.Kind == load.KindRead {
			continue
		}
		counted[read.Kind]++
		if second[read] != count {
			test.Errorf("the second run read %s's %s from the disk %d times after the first run's %d", read.Path,
				read.Kind, second[read]-count, count)
		}
	}
	for _, kind := range []load.ToolchainReadKind{load.DirectoryRead, load.HeaderRead} {
		if counted[kind] == 0 {
			test.Errorf("the first run read no %s of the Go installation through the process's reads", kind)
		}
	}
}

// A load that shares none of its run's reads, the rename's, run twice in one test process, reads each Go file of the Go
// installation from the disk once (#s3c3fwf): it reads every path there through the process's reads, its head kept
// once for every load, and every other path from the disk as a load with no reads does. A reader that reads on past a
// file's head takes the rest the first such reader kept.
func TestALoadSharingNoReadsReadsTheGoInstallationsFilesOnce(test *testing.T) {
	test.Parallel()
	toolchain := load.NewToolchainReads(testsToolchainReads.Root())
	root := copyFixture(test, standardLibraryFixture)
	loadOnce := func() map[load.ToolchainRead]int64 {
		test.Helper()
		_, loadError := load.PackagesWithRootSyntax(root, []string{"./..."}, []string{"GOWORK=off"}, nil, nil,
			toolchain)
		if loadError != nil {
			test.Fatal(loadError)
		}
		return toolchain.DiskReads()
	}
	first := loadOnce()
	second := loadOnce()
	goFiles := 0
	for read, count := range first {
		if read.Kind != load.HeadRead && read.Kind != load.DirectoryRead && read.Kind != load.RestRead {
			continue
		}
		if read.Kind == load.HeadRead && strings.HasSuffix(read.Path, ".go") {
			goFiles++
		}
		if second[read] != count {
			test.Errorf("the second load read %s's %s from the disk %d times after the first load's %d", read.Path,
				read.Kind, second[read]-count, count)
		}
	}
	if goFiles == 0 {
		test.Error("the first load read no Go file of the Go installation through the process's reads")
	}
}
