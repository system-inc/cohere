package tailwind

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// structureThemes is the `themes` Structure's sets write: a theme is a variable typed by a
// ThemeInterface, or, with no type to read, named Theme.
var structureThemes = []ThemeSelector{{DeclaredType: ".*ThemeInterface$", Name: ".*Theme$"}}

// themeInterfaces is a ThemeInterface shaped as Structure's are: class strings typed plain `string`
// beside variant names typed by a literal union, and the CSS values TimeSeriesChartTheme holds, typed
// here as something other than `string`, which is how such a value is told from a class.
const themeInterfaces = `type BadgeKindType = 'Filled' | 'Outline';
type BadgeVariantType = 'Positive' | 'Negative';
type DeepPartialThemeType<T> = { [K in keyof T]?: T[K] };
interface NoticeInterface {
    variants: Partial<Record<BadgeVariantType, string>>;
}
export interface BadgeThemeInterface {
    variants: Partial<Record<BadgeVariantType, string>>;
    compoundVariants: { kind: BadgeKindType; variant: BadgeVariantType; className: string }[];
    colors: { gridStroke: ` + "`var(--${string})`" + `; barCategoryGap?: string | number };
    configuration: {
        baseClassNames: string;
        defaultVariant: { kind?: BadgeKindType };
        nested: { deeper: { className: string } };
    };
}
`

// badgeTheme is a whole BadgeTheme under declaration, its Positive variant holding positive and its
// class string three levels down holding deeper. Every other string in it is either a valid class or
// a value no rule should read as one.
func badgeTheme(declaration string, positive string, deeper string) string {
	return badgeThemeHolding(declaration, "'"+positive+"'", deeper)
}

// templateTheme is a BadgeTheme whose Positive variant is a template over a shared constant, the shape
// Structure's themes take (ButtonTheme's ToggleOn), with text after the hole. The constant is a
// `...ClassNames` variable, judged where it is defined, so its own fault here is read by no theme.
func templateTheme(text string) string {
	return "const SharedClassNames = 'pxx-9';\n" + badgeThemeHolding(
		"export const BadgeTheme: BadgeThemeInterface",
		"`${SharedClassNames} "+text+"`",
		"flex",
	)
}

// badgeThemeHolding is badgeTheme with its Positive variant written as source, a string or a template.
func badgeThemeHolding(declaration string, positive string, deeper string) string {
	return themeInterfaces + declaration + ` = {
    variants: { Positive: ` + positive + `, Negative: 'items-center' },
    compoundVariants: [{ kind: 'Filled', variant: 'Positive', className: 'flex' }],
    colors: { gridStroke: 'var(--color-border-0)', barCategoryGap: '20%' },
    configuration: {
        baseClassNames: 'inline-flex',
        defaultVariant: { kind: 'Outline' },
        nested: { deeper: { className: '` + deeper + `' } },
    },
};
`
}

// themedDuplicates is no-duplicate-classes with Structure's themes, decoded from settings as a set
// writes them, so these rows read through the settings path a consumer's run takes.
func themedDuplicates(test *testing.T) NoDuplicateClassesOptions {
	test.Helper()
	decoded, decodeError := decodeTailwindOptionsAt[NoDuplicateClassesOptions]()(
		nil,
		settingsBase(`{"themes": [{"declaredType": ".*ThemeInterface$", "name": ".*Theme$"}]}`),
	)
	if decodeError != nil {
		test.Fatal(decodeError)
	}
	return decoded
}

