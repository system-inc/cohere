package structure

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const (
	lampThemePath      = "/repository/libraries/structure/source/components/lamps/LampTheme.ts"
	otherLampThemePath = "/repository/libraries/structure/source/components/porch/LampTheme.ts"
	lampComponentPath  = "/repository/libraries/structure/source/components/lamps/Lamp.tsx"
	lampLibraryPath    = "/repository/libraries/structure/source/components/lamps/UseLamp.tsx"
	lampProjectPath    = "/repository/app/UseLamp.tsx"

	// shelfTheme gives one readable set of another component, so a program holding it is never one with no names.
	shelfThemePath = "/repository/libraries/structure/source/components/shelves/ShelfTheme.ts"
	shelfTheme     = "export const ShelfSizes = ['Narrow', 'Wide'] as const;\n"

	// importLamps brings withLamps' two components into the file at lampLibraryPath.
	importLamps = "import { Lamp } from './Lamp';\nimport { Shelf } from '../shelves/Shelf';\n"

	// useLamp holds one value the lamp's themes below give and one they don't.
	useLamp = importLamps + "export const right = <Lamp variant=\"Amber\" />;\n" +
		"export const wrong = <Lamp variant=\"Neon\" />;\n"

	// useLampInProject is the same from the file at lampProjectPath.
	useLampInProject = "import { Lamp } from '../libraries/structure/source/components/lamps/Lamp';\n" +
		"export const right = <Lamp variant=\"Amber\" />;\nexport const wrong = <Lamp variant=\"Neon\" />;\n"
)

// withLamps is files with the lamp and the shelf beside their themes, each importing its own.
func withLamps(files map[string]string) map[string]string {
	library := map[string]string{
		lampComponentPath: componentImporting("Lamp", "./LampTheme"),
		"/repository/libraries/structure/source/components/shelves/Shelf.tsx": componentImporting(
			"Shelf", "./ShelfTheme"),
	}
	maps.Copy(library, files)
	return library
}

// The reasons the rule skips a file for, as a run prints them.
const (
	noThemeNamesReason = "Structure's theme files give no names this rule can read"
	noThemeFileReason  = "no theme file found in the library"
	unreadThemeReason  = "a set of names here isn't a plain list, so its values go unjudged"
)

// themeSkips are the reasons result's file was skipped for, sorted, with the sets the rule names as not read.
func themeSkips(result rule_testing.Result) []string {
	reasons := []string{}
	for note := range result.Notes {
		if reason, isSkip := strings.CutPrefix(note, rule.SkippedNotePrefix); isSkip {
			reasons = append(reasons, reason)
		} else {
			reasons = append(reasons, note)
		}
	}
	slices.Sort(reasons)
	return reasons
}

// expectThemeJudgment runs the rule over judged in files, and holds it to the values reported and the reasons skipped.
func expectThemeJudgment(test *testing.T, files map[string]string, judged string, reported []string, skips []string) {
	test.Helper()
	result := rule_testing.RunTypedFiles(test, BoundaryNoProjectThemeValue, files, judged)
	values := []string{}
	for _, finding := range result.Diagnostics {
		_, afterValue, _ := strings.Cut(finding.Message.Description, "=\"")
		value, _, _ := strings.Cut(afterValue, "\"")
		values = append(values, value)
	}
	if !slices.Equal(values, reported) {
		test.Errorf("reported %q, want %q", values, reported)
	}
	if said := themeSkips(result); !slices.Equal(said, skips) {
		test.Errorf("skipped for %q, want %q", said, skips)
	}
}

