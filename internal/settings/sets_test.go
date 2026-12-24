package settings

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// The rule sets cohere carries (#njhfftt): a configuration names one as `cohere:<name>`, and `extends`
// takes a list, so a project composes sets that each sit on the same base.

// withSetFiles replaces the embedded sets with files for one test.
func withSetFiles(test *testing.T, files map[string]string) {
	test.Helper()
	replacement := fstest.MapFS{}
	for name, contents := range files {
		replacement[name+".json"] = &fstest.MapFile{Data: []byte(contents)}
	}
	settings_chain.ReplaceSetFilesForTest(test, replacement)
}

// rootSets are the sets that extend nothing: cohere:adamic, the soundness rules, and cohere:style, the
// taste rules, which cohere:typescript composes (#drbrp8c). Every other set sits on cohere:typescript.
var rootSets = []string{settings_file.SetPrefix + "adamic", settings_file.SetPrefix + "style"}

func TestEverySetCohereCarriesLoads(test *testing.T) {
	test.Parallel()
	names, setNamesError := settings_chain.SetNames()
	if setNamesError != nil {
		test.Fatal(setNamesError)
	}
	if len(names) < 3 {
		test.Fatalf("cohere carries %d sets (%v); the embedded tree did not load", len(names), names)
	}
	for _, name := range names {
		directory := writeConfigs(
			test,
			map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "` + name + `"}`)},
		)
		loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
		if len(loaded.Rules) == 0 {
			test.Errorf("%s loaded with no rules", name)
		}
		chain := loaded.Sources[1:]
		if slices.Contains(rootSets, name) {
			if !reflect.DeepEqual(chain, []string{name}) {
				test.Errorf("%s is a root set and extends nothing, but its sources are %v", name, loaded.Sources)
			}
			continue
		}
		if !slices.Contains(chain, settings_file.SetPrefix+"typescript") {
			test.Errorf("%s does not sit on cohere:typescript: its sources are %v", name, loaded.Sources)
		}
		for _, root := range rootSets {
			if !slices.Contains(chain, root) {
				test.Errorf("%s does not reach %s: its sources are %v", name, root, loaded.Sources)
			}
		}
	}
}

// Discovery's folder check is on in every set cohere carries but cohere:adamic, as an error with no off reason left
// (#zyq63kk): every set but cohere:adamic reaches cohere:style, which turns it on, and cohere:adamic never names it.
func TestTheFolderCheckIsOnInEverySetThatReachesStyle(test *testing.T) {
	test.Parallel()
	names, setNamesError := settings_chain.SetNames()
	if setNamesError != nil {
		test.Fatal(setNamesError)
	}
	for _, name := range names {
		directory := writeConfigs(
			test,
			map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "` + name + `"}`)},
		)
		loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
		setting, configured := loaded.Rules[AbbreviatedFolderName]
		if name == settings_file.SetPrefix+"adamic" {
			if configured {
				test.Errorf("%s configures the folder check, which only cohere:style rules on", name)
			}
			continue
		}
		if !configured || setting.Severity != SeverityError {
			test.Errorf("%s gives the folder check %+v (configured %t), want error", name, setting, configured)
		}
		if reason, found := loaded.OffReasonFor(AbbreviatedFolderName); found {
			test.Errorf("%s still gives the folder check an off reason, %+v", name, reason)
		}
	}
}