// Each rule that judges classes refuses its own fault inside a theme object, and with no themes
// configured reads the same object as nothing. The theme is a variable typed BadgeThemeInterface and
// no wrapper call holds the string.
func TestEveryRuleJudgesTheStringsInATheme(test *testing.T) {
	test.Parallel()
	declaration := "export const BadgeTheme: BadgeThemeInterface"
	themes := TailwindClassLiteralOptions{Themes: structureThemes}
	testCases := []struct {
		name    string
		run     func(test *testing.T, source string, themed bool) rule_testing.Result
		fault   string
		wantIds []string
	}{
		{
			name: "an unknown utility",
			run: func(test *testing.T, source string, themed bool) rule_testing.Result {
				options := NoUnknownClassesOptions{}
				if themed {
					options.TailwindClassLiteralOptions = themes
				}
				return runUnknownFixtureWithOptions(test, "Theme.ts", source, &options)
			},
			fault:   "pxx-3",
			wantIds: []string{"unknownClass"},
		},
		{
			name: "a conflict",
			run: func(test *testing.T, source string, themed bool) rule_testing.Result {
				options := NoConflictingClassesOptions{}
				if themed {
					options.TailwindClassLiteralOptions = themes
				}
				return runConflictFixtureWithOptions(test, "Theme.ts", source, &options)
			},
			fault:   "p-2 p-4",
			wantIds: []string{"conflictingClasses", "conflictingClasses"},
		},
		{
			name: "a duplicate",
			run: func(test *testing.T, source string, themed bool) rule_testing.Result {
				options := NoDuplicateClassesOptions{}
				if themed {
					options.TailwindClassLiteralOptions = themes
				}
				return rule_testing.RunTypedWithOptions(test, NoDuplicateClasses, "Theme.ts", source, options)
			},
			fault:   "flex flex",
			wantIds: []string{"duplicateClass"},
		},
		{
			name: "an order miss",
			run: func(test *testing.T, source string, themed bool) rule_testing.Result {
				options := EnforceConsistentClassOrderOptions{}
				if themed {
					options.TailwindClassLiteralOptions = themes
				}
				return runClassOrderFixtureWithOptions(test, source, options)
			},
			fault:   "p-2 flex",
			wantIds: []string{"inconsistentClassOrder"},
		},
		{
			name: "a deprecated class",
			run: func(test *testing.T, source string, themed bool) rule_testing.Result {
				options := NoDeprecatedClassesOptions{}
				if themed {
					options.TailwindClassLiteralOptions = themes
				}
				return rule_testing.RunTypedWithOptions(test, NoDeprecatedClasses, "Theme.ts", source, options)
			},
			fault:   "flex-grow",
			wantIds: []string{"deprecatedClassReplaceable"},
		},
	}
	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			source := badgeTheme(declaration, testCase.fault, "flex")
			rule_testing.ExpectFindings(test, testCase.run(test, source, true), testCase.wantIds...)
			rule_testing.ExpectClean(test, testCase.run(test, source, false))
		})
	}
}

// A template a theme holds, `${SharedClassNames} rounded-md px-3`, is judged in its text between the
// holes by every rule, as Structure's themes write their recipes. The interpolated constant is not
// read through the theme: its unknown class, `pxx-9`, would be a finding in every row here if it were.
func TestEveryRuleJudgesTheTextOfATemplateInATheme(test *testing.T) {
	test.Parallel()
	themes := TailwindClassLiteralOptions{Themes: structureThemes}
	testCases := []struct {
		name    string
		run     func(test *testing.T, source string) rule_testing.Result
		fault   string
		wantIds []string
	}{
		{
			name: "an unknown utility",
			run: func(test *testing.T, source string) rule_testing.Result {
				options := NoUnknownClassesOptions{TailwindClassLiteralOptions: themes}
				return runUnknownFixtureWithOptions(test, "Theme.ts", source, &options)
			},
			fault:   "rounded-md pxx-3",
			wantIds: []string{"unknownClass"},
		},
		{
			name: "a conflict",
			run: func(test *testing.T, source string) rule_testing.Result {
				options := NoConflictingClassesOptions{TailwindClassLiteralOptions: themes}
				return runConflictFixtureWithOptions(test, "Theme.ts", source, &options)
			},
			fault:   "rounded-md p-2 p-4",
			wantIds: []string{"conflictingClasses", "conflictingClasses"},
		},
		{
			name: "a duplicate",
			run: func(test *testing.T, source string) rule_testing.Result {
				options := NoDuplicateClassesOptions{TailwindClassLiteralOptions: themes}
				return rule_testing.RunTypedWithOptions(test, NoDuplicateClasses, "Theme.ts", source, options)
			},
			fault:   "rounded-md rounded-md",
			wantIds: []string{"duplicateClass"},
		},
		{
			name: "an order miss",
			run: func(test *testing.T, source string) rule_testing.Result {
				options := EnforceConsistentClassOrderOptions{TailwindClassLiteralOptions: themes}
				return runClassOrderFixtureWithOptions(test, source, options)
			},
			fault:   "px-3 rounded-md",
			wantIds: []string{"inconsistentClassOrder"},
		},
		{
			name: "a deprecated class",
			run: func(test *testing.T, source string) rule_testing.Result {
				options := NoDeprecatedClassesOptions{TailwindClassLiteralOptions: themes}
				return rule_testing.RunTypedWithOptions(test, NoDeprecatedClasses, "Theme.ts", source, options)
			},
			fault:   "rounded-md flex-grow",
			wantIds: []string{"deprecatedClassReplaceable"},
		},
	}
	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, testCase.run(test, templateTheme("rounded-md px-3")))
			rule_testing.ExpectFindings(test, testCase.run(test, templateTheme(testCase.fault)), testCase.wantIds...)
		})
	}
}