// Every way a theme file can write a set whole is read: the value it gives stays quiet and the one it doesn't reports.
func TestAThemeSetWrittenWholeIsJudged(test *testing.T) {
	test.Parallel()
	for name, theme := range map[string]string{
		"a list": "export const LampVariants = ['Amber', 'Dim'] as const;\n",
		"a list over lines with comments": "export const LampVariants = [\n    'Dim',\n    // Warm\n" +
			"    'Amber', // The default\n] as const;\n",
		"a list that satisfies a type":  "export const LampVariants = ['Amber'] as const satisfies readonly string[];\n",
		"a list in parentheses":         "export const LampVariants = (['Amber']) as const;\n",
		"an assertion written in front": "export const LampVariants = <const>['Amber'];\n",
		"a list with an annotation":     "export const LampVariants: readonly string[] = ['Amber'] as const;\n",
		"a template without holes":      "export const LampVariants = [`Amber`] as const;\n",
		"an escaped name":               "export const LampVariants = ['\\u0041mber'] as const;\n",
		"a second list in a statement":  "export const LampSizes = ['Tall'] as const, LampVariants = ['Amber'] as const;\n",
		"exported at the foot":          "const LampVariants = ['Amber'] as const;\nexport { LampVariants };\n",
		"exported under the set's name": "const variants = ['Amber'] as const;\nexport { variants as LampVariants };\n",
		"with its own type beside it": "export const LampVariants = ['Amber'] as const;\n" +
			"export type LampVariants = (typeof LampVariants)[number];\n",
		"with the older type's name beside it": "export const LampVariants = ['Amber'] as const;\n" +
			"export type LampVariantsInterface = Record<(typeof LampVariants)[number], string>;\n",
		"an interface": "export interface LampVariantsInterface {\n    Amber: 'Amber';\n    'Dim': 'Dim';\n}\n",
		"an interface exported in a clause": "interface LampVariantsInterface {\n    Amber: 'Amber';\n}\n" +
			"export type { LampVariantsInterface };\n",
		"an interface exported among values": "interface LampVariantsInterface {\n    Amber: 'Amber';\n}\n" +
			"const tokens = 1;\nexport { tokens, type LampVariantsInterface };\n",
		"an interface exported under the set's name": "interface Looks {\n    Amber: 'Amber';\n}\n" +
			"export type { Looks as LampVariantsInterface };\n",
		"a list exported as a type": "const LampVariants = ['Amber'] as const;\nexport type { LampVariants };\n",
		"a list beside its type, exported in a clause": "export const LampVariants = ['Amber'] as const;\n" +
			"type LampVariantsInterface = Record<(typeof LampVariants)[number], string>;\n" +
			"export { LampVariantsInterface };\n",
		"a list beside an empty interface": "export const LampVariants = ['Amber'] as const;\n" +
			"export interface LampVariantsInterface {}\n",
		"an empty interface before the list": "export interface LampVariantsInterface {}\n" +
			"export const LampVariants = ['Amber'] as const;\n",
		"a list beside an empty interface exported in a clause": "interface LampVariantsInterface {}\n" +
			"export const LampVariants = ['Amber'] as const;\nexport type { LampVariantsInterface };\n",
		"an interface written twice, once empty": "export interface LampVariantsInterface {}\n" +
			"export interface LampVariantsInterface {\n    Amber: 'Amber';\n}\n",
		"a list and an interface, a name in each": "export const LampVariants = ['Dim'] as const;\n" +
			"export interface LampVariantsInterface {\n    Amber: 'Amber';\n}\n",
		"an interface and a list, the other way round": "export interface LampVariantsInterface {\n" +
			"    Dim: 'Dim';\n}\n" +
			"export const LampVariants = ['Amber'] as const;\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := withLamps(map[string]string{lampThemePath: theme, lampLibraryPath: useLamp})
			expectThemeJudgment(test, files, lampLibraryPath, []string{"Neon"}, []string{})
			expectThemeJudgment(test, files, lampThemePath, []string{}, []string{})
		})
	}
}

