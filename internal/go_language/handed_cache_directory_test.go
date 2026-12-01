package go_language

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/cache_directory"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/rules"
)

// TestARunKeepsItsStoreInTheFolderTheFrontDoorHanded: a run the front door handed a folder keeps its store there, in
// the run root's folder (#f2dnhaz), and makes no `.cache` in its own root; a run handed none keeps it in its root's
// own.
func TestARunKeepsItsStoreInTheFolderTheFrontDoorHanded(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, filepath.Join("testdata", "clean"))
	handed := cache_directory.For(test.TempDir(), "module")
	timelineRun(test, root, 1, func(request *invocation) { request.handedCacheDirectory = handed }, exitClean,
		"--no-fix")
	if entries, readError := os.ReadDir(filepath.Join(handed, "go")); readError != nil || len(entries) == 0 {
		test.Errorf("the run kept no store in the handed folder %s (%v)", handed, readError)
	}
	if _, statError := os.Stat(filepath.Join(root, ".cache")); !os.IsNotExist(statError) {
		test.Errorf("a run handed a folder made its root's own .cache (%v)", statError)
	}

	unhanded := copyFixture(test, filepath.Join("testdata", "clean"))
	timelineRun(test, unhanded, 1, nil, exitClean, "--no-fix")
	if listing := storeListing(test, unhanded); len(listing) == 0 {
		test.Error("a run handed no folder kept no store in its root's own")
	}
}

// TestARunReadsTheFolderTheFrontDoorHandedFromItsEnvironment: the front door hands the folder in
// cache_directory.Variable, and the run reads it there (runOverlapping), so a module below the run root keeps its
// store in the root's folder rather than splitting its cache under its own `.cache` again (#f2dnhaz). The test above
// sets the folder on the request, which a run that never read the variable would pass.
//
// Not parallel: it sets the variable the run reads with test.Setenv, which a parallel test refuses.
func TestARunReadsTheFolderTheFrontDoorHandedFromItsEnvironment(test *testing.T) {
	root := copyFixture(test, filepath.Join("testdata", "clean"))
	handed := cache_directory.For(test.TempDir(), "module")
	test.Setenv(cache_directory.Variable, handed)
	var standardError bytes.Buffer
	exitCode := runWithStandardLibrary(
		[]string{"--contract", fmt.Sprint(contract.Version), "--root", root, "--no-fix"},
		io.Discard, &standardError, rules.All(), nil, standardLibrarySource{systemCacheRoot: test.TempDir()})
	if exitCode != exitClean {
		test.Fatalf("the run exited %d, want %d:\n%s", exitCode, exitClean, standardError.String())
	}
	if entries, readError := os.ReadDir(filepath.Join(handed, "go")); readError != nil || len(entries) == 0 {
		test.Errorf("the run kept no store in the folder its environment handed, %s (%v)", handed, readError)
	}
	if _, statError := os.Stat(filepath.Join(root, ".cache")); !os.IsNotExist(statError) {
		test.Errorf("a run handed a folder in its environment made its root's own .cache (%v)", statError)
	}
}

// TestARelativeHandedFolderRefusesTheRun: the front door hands an absolute folder, so a relative one is its bug, and
// the run refuses before its first record rather than keep a store under whatever directory it was started in.
//
// Not parallel: it sets the variable the run reads with test.Setenv, which a parallel test refuses.
func TestARelativeHandedFolderRefusesTheRun(test *testing.T) {
	root := copyFixture(test, filepath.Join("testdata", "clean"))
	test.Setenv(cache_directory.Variable, filepath.Join(".cache", "cohere"))
	var standardError bytes.Buffer
	exitCode := runWithStandardLibrary(
		[]string{"--contract", fmt.Sprint(contract.Version), "--root", root, "--no-fix"},
		io.Discard, &standardError, rules.All(), nil, standardLibrarySource{systemCacheRoot: test.TempDir()})
	if exitCode != exitRefused || !strings.Contains(standardError.String(), "relative") {
		test.Errorf("the run exited %d, want %d refusing the relative folder:\n%s", exitCode, exitRefused,
			standardError.String())
	}
}
