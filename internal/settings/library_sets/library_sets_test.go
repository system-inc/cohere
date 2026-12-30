package library_sets

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/settings/sets"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
)

// regenerate is the command that writes the library sets again, for a failure to name.
const regenerate = "go run ./command/steward exec -- go run ./" + Generator

// The library sets cohere carries are what the generator writes from the consumer sets today, byte for byte. So a
// consumer set that turns a rule on, or sets a stricter option, fails here until the library sets are written
// again, and a hand edit to one fails here as well (#c8hbhd2).
func TestTheLibrarySetsAreWhatTheGeneratorWrites(test *testing.T) {
	test.Parallel()
	files, _, buildError := Build(test.TempDir(), registry.Names())
	if buildError != nil {
		test.Fatal(buildError)
	}
	if len(files) != len(Libraries) {
		test.Fatalf("the generator wrote %d files for %d libraries", len(files), len(Libraries))
	}
	for _, library := range Libraries {
		committed, readError := sets.Files.ReadFile(library.SetFile)
		if readError != nil {
			test.Errorf("%s is not among the sets cohere carries: %v. Run %s", library.SetFile, readError, regenerate)
			continue
		}
		if generated := files[SetsDirectory+"/"+library.SetFile]; string(committed) != string(generated) {
			test.Errorf("%s is not what the generator writes from the consumer sets: run %s", library.SetFile,
				regenerate)
		}
	}
}

// Every set a row recognizing a library's own repository gives, by its tree or by an enclosing project's alias, is a
// library set the generator writes, so a library left out of Libraries fails here by its set's name rather than
// leaving its repository on a set nothing writes again (#c8hbhd2).
func TestEveryOwnRepositoryRowsSetIsALibraryTheGeneratorWrites(test *testing.T) {
	test.Parallel()
	written := map[string]bool{}
	for _, library := range Libraries {
		written[library.SetName()] = true
	}
	given := map[string]bool{}
	for _, recognition := range settings_file.Recognitions {
		if recognition.Marker == "" && recognition.AliasRoot == "" {
			continue
		}
		for _, set := range recognition.Extends {
			given[set] = true
			if !written[set] {
				test.Errorf("%s's own repository row gives %s, which no library in Libraries writes",
					recognition.Library, set)
			}
		}
	}
	if len(given) != len(Libraries) {
		test.Errorf("the rows recognizing a library's own repository give %d sets, and Libraries writes %d",
			len(given), len(Libraries))
	}
}