// A set that can't be read whole is judged nowhere, since half of it would report the other half's values, and the
// theme file says which. Another component's set is judged all the same.
func TestAThemeSetReadByHalfIsLeftUnjudgedAndNamed(test *testing.T) {
	test.Parallel()
	for name, theme := range map[string]string{
		"a spread":                        "const base = ['Amber'] as const;\nexport const LampVariants = [...base, 'Dim'] as const;\n",
		"a computed entry":                "const amber = 'Amber';\nexport const LampVariants = ['Dim', amber] as const;\n",
		"a template with a hole":          "const end = 'ber';\nexport const LampVariants = ['Dim', `Am${end}`] as const;\n",
		"a hole in the list":              "export const LampVariants = ['Dim', , 'Amber'] as const;\n",
		"a call":                          "declare function names(): readonly string[];\nexport const LampVariants = names();\n",
		"no const assertion":              "export const LampVariants = ['Dim'];\n",
		"another assertion":               "export const LampVariants = ['Dim'] as string[];\n",
		"a let":                           "export let LampVariants = ['Dim'] as const;\n",
		"a let exported at the foot":      "let LampVariants = ['Dim'] as const;\nexport { LampVariants };\n",
		"an object":                       "export const LampVariants = { Dim: 'dim' } as const;\n",
		"an empty list":                   "export const LampVariants = [] as const;\n",
		"a list from another file":        "export { LampVariants } from './Names';\n",
		"a list brought in and handed on": "import { LampVariants } from './Names';\nexport { LampVariants };\n",
		"a type alone":                    "export type LampVariants = 'Dim';\n",
		"an enumeration":                  "export enum LampVariants {\n    Dim = 'Dim',\n}\n",
		"a list in an array":              "export const LampVariants = [['Dim']] as const;\n",
		"a type alone in a clause":        "type LampVariants = 'Dim';\nexport type { LampVariants };\n",
		"a type from another file":        "export type { LampVariants } from './Names';\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := withLamps(map[string]string{
				lampThemePath:   theme,
				shelfThemePath:  shelfTheme,
				lampLibraryPath: useLamp + "export const shelf = <Shelf size=\"Giant\" />;\n",
				"/repository/libraries/structure/source/components/lamps/Names.ts": "export const LampVariants = " +
					"['Dim'] as const;\n",
			})
			expectThemeJudgment(test, files, lampLibraryPath, []string{"Giant"}, []string{})
			expectThemeJudgment(test, files, lampThemePath, []string{},
				[]string{unreadThemeReason, "names not read: LampVariants"})
			expectThemeJudgment(test, files, shelfThemePath, []string{}, []string{})
		})
	}
}

// A list or an interface the theme file keeps to itself is no set the library offers, whether it's alone or beside one
// that is: it gives no name, spoils no set, and nothing is said of it. The first row is the neighbour, the same list
// exported.
func TestAThemeSetTheFileKeepsToItselfDecidesNothing(test *testing.T) {
	test.Parallel()
	useDim := importLamps + "export const right = <Lamp variant=\"Amber\" />;\n" +
		"export const wrong = <Lamp variant=\"Dim\" />;\n"
	for name, row := range map[string]struct {
		theme    string
		reported []string
	}{
		"the list exported":      {"export const LampVariants = ['Amber'] as const;\n", []string{"Dim"}},
		"a private list alone":   {"const LampVariants = ['Amber'] as const;\n", []string{}},
		"an unread private list": {"const LampVariants = Object.keys({ Amber: 1 });\n", []string{}},
		"a private list beside an exported interface": {
			"const LampVariants = ['Dim'] as const;\nexport interface LampVariantsInterface {\n    Amber: 'Amber';\n}\n",
			[]string{"Dim"},
		},
		"an unread private list beside an exported interface": {
			"const LampVariants = Object.keys({ Dim: 1 });\n" +
				"export interface LampVariantsInterface {\n    Amber: 'Amber';\n}\n",
			[]string{"Dim"},
		},
		"a private interface beside an exported list": {
			"interface LampVariantsInterface {\n    Dim: 'Dim';\n}\nexport const LampVariants = ['Amber'] as const;\n",
			[]string{"Dim"},
		},
		"an unread private interface beside an exported list": {
			"interface LampVariantsInterface {}\nexport const LampVariants = ['Amber'] as const;\n",
			[]string{"Dim"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := withLamps(map[string]string{
				lampThemePath: row.theme, shelfThemePath: shelfTheme, lampLibraryPath: useDim,
			})
			expectThemeJudgment(test, files, lampLibraryPath, row.reported, []string{})
			expectThemeJudgment(test, files, lampThemePath, []string{}, []string{})
		})
	}
}

