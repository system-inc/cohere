// The Tier 2 differential: `{order, count}` per class, over a whole registry, against Tailwind.
//
// This is the tier above the per-component fixtures rather than a replacement for them. Six
// components have landed and each carries Tailwind-verified corpus of its own, which is the right
// shape for testing a component and cannot see the thing this file exists to see.
//
// # What a component fixture cannot reach
//
// `descriptor_fixtures_public` handed the Go side a value that had already been decoded: a
// `{kind, root, value, modifier}` the JavaScript extractor parsed, with the question "does Lookup
// map this to the right reading". That tested the lookup exactly, and it stepped over the seam; the
// descriptor tests now parse each class themselves, from the readings oracle (#1mcvp3r). A class
// is a *string*. Turning the string into a candidate is `ParseCandidate`'s job, and a suite that
// begins from a candidate has tested both halves while never testing the join.
//
// The precedent is on the record in this slice. `segment` was verified exclusively through
// `InferDataType`, which launders its errors, so mutations to `segment` changed nothing any test
// could observe. A component reachable only through its caller is not tested, and a *seam* is
// reachable only through a fixture that has already crossed it, so the same hole applies one level
// up. This file starts from the class name and ends at the reading, and everything between is the
// Go side's problem, which is the point.
//
// # The outcome lattice, and why silence is a bucket rather than a pass
//
// Every class lands in exactly one Outcome. The lattice is the whole design, because the failure
// this harness was built to refuse is a differential that scores mutual silence as agreement. In the
// public theme's corpus 8 of 4,972 distinct classes return null from Tailwind, and the expanded
// registry adds 30 more per system where Tailwind advertises a modifier it then refuses. Those are the
// classes most likely to break and the ones a naive differential is blind to, so `BothSilent` is
// counted, reported, and bounded, never folded into agreement.
//
// The rate a reader trusts is therefore computed over *answered* classes, and the silent counts are
// asserted separately against measured figures. A run in which every class went silent scores an
// agreement rate of zero over an empty denominator rather than a hundred percent over nothing, and
// a Population that fell below its floor disqualifies the comparison before any rate is read.
//
// # The vocabulary is `internal/differential`'s
//
// `Population`, `Control` and `ControlsProven` are that package's ideas and are not renamed here:
// the empty diff is not proof of agreement, and a harness that has never returned a positive has not
// been shown able to. `Finding` does not transfer, since a per-class `{order, count}` comparison is
// not keyed like a rule finding, so this file carries `Divergence` instead and says so rather than
// inventing a second word for the same concept.
package tailwind

import (
	"fmt"
	"strings"
)

// ReadingSource is the Go side of the differential, pluggable so a component wires in as it lands.
//
// The interface exists because the port arrives in phases and the harness is built alongside them
// rather than after. Today `LiveReadingSource` runs the real path, `ParseCandidate` into
// `Table.Lookup`. As the `@utility` evaluator and the variant work land they replace or wrap it, and
// the lattice, the controls and the assertions below do not change. A harness written against the
// concrete path would have to be rewritten by whoever lands the next component, which is how a
// harness stops being run.
//
// Reading returns `ok` false for "this side has no answer", which is a first-class outcome and never
// an error. The distinction is load-bearing: declining to answer is what the descriptor model does
// on the 18 per-declaration roots by design, and it must be visible as silence rather than
// laundered into a zero Reading that compares equal to something.
type ReadingSource interface {
	// Name identifies the source in the report.
	Name() string
	// Reading returns the reading for a class name, and whether this side can answer at all.
	Reading(className string) (Reading, bool)
}

// Outcome is which of the five states a single class landed in.
//
// Five rather than two, and the three beyond agree/disagree are the reason this type exists. A
// two-state comparison has to put "neither side answered" somewhere, and every place it can put it
// is wrong: as agreement it is blind, as disagreement it is noise on classes Tailwind genuinely
// does not compile.
type Outcome string

const (
	// OutcomeAgreed is both sides answering, with equal readings. The only clean state.
	OutcomeAgreed Outcome = "agreed"
	// OutcomeDisagreed is both sides answering different readings. A defect in the port.
	OutcomeDisagreed Outcome = "disagreed"
	// OutcomeGoSilent is Tailwind answering and the Go side declining.
	//
	// A defect unless it is a known boundary of the model. The descriptor model declines the 18
	// per-declaration roots deliberately, and that is the difference between a boundary that was
	// measured and a component that quietly stopped answering, which look identical in a count.
	OutcomeGoSilent Outcome = "go-silent"
	// OutcomeTailwindSilent is the Go side answering where Tailwind returned null.
	//
	// Always a defect, and the direction that is easiest to miss. The Go side inventing a reading
	// for a class Tailwind does not compile is a rule that will sort a class nobody can write, and
	// no count of agreements will surface it.
	OutcomeTailwindSilent Outcome = "tailwind-silent"
	// OutcomeBothSilent is neither side answering.
	//
	// Counted and bounded, never scored. This is requirement three of the harness: a side reporting
	// nothing is a failed run and not a clean one, so this bucket has a ceiling of its own and a run
	// that drifts into silence fails on the ceiling rather than passing on an empty diff.
	OutcomeBothSilent Outcome = "both-silent"
)

