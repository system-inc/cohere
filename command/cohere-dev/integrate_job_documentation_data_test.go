//go:build unix

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// The docs data check replays in the next integrate job when nothing it reads changed (#0g9pbgt): a change to a test
// outside the packages it builds and tests replays the first job's pass, while a change to the change log it renders
// runs it again. The replay rides Shackler's road, the runner's shared Go cache folder with no kept cache of the job's
// own, and the change log's run the kept cache's.
func TestTheDocsDataCheckReplaysWhenNothingItReadsChanged(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name     string
		path     string
		contents string
		replayed bool
	}{
		{"a test outside what it builds and tests", filepath.Join("alpha", "alpha_test.go"),
			"package alpha\n\nimport \"testing\"\n\nfunc TestAlphaChanged(test *testing.T) {}\n", true},
		{"the change log it renders", "CHANGELOG.md", "# Changes\n\n- one more\n", false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			kept := []string{integrateJobCacheVariable + "=" + filepath.Join(test.TempDir(), "kept")}
			if row.replayed {
				shared := test.TempDir()
				kept = append(own_go_cache.Environment(nil, shared), runnerSharedCacheVariable+"="+shared)
			}
			worktree := fixture.worktree("a")
			writeFixtureFile(test, filepath.Join(worktree, "internal", "documentation_data", "tools", "generate",
				"main.go"), "package main\n\nfunc main() {}\n")
			writeFixtureFile(test, filepath.Join(worktree, "CHANGELOG.md"), "# Changes\n")
			fixture.git(worktree, "add", ".")
			fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("the docs data's generator and change log"))
			if first := fixture.integrateJob(fixture.merged(), kept...); first.exit != 0 {
				test.Fatalf("the first integrate job exited %d:\n%s", first.exit, first.errors)
			}
			fixture.landedMain()
			writeFixtureFile(test, filepath.Join(worktree, row.path), row.contents)
			fixture.git(worktree, "add", ".")
			fixture.git(worktree, "commit", "-q", "-m", fixtureSubject("a change to "+row.name))
			second := fixture.integrateJob(fixture.merged(), kept...)
			if second.exit != 0 {
				test.Fatalf("the second integrate job exited %d:\n%s", second.exit, second.errors)
			}
			runs := strings.Count(string(readMaybeMissing(test, fixture.goCalls)), "run "+docsDataGenerator+" -check")
			if want := map[bool]int{true: 1, false: 2}[row.replayed]; runs != want {
				test.Errorf("the docs data check ran %d times over the two jobs, want %d:\n%s", runs, want,
					second.errors)
			}
			if said := strings.Contains(second.errors, "skipped docs-data: replayed"); said != row.replayed {
				test.Errorf("the second job's account says the docs data replayed %t, want %t:\n%s", said, row.replayed,
					second.errors)
			}
		})
	}
}
