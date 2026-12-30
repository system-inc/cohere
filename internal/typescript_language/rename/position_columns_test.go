package rename

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// A position's column counts UTF-16 units both ways: the one an editor shows for a name finds that name, and the plan
// prints it back. The bare name goes the same way, since its candidate's position is what the rename is anchored on.
func TestAPositionCountsUtf16UnitsBothWays(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		before string
		column int
	}{
		"plain":    {"eeeee", 44},
		"accented": {"ééééé", 44},
		"emoji":    {"😀😀😀😀😀", 49},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			for fileName, contents := range map[string]string{
				"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true},"include":["*.ts"]}`,
				"main.ts":       "export const label = \"" + row.before + "\"; export const oldValue = 1;\n",
			} {
				writeError := os.WriteFile(filepath.Join(root, fileName), []byte(contents), 0o644)
				if writeError != nil {
					test.Fatal(writeError)
				}
			}
			graph, buildError := program.Build(program.Options{
				ConfigurationFileName: filepath.Join(root, "tsconfig.json"),
				CurrentDirectory:      root,
				SingleThreaded:        true,
			})
			if buildError != nil {
				test.Fatal(buildError)
			}
			plan := planFor(test, graph, root, "main.ts", 1, row.column, "newValue")
			if len(plan.Edits) != 1 || plan.Edits[0].Column != row.column || plan.OldName != "oldValue" {
				test.Errorf("1:%d renames %q at %s, want oldValue at 1:%d", row.column, plan.OldName,
					describeEdits(plan, root), row.column)
			}
			candidates, _, resolveError := ResolveBareName(context.Background(), graph, "oldValue")
			if resolveError != nil {
				test.Fatal(resolveError)
			}
			if len(candidates) != 1 || candidates[0].Column != row.column {
				test.Errorf("the bare name resolves to %+v, want one candidate at column %d", candidates, row.column)
			}
		})
	}
}

// A column past the end of the file names no place.
func TestAColumnPastTheEndOfTheFileIsRefused(test *testing.T) {
	test.Parallel()
	text := strings.Repeat("😀", 3)
	if offset, isPlace := offsetOf(text, 1, 7); !isPlace || offset != len(text) {
		test.Errorf("column 7 is offset %d (%t), want the file's end, %d", offset, isPlace, len(text))
	}
	if offset, isPlace := offsetOf(text, 1, 8); isPlace {
		test.Errorf("column 8 is offset %d, want no place", offset)
	}
}