// Divergence is one class the two sides did not agree on.
//
// Named apart from `internal/differential`'s `Finding` because it is not one: a Finding is a rule
// firing at a file and a line, keyed so two gates' spellings can be collapsed onto each other. This
// is a class and two readings. Reusing the name would imply a shared key that does not exist.
type Divergence struct {
	// ClassName is the class both sides were asked about.
	ClassName string
	// Population is which population it came from, `registry` or `corpus`.
	Population string
	// Outcome is which of the four non-agreeing states this landed in.
	Outcome Outcome
	// TailwindReading is what Tailwind said, valid only when TailwindAnswered.
	TailwindReading Reading
	// TailwindAnswered is whether Tailwind produced a reading at all.
	TailwindAnswered bool
	// GoReading is what the Go side said, valid only when GoAnswered.
	GoReading Reading
	// GoAnswered is whether the Go side produced a reading at all.
	GoAnswered bool
	// Planted marks a divergence a control caused rather than one observed in the design system.
	//
	// Carried for the reason `internal/differential` carries it: a planted divergence and an
	// observed one are the same shape in a table, and a run with three controls once reported
	// "differences: 3" on a tree whose real gap was zero. Three problems, and zero problems plus
	// three proofs the instrument works, are not the same sentence. The controls still appear,
	// because hiding them makes the evidence of detection invisible where a reader is looking.
	Planted bool
}

// Control is a deliberate defect the harness must detect.
//
// The concept is `internal/differential`'s and so is the reason: a check that has never returned a
// positive has not been shown able to. It is planted differently here, because there is no tree to
// write a file into. A control wraps the Go `ReadingSource` and corrupts its answers, and the run is
// then required to land a stated number of classes in a stated Outcome.
//
// The required outcome is named rather than inferred from "something failed", and that is the part
// worth being strict about. A control that corrupts a reading and a control that removes a root
// both make the run fail, and they fail in different directions: one produces disagreements and the
// other produces Go-side silence. A harness that accepted either as proof of the other would report
// detection it had not demonstrated, which is the failure the whole package refuses.
type Control struct {
	// Name identifies the control in the report.
	Name string
	// Detail says what the control corrupts, in one line, for the report.
	Detail string
	// Corrupt wraps the honest Go side in one that is deliberately wrong.
	Corrupt func(honest ReadingSource) ReadingSource
	// ExpectedOutcome is the bucket the corruption must land classes in.
	ExpectedOutcome Outcome
	// MinimumDetections is how many classes must land there. A floor rather than an exact count,
	// because the registry grows and a control that has to be re-tuned on every token added is a
	// control that gets deleted. It only has to be high enough that a corruption which changed
	// nothing cannot pass.
	MinimumDetections int
}

// ControlResult is what a control actually did.
type ControlResult struct {
	// Control is the control that ran.
	Control Control
	// Detections is how many classes landed in the expected outcome.
	Detections int
	// Detected is whether it met its floor.
	Detected bool
	// Detail explains a miss, empty on a hit.
	Detail string
}

// SystemDivergence is how far apart the design systems themselves are.
//
// It is a property of the fixture rather than of a run, and it is passed into Compare rather than
// defaulted, so that a caller which forgets it fails the divergence assertion loudly instead of
// reporting three zeros. Three zeros here read as "the systems are identical", which is the exact
// claim RepositoriesDiverge exists to refuse to make by accident.
type SystemDivergence struct {
	// SharedRegistryClasses is how many registry classes both systems hold.
	SharedRegistryClasses int
	// DivergentReadings is how many of those shared classes read differently. Measured one,
	// `container`, which declares one width per breakpoint and the planted theme adds two: order
	// indexes the declared property, so two systems declaring the same properties with different
	// values read alike.
	DivergentReadings int
	// UniqueToOneSystem is how many registry classes exist in exactly one system. Measured, about
	// one for every seventeen shared, and this is where the per-repository divergence actually
	// lives.
	UniqueToOneSystem int
}

// minimumPlausibleRegistryClasses is the floor below which a run is assumed to have been pointed at
// the wrong thing.
//
// A threshold rather than an exact count, for the reason the same constant carries in
// `internal/differential`: the design systems grow, and a harness that must be edited every time a
// token lands is a harness whose guard gets commented out. The registry measured 54,305 and 55,377
// expanded across the two systems, 53,239 of them shared, so the floor sits just under the shared
// count: a run that lost a utility family falls below it, and a theme gaining a token does not.
const minimumPlausibleRegistryClasses = 52000