// nexus/consistency-no-interface-prefix comes only with cohere:style, which asks a type's name for its suffix too
// (#hg1x8sk). The name it gives where the I belongs to the word, InodeInterface for `INode`, answers both rules, so a
// set that asks for no suffix has no use for it: cohere:adamic never names it, and no set but cohere:style does.
func TestTheInterfacePrefixRuleComesOnlyWithCohereStyle(test *testing.T) {
	test.Parallel()
	const prefixRule = "nexus/consistency-no-interface-prefix"
	const suffixRule = "nexus/consistency-require-type-suffix"
	names, setNamesError := settings_chain.SetNames()
	if setNamesError != nil {
		test.Fatal(setNamesError)
	}
	for _, name := range names {
		contents, readError := settings_chain.SourceContents(name)
		if readError != nil {
			test.Fatal(readError)
		}
		isStyle := name == settings_file.SetPrefix+"style"
		if isNamed := strings.Contains(string(contents), `"`+prefixRule+`"`); isNamed != isStyle {
			test.Errorf("%s names %s: %t, want only cohere:style to", name, prefixRule, isNamed)
		}
		directory := writeConfigs(
			test,
			map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "` + name + `"}`)},
		)
		loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
		if name == settings_file.SetPrefix+"adamic" {
			if setting, configured := loaded.Rules[prefixRule]; configured {
				test.Errorf("%s gives %s %+v, want it unnamed", name, prefixRule, setting)
			}
			continue
		}
		for _, rule := range []string{prefixRule, suffixRule} {
			if severity := loaded.Rules[rule].Severity; severity != SeverityError {
				test.Errorf("%s gives %s %v, want error, as cohere:style has it", name, rule, severity)
			}
		}
	}
}

// adamic/no-prototype-member-copy is off in every set cohere carries while #pfkn5cr decides what takes its place:
// cohere:adamic holds it off and says why, every set over it follows, and cohere:style never names it. A project that
// turns it on by name over any set has it on.
func TestThePrototypeMemberCopyRuleIsOffInEverySetAndOnByName(test *testing.T) {
	test.Parallel()
	const rule = "adamic/no-prototype-member-copy"
	names, setNamesError := settings_chain.SetNames()
	if setNamesError != nil {
		test.Fatal(setNamesError)
	}
	for _, name := range names {
		directory := writeConfigs(
			test,
			map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "` + name + `"}`)},
		)
		loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
		setting, configured := loaded.Rules[rule]
		if configured != (name != settings_file.SetPrefix+"style") || setting.Severity != SeverityOff {
			test.Errorf("%s gives %s %+v (configured %t), want it off, and unnamed in cohere:style alone", name, rule,
				setting, configured)
		}
		// A project under our tiers says why it sets a rule differently from its set.
		departures := ""
		if configured {
			departures = `, "departures": {"` + rule + `": "This project wants it now."}`
			if reason, found := loaded.OffReasonFor(rule); !found || !strings.Contains(reason.Reason, "#pfkn5cr") {
				test.Errorf("%s says %s is off because %q, want the task that decides what takes its place", name,
					rule, reason.Reason)
			}
		}
		byName := writeConfigs(test, map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends": "` + name + `", "rules": {"` + rule + `": "error"}` + departures + `}`)})
		if turnedOn := loadOrFail(test, filepath.Join(byName, "Cohere.ts")).Rules[rule]; turnedOn.Severity !=
			SeverityError {
			test.Errorf("a project that turns %s on over %s has it %+v, want error", rule, name, turnedOn)
		}
	}
}

// cohere:style and the cohere:system-inc/ tiers each resolve to their own set (#qnjvzh3). The lookup
// is exact after the cohere: prefix, so no set name reaches another that it begins like.
func TestCohereStyleAndTheSystemIncTiersResolveToThemselves(test *testing.T) {
	test.Parallel()
	for _, name := range []string{"cohere:style", "cohere:system-inc/structure", "cohere:system-inc/base"} {
		directory := writeConfigs(
			test,
			map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "` + name + `"}`)},
		)
		loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
		if loaded.Sources[1] != name {
			test.Errorf("%s resolved to %s first: its sources are %v", name, loaded.Sources[1], loaded.Sources)
		}
	}
	// cohere:style extends nothing, and each tier reaches it only through cohere:typescript.
	directory := writeConfigs(
		test,
		map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:style"}`)},
	)
	if sources := loadOrFail(test, filepath.Join(directory, "Cohere.ts")).Sources; len(sources) != 2 {
		test.Errorf("cohere:style should load alone, and its sources are %v", sources)
	}
	// A name that doesn't exist is refused rather than matched to a set it begins like.
	if _, sourceContentsError := settings_chain.SourceContents("cohere:system"); sourceContentsError == nil {
		test.Error("cohere:system, which is no set, resolved to something")
	}
}