// Each library set, loaded as a project extending it alone loads it, turns on exactly its union on the library's
// own file, with each rule an Ons row names for the library in it: every rule at error with the union's options, and
// nothing more, but each rule an Offs row names for the library, which is off with the row's reason. The loader holds
// the set's departures to the rules it sets differently from cohere:typescript, so a set that loads at all wrote those
// right.
func TestEachLibrarySetResolvesToItsUnionOnTheLibrarysOwnFile(test *testing.T) {
	test.Parallel()
	names := registry.Names()
	scratch := test.TempDir()
	base, baseError := loadBase(scratch, names)
	if baseError != nil {
		test.Fatal(baseError)
	}
	for _, library := range Libraries {
		file := filepath.Join(scratch, filepath.FromSlash(library.RepresentativeFile))
		resolutions := make([]chainResolution, 0, len(library.Consumers))
		for _, chain := range library.Consumers {
			configuration, loadError := loadChain(scratch, chain, names)
			if loadError != nil {
				test.Fatal(loadError)
			}
			resolutions = append(resolutions, chainResolution{
				chain:         chain,
				configuration: configuration,
				resolved:      configuration.Resolve(file),
			})
		}
		projectImport, projectImportError := projectImportSetting(scratch, library, names)
		if projectImportError != nil {
			test.Fatal(projectImportError)
		}
		union, unionError := unionOf(library, base.configuration.Resolve(file), resolutions, projectImport)
		if unionError != nil {
			test.Fatal(unionError)
		}
		if _, onsError := declaredOns(library, union, Ons); onsError != nil {
			test.Fatal(onsError)
		}
		if optionsError := declaredLibraryOptions(library, union, LibraryOptions); optionsError != nil {
			test.Fatal(optionsError)
		}
		setName := library.SetName()
		set, loadError := loadChain(scratch, ConsumerChain{Name: setName, Extends: []string{setName}}, names)
		if loadError != nil {
			test.Errorf("%s does not load: %v", setName, loadError)
			continue
		}
		resolved := set.Resolve(file)
		offs := map[string]string{}
		for _, off := range Offs {
			if slices.Contains(off.Libraries, setName) {
				offs[off.Rule] = off.Reason
			}
		}
		for name, reason := range offs {
			if setting := resolved.Rules[name]; setting.Severity != settings.SeverityOff {
				test.Errorf("%s gives %s %s on %s, and an Offs row turns it off there", setName, name,
					settingJson(setting), library.RepresentativeFile)
			}
			if offReason, reasoned := set.OffReasonFor(name); !reasoned || offReason.Reason != reason {
				test.Errorf("%s says %s is off because %q, want its Offs row's %q", setName, name, offReason.Reason,
					reason)
			}
		}
		for name, ruling := range union {
			if _, off := offs[name]; off {
				continue
			}
			setting, configured := resolved.Rules[name]
			if !configured {
				test.Errorf("%s leaves %s unconfigured on %s, want its union's %s", setName, name,
					library.RepresentativeFile, settingJson(ruling.setting))
				continue
			}
			if !sameSetting(setting, ruling.setting) {
				test.Errorf("%s gives %s %s on %s, want its union's %s", setName, name, settingJson(setting),
					library.RepresentativeFile, settingJson(ruling.setting))
			}
		}
		for name, setting := range resolved.Rules {
			if _, inUnion := union[name]; setting.Severity != settings.SeverityOff && !inUnion {
				test.Errorf("%s turns on %s, which no consumer chain and not cohere:typescript turns on", setName, name)
			}
		}
	}
}

// bareProjectImport is projectImportRule as a library with no ProjectImportAllowances row gets it, for the unions
// these tests build by hand.
var bareProjectImport = settings.RuleSetting{Severity: settings.SeverityError}

// fakeChains are two chains resolved by hand, each giving rule the options written.
func fakeChains(rule string, options ...string) []chainResolution {
	resolutions := make([]chainResolution, 0, len(options))
	for index, option := range options {
		setting := settings.RuleSetting{Severity: settings.SeverityError}
		if option != "" {
			setting.Options = []json.RawMessage{json.RawMessage(option)}
		}
		resolutions = append(resolutions, chainResolution{
			chain:    ConsumerChain{Name: []string{"the first chain", "the second chain"}[index]},
			resolved: settings.Resolved{Rules: map[string]settings.RuleSetting{rule: setting}},
		})
	}
	return resolutions
}

// A rule two chains give different options, with no ranking row to say which is stricter, fails the generator by
// the rule's name and every chain's value: the stricter is never guessed.
func TestADisagreementNoRankingRowResolvesFailsByTheRulesName(test *testing.T) {
	test.Parallel()
	const rule = "nexus/correctness-require-clock"
	_, unionError := unionOf(Libraries[0], settings.Resolved{}, fakeChains(rule, `{"a":1}`, `{"a":2}`),
		bareProjectImport)
	if unionError == nil {
		test.Fatal("a disagreement with no ranking row resolved")
	}
	for _, want := range []string{rule, "Rankings has no row", `the first chain gives ["error",{"a":1}]`,
		`the second chain gives ["error",{"a":2}]`} {
		if !strings.Contains(unionError.Error(), want) {
			test.Errorf("the failure reads %q, and does not say %q", unionError, want)
		}
	}

	// A ranked rule whose chains disagree on a key its row does not name fails as well.
	_, unrankedKeyError := unionOf(Libraries[0], settings.Resolved{},
		fakeChains("nexus/consistency-no-abbreviated-identifier", `{"capitalizedPrefixes":true}`, ``),
		bareProjectImport)
	if unrankedKeyError == nil || !strings.Contains(unrankedKeyError.Error(), `"capitalizedPrefixes"`) {
		test.Errorf("a disagreement on a key the row does not name reads %v", unrankedKeyError)
	}
}

