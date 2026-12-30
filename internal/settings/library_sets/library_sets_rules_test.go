package library_sets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/core"
	"github.com/system-inc/cohere/internal/typescript_language/rules/nexus"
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
				{"source/capabilities/Thing.Test.ts", describedExpectError, nil},
				{"source/capabilities/Thing.Test.ts", "// @ts-ignore\nconst name: string = 1;\n",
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

// base-library lets a decorated class stand empty in every Base file, source and tests alike, Base's own idiom by a
// standing ruling (#hg6gdkz), and every other library set keeps no-extraneous-class strict: the same decorated empty
// class reports there. An empty class with no decorator reports in Base too. Read from the sets cohere carries.
func TestOnlyBaseLetsADecoratedClassStandEmpty(test *testing.T) {
	test.Parallel()
	const decorated = "function Service(target: unknown): void {}\n@Service\nexport class Registered {}\n"
	const undecorated = "export class Registered {}\n"
	for _, library := range Libraries {
		test.Run(library.Name, func(test *testing.T) {
			test.Parallel()
			set := loadSet(test, library)
			isBase := library.SetName() == "cohere:system-inc/base-library"
			for _, row := range []struct {
				file   string
				source string
				quiet  bool
			}{
				{"source/capabilities/Thing.ts", decorated, isBase},
				{"source/capabilities/Thing.Test.ts", decorated, isBase},
				{"source/capabilities/tests/Fixture.ts", decorated, isBase},
				{"source/capabilities/Thing.ts", undecorated, false},
			} {
				// A set writing the rule as a bare severity gives no element, which the rule reads as its defaults.
				raw := []byte("{}")
				elements := set.configuration.Resolve(filepath.Join(set.directory, filepath.FromSlash(row.file))).
					RawOptionsFor(typescript.NoExtraneousClass.Name)
				if len(elements) == 1 {
					raw = elements[0]
				}
				options, decodeError := typescript.DecodeNoExtraneousClassOptions(raw)
				if decodeError != nil {
					test.Fatalf("the set's options on %s do not decode as the rule reads them: %v", row.file,
						decodeError)
				}
				result := rule_testing.RunWithOptions(test, typescript.NoExtraneousClass, "/repository/"+row.file,
					row.source, options)
				if row.quiet {
					rule_testing.ExpectClean(test, result)
					continue
				}
				if len(result.Diagnostics) == 0 {
					test.Errorf("%s: an empty class on %s is quiet, want it reported", library.SetName(), row.file)
				}
			}
		})
	}
}

// A LibraryOptions row naming a set no library writes, a rule the set does not turn on, options that are not JSON, no
// reason, or a rule another row already gives options fails the generator by the rule's name, and a row for another
// library leaves this one's union alone.
func TestALibraryOptionsRowItCannotApplyFailsByName(test *testing.T) {
	test.Parallel()
	const rule = "@typescript-eslint/no-extraneous-class"
	library := Libraries[0]
	good := LibraryOption{Library: library.SetName(), Rule: rule, Options: `{"allowWithDecorator": true}`,
		Reason: "a reason"}
	union := map[string]ruling{rule: {}}
	if optionsError := declaredLibraryOptions(library, union, []LibraryOption{good}); optionsError != nil ||
		union[rule].declaredReason != "a reason" || len(union[rule].setting.Options) != 1 {
		test.Errorf("a row the set can apply gives %+v and %v", union[rule], optionsError)
	}
	other := map[string]ruling{rule: {}}
	if optionsError := declaredLibraryOptions(Libraries[1], other, []LibraryOption{good}); optionsError != nil ||
		other[rule].declaredReason != "" {
		test.Errorf("a row naming another library gives %+v and %v here", other[rule], optionsError)
	}
	for _, check := range []struct {
		rows  []LibraryOption
		union map[string]ruling
		want  string
	}{
		{[]LibraryOption{{Library: "cohere:system-inc/nobody", Rule: rule, Options: "{}", Reason: "r"}},
			map[string]ruling{rule: {}}, "no library"},
		{[]LibraryOption{good}, map[string]ruling{}, "does not turn on"},
		{[]LibraryOption{{Library: good.Library, Rule: rule, Options: "{", Reason: "r"}},
			map[string]ruling{rule: {}}, "not JSON"},
		{[]LibraryOption{{Library: good.Library, Rule: rule, Options: "{}", Reason: " "}},
			map[string]ruling{rule: {}}, "no reason"},
		{[]LibraryOption{good, good}, map[string]ruling{rule: {}}, "two options rows"},
	} {
		optionsError := declaredLibraryOptions(library, check.union, check.rows)
		if optionsError == nil || !strings.Contains(optionsError.Error(), rule) ||
			!strings.Contains(optionsError.Error(), check.want) {
			test.Errorf("the rows %+v fail with %v, want them named with %q", check.rows, optionsError, check.want)
		}
	}
}

// The Base set carries the Base chain's test override of no-use-before-define to test material: a test
// and a fixture in a `tests` folder take `classes: false`, so a class a function names before it is declared is
// quiet there, and the same fixture beside the product reads the rule's own options and reports. Read from the set
// cohere carries.
func TestNoUseBeforeDefineLetsTestMaterialNameAClassDeclaredLater(test *testing.T) {
	test.Parallel()
	index := slices.IndexFunc(Libraries, func(library Library) bool { return library.Name == "Base" })
	if index < 0 {
		test.Fatal("no library set is Base's, so nothing was read")
	}
	set := loadSet(test, Libraries[index])
	// make runs before Order is declared, so the rule's own options report its read, and `classes: false` leaves a read
	// in another function to the test.
	const source = "export function make(): object { return new Order(); }\nexport const early = make();\n" +
		"export class Order {}\n"
	for _, row := range []struct {
		file  string
		quiet bool
	}{
		{"source/modules/orders/Order.Test.ts", true},
		{"source/modules/orders/tests/Entities.ts", true},
		{"source/modules/orders/tests/fixtures/Entities.ts", true},
		{"source/modules/orders/Entities.ts", false},
		{"source/modules/orders/contests/Entities.ts", false},
	} {
		resolved := set.configuration.Resolve(filepath.Join(set.directory, filepath.FromSlash(row.file)))
		if !resolved.Enabled(core.NoUseBeforeDefine.Name) {
			test.Fatalf("the set leaves %s off on %s, so nothing was measured", core.NoUseBeforeDefine.Name, row.file)
		}
		// The rule's own options where the set gives none, its one element where the override gives it.
		var raw []byte
		if elements := resolved.RawOptionsFor(core.NoUseBeforeDefine.Name); len(elements) > 0 {
			raw = elements[len(elements)-1]
		}
		options, decodeError := core.DecodeNoUseBeforeDefineOptions(raw)
		if decodeError != nil {
			test.Fatalf("the set's options on %s do not decode as the rule reads them: %v", row.file, decodeError)
		}
		result := rule_testing.RunTypedWithOptions(test, core.NoUseBeforeDefine, row.file, source, options)
		if row.quiet {
			rule_testing.ExpectClean(test, result)
			continue
		}
		rule_testing.ExpectFindings(test, result, "usedBeforeDefined")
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

// structureLibrarySet is the set judging Structure's own repository, the one library whose own module
// networkServiceModule names.
const structureLibrarySet = "cohere:system-inc/structure-library"

// structureNetworkServiceModule is the module cohere:system-inc/structure names for networkServiceModule.
const structureNetworkServiceModule = "@structure/source/services/network/NetworkService"

// A library set drops every option key that names a module in a consumer's own tree (ConsumerLocations), so a rule
// that turns on carries none of a consumer's locations, but the sets a row's KeptBy names, whose own module the key
// names, keep it. Read from the sets cohere carries: cohere:system-inc/structure names Structure's NetworkService,
// which structure-library keeps, since it is Structure's own, and every other library set drops (#1247, #c8hbhd2).
func TestOnlyTheLibraryWhoseModuleItNamesKeepsAConsumerLocation(test *testing.T) {
	test.Parallel()
	for _, library := range Libraries {
		test.Run(library.Name, func(test *testing.T) {
			test.Parallel()
			set := loadSet(test, library)
			resolved := set.configuration.Resolve(filepath.Join(set.directory,
				filepath.FromSlash(library.RepresentativeFile)))
			// The pair and the set that keeps it are named here as well as read from the table, so emptying the
			// table, or its KeptBy, can't empty the test.
			const rule = "structure/network-no-direct-fetch"
			fetchOptions := resolved.RawOptionsFor(rule)
			if library.SetName() == structureLibrarySet {
				want := `{"networkServiceModule":"` + structureNetworkServiceModule + `"}`
				if len(fetchOptions) != 1 || compact(fetchOptions[0]) != want {
					test.Errorf("%s gives %s %s, want Structure's own NetworkService, %s", library.SetName(), rule,
						joinOptions(fetchOptions), want)
				}
			} else if len(fetchOptions) > 0 {
				test.Errorf("%s gives %s the consumer's networkServiceModule: %s", library.SetName(), rule,
					joinOptions(fetchOptions))
			}
			for _, location := range ConsumerLocations {
				kept := slices.Contains(location.KeptBy, library.SetName())
				carried := slices.ContainsFunc(resolved.RawOptionsFor(location.Rule),
					func(element json.RawMessage) bool {
						return strings.Contains(string(element), `"`+location.Key+`"`)
					})
				if carried != kept {
					test.Errorf("%s carries %s's %s: %v, and its row keeps it for this set: %v", library.SetName(),
						location.Rule, location.Key, carried, kept)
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
	kept, keptError := withoutConsumerLocations(Libraries[0], rule,
		[]json.RawMessage{json.RawMessage(`{"networkServiceModule":"@structure/x","other":true}`)})
	if keptError != nil || len(kept) != 1 || string(kept[0]) != `{"other":true}` {
		test.Errorf("dropping the key from a larger object gives %s, %v, want {\"other\":true}", kept, keptError)
	}
	bare, bareError := withoutConsumerLocations(Libraries[0], rule,
		[]json.RawMessage{json.RawMessage(`{"networkServiceModule":"@structure/x"}`)})
	if bareError != nil || bare != nil {
		test.Errorf("dropping the only key gives %s, %v, want no options", bare, bareError)
	}
	_, shapeError := withoutConsumerLocations(Libraries[0], rule, []json.RawMessage{json.RawMessage(`"a string"`)})
	if shapeError == nil || !strings.Contains(shapeError.Error(), rule) {
		test.Errorf("a string option gives %v, want an error naming %s", shapeError, rule)
	}
}

// The library a row's KeptBy names keeps the key, whatever else the object holds, and a library it does not name
// drops it.
func TestWithoutConsumerLocationsKeepsTheKeyForTheLibraryKeptByNames(test *testing.T) {
	test.Parallel()
	const rule = "structure/network-no-direct-fetch"
	options := []json.RawMessage{json.RawMessage(`{"networkServiceModule":"` + structureNetworkServiceModule + `"}`)}
	for _, library := range Libraries {
		got, dropError := withoutConsumerLocations(library, rule, options)
		if dropError != nil {
			test.Fatalf("%s: %v", library.SetName(), dropError)
		}
		if library.SetName() == structureLibrarySet {
			if len(got) != 1 || compact(got[0]) != compact(options[0]) {
				test.Errorf("%s drops the key it keeps: %s", library.SetName(), joinOptions(got))
			}
			continue
		}
		if got != nil {
			test.Errorf("%s keeps a consumer's location: %s", library.SetName(), joinOptions(got))
		}
	}
}

// A ConsumerLocations row whose KeptBy names a set no library writes, or that gives no reason for keeping, fails by
// the rule's name and the set's, so a misspelled set never drops the key from the library whose module it names. The
// table cohere carries passes.
func TestAKeptByNamingNoLibraryOrNoReasonFailsByName(test *testing.T) {
	test.Parallel()
	if keptByError := consumerLocationsKeptByError(ConsumerLocations, Libraries); keptByError != nil {
		test.Errorf("the table cohere carries fails: %v", keptByError)
	}
	const rule = "structure/network-no-direct-fetch"
	for _, check := range []struct {
		location ConsumerLocation
		want     string
	}{
		{ConsumerLocation{Rule: rule, Key: "networkServiceModule", KeptBy: []string{"cohere:system-inc/structures"},
			KeptReason: "a reason"}, "cohere:system-inc/structures"},
		{ConsumerLocation{Rule: rule, Key: "networkServiceModule", KeptBy: []string{structureLibrarySet}},
			"no KeptReason"},
	} {
		keptByError := consumerLocationsKeptByError([]ConsumerLocation{check.location}, Libraries)
		if keptByError == nil || !strings.Contains(keptByError.Error(), rule) ||
			!strings.Contains(keptByError.Error(), check.want) {
			test.Errorf("the row %+v fails with %v, want it named with %q", check.location, keptByError, check.want)
		}
	}
}

// projectImportSources are the consumer sets whose `allowed` list each library set takes for projectImportRule, named
// here as well as read from ProjectImportAllowances, so a row dropped from the table fails rather than leaving a
// library's contract out. A library set not named here takes none.
var projectImportSources = map[string]string{
	structureLibrarySet:              "cohere:system-inc/structure",
	"cohere:system-inc/base-library": "cohere:system-inc/base",
}

// allowedOf is projectImportRule's `allowed` list as configuration gives it, and whether it names a libraryDirectory,
// failing the test unless the rule is on with at most one option object.
func allowedOf(test *testing.T, configuration *settings.Configuration) ([]string, bool) {
	test.Helper()
	setting, configured := configuration.Rules[projectImportRule]
	if !configured || setting.Severity == settings.SeverityOff || len(setting.Options) > 1 {
		test.Fatalf("%s is not on with at most one option object: %s", projectImportRule, settingJson(setting))
	}
	if len(setting.Options) == 0 {
		return nil, false
	}
	var options nexus.BoundaryNoProjectImportOptions
	if decodeError := json.Unmarshal(setting.Options[0], &options); decodeError != nil {
		test.Fatalf("%s's options do not decode as the rule reads them: %v", projectImportRule, decodeError)
	}
	return options.Allowed, options.LibraryDirectory != ""
}

// Each library set's `allowed` list for projectImportRule is its source set's, exactly, with no libraryDirectory, so a
// new entry in a library's contract, written in the consumer set, reaches the library's own set when it is generated
// again, and fails here until it is. A library with no source allows nothing. Read from the sets cohere carries.
func TestEachLibrarySetAllowsExactlyItsSourceSetsProjectImports(test *testing.T) {
	test.Parallel()
	for _, library := range Libraries {
		test.Run(library.Name, func(test *testing.T) {
			test.Parallel()
			set := loadSet(test, library)
			allowed, namesDirectory := allowedOf(test, set.configuration)
			if namesDirectory {
				test.Errorf("%s names a libraryDirectory, which means nothing from the library's own root",
					library.SetName())
			}
			source, takesAllowed := projectImportSources[library.SetName()]
			row := slices.IndexFunc(ProjectImportAllowances, func(allowance ProjectImportAllowance) bool {
				return allowance.Library == library.SetName()
			})
			if takesAllowed != (row >= 0) || (row >= 0 && ProjectImportAllowances[row].Source != source) {
				test.Fatalf("ProjectImportAllowances does not name %s for %s", source, library.SetName())
			}
			if !takesAllowed {
				if allowed != nil {
					test.Errorf("%s allows %v, and its library takes no contract", library.SetName(), allowed)
				}
				return
			}
			sourceSet, loadError := loadChain(set.directory, ConsumerChain{Name: source, Extends: []string{source}},
				registry.Names())
			if loadError != nil {
				test.Fatal(loadError)
			}
			sourceAllowed, _ := allowedOf(test, sourceSet)
			if len(sourceAllowed) == 0 || !slices.Equal(allowed, sourceAllowed) {
				test.Errorf("%s allows %v, and %s allows %v: run %s", library.SetName(), allowed, source,
					sourceAllowed, regenerate)
			}
		})
	}
}

// projectImportRows are the imports projectImportRule is run on, from each library set cohere carries: Structure and
// Base import their contract's `@project/Project` quietly, and nexus may import nothing from @project/.
func TestProjectImportRowsFromTheLibrarySets(test *testing.T) {
	test.Parallel()
	const projectImport = "import { Project } from '@project/Project';\nexport const name = Project.name;\n"
	const otherImport = "import { Other } from '@project/Other';\nexport const other = Other;\n"
	for _, row := range []struct {
		set    string
		source string
		want   []string
	}{
		{structureLibrarySet, projectImport, nil},
		{structureLibrarySet, otherImport, []string{"forbiddenProjectImport"}},
		{"cohere:system-inc/base-library", projectImport, nil},
		{"cohere:system-inc/base-library", otherImport, []string{"forbiddenProjectImport"}},
		{"cohere:system-inc/nexus", projectImport, []string{"forbiddenProjectImport"}},
	} {
		index := slices.IndexFunc(Libraries, func(library Library) bool { return library.SetName() == row.set })
		if index < 0 {
			test.Fatalf("no library writes %s", row.set)
		}
		set := loadSet(test, Libraries[index])
		var options nexus.BoundaryNoProjectImportOptions
		for _, element := range set.configuration.Rules[projectImportRule].Options {
			if decodeError := json.Unmarshal(element, &options); decodeError != nil {
				test.Fatalf("%s's options do not decode: %v", row.set, decodeError)
			}
		}
		result := rule_testing.RunWithOptions(test, nexus.BoundaryNoProjectImport, "/repository/source/Thing.ts",
			row.source, options)
		if len(row.want) == 0 {
			rule_testing.ExpectClean(test, result)
			continue
		}
		rule_testing.ExpectFindings(test, result, row.want...)
	}
}

// structure-library's Tailwind settings are cohere:system-inc/structure's block with the entryPoint its
// SettingOverrides row names, Structure's own stylesheet, and every other key as the chain gives it. Read from the
// sets cohere carries.
func TestStructureLibraryReadsTailwindFromItsOwnStylesheet(test *testing.T) {
	test.Parallel()
	index := slices.IndexFunc(Libraries, func(library Library) bool { return library.SetName() == structureLibrarySet })
	if index < 0 {
		test.Fatalf("no library writes %s", structureLibrarySet)
	}
	set := loadSet(test, Libraries[index])
	const source = "cohere:system-inc/structure"
	sourceSet, loadError := loadChain(set.directory, ConsumerChain{Name: source, Extends: []string{source}},
		registry.Names())
	if loadError != nil {
		test.Fatal(loadError)
	}
	blocks := make([]map[string]json.RawMessage, 0, 2)
	for _, configuration := range []*settings.Configuration{set.configuration, sourceSet} {
		var block map[string]json.RawMessage
		if decodeError := json.Unmarshal(configuration.Settings["better-tailwindcss"], &block); decodeError != nil {
			test.Fatalf("settings[\"better-tailwindcss\"] is not an object: %v", decodeError)
		}
		blocks = append(blocks, block)
	}
	if entryPoint := compact(blocks[0]["entryPoint"]); entryPoint != `"./source/theme/styles/global.css"` {
		test.Errorf("structure-library's entryPoint is %s, want Structure's own stylesheet", entryPoint)
	}
	if len(blocks[0]) != len(blocks[1]) {
		test.Errorf("structure-library's block holds %d keys, and %s's %d", len(blocks[0]), source, len(blocks[1]))
	}
	for key, value := range blocks[1] {
		if key != "entryPoint" && compact(blocks[0][key]) != compact(value) {
			test.Errorf("structure-library's %s is %s, and %s's %s", key, blocks[0][key], source, value)
		}
	}
}

// A settings override for a namespace the chains do not share, or a declared row naming a set no library writes, no
// library at all, or giving no reason, fails by name.
func TestADeclaredPerLibraryRowItCannotApplyFailsByName(test *testing.T) {
	test.Parallel()
	if declaredError := declaredPerLibraryError(ProjectImportAllowances, SettingOverrides, Offs, Ons,
		Libraries); declaredError != nil {
		test.Errorf("the tables cohere carries fail: %v", declaredError)
	}
	override := SettingOverride{Library: structureLibrarySet, Namespace: "better-tailwindcss", Key: "entryPoint",
		Value: `"./a.css"`, Reason: "a reason"}
	_, unsharedError := withSettingOverrides(Libraries[len(Libraries)-1], map[string]json.RawMessage{},
		[]SettingOverride{override})
	if unsharedError == nil || !strings.Contains(unsharedError.Error(), `settings["better-tailwindcss"].entryPoint`) {
		test.Errorf("an override of an unshared namespace fails with %v", unsharedError)
	}
	for _, check := range []struct {
		allowances []ProjectImportAllowance
		overrides  []SettingOverride
		offs       []Off
		ons        []On
		want       string
	}{
		{[]ProjectImportAllowance{{Library: "cohere:system-inc/bases", Source: "cohere:system-inc/base",
			Reason: "a reason"}}, nil, nil, nil, "cohere:system-inc/bases"},
		{[]ProjectImportAllowance{{Library: structureLibrarySet, Source: "cohere:system-inc/structure"}}, nil, nil,
			nil, "gives no reason"},
		{nil, []SettingOverride{{Library: "cohere:system-inc/structures", Namespace: "better-tailwindcss",
			Key: "entryPoint", Value: `"./a.css"`, Reason: "a reason"}}, nil, nil, "cohere:system-inc/structures"},
		{nil, nil, []Off{{Rule: "nexus/correctness-no-date", Libraries: []string{"cohere:system-inc/structures"},
			Reason: "a reason"}}, nil, "cohere:system-inc/structures"},
		{nil, nil, []Off{{Rule: "nexus/correctness-no-date", Libraries: []string{structureLibrarySet}, Reason: " "}},
			nil, "gives no reason"},
		{nil, nil, []Off{{Rule: "nexus/correctness-no-date", Reason: "a reason"}}, nil, "no library set"},
		{nil, nil, nil, []On{{Rule: "nexus/correctness-no-load-time-work",
			Libraries: []string{"cohere:system-inc/structures"}, Reason: "a reason"}}, "cohere:system-inc/structures"},
		{nil, nil, nil, []On{{Rule: "nexus/correctness-no-load-time-work", Libraries: []string{structureLibrarySet},
			Reason: " "}}, "gives no reason"},
		{nil, nil, nil, []On{{Rule: "nexus/correctness-no-load-time-work", Reason: "a reason"}}, "no library set"},
	} {
		declaredError := declaredPerLibraryError(check.allowances, check.overrides, check.offs, check.ons, Libraries)
		if declaredError == nil || !strings.Contains(declaredError.Error(), check.want) {
			test.Errorf("%+v %+v %+v %+v fails with %v, want it named with %q", check.allowances, check.overrides,
				check.offs, check.ons, declaredError, check.want)
		}
	}
}

// Only Structure's own library set lets code read keyCode, which Safari alone still answers for a key that ends a word
// written with an input method, so every other library, and every project built on Structure, still hears that it's
// deprecated. Another deprecated member is reported in Structure too. Read from the sets cohere carries.
func TestOnlyStructureReadsKeyCode(test *testing.T) {
	test.Parallel()
	const file = "source/utilities/dom/KeyComposition.ts"
	const read = "/// <reference lib=\"dom\" />\n" +
		"export function isCompositionKey(event: KeyboardEvent): boolean { return event.%s === %s; }\n"
	type givenSet struct {
		name string
		set  loadedSet
	}
	given := []givenSet{}
	for _, library := range Libraries {
		given = append(given, givenSet{name: library.SetName(), set: loadSet(test, library)})
	}
	const project = "cohere:system-inc/structure"
	directory := test.TempDir()
	configuration, loadError := loadChain(directory, ConsumerChain{Name: project, Extends: []string{project}},
		registry.Names())
	if loadError != nil {
		test.Fatal(loadError)
	}
	given = append(given, givenSet{name: project, set: loadedSet{configuration: configuration, directory: directory}})
	for _, row := range given {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			// A set writing the rule as a bare severity gives no element, which the rule reads as its defaults.
			raw := []byte("{}")
			elements := row.set.configuration.Resolve(filepath.Join(row.set.directory, filepath.FromSlash(file))).
				RawOptionsFor(typescript.NoDeprecated.Name)
			if len(elements) == 1 {
				raw = elements[0]
			}
			options, decodeError := typescript.DecodeNoDeprecatedOptions(raw)
			if decodeError != nil {
				test.Fatalf("the set's options do not decode as the rule reads them: %v", decodeError)
			}
			for member, value := range map[string]string{"keyCode": "229", "charCode": "13"} {
				result := rule_testing.RunTypedWithOptions(test, typescript.NoDeprecated, "/repository/"+file,
					fmt.Sprintf(read, member, value), options)
				isQuiet := member == "keyCode" && row.name == "cohere:system-inc/structure-library"
				if isQuiet != (len(result.Diagnostics) == 0) {
					test.Errorf("%s: a read of %s has %d findings, want quiet to be %t", row.name, member,
						len(result.Diagnostics), isQuiet)
				}
			}
		})
	}
}

// Structure's own library set and the set of a project built on it name the same members of @types/react to
// adamic/no-optional-widening, so a component or a promise handed to React is judged alike on both sides (#84516d5).
func TestStructureAndItsProjectsNameTheSameReactMembers(test *testing.T) {
	test.Parallel()
	const rule = "adamic/no-optional-widening"
	read := map[string]string{}
	for _, name := range []string{"cohere:system-inc/structure-library", "cohere:system-inc/structure"} {
		directory := test.TempDir()
		configuration, loadError := loadChain(directory, ConsumerChain{Name: name, Extends: []string{name}},
			registry.Names())
		if loadError != nil {
			test.Fatal(loadError)
		}
		set := loadedSet{configuration: configuration, directory: directory}
		var compacted bytes.Buffer
		if compactError := json.Compact(&compacted, set.onlyOption(test, rule, "source/Thing.tsx")); compactError != nil {
			test.Fatal(compactError)
		}
		read[name] = compacted.String()
	}
	if own, project := read["cohere:system-inc/structure-library"], read["cohere:system-inc/structure"]; own != project ||
		strings.Count(own, `"declaration"`) != 3 {
		test.Errorf("Structure's own set gives %s and its projects' %s, want the same three members", own, project)
	}
}
