package load

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/package_walk"
	"github.com/system-inc/cohere/internal/testing/temporary_links"
)

// A module's root that is a symbolic link is walked where it leads, as go walks one a go.work uses, and each directory
// is named below the link, as go names its packages. A link below the root is followed by neither. The inputs' walk and
// the kept listing's each answer for themselves: a root either stopped at would leave a package added below it unseen.
func TestALinkedModuleRootIsWalkedWhereItLeads(test *testing.T) {
	test.Parallel()
	if runtime.GOOS == "windows" {
		test.Skip("a link needs a privilege on Windows")
	}
	parent, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	for _, directory := range []string{"elsewhere/group/a", "elsewhere/testdata/b", "other/c"} {
		if makeError := os.MkdirAll(filepath.Join(parent, directory), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	linked := filepath.Join(parent, "linked")
	temporary_links.Make(test, filepath.Join(parent, "elsewhere"), linked)
	temporary_links.Make(test, filepath.Join(parent, "other"), filepath.Join(parent, "elsewhere", "below"))
	want := []string{linked, filepath.Join(linked, "group"), filepath.Join(linked, "group", "a")}
	if reachable := reachableDirectories(linked); !slices.Equal(reachable, want) {
		test.Errorf("the inputs name %q below a linked root, want %q", reachable, want)
	}
	if walked, whole := package_walk.Directories(linked); !whole || !slices.Equal(walked, want) {
		test.Errorf("the kept listing's walk of a linked root is %q, whole %t, want %q", walked, whole, want)
	}
}