// cohere:style asks consistent-type-imports for type-only names inline (#76rs2g8), `import { a, type B }`, the one
// statement per module the import organizer writes, rather than a second `import type` statement it would merge.
func TestCohereStyleWritesTypeOnlyNamesInline(test *testing.T) {
	test.Parallel()
	directory := writeConfigs(
		test,
		map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:style"}`)},
	)
	setting, configured := loadOrFail(test, filepath.Join(directory, "Cohere.ts")).
		Rules["@typescript-eslint/consistent-type-imports"]
	if !configured || setting.Severity != SeverityError || len(setting.Options) != 1 {
		test.Fatalf("cohere:style gives consistent-type-imports %+v (configured %t), want error with options",
			setting, configured)
	}
	var options struct {
		Prefer   string `json:"prefer"`
		FixStyle string `json:"fixStyle"`
	}
	if decodeError := json.Unmarshal(setting.Options[0], &options); decodeError != nil {
		test.Fatalf("decoding the options %s: %v", setting.Options[0], decodeError)
	}
	if options.Prefer != "type-imports" || options.FixStyle != "inline-type-imports" {
		test.Errorf("cohere:style's consistent-type-imports options are %+v, want type-imports, inline-type-imports",
			options)
	}
}

// Not parallel: it swaps settings_file's set files for its own sets through withSetFiles, which every test
// that reads a set would see.
func TestASetIsReadFromTheBinaryAndNamedAsASet(test *testing.T) {
	withSetFiles(test, map[string]string{
		"typescript": `{"rules": {"no-var": "error"}}`,
		"react":      `{"extends": "cohere:typescript", "rules": {"react/no-danger": "error"}}`,
	})
	directory := writeConfigs(
		test,
		map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:react"}`)},
	)
	loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))

	for _, name := range []string{"no-var", "react/no-danger"} {
		if loaded.Rules[name].Severity != SeverityError {
			test.Errorf("%s is %v; the set chain must reach it", name, loaded.Rules[name].Severity)
		}
	}
	want := []string{filepath.Join(directory, "Cohere.ts"), "cohere:react", "cohere:typescript"}
	if !reflect.DeepEqual(loaded.Sources, want) {
		test.Errorf("sources are %v, want %v", loaded.Sources, want)
	}
	if onDisk := settings_file.SourcesOnDisk(loaded.Sources); !reflect.DeepEqual(onDisk, want[:1]) {
		test.Errorf("sources on disk are %v, want only the project's file", onDisk)
	}
}

func TestAListReadsASharedBaseOnceAsTheOutermostLayer(test *testing.T) {
	test.Parallel()
	directory := writeConfigs(test, map[string]string{
		"base.json":  `{"rules": {"no-var": "error"}}`,
		"react.json": `{"extends": "./base.json", "rules": {"react/no-danger": "error"}}`,
		"next.json":  `{"extends": "./base.json", "rules": {"next/no-img-element": "error"}}`,
		"Cohere.ts":  settings_fixture.CohereTypeScript(`{"extends": ["./react.json", "./next.json"]}`),
	})
	loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))

	for _, name := range []string{"no-var", "react/no-danger", "next/no-img-element"} {
		if loaded.Rules[name].Severity != SeverityError {
			test.Errorf("%s is %v; every listed chain must reach the project", name, loaded.Rules[name].Severity)
		}
	}
	// Outermost last: the project, then the list in reverse of how it applies, then the shared base,
	// once. A base read twice would apply again after react and silently undo anything react set.
	want := []string{"Cohere.ts", "next.json", "react.json", "base.json"}
	if len(loaded.Sources) != len(want) {
		test.Fatalf("sources are %v, want %v", loaded.Sources, want)
	}
	for index, source := range loaded.Sources {
		if filepath.Base(source) != want[index] {
			test.Fatalf("sources are %v, want %v", loaded.Sources, want)
		}
	}
}

