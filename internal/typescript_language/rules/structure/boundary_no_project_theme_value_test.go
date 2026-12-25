package structure

import (
	"crypto/sha256"
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const (
	themeFilePath   = "/repository/libraries/structure/source/components/buttons/ButtonTheme.ts"
	libraryFilePath = "/repository/libraries/structure/source/components/buttons/UseButton.tsx"
	projectFilePath = "/repository/app/things/UseButton.tsx"
)

// buttonThemeSource is the theme every fixture below resolves against. Two suffixes, so a rule
// keyed to one of them cannot pass the whole pair.
const buttonThemeSource = "export interface ButtonVariantsInterface {\n" +
	"    Ghost: string;\n" +
	"    Outline: string;\n" +
	"}\n\n" +
	"export interface ButtonSizesInterface {\n" +
	"    Small: string;\n" +
	"    Base: string;\n" +
	"}\n"

// buttonLibrary is files with the button beside its theme, and the two components that take the button's names: the one
// imports the button's theme and the other the button.
func buttonLibrary(files map[string]string) map[string]string {
	const buttons = "/repository/libraries/structure/source/components/buttons/"
	library := map[string]string{
		themeFilePath: buttonThemeSource,
		buttons + "Button.tsx": "import type { ButtonVariantsInterface } from './ButtonTheme';\n" +
			"export declare function Button(properties: { variant?: keyof ButtonVariantsInterface }): unknown;\n",
		buttons + "AnimatedButton.tsx": "import type { ButtonVariantsInterface } from './ButtonTheme';\n" +
			"export declare function AnimatedButton(properties: { variant?: keyof ButtonVariantsInterface }): unknown;\n",
		buttons + "TipButton.tsx": "import { Button } from './Button';\n" +
			"export function TipButton(properties: { variant?: 'Ghost' }) {\n    return <Button {...properties} />;\n}\n",
	}
	maps.Copy(library, files)
	return library
}

// componentImporting is the text of a file that declares a component called name and imports the theme at specifier.
func componentImporting(name string, specifier string) string {
	return "import type * as Theme from '" + specifier + "';\nexport declare function " + name +
		"(properties: { variant?: string; size?: string }): unknown;\n"
}

// importButtons brings buttonLibrary's components into the file at libraryFilePath.
const importButtons = "import { Button } from './Button';\nimport { AnimatedButton } from './AnimatedButton';\n" +
	"import { TipButton } from './TipButton';\n"

func TestBoundaryNoProjectThemeValueFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		// A self-closing element, which is the dominant form in this codebase and the one a port
		// checking only JsxOpeningElement would silently skip.
		{"a self-closing element", "export const a = <Button variant=\"Emphasized\" />;\n"},
		// An element with children, which is the other kind carrying attributes.
		{"an element with children", "export const a = <Button variant=\"Emphasized\">go</Button>;\n"},
		// The second suffix, so the mapping is exercised beyond `variant`.
		{"a size value", "export const a = <Button size=\"Huge\" />;\n"},
		// Aliases render another component's theme and take that component's values.
		{"an aliased component", "export const a = <AnimatedButton variant=\"Emphasized\" />;\n"},
		{"a second alias to the same theme", "export const a = <TipButton variant=\"Emphasized\" />;\n"},
		// Casing matters: the values are interface keys, compared exactly.
		{"a value differing only in case", "export const a = <Button variant=\"ghost\" />;\n"},
		{"an empty value", "export const a = <Button variant=\"\" />;\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(
				test,
				rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue, buttonLibrary(map[string]string{
					libraryFilePath: importButtons + testCase.sourceText,
				}), libraryFilePath),
				"forbiddenThemeValue",
			)
		})
	}
}

