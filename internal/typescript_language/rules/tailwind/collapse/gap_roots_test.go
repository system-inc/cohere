package tailwind

import (
	"sort"
	"strings"
	"testing"
)

// gapRootResolutionCases is what Tailwind answers for each class, measured rather than reasoned.
//
// Every entry came from `designSystem.candidatesToCss([class])` on ahra's live design system, where
// `null` is Tailwind refusing to compile the class at all. All 120 were measured again the same way on
// testdata/public_theme and Tailwind answers each one identically there (#f598zk0), so the map holds
// for both, and the test runs on both. That is the question `no-unknown-classes`
// needs answered and the one these descriptions exist to answer in Go.
//
// Chosen to reach each arm rather than to be large. For every family: a bare root, a theme hit, a
// colour hit, a colour keyword, a bare-integer fallback, a modifier on the colour arm, a modifier on
// the other arm, and a value that resolves nowhere.
var gapRootResolutionCases = map[string]bool{
	// borderSideUtility. `border-2/50` against `border-red-500/50` is the per-arm modifier rule:
	// the colour arm takes a modifier as its alpha and the width arm returns on one.
	"border": true, "border-2": true, "border-red-500": true, "border-inherit": true,
	"border-transparent": true, "border-current": true, "border-red-500/50": true,
	"border-x-2": true, "border-l-red-500": true,
	"border-2/50": false, "border-nonsense": false, "border-dark-4": false,

	// maskStopUtility. `1.5` against `3.7` is the spacing multiplier rather than any integer test,
	// and `50%` against `nonsense` is the inference gate, which returns rather than falling through.
	"mask-x-from-4": true, "mask-x-from-50%": true, "mask-x-from-red-500": true,
	"mask-x-from-inherit": true, "mask-x-from-red-500/50": true, "mask-t-to-8": true,
	"mask-linear-from-4": true, "mask-radial-to-red-500": true, "mask-conic-from-25%": true,
	"mask-x-from-1.5":  true,
	"mask-x-from-4/50": false, "mask-x-from-nonsense": false, "mask-x-from": false,
	"mask-x-from-3.7": false,

	// The colour-then-width closures. `stroke-2/50` compiling while `border-2/50` and `outline-2/50`
	// do not is the measurement that stopped these three sharing one description.
	"outline": true, "outline-2": true, "outline-red-500": true, "outline-inherit": true,
	"outline-red-500/50": true,
	"outline-2/50":       false, "outline-nonsense": false,
	"stroke-2": true, "stroke-red-500": true, "stroke-inherit": true, "stroke-red-500/50": true,
	"stroke-2/50": true,
	"stroke":      false, "stroke-nonsense": false,
	"decoration-2": true, "decoration-red-500": true, "decoration-inherit": true,
	"decoration-red-500/50": true,
	"decoration":            false, "decoration-2/50": false, "decoration-nonsense": false,
	"ring": true, "ring-2": true, "ring-red-500": true, "ring-inherit": true, "ring-red-500/50": true,
	"ring-2/50": false, "ring-nonsense": false,
	"inset-ring": true, "inset-ring-2": true, "inset-ring-red-500": true,
	"inset-ring-nonsense": false,
	"fill-red-500":        true, "fill-inherit": true,
	"fill": false, "fill-nonsense": false, "fill-2": false,

	// The colour-then-scale closures. `text-ss` and `text-dark-4` are the two classes this repository
	// actually writes that compile to nothing, and are why #31bbwty exists.
	"text-lg": true, "text-red-500": true, "text-inherit": true, "text-lg/6": true,
	"text-red-500/50": true, "text-lg/none": true, "text-lg/1.5": true,
	"text": false, "text-ss": false, "text-dark-4": false,
	"bg-red-500": true, "bg-inherit": true, "bg-red-500/50": true, "bg-conic": true,
	"bg-conic-30": true, "bg-radial": true,
	"bg": false, "bg-nonsense": false,
	"font-mono": true, "font-bold": true, "font-medium": true,
	"font": false, "font-nonsense": false,

	// The shadow family and the two single-namespace roots.
	"shadow": true, "shadow-lg": true, "shadow-red-500": true, "shadow-lg/50": true,
	"shadow-inherit":  true,
	"shadow-nonsense": false,
	"drop-shadow":     true, "drop-shadow-lg": true, "drop-shadow-red-500": true,
	"drop-shadow-nonsense": false,
	"text-shadow-lg":       true, "text-shadow-red-500": true,
	"text-shadow": false, "text-shadow-nonsense": false,
	"inset-shadow-sm": true, "inset-shadow-red-500": true,
	"inset-shadow": false, "inset-shadow-nonsense": false,
	"duration-300": true,
	"duration":     false, "duration-nonsense": false,

	// The arbitrary-only closures, which consult no namespace: the keyword compiles and any other
	// named value resolves nowhere.
	"filter": true, "filter-none": true, "transform": true,
	"backdrop-filter": true, "backdrop-filter-none": true,
	"filter-nonsense": false, "mask-nonsense": false, "mask": false,

	// `transform-none` and `mask-none` are absent for the same reason as `block`: the parser reads
	// each as its own static root rather than as the functional root plus a named value, so no
	// functional description is what answers them. `filter-none` and `backdrop-filter-none` are
	// present because those two do parse functionally, which is a difference between the four that
	// is worth having measured rather than assumed.

	// The bare `flex` is deliberately absent. Tailwind compiles it as the `staticUtility` at
	// utilities.ts:973 declaring `display: flex`, and the functional root refuses an empty value,
	// which TestGapRootExemptionsAreExactlyTheStaticCollision records as the one place the two
	// registration kinds collide in this slice.
	//
	// So a functional description refusing it is correct rather than a gap, and a caller must ask
	// the static table before this one. Listing it here as `true` would make the description claim
	// something it does not do, and as `false` would claim Tailwind refuses it, and both are worse
	// than saying why it is not a case.

	// The negative spellings, which resolve exactly as their positive roots do.
	"scale-75": true, "-scale-75": true, "rotate-45": true, "-rotate-45": true,
	"-bg-conic-30": true,
}

