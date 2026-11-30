package tailwind

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/testing/recorded"
)

// The Tier 2 differential, run.
//
// `classorder_differential.go` is the instrument; this file loads the fixture, wires the live Go
// path into it, plants the controls, and asserts. The registry half of each population is the readings
// oracle's (#1mcvp3r): the classes ReadingsRegistryPopulation builds and Tailwind's answers for them.
// The fixture keeps what only it records, each repository's corpus with its answers, and the
// registration tables the parser is handed. Everything here is prefixed `classOrder` because
// three other components are being written into this package concurrently and two agents in one
// evening independently defined a helper called `describeCandidate`, which blocked the whole
// package's tests. A name collision in a test file is a compile error for everybody.

// classOrderFixture is the whole committed fixture.
type classOrderFixture struct {
	TailwindVersion string             `json:"tailwindVersion"`
	GroundTruth     string             `json:"groundTruth"`
	Systems         []classOrderSystem `json:"systems"`
}

type classOrderSystem struct {
	Name               string   `json:"name"`
	EntryPoint         string   `json:"entryPoint"`
	TailwindVersion    string   `json:"tailwindVersion"`
	CorpusRoot         string   `json:"corpusRoot"`
	CorpusNullExamples []string `json:"corpusNullExamples"`
	Counts             struct {
		CorpusOccurrences  int `json:"corpusOccurrences"`
		CorpusClasses      int `json:"corpusClasses"`
		CorpusNullReadings int `json:"corpusNullReadings"`
		DistinctReadings   int `json:"distinctReadings"`
	} `json:"counts"`
	Registration struct {
		Prefix       string              `json:"prefix"`
		UtilityRoots map[string][]string `json:"utilityRoots"`
		VariantRoots map[string]struct {
			Kind          string `json:"kind"`
			Compounds     int    `json:"compounds"`
			CompoundsWith int    `json:"compoundsWith"`
		} `json:"variantRoots"`
	} `json:"registration"`
	Readings []struct {
		Order []int `json:"order"`
		Count int   `json:"count"`
	} `json:"readings"`
	CorpusCases []classOrderCase `json:"corpusCases"`
	// DescriptorTable and Context are the two per-repository halves of the lookup table, captured by
	// the extractors this fixture's generator orchestrates. A system whose halves are fixtures of their
	// own names them in DescriptorTableFixture and ContextFixture instead, and classOrderLoadFixture
	// reads them into these two, so there is one copy of the public theme's table.
	DescriptorTable        extractedTableFile   `json:"descriptorTable"`
	Context                extractedContextFile `json:"context"`
	DescriptorTableFixture string               `json:"descriptorTableFixture"`
	ContextFixture         string               `json:"contextFixture"`
}

// classOrderCase is one class and an index into the system's interned readings.
//
// `readingIndex` of -1 is Tailwind declining, and it is deliberately a value in the same column as
// every other answer rather than an absent field. This harness exists to refuse to score silence as
// agreement, and spelling silence as missing data would be a poor start.
type classOrderCase struct {
	ClassName    string `json:"className"`
	ReadingIndex int    `json:"readingIndex"`
}

var (
	classOrderFixtureOnce  sync.Once
	classOrderFixtureValue *classOrderFixture
	classOrderFixtureError error
)

func classOrderLoadFixture(test *testing.T) *classOrderFixture {
	test.Helper()
	classOrderFixtureOnce.Do(func() {
		path := filepath.Join("testdata", "classorder_fixtures")
		contents, joinError := recorded.Join(path)
		if joinError != nil {
			classOrderFixtureError = joinError
			return
		}
		classOrderFixtureValue = &classOrderFixture{}
		if decodeError := json.Unmarshal(contents, classOrderFixtureValue); decodeError != nil {
			classOrderFixtureError = fmt.Errorf("parse %s: %w", path, decodeError)
			return
		}
		for index := range classOrderFixtureValue.Systems {
			system := &classOrderFixtureValue.Systems[index]
			if system.DescriptorTableFixture == "" {
				continue
			}
			system.DescriptorTable, system.Context, classOrderFixtureError = readTestTableFiles(
				system.DescriptorTableFixture, system.ContextFixture)
			if classOrderFixtureError != nil {
				return
			}
		}
	})
	if classOrderFixtureError != nil {
		test.Fatalf("loading the class-order fixture: %v", classOrderFixtureError)
	}
	return classOrderFixtureValue
}

