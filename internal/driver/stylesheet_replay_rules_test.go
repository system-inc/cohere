//go:build cohere_rules

package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/vendored"
)

// An edit to a stylesheet is noticed though the run before it loaded none (#0rat3hy). That run replayed the Tailwind
// findings, so it rests on every stylesheet they were made under, and is recorded so. Recorded as resting on none, it
// replayed whole over the edit. The first edit here is to a file no Tailwind rule judges, or to one that another
// stylesheet governs, which are the two ways a run has of not loading the first.
func TestAStylesheetEditIsNoticedAfterARunThatLoadedNone(test *testing.T) {
	test.Parallel()
	const judged = `"rules":{"better-tailwindcss/no-unknown-classes":["error",{"entryPoint":"`
	const classes = "declare function cn(...classes: string[]): string;\nexport const classes = cn('shopfront');\n"
	for name, firstEdit := range map[string]string{
		"a file no Tailwind rule judges":    "source/a.ts",
		"a file another stylesheet governs": "other/Other.tsx",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			fixture.write("tsconfig.json", tailwindProjectConfiguration)
			fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(
				`{"rules":{"no-debugger":"error"},"overrides":[`+
					`{"files":["theme/**"],`+judged+`./theme/theme.css"}]}},`+
					`{"files":["other/**"],`+judged+`./other/other.css"}]}}]}`))
			for path, contents := range map[string]string{
				"theme/theme.css": "@import \"tailwindcss\";\n",
				"other/other.css": "@import \"tailwindcss\";\n",
				"theme/Theme.tsx": classes,
				"other/Other.tsx": classes,
			} {
				fixture.write(path, contents)
			}
			modules := filepath.Join(fixture.root, "node_modules")
			if createDirectoryError := os.MkdirAll(modules, 0o755); createDirectoryError != nil {
				test.Fatal(createDirectoryError)
			}
			if symlinkError := os.Symlink(
				vendored.TailwindPackageRootForTest(test),
				filepath.Join(modules, "tailwindcss"),
			); symlinkError != nil {
				test.Fatal(symlinkError)
			}
			fixture.commit()
			replayedOnce(test, fixture)

			edited, readError := os.ReadFile(filepath.Join(fixture.root, firstEdit))
			if readError != nil {
				test.Fatal(readError)
			}
			fixture.write(firstEdit, string(edited)+"export const more = 1;\n")
			if replayed := replayedOnce(test, fixture); !strings.Contains(replayed, "shopfront") {
				test.Fatalf("no Tailwind rule reported the unknown class, so no edit to a stylesheet can show:\n%s",
					replayed)
			}

			fixture.write("theme/theme.css", "@import \"tailwindcss\";\n@utility shopfront {\n\tcolor: red;\n}\n")
			warm := requireWarmMatchesCold(test, fixture, "a stylesheet gained the class")
			if findingAt(warm, fixture.root, "theme/Theme.tsx", "2:28") {
				test.Fatalf("the stylesheet makes the class and it is still reported, so the edit shows nothing:\n%s",
					warm)
			}
		})
	}
}
