package tailwind

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/repository"
	"github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/vendored"
)

// The fixture is what the shipped Tailwind 4.3.3 did with this repository's own `@utility` blocks, captured by
// internal/typescript_language/rules/tailwind/tools/generate_utility and checked in next to this test as the plain
// parts of testdata/utility_fixtures_public/, which oracleFixture joins.
//
// The population is chosen so that a clean result is evidence rather than a coincidence. The
// registry half is the one Phase 0 measured, so the known exceptions, 5 on the public theme, are
// covered exactly as they were reported. The sweep half reaches what `getClassList()` does not advertise and what the
// registry therefore cannot test: fractions, which drive the ratio splice; decimals, where `1.25`
// survives and `1.3` drops on the same declaration; arbitrary values with and without a typehint;
// and modifier forms, which are what the four post-conditions gate.
//
// The `@utility` blocks are carried as CSS text rather than as a pre-parsed tree, and the Go side
// parses them with cssparser.go. That composes the two components the way production will compose
// them: a fixture holding a tree the Go parser might never produce would test this evaluator
// against an input it never sees.

type utilityCorpus struct {
	TailwindVersion string `json:"tailwindVersion"`
	// EntryPath is the stylesheet the design system was loaded from, so the Go side resolves the
	// same theme from the same `@import` graph.
	EntryPath string `json:"entryPoint"`
	// UtilityBlocks is every `@utility` block in the graph, as CSS text.
	UtilityBlocks []utilityBlockFixture `json:"utilityBlocks"`
	// PerDeclarationRoots is the set of roots Tailwind resolves per declaration, measured rather
	// than named. See TestUtilityFindsThePerDeclarationRoots.
	PerDeclarationRoots []string `json:"perDeclarationRoots"`
	// KnownExceptions is the registry classes the descriptor model mispredicts, as reported by
	// generate_descriptors. This is the acceptance criterion for this component.
	KnownExceptions []utilityExceptionFixture `json:"knownExceptions"`
	// ShadowQuirkProbes is the other exception, recorded and not modelled: four sweep probes hitting
	// an upstream shadow quirk on `[16/9]`. No `@utility` block is involved and no registry contains
	// them. See TestUtilityDoesNotClaimTheShadowQuirk.
	ShadowQuirkProbes []utilityQuirkFixture `json:"shadowQuirkProbes"`
	// KeysByNamespace is the theme's namespaces, which the sweep is built from.
	KeysByNamespace map[string][]string `json:"keysByNamespace"`
	// DefaultTheme is the size and digest of the framework's default theme, which every synthetic case
	// imports and records only its own entries beside. utilityLoadCorpus reads it from the vendored
	// tailwindcss and holds it to these.
	DefaultTheme utilityRecordedDigest `json:"defaultTheme"`
	// SyntheticCases are standalone design systems whose `@utility` blocks reach the branches this
	// repository's own blocks never do. See TestUtilitySyntheticCasesMatchTailwind.
	SyntheticCases []utilitySyntheticCase `json:"syntheticCases"`
	// Sweep is the shape sweep's answers by place in UtilitySweepClasses' population. utilityLoadCorpus
	// adds them to Cases, which the fixture otherwise holds only the registry classes the sweep lacks in.
	Sweep utilitySweepRecord `json:"sweep"`
	Cases []utilityCase      `json:"cases"`
}

// utilityRecordedDigest is a population's size and UtilityRecordDigest.
type utilityRecordedDigest struct {
	Count  int    `json:"count"`
	Digest string `json:"digest"`
}

// utilitySweepRecord is the sweep by place: each of Places' space-separated `parse.reading` pairs indexes
// Parses and Readings, for the population's classes in order.
type utilitySweepRecord struct {
	utilityRecordedDigest
	Parses   []utilitySweepParse      `json:"parses"`
	Readings []*utilityReadingFixture `json:"readings"`
	Places   []string                 `json:"places"`
}

// utilitySweepParse is one of Tailwind's distinct parses among the sweep's classes. RootIsSweepRoot stands
// for the root the class was written for; a parse naming another root, or none, states it in Root.
type utilitySweepParse struct {
	CandidateKind   *string `json:"candidateKind"`
	RootIsSweepRoot bool    `json:"rootIsSweepRoot"`
	Root            *string `json:"root"`
	ValueKind       *string `json:"valueKind"`
	Value           *string `json:"value"`
	ValueDataType   *string `json:"valueDataType"`
	Fraction        *string `json:"fraction"`
	ModifierKind    *string `json:"modifierKind"`
	Modifier        *string `json:"modifier"`
}

// utilitySyntheticCase is one small design system built only to reach a branch.
//
// The theme is carried as key/value pairs rather than as a stylesheet path, because these systems
// exist only in the generator: the Go side rebuilds the theme from ThemeEntries and the definitions
// from UtilityBlocks, so the case is self-contained and does not depend on a file that was deleted
// after it was measured.
type utilitySyntheticCase struct {
	Name string `json:"name"`
	// Stylesheet is the source Tailwind was given, kept so a failure can be read against it.
	Stylesheet string `json:"stylesheet"`
	// RejectionOnly marks a case whose every probe Tailwind rejects, which for one case is the
	// point rather than a gap: a block using `--modifier(…)` and no `--value(…)` never compiles,
	// because post-condition 1 reads `usedValueFunction`, which only `--value(…)` sets. The flag is
	// on the case rather than inferred from the readings, so a case that stopped compiling anything
	// for some other reason still fails.
	RejectionOnly bool `json:"rejectionOnly"`
	// ThemeEntries is the resolved theme. The fixture holds only the entries the stylesheet adds to or
	// changes in the framework's default, and utilityLoadCorpus adds the default back: the default is
	// not idle, since `nest-lg` resolves `--text-lg` and `unnorm-sm` `--text-sm` from it alone.
	ThemeEntries  map[string]string     `json:"themeEntries"`
	UtilityBlocks []utilityBlockFixture `json:"utilityBlocks"`
	Cases         []utilityCase         `json:"cases"`
}