// An allowance keeps what every chain grants: the entries every list holds, in the first's order, a boolean only
// where every chain sets it true, and nothing a chain leaves out. A key every chain sets alike is kept as it is.
func TestAnAllowanceKeepsWhatEveryChainGrants(test *testing.T) {
	test.Parallel()
	for _, check := range []struct {
		rule    string
		options []string
		want    string
	}{
		{"nexus/consistency-require-constant-casing",
			[]string{`{"frameworkConstantNames":["b","a","c"]}`, `{"frameworkConstantNames":["a","b"]}`},
			`["error",{"frameworkConstantNames":["b","a"]}]`},
		{"nexus/consistency-require-constant-casing",
			[]string{`{"frameworkConstantNames":["a"]}`, ``}, `"error"`},
		{"@typescript-eslint/no-extraneous-class",
			[]string{`{"allowWithDecorator":true}`, `{"allowWithDecorator":false}`}, `"error"`},
		{"nexus/consistency-no-abbreviated-identifier", []string{
			`{"capitalizedPrefixes":true,"frameworkParameterScopeNames":["x"]}`,
			`{"capitalizedPrefixes":true}`,
		}, `["error",{"capitalizedPrefixes":true}]`},
	} {
		union, unionError := unionOf(Libraries[0], settings.Resolved{}, fakeChains(check.rule, check.options...),
			bareProjectImport)
		if unionError != nil {
			test.Errorf("%s over %v: %v", check.rule, check.options, unionError)
			continue
		}
		if got := compact(settingJson(union[check.rule].setting)); got != check.want {
			test.Errorf("%s over %v is %s, want %s", check.rule, check.options, got, check.want)
		}
	}
}

// settingWritten is a setting as a set writes it, `"error"` or `["error", ...options]`, always at error.
func settingWritten(test *testing.T, written string) settings.RuleSetting {
	test.Helper()
	setting := settings.RuleSetting{Severity: settings.SeverityError}
	var elements []json.RawMessage
	if json.Unmarshal([]byte(written), &elements) == nil {
		setting.Options = elements[1:]
	}
	return setting
}

// writtenChains are chains resolved by hand, each giving rule its setting as written, in order.
func writtenChains(test *testing.T, rule string, chains []string) []chainResolution {
	test.Helper()
	resolutions := make([]chainResolution, 0, len(chains))
	for index, written := range chains {
		resolutions = append(resolutions, chainResolution{
			chain:    ConsumerChain{Name: []string{"the first chain", "the second chain"}[index]},
			resolved: settings.Resolved{Rules: map[string]settings.RuleSetting{rule: settingWritten(test, written)}},
		})
	}
	return resolutions
}