// classOrderRegistryClasses is how many classes each system's registry population holds: every one
// ReadingsRegistryPopulation built when the registry's answers moved into the readings oracle, which
// guards the population against a shortened class list or a lost modifier probe.
var classOrderRegistryClasses = map[string]int{"public": 54305, "planted": 55377}

// classOrderCases turns one fixture system into the harness's population: the registry from its theme's
// readings oracle, then the corpus the fixture records.
func classOrderCases(test *testing.T, system *classOrderSystem) SystemCases {
	test.Helper()
	oracle := loadReadingsOracle(test, system.Name)
	registry := oracle.populations.Registry
	if len(registry) != classOrderRegistryClasses[system.Name] {
		test.Fatalf("%s: the registry population holds %d classes and held %d when its answers moved into the "+
			"readings oracle; a smaller registry asks Tailwind a smaller question",
			system.Name, len(registry), classOrderRegistryClasses[system.Name])
	}
	cases := make([]ClassCase, 0, len(registry)+len(system.CorpusCases))
	for _, className := range registry {
		aCase := ClassCase{ClassName: className, Population: PopulationRegistry}
		if reading, _ := oracle.reading(className); reading != nil {
			aCase.TailwindReading = Reading{Order: reading.Order, Count: reading.Count}
			aCase.TailwindAnswered = true
		}
		cases = append(cases, aCase)
	}
	for _, entry := range system.CorpusCases {
		aCase := ClassCase{ClassName: entry.ClassName, Population: PopulationCorpus}
		if entry.ReadingIndex >= 0 {
			reading := system.Readings[entry.ReadingIndex]
			aCase.TailwindReading = Reading{Order: reading.Order, Count: reading.Count}
			aCase.TailwindAnswered = true
		}
		cases = append(cases, aCase)
	}
	return SystemCases{SystemName: system.Name, Cases: cases}
}

// classOrderDivergence is how the two systems' registries differ, from their readings oracles: the classes
// both hold, how many of those read differently, and how many only one holds.
//
// The claim this whole port rests on is that a table generated from one repository is wrong for another,
// and this is where it is measured. It is mostly membership: a token in one theme's `@theme` or a root in
// its `@utility` is what makes a class exist at all. So the divergence must not be empty, `f7d1d8d`'s
// discipline: an assertion that fails if the claim ever becomes trivially true.
func classOrderDivergence(test *testing.T, fixture *classOrderFixture) SystemDivergence {
	test.Helper()
	if len(fixture.Systems) != 2 {
		test.Fatalf("the fixture measures %d design systems, and the divergence is between two", len(fixture.Systems))
	}
	left := loadReadingsOracle(test, fixture.Systems[0].Name)
	right := loadReadingsOracle(test, fixture.Systems[1].Name)
	divergence := SystemDivergence{}
	inRight := make(map[string]bool, len(right.populations.Registry))
	for _, className := range right.populations.Registry {
		inRight[className] = true
	}
	for _, className := range left.populations.Registry {
		if !inRight[className] {
			divergence.UniqueToOneSystem++
			continue
		}
		divergence.SharedRegistryClasses++
		leftReading, _ := left.reading(className)
		rightReading, _ := right.reading(className)
		if (leftReading == nil) != (rightReading == nil) || leftReading != nil &&
			(!slices.Equal(leftReading.Order, rightReading.Order) || leftReading.Count != rightReading.Count) {
			divergence.DivergentReadings++
		}
	}
	divergence.UniqueToOneSystem += len(right.populations.Registry) - divergence.SharedRegistryClasses
	if divergence.UniqueToOneSystem == 0 && divergence.DivergentReadings == 0 {
		test.Fatal("the two design systems no longer diverge at all, so this differential no longer demonstrates " +
			"that a per-repository table is required")
	}
	test.Logf("design systems: %d shared registry classes, %d read differently, %d present in only one",
		divergence.SharedRegistryClasses, divergence.DivergentReadings, divergence.UniqueToOneSystem)
	return divergence
}

// classOrderDesignSystem answers the parser's four questions from the tables Tailwind reported.
//
// It carries its own registration tables rather than borrowing `candidate_fixtures.json`, which
// belongs to the candidate parser's suite and whose shape is that author's to change. A harness
// whose population silently depends on another component's fixture breaks when that component is
// refactored, and the break arrives disguised as a differential finding.
type classOrderDesignSystem struct {
	system *classOrderSystem
}

func (designSystem *classOrderDesignSystem) Prefix() string {
	return designSystem.system.Registration.Prefix
}

