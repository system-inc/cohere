package library_sets

import (
	"encoding/json"
	"path/filepath"
	"strings"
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

// Every library set keeps the chains' allowance of the escape and bell bytes for no-control-regex, read from the set
// cohere carries: a pattern matching escape is quiet, and any other control character still reports.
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

// A library set drops every option key that names a module in a consumer's own tree (ConsumerLocations), so a rule
// that turns on carries none of a consumer's locations. Read from the sets cohere carries, and against the chains:
// cohere:system-inc/structure names Structure's NetworkService, and no library set does (#1247, #c8hbhd2).
func TestALibrarySetCarriesNoConsumersModuleLocation(test *testing.T) {
	test.Parallel()
	for _, library := range Libraries {
		test.Run(library.Name, func(test *testing.T) {
			test.Parallel()
			set := loadSet(test, library)
			resolved := set.configuration.Resolve(filepath.Join(set.directory,
				filepath.FromSlash(library.RepresentativeFile)))
			// The pair is named here as well as read from the table, so emptying the table can't empty the test.
			locations := append([]ConsumerLocation{{
				Rule: "structure/network-no-direct-fetch",
				Key:  "networkServiceModule",
			}}, ConsumerLocations...)
			for _, location := range locations {
				for _, element := range resolved.RawOptionsFor(location.Rule) {
					if strings.Contains(string(element), `"`+location.Key+`"`) {
						test.Errorf("%s gives %s the consumer's %s: %s", library.SetName(), location.Rule,
							location.Key, element)
					}
				}
			}
		})
	}
}

// A ConsumerLocations key is dropped from one option object, leaving the rule bare once nothing else is left, and
// an options shape the table can't read fails by the rule's name rather than keeping the location.
func TestWithoutConsumerLocationsDropsTheKeyOrFailsByName(test *testing.T) {
	test.Parallel()
	const rule = "structure/network-no-direct-fetch"
	kept, keptError := withoutConsumerLocations(rule,
		[]json.RawMessage{json.RawMessage(`{"networkServiceModule":"@structure/x","other":true}`)})
	if keptError != nil || len(kept) != 1 || string(kept[0]) != `{"other":true}` {
		test.Errorf("dropping the key from a larger object gives %s, %v, want {\"other\":true}", kept, keptError)
	}
	bare, bareError := withoutConsumerLocations(rule,
		[]json.RawMessage{json.RawMessage(`{"networkServiceModule":"@structure/x"}`)})
	if bareError != nil || bare != nil {
		test.Errorf("dropping the only key gives %s, %v, want no options", bare, bareError)
	}
	_, shapeError := withoutConsumerLocations(rule, []json.RawMessage{json.RawMessage(`"a string"`)})
	if shapeError == nil || !strings.Contains(shapeError.Error(), rule) {
		test.Errorf("a string option gives %v, want an error naming %s", shapeError, rule)
	}
}
