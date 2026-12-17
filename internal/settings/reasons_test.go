package settings

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// Every off states its reason where coverage prints it (#2qq4yr7): a rule turned off with no sentence
// saying why is an allowance, the same failure a departure with no reason was. A file says why under
// `reasons`, and the list is held to the guard `departures` has, so a stale entry cannot pass as a
// decision.

func TestAReasonedOffLoadsAndIsRecorded(test *testing.T) {
	test.Parallel()
	directory := writeConfigs(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"rules": {"no-continue": "off"}, "reasons": {"no-continue": "  style, with no bug class behind it  "}}`,
		),
	})
	loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
	offReason, recorded := loaded.OffReasons["no-continue"]
	if !recorded || offReason.Reason != "style, with no bug class behind it" {
		test.Fatalf("recorded %+v (%v), want the file's sentence, trimmed", offReason, recorded)
	}
	if offReason.File != filepath.Join(directory, "Cohere.ts") {
		test.Errorf("the reason names %s, want the file that gave it", offReason.File)
	}
}

func TestAReasonThatExplainsNothingIsRefused(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name: "a reason for a rule the file turns on",
			files: map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(
					`{"rules": {"no-continue": "error"}, "reasons": {"no-continue": "left over from when it was off"}}`,
				),
			},
			want: `names "no-continue" under "reasons", but it does not turn that rule off`,
		},
		{
			name: "a reason for a rule the file never writes",
			files: map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"reasons": {"no-continue": "stale"}}`),
			},
			want: `names "no-continue" under "reasons", but it does not turn that rule off`,
		},
		{
			// The off is the base's, so its reason belongs in the base.
			name: "a reason for an off another file wrote",
			files: map[string]string{
				"base.json": `{"rules": {"no-continue": "off"}}`,
				"Cohere.ts": settings_fixture.CohereTypeScript(
					`{"extends": "./base.json", "reasons": {"no-continue": "explained from the wrong file"}}`,
				),
			},
			want: `names "no-continue" under "reasons", but it does not turn that rule off`,
		},
		{
			name: "a reason with no sentence",
			files: map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(
					`{"rules": {"no-continue": "off"}, "reasons": {"no-continue": "   "}}`,
				),
			},
			want: `names "no-continue" under "reasons" and gives no reason`,
		},
		{
			name: "a reason beside the departure that already says why",
			files: map[string]string{
				"base.json": `{"rules": {"no-var": "error"}}`,
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "./base.json", "rules": {"no-var": "off"},
					"departures": {"no-var": "a legacy script keeps var"}, "reasons": {"no-var": "said twice"}}`),
			},
			want: `names "no-var" under both "reasons" and "departures"`,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			directory := writeConfigs(test, testCase.files)
			refusedWith(test, filepath.Join(directory, "Cohere.ts"), testCase.want)
		})
	}
}

// A reason follows its rule up the chain: a project inheriting a reasoned off inherits the reason, a
// restated off keeps it, an off that departs from an inherited ruling carries the departure's reason,
// and a project turning the rule back on drops it.
func TestAReasonFollowsTheRuleUpTheChain(test *testing.T) {
	test.Parallel()
	base := `{"rules": {"no-continue": "off", "no-plusplus": "off", "no-var": "error"},
		"reasons": {"no-continue": "style", "no-plusplus": "style too"}}`
	directory := writeConfigs(test, map[string]string{
		"base.json": base,
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "./base.json",
			"rules": {"no-plusplus": "error", "no-continue": "off", "no-var": "off"},
			"departures": {"no-plusplus": "this project counts by hand", "no-var": "a legacy script keeps var"}}`),
	})
	loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))

	if offReason := loaded.OffReasons["no-continue"]; offReason.Reason != "style" ||
		offReason.File != filepath.Join(directory, "base.json") {
		test.Errorf("a restated off recorded %+v, want the base's reason and file", offReason)
	}
	if offReason := loaded.OffReasons["no-var"]; offReason.Reason != "a legacy script keeps var" {
		test.Errorf("an off departing from an inherited error recorded %+v, want the departure's reason", offReason)
	}
	if offReason, recorded := loaded.OffReasons["no-plusplus"]; recorded {
		test.Errorf("a rule the project turned back on kept a reason for being off: %+v", offReason)
	}
}

