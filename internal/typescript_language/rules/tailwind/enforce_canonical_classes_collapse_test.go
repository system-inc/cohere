package tailwind

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The collapses #sbb2hke found the rule missing or misspelling, each answered as Tailwind 4.3.3's
// canonicalizeCandidates answers it with the rule's options, `{collapse: true, logicalToPhysical: true}`,
// on the theme the case names. Measured over a grid of pairs (w+h, ml+mr, mt+mb, pt+pb, pl+pr, px+py,
// gap-x+gap-y, inset-x+inset-y, top+bottom, scroll-mt+scroll-mb, translate-x+translate-y,
// border-spacing-x+border-spacing-y, -ml+-mr) by values (px, 0, 4, 2.5, 1/2, full, auto, screen, rail,
// gutter, [3px], [3.5rem], [1rem]): before, the rule differed from Tailwind on 75 of the planted theme's
// 131 known pairs and 49 of the public theme's 105; after, on none. Every case below was asked of Tailwind
// on the theme it runs on.

// canonicalTheme is a committed theme split across files, read into the paths a fixture writes them to:
// theme.css where the rule's entry-point search finds it, and its imports beside it.
func canonicalTheme(test *testing.T, directory string) map[string]string {
	test.Helper()
	entries, readDirectoryError := os.ReadDir(directory)
	if readDirectoryError != nil {
		test.Fatalf("reading the theme at %s: %v", directory, readDirectoryError)
	}
	stylesheets := map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".css" {
			continue
		}
		contents, readError := os.ReadFile(filepath.Join(directory, entry.Name()))
		if readError != nil {
			test.Fatalf("reading %s: %v", entry.Name(), readError)
		}
		stylesheets[path.Join(path.Dir(unknownFixtureStylesheetPath), entry.Name())] = string(contents)
	}
	if _, hasEntryPoint := stylesheets[unknownFixtureStylesheetPath]; !hasEntryPoint {
		test.Fatalf("the theme at %s has no theme.css", directory)
	}
	return stylesheets
}

// plantedCanonicalTheme is the planted repository's theme, whose `--spacing-rail` (3.5rem) and
// `--spacing-gutter` (1.25rem) are spacing keys that equal a multiple of its 0.25rem `--spacing`.
func plantedCanonicalTheme(test *testing.T) map[string]string {
	test.Helper()
	return canonicalTheme(test, filepath.Join("collapse", "testdata", "planted_repository", "styles"))
}

// publicCanonicalTheme is the public theme, which declares no spacing key of its own.
func publicCanonicalTheme(test *testing.T) map[string]string {
	test.Helper()
	return canonicalTheme(test, filepath.Join("collapse", "testdata", "public_theme"))
}

// canonicalCollapseCase is one class list and the collapses Tailwind reports for it, in the order the
// rule reports them; the last output is the class the list ends as.
type canonicalCollapseCase struct {
	source  string
	outputs []string
	// inputs, when set, are the classes the first finding must name as the author wrote them.
	inputs []string
}