type utilityBlockFixture struct {
	// Name is the `@utility` parameter, including the `-*` suffix for a functional block.
	Name   string `json:"name"`
	Source string `json:"source"`
}

type utilityExceptionFixture struct {
	ClassName string `json:"className"`
	Order     []int  `json:"order"`
	Count     int    `json:"count"`
	// PredictedByDescriptorModel is what the table said, kept so a failure names both answers and
	// the reader can see which side moved.
	PredictedByDescriptorModel string `json:"predictedByDescriptorModel"`
}

type utilityQuirkFixture struct {
	ClassName string `json:"className"`
	Predicted string `json:"predicted"`
	Actual    string `json:"actual"`
}

// utilityCase is one class and the reading Tailwind gave it.
//
// The parsed candidate's fields are carried alongside the reading so a disagreement can be read as
// "the candidate parsed differently" rather than only as "the reading differed". The evaluator
// consumes a ParsedCandidate, so a candidate-parser regression would otherwise arrive here as an
// unexplained reading change.
type utilityCase struct {
	ClassName     string `json:"className"`
	CandidateKind string `json:"candidateKind"`
	Root          string `json:"root"`
	ValueKind     string `json:"valueKind"`
	Value         string `json:"value"`
	ValueDataType string `json:"valueDataType"`
	Fraction      string `json:"fraction"`
	ModifierKind  string `json:"modifierKind"`
	Modifier      string `json:"modifier"`
	// Reading is null when Tailwind rejected the class, which is a different answer than `[]#0`
	// and must never be scored as agreement: an empty order sorts last, not first.
	Reading *utilityReadingFixture `json:"reading"`
}

type utilityReadingFixture struct {
	Order []int `json:"order"`
	Count int   `json:"count"`
}

// utilityTailwindPackageRoot is the tailwindcss install the fixture's theme resolves
// `@import "tailwindcss"` against.
//
// The vendored snapshot of 4.3.3, the version the fixture was generated against, so it is present on any
// machine (#sycrdr6).
func utilityTailwindPackageRoot(test *testing.T) string {
	test.Helper()
	return vendored.TailwindPackageRootForTest(test)
}

func utilityLoadCorpus(test *testing.T, name string) utilityCorpus {
	test.Helper()

	var fixture utilityCorpus
	if decodeError := json.Unmarshal(oracleFixture(test, name), &fixture); decodeError != nil {
		test.Fatalf("decode utility fixture: %v", decodeError)
	}
	utilityPlaceSweep(test, &fixture)
	utilityAddDefaultTheme(test, &fixture)
	if len(fixture.Cases) == 0 {
		test.Fatal("utility fixture holds no cases")
	}
	return fixture
}

// utilityPlaceSweep builds the sweep from the fixture's own blocks and namespaces, holds it to the size and
// digest the generator recorded, and adds a case per place, so Cases is every class measured, in the
// generator's order.
//
// Mutates: fixture its Cases gain the sweep's classes, which is the decode utilityLoadCorpus completes
func utilityPlaceSweep(test *testing.T, fixture *utilityCorpus) {
	test.Helper()
	var roots []string
	for _, block := range fixture.UtilityBlocks {
		if root, isFunctional := strings.CutSuffix(block.Name, "-*"); isFunctional {
			roots = append(roots, root)
		}
	}
	sweep, sweepError := UtilitySweepClasses(roots, fixture.KeysByNamespace)
	if sweepError != nil {
		test.Fatal(sweepError)
	}
	if len(sweep) != fixture.Sweep.Count || UtilityRecordDigest(UtilitySweepLines(sweep)) != fixture.Sweep.Digest {
		test.Fatalf("the sweep built here is %d classes, digest %s, and the fixture placed answers for %d, digest %s",
			len(sweep), UtilityRecordDigest(UtilitySweepLines(sweep)), fixture.Sweep.Count, fixture.Sweep.Digest)
	}
	var places []string
	for _, line := range fixture.Sweep.Places {
		places = append(places, strings.Fields(line)...)
	}
	if len(places) != len(sweep) {
		test.Fatalf("the fixture holds %d places for a sweep of %d classes", len(places), len(sweep))
	}
	text := func(value *string) string {
		if value == nil {
			return ""
		}
		return *value
	}
	for index, place := range places {
		parseText, readingText, _ := strings.Cut(place, ".")
		parseIndex, parseError := strconv.Atoi(parseText)
		readingIndex, readingError := strconv.Atoi(readingText)
		if parseError != nil || readingError != nil || parseIndex >= len(fixture.Sweep.Parses) ||
			readingIndex >= len(fixture.Sweep.Readings) {
			test.Fatalf("place %d is %q, outside the fixture's tables", index, place)
		}
		parse := fixture.Sweep.Parses[parseIndex]
		root := text(parse.Root)
		if parse.RootIsSweepRoot {
			root = sweep[index].Root
		}
		fixture.Cases = append(fixture.Cases, utilityCase{
			ClassName:     sweep[index].ClassName,
			CandidateKind: text(parse.CandidateKind),
			Root:          root,
			ValueKind:     text(parse.ValueKind),
			Value:         text(parse.Value),
			ValueDataType: text(parse.ValueDataType),
			Fraction:      text(parse.Fraction),
			ModifierKind:  text(parse.ModifierKind),
			Modifier:      text(parse.Modifier),
			Reading:       fixture.Sweep.Readings[readingIndex],
		})
	}
	slices.SortFunc(fixture.Cases, func(left, right utilityCase) int {
		return strings.Compare(left.ClassName, right.ClassName)
	})
}