func (designSystem *classOrderDesignSystem) HasUtility(root string, kind UtilityKind) bool {
	for _, declared := range designSystem.system.Registration.UtilityRoots[root] {
		if declared == string(kind) {
			return true
		}
	}
	return false
}

func (designSystem *classOrderDesignSystem) HasVariant(root string) bool {
	_, exists := designSystem.system.Registration.VariantRoots[root]
	return exists
}

func (designSystem *classOrderDesignSystem) VariantKind(root string) ParsedVariantKind {
	return ParsedVariantKind(designSystem.system.Registration.VariantRoots[root].Kind)
}

// VariantCompoundsWith reproduces upstream's `Variants.compoundsWith`, over this fixture's own
// bitmasks.
//
// Both masks are carried and both are consulted: `compounds` is what a variant produces and
// `compoundsWith` is what it accepts, and they differ on the same variant (`not` is 2 and 3).
// Inferring one from the other would make every compound-variant parse agree for the wrong reason.
func (designSystem *classOrderDesignSystem) VariantCompoundsWith(parent string, child ParsedVariant) bool {
	parentInfo, parentExists := designSystem.system.Registration.VariantRoots[parent]
	if !parentExists {
		return false
	}

	var childCompounds int
	if child.Kind == ParsedVariantKindArbitrary {
		childCompounds = int(compoundsForSelectors([]string{child.Selector}))
	} else {
		childInfo, childExists := designSystem.system.Registration.VariantRoots[child.Root]
		if !childExists {
			return false
		}
		childCompounds = childInfo.Compounds
	}

	return parentInfo.CompoundsWith&childCompounds != 0
}

// classOrderTable builds one design system's lookup table from its half of the fixture, through
// buildTestTable, the one definition of how a measured bucket becomes a `Reading`.
func classOrderTable(test *testing.T, system *classOrderSystem) *Table {
	test.Helper()
	if len(system.DescriptorTable.Roots) == 0 || len(system.Context.Namespaces) == 0 {
		// An empty half builds a table that declines everything, which reads downstream as a port
		// that stopped answering rather than as a fixture that lost a field.
		test.Fatalf("%s: the fixture carries %d descriptor roots and %d namespaces; a table cannot be built from that",
			system.Name, len(system.DescriptorTable.Roots), len(system.Context.Namespaces))
	}
	return buildTestTable(&system.DescriptorTable, &system.Context)
}

// The two mechanisms this tier found on its first run, and the tasks that own them.
//
// They are written as *predicates over the fixture* rather than as a list of class names. Both were
// reduced to a reproducible probe against Tailwind before being written down, and a predicate says
// which mechanism a class falls under, so a class that stops matching stops being excused and a
// class that starts matching is covered without anyone editing a list. A hand-written list would
// drift silently the moment a repository added a shadow token.
//
// Each is a finding handed onward, not a dispensation. Both are bounded below by an expected count,
// so an acknowledgement that quietly stopped applying fails the run rather than shrinking it.

// classOrderUnresolvableAlphaRoots are the roots whose alpha modifier gains a declaration when the
// modifier cannot be resolved at build time.
//
// # The mechanism
//
// Phase 0 measured the modifier as three states and recorded that its *value* is otherwise not
// consulted, so `/25`, `/[0.5]` and `/[var(--a)]` are one bucket. That holds on 28,963 of 28,986
// probed registry classes and fails on 23, all in the shadow families, identically on both design
// systems, which is what says the mechanism belongs to Tailwind rather than to either repository.
//
// It is visible in the emitted CSS. A statically resolvable alpha lets Tailwind fold the colour at
// build time into one declaration:
//
//	shadow-lg/[0.5]      --tw-shadow: ... oklab(from rgb(0 0 0 / 0.1) l a b / 50%) ...
//
// An alpha holding a runtime `var()` cannot be folded, so Tailwind emits a literal fallback *and*
// an `@supports (color: lab(from red l a b))` block carrying the relative-colour form:
//
//	shadow-lg/[var(--a)] --tw-shadow: ... rgb(0 0 0 / 0.1) ...
//	                     @supports ... { --tw-shadow: ... oklab(from ... / var(--a)) ... }
//
// That second declaration is the difference between `#3` and `#4`. The discriminator is resolvability
// and not the `var` token: `/[--x]` and `/[calc(1/2)]` both read `#3`. So this is a fourth modifier
// state, and modelling it is the descriptor table's work rather than this harness's.
var classOrderUnresolvableAlphaRoots = []string{"shadow", "inset-shadow", "text-shadow", "drop-shadow"}

