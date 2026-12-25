package tailwind

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// The fixtures for a bare `@import` specifier resolved through node_modules (packageStylesheetResolver). Each
// package defines its classes under `@layer components` and the rule runs with detectComponentClasses on, so a
// class reading as known is the proof its stylesheet was the one loaded, and a decoy at the path that must not
// be read still reports.

// packageFixtureFiles is every installed package the fixtures import, by path from the project root.
var packageFixtureFiles = map[string]string{
	// `exports` maps the subpath exactly, to a file at another path. The plain path holds a decoy.
	"node_modules/exactpkg/package.json":   `{"name": "exactpkg", "exports": {"./theme.css": "./dist/theme.css"}}`,
	"node_modules/exactpkg/dist/theme.css": "@layer components {\n    .exact-card {\n        padding: 1rem;\n    }\n}\n",
	"node_modules/exactpkg/theme.css":      "@layer components {\n    .exact-decoy-card {\n        padding: 1rem;\n    }\n}\n",
	// Two `*` patterns that both match `./styles/special/one.css`: the longer part before the star wins.
	"node_modules/patternpkg/package.json": `{"name": "patternpkg", "exports": {` +
		`"./styles/*": "./dist/styles/*", "./styles/special/*": "./special/*"}}`,
	"node_modules/patternpkg/dist/styles/night.css": "@layer components {\n    .pattern-card {\n        padding: 1rem;\n    }\n}\n",
	"node_modules/patternpkg/special/one.css":       "@layer components {\n    .special-card {\n        padding: 1rem;\n    }\n}\n",
	"node_modules/patternpkg/dist/styles/special/one.css": "@layer components {\n    .special-decoy-card {\n" +
		"        padding: 1rem;\n    }\n}\n",
	// Conditions in written order: `import` is not a stylesheet condition, `default` precedes `style`.
	"node_modules/conditionpkg/package.json": `{"name": "conditionpkg", "exports": {"./theme.css": ` +
		`{"import": "./import.css", "default": "./default.css", "style": "./style.css"}}}`,
	"node_modules/conditionpkg/default.css": "@layer components {\n    .default-card {\n        padding: 1rem;\n    }\n}\n",
	"node_modules/conditionpkg/style.css":   "@layer components {\n    .style-card {\n        padding: 1rem;\n    }\n}\n",
	// No `exports`: the plain path, `.css` added when only that exists, and the bare package's `style` field.
	"node_modules/plainpkg/package.json": `{"name": "plainpkg"}`,
	"node_modules/plainpkg/theme.css":    "@layer components {\n    .plain-card {\n        padding: 1rem;\n    }\n}\n",
	"node_modules/plainpkg/bare.css":     "@layer components {\n    .bare-extension-card {\n        padding: 1rem;\n    }\n}\n",
	"node_modules/stylepkg/package.json": `{"name": "stylepkg", "style": "./main.css"}`,
	"node_modules/stylepkg/main.css":     "@layer components {\n    .style-field-card {\n        padding: 1rem;\n    }\n}\n",
	"node_modules/@scope/scopedpkg/theme.css": "@layer components {\n    .scoped-card {\n        padding: 1rem;\n" +
		"    }\n}\n",
	// `exports` that does not map the subpath, though a file sits at the plain path, and one that maps it to null.
	"node_modules/closedpkg/package.json": `{"name": "closedpkg", "exports": {"./other.css": "./other.css"}}`,
	"node_modules/closedpkg/theme.css":    "@layer components {\n    .closed-card {\n        padding: 1rem;\n    }\n}\n",
	"node_modules/nullpkg/package.json":   `{"name": "nullpkg", "exports": {"./theme.css": null}}`,
	"node_modules/nullpkg/theme.css":      "@layer components {\n    .null-card {\n        padding: 1rem;\n    }\n}\n",
	// `exports` targets that leave the package, each with a real file where it would land if accepted, so a
	// resolver that let one through would load that file rather than fail for want of one.
	"node_modules/escapepkg/package.json": `{"name": "escapepkg", "exports": {` +
		`"./bare.css": "theme.css", "./absolute.css": "/etc/x.css", "./up.css": "./../other/theme.css", ` +
		`"./star/*": "./a/*", "./nested.css": "./node_modules/dep/theme.css"}}`,
	"node_modules/escapepkg/theme.css":                  ".escape-bare-card {\n    padding: 1rem;\n}\n",
	"node_modules/other/theme.css":                      ".escape-up-card {\n    padding: 1rem;\n}\n",
	"node_modules/x.css":                                ".escape-star-card {\n    padding: 1rem;\n}\n",
	"node_modules/escapepkg/node_modules/dep/theme.css": ".escape-nested-card {\n    padding: 1rem;\n}\n",
}