// minimumPlausibleCorpusClasses is the same floor for the corpus, which is an order smaller.
//
// The corpus is the population that carries Tailwind's null readings, so a run that lost it still
// compares 110,000 registry classes and looks entirely healthy while having stopped testing the one
// case this harness was built for. It measured 4,972 distinct classes on the public theme's tree and
// 4,756 on the planted one, so the floor sits just under the smaller.
const minimumPlausibleCorpusClasses = 4500

// maximumPlausibleBothSilentRate bounds the silence.
//
// This is requirement three as a number. Both-silent classes are not scored as agreement, which
// stops them inflating the rate, and that alone does not stop a run drifting into total silence:
// zero disagreements over zero answered classes is not a failure in any comparison that only looks
// at divergences. So the silence has a ceiling. Measured, the expanded registry runs 30 Tailwind nulls
// per system out of 54,305 and 55,377, and the corpus 8 of 4,972 on the public theme and 6 of 4,756
// on the planted one, and the classes neither side answers are 28 and 24, under a tenth of a percent;
// five percent is far enough above that to never fire on a real run and far below any run that has
// actually gone quiet.
const maximumPlausibleBothSilentRate = 0.05

// PopulationRegistry and PopulationCorpus are the two populations, named rather than spelled at each
// use site.
//
// They answer different questions and the difference is load-bearing. The registry is what
// Tailwind advertises, which is the population; the corpus is what someone happened to write, which is
// a sample, and an earlier table in this slice built from a corpus missed nine families. They also
// carry different evidence: the corpus is where Tailwind's null readings live, so a run that lost
// it still compares 110,000 registry classes and looks healthy while having stopped testing the case
// this harness exists for.
const (
	PopulationRegistry = "registry"
	PopulationCorpus   = "corpus"
)

// ClassCase is one class and Tailwind's answer for it.
type ClassCase struct {
	// ClassName is the class as an author would write it.
	ClassName string
	// Population is PopulationRegistry or PopulationCorpus.
	Population string
	// TailwindReading is what Tailwind computed, valid only when TailwindAnswered.
	TailwindReading Reading
	// TailwindAnswered is whether Tailwind produced a reading. False is a real measurement and not
	// missing data: Tailwind declines `border/50`, which it advertised, and 8 corpus classes on the
	// public theme.
	TailwindAnswered bool
}

// SystemCases is one design system's whole population.
type SystemCases struct {
	// SystemName identifies the design system.
	SystemName string
	// Cases is every class, both populations, in fixture order.
	Cases []ClassCase
}

// Compare runs one Go side against Tailwind's answers and returns the report.
//
// The controls run inside the same call rather than in a second pass, for the reason
// `internal/differential` plants before running: two passes over a population that can change
// between them is a window, and the corrupted side must be measured against exactly the answers the
// honest side was measured against or the detection count means something else.
func Compare(
	tailwindVersion string,
	systems []SystemCases,
	divergence SystemDivergence,
	goSide ReadingSource,
	controls []Control,
) Report {
	report := Report{
		TailwindVersion:  tailwindVersion,
		GoSideName:       goSide.Name(),
		SystemDivergence: divergence,
	}

	for _, system := range systems {
		population := Population{SystemName: system.SystemName, ByOutcome: map[Outcome]int{}}

		for _, aCase := range system.Cases {
			// Counted by an exhaustive switch rather than by a default, so a population this
			// function does not know is a loud unknown instead of a silent registry class. A
			// miscounted population moves the floors that decide whether the run is trustworthy at
			// all, which is the one number that must not be quietly wrong.
			switch aCase.Population {
			case PopulationCorpus:
				population.CorpusClasses++
			case PopulationRegistry:
				population.RegistryClasses++
			default:
				population.UnknownPopulationClasses++
			}
			if !aCase.TailwindAnswered {
				population.TailwindNullReadings++
			}

			goReading, goAnswered := goSide.Reading(aCase.ClassName)
			outcome := classify(aCase, goReading, goAnswered)
			population.ByOutcome[outcome]++
			if outcome == OutcomeAgreed {
				continue
			}
			report.Divergences = append(report.Divergences, Divergence{
				ClassName:        aCase.ClassName,
				Population:       aCase.Population,
				Outcome:          outcome,
				TailwindReading:  aCase.TailwindReading,
				TailwindAnswered: aCase.TailwindAnswered,
				GoReading:        goReading,
				GoAnswered:       goAnswered,
			})
		}

		report.Populations = append(report.Populations, population)
	}

	for _, control := range controls {
		report.Controls = append(report.Controls, runControl(systems, goSide, control, &report))
	}

	return report
}