// classOrderUnresolvableAlpha reports whether a class is the fourth-modifier-state mechanism.
//
// The modifier must be arbitrary and must contain a `var()` reference, which is the only construct
// among the probed shapes that Tailwind cannot fold at build time.
func classOrderUnresolvableAlpha(className string) bool {
	slash := strings.LastIndex(className, "/[")
	if slash < 0 || !strings.HasSuffix(className, "]") {
		return false
	}
	modifier := className[slash+2 : len(className)-1]
	if !strings.Contains(modifier, "var(") {
		return false
	}
	root := className[:slash]
	if colon := strings.LastIndexByte(root, ':'); colon >= 0 {
		root = root[colon+1:]
	}
	for _, prefix := range classOrderUnresolvableAlphaRoots {
		if root == prefix || strings.HasPrefix(root, prefix+"-") {
			return true
		}
	}
	return false
}

// classOrderExpectedUnresolvableAlpha is how many classes the mechanism must cover per design system.
//
// The fixture measures 17 on the public theme and 19 on the planted one, every disagreement either
// system has, so the floor is the smaller: a shadow family that stopped disagreeing, or a corpus class
// that left, fails it, and an acknowledgement which stopped applying cannot pass as covered.
const classOrderExpectedUnresolvableAlpha = 17

// classOrderExpectedInventedReadings is how many classes the second mechanism must cover.
//
// # The mechanism
//
// `Table.Lookup` maps a bare value through the namespace precedence and falls through to a fallback
// reading when nothing claims it. Tailwind instead emits no declarations at all, because a utility
// whose value resolved to nothing has nothing to declare. So Go answers and Tailwind declines.
//
// Phase 0 could not have caught this. It measured nulls on the corpus, reported them separately and
// never scored them, which is correct for a component fixture and means the claim "the model does not
// invent readings for classes Tailwind declines" was asserted nowhere. This tier asserts it, which
// is the reason the tier exists above the per-component one.
//
// Six registry classes on both systems, every one the colour-keyword-plus-alpha shape
// (`shadow-inherit/50` puts an alpha on a keyword that cannot carry one), plus corpus classes that
// differ per repository because they are values the repository writes that its own `@utility` cannot
// resolve: `edge--7` and `shadow--4` on the public theme, `wash--4`, `line--4` and `stack-4` on the
// planted one, some behind a variant. Ten on the public theme and twelve on the planted, so the
// ceiling is the larger.
//
// Bounded above rather than below, because this is the direction where a growing number means the
// port has started inventing readings, which is the failure nothing else in the suite watches for.
const classOrderExpectedInventedReadings = 12

