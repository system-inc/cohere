package driver

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/edit/write_root"
)

// writeRootOf is root's WriteRoot, for a test that runs the fix phase over a fixture under root.
func writeRootOf(test testing.TB, root string) write_root.WriteRoot {
	test.Helper()
	writeRoot, rootError := write_root.New(root)
	if rootError != nil {
		test.Fatalf("resolving the root %s: %v", root, rootError)
	}
	return writeRoot
}

// oneNamePerRealFile keeps the name that is not itself a link, the real file a person opened, wherever it sorts:
// `LinkedIn.ts` sorts before `real/Inside.ts`, and `zlink.ts` after `real/Other.ts`, and each pair keeps the real
// file. A name of its own is kept, and the order of what is kept is the order given. Fails if the tie-break is
// dropped (the first in order wins) or turned around (the link wins).
func TestOneNamePerRealFileKeepsTheNameThatIsNotALink(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeTree(test, root, map[string]string{
		"real/Inside.ts": "export const inside = 1;\n",
		"real/Other.ts":  "export const other = 1;\n",
		"Plain.ts":       "export const plain = 1;\n",
	})
	for name, target := range map[string]string{
		"LinkedIn.ts": filepath.Join("real", "Inside.ts"),
		"zlink.ts":    filepath.Join("real", "Other.ts"),
	} {
		if linkError := os.Symlink(target, filepath.Join(root, name)); linkError != nil {
			test.Fatal(linkError)
		}
	}
	given := []string{
		filepath.Join(root, "LinkedIn.ts"),
		filepath.Join(root, "Plain.ts"),
		filepath.Join(root, "real", "Inside.ts"),
		filepath.Join(root, "real", "Other.ts"),
		filepath.Join(root, "zlink.ts"),
	}
	kept, aliases := oneNamePerRealFile(given, writeRootOf(test, root))
	want := []string{
		filepath.Join(root, "real", "Inside.ts"),
		filepath.Join(root, "Plain.ts"),
		filepath.Join(root, "real", "Other.ts"),
	}
	if strings.Join(kept, "\n") != strings.Join(want, "\n") {
		test.Fatalf("kept:\n%s\nwant:\n%s", strings.Join(kept, "\n"), strings.Join(want, "\n"))
	}
	wantAliases := map[string]string{given[0]: given[2], given[4]: given[3]}
	if !maps.Equal(aliases, wantAliases) {
		test.Fatalf("the names let go are %v, want %v, each with its real file's", aliases, wantAliases)
	}
}

// A file that changed during the run is the footer's gap, named by count, as a file not written is (#bxmcf34).
func TestTheFooterNamesFilesChangedDuringTheRun(test *testing.T) {
	test.Parallel()
	markers := uncheckedMarkers(runSummary{Gaps: runGaps{ChangedDuringRun: []string{"/root/a.ts", "/root/b.ts"}}})
	if !slices.Contains(markers, "⚠ changed during the run: 2 files, their findings stale") {
		test.Fatalf("the footer's markers are %v", markers)
	}
}
