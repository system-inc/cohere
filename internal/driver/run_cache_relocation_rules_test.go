//go:build cohere_rules

package driver

import (
	"path/filepath"
	"strings"
	"testing"
)

// newRelocationFixture is the run cache fixture with a binary installed under it and a file with a finding, recorded:
// its third run replays, so its findings are on record under the binary installed there.
func newRelocationFixture(test *testing.T) *runCacheFixture {
	test.Helper()
	fixture := newRunCacheFixture(test)
	fixture.write(fixtureBinary, "an installed build\n")
	fixture.write("source/debug.ts", "export function stop(): void {\n    debugger;\n}\n")
	fixture.commit()
	fixture.runInstalled(fixture.root, "--no-fix")
	fixture.runInstalled(fixture.root, "--no-fix")
	if replayed, _ := fixture.runInstalled(fixture.root, "--no-fix"); !isRunCacheReplay(replayed) {
		test.Fatalf("an unchanged tree did not replay, so its findings may not be on record:\n%s", replayed)
	}
	return fixture
}

// A copy of the project at another path, taken with its cache, replays every file's findings rather than walking
// them: nothing the findings depend on moved but where the project sits, which their key no longer holds. The run is
// still not replayed whole, since its record signs each input by inode, and it says what a run with no cache says,
// spelling paths from the copy. A bare run in the copy fixes the copy's file and leaves the original's alone.
func TestAProjectCopiedWithItsCacheReplaysItsFindings(test *testing.T) {
	test.Parallel()
	fixture := newRelocationFixture(test)
	fixture.write("source/fixable.ts", "export const fixable: number = 1;\ndebugger;\n")
	fixture.commit()
	fixture.runInstalled(fixture.root, "--no-fix")

	copied := filepath.Join(test.TempDir(), "elsewhere", "deeper")
	copyTree(test, fixture.root, copied)

	warm, warmExit := fixture.runInstalled(copied, "--no-fix")
	if isRunCacheReplay(warm) {
		test.Fatalf("a copy replayed the original's run whole, where its inputs are other files:\n%s", warm)
	}
	if !strings.Contains(warm, "files replayed from cache") {
		test.Fatalf("a copy taken with its cache replayed no file's findings:\n%s", warm)
	}
	if strings.Contains(warm, fixture.root) {
		test.Errorf("a copy's run names the original's root:\n%s", warm)
	}
	cold, coldExit := fixture.runInstalled(copied, "--no-fix", "--no-cache")
	if librarySetsFindings(warm) != librarySetsFindings(cold) || warmExit != coldExit {
		test.Fatalf("a copy's warm run disagrees with a run with no cache:\n--- warm\n%s\n--- cold\n%s", warm, cold)
	}
	if !strings.Contains(librarySetsFindings(warm), "debug.ts") {
		test.Errorf("a copy's run does not report debug.ts's finding, so the comparison above compared nothing:\n%s",
			warm)
	}

	fixture.runInstalled(copied)
	if fixed := readForTest(test, filepath.Join(copied, "source", "fixable.ts")); strings.Contains(fixed, "debugger") {
		test.Errorf("a bare run in the copy did not fix the copy's file:\n%s", fixed)
	}
	if original := readForTest(test, filepath.Join(fixture.root, "source", "fixable.ts")); !strings.Contains(
		original,
		"debugger",
	) {
		test.Errorf("a bare run in the copy changed the original's file:\n%s", original)
	}
}