// A theme's variant names, a CSS value typed as a template literal and a value typed `string |
// number` are not class strings, and each would be an unknown class if read as one. Only the strings
// typed plain `string` are read, and here every one of them is a valid class.
func TestAThemesNonClassStringsStayQuiet(test *testing.T) {
	test.Parallel()
	options := NoUnknownClassesOptions{
		TailwindClassLiteralOptions: TailwindClassLiteralOptions{Themes: structureThemes},
	}
	for _, declaration := range []string{
		"export const BadgeTheme: BadgeThemeInterface",
		"export const BadgeTheme: DeepPartialThemeType<BadgeThemeInterface>",
	} {
		rule_testing.ExpectClean(
			test,
			runUnknownFixtureWithOptions(test, "Theme.ts", badgeTheme(declaration, "flex", "flex"), &options),
		)
	}
}

// Every arm of what makes a variable a theme, each read through the settings a set writes.
func TestAThemeIsFoundByItsTypeAndOnlyThenByItsName(test *testing.T) {
	test.Parallel()
	options := themedDuplicates(test)
	testCases := []struct {
		name    string
		source  string
		wantIds []string
	}{
		{
			name:    "a class string three levels down",
			source:  badgeTheme("export const BadgeTheme: BadgeThemeInterface", "flex", "flex flex"),
			wantIds: []string{"duplicateClass"},
		},
		{
			name:    "a theme typed by its interface and named anything",
			source:  badgeTheme("export const badgeDefaults: BadgeThemeInterface", "flex flex", "flex"),
			wantIds: []string{"duplicateClass"},
		},
		{
			name: "a theme typed through an alias's argument",
			source: badgeTheme(
				"export const Overrides: DeepPartialThemeType<BadgeThemeInterface>",
				"flex flex",
				"flex",
			),
			wantIds: []string{"duplicateClass"},
		},
		{
			name:    "a theme typed by a union a member of which is its interface",
			source:  badgeTheme("export const fallbackStyles: BadgeThemeInterface | undefined", "flex flex", "flex"),
			wantIds: []string{"duplicateClass"},
		},
		{
			name:    "a theme with no type to read, found by its name",
			source:  "export const BadgeTheme = {\n    variants: { Positive: 'flex flex' },\n};\n",
			wantIds: []string{"duplicateClass"},
		},
		{
			name:    "a theme whose annotation does not resolve, found by its name",
			source:  "export const BadgeTheme: MissingThemeShape = {\n    variants: { Positive: 'flex flex' },\n};\n",
			wantIds: []string{"duplicateClass"},
		},
		{
			name:    "a template with no holes",
			source:  badgeThemeHolding("export const BadgeTheme: BadgeThemeInterface", "`flex flex`", "flex"),
			wantIds: []string{"duplicateClass"},
		},
		{
			name: "a variable named Theme whose type is another, read by its type",
			source: themeInterfaces +
				"export const BadgeTheme: NoticeInterface = {\n    variants: { Positive: 'flex flex' },\n};\n",
		},
		{
			name:   "an untyped variable with another name",
			source: "export const badgeStyles = {\n    variants: { Positive: 'flex flex' },\n};\n",
		},
		{
			name: "a call a theme's value holds, which only a callee selector reads",
			source: "declare function pick(value: string): string;\n" +
				"export const BadgeTheme = {\n    variants: { Positive: pick('flex flex') },\n};\n",
		},
	}
	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, NoDuplicateClasses, "Theme.ts", testCase.source, options)
			if len(testCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

// A reader with no checker has no type to read, so a theme is found by its name alone and every
// string in it is read, the variant names included.
func TestAThemeWithNoCheckerIsReadByItsName(test *testing.T) {
	test.Parallel()
	reader := NewClassLiteralReader(ClassLiteralSettings{Selectors: mergeSelectors(
		nil, nil, nil, nil, nil, structureThemes,
	)})
	source := badgeTheme("export const BadgeTheme: BadgeThemeInterface", "p-2", "flex")
	fileName := tspath.NormalizePath("/Theme.ts")
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(fileName), PathKey: tspath.PathKey(fileName),
	}, source, core.ScriptKindTS)
	if sourceFile == nil {
		test.Fatalf("could not parse %s", source)
	}
	var texts []string
	var walk func(node *ast.Node)
	walk = func(node *ast.Node) {
		for _, literal := range reader.ClassLiteralsIn(node) {
			texts = append(texts, literal.Text)
		}
		node.ForEachChild(func(child *ast.Node) bool {
			walk(child)
			return false
		})
	}
	walk(sourceFile.AsNode())
	want := "p-2,items-center,Filled,Positive,flex,var(--color-border-0),20%,inline-flex,Outline,flex"
	if got := strings.Join(texts, ","); got != want {
		test.Errorf("read %s, want %s", got, want)
	}
}