// packageFixtureImports are the imports every resolving fixture's root makes.
const packageFixtureImports = `
@import "exactpkg/theme.css";
@import "patternpkg/styles/night.css";
@import "patternpkg/styles/special/one.css";
@import "conditionpkg/theme.css";
@import "plainpkg/theme.css";
@import "plainpkg/bare";
@import "stylepkg";
@import "@scope/scopedpkg/theme.css";
`

func runPackageFixture(test *testing.T, className string, imports string) rule_testing.Result {
	test.Helper()
	fileName := "Component.tsx"
	files := map[string]string{
		fileName:                     `const element = <div className="` + className + `" />;`,
		unknownFixtureStylesheetPath: unknownFixtureStylesheet + "\n" + imports,
	}
	for path, contents := range packageFixtureFiles {
		files[path] = contents
	}
	options := NoUnknownClassesOptions{DetectComponentClasses: true}
	return runUnknownFixtureWithFiles(test, fileName, files, &options)
}

func TestPackageStylesheetsResolveThroughNodeModules(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name      string
		className string
		count     int
	}{
		{"an exact exports key, read at its target", "exact-card", 0},
		{"the plain path an exact exports key moved away from", "exact-decoy-card", 1},
		{"a star pattern", "pattern-card", 0},
		{"the longer of two matching patterns", "special-card", 0},
		{"the shorter of two matching patterns", "special-decoy-card", 1},
		{"the first stylesheet condition in written order", "default-card", 0},
		{"a later stylesheet condition", "style-card", 1},
		{"no exports, the plain path", "plain-card", 0},
		{"no exports, the extension added", "bare-extension-card", 0},
		{"no exports, the bare package's style field", "style-field-card", 0},
		{"a scoped package with no package.json", "scoped-card", 0},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			expectUnknownClasses(test, runPackageFixture(test, testCase.className, packageFixtureImports),
				testCase.count)
		})
	}
}

// TestPackageStylesheetsExportsRefuseWhatTheyDoNotMap is the exports check: a package whose `exports` does not
// map the subpath refuses the load, naming the package and the subpath, rather than reading the file that sits
// at the plain path. The rule then declines rather than reading a design system without that stylesheet.
func TestPackageStylesheetsExportsRefuseWhatTheyDoNotMap(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name    string
		imports string
		names   []string
	}{
		{"a subpath exports does not list", `@import "closedpkg/theme.css";`, []string{"closedpkg", `"./theme.css"`}},
		{"a subpath exports maps to null", `@import "nullpkg/theme.css";`, []string{"nullpkg", `"./theme.css"`}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runPackageFixture(test, "flex", testCase.imports)
			rule_testing.ExpectFindings(test, result, "designSystemUnavailable")
			description := result.Diagnostics[0].Message.Description
			for _, name := range testCase.names {
				if !strings.Contains(description, name) {
					test.Errorf("the refusal should name %s, got: %s", name, description)
				}
			}
		})
	}
}

// TestAnUnavailableDesignSystemIsSilencedAboveTheFirstStatement: the refusal is reported from the file's first
// statement on, so a disable comment on a line of its own above that statement silences it. A range opened behind the
// statement, on its line, starts too late.
func TestAnUnavailableDesignSystemIsSilencedAboveTheFirstStatement(test *testing.T) {
	test.Parallel()
	const name = "better-tailwindcss/no-unknown-classes"
	const view = "const element = <div className=\"flex\" />;\n"
	for _, row := range []struct {
		name, sourceText string
		silenced         bool
	}{
		{"a range above", "/* cohere-disable " + name + " */\n" + view, true},
		{"the next line", "// cohere-disable-next-line " + name + "\n" + view, true},
		{"a range above 'use client'", "/* cohere-disable " + name + " */\n'use client';\n" + view, true},
		{"a range behind 'use client'", "'use client'; /* cohere-disable " + name + " */\n" + view, false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"Component.tsx":              row.sourceText,
				unknownFixtureStylesheetPath: unknownFixtureStylesheet + "\n@import \"closedpkg/theme.css\";",
			}
			for path, contents := range packageFixtureFiles {
				files[path] = contents
			}
			result := runUnknownFixtureWithFiles(test, "Component.tsx", files, &NoUnknownClassesOptions{})
			rule_testing.ExpectFindings(test, result, "designSystemUnavailable")
			finding := result.Diagnostics[0].Range
			if got := suppression.Build(result.SourceFile).Suppresses(name, finding); got != row.silenced {
				test.Errorf("silenced %v, want %v", got, row.silenced)
			}
		})
	}
}