// classOrderControls are the deliberate defects the harness must detect.
//
// Requirement four: prove the check can fail before trusting that it passed. Each control corrupts
// the Go side in a different direction and names the bucket it must land classes in, because a
// control that only had to "make something fail" would let one direction of detection stand in for
// the other. A harness that can see wrong readings and cannot see invented ones reports a clean run
// for every class the Go side answers and Tailwind does not.
//
// The floors are floors and not exact counts, so the registry can grow without anyone re-tuning a
// control. Each sits just under the smaller system's measured detections, so a corruption that
// reached only part of the population cannot pass, and a token landing in a theme cannot fail it.
// The three corrupting every answered class detect between 57,054 and 60,097 classes, shifted-order
// the fewest because a reading with no order has no first index to shift.
func classOrderControls() []Control {
	return []Control{
		{
			Name:   "shifted-order",
			Detail: "every reading's first order index shifted by one, which is a wrong answer rather than no answer",
			Corrupt: func(honest ReadingSource) ReadingSource {
				return classOrderCorruptedSource{
					honest: honest,
					transform: func(reading Reading, answered bool) (Reading, bool) {
						if !answered || len(reading.Order) == 0 {
							return reading, answered
						}
						shifted := make([]int, len(reading.Order))
						copy(shifted, reading.Order)
						shifted[0]++
						return Reading{Order: shifted, Count: reading.Count}, true
					},
				}
			},
			ExpectedOutcome:   OutcomeDisagreed,
			MinimumDetections: 55000,
		},
		{
			Name:   "shifted-count",
			Detail: "every reading's declaration count incremented, which is the axis an order-only comparison cannot see",
			Corrupt: func(honest ReadingSource) ReadingSource {
				return classOrderCorruptedSource{
					honest: honest,
					transform: func(reading Reading, answered bool) (Reading, bool) {
						if !answered {
							return reading, answered
						}
						return Reading{Order: reading.Order, Count: reading.Count + 1}, true
					},
				}
			},
			ExpectedOutcome:   OutcomeDisagreed,
			MinimumDetections: 55000,
		},
		{
			Name:   "silent-side",
			Detail: "the Go side declines every class, which is the failure that reads as a clean run when silence is scored as agreement",
			Corrupt: func(honest ReadingSource) ReadingSource {
				return classOrderCorruptedSource{honest: honest, transform: func(Reading, bool) (Reading, bool) {
					return Reading{}, false
				}}
			},
			ExpectedOutcome:   OutcomeGoSilent,
			MinimumDetections: 55000,
		},
		{
			Name:   "invented-reading",
			Detail: "the Go side answers where Tailwind declined, which no count of agreements would surface",
			Corrupt: func(honest ReadingSource) ReadingSource {
				return classOrderCorruptedSource{
					honest: honest,
					transform: func(reading Reading, answered bool) (Reading, bool) {
						if answered {
							return reading, true
						}
						// A plausible-looking reading, which is the point: an invented answer does not
						// announce itself, and Tailwind's silence is the only thing that contradicts it.
						return Reading{Order: []int{1}, Count: 1}, true
					},
				}
			},
			ExpectedOutcome: OutcomeTailwindSilent,
			// Every class Tailwind declines lands here, 30 registry and 8 corpus classes on the public
			// theme and 30 and 6 on the planted, so the floor is the smaller system's 36: a corpus that
			// stopped carrying its nulls cannot pass as a control that fired.
			MinimumDetections: 36,
		},
	}
}

// TestClassOrderDifferential is the Tier 2 run: every class, both design systems, end to end.
func TestClassOrderDifferential(test *testing.T) {
	test.Parallel()
	fixture := classOrderLoadFixture(test)
	divergence := classOrderDivergence(test, fixture)

	systems := make([]SystemCases, 0, len(fixture.Systems))
	sources := make([]*classOrderLiveSource, 0, len(fixture.Systems))
	for index := range fixture.Systems {
		system := &fixture.Systems[index]
		systems = append(systems, classOrderCases(test, system))
		sources = append(sources, &classOrderLiveSource{
			name:         "ParseCandidate + Table.Lookup",
			table:        classOrderTable(test, system),
			designSystem: &classOrderDesignSystem{system: system},
		})
	}

	// One design system at a time, because the table is per repository. Comparing the public theme's
	// classes against the planted theme's table is not a differential, it is the defect this port exists to fix,
	// run deliberately.
	for index := range systems {
		report := Compare(
			fixture.TailwindVersion,
			systems[index:index+1],
			divergence,
			sources[index],
			classOrderControls(),
		)
		classOrderAssertReport(test, fixture, sources[index], report)
	}
}