// A value the library writes into a component's own property type, beside the list's type, is let through, in either
// shape, and one nobody wrote is reported beside it.
func TestAValueBesideTheListsTypeIsLetThrough(test *testing.T) {
	test.Parallel()
	for name, theme := range map[string]string{
		"a list": "export const LampVariants = ['Amber'] as const;\n" +
			"export type LampVariantType = (typeof LampVariants)[number];\n",
		"an interface": "export interface LampVariantsInterface {\n    Amber: 'Amber';\n}\n" +
			"export type LampVariantType = keyof LampVariantsInterface;\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectThemeJudgment(test, map[string]string{
				lampThemePath: theme,
				lampComponentPath: "import type { LampVariantType } from './LampTheme';\n" +
					"export declare function Lamp(properties: { variant?: LampVariantType | 'Custom' }): unknown;\n",
				lampLibraryPath: "import { Lamp } from './Lamp';\n" +
					"export const listed = <Lamp variant=\"Amber\" />;\n" +
					"export const custom = <Lamp variant=\"Custom\" />;\nexport const unwritten = <Lamp variant=\"Neon\" />;\n",
			}, lampLibraryPath, []string{"Neon"}, []string{})
		})
	}
}

// An older library's interface that holds more than its written keys is read by half too.
func TestAThemeInterfaceReadByHalfIsLeftUnjudgedAndNamed(test *testing.T) {
	test.Parallel()
	for name, theme := range map[string]string{
		"keys from another interface": "interface Base {\n    Amber: 'Amber';\n}\n" +
			"export interface LampVariantsInterface extends Base {\n    Dim: 'Dim';\n}\n",
		"a computed key": "declare const amber: unique symbol;\n" +
			"export interface LampVariantsInterface {\n    Dim: 'Dim';\n    [amber]: 'Amber';\n}\n",
		"an index signature":   "export interface LampVariantsInterface {\n    Dim: 'Dim';\n    [name: string]: string;\n}\n",
		"no keys":              "export interface LampVariantsInterface {}\n",
		"no keys, in a clause": "interface LampVariantsInterface {}\nexport type { LampVariantsInterface };\n",
		"no keys of its own, beside a list": "interface Base {\n    Amber: 'Amber';\n}\n" +
			"export interface LampVariantsInterface extends Base {}\n" +
			"export const LampVariants = ['Dim'] as const;\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := withLamps(map[string]string{
				lampThemePath: theme, shelfThemePath: shelfTheme,
				lampLibraryPath: useLamp + "export const shelf = <Shelf size=\"Giant\" />;\n",
			})
			expectThemeJudgment(test, files, lampLibraryPath, []string{"Giant"}, []string{})
			expectThemeJudgment(test, files, lampThemePath, []string{},
				[]string{unreadThemeReason, "names not read: LampVariantsInterface"})
		})
	}
}

// Two files holding one set allow the names of both, whichever the program lists first, and one of them unread leaves
// the set unjudged, as it does beside an interface in the same file.
func TestAThemeSetInTwoPlacesAllowsEitherAndNeedsBoth(test *testing.T) {
	test.Parallel()
	amber, dim := "export const LampVariants = ['Amber'] as const;\n", "export const LampVariants = ['Dim'] as const;\n"
	useBoth := useLamp + "export const other = <Lamp variant=\"Dim\" />;\n"
	unread := "export const LampVariants = Object.keys({ Dim: 1 });\n"
	inUnread := []string{unreadThemeReason, "names not read: LampVariants"}
	expectThemeJudgment(test, withLamps(map[string]string{
		lampThemePath: amber, otherLampThemePath: dim, lampLibraryPath: useBoth,
	}), lampLibraryPath, []string{"Neon"}, []string{})
	expectThemeJudgment(test, withLamps(map[string]string{
		lampThemePath: dim, otherLampThemePath: amber, lampLibraryPath: useBoth,
	}), lampLibraryPath, []string{"Neon"}, []string{})
	for _, paths := range [][2]string{{lampThemePath, otherLampThemePath}, {otherLampThemePath, lampThemePath}} {
		files := withLamps(map[string]string{
			paths[0]: amber, paths[1]: unread, shelfThemePath: shelfTheme,
			lampLibraryPath: useBoth + "export const shelf = <Shelf size=\"Giant\" />;\n",
		})
		expectThemeJudgment(test, files, lampLibraryPath, []string{"Giant"}, []string{})
		expectThemeJudgment(test, files, paths[1], []string{}, inUnread)
		expectThemeJudgment(test, files, paths[0], []string{}, []string{})
	}
	expectThemeJudgment(test, withLamps(map[string]string{
		lampThemePath:  unread + "export interface LampVariantsInterface {\n    Amber: 'Amber';\n}\n",
		shelfThemePath: shelfTheme, lampLibraryPath: useBoth + "export const shelf = <Shelf size=\"Giant\" />;\n",
	}), lampLibraryPath, []string{"Giant"}, []string{})
}