// cohere:typescript's form joins the ranking wherever it turns the rule on, since every chain inherits it: chains
// that agree with it keep it; chains that loosen it, by a row saying so, take it back; a restriction keeps what any
// of them names; and chains that agree among themselves and differ from it, with no row, fail by name.
func TestCohereTypeScriptsFormJoinsTheRanking(test *testing.T) {
	test.Parallel()
	for _, check := range []struct {
		rule   string
		base   string
		chains []string
		want   string
	}{
		{"nexus/correctness-require-clock", `["error",{"a":1}]`,
			[]string{`["error",{"a":1}]`, `["error",{"a":1}]`}, `["error",{"a":1}]`},
		{"@typescript-eslint/no-empty-object-type", `"error"`, []string{
			`["error",{"allowInterfaces":"with-single-extends"}]`,
			`["error",{"allowInterfaces":"with-single-extends"}]`,
		}, `"error"`},
		// no-control-regex keeps the form its row names, the escape and bell bytes, where every chain gives exactly it.
		{"no-control-regex", `"error"`, []string{
			`["error",{"allowedEscapes":["\u001b","\u0007"]}]`,
			`["error",{"allowedEscapes":["\u001b","\u0007"]}]`,
		}, `["error",{"allowedEscapes":["\u001b","\u0007"]}]`},
		// Chains that agree on any other form, or disagree, are intersected with cohere:typescript's bare form.
		{"no-control-regex", `"error"`,
			[]string{`["error",{"allowedEscapes":["a"]}]`, `["error",{"allowedEscapes":["a"]}]`}, `"error"`},
		{"no-control-regex", `"error"`, []string{
			`["error",{"allowedEscapes":["\u001b","\u0007"]}]`,
			`["error",{"allowedEscapes":["\u001b"]}]`,
		}, `"error"`},
		{"no-restricted-globals", `["error","a","b"]`,
			[]string{`["error",{"name":"c"},"a","b"]`, `["error","a"]`}, `["error",{"name":"c"},"a","b"]`},
	} {
		resolutions := writtenChains(test, check.rule, check.chains)
		baseResolved := settings.Resolved{Rules: map[string]settings.RuleSetting{
			check.rule: settingWritten(test, check.base),
		}}
		union, unionError := unionOf(Libraries[0], baseResolved, resolutions, bareProjectImport)
		if unionError != nil {
			test.Errorf("%s: %v", check.rule, unionError)
			continue
		}
		if got := compact(settingJson(union[check.rule].setting)); got != check.want {
			test.Errorf("%s over %s and %v is %s, want %s", check.rule, check.base, check.chains, got, check.want)
		}
	}

	failing := []struct {
		rule   string
		chains []string
		want   string
	}{
		{"nexus/correctness-require-clock", []string{`["error",{"a":2}]`, `["error",{"a":2}]`},
			`cohere:typescript gives ["error",{"a":1}]`},
		{"@typescript-eslint/ban-ts-comment", []string{`["error",{"a":2}]`, `["error",{"a":3}]`},
			"different options from one another"},
	}
	for _, check := range failing {
		resolutions := writtenChains(test, check.rule, check.chains)
		baseResolved := settings.Resolved{Rules: map[string]settings.RuleSetting{
			check.rule: settingWritten(test, `["error",{"a":1}]`),
		}}
		_, unionError := unionOf(Libraries[0], baseResolved, resolutions, bareProjectImport)
		if unionError == nil || !strings.Contains(unionError.Error(), check.rule) ||
			!strings.Contains(unionError.Error(), check.want) {
			test.Errorf("%s over %v fails with %v, want it named with %q", check.rule, check.chains, unionError,
				check.want)
		}
	}
}

// An allowance key is intersected only where its row says the rule grants nothing without it, since the
// intersection drops a key one chain leaves out. A key whose absence is permissive, or whose absence the row does
// not say, fails by the rule's name and the key's.
func TestAnAllowanceKeyWhoseAbsenceIsNotStrictFailsByName(test *testing.T) {
	test.Parallel()
	const rule = "nexus/correctness-require-clock"
	inputs := []settings.RuleSetting{
		settingWritten(test, `["error",{"allowedThings":["a"]}]`),
		settingWritten(test, `"error"`),
	}
	for _, absence := range []KeyAbsence{KeyAbsencePermissive, ""} {
		ranking := Ranking{Kind: RankingAllowance, Keys: map[string]KeyAbsence{"allowedThings": absence}}
		_, intersectError := intersectAllowances(rule, ranking, inputs)
		if intersectError == nil || !strings.Contains(intersectError.Error(), rule) ||
			!strings.Contains(intersectError.Error(), `"allowedThings"`) {
			test.Errorf("a key whose absence reads %q intersects with %v, want a failure naming %s and the key",
				absence, intersectError, rule)
		}
	}
	strict := Ranking{Kind: RankingAllowance, Keys: map[string]KeyAbsence{"allowedThings": KeyAbsenceStrict}}
	if options, intersectError := intersectAllowances(rule, strict, inputs); intersectError != nil || options != nil {
		test.Errorf("a strict key one chain leaves out gives %s and %v, want no options", joinOptions(options),
			intersectError)
	}
}