// classify places one class in the lattice.
//
// Written as an explicit two-by-two on "did each side answer" rather than as a chain of early
// returns, because the case that matters is the one an early-return chain drops: both sides silent
// is not a `continue`, it is a bucket with a name and a ceiling.
func classify(aCase ClassCase, goReading Reading, goAnswered bool) Outcome {
	switch {
	case aCase.TailwindAnswered && goAnswered:
		if aCase.TailwindReading.Equal(goReading) {
			return OutcomeAgreed
		}
		return OutcomeDisagreed
	case aCase.TailwindAnswered && !goAnswered:
		return OutcomeGoSilent
	case !aCase.TailwindAnswered && goAnswered:
		return OutcomeTailwindSilent
	default:
		return OutcomeBothSilent
	}
}

// runControl replays the population against a corrupted Go side and checks the corruption was seen.
//
// The corrupted divergences are appended to the report marked Planted, so the evidence that
// detection works is visible in the same table a reader is already reading, and the summary counts
// them apart from observations.
//
// Mutates: report gains one planted divergence per control, the evidence the caller's table shows
func runControl(systems []SystemCases, honest ReadingSource, control Control, report *Report) ControlResult {
	corrupted := control.Corrupt(honest)
	result := ControlResult{Control: control, Detail: control.Detail}

	for _, system := range systems {
		for _, aCase := range system.Cases {
			goReading, goAnswered := corrupted.Reading(aCase.ClassName)
			outcome := classify(aCase, goReading, goAnswered)
			if outcome != control.ExpectedOutcome {
				continue
			}
			result.Detections++
			// One example per control is enough to make the mechanism legible in the report;
			// carrying tens of thousands of planted rows would bury the observed ones.
			if result.Detections == 1 {
				report.Divergences = append(report.Divergences, Divergence{
					ClassName:        aCase.ClassName,
					Population:       aCase.Population,
					Outcome:          outcome,
					TailwindReading:  aCase.TailwindReading,
					TailwindAnswered: aCase.TailwindAnswered,
					GoReading:        goReading,
					GoAnswered:       goAnswered,
					Planted:          true,
				})
			}
		}
	}

	result.Detected = result.Detections >= control.MinimumDetections
	if !result.Detected {
		result.Detail = fmt.Sprintf(
			"%s \u2014 landed %d classes in %s, below the floor of %d",
			control.Detail, result.Detections, control.ExpectedOutcome, control.MinimumDetections,
		)
	}
	return result
}

// AcknowledgedDivergence is one class the two sides are expected to disagree on, and why.
//
// The concept and the mandatory Reason are `internal/differential`'s, and so is the discipline that
// makes them worth having: an acknowledgement with no reason is indistinguishable from a suppression
// someone added to turn a red build green.
//
// Keyed to the exact class rather than to a root or a pattern. A root-wide excuse would swallow the
// next genuine drift under that root, and every acknowledgement below covers a mechanism whose
// extent was measured, so naming the classes costs nothing that the measurement did not already pay.
type AcknowledgedDivergence struct {
	// ClassName is the exact class this excuses.
	ClassName string
	// Outcome is the bucket it is expected to land in. An acknowledgement excuses one outcome and
	// not the class generally: a class acknowledged as go-silent that starts reading *wrongly* is a
	// new defect and must not be covered by the old excuse.
	Outcome Outcome
	// Owner is the task that will resolve it, so an acknowledgement is a pointer to work rather than
	// a permanent dispensation.
	Owner string
	// Reason is why this divergence is correct today, in a sentence a reader can check.
	Reason string
}

// acknowledgedKey is the identity an acknowledgement shares with the divergence it excuses.
func acknowledgedKey(className string, outcome Outcome) string {
	return className + "\x00" + string(outcome)
}

// AcknowledgedIndex builds the lookup a run uses, and refuses an acknowledgement with no reason.
//
// The refusal is an error rather than a silent skip because this list is source code reviewed like
// any other, and an unreasoned entry in it is a defect in the review that the caller must see.
func AcknowledgedIndex(acknowledged []AcknowledgedDivergence) (map[string]AcknowledgedDivergence, error) {
	index := make(map[string]AcknowledgedDivergence, len(acknowledged))
	for _, one := range acknowledged {
		// Go whitespace: a reason written in cohere's own Go source, which no JavaScript tool reads.
		if strings.TrimSpace(one.Reason) == "" {
			return nil, fmt.Errorf(
				"acknowledged divergence for %s has no reason: an unreasoned acknowledgement is a suppression",
				one.ClassName,
			)
		}
		index[acknowledgedKey(one.ClassName, one.Outcome)] = one
	}
	return index, nil
}