// utilityAddDefaultTheme reads the framework's default theme from the vendored tailwindcss, holds it to the
// size and digest the generator recorded, and adds it under each synthetic case's own entries.
//
// Mutates: fixture each synthetic case's ThemeEntries gain the default entries it does not change
func utilityAddDefaultTheme(test *testing.T, fixture *utilityCorpus) {
	test.Helper()
	packageRoot := utilityTailwindPackageRoot(test)
	theme, _, loadError := LoadThemeFromFile(
		filepath.Join(packageRoot, "index.css"),
		NodeStylesheetResolver(packageRoot),
	)
	if loadError != nil {
		test.Fatalf("load the default theme from the vendored tailwindcss: %v", loadError)
	}
	defaults := map[string]string{}
	for _, entry := range theme.Entries() {
		defaults[entry.Key] = entry.Value
	}
	var lines []string
	for _, key := range slices.Sorted(maps.Keys(defaults)) {
		lines = append(lines, key+"\t"+defaults[key])
	}
	if len(lines) != fixture.DefaultTheme.Count || UtilityRecordDigest(lines) != fixture.DefaultTheme.Digest {
		test.Fatalf("the vendored default theme is %d entries, digest %s, and the fixture measured %d, digest %s",
			len(lines), UtilityRecordDigest(lines), fixture.DefaultTheme.Count, fixture.DefaultTheme.Digest)
	}
	for index := range fixture.SyntheticCases {
		entries := maps.Clone(defaults)
		maps.Copy(entries, fixture.SyntheticCases[index].ThemeEntries)
		fixture.SyntheticCases[index].ThemeEntries = entries
	}
}

// utilityBuildEvaluator builds the evaluator the way production will: the theme from the repository's
// own stylesheet graph, and the `@utility` definitions parsed out of the block text with the Go CSS
// parser.
//
// The stylesheet is a path inside this repository, so a missing one fails rather than skips: a
// silently absent stylesheet turns this suite into one that compares nothing and still prints green.
func utilityBuildEvaluator(test *testing.T, fixture utilityCorpus) *UtilityEvaluator {
	test.Helper()

	entryPath := repository.Path(test, fixture.EntryPath)
	theme, _, loadThemeFromFileError := LoadThemeFromFile(
		entryPath,
		NodeStylesheetResolver(utilityTailwindPackageRoot(test)),
	)
	if loadThemeFromFileError != nil {
		test.Fatalf("load theme from %s: %v", entryPath, loadThemeFromFileError)
	}

	definitions := utilityParseDefinitions(test, fixture)
	return NewUtilityEvaluator(theme, definitions)
}

// forEachUtilityOracle runs an evaluator assertion once per copy of the utility oracle, the public
// theme's (#f598zk0), each with the evaluator built from the stylesheet that copy records.
func forEachUtilityOracle(
	test *testing.T,
	run func(test *testing.T, fixtureName string, fixture utilityCorpus, evaluator *UtilityEvaluator),
) {
	test.Helper()
	forEachOracleCopy(test, "utility_fixtures.json", func(test *testing.T, fixtureName string) {
		fixture := utilityLoadCorpus(test, fixtureName)
		run(test, fixtureName, fixture, utilityBuildEvaluator(test, fixture))
	})
}

// utilityParseDefinitions turns the fixture's `@utility` block text into definitions.
//
// Only the functional blocks, the ones whose name ends `-*`, are definitions this evaluator answers
// for. A static `@utility` takes no value and has no `--value()` to resolve, so it is a constant
// reading the descriptor table already carries; handling it here would be a second implementation of
// something already measured.
func utilityParseDefinitions(test *testing.T, fixture utilityCorpus) []*UtilityDefinition {
	test.Helper()

	var definitions []*UtilityDefinition
	for _, block := range fixture.UtilityBlocks {
		if !strings.HasSuffix(block.Name, "-*") {
			continue
		}
		nodes, parseCssError := ParseCss(block.Source)
		if parseCssError != nil {
			test.Fatalf("parse @utility %s: %v", block.Name, parseCssError)
		}
		if len(nodes) != 1 || nodes[0].Kind != KindAtRule || nodes[0].Name != "@utility" {
			test.Fatalf("@utility %s parsed to %d nodes, expected one at-rule", block.Name, len(nodes))
		}
		definitions = append(definitions, &UtilityDefinition{
			Name:  strings.TrimSuffix(block.Name, "-*"),
			Nodes: nodes[0].Nodes,
		})
	}
	if len(definitions) == 0 {
		test.Fatal("fixture holds no functional @utility blocks")
	}
	return definitions
}

// utilityCandidateFromCase rebuilds the ParsedCandidate Tailwind parsed, from the fixture's record
// of it.
//
// Rebuilt from the fixture rather than re-parsed with ParseCandidate, deliberately. This test is
// about the evaluator, and feeding it a candidate the Go parser produced would make every failure
// ambiguous between the two components. The candidate parser has its own differential
// (candidate_test.go) against the same Tailwind; TestUtilityAgreesThroughTheGoCandidateParser below
// closes the loop by running the whole chain.
func utilityCandidateFromCase(aCase utilityCase) *ParsedCandidate {
	candidate := &ParsedCandidate{
		Kind: ParsedCandidateKind(aCase.CandidateKind),
		Root: aCase.Root,
		Raw:  aCase.ClassName,
	}
	if aCase.ValueKind != "" {
		candidate.Value = &ParsedValue{
			Kind:     ParsedValueKind(aCase.ValueKind),
			Value:    aCase.Value,
			DataType: aCase.ValueDataType,
			Fraction: aCase.Fraction,
		}
	}
	if aCase.ModifierKind != "" {
		candidate.Modifier = &ParsedModifier{
			Kind:  ParsedModifierKind(aCase.ModifierKind),
			Value: aCase.Modifier,
		}
	}
	return candidate
}

