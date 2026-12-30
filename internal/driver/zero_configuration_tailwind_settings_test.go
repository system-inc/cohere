//go:build cohere_rules

package driver

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/vendored"
)

// tailwindProjectConfiguration is a tsconfig for a project with TSX in it.
const tailwindProjectConfiguration = `{
    "compilerOptions": {"target": "ES2022", "module": "esnext", "moduleResolution": "bundler", "strict": true,
        "noEmit": true, "jsx": "preserve"},
    "include": ["**/*.ts", "**/*.tsx"]
}`

// installTailwind installs the vendored snapshot of tailwindcss in the project at root, since cohere installs no npm
// packages, so its tests run on any machine (#sycrdr6). It's a copy: a run asks of every link and folder on the way to
// what it read, so by way of a link into this repository a test would read the repository's root, and any new file
// there would run it again.
func installTailwind(test *testing.T, root string) {
	test.Helper()
	installed := filepath.Join(root, "node_modules", "tailwindcss")
	if copyError := os.CopyFS(installed, os.DirFS(vendored.TailwindPackageRootForTest(test))); copyError != nil {
		test.Fatal(copyError)
	}
}

// zeroConfigurationTailwindProject writes a project whose Cohere.ts, when it has one, names no
// cohere: set, so the run takes the detected sets, with tailwindcss in its node_modules.
func zeroConfigurationTailwindProject(test *testing.T, files map[string]string) string {
	test.Helper()
	root := test.TempDir()
	tree := maps.Clone(files)
	tree["tsconfig.json"] = tailwindProjectConfiguration
	writeTree(test, root, tree)
	installTailwind(test, root)
	return root
}

// TestZeroConfigurationReadsTailwindSettingsOrRefusesThem is the case both reviewers of #gj5nm6e asked for: a
// project with no cohere: set in its chain, so zero config decides which sets apply, that writes
// settings["better-tailwindcss"]. The settings reach the Tailwind rules, or the run refuses and says
// why. Dropping them silently is the defect the unit exists to end.
func TestZeroConfigurationReadsTailwindSettingsOrRefusesThem(test *testing.T) {
	test.Parallel()

	test.Run("settings naming a stylesheet the default probes miss are read", func(test *testing.T) {
		test.Parallel()
		root := zeroConfigurationTailwindProject(test, map[string]string{
			"Cohere.ts": settings_fixture.CohereTypeScript(
				`{"settings": {"better-tailwindcss": {"entryPoint": "./design/brand.css", ` +
					`"callees": ["mergeClassNames"]}}}`,
			),
			"design/brand.css": `@import "tailwindcss";`,
			"Component.tsx": "declare function mergeClassNames(...classes: string[]): string;\n" +
				"declare function cn(...classes: string[]): string;\n" +
				"export const ours = mergeClassNames('flex flex');\n" +
				"export const theirs = cn('p-2 p-2');\n",
		})
		output, _ := runCohereInProcess(test, root, "--no-fix", "--no-cache")
		if !strings.Contains(output, "design/brand.css is a Tailwind stylesheet") {
			test.Fatalf("zero config did not apply cohere:tailwind from the stylesheet the settings name:\n%s", output)
		}
		if !strings.Contains(output, `"flex" is listed more than once`) {
			test.Fatalf("the settings' callee was not read, so mergeClassNames' repeat went unreported:\n%s", output)
		}
		if strings.Contains(output, `"p-2" is listed more than once`) {
			test.Fatalf("cn was read though the settings' callees replace the defaults:\n%s", output)
		}
	})

	test.Run("settings the detected sets would not apply are refused by name", func(test *testing.T) {
		test.Parallel()
		root := zeroConfigurationTailwindProject(test, map[string]string{
			"Cohere.ts": settings_fixture.CohereTypeScript(
				`{"settings": {"better-tailwindcss": {"callees": ["mergeClassNames"]}}}`,
			),
			"index.ts": "export const value = 1;\n",
		})
		output, exitCode := runCohereInProcess(test, root, "--no-fix", "--no-cache")
		if exitCode == 0 || !strings.Contains(
			output,
			`writes settings["better-tailwindcss"], and zero config does not apply cohere:tailwind`,
		) {
			test.Fatalf("settings nothing would read loaded (exit %d):\n%s", exitCode, output)
		}
	})

	test.Run("an outsider with no settings has cn and clsx read", func(test *testing.T) {
		test.Parallel()
		root := zeroConfigurationTailwindProject(test, map[string]string{
			"app/globals.css": `@import "tailwindcss";`,
			"Component.tsx": "declare function cn(...classes: string[]): string;\n" +
				"declare function clsx(...classes: string[]): string;\n" +
				"export const a = cn('flex flex');\n" +
				"export const b = clsx('gap-2 gap-2');\n",
		})
		output, _ := runCohereInProcess(test, root, "--no-fix", "--no-cache")
		for _, repeated := range []string{`"flex" is listed more than once`, `"gap-2" is listed more than once`} {
			if !strings.Contains(output, repeated) {
				test.Errorf("an outsider's repeat went unreported (%s):\n%s", repeated, output)
			}
		}
	})
}