// Every row stands beside a value the rule does report, so a fixture whose button leads nowhere shows.
func TestBoundaryNoProjectThemeValueStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		// Values the theme defines. These are the population the rule runs over and must not touch:
		// hundreds of attributes on the real tree resolve to a theme and every one of them is
		// allowed.
		{"a defined variant", "export const a = <Button variant=\"Ghost\" />;\n"},
		{"the other defined variant", "export const a = <Button variant=\"Outline\" />;\n"},
		{"a defined size", "export const a = <Button size=\"Small\" />;\n"},
		{"a defined value on an alias", "export const a = <AnimatedButton variant=\"Ghost\" />;\n"},
		// A defined value spelled with a character reference. ESLint's parser decodes a JSX attribute
		// string, and the twin reads that decoded value, so this is Ghost to both (#5f61r5b).
		{
			"a defined value spelled with a character reference",
			"export const a = <Button variant=\"Gh&#111;st\" />;\n",
		},
		// A component with no theme. Nothing defines its values, so the rule has no standing.
		{"a component with no theme", "export const a = <Unthemed variant=\"Emphasized\" />;\n"},
		// A property that is not a theme property, carrying a value no theme defines.
		{"a non-theme property", "export const a = <Button title=\"Emphasized\" />;\n"},
		{
			"a property merely containing a theme word",
			"export const a = <Button variantName=\"Emphasized\" />;\n",
		},
		// An expression rather than a literal. The value cannot be read without evaluating it, and
		// guessing is how a boundary rule starts reporting on correct code.
		{"an expression value", "export const a = <Button variant={chosen} />;\n"},
		{"a template value", "export const a = <Button variant={`Gh${x}`} />;\n"},
		{"a shorthand attribute with no value", "export const a = <Button variant />;\n"},
		// A qualified name on something that is no module.
		{
			"a qualified element name",
			"declare const Foo: { Button: typeof Button };\nexport const a = <Foo.Button variant=\"Emphasized\" />;\n",
		},
		// A lowercase intrinsic element, which is a DOM tag rather than a component.
		{"an intrinsic element", "export const a = <button variant=\"Emphasized\" />;\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			expectThemeJudgment(test, buttonLibrary(map[string]string{
				libraryFilePath: importButtons + testCase.sourceText +
					"export const wrong = <Button size=\"Neighbour\" />;\n",
			}), libraryFilePath, []string{"Neighbour"}, []string{})
		})
	}
}

// The boundary itself. The same undefined value outside the library is a project extending the library, which is the
// system working, and inside it a finding.
func TestBoundaryNoProjectThemeValueLeavesTheProjectAlone(test *testing.T) {
	test.Parallel()
	source := "export const a = <Button variant=\"Emphasized\" />;\n"
	files := buttonLibrary(map[string]string{
		libraryFilePath: importButtons + source,
		projectFilePath: "import { Button } from " +
			"'../../libraries/structure/source/components/buttons/Button';\n" + source,
	})
	expectThemeJudgment(test, files, libraryFilePath, []string{"Emphasized"}, []string{})
	expectThemeJudgment(test, files, projectFilePath, []string{}, []string{})
}