func TestARuleTwoUnrelatedLayersConfigureIsRefused(test *testing.T) {
	test.Parallel()
	// Baseline first: the same composition, each rule in one set, loads. Without it the refusal
	// below could be coming from anything about the shape.
	disjoint := writeConfigs(test, map[string]string{
		"base.json":  `{"rules": {"no-var": "error"}}`,
		"react.json": `{"extends": "./base.json", "rules": {"eqeqeq": "error"}}`,
		"next.json":  `{"extends": "./base.json", "rules": {"no-eval": "error"}}`,
		"Cohere.ts":  settings_fixture.CohereTypeScript(`{"extends": ["./react.json", "./next.json"]}`),
	})
	loadOrFail(test, filepath.Join(disjoint, "Cohere.ts"))

	// Both orders, so the refusal is not an accident of which set the list names first.
	for _, order := range []string{`["./react.json", "./next.json"]`, `["./next.json", "./react.json"]`} {
		directory := writeConfigs(test, map[string]string{
			"base.json":  `{"rules": {"no-var": "error"}}`,
			"react.json": `{"extends": "./base.json", "rules": {"eqeqeq": "error"}}`,
			"next.json":  `{"extends": "./base.json", "rules": {"eqeqeq": "warn"}}`,
			"Cohere.ts":  settings_fixture.CohereTypeScript(`{"extends": ` + order + `}`),
		})
		refusedWith(test, filepath.Join(directory, "Cohere.ts"), `"eqeqeq" is configured by both`)
	}

	// A file that extends both may still set the rule: it extends each of them, so it departs as any
	// project does, with a reason.
	departing := writeConfigs(test, map[string]string{
		"base.json":  `{"rules": {"no-var": "error"}}`,
		"react.json": `{"extends": "./base.json", "rules": {"eqeqeq": "error"}}`,
		"next.json":  `{"extends": "./base.json", "rules": {"no-eval": "error"}}`,
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends": ["./react.json", "./next.json"], "rules": {"eqeqeq": "off"},
			"departures": {"eqeqeq": "this project compares loosely on purpose"}}`,
		),
	})
	loaded := loadOrFail(test, filepath.Join(departing, "Cohere.ts"))
	if loaded.Rules["eqeqeq"].Severity != SeverityOff {
		test.Errorf("eqeqeq is %v; the project extending both sets may set it", loaded.Rules["eqeqeq"].Severity)
	}
}

func TestAnUnknownSetIsRefusedNamingTheSetsThereAre(test *testing.T) {
	test.Parallel()
	directory := writeConfigs(
		test,
		map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:typescirpt"}`)},
	)
	refusedWith(test, filepath.Join(directory, "Cohere.ts"), "the sets are cohere:")
	_, loadError := Load(filepath.Join(directory, "Cohere.ts"))
	if loadError == nil || !strings.Contains(loadError.Error(), "cohere:typescript") {
		test.Errorf("the refusal must name the set that was meant: %v", loadError)
	}
}

// Not parallel: it swaps settings_file's set files for its own sets through withSetFiles, which every test
// that reads a set would see.
func TestASetMayExtendOnlySets(test *testing.T) {
	withSetFiles(test, map[string]string{
		"typescript": `{"rules": {"no-var": "error"}}`,
		"react":      `{"extends": "./typescript.json", "rules": {"eqeqeq": "error"}}`,
	})
	directory := writeConfigs(
		test,
		map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:react"}`)},
	)
	refusedWith(test, filepath.Join(directory, "Cohere.ts"), "a set may extend only other sets")
}

func TestExtendsTakesOneSourceOrAListOfThem(test *testing.T) {
	test.Parallel()
	for _, extends := range []string{`""`, `[]`} {
		directory := writeConfigs(
			test,
			map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(
				`{"extends": ` + extends + `, "rules": {"no-var": "error"}}`,
			)},
		)
		loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
		if len(loaded.Sources) != 1 {
			test.Errorf("extends %s read %v; it names nothing", extends, loaded.Sources)
		}
	}
	for extends, want := range map[string]string{
		`[""]`:     "lists an empty entry",
		`3`:        "names a path or a rule set, or a list of them",
		`{"a": 1}`: "names a path or a rule set, or a list of them",
		`["a", 2]`: "names a path or a rule set, or a list of them",
	} {
		directory := writeConfigs(
			test,
			map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": ` + extends + `}`)},
		)
		refusedWith(test, filepath.Join(directory, "Cohere.ts"), want)
	}
}
