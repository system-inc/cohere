//go:build cohere_rules

package driver

import (
	"path/filepath"
	"strings"
	"testing"
)

// A file with a fixable finding replays like any other, and the fix a later run writes from the cache is the one a run
// with no cache writes (#t6f0tha). Left out of the cache for having a fix, such a file was judged again on every run,
// and a third of a real project's files were.
func TestAFixReplayedFromTheCacheIsWrittenAsAColdRunWritesIt(test *testing.T) {
	test.Parallel()
	const fixable = "source/Debugger.ts"
	const edited = "source/nested/b.ts"
	const written = "export function stop(): number {\n    debugger;\n    var count = 1;\n    return count;\n}\n"
	fixtures := map[string]*runCacheFixture{}
	for _, name := range []string{"warm", "cold"} {
		fixture := newRunCacheFixture(test)
		fixture.write(fixable, written)
		fixture.commit()
		fixtures[name] = fixture
	}
	warm := fixtures["warm"]
	replayedOnce(test, warm)
	for _, fixture := range fixtures {
		fixture.write(edited, "import { a } from \"../a\";\nexport const b = a + 2;\n")
	}
	checked := requireWarmMatchesCold(test, warm, "an edit to another file")
	if !strings.Contains(checked, "no-debugger") {
		test.Fatalf("the fixable finding wasn't reported, so no fix was replayed:\n%s", checked)
	}
	if strings.Contains(checked, "with no entry") || !strings.Contains(checked, "replayed from cache") {
		test.Errorf("the file with a fixable finding was judged again after an edit to another:\n%s", checked)
	}

	output, _ := warm.run(true)
	fixtures["cold"].run(false)
	got := readForTest(test, filepath.Join(warm.root, fixable))
	want := readForTest(test, filepath.Join(fixtures["cold"].root, fixable))
	if want == written {
		test.Fatal("a run with no cache wrote no fix, so there is nothing to compare")
	}
	if got != want {
		test.Errorf("a run replaying the finding left\n%s\nand a run with no cache left\n%s\nthe run said:\n%s",
			got, want, output)
	}
}