// TestUtilityMatchesTailwind is the differential: every reading the evaluator gives, against the
// reading Tailwind gave for the same class.
//
// Only functional candidates on roots this evaluator defines are scored. A static candidate is the
// descriptor table's job and a candidate on an unknown root is nobody's, so counting either here
// would inflate the agreement figure with answers this component did not produce.
//
// A null reading in the fixture is a class Tailwind rejected, and it is compared as a rejection
// rather than skipped. That direction is where a port fails silently: an evaluator that accepted
// everything would agree on every class that compiles and be wrong on the 6,000-odd that do not,
// while looking identical in a summary that only counted matches.
func TestUtilityMatchesTailwind(test *testing.T) {
	test.Parallel()
	forEachUtilityOracle(test, func(
		test *testing.T,
		fixtureName string,
		fixture utilityCorpus,
		evaluator *UtilityEvaluator,
	) {

		var compared int
		var agreedCompiling int
		var agreedRejecting int
		var disagreements []string

		for _, aCase := range fixture.Cases {
			if aCase.CandidateKind != string(ParsedCandidateKindFunctional) || !evaluator.Has(aCase.Root) {
				continue
			}
			compared++

			reading, compiled := evaluator.Reading(utilityCandidateFromCase(aCase))

			if aCase.Reading == nil {
				if compiled {
					if len(disagreements) < 40 {
						disagreements = append(disagreements, fmt.Sprintf(
							"%s: evaluator read %s, Tailwind rejected the class",
							aCase.ClassName, utilityDescribeReading(reading),
						))
					}
					continue
				}
				agreedRejecting++
				continue
			}

			if !compiled {
				if len(disagreements) < 40 {
					disagreements = append(disagreements, fmt.Sprintf(
						"%s: evaluator rejected the class, Tailwind read %s",
						aCase.ClassName,
						utilityDescribeReading(Reading{Order: aCase.Reading.Order, Count: aCase.Reading.Count}),
					))
				}
				continue
			}

			want := Reading{Order: aCase.Reading.Order, Count: aCase.Reading.Count}
			if !reading.Equal(want) {
				if len(disagreements) < 40 {
					disagreements = append(disagreements, fmt.Sprintf(
						"%s: evaluator read %s, Tailwind read %s",
						aCase.ClassName, utilityDescribeReading(reading), utilityDescribeReading(want),
					))
				}
				continue
			}
			agreedCompiling++
		}

		if len(disagreements) > 0 {
			test.Errorf(
				"%d of %d classes disagreed with Tailwind:\n  %s",
				compared-agreedCompiling-agreedRejecting,
				compared,
				strings.Join(disagreements, "\n  "),
			)
		}

		// Coverage, printed on success. A suite that compared twelve answers and one that compared
		// thousands are indistinguishable from a green line, and both halves have to be large: the
		// compiling half is what proves arity is counted right, and the rejecting half is what proves
		// the post-conditions reject anything at all.
		if agreedCompiling < 500 {
			test.Errorf(
				"only %d compiling classes were compared; the fixture is too small to have shown anything about arity",
				agreedCompiling,
			)
		}
		if agreedRejecting < 500 {
			test.Errorf(
				"only %d rejected classes were compared; without them the post-conditions have never been shown to reject",
				agreedRejecting,
			)
		}

		test.Logf(
			"tailwind %s: %d functional classes on %d @utility roots; %d compiled and agreed, %d rejected and agreed",
			fixture.TailwindVersion, compared, len(evaluator.Definitions), agreedCompiling, agreedRejecting,
		)
	})
}

// TestUtilityReproducesTheKnownExceptions is the acceptance criterion for this component.
//
// These registry classes, 5 on the public theme, are what the descriptor table declines by design, and
// they are enumerated in the fixture by the same tool that measured the model. Reproducing them is the
// whole reason this evaluator exists, so they are asserted by name and by reading rather than absorbed
// into the aggregate above: an aggregate that dropped these 5 and gained 5 elsewhere would still be
// green.
//
// The count is asserted too. If a repository change made the exception set smaller, this component's
// justification changed and that should be read rather than silently passed.
func TestUtilityReproducesTheKnownExceptions(test *testing.T) {
	test.Parallel()
	forEachUtilityOracle(test, func(
		test *testing.T,
		fixtureName string,
		fixture utilityCorpus,
		evaluator *UtilityEvaluator,
	) {

		// Measured per copy: 5 on the public theme, its five per-declaration roots each with the
		// `translate-full` key two of their namespaces share.
		measured := map[string]int{"utility_fixtures_public.json": 5}[fixtureName]
		if len(fixture.KnownExceptions) != measured {
			test.Errorf(
				"fixture holds %d known exceptions, %d were measured; the population this component exists for has changed and the change should be read rather than absorbed",
				len(fixture.KnownExceptions), measured,
			)
		}

		byClassName := make(map[string]utilityCase, len(fixture.Cases))
		for _, aCase := range fixture.Cases {
			byClassName[aCase.ClassName] = aCase
		}

		reproduced := 0
		for _, exception := range fixture.KnownExceptions {
			aCase, present := byClassName[exception.ClassName]
			if !present {
				test.Errorf("%s: the fixture names it an exception and holds no case for it", exception.ClassName)
				continue
			}
			if !evaluator.Has(aCase.Root) {
				test.Errorf(
					"%s: root %q is not defined by any @utility block the evaluator holds",
					exception.ClassName,
					aCase.Root,
				)
				continue
			}

			reading, compiled := evaluator.Reading(utilityCandidateFromCase(aCase))
			if !compiled {
				test.Errorf(
					"%s: evaluator rejected the class, Tailwind read %s",
					exception.ClassName,
					utilityDescribeReading(Reading{Order: exception.Order, Count: exception.Count}),
				)
				continue
			}
			want := Reading{Order: exception.Order, Count: exception.Count}
			if !reading.Equal(want) {
				test.Errorf(
					"%s: evaluator read %s, Tailwind read %s (the descriptor table predicted %s)",
					exception.ClassName,
					utilityDescribeReading(reading),
					utilityDescribeReading(want),
					exception.PredictedByDescriptorModel,
				)
				continue
			}
			// The exception is only an exception because the table's answer differs. If the two ever
			// agree, this class stopped needing the evaluator and the fixture is stale.
			if utilityDescribeReading(want) == exception.PredictedByDescriptorModel {
				test.Errorf(
					"%s: the descriptor table predicted %s, which is what Tailwind says; this class is no longer an exception and the fixture is stale",
					exception.ClassName, exception.PredictedByDescriptorModel,
				)
				continue
			}
			reproduced++
		}

		if reproduced != len(fixture.KnownExceptions) {
			test.Errorf("reproduced %d of %d known exceptions", reproduced, len(fixture.KnownExceptions))
		}
		test.Logf(
			"reproduced all %d registry classes the descriptor model declines, each with a reading the table predicts differently",
			reproduced,
		)
	})
}