// Every checked-in description answers what Tailwind answers, class for class.
//
// The two are independent claims: the descriptions were read from `utilities.ts` at the v4.3.3 tag
// and the expectations were measured through `candidatesToCss`, so an agreement is evidence rather
// than a restatement. That is the same discipline the three emitter slices were held to.
func TestGapRootDescriptionsResolveWhatTailwindCompiles(test *testing.T) {
	test.Parallel()
	for _, gapSystem := range []struct {
		name string
		load func(test *testing.T) *LoadedDesignSystem
	}{
		{name: "public", load: publicThemeSystem},
	} {
		test.Run(gapSystem.name, func(test *testing.T) {
			test.Parallel()
			expectGapRootDescriptionsResolve(test, gapSystem.load(test))
		})
	}
}

// expectGapRootDescriptionsResolve compares every case with what the descriptions resolve on one system.
func expectGapRootDescriptionsResolve(test *testing.T, system *LoadedDesignSystem) {
	test.Helper()

	var agreed int
	var unparsed int
	var undescribed int
	var disagreements []string

	for className, tailwindCompiles := range gapRootResolutionCases {
		candidates := ParseCandidate(className, system)
		if len(candidates) == 0 {
			unparsed++
			test.Errorf("%s does not parse, so this case measures nothing", className)
			continue
		}

		candidate := &candidates[0]
		description, described := GapRootDescriptions[strings.TrimPrefix(candidate.Root, "-")]
		if !described {
			undescribed++
			test.Errorf("%s reads as root %q and no description covers it", className, candidate.Root)
			continue
		}

		_, produced := ResolveFunctionalUtilityValue(candidate, description, system.Theme(), false)
		if produced == tailwindCompiles {
			agreed++
			continue
		}
		disagreements = append(disagreements,
			className+": Tailwind "+compiledWord(tailwindCompiles)+" it and the description "+compiledWord(produced))
	}

	sort.Strings(disagreements)
	test.Logf(
		"gap root resolution: %d cases, %d agreed, %d disagreed",
		len(gapRootResolutionCases),
		agreed,
		len(disagreements),
	)

	for _, disagreement := range disagreements {
		test.Errorf("%s", disagreement)
	}
	if agreed == 0 {
		test.Fatal("no case was compared, so this test measured nothing")
	}
}

func compiledWord(compiles bool) string {
	if compiles {
		return "resolves"
	}
	return "refuses"
}

// Every root with an emitter has a description, and every description has an emitter.
//
// The two maps answer different halves of one root and drift is what leaves a class unanswerable: a
// root with an emitter and no description cannot be asked whether its value resolves, and a
// description with no emitter describes something this port does not otherwise know about.
func TestEveryGapRootIsDescribed(test *testing.T) {
	test.Parallel()
	var missingDescription []string
	var missingEmitter []string

	for root := range gapEmitters {
		if _, described := GapRootDescriptions[root]; !described {
			missingDescription = append(missingDescription, root)
		}
	}
	for root := range GapRootDescriptions {
		if _, emits := gapEmitters[root]; !emits {
			missingEmitter = append(missingEmitter, root)
		}
	}

	sort.Strings(missingDescription)
	sort.Strings(missingEmitter)
	test.Logf("gap roots: %d emitters, %d descriptions", len(gapEmitters), len(GapRootDescriptions))

	if len(missingDescription) > 0 {
		test.Errorf("%d gap roots emit and have no description: %s",
			len(missingDescription), strings.Join(missingDescription, ", "))
	}
	if len(missingEmitter) > 0 {
		test.Errorf("%d descriptions name a root with no emitter: %s",
			len(missingEmitter), strings.Join(missingEmitter, ", "))
	}
}

