package tailwind

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/tailwind_entry_point"
)

// runLocationFixture runs no-unknown-classes on a project whose default stylesheet (app/globals.css,
// one of tailwind_entry_point.FindEntryPoint's candidates) declares nothing of its own, and which holds a second
// stylesheet declaring `brand-glow` under packages/web/design/brand.css. Which one the rule reads decides whether
// `brand-glow` is known.
func runLocationFixture(test *testing.T, options NoUnknownClassesOptions) rule_testing.Result {
	test.Helper()
	packageRoot := unknownFixturePackageRoot(test)
	if packageRoot == "" {
		test.Skip("no installed tailwindcss on this machine, so there is no design system to read")
	}
	files := map[string]string{
		"Component.tsx":                 `export const element = <div className="brand-glow flex" />;`,
		"app/globals.css":               `@import "tailwindcss";`,
		"packages/web/design/brand.css": "@import \"tailwindcss\";\n@utility brand-glow { color: red; }",
	}
	return rule_testing.RunTypedFilesWithSetupAndOptions(test, NoUnknownClasses, files, "Component.tsx", options, func(
		root string,
	) {
		modules := filepath.Join(root, "node_modules")
		if createDirectoryError := os.MkdirAll(modules, 0o755); createDirectoryError != nil {
			test.Fatalf("creating node_modules: %v", createDirectoryError)
		}
		if symlinkError := os.Symlink(packageRoot, filepath.Join(modules, "tailwindcss")); symlinkError != nil {
			test.Fatalf("linking tailwindcss: %v", symlinkError)
		}
	})
}

// TestTailwindLocationOptions is upstream's entryPoint, tailwindConfig and cwd, each changing which
// stylesheet the rule reads. With none, the project's own stylesheet is read and brand-glow is unknown.
func TestTailwindLocationOptions(test *testing.T) {
	test.Parallel()
	known := func(name string, options NoUnknownClassesOptions) {
		test.Helper()
		rule_testing.ExpectClean(test, runLocationFixture(test, options))
	}
	unknown := func(name string, options NoUnknownClassesOptions) {
		test.Helper()
		if result := runLocationFixture(test, options); len(result.Diagnostics) != 1 {
			test.Errorf("%s: want brand-glow reported once, got %d findings", name, len(result.Diagnostics))
		}
	}
	location := func(entryPoint, tailwindConfiguration, cwd string) NoUnknownClassesOptions {
		return NoUnknownClassesOptions{TailwindLocationOptions: TailwindLocationOptions{
			EntryPoint:            entryPointPaths(entryPoint),
			TailwindConfiguration: tailwindConfiguration,
			WorkingDirectory:      cwd,
		}}
	}

	unknown("none: the project's own stylesheet", NoUnknownClassesOptions{})
	known("entryPoint", location("packages/web/design/brand.css", "", ""))
	known("tailwindConfig stands in for entryPoint", location("", "packages/web/design/brand.css", ""))
	known("entryPoint wins over tailwindConfig", location("packages/web/design/brand.css", "app/globals.css", ""))
	known("cwd anchors the entry point", location("design/brand.css", "", "packages/web"))
	// Not found from cwd, so upstream's fallback: Tailwind's default theme, where brand-glow is unknown.
	unknown("an entry point not found falls back", location("design/brand.css", "", ""))

	// A list of candidates (#e9cv52v): the first that exists is read, in the list's order, and none found falls back
	// as one path not found does.
	candidates := func(paths ...string) NoUnknownClassesOptions {
		return NoUnknownClassesOptions{TailwindLocationOptions: TailwindLocationOptions{EntryPoint: paths}}
	}
	known("the first candidate that exists", candidates("missing/theme.css", "packages/web/design/brand.css"))
	known("the first candidate, when it exists", candidates("packages/web/design/brand.css", "app/globals.css"))
	unknown("the first candidate wins over a later one", candidates("app/globals.css", "packages/web/design/brand.css"))
	unknown("no candidate found falls back", candidates("missing/theme.css", "design/brand.css"))
}

// entryPointPaths is one entryPoint path as the options hold it, none for "".
func entryPointPaths(path string) tailwind_entry_point.EntryPointPaths {
	if path == "" {
		return nil
	}
	return tailwind_entry_point.EntryPointPaths{path}
}

// TestDesignSystemIsCachedPerLocation asks one program for two locations and requires two stylesheets.
// A cache keyed on the program alone would hand the second rule the first rule's design system.
func TestDesignSystemIsCachedPerLocation(test *testing.T) {
	test.Parallel()
	packageRoot := unknownFixturePackageRoot(test)
	if packageRoot == "" {
		test.Skip("no installed tailwindcss on this machine, so there is no design system to read")
	}
	var entryPoints []string
	probe := rule.Rule[rule.NoOptions]{
		Name:         "probe/design-system-per-location",
		ProgramReads: rule.ReadsCompilerOptions | rule.ReadsDesignSystem,
		NoListener:   rule.NoListenerAnswersInRun,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			for _, location := range []tailwind_entry_point.DesignSystemLocation{
				{},
				{ConfigurationPaths: tailwind_entry_point.ConfigurationPathsOf("packages/web/design/brand.css")},
				{},
			} {
				entryPoints = append(
					entryPoints,
					filepath.Base(DesignSystemForProgramAt(ruleContext.Program, location).EntryPoint),
				)
			}
			return nil
		},
	}
	files := map[string]string{
		"Component.tsx":                 `export const element = <div className="flex" />;`,
		"app/globals.css":               `@import "tailwindcss";`,
		"packages/web/design/brand.css": `@import "tailwindcss";`,
	}
	rule_testing.RunTypedFilesWithSetup(test, probe, files, "Component.tsx", func(root string) {
		modules := filepath.Join(root, "node_modules")
		if createDirectoryError := os.MkdirAll(modules, 0o755); createDirectoryError != nil {
			test.Fatalf("creating node_modules: %v", createDirectoryError)
		}
		if symlinkError := os.Symlink(packageRoot, filepath.Join(modules, "tailwindcss")); symlinkError != nil {
			test.Fatalf("linking tailwindcss: %v", symlinkError)
		}
	})
	if want := []string{"globals.css", "brand.css", "globals.css"}; !slices.Equal(entryPoints, want) {
		test.Fatalf("entry points per location %v, want %v", entryPoints, want)
	}
}
