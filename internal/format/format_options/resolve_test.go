package format_options

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

func writeFile(test *testing.T, path string, contents string) {
	test.Helper()
	if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// standardBlock is the standard format as nexus states it.
const standardBlock = `{"tabWidth": 4, "useTabs": false, "semi": true, "singleQuote": true, "printWidth": 120}`

// project writes a repository whose settings extend a Nexus tier carrying block, the shape every one of
// ours has: the project's own file states rules and no format.
func project(test *testing.T, root string, block string) {
	test.Helper()
	writeFile(test, filepath.Join(root, settings_file.NexusFileName), `{"format": `+block+`}`)
	writeFile(
		test,
		filepath.Join(root, settings_file.FileName),
		settings_fixture.CohereTypeScript(`{"extends": "./`+settings_file.NexusFileName+`", "rules": {}}`),
	)
}

// TestResolveFindsTheNearestSettingsAbove pins inheritance outside every repository, where there is no boundary to
// stop at: a folder with no settings of its own formats with the nearest settings above it. Inside a repository the
// root's settings decide, and a submodule's are its own (TestARepositorysRootDecidesItsFormat).
func TestResolveFindsTheNearestSettingsAbove(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	project(test, root, `{"tabWidth": 4, "printWidth": 120, "singleQuote": true, "bracketSameLine": true}`)
	writeFile(test, filepath.Join(root, "libraries", "structure", "package.json"), `{"name": "structure"}`)

	resolution, resolveError := Resolve(filepath.Join(root, "libraries", "structure", "source"))
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if resolution.Source != filepath.Join(root, settings_file.FileName) {
		test.Fatalf("resolved from %q, want the root %s", resolution.Source, settings_file.FileName)
	}
	if resolution.Options.TabWidth != 4 ||
		resolution.Options.PrintWidth != 120 ||
		!resolution.Options.SingleQuote ||
		!resolution.Options.BracketSameLine {
		test.Fatalf("options %+v did not take the Nexus tier's format block", resolution.Options)
	}
}

// A directory whose settings file is still a Cohere.jsonc, the earlier name, is refused, not resolved from, and the
// refusal names the converter that writes its Cohere.ts (#znqn563).
func TestResolveRefusesASettingsFileStillNamedCohereJsonc(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFile(test, filepath.Join(root, settings_file.NexusFileName), `{"format": {"tabWidth": 3}}`)
	writeFile(
		test,
		filepath.Join(root, settings_file.JsoncFileName),
		`{"extends": "./`+settings_file.NexusFileName+`", "rules": {}}`,
	)

	_, resolveError := Resolve(root)
	if !errors.Is(resolveError, settings_file.ErrorRetired) {
		test.Fatalf("Resolve gave %v, want a refusal wrapping ErrorRetired", resolveError)
	}
	if !strings.Contains(resolveError.Error(), "cohere --write-cohere-ts") {
		test.Fatalf("the refusal %q does not name the converter", resolveError)
	}
}

// TestTheStandardBlockResolvesThroughTheTiers is every repository's real chain: the project extends a
// Structure (or Base) tier, which extends the Nexus tier, and only the Nexus tier holds the block.
func TestTheStandardBlockResolvesThroughTheTiers(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFile(
		test,
		filepath.Join(root, "nexus", settings_file.NexusFileName),
		`{"rules": {}, "format": `+standardBlock+`}`,
	)
	writeFile(
		test,
		filepath.Join(root, "structure", "StructureCohere.jsonc"),
		`{"extends": "../nexus/`+settings_file.NexusFileName+`", "rules": {}}`,
	)
	writeFile(
		test,
		filepath.Join(root, settings_file.FileName),
		settings_fixture.CohereTypeScript(`{"extends": "./structure/StructureCohere.jsonc", "rules": {}}`),
	)

	resolution, resolveError := Resolve(filepath.Join(root, "source"))
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	want := PrettierDefaults()
	want.TabWidth = 4
	want.SingleQuote = true
	want.PrintWidth = 120
	if resolution.Options != want {
		test.Fatalf("options %+v, want the standard block %+v", resolution.Options, want)
	}
	if resolution.Source != filepath.Join(root, settings_file.FileName) {
		test.Fatalf("resolved from %q, want the project's %s", resolution.Source, settings_file.FileName)
	}
}

// TestOurTiersRefuseAFormatBlockOutsideTheNexusTier: in a chain that extends a system-inc set,
// formatting is unified, so a format key anywhere but the Nexus tier is a second place the standard format
// could drift. It is refused, naming the file to change, whether it restates the standard block or differs,
// in the project's own file or in a base of it. The Nexus tier itself is the set cohere carries, which
// always has its block.
func TestOurTiersRefuseAFormatBlockOutsideTheNexusTier(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name    string
		files   map[string]string
		refused string
	}{
		{"the project restating the standard block", map[string]string{
			settings_file.FileName: settings_fixture.CohereTypeScript(
				`{"extends": "cohere:system-inc/structure", "format": ` + standardBlock + `}`,
			),
		}, settings_file.FileName},
		{
			"the project's own empty block",
			map[string]string{settings_file.FileName: settings_fixture.CohereTypeScript(
				`{"extends": "cohere:system-inc/base", "format": {}}`,
			)},
			settings_file.FileName,
		},
		{"a base between the project and the set", map[string]string{
			settings_file.FileName: settings_fixture.CohereTypeScript(`{"extends": "./shared/Shared.json"}`),
			"shared/Shared.json":   `{"extends": "cohere:system-inc/structure", "format": {"printWidth": 100}}`,
		}, filepath.Join("shared", "Shared.json")},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			for file, contents := range testCase.files {
				writeFile(test, filepath.Join(root, file), contents)
			}
			resolution, resolveError := Resolve(root)
			if resolveError == nil {
				test.Fatalf("a format block in %s resolved to %+v", testCase.refused, resolution.Options)
			}
			if !strings.Contains(resolveError.Error(), filepath.Join(root, testCase.refused)) ||
				!strings.Contains(resolveError.Error(), "only the Nexus tier") {
				test.Fatalf(
					"refusal %v does not name %s as the file holding a format block outside the Nexus tier",
					resolveError,
					testCase.refused,
				)
			}
		})
	}

	root := test.TempDir()
	writeFile(
		test,
		filepath.Join(root, settings_file.FileName),
		settings_fixture.CohereTypeScript(`{"extends": "cohere:system-inc/structure"}`),
	)
	resolution, resolveError := Resolve(root)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if resolution.Options.PrintWidth != 120 || resolution.Options.TabWidth != 4 || !resolution.Options.SingleQuote {
		test.Fatalf("our tier without a project block resolved to %+v, want the standard block", resolution.Options)
	}
}