// TestUtilityFindsThePerDeclarationRoots asserts the mechanism is detectable from the evaluator's own
// answers, on the roots Tailwind resolves per declaration.
//
// The property is the one that makes these roots impossible to table: a value satisfying two
// resolution paths produces a higher count than one satisfying a single path, on the same root. It is
// asserted here directly rather than inferred from the aggregate, and it is asserted to be non-empty:
// a repository with no such `@utility` block would make every other test in this file pass over an
// empty population, which is the failure mode this whole slice has been bitten by.
func TestUtilityFindsThePerDeclarationRoots(test *testing.T) {
	test.Parallel()
	forEachUtilityOracle(test, func(
		test *testing.T,
		fixtureName string,
		fixture utilityCorpus,
		evaluator *UtilityEvaluator,
	) {

		if len(fixture.PerDeclarationRoots) == 0 {
			test.Fatal(
				"the fixture reports no per-declaration roots; this component's whole population is empty and every other test here is passing over nothing",
			)
		}

		byClassName := make(map[string]utilityCase, len(fixture.Cases))
		for _, aCase := range fixture.Cases {
			byClassName[aCase.ClassName] = aCase
		}

		checked := 0
		for _, root := range fixture.PerDeclarationRoots {
			if !evaluator.Has(root) {
				test.Errorf("%s: the fixture reports it as per-declaration and no @utility block defines it", root)
				continue
			}

			// `4` is only an integer. `50` is an integer and a `--percentage` key. Same root, same
			// declaration list, and the count has to differ.
			singlePathCase, hasSinglePath := byClassName[root+"-4"]
			multiPathCase, hasMultiPath := byClassName[root+"-50"]
			if !hasSinglePath || !hasMultiPath {
				test.Errorf("%s: the fixture is missing the -4 or -50 probe that separates the two paths", root)
				continue
			}

			singlePath, singleOk := evaluator.Reading(utilityCandidateFromCase(singlePathCase))
			multiPath, multiOk := evaluator.Reading(utilityCandidateFromCase(multiPathCase))
			if !singleOk || !multiOk {
				test.Errorf("%s: one of the two probes did not compile (-4 ok=%v, -50 ok=%v)", root, singleOk, multiOk)
				continue
			}
			if multiPath.Count <= singlePath.Count {
				test.Errorf(
					"%s: -50 read %s and -4 read %s; a value satisfying two resolution paths must survive more declarations than one satisfying a single path, or this root is not per-declaration and the fixture is wrong about it",
					root, utilityDescribeReading(multiPath), utilityDescribeReading(singlePath),
				)
				continue
			}
			checked++
		}

		test.Logf(
			"%d roots resolve per declaration, each proven by a value satisfying two paths outcounting one satisfying a single path",
			checked,
		)
	})
}

// TestUtilityDropIsNotDefault is the first mutation, and it targets the rule the whole component is.
//
// A declaration whose `--value()` fails to resolve is dropped. The plausible wrong port leaves it in
// place, which agrees with Tailwind on every class where every declaration resolves, and that is
// most of them. This mutates exactly that rule, by keeping every dropped declaration, and asserts the
// differential catches it.
//
// It is written as a re-evaluation with the drop suppressed rather than as an edit to the evaluator,
// because a mutation the test performs on itself is a mutation that stays true after the next
// refactor. The suppression reaches into the same evaluation state the real path uses, so it cannot
// drift away from what it is mutating.
func TestUtilityDropIsNotDefault(test *testing.T) {
	test.Parallel()
	forEachUtilityOracle(test, func(
		test *testing.T,
		fixtureName string,
		fixture utilityCorpus,
		evaluator *UtilityEvaluator,
	) {

		byClassName := make(map[string]utilityCase, len(fixture.Cases))
		for _, aCase := range fixture.Cases {
			byClassName[aCase.ClassName] = aCase
		}

		caught, checked := 0, 0
		for _, exception := range fixture.KnownExceptions {
			aCase, present := byClassName[exception.ClassName]
			if !present {
				continue
			}
			checked++

			mutated, compiled := evaluator.compileKeepingDroppedDeclarations(utilityCandidateFromCase(aCase))
			if !compiled {
				test.Errorf(
					"%s: the mutant did not compile at all, so this class proves nothing about the drop",
					exception.ClassName,
				)
				continue
			}
			mutatedSort := PropertySort(mutated)
			want := Reading{Order: exception.Order, Count: exception.Count}
			if !Reading(mutatedSort).Equal(want) {
				caught++
				continue
			}
			test.Errorf(
				"%s: keeping dropped declarations still reads %s, which is what Tailwind says; the drop rule is not what decides this class's arity and the test is not testing it",
				exception.ClassName, utilityDescribeReading(want),
			)
		}

		if checked == 0 {
			test.Fatal("no exception class was available to mutate")
		}
		if caught != checked {
			test.Errorf("the drop mutation was caught on %d of %d exception classes", caught, checked)
		}
		test.Logf(
			"suppressing the resolve-or-drop rule changes the reading on all %d exception classes, so the differential is testing that rule",
			caught,
		)
	})
}