// classOrderAssertReport is every assertion one run has to pass.
func classOrderAssertReport(test *testing.T, fixture *classOrderFixture, source *classOrderLiveSource, report Report) {
	test.Helper()

	population := report.Populations[0]

	// Trustworthiness first, and separately from what was found. Every reason it can return
	// describes a run whose agreement numbers mean nothing, and reading a rate off an untrustworthy
	// run is the failure mode the whole file is built against.
	//
	// The single-system floor is checked here rather than through Trustworthy's own two-system rule,
	// because this call deliberately passes one system at a time; the two-system requirement is
	// asserted over the fixture in TestClassOrderDifferentialRequiresTwoDesignSystems.
	for _, reason := range classOrderUntrustworthyReasons(report) {
		test.Errorf("%s: untrustworthy run: %s", population.SystemName, reason)
	}

	system := classOrderSystemNamed(fixture, population.SystemName)
	grouped := report.DivergencesByOutcome()

	// A wrong reading is a defect unless it is the fourth-modifier-state mechanism, which is a
	// finding this tier made and handed to the descriptor table rather than a defect in this file.
	//
	// The split is by predicate and both halves are asserted. An unexplained disagreement fails, and
	// so does an explained one that stopped appearing: an acknowledgement covering nothing is an
	// acknowledgement that has quietly become a suppression of some other class.
	var unexplainedDisagreements []Divergence
	var unresolvableAlpha []Divergence
	for _, divergence := range grouped[OutcomeDisagreed] {
		if classOrderUnresolvableAlpha(divergence.ClassName) {
			unresolvableAlpha = append(unresolvableAlpha, divergence)
			continue
		}
		unexplainedDisagreements = append(unexplainedDisagreements, divergence)
	}

	if len(unexplainedDisagreements) > 0 {
		test.Errorf("%s: %d classes read differently in Go and Tailwind, under no known mechanism",
			population.SystemName, len(unexplainedDisagreements))
		for _, divergence := range classOrderSample(unexplainedDisagreements, 20) {
			test.Errorf("  %s (%s): Tailwind %s, go %s",
				divergence.ClassName, divergence.Population,
				divergence.TailwindReading.Format(), divergence.GoReading.Format())
		}
	}
	if len(unresolvableAlpha) < classOrderExpectedUnresolvableAlpha {
		test.Errorf("%s: the unresolvable-alpha mechanism covered %d classes, below the expected %d; "+
			"an acknowledgement that covers nothing is excusing something else",
			population.SystemName, len(unresolvableAlpha), classOrderExpectedUnresolvableAlpha)
	}

	// An invented reading is the direction nothing else in the suite looks at. Tailwind declining
	// a class is the only evidence that contradicts a Go answer, so an unchecked tailwind-silent
	// bucket means the port can invent readings freely.
	//
	// Bounded above rather than forbidden, because the mechanism is understood and belongs to the
	// `@utility` evaluator: the model has no membership test for "does this value resolve at all".
	// A ceiling fails the moment the port starts inventing more than the mechanism accounts for.
	if invented := grouped[OutcomeTailwindSilent]; len(invented) > classOrderExpectedInventedReadings {
		test.Errorf(
			"%s: %d classes where Go answered and Tailwind declined, above the %d the known mechanism accounts for",
			population.SystemName,
			len(invented),
			classOrderExpectedInventedReadings,
		)
		for _, divergence := range classOrderSample(invented, 20) {
			test.Errorf("  %s (%s): Tailwind declined, go %s",
				divergence.ClassName, divergence.Population, divergence.GoReading.Format())
		}
	}

	// Go-side silence is split by mechanism rather than bounded by a rate.
	//
	// A rate ceiling was the first design here and it was wrong in a way worth recording: on the
	// consumer themes this fixture was first recorded on, 407 of one system's 408 declines were the
	// model's own declared boundary, so any ceiling loose enough to admit them was loose enough to
	// hide the 408th, a missing descriptor row a percentage would have absorbed without a word.
	classOrderAssertGoSilence(test, system, source, population, grouped[OutcomeGoSilent])

	// The coverage assertion, stated as its own requirement: a side reporting nothing is a failed
	// run and not a clean one. Trustworthy already refuses a run over the both-silent ceiling; this
	// asserts the positive, that the run actually answered the bulk of what it was given.
	if answered := population.Answered(); answered < population.Total()/2 {
		test.Errorf(
			"%s: only %d of %d classes were answered by both sides; a differential that mostly says nothing is not a clean run",
			population.SystemName,
			answered,
			population.Total(),
		)
	}

	// The controls. Proving the check can fail is what makes the passes above mean anything, and a
	// control that did not fire invalidates the run rather than merely noting a gap.
	if !report.ControlsProven() {
		test.Errorf(
			"%s: controls were not proven in both silent directions; detection has not been demonstrated",
			population.SystemName,
		)
	}
	for _, result := range report.Controls {
		if result.Detected {
			continue
		}
		test.Errorf("%s: control %q did not fire: %s", population.SystemName, result.Control.Name, result.Detail)
	}

	// The populations' own counts, asserted against what the run actually walked. A population that
	// silently lost classes is the failure this catches, and it is invisible in a rate.
	if population.RegistryClasses != classOrderRegistryClasses[population.SystemName] {
		test.Errorf("%s: walked %d registry classes, and the registry population holds %d",
			population.SystemName, population.RegistryClasses, classOrderRegistryClasses[population.SystemName])
	}
	if population.CorpusClasses != system.Counts.CorpusClasses {
		test.Errorf("%s: walked %d corpus classes, fixture recorded %d",
			population.SystemName, population.CorpusClasses, system.Counts.CorpusClasses)
	}

	// Printed on success, because a suite that compared twelve answers and one that compared a
	// hundred and ninety thousand look the same as a green line.
	test.Log("\n" + report.Describe())
}

