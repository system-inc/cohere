package go_language

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/rules"
)

// A run that renamed finds what a fresh run without a cache finds over the tree it left (#2w1kt0r), though its findings
// cache holds every package as it was before the rename: a run that fixes nothing fills the cache first, the run that
// renames restores from it what the rename left alone, and a run under `--no-cache` over the same tree is the answer
// both must give. An entry of the bytes the rename replaced would show as a finding that names the old name, or stands
// on its old line.
func TestARunThatRenamedFindsWhatAFreshRunFinds(test *testing.T) {
	test.Parallel()
	for _, fixture := range []string{"rename", "rename-platforms", "rename-contexts", "rename-errors"} {
		test.Run(fixture, func(test *testing.T) {
			test.Parallel()
			root := copyFixture(test, filepath.Join("testdata", fixture))
			runOverExiting(test, root, rules.All(), nil, "--no-fix")
			pipeline, renamed, _, _ := runOverExiting(test, root, rules.All(), nil)
			if !pipeline.renamed {
				test.Fatal("the run renamed nothing, so it shows nothing of a renamed run")
			}
			if fixture == "rename" && strings.Contains(renamed, `"cache":{"on":true,"hit":0,`) {
				test.Error("the run restored nothing after its rename, so its cache proves nothing here")
			}
			_, fresh, _, _ := runOverExiting(test, root, rules.All(), nil, "--no-fix", "--no-cache")
			found, want := findingLines(normalize(renamed, root)), findingLines(normalize(fresh, root))
			if !slices.Equal(found, want) {
				test.Errorf("the run that renamed found\n%s\na fresh run finds\n%s", strings.Join(found, ""),
					strings.Join(want, ""))
			}
		})
	}
}