// TestZeroConfigurationIsTheStandardFormat: no settings anywhere, settings that extend nothing, and a chain of the
// project's own files that never says how to format all format in the standard format, with the format ignore
// list declared, as cohere:typescript carries them (#bfxz13m).
func TestZeroConfigurationIsTheStandardFormat(test *testing.T) {
	test.Parallel()
	standard, standardResolutionError := standardResolution()
	if standardResolutionError != nil {
		test.Fatal(standardResolutionError)
	}
	if standard.Options.TabWidth != 4 ||
		standard.Options.PrintWidth != 120 ||
		!standard.Options.SingleQuote ||
		!standard.FormatIgnoreDeclared {
		test.Fatalf("the standard resolution %+v is not cohere:typescript's block", standard)
	}

	for name, files := range map[string]map[string]string{
		"settings extending nothing": {settings_file.FileName: settings_fixture.CohereTypeScript(`{"rules": {}}`)},
		"a chain of the project's own files": {
			settings_file.FileName: settings_fixture.CohereTypeScript(`{"extends": "./base/Base.json"}`),
			"base/Base.json":       `{"rules": {}}`,
		},
		"a cohere set that is not ours": {
			settings_file.FileName: settings_fixture.CohereTypeScript(`{"extends": "cohere:react"}`),
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			for file, contents := range files {
				writeFile(test, filepath.Join(root, file), contents)
			}
			resolution, resolveError := Resolve(root)
			if resolveError != nil {
				test.Fatal(resolveError)
			}
			if resolution.Options != standard.Options ||
				strings.Join(resolution.FormatIgnore, ",") != strings.Join(standard.FormatIgnore, ",") ||
				!resolution.FormatIgnoreDeclared {
				test.Fatalf("resolved %+v, want the standard format and list", resolution)
			}
			if resolution.Source != filepath.Join(root, settings_file.FileName) {
				test.Fatalf("resolved from %q, want the project's settings", resolution.Source)
			}
		})
	}
}

// TestAnOutsidersOwnBlockIsAppliedOverPrettiersDefaults: outside our tiers the project's own block
// decides, over Prettier's defaults rather than over the standard format, so `{}` is exactly Prettier's defaults.
// The most derived file with a block wins, and its `ignore` replaces the format ignore list only when it has one.
func TestAnOutsidersOwnBlockIsAppliedOverPrettiersDefaults(test *testing.T) {
	test.Parallel()
	standard, standardResolutionError := standardResolution()
	if standardResolutionError != nil {
		test.Fatal(standardResolutionError)
	}
	for _, testCase := range []struct {
		name   string
		files  map[string]string
		want   func(options *Options)
		ignore string
	}{
		{
			"an empty block",
			map[string]string{settings_file.FileName: settings_fixture.CohereTypeScript(
				`{"extends": "cohere:typescript", "format": {}}`,
			)},
			func(*Options) {
				// An empty block changes nothing, so the want is Prettier's defaults as they are.
			},
			strings.Join(standard.FormatIgnore, ","),
		},
		{
			"a block of its own",
			map[string]string{settings_file.FileName: settings_fixture.CohereTypeScript(
				`{"format": {"printWidth": 100, "ignore": ["generated/"]}}`,
			)},
			func(options *Options) { options.PrintWidth = 100 },
			"generated/",
		},
		{"a base's block", map[string]string{
			settings_file.FileName: settings_fixture.CohereTypeScript(`{"extends": "./base/Base.json"}`),
			"base/Base.json":       `{"format": {"semi": false}}`,
		}, func(options *Options) { options.Semi = false }, strings.Join(standard.FormatIgnore, ",")},
		{"the project's block over its base's", map[string]string{
			settings_file.FileName: settings_fixture.CohereTypeScript(
				`{"extends": "./base/Base.json", "format": {"tabWidth": 8}}`,
			),
			"base/Base.json": `{"format": {"semi": false}}`,
		}, func(options *Options) { options.TabWidth = 8 }, strings.Join(standard.FormatIgnore, ",")},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			for file, contents := range testCase.files {
				writeFile(test, filepath.Join(root, file), contents)
			}
			resolution, resolveError := Resolve(root)
			if resolveError != nil {
				test.Fatal(resolveError)
			}
			want := PrettierDefaults()
			testCase.want(&want)
			if resolution.Options != want {
				test.Fatalf("options %+v, want %+v", resolution.Options, want)
			}
			if strings.Join(resolution.FormatIgnore, ",") != testCase.ignore || !resolution.FormatIgnoreDeclared {
				test.Fatalf("ignore %v, want %s", resolution.FormatIgnore, testCase.ignore)
			}
		})
	}

	test.Run("an unknown option in an outsider's block", func(test *testing.T) {
		test.Parallel()
		root := test.TempDir()
		settings := filepath.Join(root, settings_file.FileName)
		writeFile(test, settings, settings_fixture.CohereTypeScript(`{"format": {"quoteProps": "consistent"}}`))
		if _, resolveError := Resolve(root); resolveError == nil || !strings.Contains(resolveError.Error(), settings) {
			test.Fatalf("refusal %v does not name %s", resolveError, settings)
		}
	})
}

