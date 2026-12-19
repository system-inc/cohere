//go:build cohere_rules

package driver

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every spelling of one project root is one cache (#547dhjz). /tmp and /private/tmp are one directory on macOS,
// as is a project reached through a linked directory, and the cache directory inside the project is the same
// under each. Keyed by the spelled path, a run from the other spelling missed everything and then wrote over
// what the first spelling's next run would read: alternating, every run checked every file.
//
// The spellings here are the fixture's root as made, a symbolic link to it in another temporary directory, and
// the root's resolved target, which on macOS differs from the first, since /var is a link to /private/var. After
// the first run records, each spelling in turn replays. An edit made through the link replays every other file's
// findings, and a replay prints its paths as the replaying run spells the root.
func TestEverySpellingOfTheRootIsOneCache(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("source/debug.ts", "export function stop(): void {\n    debugger;\n}\n")
	fixture.commit()

	link := filepath.Join(test.TempDir(), "linked-project")
	if symlinkError := os.Symlink(fixture.root, link); symlinkError != nil {
		test.Skipf("this filesystem cannot make symbolic links: %v", symlinkError)
	}
	spellings := []string{fixture.root, link}
	if resolved, resolveSymlinksError := filepath.EvalSymlinks(
		fixture.root,
	); resolveSymlinksError == nil && resolved != fixture.root {
		spellings = append(spellings, resolved)
	}

	// Primed from the root as made, as establishHit does: a run over files written this second is not
	// recorded, so the second run is the one that records, and the third replays.
	fixture.runFrom(fixture.root)
	fixture.runFrom(fixture.root)
	if primed := fixture.runFrom(fixture.root); !isRunCacheReplay(primed) {
		test.Fatalf(
			"an unchanged tree did not replay from its own spelling, so nothing below can show another was noticed:\n%s",
			primed,
		)
	}
	for round := range 2 {
		for _, spelling := range append(spellings[1:], spellings[0]) {
			output := fixture.runFrom(spelling)
			if !isRunCacheReplay(output) {
				test.Fatalf(
					"round %d: a run from %s did not replay the run recorded from another spelling of the same root:\n%s",
					round+1,
					spelling,
					output,
				)
			}
			if want := filepath.Join(spelling, "source", "debug.ts"); !strings.Contains(output, want) {
				test.Errorf(
					"round %d: the replay from %s does not print %s, the finding's path as this run spells the root:\n%s",
					round+1,
					spelling,
					want,
					output,
				)
			}
			// At a line's start, where a finding's path is printed: /tmp/x is inside /private/tmp/x.
			for _, other := range spellings {
				printed := regexp.MustCompile(
					`(?m)^` + regexp.QuoteMeta(filepath.Join(other, "source", "debug.ts")+":"),
				)
				if other != spelling && printed.MatchString(output) {
					test.Errorf(
						"round %d: the replay from %s prints the path as %s spells it:\n%s",
						round+1,
						spelling,
						other,
						output,
					)
				}
			}
		}
	}

	// An edit made through the link: the edited file is checked, and the files it leaves alone replay their
	// findings from the entries the other spellings recorded.
	fixture.write("source/a.ts", "// edited through the link\nexport const a: number = 1;\n")
	edited := fixture.runFrom(link)
	if isRunCacheReplay(edited) {
		test.Fatalf("a run after an edit replayed:\n%s", edited)
	}
	replayed := regexp.MustCompile(`(\d+) of (\d+) files replayed from cache`).FindStringSubmatch(edited)
	if replayed == nil || replayed[1] == "0" {
		test.Errorf(
			"after an edit through the link, no file's findings replayed from the entries another spelling recorded:\n%s",
			edited,
		)
	}
	if again := fixture.runFrom(spellings[len(spellings)-1]); !isRunCacheReplay(again) {
		test.Errorf("the run after the link's recorded nothing another spelling could replay:\n%s", again)
	}
}