// TestUtilityRatioSpliceIsLoadBearing is the second mutation, on the other removal.
//
// When `--value(ratio)` resolves, the declarations that resolved a non-ratio `--value()` are removed.
// `slide-in-from-top-1/2` reads `[]#1` because of it: `1` alone satisfies the `integer` declaration,
// so without the splice the class reads `[]#2`. This suppresses the splice and asserts the reading
// moves on every fraction class the corpus holds.
//
// A fraction class the splice does not move is not a failure of the splice, it is a class where no
// non-ratio declaration resolved, so those are counted separately rather than scored as escapes. The
// assertion is that the population where it does matter is non-empty, since a splice that never fires
// is a branch this suite has not exercised.
func TestUtilityRatioSpliceIsLoadBearing(test *testing.T) {
	test.Parallel()
	forEachUtilityOracle(test, func(
		test *testing.T,
		fixtureName string,
		fixture utilityCorpus,
		evaluator *UtilityEvaluator,
	) {

		moved, unaffected := 0, 0
		for _, aCase := range fixture.Cases {
			if aCase.Reading == nil || aCase.CandidateKind != string(ParsedCandidateKindFunctional) {
				continue
			}
			if aCase.Fraction == "" || !evaluator.Has(aCase.Root) {
				continue
			}
			candidate := utilityCandidateFromCase(aCase)

			real, realOk := evaluator.Reading(candidate)
			if !realOk {
				continue
			}
			mutated, mutatedOk := evaluator.compileWithoutRatioSplice(candidate)
			if !mutatedOk {
				test.Errorf("%s: the mutant did not compile while the real path did", aCase.ClassName)
				continue
			}
			mutatedSort := PropertySort(mutated)
			if Reading(mutatedSort).Equal(real) {
				unaffected++
				continue
			}
			moved++
		}

		if moved == 0 {
			test.Error(
				"suppressing the ratio splice changed no reading; either no fraction class in the corpus resolves a non-ratio declaration, or the splice is dead code",
			)
		}
		test.Logf(
			"suppressing the ratio splice changes %d fraction classes and leaves %d unaffected, which are the ones where no non-ratio declaration resolved",
			moved,
			unaffected,
		)
	})
}

// TestUtilityAgreesThroughTheGoCandidateParser closes the loop the other tests deliberately leave
// open.
//
// Every test above feeds the evaluator a candidate rebuilt from the fixture, so a failure is
// unambiguously this component's. That isolation is worth having and it is not the production path:
// in production the class string goes through ParseCandidate and its output goes here. This runs the
// whole chain and asserts the same answers, so a mismatch between what the fixture recorded and what
// the Go parser produces is a failure here rather than a surprise in the rule.
func TestUtilityAgreesThroughTheGoCandidateParser(test *testing.T) {
	test.Parallel()
	forEachUtilityOracle(test, func(
		test *testing.T,
		fixtureName string,
		fixture utilityCorpus,
		evaluator *UtilityEvaluator,
	) {

		designSystem := &utilityTestDesignSystem{evaluator: evaluator}

		var compared int
		var agreed int
		var disagreements []string
		for _, aCase := range fixture.Cases {
			if aCase.CandidateKind != string(ParsedCandidateKindFunctional) || !evaluator.Has(aCase.Root) {
				continue
			}

			parsed := ParseCandidate(aCase.ClassName, designSystem)
			if len(parsed) == 0 {
				// The Go parser produced no candidate. That is the candidate parser's business and it
				// has its own differential; counting it here would score this component on another's
				// answer. It is reported in the log so a large number is visible.
				continue
			}
			// The first reading, matching `getClassOrder`, which takes the position of the first parse.
			candidate := parsed[0]
			if candidate.Kind != ParsedCandidateKindFunctional || candidate.Root != aCase.Root {
				continue
			}
			compared++

			reading, compiled := evaluator.Reading(&candidate)
			if aCase.Reading == nil {
				if compiled && len(disagreements) < 20 {
					disagreements = append(disagreements, fmt.Sprintf(
						"%s: read %s through the Go parser, Tailwind rejected it",
						aCase.ClassName,
						utilityDescribeReading(reading),
					))
				}
				if !compiled {
					agreed++
				}
				continue
			}
			want := Reading{Order: aCase.Reading.Order, Count: aCase.Reading.Count}
			if !compiled || !reading.Equal(want) {
				if len(disagreements) < 20 {
					disagreements = append(disagreements, fmt.Sprintf(
						"%s: read %s through the Go parser (compiled=%v), Tailwind read %s",
						aCase.ClassName, utilityDescribeReading(reading), compiled, utilityDescribeReading(want),
					))
				}
				continue
			}
			agreed++
		}

		if len(disagreements) > 0 {
			test.Errorf(
				"%d of %d classes disagreed end to end:\n  %s",
				compared-agreed,
				compared,
				strings.Join(disagreements, "\n  "),
			)
		}
		if agreed < 500 {
			test.Errorf("only %d classes agreed end to end; the chain has not been shown to work at scale", agreed)
		}
		test.Logf(
			"%d of %d classes agree end to end, from class string through ParseCandidate to a reading",
			agreed,
			compared,
		)
	})
}