// TestAChainRefusesWhatOneFileWouldBeRefusedFor: a bad key in the Nexus tier is refused naming the
// tier, which is the file to change, and a missing base is refused.
func TestAChainRefusesWhatOneFileWouldBeRefusedFor(test *testing.T) {
	test.Parallel()
	test.Run("an unknown option in the Nexus tier", func(test *testing.T) {
		test.Parallel()
		root := test.TempDir()
		nexusTier := filepath.Join(root, "tiers", settings_file.NexusFileName)
		writeFile(test, nexusTier, `{"format": {"quoteProps": "consistent"}}`)
		writeFile(
			test,
			filepath.Join(root, settings_file.FileName),
			settings_fixture.CohereTypeScript(`{"extends": "./tiers/`+settings_file.NexusFileName+`"}`),
		)
		_, resolveError := Resolve(root)
		if resolveError == nil || !strings.Contains(resolveError.Error(), nexusTier) {
			test.Fatalf("refusal %v does not name the Nexus tier %s", resolveError, nexusTier)
		}
	})

	test.Run("a base that is missing", func(test *testing.T) {
		test.Parallel()
		root := test.TempDir()
		writeFile(
			test,
			filepath.Join(root, settings_file.FileName),
			settings_fixture.CohereTypeScript(`{"extends": "./tiers/`+settings_file.NexusFileName+`"}`),
		)
		if resolution, resolveError := Resolve(root); resolveError == nil {
			test.Fatalf("a chain naming a missing base resolved to %+v", resolution.Options)
		}
	})
}

// TestALeftoverIsRefusedEvenWhenItAgrees: old Prettier config is refused whatever it says. Agreeing
// with the Nexus tier today is no reason to keep a second statement of the options that nothing reads,
// since nothing would notice the day it stopped agreeing. One project's move was the last one the tolerance served
// (#dv5ng7g).
func TestALeftoverIsRefusedEvenWhenItAgrees(test *testing.T) {
	test.Parallel()
	for name, leftover := range map[string]struct{ file, contents string }{
		"package.json, the standard options": {
			"package.json",
			`{"name": "x", "prettier": {"tabWidth": 4, "singleQuote": true, "printWidth": 120}}`,
		},
		"package.json, with the Tailwind plugin": {
			"package.json",
			`{"name": "x", "prettier": {"plugins": ["prettier-plugin-tailwindcss"], "tabWidth": 4, "singleQuote": true, "printWidth": 120, "tailwindFunctions": ["mergeClassNames"]}}`,
		},
		".prettierrc, the standard options": {
			".prettierrc",
			`{"tabWidth": 4, "singleQuote": true, "printWidth": 120}`,
		},
		"package.json, an empty prettier key": {"package.json", `{"name": "x", "prettier": {}}`},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			project(test, root, `{"tabWidth": 4, "singleQuote": true, "printWidth": 120}`)
			writeFile(test, filepath.Join(root, leftover.file), leftover.contents)
			resolution, resolveError := Resolve(root)
			if !errors.Is(resolveError, ErrorPrettierConfigurationRemains) {
				test.Fatalf(
					"a leftover %s resolved to %+v, %v; want it refused",
					leftover.file,
					resolution.Options,
					resolveError,
				)
			}
			if !strings.Contains(resolveError.Error(), filepath.Join(root, leftover.file)) ||
				!strings.Contains(resolveError.Error(), "delete it") {
				test.Fatalf("refusal %v does not name %s and say to delete it", resolveError, leftover.file)
			}
		})
	}
}

// TestALeftoverBelowTheSettingsIsRefused: the walk up refuses old config in every directory it passes,
// not only beside the settings, so a package in a workspace cannot keep its own.
func TestALeftoverBelowTheSettingsIsRefused(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	project(test, root, standardBlock)
	writeFile(
		test,
		filepath.Join(root, "packages", "inner", "package.json"),
		`{"name": "inner", "prettier": {"printWidth": 120}}`,
	)
	if _, resolveError := Resolve(
		filepath.Join(root, "packages", "inner", "source"),
	); !errors.Is(resolveError, ErrorPrettierConfigurationRemains) {
		test.Fatalf("a leftover below the settings was not refused: %v", resolveError)
	}
}