// classOrderUntrustworthyReasons runs Trustworthy's checks minus the two-system rule.
//
// Factored out rather than parameterised into Trustworthy, because the two-system requirement is
// real and belongs in Trustworthy: a caller handing it one system should be told. This test hands it
// one system deliberately, since the tables are per repository, and asserts the two-system
// requirement over the fixture instead. Suppressing that one reason here and nowhere else keeps
// Trustworthy honest for every other caller.
func classOrderUntrustworthyReasons(report Report) []string {
	_, reasons := report.Trustworthy()
	kept := reasons[:0]
	for _, reason := range reasons {
		if strings.Contains(reason, "design systems measured") {
			continue
		}
		kept = append(kept, reason)
	}
	return kept
}

// classOrderExpectedPerDeclarationDeclines is the floor for declines the model makes on purpose, on
// a design system that declares per-declaration roots.
//
// The public theme declares five, `appear`, `swell`, `-swell`, `drift-up` and `drift-inline`, and
// the Go side declines 493 of its classes under them, from 95 to 108 a root across the registry and
// the corpus. The floor sits under the measured figure by less than the smallest root, so a root
// whose classes stopped declining, or a fixture that lost one, fails it. The planted theme declares
// none: its `@utility` roots each resolve to one declaration set whatever their value.
const classOrderExpectedPerDeclarationDeclines = 480

// classOrderAssertGoSilence checks that every class the Go side declined was declined on purpose.
//
// The model has exactly one declared reason to decline a functional class: `PerDeclaration`, the 18
// repository `@utility` roots whose arity is the count of surviving declarations rather than a
// function of any data type. `Lookup` returns false for those deliberately, because no row of the
// table can answer them and a plausible reading would be wrong in the one place the model knows its
// own boundary. Those are expected and counted.
//
// Anything else is a table gap, and this is the assertion that finds them. Its first run found one:
// `max-w-screen` is registered as both a static and a functional utility, the parser correctly reads
// `max-w-screen-sm` as functional rooted there, and the descriptor table then carried no functional
// row for it. Every functional root on both themes in this fixture now has a row, so no decline
// outside the per-declaration roots is excused, and a system declaring none must decline nothing.
//
// That class of defect is reachable only from a class *name*. A fixture that hands the Go side a
// pre-parsed candidate has already decided the root, so it can never disagree with the parser about
// which root a class has. This is the seam, and this is what testing it finds.
func classOrderAssertGoSilence(
	test *testing.T,
	system *classOrderSystem,
	source *classOrderLiveSource,
	population Population,
	silent []Divergence,
) {
	test.Helper()

	perDeclaration := make(map[string]bool, len(system.Context.PerDeclarationRoots))
	for _, root := range system.Context.PerDeclarationRoots {
		perDeclaration[root] = true
	}
	// A system declaring no per-declaration roots has no declared reason to decline anything, so every
	// decline below is a table gap and the floor does not apply. That a per-declaration boundary is
	// exercised at all is asserted across the systems, in TestClassOrderAcknowledgementsAreStillEarned.

	byRoot := map[string]int{}
	example := map[string]string{}
	declared := 0
	for _, divergence := range silent {
		root := classOrderRootOf(source, divergence.ClassName)
		if perDeclaration[root] {
			declared++
			continue
		}
		byRoot[root]++
		if _, seen := example[root]; !seen {
			example[root] = divergence.ClassName
		}
	}

	if len(perDeclaration) > 0 && declared < classOrderExpectedPerDeclarationDeclines {
		// The declared boundary vanishing is as much a finding as an undeclared decline appearing:
		// it means either the fixture lost the `@utility` roots or the model started answering
		// classes it has no basis to answer.
		test.Errorf("%s: only %d classes were declined under the %d per-declaration roots, below the expected %d",
			population.SystemName, declared, len(perDeclaration), classOrderExpectedPerDeclarationDeclines)
	}

	if len(byRoot) == 0 {
		return
	}

	counts := make([]classOrderRootCount, 0, len(byRoot))
	for root, count := range byRoot {
		counts = append(counts, classOrderRootCount{root: root, count: count})
	}
	sort.Slice(counts, func(left, right int) bool {
		if counts[left].count != counts[right].count {
			return counts[left].count > counts[right].count
		}
		return counts[left].root < counts[right].root
	})

	// The roots are named rather than the classes counted, because "declined 408 classes" is not
	// actionable and "declined every class rooted at `max-w-screen`, which has no descriptor row" is.
	test.Errorf(
		"%s: %d classes were declined under %d roots that are not per-declaration, so the table is missing rows",
		population.SystemName,
		len(silent)-declared,
		len(counts),
	)
	for index, entry := range counts {
		if index >= 15 {
			break
		}
		test.Errorf("  %d declined under root %q, for example %s", entry.count, entry.root, example[entry.root])
	}
}