// expectCanonicalCollapses runs each case on a theme and holds the rule to its collapses: one finding per
// output, each a collapse naming its output, and nothing else.
func expectCanonicalCollapses(test *testing.T, stylesheets map[string]string, cases []canonicalCollapseCase) {
	test.Helper()
	for _, testCase := range cases {
		test.Run(testCase.source, func(test *testing.T) {
			test.Parallel()
			source := `const element = <div className="` + testCase.source + `" />;`
			result := runCanonicalFixtureWithStylesheets(test, "Component.tsx", source, stylesheets, nil)
			wantIds := make([]string, len(testCase.outputs))
			for index := range wantIds {
				wantIds[index] = "canonicalCollapse"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
			for index, output := range testCase.outputs {
				description := result.Diagnostics[index].Message.Description
				if !strings.Contains(description, `as "`+output+`".`) {
					test.Errorf("finding %d should name %q: %s", index, output, description)
				}
			}
			if testCase.inputs != nil {
				named := `"` + strings.Join(testCase.inputs, `", "`) + `" say the same thing`
				if description := result.Diagnostics[0].Message.Description; !strings.Contains(description, named) {
					test.Errorf("the finding should name the classes as written, %v: %s", testCase.inputs, description)
				}
			}
		})
	}
}

// expectNoCanonicalFinding runs each class list on a theme and holds the rule silent on it.
func expectNoCanonicalFinding(test *testing.T, stylesheets map[string]string, sources []string) {
	test.Helper()
	for _, classes := range sources {
		test.Run(classes, func(test *testing.T) {
			test.Parallel()
			source := `const element = <div className="` + classes + `" />;`
			result := runCanonicalFixtureWithStylesheets(test, "Component.tsx", source, stylesheets, nil)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// staticSpacingCollapses are pairs whose classes are statics, `w-px` and `ml-auto` among them, that
// Tailwind collapses all the same: its collapse reads a static by its first functional reading with a
// value and keeps the shorthand when it signs as the pair does. The rule read only a class's first
// reading, found a static, and stayed silent.
var staticSpacingCollapses = []canonicalCollapseCase{
	{source: "w-px h-px", outputs: []string{"size-px"}},
	{source: "ml-px mr-px", outputs: []string{"mx-px"}},
	{source: "pt-px pb-px", outputs: []string{"py-px"}},
	{source: "px-px py-px", outputs: []string{"p-px"}},
	{source: "gap-x-px gap-y-px", outputs: []string{"gap-px"}},
	{source: "inset-x-px inset-y-px", outputs: []string{"inset-px"}},
	{source: "-ml-px -mr-px", outputs: []string{"-mx-px"}},
	{source: "w-full h-full", outputs: []string{"size-full"}},
	{source: "w-auto h-auto", outputs: []string{"size-auto"}},
	{source: "ml-auto mr-auto", outputs: []string{"mx-auto"}},
	{source: "top-auto bottom-auto", outputs: []string{"inset-y-auto"}},
	{source: "translate-x-full translate-y-full", outputs: []string{"translate-full"}},
	{source: "sm:w-px sm:h-px", outputs: []string{"sm:size-px"}},
}

// staticSpacingSilences are the near misses: `w-screen` and `h-screen` share the value name and not the
// value, 100vw against 100vh, so there is no `size-screen` to merge into, and the rest differ in value or
// variant.
var staticSpacingSilences = []string{
	"w-screen h-screen",
	"w-px h-full",
	"w-px sm:h-px",
	"ml-auto mr-px",
}

func TestCanonicalCollapseReadsStaticSpacingOnThePlantedTheme(test *testing.T) {
	test.Parallel()
	stylesheets := plantedCanonicalTheme(test)
	expectCanonicalCollapses(test, stylesheets, staticSpacingCollapses)
	expectNoCanonicalFinding(test, stylesheets, staticSpacingSilences)
}

func TestCanonicalCollapseReadsStaticSpacingOnThePublicTheme(test *testing.T) {
	test.Parallel()
	stylesheets := publicCanonicalTheme(test)
	expectCanonicalCollapses(test, stylesheets, staticSpacingCollapses)
	expectNoCanonicalFinding(test, stylesheets, staticSpacingSilences)
}

// TestCanonicalCollapseIsSpelledAsTailwindSpellsIt is the collapse's spelling. Upstream keeps the first
// listed class that signs as the pair does, in getClassList order, so a named spacing key equal to a
// multiple collapses to the multiple: `w-rail h-rail` is `size-14`, not the `size-rail` the family's root
// swap prints. `w-rail` alone stays as written, because two listed classes, `w-14` and `w-rail`, sign
// alike and the single-class pass bails on two; so does `w-[3.5rem]`, and collapsed it is `size-14` too.
func TestCanonicalCollapseIsSpelledAsTailwindSpellsIt(test *testing.T) {
	test.Parallel()
	stylesheets := plantedCanonicalTheme(test)
	expectCanonicalCollapses(test, stylesheets, []canonicalCollapseCase{
		{source: "w-rail h-rail", outputs: []string{"size-14"}},
		{source: "px-rail py-rail", outputs: []string{"p-14"}},
		{source: "w-gutter h-gutter", outputs: []string{"size-5"}},
		{source: "ml-rail mr-rail", outputs: []string{"mx-14"}},
		{source: "gap-x-gutter gap-y-gutter", outputs: []string{"gap-5"}},
		{source: "top-rail bottom-rail", outputs: []string{"inset-y-14"}},
		{source: "-ml-rail -mr-rail", outputs: []string{"-mx-14"}},
		{source: "w-[3.5rem] h-[3.5rem]", outputs: []string{"size-14"}},
		{source: "sm:w-rail sm:h-rail", outputs: []string{"sm:size-14"}},
		{source: "w-rail! h-rail!", outputs: []string{"size-14!"}},
		// The chain spells every step: `my-14`, then `mx-14`, then `m-14`.
		{source: "mt-rail mb-rail ml-rail mr-rail", outputs: []string{"my-14", "mx-14", "m-14"}},
		// A value no listed class signs as keeps the root swap's spelling, as upstream's does.
		{source: "w-[3px] h-[3px]", outputs: []string{"size-[3px]"}},
	})
	expectNoCanonicalFinding(test, stylesheets, []string{"w-rail", "w-rail h-gutter"})

	// The public theme has no spacing key, so the arbitrary value is the case that reaches the listed class.
	expectCanonicalCollapses(test, publicCanonicalTheme(test), []canonicalCollapseCase{
		{source: "w-[3.5rem] h-[3.5rem]", outputs: []string{"size-14"}},
	})
}

// TestCanonicalCornerCollapseIsSpelledAsTailwindSpellsIt is the same spelling over the radius scale. The
// planted theme's `--radius-chip` is 0.375rem, `--radius-md`'s value, so `rounded-t-chip` and
// `rounded-t-md` sign alike and upstream takes `rounded-t-chip`, which sorts first. The rule spelled it
// `rounded-t-md`: `rounded-t-full` and `rounded-t-none` signed as unknown, which left every radius pool
// uncertain, and an uncertain pool keeps the root swap. The public theme has no chip, so the pair is
// `rounded-t-md` there.
func TestCanonicalCornerCollapseIsSpelledAsTailwindSpellsIt(test *testing.T) {
	test.Parallel()
	expectCanonicalCollapses(test, plantedCanonicalTheme(test), []canonicalCollapseCase{
		{source: "rounded-tl-md rounded-tr-md", outputs: []string{"rounded-t-chip"}},
		{source: "rounded-bl-md rounded-br-md", outputs: []string{"rounded-b-chip"}},
		{source: "rounded-ss-md rounded-es-md", outputs: []string{"rounded-s-chip"}},
		{source: "rounded-tl-lg rounded-tr-lg", outputs: []string{"rounded-t-lg"}},
	})
	expectCanonicalCollapses(test, publicCanonicalTheme(test), []canonicalCollapseCase{
		{source: "rounded-tl-md rounded-tr-md", outputs: []string{"rounded-t-md"}},
		{source: "rounded-bl-md rounded-br-md", outputs: []string{"rounded-b-md"}},
	})
}

// TestCanonicalAbsorptionIsReportedOnlyWhereTheSurvivorIsRespelled is a pair one class of which already
// sets everything the other does at the same value: Tailwind keeps the one and drops the other, `px-4
// pl-4` into `px-4`, on every theme (#w6pn9wv). Upstream reports a collapse only when its result holds a
// class the list does not, so on the public theme every such pair is silent. On the planted theme
// `--radius-chip` is `--radius-md`'s 0.375rem and `--spacing-rail` is `14`'s 3.5rem, each signing alike
// with a class that sorts first, so there the survivor is respelled and the pair is a finding: `rounded-b-md
// rounded-bl-md` is `rounded-b-chip` and `px-rail pl-rail` is `px-14`. A pair whose survivor is already
// spelled that way, `rounded-b-chip rounded-bl-chip` or `px-14 pl-rail`, is silent there too. The table
// held only collapses into a third root, so the rule saw none of these.
func TestCanonicalAbsorptionIsReportedOnlyWhereTheSurvivorIsRespelled(test *testing.T) {
	test.Parallel()
	planted := plantedCanonicalTheme(test)
	expectCanonicalCollapses(test, planted, []canonicalCollapseCase{
		{source: "rounded-b-md rounded-bl-md", outputs: []string{"rounded-b-chip"}},
		{source: "rounded-bl-md rounded-b-md", outputs: []string{"rounded-b-chip"}},
		{source: "rounded-t-md rounded-tl-chip", outputs: []string{"rounded-t-chip"}},
		{source: "rounded-tl-chip rounded-t-md", outputs: []string{"rounded-t-chip"}},
		{source: "rounded-e-md rounded-se-md", outputs: []string{"rounded-e-chip"}},
		{source: "px-rail pl-rail", outputs: []string{"px-14"}},
		{source: "pl-rail px-rail", outputs: []string{"px-14"}},
		{source: "size-rail w-rail", outputs: []string{"size-14"}},
		{source: "w-rail size-rail", outputs: []string{"size-14"}},
		{source: "inset-x-rail left-rail", outputs: []string{"inset-x-14"}},
		{source: "gap-gutter gap-x-gutter", outputs: []string{"gap-5"}},
	})
	absorbedEverywhere := []string{
		"rounded-b-lg rounded-bl-lg",
		"rounded-t-lg rounded-tl-lg",
		"px-4 pl-4",
		"pl-4 px-4",
		"size-4 w-4",
		"inset-x-4 left-4",
	}
	expectNoCanonicalFinding(test, planted, append([]string{
		"rounded-b-chip rounded-bl-chip",
		"rounded-bl-chip rounded-b-chip",
		"rounded-b-chip rounded-bl-md",
		"px-14 pl-rail",
		"size-14 w-rail",
	}, absorbedEverywhere...))
	expectNoCanonicalFinding(test, publicCanonicalTheme(test), append([]string{
		"rounded-b-md rounded-bl-md",
		"rounded-bl-md rounded-b-md",
		"rounded-e-md rounded-se-md",
	}, absorbedEverywhere...))
}

// TestCanonicalCollapseOfClassesThatRewriteAlone is pairs whose classes Tailwind also rewrites on their
// own. Upstream rewrites each before it collapses any, so `w-[1rem] h-[1rem]` collapses as `w-4 h-4`, to
// `size-4` and not `size-[1rem]`, and `-ml-0 -mr-0` as `ml-0 mr-0`, to `mx-0`. The rule reaches the same
// class from the pair as written: `size-[1rem]` signs as the listed `size-4`, and `-mx-0` is dropped from
// the list where it signs as `mx-0`, as upstream drops it. The finding names the classes the author wrote,
// and no single is reported beside it.
func TestCanonicalCollapseOfClassesThatRewriteAlone(test *testing.T) {
	test.Parallel()
	cases := []canonicalCollapseCase{
		{source: "w-[1rem] h-[1rem]", outputs: []string{"size-4"}, inputs: []string{"w-[1rem]", "h-[1rem]"}},
		{source: "-ml-0 -mr-0", outputs: []string{"mx-0"}, inputs: []string{"-ml-0", "-mr-0"}},
		{source: "px-[1rem] py-4", outputs: []string{"p-4"}, inputs: []string{"px-[1rem]", "py-4"}},
	}
	expectCanonicalCollapses(test, plantedCanonicalTheme(test), cases)
	expectCanonicalCollapses(test, publicCanonicalTheme(test), cases)
}

// TestCanonicalCollapseComparesValuesBySignature is how upstream decides two classes share a value: by
// what they compile to, not by how the value is spelled. `w-rail h-14` set width and height to the same
// 3.5rem on the planted theme, so they collapse to `size-14`, while `px-4 py-2` sign as no `p-*` class and
// stay, as do `w-rail h-gutter`, 3.5rem against 1.25rem.
func TestCanonicalCollapseComparesValuesBySignature(test *testing.T) {
	test.Parallel()
	stylesheets := plantedCanonicalTheme(test)
	expectCanonicalCollapses(test, stylesheets, []canonicalCollapseCase{
		{source: "w-rail h-14", outputs: []string{"size-14"}},
		{source: "w-gutter h-5", outputs: []string{"size-5"}},
		{source: "pl-rail pr-14", outputs: []string{"px-14"}},
		{source: "w-rail h-[3.5rem]", outputs: []string{"size-14"}, inputs: []string{"w-rail", "h-[3.5rem]"}},
		{source: "mt-px mb-[1px]", outputs: []string{"my-px"}},
	})
	expectNoCanonicalFinding(test, stylesheets, []string{"w-rail h-gutter", "px-4 py-2", "w-rail sm:h-14"})

	expectCanonicalCollapses(test, publicCanonicalTheme(test), []canonicalCollapseCase{
		{source: "w-px h-[1px]", outputs: []string{"size-px"}},
		{source: "w-full h-[100%]", outputs: []string{"size-full"}},
		{source: "px-4 py-[1rem]", outputs: []string{"p-4"}},
	})
}

// expectCanonicalSingle runs each class list on a theme and holds the rule to one finding, upstream's
// single for className, and nothing else.
func expectCanonicalSingle(
	test *testing.T,
	stylesheets map[string]string,
	sources []string,
	className string,
	canonical string,
) {
	test.Helper()
	for _, classes := range sources {
		test.Run(classes, func(test *testing.T) {
			test.Parallel()
			source := `const element = <div className="` + classes + `" />;`
			result := runCanonicalFixtureWithStylesheets(test, "Component.tsx", source, stylesheets, nil)
			rule_testing.ExpectFindings(test, result, "canonicalSingle")
			want := `The class: "` + className + `" can be simplified to "` + canonical + `".`
			if len(result.Diagnostics) == 1 && result.Diagnostics[0].Message.Description != want {
				test.Errorf("the single should read %q: %s", want, result.Diagnostics[0].Message.Description)
			}
		})
	}
}

// TestCanonicalCollapseIsReportedOnlyWhenItsClassSurvives is upstream's test carried through a chain:
// better-tailwindcss reports a collapse when Tailwind's result for the whole list holds a class the list
// does not, and a class that drops out of the list without such a finding is not reported at all
// (#w6pn9wv). `p-4 pt-4 pb-4` merges `pt-4 pb-4` into `py-4`, which `p-4` absorbs, so the list ends as
// the `p-4` it began with and is silent, where the rule once reported `py-4`. `px-4 pl-[1rem]` is `px-4`
// and says nothing of `pl-[1rem]`, which alone is `pl-4`. Families into a third root are tried first, so
// `px-rail pl-rail py-rail` is the one collapse `p-14`, which then absorbs `pl-rail`.
func TestCanonicalCollapseIsReportedOnlyWhenItsClassSurvives(test *testing.T) {
	test.Parallel()
	planted, public := plantedCanonicalTheme(test), publicCanonicalTheme(test)
	silentEverywhere := []string{
		"p-4 pt-4 pb-4",
		"pt-4 pb-4 p-4",
		"m-4 mt-4 mb-4 ml-4 mr-4",
		"px-4 pl-[1rem]",
		"pl-[1rem] px-4",
	}
	expectNoCanonicalFinding(test, planted, silentEverywhere)
	expectNoCanonicalFinding(test, public, append([]string{
		"rounded-b-md rounded-bl-[0.375rem]",
		"rounded-bl-[0.375rem] rounded-b-md",
	}, silentEverywhere...))
	expectCanonicalCollapses(test, planted, []canonicalCollapseCase{
		{source: "px-rail pl-rail py-rail", outputs: []string{"p-14"}, inputs: []string{"px-rail", "py-rail"}},
		{source: "py-rail pl-rail px-rail", outputs: []string{"p-14"}, inputs: []string{"py-rail", "px-rail"}},
		{source: "rounded-b-md rounded-bl-[0.375rem]", outputs: []string{"rounded-b-chip"}},
		{source: "rounded-bl-[0.375rem] rounded-b-md", outputs: []string{"rounded-b-chip"}},
	})
}

// TestCanonicalAbsorptionLeavesTheSurvivorToItsSingle is an absorption whose survivor is rewritten on its
// own into the class the pair becomes. Upstream's attribution then names the survivor alone, in its
// single, and the dropped class in nothing: on the public theme `rounded-b-[0.375rem]
// rounded-bl-[0.375rem]` is the single `rounded-b-[0.375rem]` to `rounded-b-md`, and `rounded-bl-[0.375rem]`,
// which alone is `rounded-bl-md`, is not reported. On the planted theme `rounded-b-[0.375rem]` stays as
// written, since `rounded-b-chip` and `rounded-b-md` both sign as it, so there the pair is the collapse.
func TestCanonicalAbsorptionLeavesTheSurvivorToItsSingle(test *testing.T) {
	test.Parallel()
	public := publicCanonicalTheme(test)
	expectCanonicalSingle(test, public, []string{
		"rounded-b-[0.375rem] rounded-bl-[0.375rem]",
		"rounded-bl-[0.375rem] rounded-b-[0.375rem]",
	}, "rounded-b-[0.375rem]", "rounded-b-md")
	expectCanonicalSingle(test, public, []string{
		"px-[3.5rem] pl-[3.5rem]",
		"pl-[3.5rem] px-[3.5rem]",
	}, "px-[3.5rem]", "px-14")
	expectCanonicalCollapses(test, plantedCanonicalTheme(test), []canonicalCollapseCase{
		{source: "rounded-b-[0.375rem] rounded-bl-[0.375rem]", outputs: []string{"rounded-b-chip"}},
		{source: "rounded-bl-[0.375rem] rounded-b-[0.375rem]", outputs: []string{"rounded-b-chip"}},
		{source: "px-[3.5rem] pl-[3.5rem]", outputs: []string{"px-14"}},
		{source: "pl-[3.5rem] px-[3.5rem]", outputs: []string{"px-14"}},
	})
}

// TestCanonicalCollapseAsksOnlyAboutClassesTheThemeKnows is upstream leaving a class it cannot compile out
// of what it canonicalizes. The public theme has no `chip` radius and no `rail` spacing, so
// `rounded-tl-chip rounded-tr-chip` and `w-rail h-rail` are no collapse there, where the rule reported
// `rounded-t-chip` and `size-rail` for classes that do not exist. On the planted theme both are collapses.
func TestCanonicalCollapseAsksOnlyAboutClassesTheThemeKnows(test *testing.T) {
	test.Parallel()
	unknownOnPublic := []canonicalCollapseCase{
		{source: "rounded-tl-chip rounded-tr-chip", outputs: []string{"rounded-t-chip"}},
		{source: "w-rail h-rail", outputs: []string{"size-14"}},
	}
	expectCanonicalCollapses(test, plantedCanonicalTheme(test), unknownOnPublic)
	sources := make([]string, 0, len(unknownOnPublic))
	for _, testCase := range unknownOnPublic {
		sources = append(sources, testCase.source)
	}
	expectNoCanonicalFinding(test, publicCanonicalTheme(test), sources)
}

// TestCanonicalFourCornersAreTwoCollapses is the one list where the rule deliberately says what upstream
// does not. Tailwind canonicalizes the four corners to `rounded-t-md rounded-b-md`, and better-tailwindcss
// attributes by leaving one class out at a time: without `rounded-bl-md` the other three become
// `rounded-r-md rounded-tl-md`, so `rounded-b-md` disappears and every corner is counted necessary to it.
// Its map then names all four as collapsing into `rounded-b-md`, and its fix would delete the top radius.
// The rule reports what is true, the top pair as `rounded-t-*` and the bottom pair as `rounded-b-*`.
func TestCanonicalFourCornersAreTwoCollapses(test *testing.T) {
	test.Parallel()
	expectCanonicalCollapses(test, plantedCanonicalTheme(test), []canonicalCollapseCase{
		{
			source:  "rounded-tl-md rounded-tr-md rounded-bl-md rounded-br-md",
			outputs: []string{"rounded-t-chip", "rounded-b-chip"},
		},
	})
	expectCanonicalCollapses(test, publicCanonicalTheme(test), []canonicalCollapseCase{
		{
			source:  "rounded-tl-md rounded-tr-md rounded-bl-md rounded-br-md",
			outputs: []string{"rounded-t-md", "rounded-b-md"},
		},
		{
			source:  "rounded-tl-lg rounded-tr-lg rounded-bl-lg rounded-br-lg",
			outputs: []string{"rounded-t-lg", "rounded-b-lg"},
		},
	})
}

// TestCanonicalAbsorptionsReportAtTheFirstClassTheyNeed is where a finding sits once absorptions and the
// survival test decide what is reported (#w6pn9wv, #8a6fjw4): on the first written class the finding
// needs, where upstream 4.11.0 puts its first finding for the group. Upstream counts a class its result
// never needed as no part of the group, so `pl-rail px-rail py-rail`'s one `p-14` sits on `px-rail` and
// not on the `pl-rail` before it. A respelled absorption sits on whichever of its two classes comes
// first, and an absorption left to its survivor's single sits on the survivor. Each was asked of upstream
// through better-tailwindcss's attribution over Tailwind 4.3.3 on the theme it runs on.
func TestCanonicalAbsorptionsReportAtTheFirstClassTheyNeed(test *testing.T) {
	test.Parallel()
	for _, theme := range []struct {
		name        string
		stylesheets map[string]string
		cases       []classFindingCase
	}{
		{
			name:        "planted",
			stylesheets: plantedCanonicalTheme(test),
			cases: []classFindingCase{
				{
					name:    "an absorbed class written first",
					source:  "pl-rail px-rail py-rail",
					covered: []string{"px-rail"},
				},
				{
					name:    "an absorbed class written between",
					source:  "px-rail pl-rail py-rail",
					covered: []string{"px-rail"},
				},
				{
					name:    "a respelled corner first",
					source:  "rounded-bl-md rounded-b-md",
					covered: []string{"rounded-bl-md"},
				},
				{
					name:    "a respelled side first",
					source:  "px-2 rounded-b-md rounded-bl-md",
					covered: []string{"rounded-b-md"},
				},
				{
					name:    "a respelled side apart from its corner",
					source:  "rounded-t-md px-2 rounded-tl-chip",
					covered: []string{"rounded-t-md"},
				},
				{
					name:    "two arbitrary values, side first",
					source:  "px-[3.5rem] pl-[3.5rem]",
					covered: []string{"px-[3.5rem]"},
				},
				{
					name:    "two arbitrary values, side last",
					source:  "pl-[3.5rem] px-[3.5rem]",
					covered: []string{"pl-[3.5rem]"},
				},
			},
		},
		{
			name:        "public",
			stylesheets: publicCanonicalTheme(test),
			cases: []classFindingCase{
				{
					name:    "a corner pair after another class",
					source:  "w-2 rounded-tl-md rounded-tr-md",
					covered: []string{"rounded-tl-md"},
				},
				// The survivor's own single, at its own class.
				{
					name:    "a survivor's single, written last",
					source:  "pl-[3.5rem] px-[3.5rem]",
					covered: []string{"px-[3.5rem]"},
				},
			},
		},
	} {
		for _, testCase := range theme.cases {
			test.Run(theme.name+"/"+testCase.name, func(test *testing.T) {
				test.Parallel()
				source := `const element = <div className="` + testCase.source + `" />;`
				result := runCanonicalFixtureWithStylesheets(test, "Component.tsx", source, theme.stylesheets, nil)
				expectFindingsCover(test, result, testCase.covered)
			})
		}
	}
}