// TestNothingConfiguredIsTheStandardFormatNotPrettier: a tree with no settings anywhere above it is zero config,
// which formats in the standard format, not with Prettier's defaults.
func TestNothingConfiguredIsTheStandardFormatNotPrettier(test *testing.T) {
	test.Parallel()
	resolution, resolveError := Resolve(test.TempDir())
	if resolveError != nil {
		test.Skipf(
			"something above the temp directory configures formatting (%v), so this machine cannot test the empty case",
			resolveError,
		)
	}
	if resolution.Source != "" {
		test.Skipf(
			"settings exist above the temp directory (%s), so this machine cannot test the empty case",
			resolution.Source,
		)
	}
	if resolution.Options.TabWidth != 4 || resolution.Options.PrintWidth != 120 || !resolution.FormatIgnoreDeclared {
		test.Fatalf("nothing configured resolved to %+v, want the standard format and list", resolution)
	}
}

// TestResolveRefusesEveryOptionNobodyChose covers each refusal, because each one replaces a format run
// with options nobody chose: Prettier's width 80 where the repository meant 120.
func TestResolveRefusesEveryOptionNobodyChose(test *testing.T) {
	test.Parallel()
	extendsNexus := `{"extends": "./` + settings_file.NexusFileName + `"}`
	for name, testCase := range map[string]struct {
		files    map[string]string
		leftover bool
	}{
		"unknown option": {files: map[string]string{
			settings_file.FileName:      settings_fixture.CohereTypeScript(extendsNexus),
			settings_file.NexusFileName: `{"format": {"quoteProps": "consistent"}}`,
		}},
		"plugin key in the block": {files: map[string]string{
			settings_file.FileName:      settings_fixture.CohereTypeScript(extendsNexus),
			settings_file.NexusFileName: `{"format": {"plugins": ["prettier-plugin-tailwindcss"]}}`,
		}},
		"crlf": {files: map[string]string{
			settings_file.FileName:      settings_fixture.CohereTypeScript(extendsNexus),
			settings_file.NexusFileName: `{"format": {"endOfLine": "crlf"}}`,
		}},
		"package.json": {files: map[string]string{
			settings_file.FileName:      settings_fixture.CohereTypeScript(extendsNexus),
			settings_file.NexusFileName: `{"format": {"tabWidth": 4}}`,
			"package.json":              `{"prettier": {"tabWidth": 2}}`,
		}, leftover: true},
		".prettierrc": {files: map[string]string{
			settings_file.FileName:      settings_fixture.CohereTypeScript(extendsNexus),
			settings_file.NexusFileName: `{"format": {"tabWidth": 4}}`,
			".prettierrc":               `{"printWidth": 100, "tabWidth": 4}`,
		}, leftover: true},
		"old config and no settings": {
			files:    map[string]string{"package.json": `{"prettier": {"tabWidth": 4}}`},
			leftover: true,
		},
		"javascript config": {files: map[string]string{
			settings_file.FileName:      settings_fixture.CohereTypeScript(extendsNexus),
			settings_file.NexusFileName: `{"format": {}}`,
			"prettier.config.js":        `module.exports = {}`,
		}, leftover: true},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			for file, contents := range testCase.files {
				writeFile(test, filepath.Join(root, file), contents)
			}
			resolution, resolveError := Resolve(root)
			if resolveError == nil {
				test.Fatalf("resolved %+v from %s, want a refusal", resolution.Options, resolution.Source)
			}
			if errors.Is(resolveError, ErrorPrettierConfigurationRemains) != testCase.leftover {
				test.Fatalf(
					"refusal %v: leftover-config sentinel %v, want %v",
					resolveError,
					errors.Is(resolveError, ErrorPrettierConfigurationRemains),
					testCase.leftover,
				)
			}
		})
	}
}

// TestALeftoverIsNamedWithItsFile: a refusal a reader can act on says which file to change.
func TestALeftoverIsNamedWithItsFile(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	project(test, root, `{"tabWidth": 4}`)
	writeFile(test, filepath.Join(root, "package.json"), `{"name": "x", "prettier": {"tabWidth": 2}}`)
	_, resolveError := Resolve(root)
	if resolveError == nil || !strings.Contains(resolveError.Error(), filepath.Join(root, "package.json")) {
		test.Fatalf("refusal %v does not name the package.json carrying the old options", resolveError)
	}
}

// TestAPackageJsonWithoutPrettierIsNotALeftover: almost every repository has a package.json, and only
// its "prettier" key is old config.
func TestAPackageJsonWithoutPrettierIsNotALeftover(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	project(test, root, `{"printWidth": 120}`)
	writeFile(test, filepath.Join(root, "package.json"), `{"name": "x", "devDependencies": {}}`)
	resolution, resolveError := Resolve(root)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if resolution.Options.PrintWidth != 120 {
		test.Fatalf("print width %d, want the Nexus tier's 120", resolution.Options.PrintWidth)
	}
}

