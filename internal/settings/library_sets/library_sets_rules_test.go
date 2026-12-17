package library_sets

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/core"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// loadedSet is a library set as a project extending it alone loads it, and the directory its files are read under.
type loadedSet struct {
	configuration *settings.Configuration
	directory     string
}

// loadSet loads the committed set a library names, so these tests read the options cohere carries rather than ones
// written beside them.
func loadSet(test *testing.T, library Library) loadedSet {
	test.Helper()
	directory := test.TempDir()
	setName := library.SetName()
	configuration, loadError := loadChain(directory, ConsumerChain{Name: setName, Extends: []string{setName}},
		registry.Names())
	if loadError != nil {
		test.Fatal(loadError)
	}
	return loadedSet{configuration: configuration, directory: directory}
}

// onlyOption is the one option element the set gives a rule on a file of the library's, from its root.
func (set loadedSet) onlyOption(test *testing.T, ruleName string, file string) []byte {
	test.Helper()
	elements := set.configuration.Resolve(filepath.Join(set.directory, filepath.FromSlash(file))).
		RawOptionsFor(ruleName)
	if len(elements) != 1 {
		test.Fatalf("the set gives %s %d option elements on %s, want one", ruleName, len(elements), file)
	}
	return elements[0]
}

// Every library set refuses all four directives in its code and lets a test write a described `@ts-expect-error`,
// read from the set cohere carries: a test file, and a file under a `tests` folder, take the declared exception, and
// `@ts-ignore` stays refused in a test (#c8hbhd2).
func TestBanTsCommentAllowsADescribedExpectErrorOnlyInTests(test *testing.T) {
	test.Parallel()
	const describedExpectError = "// @ts-expect-error: a number is not a string\nconst name: string = 1;\n"
	for _, library := range Libraries {
		test.Run(library.Name, func(test *testing.T) {
			test.Parallel()
			set := loadSet(test, library)
			for _, row := range []struct {
				file   string
				source string
				want   []string
			}{
				{"source/capabilities/Thing.ts", describedExpectError, []string{"tsDirectiveComment"}},
				{"source/capabilities/Thing.test.ts", describedExpectError, nil},
				{"source/capabilities/Thing.test.ts", "// @ts-ignore\nconst name: string = 1;\n",
					[]string{"tsIgnoreInsteadOfExpectError"}},
				{"source/capabilities/tests/Fixture.ts", describedExpectError, nil},
			} {
				raw := set.onlyOption(test, typescript.BanTsComment.Name, row.file)
				options, decodeError := typescript.DecodeBanTsCommentOptions(raw)
				if decodeError != nil {
					test.Fatalf("the set's options on %s do not decode as the rule reads them: %v", row.file,
						decodeError)
				}
				result := rule_testing.RunWithOptions(test, typescript.BanTsComment, "/repository/"+row.file,
					row.source, options)
				if len(row.want) == 0 {
					rule_testing.ExpectClean(test, result)
					continue
				}
				rule_testing.ExpectFindings(test, result, row.want...)
			}
		})
	}
}

// Every library set keeps the chains' ESC and BEL allowance for no-control-regex, read from the set cohere carries:
// a pattern matching ESC is quiet, and any other control character still reports.
func TestNoControlRegexAllowsOnlyEscapeAndBell(test *testing.T) {
	test.Parallel()
	for _, library := range Libraries {
		test.Run(library.Name, func(test *testing.T) {
			test.Parallel()
			set := loadSet(test, library)
			options, decodeError := core.DecodeNoControlRegexOptions(
				set.onlyOption(test, core.NoControlRegex.Name, library.RepresentativeFile))
			if decodeError != nil {
				test.Fatalf("the set's options do not decode as the rule reads them: %v", decodeError)
			}
			file := "/repository/" + library.RepresentativeFile
			rule_testing.ExpectClean(test, rule_testing.RunWithOptions(test, core.NoControlRegex, file,
				"const reset = /\\x1b\\[0m/;\nconst bell = /\\u0007/;\n", options))
			rule_testing.ExpectFindings(test, rule_testing.RunWithOptions(test, core.NoControlRegex, file,
				"const heading = /\\x01/;\n", options), "noControlRegex")
		})
	}
}