// The test files the declared exceptions name are test material by test_material.IsTestMaterial, a test and every file
// under a folder named `tests`, and nothing else: a `.mjs` test, a `.spec` file and a folder whose name only holds the
// word are not among them.
func TestTheExceptionsNameEveryTestFileAndNothingElse(test *testing.T) {
	test.Parallel()
	names := []string{
		"source/Dog.Test.ts", "source/Dog.Test.tsx", "source/Dog.Test.js", "source/Dog.Test.jsx",
		"source/Dog.Test.mts", "source/Dog.Test.cts", "source/Dog.Test.a", "Dog.Test.ts",
		"tests/Helper.ts", "source/tests/recorded-streams/Stream.json", "source/module/tests/Fixture.ts",
		"source/Dog.ts", "source/Dog.test.mjs", "source/Dog.spec.ts", "source/contests/Entry.ts",
		"source/tests.ts", "source/Dog.Test.ts.snap", "source/tests/Page.WebBrowser.Scenes.tsx",
	}
	for _, exception := range Exceptions {
		for _, name := range names {
			want := test_material.IsTestMaterial(name, "/"+name, nil)
			if got := settings_file.MatchAny(exception.Files, name); got != want {
				test.Errorf("the exception for %s matches %s: %v, and a test file or one under tests is %v",
					exception.Rule, name, got, want)
			}
		}
	}
}

// An exception is narrower than the union: one whose files reach every file, or that names a rule the set does
// not turn on, fails the generator by the rule's name.
func TestAnExceptionReachingEveryFileOrNoRuleFailsByName(test *testing.T) {
	test.Parallel()
	const rule = "@typescript-eslint/ban-ts-comment"
	union := map[string]ruling{rule: {}}
	for _, check := range []struct {
		exception Exception
		want      string
	}{
		{Exception{Rule: rule, Files: []string{"**/*.Test.ts", "**"}, Options: `{}`}, `reaches every file with "**"`},
		{Exception{Rule: rule, Files: []string{"**/*.ts"}, Options: `{}`}, `reaches every file with "**/*.ts"`},
		{Exception{Rule: "no-debugger", Files: []string{"**/*.Test.ts"}, Options: `{}`}, "does not turn on"},
	} {
		_, exceptionsError := declaredExceptions(Libraries[0], union, []Exception{check.exception})
		if exceptionsError == nil || !strings.Contains(exceptionsError.Error(), check.exception.Rule) ||
			!strings.Contains(exceptionsError.Error(), check.want) {
			test.Errorf("the exception %+v fails with %v, want it named with %q", check.exception, exceptionsError,
				check.want)
		}
	}
}

// An off of a rule the set does not turn on, or two rows turning one rule off in one set, fails the generator by the
// rule's name, and an off naming another library leaves this one's set as it is.
func TestAnOffOfNoRuleOrTwiceFailsByName(test *testing.T) {
	test.Parallel()
	const rule = "nexus/correctness-no-date"
	union := map[string]ruling{rule: {}}
	off := Off{Rule: rule, Libraries: []string{Libraries[0].SetName()}, Reason: "a reason"}
	if reasons, offsError := declaredOffs(Libraries[0], union, []Off{off}); offsError != nil ||
		reasons[rule] != "a reason" {
		test.Errorf("an off of a rule the set turns on gives %v and %v", reasons, offsError)
	}
	if reasons, offsError := declaredOffs(Libraries[1], union, []Off{off}); offsError != nil || len(reasons) != 0 {
		test.Errorf("an off naming another library turns %v off in %s, and fails with %v", reasons,
			Libraries[1].SetName(), offsError)
	}
	for _, check := range []struct {
		offs []Off
		want string
	}{
		{[]Off{{Rule: "no-debugger", Libraries: off.Libraries, Reason: "a reason"}}, "does not turn on"},
		{[]Off{off, off}, "two Offs rows"},
	} {
		_, offsError := declaredOffs(Libraries[0], union, check.offs)
		if offsError == nil || !strings.Contains(offsError.Error(), check.offs[0].Rule) ||
			!strings.Contains(offsError.Error(), check.want) {
			test.Errorf("the offs %+v fail with %v, want them named with %q", check.offs, offsError, check.want)
		}
	}
}