// TestTheFormatIgnoreListRidesInTheFormatBlock: the block's `ignore` is the format ignore list, not a printing
// option. It is read beside the options, declared only when written, and a value that is not a list of
// patterns is refused naming the Nexus tier.
func TestTheFormatIgnoreListRidesInTheFormatBlock(test *testing.T) {
	test.Parallel()
	declared := test.TempDir()
	project(test, declared, `{"tabWidth": 4, "ignore": ["pnpm-lock.yaml", "*.sqlite"]}`)
	resolution, resolveError := Resolve(declared)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if !resolution.FormatIgnoreDeclared ||
		strings.Join(resolution.FormatIgnore, ",") != "pnpm-lock.yaml,*.sqlite" ||
		resolution.Options.TabWidth != 4 {
		test.Fatalf("resolved %+v, want the format ignore list beside tab width 4", resolution)
	}

	// An outsider's block without the key keeps the format ignore list, cohere:typescript's.
	undeclared := test.TempDir()
	project(test, undeclared, `{"tabWidth": 4}`)
	standard, standardResolutionError := standardResolution()
	if standardResolutionError != nil {
		test.Fatal(standardResolutionError)
	}
	if resolution, resolveError := Resolve(undeclared); resolveError != nil ||
		!resolution.FormatIgnoreDeclared ||
		strings.Join(resolution.FormatIgnore, ",") != strings.Join(standard.FormatIgnore, ",") {
		test.Fatalf("a block without the key did not keep the format ignore list: %+v, %v", resolution, resolveError)
	}

	malformed := test.TempDir()
	project(test, malformed, `{"tabWidth": 4, "ignore": "pnpm-lock.yaml"}`)
	if _, resolveError := Resolve(
		malformed,
	); resolveError == nil || !strings.Contains(resolveError.Error(), settings_file.NexusFileName) {
		test.Fatalf("an ignore that is not a list was accepted or not named: %v", resolveError)
	}

}

// TestIgnorePatternsResolveWithTheOptions: the walk takes the chain's ignorePatterns from the same
// resolution as its options, base first, so it reads the list lint reads.
func TestIgnorePatternsResolveWithTheOptions(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFile(
		test,
		filepath.Join(root, "nexus", settings_file.NexusFileName),
		`{"rules": {}, "ignorePatterns": ["**/generated/**"], "format": `+standardBlock+`}`,
	)
	writeFile(
		test,
		filepath.Join(root, settings_file.FileName),
		settings_fixture.CohereTypeScript(
			`{"extends": "./nexus/`+settings_file.NexusFileName+`", "rules": {}, "ignorePatterns": ["data/**"]}`,
		),
	)
	resolution, resolveError := Resolve(root)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if strings.Join(resolution.IgnorePatterns, ",") != "**/generated/**,data/**" {
		test.Fatalf("ignorePatterns %v, want the base's first", resolution.IgnorePatterns)
	}
}

// TestADroppedKeyCanNeverReachPrettiersDefaults: the move's failure is a repository whose prettier key
// went and whose options never arrived, formatting at width 80 with nothing said. Settings that say
// nothing about formatting format in the standard format, and old config with no settings above it is refused.
func TestADroppedKeyCanNeverReachPrettiersDefaults(test *testing.T) {
	test.Parallel()
	withoutBlock := test.TempDir()
	writeFile(
		test,
		filepath.Join(withoutBlock, settings_file.FileName),
		settings_fixture.CohereTypeScript(`{"rules": {"no-debugger": "error"}}`),
	)
	writeFile(test, filepath.Join(withoutBlock, "package.json"), `{"name": "x"}`)
	resolution, resolveError := Resolve(withoutBlock)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if resolution.Options == PrettierDefaults() || resolution.Options.PrintWidth != 120 {
		test.Fatalf(
			"settings that say nothing about formatting resolved to %+v, want the standard format",
			resolution.Options,
		)
	}

	neverMoved := test.TempDir()
	writeFile(
		test,
		filepath.Join(neverMoved, "package.json"),
		`{"name": "x", "prettier": {"tabWidth": 4, "printWidth": 120}}`,
	)
	if resolution, resolveError := Resolve(neverMoved); resolveError == nil {
		test.Fatalf("old config with no settings resolved to %+v", resolution.Options)
	}
}

// resolveUnremembered is Resolve as it was before the Resolver: every directory walks to its settings
// and reads the chain afresh. The reference the remembered path is held to.
func resolveUnremembered(directory string) (Resolution, error) {
	for current := directory; ; current = filepath.Dir(current) {
		leftover, found, _, prettierConfigurationInError := prettierConfigurationIn(current)
		if prettierConfigurationInError != nil {
			return Resolution{}, prettierConfigurationInError
		}
		if found {
			return Resolution{}, fmt.Errorf(
				"%s: %w; delete it, since cohere reads format options only from a \"format\" block in %s",
				leftover,
				ErrorPrettierConfigurationRemains,
				settings_file.FileName,
			)
		}
		path := settings_file.PathIn(current)
		if _, statError := os.Stat(path); statError == nil {
			return resolveChain(path)
		}
		if parent := filepath.Dir(current); parent == current {
			return standardResolution()
		}
	}
}

// resolveWant is what the planted tree's files say one directory resolves to: options from a settings file, or a
// refusal holding each of its substrings. ignorePatternsFromSet is a chain whose ignorePatterns are the system-inc
// set's own, which the test does not restate: it asks only that the set gave some and the outer settings none.
type resolveWant struct {
	options               Options
	source                string
	formatIgnore          []string
	ignorePatterns        []string
	ignorePatternsFromSet bool
	refusal               []string
	leftover              bool
}