// A component with a theme of its own that can't be read isn't judged by the component it's an alias of. The last case
// is the neighbour: with no theme of its own it takes the alias's names.
func TestAnUnreadThemeIsNotJudgedByItsAlias(test *testing.T) {
	test.Parallel()
	popover := "/repository/libraries/structure/source/components/popovers/PopoverTheme.ts"
	tip := "/repository/libraries/structure/source/components/tips/TipTheme.ts"
	files := withLamps(map[string]string{
		popover: "export const PopoverVariants = ['Plain'] as const;\n",
		tip:     "declare const names: readonly ['Bright'];\nexport const TipVariants = names;\n",
		"/repository/libraries/structure/source/components/tips/Tip.tsx": "import type * as Theme from " +
			"'./TipTheme';\nimport type { PopoverVariants } from '../popovers/PopoverTheme';\n" +
			"export declare function Tip(properties: { variant?: string }): unknown;\n",
		shelfThemePath: shelfTheme,
		lampLibraryPath: importLamps + "import { Tip } from '../tips/Tip';\n" +
			"export const tip = <Tip variant=\"Bright\" />;\nexport const shelf = <Shelf size=\"Giant\" />;\n",
	})
	expectThemeJudgment(test, files, lampLibraryPath, []string{"Giant"}, []string{})
	delete(files, tip)
	expectThemeJudgment(test, files, lampLibraryPath, []string{"Bright", "Giant"}, []string{})
}

// A project's own name is for the project's files: quiet there, reported inside the library. A theme file of the
// project's gives the library no names, though its name is a theme's.
func TestAProjectsOwnThemeNamesStayInTheProject(test *testing.T) {
	test.Parallel()
	files := withLamps(map[string]string{
		lampThemePath:                  "export const LampVariants = ['Amber'] as const;\n",
		"/repository/app/LampTheme.ts": "export const LampVariants = ['Neon'] as const;\n",
		lampLibraryPath:                useLamp,
		lampProjectPath:                useLampInProject,
	})
	expectThemeJudgment(test, files, lampProjectPath, []string{}, []string{})
	expectThemeJudgment(test, files, lampLibraryPath, []string{"Neon"}, []string{})
}

// What the rule says where it can judge nothing: one sentence on every file when the themes give no names, one on the
// library's files alone when it holds no theme file, and nothing at all where there is no library.
func TestARuleWithNoThemeNamesSaysWhy(test *testing.T) {
	test.Parallel()
	// Tokens a theme file shares, which name no set.
	tokens := "export const LampCommonClassNames = 'rounded';\n"
	lampList := "export const LampVariants = ['Amber'] as const;\n"
	judged := withLamps(map[string]string{lampLibraryPath: useLamp, lampProjectPath: useLampInProject})
	for _, row := range []struct {
		name       string
		themes     map[string]string
		inTheme    []string
		inLibrary  []string
		inProject  []string
		isReported bool
	}{
		{
			name:      "theme files that name no set",
			themes:    map[string]string{lampThemePath: tokens},
			inTheme:   []string{noThemeNamesReason},
			inLibrary: []string{noThemeNamesReason},
			inProject: []string{noThemeNamesReason},
		},
		{
			name:      "theme files whose every set is unread",
			themes:    map[string]string{lampThemePath: "export const LampVariants = Object.keys({ Amber: 1 });\n"},
			inTheme:   []string{noThemeNamesReason},
			inLibrary: []string{noThemeNamesReason},
			inProject: []string{noThemeNamesReason},
		},
		{
			name: "a library whose theme files have other names",
			themes: map[string]string{
				"/repository/libraries/structure/source/components/lamps/LampLooks.ts": "export const LampVariants = " +
					"['Amber'] as const;\n",
			},
			inLibrary: []string{noThemeFileReason},
		},
		{
			name:       "a theme file with names beside one with none",
			themes:     map[string]string{lampThemePath: lampList, shelfThemePath: tokens},
			isReported: true,
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := maps.Clone(judged)
			maps.Copy(files, row.themes)
			reported := []string{}
			if row.isReported {
				reported = []string{"Neon"}
			}
			said := func(reasons []string) []string { return append([]string{}, reasons...) }
			expectThemeJudgment(test, files, lampLibraryPath, reported, said(row.inLibrary))
			expectThemeJudgment(test, files, lampProjectPath, []string{}, said(row.inProject))
			if _, holdsTheme := files[lampThemePath]; holdsTheme {
				expectThemeJudgment(test, files, lampThemePath, []string{}, said(row.inTheme))
			}
		})
	}
	test.Run("no library", func(test *testing.T) {
		test.Parallel()
		files := map[string]string{
			lampProjectPath:                useLamp,
			"/repository/app/LampTheme.ts": "export const LampVariants = ['Amber'] as const;\n",
		}
		expectThemeJudgment(test, files, lampProjectPath, []string{}, []string{})
	})
}