// A theme names its declared type, or it would read as a plain variable selector and judge every
// string in it, the variant names included.
func TestAThemeWithNoDeclaredTypeIsRefused(test *testing.T) {
	test.Parallel()
	_, decodeError := decodeTailwindOptionsAt[NoDuplicateClassesOptions]()(
		nil,
		settingsBase(`{"themes": [{"name": ".*Theme$"}]}`),
	)
	if decodeError == nil || !strings.Contains(decodeError.Error(), "a theme needs a declared type") {
		test.Errorf("a theme with no declared type decoded, error %v", decodeError)
	}
	themes := TailwindClassLiteralOptions{Themes: structureThemes}
	if checkError := checkSelectors(themes.ClassLiteralSettings().Selectors); checkError != nil {
		test.Errorf("a theme's own selector is refused: %v", checkError)
	}
	declaredOnAttribute := []Selector{{Kind: SelectorKindAttribute, Name: "className", DeclaredType: "X"}}
	if checkError := checkSelectors(declaredOnAttribute); checkError == nil {
		test.Errorf("an attribute selector took a declared type")
	}
}

// Themes are read beside upstream's options, never replacing any: a set that writes its own variables
// keeps them and its themes both.
func TestThemesReadBesideTheVariablesASetWrites(test *testing.T) {
	test.Parallel()
	decoded, decodeError := decodeTailwindOptionsAt[NoDuplicateClassesOptions]()(
		nil,
		settingsBase(`{
			"variables": [".*ClassNames$"],
			"themes": [{"declaredType": ".*ThemeInterface$", "name": ".*Theme$"}]
		}`),
	)
	if decodeError != nil {
		test.Fatal(decodeError)
	}
	for _, source := range []string{
		"export const rowClassNames = 'flex flex';\n",
		"export const BadgeTheme = { variants: { Positive: 'flex flex' } };\n",
	} {
		rule_testing.ExpectFindings(
			test,
			rule_testing.RunTypedWithOptions(test, NoDuplicateClasses, "Theme.ts", source, decoded),
			"duplicateClass",
		)
	}
}
