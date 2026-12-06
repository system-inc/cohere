package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/cache_directory"
)

// handedInvocation is a run handed environment, each "NAME=value" over a copy of this process's with the variable
// taken out, so a value the test's own shell holds decides nothing.
func handedInvocation(environment ...string) *cohereInvocation {
	return newCohereInvocation(ownRunStreams(), nil,
		append(withoutVariable(os.Environ(), cache_directory.Variable), environment...), ProcessStart())
}

// TestAProjectsRunKeepsTheFolderItsParentHanded: one of discovery's children keeps its cache in the folder its parent
// handed it, for its own project's root, and every other root, a nested repository's above all, keeps its own.
func TestAProjectsRunKeepsTheFolderItsParentHanded(test *testing.T) {
	test.Parallel()
	runRoot := test.TempDir()
	project := filepath.Join(runRoot, "swift")
	handed := cache_directory.For(runRoot, "swift")
	invocation := handedInvocation(projectKindVariable+"="+string(projectKindSwiftPackage),
		cache_directory.Variable+"="+handed)
	if takeError := takeHandedCacheDirectory(invocation); takeError != nil {
		test.Fatal(takeError)
	}
	locateHandedCacheRoot(invocation, projectLocation{Root: project}, nil)
	if got := invocation.cacheDirectory(project); got != handed {
		test.Errorf("the project's cache directory is %s, want the handed %s", got, handed)
	}
	library := filepath.Join(project, "Vendor", "Library")
	if got := invocation.cacheDirectory(library); got != cache_directory.For(library, ".") {
		test.Errorf("a nested repository's cache directory is %s, want its own", got)
	}
	if got := invocation.environmentValue(cache_directory.Variable); got != handed {
		test.Errorf("the run gives its children %q, want the handed %s", got, handed)
	}
}

// TestARunThatIsNoProjectsRunDropsAnInheritedFolder: a run from a shell is its own run root, whatever its environment
// says, and gives none of its children the value it inherited.
func TestARunThatIsNoProjectsRunDropsAnInheritedFolder(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	invocation := handedInvocation(cache_directory.Variable + "=" + filepath.Join(test.TempDir(), "elsewhere"))
	if takeError := takeHandedCacheDirectory(invocation); takeError != nil {
		test.Fatal(takeError)
	}
	locateHandedCacheRoot(invocation, projectLocation{Root: root}, nil)
	if got := invocation.cacheDirectory(root); got != cache_directory.For(root, ".") {
		test.Errorf("the run's cache directory is %s, want its root's own", got)
	}
	if got, found := invocation.lookupEnvironment(cache_directory.Variable); found {
		test.Errorf("the run gives its children the inherited %q", got)
	}
}

// TestARelativeHandedFolderIsRefused: a parent that hands a relative folder is refused before the run reads anything,
// never read against the project's working directory.
func TestARelativeHandedFolderIsRefused(test *testing.T) {
	test.Parallel()
	invocation := handedInvocation(projectKindVariable+"="+string(projectKindGoModule),
		cache_directory.Variable+"="+filepath.Join(".cache", "cohere"))
	takeError := takeHandedCacheDirectory(invocation)
	if takeError == nil || !strings.Contains(takeError.Error(), "relative") {
		test.Errorf("a relative handed folder was taken, with %v", takeError)
	}
}

// TestTheRunRootsFolderIgnoresItselfBeforeAProjectsIsMadeInIt: a project's folder below the run root's is made with
// its parents, so the root's own is made first, through Make, and ignores itself even when no project of the run is
// at the root to make it.
func TestTheRunRootsFolderIgnoresItselfBeforeAProjectsIsMadeInIt(test *testing.T) {
	test.Parallel()
	ownInvocation := isolatedInvocation()
	root := test.TempDir()
	makeProjectCacheDirectories(ownInvocation, root, []projectLaunch{{
		project:   discoveredProject{Directory: "swift", Kind: projectKindSwiftPackage},
		arguments: []string{"--no-fix"},
	}})
	if _, statError := os.Stat(cache_directory.For(root, "swift")); statError != nil {
		test.Fatalf("the project's folder was not made: %v", statError)
	}
	contents, readError := os.ReadFile(filepath.Join(cache_directory.For(root, "."), ".gitignore"))
	if readError != nil || string(contents) != cache_directory.IgnoreFileContents {
		test.Errorf("the run root's folder does not ignore itself: %q (%v)", contents, readError)
	}
}
