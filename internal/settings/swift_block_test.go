package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// The `swift` block is cohere-swift's (RuleConfiguration.swift): one settings file configures every
// linter, so this loader accepts the block, leaves its insides to cohere-swift, and refuses a block no Swift
// run reads, naming the file.

const swiftBlock = `"swift": {"rules": {"cohere-swift/file-length": ["error", {"max": 1}]}}`

// A file holding a swift block loads, through Load and through IgnorePatternsOf, the one read discovery
// makes of a Swift-only package's settings. Another key the loader does not know is still refused beside it.
func TestASwiftBlockLoadsAndAnUnknownKeyBesideItIsStillRefused(test *testing.T) {
	test.Parallel()
	alone := writeConfigs(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{` + swiftBlock + `}`),
	})
	loadOrFail(test, filepath.Join(alone, "Cohere.ts"))
	if _, ignorePatternsOfError := settings_chain.IgnorePatternsOf(
		filepath.Join(alone, "Cohere.ts"),
	); ignorePatternsOfError != nil {
		test.Errorf("discovery's read refused a swift block: %v", ignorePatternsOfError)
	}

	withRules := writeConfigs(
		test,
		map[string]string{
			"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules": {"no-debugger": "error"}, ` + swiftBlock + `}`),
		},
	)
	loadOrFail(test, filepath.Join(withRules, "Cohere.ts"))

	beside := writeConfigs(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{` + swiftBlock + `, "swiftRules": {}}`),
	})
	refusedWith(
		test,
		filepath.Join(beside, "Cohere.ts"),
		`"swiftRules", which this loader does not implement`,
	)
}

// cohere-swift reads one file and never follows extends, so a swift block in a base configures nothing
// and is refused naming the base and the file extending it, on discovery's read as on Load's.
func TestASwiftBlockInAnExtendedBaseIsRefusedNamingIt(test *testing.T) {
	test.Parallel()
	directory := writeConfigs(test, map[string]string{
		"Base.json": `{"rules": {}, ` + swiftBlock + `}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "./Base.json"}`),
	})
	base := filepath.Join(directory, "Base.json")
	own := filepath.Join(directory, "Cohere.ts")
	want := `lint config ` + base + ` declares "swift", and it is extended by ` + own
	refusedWith(test, own, want)
	if _, ignorePatternsOfError := settings_chain.IgnorePatternsOf(
		own,
	); ignorePatternsOfError == nil || !strings.Contains(ignorePatternsOfError.Error(), want) {
		test.Errorf("discovery's read did not refuse a swift block in a base, naming it: %v", ignorePatternsOfError)
	}
	// Control: the base alone, read as the project's own file, loads.
	loadOrFail(test, base)
}

// A set is never the file beside a Swift project, so a swift block in one is refused, whether the set is
// extended or read directly.
// Not parallel: it swaps settings_file's set files through withSetFiles, which every test reading a set sees.
func TestASwiftBlockInASetIsRefused(test *testing.T) {
	withSetFiles(test, map[string]string{"swifty": `{"rules": {}, ` + swiftBlock + `}`})
	if _, loadError := Load(
		settings_file.SetPrefix + "swifty",
	); loadError == nil || !strings.Contains(loadError.Error(), `rule set cohere:swifty declares "swift"`) {
		test.Errorf("a set holding a swift block, read directly, was not refused naming it: %v", loadError)
	}
	directory := writeConfigs(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:swifty"}`),
	})
	refusedWith(test, filepath.Join(directory, "Cohere.ts"), `rule set cohere:swifty declares "swift"`)
}