// TestBoundaryNoProjectThemeValueReadsTheProgramRatherThanTheFilesystem is the guard for the one
// place this rule diverges from the original.
//
// The original discovers theme files by walking the filesystem from `process.cwd()`. This reads
// them out of the program. The difference is invisible to every fixture above, because those pass
// whether the cache came from disk or from the graph, so it needs its own test: a theme that exists
// only as an in-memory program file, on a path nothing has ever written to disk.
//
// If the rule were still walking the filesystem, no theme would be found, the cache would be empty,
// and every one of these would report nothing.
func TestBoundaryNoProjectThemeValueReadsTheProgramRatherThanTheFilesystem(test *testing.T) {
	test.Parallel()

	const inMemoryThemePath = "/repository/libraries/structure/source/components/cards/CardTheme.ts"
	const inMemoryTheme = "export interface CardVariantsInterface {\n    Flat: string;\n}\n"
	const cardPath = "/repository/libraries/structure/source/components/cards/Card.tsx"
	const importCard = "import { Card } from '../cards/Card';\n"
	const calendarPath = "/repository/libraries/structure/source/components/calendars/Calendar.tsx"
	const importCalendar = "import { Calendar } from '../calendars/Calendar';\n"
	// besideAButton is a button's undefined value, which reports beside a Card that has no theme to be held to.
	const besideAButton = importButtons + importCard + "export const wrong = <Button variant=\"Neighbour\" />;\n"

	test.Run("a value the in-memory theme defines", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue, map[string]string{
			inMemoryThemePath: inMemoryTheme,
			cardPath:          componentImporting("Card", "./CardTheme"),
			libraryFilePath:   importCard + "export const a = <Card variant=\"Flat\" />;\n",
		}, libraryFilePath))
	})

	test.Run("a value it does not define", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectFindings(
			test,
			rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue, map[string]string{
				inMemoryThemePath: inMemoryTheme,
				cardPath:          componentImporting("Card", "./CardTheme"),
				libraryFilePath:   importCard + "export const a = <Card variant=\"Raised\" />;\n",
			}, libraryFilePath),
			"forbiddenThemeValue",
		)
	})

	// The exported-only check. A theme interface the file keeps to itself is not the library's
	// published surface, and the original only looks inside an ExportNamedDeclaration. Without this
	// fixture nothing pins that: every other theme in the suite is exported, so dropping the check
	// changes none of them. Here the only definition of Card's variants is unexported, so a rule
	// that read it would find "Raised" undefined and report, and a rule that correctly ignores it
	// finds no theme for Card at all and declines.
	test.Run("an unexported theme interface defines nothing", func(test *testing.T) {
		test.Parallel()
		expectThemeJudgment(test, buttonLibrary(map[string]string{
			inMemoryThemePath: "interface CardVariantsInterface {\n    Flat: string;\n}\nexport const unused = 1;\n",
			cardPath:          componentImporting("Card", "./CardTheme"),
			libraryFilePath:   besideAButton + "export const a = <Card variant=\"Raised\" />;\n",
		}), libraryFilePath, []string{"Neighbour"}, []string{})
	})

	// Two theme files sharing a component prefix, which a library can hold: two CalendarTheme.ts
	// files, the second declaring a suffix the first does not.
	//
	// Different suffixes accumulate. `themes[prefix]` is created once and each suffix is written
	// into it, which is what the original's `Object.assign(existing, suffixMap)` does. Verified by
	// executing the original's merge on both shapes rather than by reading it, because the reading
	// admits two interpretations and only one of them is what `Object.assign` performs.
	test.Run("two theme files sharing a prefix both contribute", func(test *testing.T) {
		test.Parallel()
		files := map[string]string{
			"/repository/libraries/structure/source/components/calendars/CalendarTheme.ts":     "export interface CalendarVariantsInterface {\n    A: string;\n}\n",
			"/repository/libraries/structure/source/components/time/calendar/CalendarTheme.ts": "export interface CalendarSizesInterface {\n    Base: string;\n}\n",
			calendarPath:    componentImporting("Calendar", "./CalendarTheme"),
			libraryFilePath: importCalendar + "export const a = <Calendar variant=\"A\" size=\"Base\" />;\n",
		}
		rule_testing.ExpectClean(
			test,
			rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue, files, libraryFilePath),
		)
	})

	// The same pair, asking about values neither file defines. Without this the case above passes
	// even if the whole Calendar entry were missing from the cache, because a rule that finds no
	// theme declines silently. This is the half that tells a merge apart from a loss.
	test.Run("both contributed suffixes are actually enforced", func(test *testing.T) {
		test.Parallel()
		for _, attribute := range []string{"variant=\"Nope\"", "size=\"Nope\""} {
			files := map[string]string{
				"/repository/libraries/structure/source/components/calendars/CalendarTheme.ts":     "export interface CalendarVariantsInterface {\n    A: string;\n}\n",
				"/repository/libraries/structure/source/components/time/calendar/CalendarTheme.ts": "export interface CalendarSizesInterface {\n    Base: string;\n}\n",
				calendarPath:    componentImporting("Calendar", "./CalendarTheme"),
				libraryFilePath: importCalendar + "export const a = <Calendar " + attribute + " />;\n",
			}
			rule_testing.ExpectFindings(
				test,
				rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue, files, libraryFilePath),
				"forbiddenThemeValue",
			)
		}
	})

	// The filename pattern, which is the one piece of the original's discovery that is reproduced
	// rather than replaced. A hook named useTheme.ts also ends in Theme.ts and is not a theme; the
	// leading capital is what separates them. On the real tree that file exists and carries no theme
	// interface, so this fixture is what keeps the distinction from being harmless-by-accident.
	test.Run("a lowercase theme-suffixed file is not a theme", func(test *testing.T) {
		test.Parallel()
		expectThemeJudgment(test, buttonLibrary(map[string]string{
			"/repository/libraries/structure/source/theme/hooks/useTheme.ts": inMemoryTheme,
			cardPath:        componentImporting("Card", "../../theme/hooks/useTheme"),
			libraryFilePath: besideAButton + "export const a = <Card variant=\"Raised\" />;\n",
		}), libraryFilePath, []string{"Neighbour"}, []string{})
	})
}