// TestUtilityDoesNotClaimTheShadowQuirk states the boundary of this component in a test rather than
// only in prose.
//
// Four sweep probes hit an upstream shadow quirk on `[16/9]` values, where the shadow handler splits
// an arbitrary value on `/` looking for a colour slot and emits garbage CSS. No `@utility` block is
// involved, no registry contains them, and the task recorded them as not to be modelled. So the
// assertion is that this evaluator declines them: an evaluator that answered would be claiming a
// mechanism it does not implement, which is a right answer for a wrong reason waiting to become a
// wrong one.
func TestUtilityDoesNotClaimTheShadowQuirk(test *testing.T) {
	test.Parallel()
	forEachUtilityOracle(test, func(
		test *testing.T,
		fixtureName string,
		fixture utilityCorpus,
		evaluator *UtilityEvaluator,
	) {

		// Measured per copy. The public theme's are the four `[16/9]` probes and the five `max-w-screen-*`,
		// which extract.mjs's own model predicts as nothing and Tailwind reads as `max-width`; the Go table
		// reads them as Tailwind does, so they are the generator's model disagreeing, and outside this
		// component like the rest.
		measured := map[string]int{"utility_fixtures_public.json": 9}[fixtureName]
		if len(fixture.ShadowQuirkProbes) != measured {
			test.Errorf(
				"fixture holds %d shadow-quirk probes, %d were measured",
				len(fixture.ShadowQuirkProbes),
				measured,
			)
		}

		for _, probe := range fixture.ShadowQuirkProbes {
			root := probe.ClassName
			if index := strings.Index(root, "-["); index != -1 {
				root = root[:index]
			}
			if evaluator.Has(root) {
				test.Errorf(
					"%s: this evaluator defines root %q, so it is answering a class the shadow quirk explains; the quirk is recorded and not modelled",
					probe.ClassName, root,
				)
			}
		}
		test.Logf(
			"%d shadow-quirk probes are outside this component: none of their roots is an @utility block",
			len(fixture.ShadowQuirkProbes),
		)
	})
}

// TestUtilitySpacingMultiplierRejects pins the numeric guard that separates a surviving
// `--value(number)` from a dropped one, in isolation from the corpus.
//
// The corpus covers it, but only through classes where several other things are also true. Pinned
// here it names the rule: a non-negative multiple of 0.25 written the way JavaScript prints it. The
// cases are the ones a reasonable guess gets wrong, since `1.50` and `+1` are multiples of 0.25 and
// are not how `String(Number(x))` spells them.
func TestUtilitySpacingMultiplierRejects(test *testing.T) {
	test.Parallel()
	accepted := []string{"0", "1", "0.25", "0.5", "1.25", "2.75", "100"}
	rejected := []string{"1.3", "0.1", "-0.25", "1.50", "+1", "1e2", "", "abc", ".25"}

	for _, value := range accepted {
		if !isValidSpacingMultiplier(value) {
			test.Errorf("isValidSpacingMultiplier(%q) = false, want true", value)
		}
	}
	for _, value := range rejected {
		if isValidSpacingMultiplier(value) {
			test.Errorf("isValidSpacingMultiplier(%q) = true, want false", value)
		}
	}
	test.Logf("%d accepted and %d rejected spacing multipliers", len(accepted), len(rejected))
}

// TestNilUtilityEvaluatorHoldsNothing pins the evaluator a design system has when its stylesheets
// declare no functional `@utility`: Utilities() is nil then, and every caller that asks it must get
// the answer an evaluator holding no definition gives rather than a panic (#xmaj0h6).
func TestNilUtilityEvaluatorHoldsNothing(test *testing.T) {
	test.Parallel()
	var evaluator *UtilityEvaluator
	candidate := &ParsedCandidate{Kind: ParsedCandidateKindFunctional, Root: "translate-x"}

	if evaluator.Has("translate-x") {
		test.Error("a nil evaluator reported holding translate-x")
	}
	if reading, compiled := evaluator.Reading(candidate); compiled {
		test.Errorf("a nil evaluator read %v", reading)
	}
	if nodes, compiled := evaluator.Compile(candidate); compiled || nodes != nil {
		test.Errorf("a nil evaluator compiled %d nodes", len(nodes))
	}
}

// TestUtilityNormalizesValueArguments pins the registration-time rewrites, which are invisible in
// every reading they are right about.
//
// An argument spelling that resolves nothing produces a dropped declaration and a count one lower,
// so a port that skipped normalization would fail quietly on exactly the classes this component
// exists to get right. The cases are upstream's own documented examples.
func TestUtilityNormalizesValueArguments(test *testing.T) {
	test.Parallel()
	cases := []struct{ argument, want string }{
		{"--spacing", "--spacing-*"},
		{"--spacing- *", "--spacing-*"},
		{"--text- * --line-height", "--text-*--line-height"},
		{"--text --line-height", "--text-*--line-height"},
		{`--text-\* --line-height`, "--text-*--line-height"},
		{"[ *]", "[*]"},
		{"--percentage-*", "--percentage-*"},
		{"--default(4)", "--default(4)"},
		{"integer", "integer"},
		{"[length]", "[length]"},
	}
	for _, aCase := range cases {
		if got := normalizeValueFunctionArgument(aCase.argument); got != aCase.want {
			test.Errorf("normalizeValueFunctionArgument(%q) = %q, want %q", aCase.argument, got, aCase.want)
		}
	}
	test.Logf("%d argument spellings normalize as upstream documents", len(cases))
}

