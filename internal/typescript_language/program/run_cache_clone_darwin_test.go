package program_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// A folder, a file or a link cloned into a folder a run listed is noticed by the next. macOS clones a whole folder in
// one call, as Bun installs a package, and the folder it lands in keeps both of its times (#ajc7hxw). On a disk where
// the times move, the test passes for that and says so.
func TestAFolderClonedIntoAListedOneIsNoticed(test *testing.T) {
	test.Parallel()
	timesHeld := false
	for _, name := range []string{"folder", "folder/index.ts", "link"} {
		tree := newRunCacheTree(test)
		writeFile(test, filepath.Join(tree.root, "from", "folder", "index.ts"), "export const wrong: string = 1;\n")
		if linkError := os.Symlink("folder", filepath.Join(tree.root, "from", "link")); linkError != nil {
			test.Fatal(linkError)
		}
		cache := tree.record(test)
		before, statError := os.Stat(tree.subdir)
		if statError != nil {
			test.Fatal(statError)
		}
		into := filepath.Join(tree.subdir, "cloned")
		cloneError := unix.Clonefile(filepath.Join(tree.root, "from", name), into, unix.CLONE_NOFOLLOW)
		if errors.Is(cloneError, unix.ENOTSUP) {
			test.Skip("this disk clones nothing")
		}
		// A landing runs its tests in a sandbox that refuses a clone. TestAFolderWhoseSizeAloneMovedIsNoticed holds
		// there what one leaves behind.
		if errors.Is(cloneError, unix.EPERM) {
			test.Skip("the sandbox this runs in allows no clone")
		}
		if cloneError != nil {
			test.Fatal(cloneError)
		}
		after, statError := os.Stat(tree.subdir)
		if statError != nil {
			test.Fatal(statError)
		}
		timesHeld = timesHeld || after.ModTime().Equal(before.ModTime())
		if checkError := cache.Check(tree.key); !errors.Is(checkError, program.ErrorRunCacheMiss) {
			test.Errorf("%s cloned into a listed folder is not noticed: %v", name, checkError)
		}
	}
	if !timesHeld {
		test.Log("every clone moved its folder's times here, so the size alone was not what told")
	}
}