// TestAResolverAnswersAsResolveDidOverAPlantedTree: one Resolver, shared across every directory of a tree as a
// format run shares it, answers each directory exactly as the unremembered walk does, whichever order the directories
// come in, and each answer is the one the tree's files say. The tree is planted rather than read from a real one, and
// holds what a real one does: settings nested below settings, a base whose block the nearer settings replace rather
// than merge, our tiers below an outsider, a lint override whose `files` glob names a directory, an `.editorconfig`
// beside a settings file, a format block asking for Prettier's `overrides`, and a package.json with a `prettier` key
// above a directory of its own.
func TestAResolverAnswersAsResolveDidOverAPlantedTree(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	for file, contents := range map[string]string{
		settings_file.FileName: settings_fixture.CohereTypeScript(
			`{"format": {"printWidth": 100, "ignore": ["generated/"]}, ` +
				`"ignorePatterns": ["data/**"], "overrides": [{"files": ["source/generated/**"], "rules": {"no-var": "off"}}]}`,
		),
		// cohere reads format options from its settings alone, so an `.editorconfig` saying otherwise changes nothing.
		".editorconfig":             "root = true\n\n[*]\nindent_style = tab\nindent_size = 8\nmax_line_length = 60\n",
		"source/index.ts":           "",
		"source/generated/types.ts": "",
		"shared/Shared.json":        `{"format": {"semi": false, "tabWidth": 2}}`,
		"packages/web/" +
			settings_file.FileName: settings_fixture.CohereTypeScript(
			`{"extends": "../../shared/Shared.json", "format": {"tabWidth": 8}, ` +
				`"ignorePatterns": ["dist/**"]}`,
		),
		"packages/web/.editorconfig":         "[*.ts]\nindent_size = 2\n",
		"packages/web/components/Button.tsx": "",
		"packages/structure/" +
			settings_file.FileName: settings_fixture.CohereTypeScript(`{"extends": "cohere:system-inc/structure"}`),
		"packages/structure/source/main.ts":       "",
		"packages/structure/inner/source/main.ts": "",
		"packages/structure/inner/" +
			settings_file.FileName: settings_fixture.CohereTypeScript(`{"extends": "cohere:system-inc/structure", ` +
			`"format": {"printWidth": 80}}`),
		"packages/legacy/package.json":   `{"name": "legacy", "prettier": {"tabWidth": 2}}`,
		"packages/legacy/source/main.ts": "",
		"packages/plain/package.json":    `{"name": "plain"}`,
		"packages/plain/source/main.ts":  "",
		"packages/overridden/" + settings_file.FileName: settings_fixture.CohereTypeScript(`{"format": {"overrides": ` +
			`[{"files": "*.md", "options": {"printWidth": 80}}]}}`),
		"packages/overridden/notes.md": "",
	} {
		writeFile(test, filepath.Join(root, filepath.FromSlash(file)), contents)
	}

	standard, standardResolutionError := standardResolution()
	if standardResolutionError != nil {
		test.Fatal(standardResolutionError)
	}
	outsider := PrettierDefaults()
	outsider.PrintWidth = 100
	rootWant := resolveWant{
		options:        outsider,
		source:         filepath.Join(root, settings_file.FileName),
		formatIgnore:   []string{"generated/"},
		ignorePatterns: []string{"data/**"},
	}
	// The nearer settings' own block decides, over Prettier's defaults: its base's `semi: false` is not merged in.
	web := PrettierDefaults()
	web.TabWidth = 8
	webWant := resolveWant{
		options:        web,
		source:         filepath.Join(root, "packages", "web", settings_file.FileName),
		formatIgnore:   standard.FormatIgnore,
		ignorePatterns: []string{"dist/**"},
	}
	standardWant := resolveWant{
		options:               standard.Options,
		source:                filepath.Join(root, "packages", "structure", settings_file.FileName),
		formatIgnore:          standard.FormatIgnore,
		ignorePatternsFromSet: true,
	}
	innerWant := resolveWant{refusal: []string{
		filepath.Join(root, "packages", "structure", "inner", settings_file.FileName),
		"only the Nexus tier",
	}}
	legacyWant := resolveWant{
		refusal:  []string{filepath.Join(root, "packages", "legacy", "package.json")},
		leftover: true,
	}
	wants := map[string]resolveWant{
		".":                               rootWant,
		"source":                          rootWant,
		"source/generated":                rootWant,
		"shared":                          rootWant,
		"packages":                        rootWant,
		"packages/plain":                  rootWant,
		"packages/plain/source":           rootWant,
		"packages/web":                    webWant,
		"packages/web/components":         webWant,
		"packages/structure":              standardWant,
		"packages/structure/source":       standardWant,
		"packages/structure/inner":        innerWant,
		"packages/structure/inner/source": innerWant,
		"packages/legacy":                 legacyWant,
		"packages/legacy/source":          legacyWant,
		"packages/overridden": {refusal: []string{
			filepath.Join(root, "packages", "overridden", settings_file.FileName),
			`format option "overrides" is not one cohere applies`,
		}},
	}

	var directories []string
	walkError := filepath.WalkDir(root, func(path string, entry os.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if entry.IsDir() {
			directories = append(directories, path)
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	if len(directories) != len(wants) {
		test.Fatalf("the tree has %d directories and %d answers are written down: %v", len(directories), len(wants),
			directories)
	}

	// Parents before children, as a walk down meets them, then children before parents, so an answer remembered
	// for a parent and one remembered for a child are each asked of the other.
	reversed := slices.Clone(directories)
	slices.Reverse(reversed)
	for orderName, order := range map[string][]string{"parents first": directories, "children first": reversed} {
		resolver := NewResolver()
		for _, directory := range order {
			relative, relativeError := filepath.Rel(root, directory)
			if relativeError != nil {
				test.Fatal(relativeError)
			}
			remembered, rememberedError := resolver.Resolve(directory)
			// How the answer was reached is climb_test.go's to hold, and the reference doesn't say.
			remembered.Climb = nil
			reference, referenceError := resolveUnremembered(directory)
			if fmt.Sprint(rememberedError) != fmt.Sprint(referenceError) ||
				fmt.Sprintf("%+v", remembered) != fmt.Sprintf("%+v", reference) {
				test.Errorf("%s, %s: the Resolver answered %+v, %v; the walk %+v, %v", orderName, relative, remembered,
					rememberedError, reference, referenceError)
			}
			want, written := wants[filepath.ToSlash(relative)]
			if !written {
				test.Errorf("%s: no answer is written down for this directory", relative)
				continue
			}
			if want.refusal != nil {
				if rememberedError == nil ||
					errors.Is(rememberedError, ErrorPrettierConfigurationRemains) != want.leftover {
					test.Errorf("%s: resolved %+v, %v; want a refusal, leftover %v", relative, remembered,
						rememberedError, want.leftover)
					continue
				}
				for _, substring := range want.refusal {
					if !strings.Contains(rememberedError.Error(), substring) {
						test.Errorf("%s: the refusal %v does not say %q", relative, rememberedError, substring)
					}
				}
				continue
			}
			if rememberedError != nil {
				test.Errorf("%s: refused, %v", relative, rememberedError)
				continue
			}
			ignorePatternsAsWritten := slices.Equal(remembered.IgnorePatterns, want.ignorePatterns)
			if want.ignorePatternsFromSet {
				ignorePatternsAsWritten = len(remembered.IgnorePatterns) > 0 &&
					!slices.Contains(remembered.IgnorePatterns, "data/**")
			}
			if remembered.Options != want.options ||
				remembered.Source != want.source ||
				!slices.Equal(remembered.FormatIgnore, want.formatIgnore) ||
				!remembered.FormatIgnoreDeclared ||
				!ignorePatternsAsWritten {
				test.Errorf("%s: resolved %+v, want %+v", relative, remembered, want)
			}
		}
	}
}

// TestAnEditAnywhereInTheChainIsSeen: a remembered chain is used only while its files read what they
// did, so a later run sees an edit to the Nexus tier and to the project's own `extends`, even one that
// leaves the file's size unchanged.
func TestAnEditAnywhereInTheChainIsSeen(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	nexusTier := filepath.Join(root, "nexus", settings_file.NexusFileName)
	writeFile(test, nexusTier, `{"format": {"printWidth": 120}}`)
	writeFile(test, filepath.Join(root, "other", settings_file.NexusFileName), `{"format": {"printWidth": 90}}`)
	settings := filepath.Join(root, settings_file.FileName)
	writeFile(
		test,
		settings,
		settings_fixture.CohereTypeScript(`{"extends": "./nexus/`+settings_file.NexusFileName+`"}`),
	)

	width := func() int {
		test.Helper()
		resolution, resolveError := NewResolver().Resolve(filepath.Join(root, "source"))
		if resolveError != nil {
			test.Fatal(resolveError)
		}
		return resolution.Options.PrintWidth
	}
	if got := width(); got != 120 {
		test.Fatalf("print width %d, want the Nexus tier's 120", got)
	}

	writeFile(test, nexusTier, `{"format": {"printWidth": 100}}`)
	if got := width(); got != 100 {
		test.Fatalf("after the Nexus tier changed to 100 at the same size, a run read %d", got)
	}

	writeFile(
		test,
		settings,
		settings_fixture.CohereTypeScript(`{"extends": "./other/`+settings_file.NexusFileName+`"}`),
	)
	if got := width(); got != 90 {
		test.Fatalf("after the project's extends moved to another tier, a run read %d, want 90", got)
	}
}

// TestARememberedParentDoesNotAnswerForAChildWithLeftoverConfiguration: a Resolver that already knows a
// directory's options still walks a child that holds old Prettier config, and refuses it.
func TestARememberedParentDoesNotAnswerForAChildWithLeftoverConfiguration(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	project(test, root, standardBlock)
	writeFile(test, filepath.Join(root, "packages", "inner", ".prettierrc"), `{"printWidth": 120}`)

	resolver := NewResolver()
	if _, resolveError := resolver.Resolve(filepath.Join(root, "packages")); resolveError != nil {
		test.Fatal(resolveError)
	}
	if _, resolveError := resolver.Resolve(
		filepath.Join(root, "packages", "inner", "source"),
	); !errors.Is(resolveError, ErrorPrettierConfigurationRemains) {
		test.Fatalf("a child with a leftover resolved through its remembered parent: %v", resolveError)
	}
}

// A directory on the walk holding a retired settings file and not its replacement is refused by name, so the walk
// never passes it to settings further up, or to the standard format, as though it held none.
func TestTheWalkRefusesARetiredSettingsFileAlone(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFile(test, filepath.Join(root, settings_file.FileName), settings_fixture.CohereTypeScript(`{"rules": {}}`))
	writeFile(test, filepath.Join(root, "app", "CohereSettings.json"), `{"rules": {}}`)
	_, resolveError := Resolve(filepath.Join(root, "app"))
	if !errors.Is(resolveError, settings_file.ErrorRetired) {
		test.Fatalf("resolving below a lone CohereSettings.json gave %v, want its refusal", resolveError)
	}
}

// TestARepositorysRootDecidesItsFormat: inside a repository the Cohere.ts at its root decides how every folder of it
// formats (#r1wsj43). A submodule formats with its own, or with the standard format when it keeps none, never with its
// parent's options; a Cohere.ts in a plain folder is refused, naming the root's; and Prettier config left in a folder
// between a directory and its repository's root is still refused.
func TestARepositorysRootDecidesItsFormat(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	project(test, root, `{"tabWidth": 3, "printWidth": 90}`)
	writeFile(test, filepath.Join(root, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(test, filepath.Join(root, "bare", ".git"), "gitdir: ../.git/modules/bare\n")
	writeFile(test, filepath.Join(root, "bare", "source", "Thing.ts"), "")
	writeFile(test, filepath.Join(root, "own", ".git"), "gitdir: ../.git/modules/own\n")
	project(test, filepath.Join(root, "own"), `{"tabWidth": 6}`)
	writeFile(test, filepath.Join(root, "tools", settings_file.FileName), settings_fixture.CohereTypeScript(`{}`))
	writeFile(test, filepath.Join(root, "tools", "source", "Tool.ts"), "")
	writeFile(test, filepath.Join(root, "apps", ".prettierrc"), `{"tabWidth": 2}`)
	writeFile(test, filepath.Join(root, "apps", "source", "App.ts"), "")

	standard, standardResolutionError := standardResolution()
	if standardResolutionError != nil {
		test.Fatal(standardResolutionError)
	}
	bare, bareError := Resolve(filepath.Join(root, "bare", "source"))
	if bareError != nil {
		test.Fatal(bareError)
	}
	if bare.Source != "" || bare.Options != standard.Options {
		test.Errorf("a submodule with no settings resolved from %q to %+v, want the standard format's %+v", bare.Source,
			bare.Options, standard.Options)
	}
	own, ownError := Resolve(filepath.Join(root, "own"))
	if ownError != nil {
		test.Fatal(ownError)
	}
	if own.Source != filepath.Join(root, "own", settings_file.FileName) || own.Options.TabWidth != 6 {
		test.Errorf("a submodule with its own settings resolved from %q to %+v, want its own tab width 6", own.Source,
			own.Options)
	}
	if _, toolsError := Resolve(
		filepath.Join(root, "tools", "source"),
	); !errors.Is(toolsError, settings_file.ErrorPlainFolderSettings) ||
		!strings.Contains(toolsError.Error(), "tools/Cohere.ts") {
		test.Errorf("a plain folder's Cohere.ts resolved with %v, want its refusal by name", toolsError)
	}
	if _, appsError := Resolve(
		filepath.Join(root, "apps", "source"),
	); !errors.Is(appsError, ErrorPrettierConfigurationRemains) {
		test.Errorf("Prettier config between a folder and its repository's root resolved with %v, want its refusal",
			appsError)
	}
}

// TestAPlainFoldersSettingsTheRunLeavesOutAreNotRefused: a Cohere.ts in a folder the repository root's ignorePatterns
// match, or one its .gitignore leaves out, is read by nothing, as discovery leaves it alone, so resolving a directory
// there gives the root's options rather than its refusal (#r1wsj43). One the run reads is still refused.
func TestAPlainFoldersSettingsTheRunLeavesOutAreNotRefused(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	writeFile(test, filepath.Join(root, settings_file.NexusFileName), `{"format": {"tabWidth": 3}}`)
	writeFile(test, filepath.Join(root, settings_file.FileName), settings_fixture.CohereTypeScript(
		`{"extends": "./`+settings_file.NexusFileName+`", "ignorePatterns": ["fixtures/**"], "rules": {}}`,
	))
	writeFile(test, filepath.Join(root, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(test, filepath.Join(root, ".gitignore"), "scratch/\n")
	for _, folder := range []string{"fixtures", "scratch", "tools"} {
		writeFile(test, filepath.Join(root, folder, settings_file.FileName), settings_fixture.CohereTypeScript(`{}`))
		writeFile(test, filepath.Join(root, folder, "source", "Thing.ts"), "")
	}
	for _, folder := range []string{"fixtures", "scratch"} {
		resolution, resolveError := Resolve(filepath.Join(root, folder, "source"))
		if resolveError != nil || resolution.Options.TabWidth != 3 {
			test.Errorf("%s: resolved %+v (%v), want the root's tab width 3", folder, resolution.Options, resolveError)
		}
	}
	if _, toolsError := Resolve(filepath.Join(root, "tools", "source")); !errors.Is(
		toolsError,
		settings_file.ErrorPlainFolderSettings,
	) {
		test.Errorf("tools/Cohere.ts resolved with %v, want its refusal", toolsError)
	}
}