// TestUtilitySyntheticCasesMatchTailwind covers the branches the repository's own `@utility` blocks
// cannot reach.
//
// The repository half is the exit criterion and it is not sufficient. Its blocks use `integer`,
// `number`, `ratio`, theme namespaces and bracketed types, and nothing else, so four ported branches
// have no repository class that exercises them: the `percentage` bare type with its integer guard,
// `--modifier(…)` and the post-conditions that gate it, `--default(…)`, and quoted literals.
//
// Each was found by mutation rather than by reading. Deleting the integer-percentage guard changed
// no reading anywhere in the repository corpus and every test still passed, which is what a branch
// with no test looks like from the inside: coverage in the diff, nothing behind it.
//
// The theme is rebuilt from the fixture's entries rather than from a stylesheet, so these cases stay
// self-contained: the generator writes each synthetic stylesheet next to the repository's own entry
// point so `@import "tailwindcss"` resolves, measures it, and deletes it.
func TestUtilitySyntheticCasesMatchTailwind(test *testing.T) {
	test.Parallel()
	fixture := utilityLoadCorpus(test, "utility_fixtures_public.json")

	if len(fixture.SyntheticCases) == 0 {
		test.Fatal("the fixture holds no synthetic cases; four ported branches then have no test at all")
	}

	var totalCompared int
	var totalCompiling int
	var totalRejecting int
	for _, syntheticCase := range fixture.SyntheticCases {
		// Not parallel: its subtests add to totals the test checks after them, and a parallel subtest would run
		// only after the test had returned, so the check would pass on nothing.
		test.Run(syntheticCase.Name, func(test *testing.T) {
			theme := NewTheme()
			for key, value := range syntheticCase.ThemeEntries {
				if addError := theme.Add(key, value, ThemeOptionNone); addError != nil {
					test.Fatalf("add theme entry %q: %v", key, addError)
				}
			}

			var definitions []*UtilityDefinition
			for _, block := range syntheticCase.UtilityBlocks {
				if !strings.HasSuffix(block.Name, "-*") {
					continue
				}
				nodes, parseCssError := ParseCss(block.Source)
				if parseCssError != nil {
					test.Fatalf("parse @utility %s: %v", block.Name, parseCssError)
				}
				if len(nodes) != 1 || nodes[0].Kind != KindAtRule {
					test.Fatalf("@utility %s parsed to %d nodes, expected one at-rule", block.Name, len(nodes))
				}
				definitions = append(definitions, &UtilityDefinition{
					Name:  strings.TrimSuffix(block.Name, "-*"),
					Nodes: nodes[0].Nodes,
				})
			}
			if len(definitions) == 0 {
				test.Fatalf("%s declares no functional @utility block", syntheticCase.Name)
			}
			evaluator := NewUtilityEvaluator(theme, definitions)

			compiling, rejecting := 0, 0
			for _, aCase := range syntheticCase.Cases {
				if aCase.CandidateKind != string(ParsedCandidateKindFunctional) || !evaluator.Has(aCase.Root) {
					// A probe Tailwind did not parse as a functional candidate on one of these
					// roots is not this evaluator's answer to give. `pct` bare parses as a static
					// candidate, and counting it here would score this component on the candidate
					// parser's behaviour.
					continue
				}
				totalCompared++

				reading, compiled := evaluator.Reading(utilityCandidateFromCase(aCase))
				if aCase.Reading == nil {
					if compiled {
						test.Errorf(
							"%s: evaluator read %s, Tailwind rejected the class",
							aCase.ClassName,
							utilityDescribeReading(reading),
						)
						continue
					}
					rejecting++
					continue
				}
				want := Reading{Order: aCase.Reading.Order, Count: aCase.Reading.Count}
				if !compiled {
					test.Errorf(
						"%s: evaluator rejected the class, Tailwind read %s",
						aCase.ClassName,
						utilityDescribeReading(want),
					)
					continue
				}
				if !reading.Equal(want) {
					test.Errorf(
						"%s: evaluator read %s, Tailwind read %s",
						aCase.ClassName,
						utilityDescribeReading(reading),
						utilityDescribeReading(want),
					)
					continue
				}
				compiling++
			}

			// Each synthetic case has to exercise both directions, or it is not testing the branch it
			// was written for: a case where everything compiles has not shown its guard rejects, and
			// one where nothing does has not shown its resolver resolves.
			if compiling == 0 && !syntheticCase.RejectionOnly {
				test.Errorf(
					"%s: no probe compiled, so this case has not shown its resolution branch works",
					syntheticCase.Name,
				)
			}
			if compiling > 0 && syntheticCase.RejectionOnly {
				test.Errorf(
					"%s: the fixture marks this case rejection-only and %d probes compiled",
					syntheticCase.Name,
					compiling,
				)
			}
			if rejecting == 0 {
				test.Errorf(
					"%s: no probe was rejected, so this case has not shown its guard rejects anything",
					syntheticCase.Name,
				)
			}
			totalCompiling += compiling
			totalRejecting += rejecting
		})
	}

	test.Logf(
		"%d synthetic design systems; %d probes compared, %d compiled and agreed, %d rejected and agreed",
		len(fixture.SyntheticCases), totalCompared, totalCompiling, totalRejecting,
	)
}

// utilityDescribeReading renders a reading in the `[order]#count` form the extractor and this
// package's other tests print, so a failure here is greppable against a Phase 0 report.
func utilityDescribeReading(reading Reading) string {
	parts := make([]string, len(reading.Order))
	for index, value := range reading.Order {
		parts[index] = fmt.Sprint(value)
	}
	return "[" + strings.Join(parts, ",") + "]#" + fmt.Sprint(reading.Count)
}

// utilityTestDesignSystem is the DesignSystem the candidate parser needs, answering only about the
// roots this evaluator defines.
//
// Minimal on purpose. The parser asks which roots exist and of what kind; every other question it
// could ask concerns variants, which this component does not reach.
type utilityTestDesignSystem struct {
	evaluator *UtilityEvaluator
}

func (system *utilityTestDesignSystem) Prefix() string { return "" }

func (system *utilityTestDesignSystem) HasUtility(root string, kind UtilityKind) bool {
	return kind == UtilityKindFunctional && system.evaluator.Has(root)
}

func (system *utilityTestDesignSystem) HasVariant(string) bool { return false }

func (system *utilityTestDesignSystem) VariantKind(string) ParsedVariantKind {
	return ParsedVariantKindStatic
}

func (system *utilityTestDesignSystem) VariantCompoundsWith(string, ParsedVariant) bool {
	return false
}