// A swift block is read only where it governs a Swift project, by the linter's own rule: a regular Package.swift, a
// regular project.yml, or exactly one .xcodeproj, beside the file or below it in its repository (#r1wsj43). Anywhere
// else it is refused naming the file and its directory, and a file with no swift block, or one that does not parse,
// is not this check's to refuse.
func TestASwiftBlockBesideNoSwiftProjectIsRefused(test *testing.T) {
	test.Parallel()
	settings := `{` + swiftBlock + `}`
	for _, testCase := range []struct {
		name    string
		files   map[string]string
		bundles []string
		read    bool
	}{
		{
			name:  "beside a Package.swift",
			files: map[string]string{"Package.swift": "// swift-tools-version:6.0\n"},
			read:  true,
		},
		{name: "beside a project.yml", files: map[string]string{"project.yml": "name: App\n"}, read: true},
		{name: "beside one .xcodeproj", bundles: []string{"App.xcodeproj"}, read: true},
		{name: "beside two .xcodeproj", bundles: []string{"App.xcodeproj", "Other.xcodeproj"}},
		{name: "beside only a tsconfig", files: map[string]string{"tsconfig.json": "{}"}},
		{name: "beside a directory named Package.swift", bundles: []string{"Package.swift"}},
		{
			name:  "with a Package.swift below it in its repository",
			files: map[string]string{"apple/Toy/Package.swift": "// swift-tools-version:6.0\n"},
			read:  true,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(settings)}
			for name, contents := range testCase.files {
				files[name] = contents
			}
			directory := writeConfigs(test, files)
			for _, bundle := range testCase.bundles {
				if createDirectoryError := os.Mkdir(
					filepath.Join(directory, bundle),
					0o755,
				); createDirectoryError != nil {
					test.Fatal(createDirectoryError)
				}
			}
			path := filepath.Join(directory, "Cohere.ts")
			checkSwiftBlockHasAReaderError := settings_file.CheckSwiftBlockHasAReader(path, governsSwiftProjectAt(path))
			if testCase.read {
				if checkSwiftBlockHasAReaderError != nil {
					test.Fatalf("a swift block a Swift run reads was refused: %v", checkSwiftBlockHasAReaderError)
				}
				return
			}
			if checkSwiftBlockHasAReaderError == nil || !strings.Contains(
				checkSwiftBlockHasAReaderError.Error(),
				`lint config `+path+` declares "swift", and `+directory+` holds no Swift project`,
			) {
				test.Fatalf(
					"a swift block no Swift run reads was not refused naming the file: %v",
					checkSwiftBlockHasAReaderError,
				)
			}
		})
	}

	test.Run("no swift block, or a file that does not parse", func(test *testing.T) {
		test.Parallel()
		directory := writeConfigs(test, map[string]string{
			"Cohere.ts":   settings_fixture.CohereTypeScript(`{"rules": {}}`),
			"Broken.json": `{"swift": `,
		})
		for _, name := range []string{"Cohere.ts", "Broken.json"} {
			if checkSwiftBlockHasAReaderError := settings_file.CheckSwiftBlockHasAReader(
				filepath.Join(directory, name),
				governsSwiftProjectAt(filepath.Join(directory, name)),
			); checkSwiftBlockHasAReaderError != nil {
				test.Errorf(
					"%s was refused, and it has no swift block to read: %v",
					name,
					checkSwiftBlockHasAReaderError,
				)
			}
		}
	})
}

// A settings file that says why in comments is checked like one that doesn't (#jxjbf8z): read raw, its comments failed
// the decode and the check passed it unread, so a swift block nothing reads went unsaid. Here it is refused.
func TestACommentedSwiftBlockWithNoReaderIsRefused(test *testing.T) {
	test.Parallel()
	directory := writeConfigs(test, map[string]string{
		"Cohere.jsonc": "{\n\t// a swift block beside no Swift project\n\t\"swift\": {\"rules\": {},},\n}\n",
	})
	path := filepath.Join(directory, "Cohere.jsonc")
	refusal := settings_file.CheckSwiftBlockHasAReader(path, governsSwiftProjectAt(path))
	if refusal == nil || !strings.Contains(refusal.Error(), `declares "swift"`) {
		test.Errorf("a commented swift block nothing reads was passed: %v", refusal)
	}
}

// governsSwiftProjectAt is the walk CheckSwiftBlockHasAReader asks for a settings file at path with no discovery to
// read from, with no ignorePatterns.
func governsSwiftProjectAt(path string) func() (bool, error) {
	return func() (bool, error) {
		search, searchError := settings_file.SearchSwiftProject(filepath.Dir(path), nil)
		return search.Governs, searchError
	}
}

// A root's swift block governs a Swift package below it in its repository (#r1wsj43), since the driver hands that
// package the root's file, so it has a reader (TestASwiftBlockBesideNoSwiftProjectIsRefused). The walk never reaches a
// package in a nested repository, which its own settings govern, or below a folder holding a settings file of its
// own, so neither gives the block a reader.
func TestASwiftBlockHasNoReaderInAnotherRepositoryOrBoundary(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name    string
		files   map[string]string
		governs bool
	}{
		{"a package in a nested repository", map[string]string{
			"library/.git":          "gitdir: ../.git/modules/library\n",
			"library/Package.swift": "// swift-tools-version:6.0\n",
		}, false},
		{"a package below a folder with its own settings", map[string]string{
			"other/Cohere.ts":     settings_fixture.CohereTypeScript(`{"rules": {}}`),
			"other/Package.swift": "// swift-tools-version:6.0\n",
		}, false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"swift": {"rules": {}}}`)}
			for name, contents := range row.files {
				files[name] = contents
			}
			directory := writeConfigs(test, files)
			path := filepath.Join(directory, "Cohere.ts")
			refusal := settings_file.CheckSwiftBlockHasAReader(path, governsSwiftProjectAt(path))
			if (refusal == nil) != row.governs {
				test.Errorf("refusal %v, want a reader %t", refusal, row.governs)
			}
		})
	}
}