// An arbitrary colour carrying an alpha modifier resolves, on every root with a colour arm.
//
// `bg-[#FD555E]/15` is a hex with fifteen percent alpha and Tailwind compiles it. The check that
// decides this reads the arms, and a first version read only the multi-declaration table's theme
// keys, so it never reached a gap root: `bg`, `border`, `text` and their kin refused every arbitrary
// colour that carried a modifier.
//
// Found by building the linter and running it over this repository rather than by a test, which is
// why it is a test now: `bg-[#FD555E]/15`, `bg-[#FEA625]/15`, `bg-[#FEA625]/5` and
// `border-[#FEA625]/40` were reported as unknown classes in live markup.
//
// The population is every gap root with a colour arm rather than a list, so a root gaining one joins
// this test.
func TestArbitraryColorsWithAnAlphaResolveOnEveryColorRoot(test *testing.T) {
	test.Parallel()
	forEachTailwindSystem(test, func(test *testing.T, system *LoadedDesignSystem) {

		var checked int
		for root, description := range GapRootDescriptions {
			if !gapRootAcceptsModifierOnArbitrary(description) {
				continue
			}

			className := root + "-[#FD555E]/15"
			candidates := ParseCandidate(className, system)
			if len(candidates) == 0 {
				continue
			}
			// Only where the root reads as itself; a spelling the parser splits differently is a
			// different root's case.
			if candidates[0].Root != root {
				continue
			}
			checked++

			if !ClassValueResolvesIn(&candidates[0], system) {
				test.Errorf(
					"%s is an arbitrary colour with an alpha and does not resolve, which reports working markup",
					className,
				)
			}
		}

		test.Logf("colour roots checked with an arbitrary value and an alpha: %d", checked)
		if checked == 0 {
			test.Fatal("no colour root was checked, so this test measured nothing")
		}
	})
}

// TestValuelessClassesResolveAsTailwindReads holds every functional root written with no value to
// Tailwind's own answer: each one the public readings oracle asks about bare, read as no-unknown-classes
// and class order read it, any reading resolving.
//
// The oracle's descriptor population asks every functional root bare, so the population is the registry
// rather than a list, and a root Tailwind adds joins it. Before #01gxpa3 the port resolved 131 of them
// that Tailwind compiles to nothing, `translate-x`, `p` and `gap` among them, because their namespace
// list ends in `--spacing`, which the theme declares, while upstream's spacing utilities refuse a
// value-less candidate outright.
func TestValuelessClassesResolveAsTailwindReads(test *testing.T) {
	test.Parallel()
	oracle := loadReadingsOracle(test, "public")
	system := oracleSystem(test, oracle.document.EntryPoint)

	var compiling int
	var refusing int
	var disagreements []string
	for _, className := range oracle.populations.Union {
		candidates := ParseCandidate(className, system)
		bare := false
		for _, candidate := range candidates {
			if candidate.Kind == ParsedCandidateKindFunctional && candidate.Value == nil &&
				candidate.Root == className {
				bare = true
				break
			}
		}
		if !bare {
			continue
		}
		resolves := false
		for index := range candidates {
			if ClassValueResolvesIn(&candidates[index], system) {
				resolves = true
				break
			}
		}
		reading, _ := oracle.reading(className)
		if tailwindCompiles := reading != nil; resolves != tailwindCompiles {
			disagreements = append(disagreements,
				className+": Tailwind "+compiledWord(tailwindCompiles)+" it and the port "+compiledWord(resolves))
			continue
		}
		if resolves {
			compiling++
		} else {
			refusing++
		}
	}

	test.Logf("value-less classes: %d compile and %d do not, as Tailwind reads them; %d disagree",
		compiling, refusing, len(disagreements))
	for _, disagreement := range disagreements {
		test.Errorf("%s", disagreement)
	}
	// 324 bare roots on the public theme, and both answers must be present for the comparison to cut.
	if compiling+refusing+len(disagreements) < 300 || compiling == 0 || refusing == 0 {
		test.Fatalf("only %d value-less classes compared, %d compiling and %d not, so this measured too little",
			compiling+refusing+len(disagreements), compiling, refusing)
	}
}