// The cache is keyed on the program pointer, and both directions have to be pinned.
//
// This is the fixture the existing corpus cannot supply. The rule finds zero on the real tree, so a
// cache returning a stale map, an empty map, or a map from a different program all look exactly like
// today's correct-but-slow behavior: silence. An empty theme map disables the rule entirely, which
// this file already names as the hazard, so a cache bug does not fail loudly, it stops linting.
//
// Two runs with different programs must not share an answer, and that is the miss. Two calls within
// one run must reach the same map, and that is the hit.
func TestBoundaryNoProjectThemeValueCachesPerProgram(test *testing.T) {
	test.Parallel()

	// A theme naming `Raised`, so `variant="Flat"` is a violation and `variant="Raised"` is not.
	firstProgram := map[string]string{
		"/repository/libraries/structure/source/components/CardTheme.ts": "export interface CardVariantsInterface {\n    Raised: string;\n}\n",
		"/repository/libraries/structure/source/components/Card.tsx":     componentImporting("Card", "./CardTheme"),
		libraryFilePath: "import { Card } from '../Card';\nexport const a = <Card variant=\"Flat\" />;\n",
	}

	// A different program whose theme names `Flat` instead. If the cache answered from the first
	// program, this file would report, because `Flat` is absent from that theme.
	secondProgram := map[string]string{
		"/repository/libraries/structure/source/components/CardTheme.ts": "export interface CardVariantsInterface {\n    Flat: string;\n}\n",
		"/repository/libraries/structure/source/components/Card.tsx":     componentImporting("Card", "./CardTheme"),
		libraryFilePath: "import { Card } from '../Card';\nexport const a = <Card variant=\"Flat\" />;\n",
	}

	test.Run("the first program reports against its own theme", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectFindings(test,
			rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue, firstProgram, libraryFilePath),
			"forbiddenThemeValue")
	})

	// The miss. A stale cache keyed on nothing would answer with the first program's theme and
	// report here, so this failing is what a key-less memo looks like.
	test.Run("a second program is not answered from the first", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test,
			rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue, secondProgram, libraryFilePath))
	})

	// The hit. Re-running the first program after the second must recompute rather than keep the
	// second's answer, which is the same bug in the other direction and is what a cache that
	// replaces without comparing the key would do.
	test.Run("returning to the first program reports again", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectFindings(test,
			rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue, firstProgram, libraryFilePath),
			"forbiddenThemeValue")
	})
}

// themeFingerprintOf is the rule's program fingerprint over a fixture, read through the Program the walk hands
// the rule, viewed under its own reads.
func themeFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := BoundaryNoProjectThemeValue
	probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fingerprint = BoundaryNoProjectThemeValue.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFiles(test, probe, files, libraryFilePath)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The fingerprint is the whole of what a file's verdict reads beyond the file (#kdee854), proven both ways:
// every change to the theme map moves it, a value's order included since the message lists them in order, and
// an edit that cannot change any verdict leaves it, so the findings cache replays across it. Each fixture sits in a
// folder of its own, so a tie named by its whole path would move it too.
func TestBoundaryNoProjectThemeValueFingerprintsExactlyTheThemeMap(test *testing.T) {
	test.Parallel()
	base := buttonLibrary(map[string]string{
		libraryFilePath: "export const a = <Button variant=\"Ghost\" />;\n",
		projectFilePath: "export const b = 1;\n",
	})
	const buttonFilePath = "/repository/libraries/structure/source/components/buttons/Button.tsx"
	const animatedFilePath = "/repository/libraries/structure/source/components/buttons/AnimatedButton.tsx"
	with := func(path string, text string) map[string]string {
		files := map[string]string{}
		for name, contents := range base {
			files[name] = contents
		}
		files[path] = text
		return files
	}
	original := themeFingerprintOf(test, base)

	moves := map[string]map[string]string{
		"a value added": with(
			themeFilePath,
			strings.Replace(buttonThemeSource, "Outline: string;", "Outline: string;\n    Emphasized: string;", 1),
		),
		"a value renamed": with(themeFilePath, strings.Replace(buttonThemeSource, "Ghost", "Spectral", 1)),
		"two values swapped": with(
			themeFilePath,
			strings.Replace(buttonThemeSource, "Ghost: string;\n    Outline: string;",
				"Outline: string;\n    Ghost: string;", 1),
		),
		"a theme file added": with("/repository/libraries/structure/source/components/cards/CardTheme.ts",
			"export interface CardVariantsInterface {\n    Flat: string;\n}\n"),
		"a component that stops importing its theme": with(buttonFilePath,
			"export declare function Button(properties: object): unknown;\n"),
		"a component that takes another name": with(buttonFilePath,
			strings.Replace(base[buttonFilePath], "function Button", "function Switch", 1)),
		"an alias that takes another alias's name": with(animatedFilePath,
			strings.Replace(base[animatedFilePath], "function AnimatedButton", "function TipButton", 1)),
		"a second component tied to the theme": with(
			"/repository/libraries/structure/source/components/porch/Button.tsx",
			componentImporting("Button", "../buttons/ButtonTheme")),
	}
	for name, files := range moves {
		if themeFingerprintOf(test, files) == original {
			test.Errorf("%s left the fingerprint unchanged, so a stale finding would replay", name)
		}
	}

	holds := map[string]map[string]string{
		"a library file edited": with(libraryFilePath, "export const a = <Button variant=\"Outline\" />;\n"),
		"a project file edited": with(projectFilePath, "export const b = 2;\n"),
		"a component edited and tied as before": with(buttonFilePath,
			"// A button.\n"+base[buttonFilePath]+"export const count = 1;\n"),
		"a comment in the theme file": with(themeFilePath, "// The button's looks.\n"+buttonThemeSource),
		"an unexported interface beside the theme": with(themeFilePath,
			buttonThemeSource+"\ninterface ButtonKindsInterface {\n    Secret: string;\n}\n"),
	}
	for name, files := range holds {
		if themeFingerprintOf(test, files) != original {
			test.Errorf("%s moved the fingerprint, so files whose verdicts cannot change were walked again", name)
		}
	}
}

// A theme file and the library's own files are read from the project root (#cqzwpnc). A project checked out under a
// folder named like the library judges a project file as a plain root does, which the library's rule never judges,
// and the library's own file inside the root still reports a value its theme does not define.
func TestBoundaryNoProjectThemeValueJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	source := "export const a = <Button variant=\"Emphasized\" />;\n"
	planted := []string{"work/libraries/structure/project"}
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, BoundaryNoProjectThemeValue, planted,
		buttonLibrary(map[string]string{libraryFilePath: importButtons + source}), libraryFilePath,
		rule.Given[rule.NoOptions]{}, true)
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, BoundaryNoProjectThemeValue, planted,
		buttonLibrary(map[string]string{projectFilePath: "import { Button } from " +
			"'../../libraries/structure/source/components/buttons/Button';\n" + source}), projectFilePath,
		rule.Given[rule.NoOptions]{}, false)
}

// The themes are found from the project root too (#cqzwpnc). Under a root planted in the library's source folder, a
// project's own `CardTheme.ts` is no theme of the library's, so the library file's Card is judged against no theme and
// only its Button reports, as under a plain root.
func TestBoundaryNoProjectThemeValueFindsThemesFromTheRoot(test *testing.T) {
	test.Parallel()

	projectThemePath := "/repository/app/things/CardTheme.ts"
	cardThemeSource := "export interface CardVariantsInterface {\n    Plain: string;\n}\n"
	source := importButtons + "import { Card } from '../cards/Card';\n" +
		"export const a = <Button variant=\"Emphasized\" />;\nexport const b = <Card variant=\"Fancy\" />;\n"
	card := "/repository/libraries/structure/source/components/cards/Card.tsx"
	rule_testing.ExpectTheSameWhereverTheTypedProjectSits(test, BoundaryNoProjectThemeValue,
		[]string{"work/libraries/structure/source/project"},
		buttonLibrary(map[string]string{
			projectThemePath: cardThemeSource,
			card:             componentImporting("Card", "../../../../../app/things/CardTheme"),
			libraryFilePath:  source,
		}),
		libraryFilePath, rule.Given[rule.NoOptions]{}, true)
}