// The fingerprint tells apart the programs whose files are skipped for different reasons, or for none, though none of
// them holds a name: replaying one's answer in another would keep a rule that went quiet from saying so.
func TestTheThemeFingerprintTellsAProgramWithNoNamesFromOneWithNoThemes(test *testing.T) {
	test.Parallel()
	with := func(path string, text string) map[string]string {
		files := map[string]string{libraryFilePath: "export const a = 1;\n"}
		if path != "" {
			files[path] = text
		}
		return files
	}
	list := "export const LampVariants = ['Amber'] as const;\n"
	noThemes := themeFingerprintOf(test, with("", ""))
	noNames := themeFingerprintOf(test, with(lampThemePath, "export const LampClassNames = 'rounded';\n"))
	names := themeFingerprintOf(test, with(lampThemePath, list))
	unread := themeFingerprintOf(test, with(lampThemePath, "export const LampVariants = ['Amber'];\n"))
	if noThemes == noNames || noThemes == unread || names == noNames || names == unread {
		test.Errorf("no themes %x, no names %x, names %x and an unread list %x must not replay one another",
			noThemes[:4], noNames[:4], names[:4], unread[:4])
	}
	if edited := themeFingerprintOf(test, with(lampThemePath, "// The lamp's looks.\n"+list)); edited != names {
		test.Error("a comment in a theme file moved the fingerprint, so files whose verdicts can't change walked again")
	}
}

// An empty interface is the project's to fill, and takes nothing from the list beside it. Beside a list that can't be
// read it's no more read than the list is, and both are named.
func TestAnEmptyInterfaceBesideAnUnreadListIsNamedToo(test *testing.T) {
	test.Parallel()
	files := withLamps(map[string]string{
		lampThemePath:   "export const LampVariants = Object.keys({ Amber: 1 });\nexport interface LampVariantsInterface {}\n",
		shelfThemePath:  shelfTheme,
		lampLibraryPath: useLamp + "export const shelf = <Shelf size=\"Giant\" />;\n",
	})
	expectThemeJudgment(test, files, lampLibraryPath, []string{"Giant"}, []string{})
	expectThemeJudgment(test, files, lampThemePath, []string{},
		[]string{unreadThemeReason, "names not read: LampVariants", "names not read: LampVariantsInterface"})
}

// A theme file may be a `.tsx`, and is then judged itself. Its name is held to the same shape: a capital, letters,
// digits or underscores, and `Theme`.
func TestAThemeFileMayHoldElements(test *testing.T) {
	test.Parallel()
	list := "export const LampVariants = ['Amber'] as const;\n"
	for name, row := range map[string]struct {
		theme  string
		isRead bool
	}{
		"LampTheme.tsx": {"LampTheme", true}, "Lamp_2Theme.tsx": {"Lamp_2Theme", true},
		"lampTheme.tsx": {"lampTheme", false}, "Lamp-Theme.tsx": {"Lamp-Theme", false},
		"Theme.tsx": {"Theme", false}, "LampThemes.tsx": {"LampThemes", false},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			reported := []string{"Giant"}
			if row.isRead {
				reported = []string{"Neon", "Giant"}
			}
			expectThemeJudgment(test, withLamps(map[string]string{
				"/repository/libraries/structure/source/components/lamps/" + name: list,
				lampComponentPath: componentImporting("Lamp", "./"+row.theme),
				shelfThemePath:    shelfTheme,
				lampLibraryPath:   useLamp + "export const shelf = <Shelf size=\"Giant\" />;\n",
			}), lampLibraryPath, reported, []string{})
		})
	}
	themed := strings.TrimSuffix(lampThemePath, ".ts") + ".tsx"
	expectThemeJudgment(test, withLamps(map[string]string{
		themed: "import { Lamp } from './Lamp';\n" + list + "export const wrong = <Lamp variant=\"Neon\" />;\n",
	}), themed, []string{"Neon"}, []string{})
}