// A library that keeps its own settings file says its debt there, so an Offs row naming it fails the generator by the
// rule's name and the file, and no row of Offs names such a library: Base's set holds every rule its consumers turn
// on, and Base's own Cohere.ts says what Base can't meet yet (#c8hbhd2).
func TestAnOffNamingALibraryThatKeepsItsOwnSettingsFileFailsByName(test *testing.T) {
	test.Parallel()
	const rule = "nexus/correctness-no-date"
	keeper := Library{SetFile: "system-inc/keeper.json", Name: "Keeper", OwnSettingsFile: "Cohere.ts"}
	off := Off{Rule: rule, Libraries: []string{keeper.SetName()}, Reason: "a reason"}
	_, offsError := declaredOffs(keeper, map[string]ruling{rule: {}}, []Off{off})
	if offsError == nil || !strings.Contains(offsError.Error(), rule) ||
		!strings.Contains(offsError.Error(), "Cohere.ts") {
		test.Errorf("an off naming a library that keeps its own settings file fails with %v, want it named", offsError)
	}
	for _, library := range Libraries {
		if library.OwnSettingsFile == "" {
			continue
		}
		for _, declared := range Offs {
			if slices.Contains(declared.Libraries, library.SetName()) {
				test.Errorf("the Offs row for %s names %s, which keeps its own %s", declared.Rule, library.SetName(),
					library.OwnSettingsFile)
			}
		}
	}
	if !slices.ContainsFunc(Libraries, func(library Library) bool { return library.OwnSettingsFile != "" }) {
		test.Error("no library keeps its own settings file, so the check above read nothing")
	}
}

// An on puts its rule in the named library's union at error and leaves every other library's alone, and an on of a
// rule the union already turns on, or two rows turning one rule on in one set, fails the generator by the rule's name.
func TestAnOnOfARuleAlreadyOnOrTwiceFailsByName(test *testing.T) {
	test.Parallel()
	const rule = "nexus/correctness-no-load-time-work"
	on := On{Rule: rule, Libraries: []string{Libraries[0].SetName()}, Reason: "a reason"}
	union := map[string]ruling{}
	if declared, onsError := declaredOns(Libraries[0], union, []On{on}); onsError != nil ||
		!slices.Equal(declared, []string{rule}) || !sameSetting(union[rule].setting, settingWritten(test, `"error"`)) {
		test.Errorf("an on of a rule the set leaves off declares %v, gives it %s, and fails with %v", declared,
			settingJson(union[rule].setting), onsError)
	}
	other := map[string]ruling{}
	if declared, onsError := declaredOns(Libraries[1], other, []On{on}); onsError != nil || len(declared) != 0 ||
		len(other) != 0 {
		test.Errorf("an on naming another library turns %v on in %s, and fails with %v", declared,
			Libraries[1].SetName(), onsError)
	}
	for _, check := range []struct {
		union map[string]ruling
		ons   []On
		want  string
	}{
		{map[string]ruling{rule: {}}, []On{on}, "already turns on"},
		{map[string]ruling{}, []On{on, on}, "two Ons rows"},
	} {
		_, onsError := declaredOns(Libraries[0], check.union, check.ons)
		if onsError == nil || !strings.Contains(onsError.Error(), rule) ||
			!strings.Contains(onsError.Error(), check.want) {
			test.Errorf("the ons %+v fail with %v, want them named with %q", check.ons, onsError, check.want)
		}
	}
}