// Once every set and repository carried its reasons, an off with no reason anywhere in its chain became
// a refusal at load, so the standard cannot rot back. Both ways: the unreasoned off is refused, naming the
// rule and the file that turned it off, wherever in the chain that file sits; the same off with a reason,
// its own or its departure's, loads.
// Not parallel: it swaps settings_file's set files for a stand-in tier set through withOurTierForTest
// (withSetFiles), which every test that reads a set would see.
func TestAnOffWithNoReasonIsRefusedAndAReasonedOneLoads(test *testing.T) {
	withOurTierForTest(test)
	test.Run("an unreasoned off in the project's own file is refused", func(test *testing.T) {
		test.Parallel()
		directory := writeConfigs(test, map[string]string{
			"Cohere.ts": settings_fixture.CohereTypeScript(
				`{"extends": "cohere:system-inc/test", "rules": {"no-continue": "off"}}`,
			),
		})
		refusedWith(test, filepath.Join(directory, "Cohere.ts"),
			`turns off "no-continue" in `+filepath.Join(directory, "Cohere.ts")+` with no reason`)
	})

	test.Run("an unreasoned off in a base is refused, naming the base", func(test *testing.T) {
		test.Parallel()
		directory := writeConfigs(test, map[string]string{
			"base.json": `{"extends": "cohere:system-inc/test", "rules": {"no-continue": "off"}}`,
			"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "./base.json"}`),
		})
		refusedWith(test, filepath.Join(directory, "Cohere.ts"),
			`turns off "no-continue" in `+filepath.Join(directory, "base.json")+` with no reason`)
	})

	test.Run("the same off with a reason loads", func(test *testing.T) {
		test.Parallel()
		directory := writeConfigs(test, map[string]string{
			"Cohere.ts": settings_fixture.CohereTypeScript(
				`{"rules": {"no-continue": "off"}, "reasons": {"no-continue": "style"}}`,
			),
		})
		loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
		if !loaded.TurnsOffAtTopLevel("no-continue") {
			test.Error("TurnsOffAtTopLevel did not see the off")
		}
	})

	test.Run("an off its departure explains loads", func(test *testing.T) {
		test.Parallel()
		directory := writeConfigs(test, map[string]string{
			"base.json": `{"rules": {"no-var": "error"}}`,
			"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "./base.json", "rules": {"no-var": "off"},
				"departures": {"no-var": "a legacy script keeps var"}}`),
		})
		loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
	})
}

// withOurTierForTest carries an empty tier set, `cohere:system-inc/test`, in place of the embedded sets,
// so a test's chain can be one of ours by extending it, and be held to reasons.
func withOurTierForTest(test *testing.T) {
	test.Helper()
	withSetFiles(test, map[string]string{"system-inc/test": `{}`})
}

// Outside our tiers a project goes its own way (#bfxz13m): an off or a departure in its own files needs
// no reason, and loads. Each case is a refusal above, made again in a chain that reaches no tier set.
func TestOutsideOurTiersAProjectsOwnOffsAndDeparturesNeedNoReason(test *testing.T) {
	test.Parallel()
	cases := map[string]map[string]string{
		"an unreasoned off in the project's own file": {
			"Cohere.ts": settings_fixture.CohereTypeScript(`{"rules": {"no-continue": "off"}}`),
		},
		"an unreasoned off in a base": {
			"base.json": `{"rules": {"no-continue": "off"}}`,
			"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "./base.json"}`),
		},
		"an undeclared departure": {
			"base.json": `{"rules": {"no-implied-eval": "error"}}`,
			"Cohere.ts": settings_fixture.CohereTypeScript(
				`{"extends": "./base.json", "rules": {"no-implied-eval": "off"}}`,
			),
		},
		"an undeclared whole-tree override": {
			"base.json": `{"rules": {"no-const-assign": "error"}}`,
			"Cohere.ts": settings_fixture.CohereTypeScript(
				`{"extends": "./base.json", ` +
					`"overrides": [{"files": ["**/*.ts"], "rules": {"no-const-assign": "off"}}]}`,
			),
		},
	}
	for name, files := range cases {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			directory := writeConfigs(test, files)
			loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
			if len(loaded.Departures) != 0 {
				test.Errorf("a departure with no reason was recorded as one: %+v", loaded.Departures)
			}
		})
	}

	// The unreasoned off is not given a reason it never had: coverage counts it as an off with no reason.
	directory := writeConfigs(test, cases["an undeclared departure"])
	loaded := loadOrFail(test, filepath.Join(directory, "Cohere.ts"))
	if _, reasoned := loaded.OffReasonFor(
		"no-implied-eval",
	); reasoned || !loaded.TurnsOffAtTopLevel("no-implied-eval") {
		test.Error("an outsider's unreasoned off must load as an off with no reason")
	}
}

// A set cohere carries is ours wherever it is read: an off in it with no reason is refused even in a
// chain that reaches no tier set.
// Not parallel: it swaps settings_file's set files for its own sets through withSetFiles, which every test
// that reads a set would see.
func TestASetsOwnUnreasonedOffIsRefusedInAnyChain(test *testing.T) {
	withSetFiles(test, map[string]string{"typescript": `{"rules": {"no-continue": "off"}}`})
	directory := writeConfigs(
		test,
		map[string]string{"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:typescript"}`)},
	)
	refusedWith(
		test,
		filepath.Join(directory, "Cohere.ts"),
		`turns off "no-continue" in cohere:typescript with no reason`,
	)
}

// The loader decides tier membership by InOurTiers over the whole chain, the predicate the format
// resolver asks too, so a tier set reached through a nested extends holds the project to reasons exactly
// as one named directly does. The same project with the tier set dropped from the chain loads.
// Not parallel: it swaps settings_file's set files for a stand-in tier set through withOurTierForTest
// (withSetFiles), which every test that reads a set would see.
func TestTierMembershipIsTheWholeChainsAndThePredicateFormatAsks(test *testing.T) {
	withOurTierForTest(test)
	inTier := writeConfigs(test, map[string]string{
		"middle.json": `{"extends": "cohere:system-inc/test"}`,
		"base.json":   `{"extends": "./middle.json"}`,
		"Cohere.ts":   settings_fixture.CohereTypeScript(`{"extends": "./base.json", "rules": {"no-continue": "off"}}`),
	})
	path := filepath.Join(inTier, "Cohere.ts")
	sources, sourcesOfError := settings_chain.SourcesOf(path, "", "")
	if sourcesOfError != nil || !settings_file.InOurTiers(sources) {
		test.Fatalf(
			"a nested tier set must make the chain ours by the shared predicate: %v %v",
			sources,
			sourcesOfError,
		)
	}
	refusedWith(test, path, `turns off "no-continue" in `+path+` with no reason`)

	outside := writeConfigs(test, map[string]string{
		"middle.json": `{}`,
		"base.json":   `{"extends": "./middle.json"}`,
		"Cohere.ts":   settings_fixture.CohereTypeScript(`{"extends": "./base.json", "rules": {"no-continue": "off"}}`),
	})
	loadOrFail(test, filepath.Join(outside, "Cohere.ts"))
}