// A project adds a name of its own to an interface the component's property takes beside the list, and the compiler
// accepts it everywhere from then on. It's the project's name all the same: reported inside the library and quiet in
// the project. A name the library's own file adds that way is reported too, which is a known choice.
func TestANameAddedToAnOpenInterfaceIsReportedInTheLibrary(test *testing.T) {
	test.Parallel()
	const lampExtrasPath = "/repository/libraries/structure/source/components/lamps/LampExtras.ts"
	adding := func(specifier string, key string) string {
		return "import '" + specifier + "';\ndeclare module '" + specifier + "' {\n" +
			"    interface LampExtrasInterface {\n        " + key + ": '" + key + "';\n    }\n}\n"
	}
	files := withLamps(map[string]string{
		lampThemePath: "export const LampVariants = ['Amber'] as const;\nexport interface LampExtrasInterface {}\n" +
			"export type LampVariantType = (typeof LampVariants)[number] | keyof LampExtrasInterface;\n",
		lampComponentPath: "import type { LampVariantType } from './LampTheme';\n" +
			"export declare function Lamp(properties: { variant?: LampVariantType }): unknown;\n",
		"/repository/app/LampTheme.ts": adding("../libraries/structure/source/components/lamps/LampTheme", "Neon"),
		lampExtrasPath:                 adding("./LampTheme", "Dotted"),
		lampLibraryPath:                useLamp + "export const added = <Lamp variant=\"Dotted\" />;\n",
		lampProjectPath:                useLampInProject,
	})
	expectThemeJudgment(test, files, lampLibraryPath, []string{"Neon", "Dotted"}, []string{})
	expectThemeJudgment(test, files, lampProjectPath, []string{}, []string{})
}

// Two theme files of one name give one set between them, so each of their components may use the other's values, a
// known miss, and neither may use a third.
func TestTwoThemesOfOneNameAcceptEachOthersValues(test *testing.T) {
	test.Parallel()
	const porch = "/repository/libraries/structure/source/components/porch/"
	files := withLamps(map[string]string{
		lampThemePath:      "export const LampVariants = ['Amber'] as const;\n",
		otherLampThemePath: "export const LampVariants = ['Dim'] as const;\n",
		porch + "Lamp.tsx": componentImporting("Lamp", "./LampTheme"),
		lampLibraryPath:    useLamp + "export const other = <Lamp variant=\"Dim\" />;\n",
		porch + "UseLamp.tsx": "import { Lamp } from './Lamp';\nexport const own = <Lamp variant=\"Dim\" />;\n" +
			"export const other = <Lamp variant=\"Amber\" />;\nexport const wrong = <Lamp variant=\"Neon\" />;\n",
	})
	expectThemeJudgment(test, files, lampLibraryPath, []string{"Neon"}, []string{})
	expectThemeJudgment(test, files, porch+"UseLamp.tsx", []string{"Neon"}, []string{})
}

// Every file of the library is judged, wherever under its folder it sits, though the names and the components that take
// them come from its source alone: a theme file elsewhere adds none.
func TestALibraryFileOutsideItsSourceIsJudged(test *testing.T) {
	test.Parallel()
	const library = "/repository/libraries/structure/"
	use := "export const listed = <Lamp variant=\"Amber\" />;\nexport const unlisted = <Lamp variant=\"Neon\" />;\n"
	files := withLamps(map[string]string{
		lampThemePath:                  "export const LampVariants = ['Amber'] as const;\n",
		library + "pages/LampTheme.ts": "export const LampVariants = ['Neon'] as const;\n",
		library + "pages/Page.tsx":     "import { Lamp } from '../source/components/lamps/Lamp';\n" + use,
		library + "Page.tsx":           "import { Lamp } from './source/components/lamps/Lamp';\n" + use,
	})
	expectThemeJudgment(test, files, library+"pages/Page.tsx", []string{"Neon"}, []string{})
	expectThemeJudgment(test, files, library+"Page.tsx", []string{"Neon"}, []string{})
}