// classOrderRootCount is one root and how many of its classes the Go side declined.
type classOrderRootCount struct {
	root  string
	count int
}

// classOrderRootOf recovers the utility root a class was declined under, by parsing it.
//
// The root cannot be recovered from the class name alone and the first attempt here proved it:
// stripping the final segment reads `fade-in-translate-full` as rooted at `fade-in-translate`, when
// Tailwind and the parser both root it at `fade-in`, a per-declaration root. That mis-grouping
// turned 18 correctly-declined classes into 18 phantom "missing table rows", which is precisely the
// kind of confident wrong answer this whole tier exists to catch, arriving, fittingly, in the
// harness itself.
//
// So the parser is asked. It is the component that owns the question, it is already wired into this
// test, and a class it cannot parse is reported as unparsed rather than guessed at.
func classOrderRootOf(source *classOrderLiveSource, className string) string {
	candidates := ParseCandidate(className, source.designSystem)
	if len(candidates) == 0 {
		return "(unparsed) " + className
	}
	if candidates[0].Root == "" {
		return "(" + string(candidates[0].Kind) + ") " + className
	}
	return candidates[0].Root
}

func classOrderSample(divergences []Divergence, limit int) []Divergence {
	if len(divergences) <= limit {
		return divergences
	}
	return divergences[:limit]
}

func classOrderSystemNamed(fixture *classOrderFixture, name string) *classOrderSystem {
	for index := range fixture.Systems {
		if fixture.Systems[index].Name == name {
			return &fixture.Systems[index]
		}
	}
	return &classOrderSystem{}
}

// TestClassOrderAcknowledgementsAreStillEarned checks that every excuse still covers something.
//
// An acknowledgement that has stopped applying is worse than one that never existed: it stays in the
// file as a blanket excuse for whatever lands under that root next, and it reads as diligence. So
// each is required to be exercised by at least one design system.
//
// Asserted across both systems rather than within one, because coverage is legitimately per
// repository: the per-declaration boundary is declared by the public theme and not by the planted
// one, so demanding it fire on the planted theme would fail the suite for being correct.
func TestClassOrderAcknowledgementsAreStillEarned(test *testing.T) {
	test.Parallel()
	fixture := classOrderLoadFixture(test)

	declared := 0
	unresolvableAlpha := 0
	invented := 0

	for index := range fixture.Systems {
		system := &fixture.Systems[index]
		source := &classOrderLiveSource{
			name:         "ParseCandidate + Table.Lookup",
			table:        classOrderTable(test, system),
			designSystem: &classOrderDesignSystem{system: system},
		}
		perDeclaration := make(map[string]bool, len(system.Context.PerDeclarationRoots))
		for _, root := range system.Context.PerDeclarationRoots {
			perDeclaration[root] = true
		}

		for _, aCase := range classOrderCases(test, system).Cases {
			goReading, goAnswered := source.Reading(aCase.ClassName)
			switch classify(aCase, goReading, goAnswered) {
			case OutcomeDisagreed:
				if classOrderUnresolvableAlpha(aCase.ClassName) {
					unresolvableAlpha++
				}
			case OutcomeTailwindSilent:
				invented++
			case OutcomeGoSilent:
				if perDeclaration[classOrderRootOf(source, aCase.ClassName)] {
					declared++
				}
			}
		}
	}

	if declared == 0 {
		test.Error(
			"no design system declined a class under a per-declaration root; the model's one declared boundary " +
				"is exercised nowhere, so the go-silent assertion excuses nothing it can show",
		)
	}
	if unresolvableAlpha == 0 {
		test.Error(
			"no design system exercised the unresolvable-alpha mechanism; the acknowledgement no longer covers anything",
		)
	}
	if invented == 0 {
		test.Error(
			"no design system exercised the invented-reading mechanism; the acknowledgement no longer covers anything",
		)
	}

	test.Logf(
		"acknowledgements exercised across %d design systems: %d unresolvable-alpha, %d invented readings, %d per-declaration declines",
		len(fixture.Systems),
		unresolvableAlpha,
		invented,
		declared,
	)
}
