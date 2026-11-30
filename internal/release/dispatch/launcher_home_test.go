package dispatch

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// cohereLauncherLine is command/c's assignment of the launcher it runs, relative to the module.
var cohereLauncherLine = regexp.MustCompile(`(?m)^dispatcher="\$\{module\}/([^"]+)"$`)

// TestTheInstalledLauncherLivesOutsideTheCache holds command/c to a launcher no cache deletion removes. Deleting
// `.cache/cohere/` is always a correct answer to anything strange, and on 2026-10-06 it uninstalled cohere, because
// the launcher c and `~/.local/bin/cohere` ran was built inside it (#68ejz73).
func TestTheInstalledLauncherLivesOutsideTheCache(test *testing.T) {
	test.Parallel()

	script, readError := os.ReadFile(filepath.Join("..", "..", "..", "command", "c"))
	if readError != nil {
		test.Fatalf("reading command/c: %v", readError)
	}
	matches := cohereLauncherLine.FindAllSubmatch(script, -1)
	if len(matches) != 1 {
		test.Fatalf("command/c assigns its launcher %d times, expected once as dispatcher=\"${module}/<path>\"",
			len(matches))
	}
	// Pinned where the install commands in `CONTRIBUTING.md` build it and where ~/.local/bin/cohere links, so the
	// three can't drift apart.
	if string(matches[0][1]) != ".build/cohere-dispatch" {
		test.Fatalf("command/c runs the launcher at %s, where CONTRIBUTING.md installs it at .build/cohere-dispatch",
			matches[0][1])
	}
	launcher := filepath.FromSlash(string(matches[0][1]))

	module := filepath.FromSlash("/module")
	cache := DefaultPaths(module).CacheDirectory
	relative, relativeError := filepath.Rel(filepath.Dir(cache), filepath.Join(module, launcher))
	if relativeError != nil {
		test.Fatal(relativeError)
	}
	// The cache's parent, not the cache itself, so a launcher anywhere under `.cache/` is refused, not only under
	// cohere's own directory there.
	if relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		test.Fatalf("command/c runs the launcher at %s, inside %s, so deleting the cache uninstalls cohere", launcher,
			filepath.Dir(cache))
	}
}