// TestPackageStylesheetsExportsRefuseATargetOutsideThePackage is the escape check: an `exports` target must be
// a `./` path that stays inside the package and out of its node_modules, as Node requires, or the load is
// refused, naming the package and the target. The phrase is asserted whole, so a load that failed for another
// reason, such as the absolute target's missing file, does not pass for a refusal.
func TestPackageStylesheetsExportsRefuseATargetOutsideThePackage(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name    string
		imports string
		target  string
	}{
		{"a target without ./", `@import "escapepkg/bare.css";`, `"theme.css"`},
		{"an absolute target", `@import "escapepkg/absolute.css";`, `"/etc/x.css"`},
		{"a target that cleans to outside", `@import "escapepkg/up.css";`, `"./../other/theme.css"`},
		{"a star carrying ../ outside", `@import "escapepkg/star/../../x.css";`, `"./a/../../x.css"`},
		{
			"a target into the package's node_modules",
			`@import "escapepkg/nested.css";`,
			`"./node_modules/dep/theme.css"`,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runPackageFixture(test, "flex", testCase.imports)
			rule_testing.ExpectFindings(test, result, "designSystemUnavailable")
			description := result.Diagnostics[0].Message.Description
			refusal := "the target " + testCase.target + " is not a path inside the package"
			for _, name := range []string{"escapepkg", refusal} {
				if !strings.Contains(description, name) {
					test.Errorf("the refusal should name %s, got: %s", name, description)
				}
			}
		})
	}
}

// TestPackageStylesheetProbesAreRecorded: the node_modules probed and missed is recorded absent, so installing
// the package nearer would invalidate the run, and the package.json and the stylesheet are recorded present.
func TestPackageStylesheetProbesAreRecorded(test *testing.T) {
	test.Parallel()
	packageRoot := classOrderFixturePackageRoot(test)
	if packageRoot == "" {
		test.Skip("no installed tailwindcss on this machine, so there is no design system to load")
	}

	directory := test.TempDir()
	files := map[string]string{
		"tsconfig.json": `{"compilerOptions": {"strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"jsx": "preserve", "types": []}, "include": ["**/*.tsx"]}`,
		"Component.tsx":   `export const element = <div className="flex" />;`,
		"app/globals.css": "@import \"tailwindcss\";\n@import \"exactpkg/theme.css\";\n",
	}
	for path, contents := range packageFixtureFiles {
		files[path] = contents
	}
	for name, contents := range files {
		path := filepath.Join(directory, name)
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	symlinkError := os.Symlink(packageRoot, filepath.Join(directory, "node_modules", "tailwindcss"))
	if symlinkError != nil {
		test.Fatal(symlinkError)
	}

	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
		CurrentDirectory:      directory,
		SingleThreaded:        true,
	})
	if buildError != nil {
		test.Fatalf("building the program: %v", buildError)
	}
	result := DesignSystemForProgram(designSystemProgram(graph.Program))
	if result.Error != nil {
		test.Fatalf("the design system did not load, so this proves nothing: %v", result.Error)
	}

	recorded := map[string]bool{}
	for _, read := range result.Reads {
		relative, relativeError := filepath.Rel(directory, read.Path)
		if relativeError != nil {
			continue
		}
		recorded[filepath.ToSlash(relative)] = read.Kinds&rule.NothingThere == 0
	}
	expected := map[string]bool{
		"app/node_modules/exactpkg":            false,
		"node_modules/exactpkg":                true,
		"node_modules/exactpkg/package.json":   true,
		"node_modules/exactpkg/dist/theme.css": true,
	}
	for path, present := range expected {
		got, isRecorded := recorded[path]
		switch {
		case !isRecorded:
			test.Errorf("%s was asked about and is not in the design system's read set", path)
		case got != present:
			test.Errorf("%s is recorded present=%t, want %t", path, got, present)
		}
	}
}
