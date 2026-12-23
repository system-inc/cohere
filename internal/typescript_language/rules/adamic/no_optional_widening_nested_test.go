package adamic

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// runWideningGuarded runs no-optional-widening over files, Case.ts the subject, under Adamic's options and told guards
// about the exact-const trust's rules, which a part of an exact source and a member path are trusted under.
// nominal-class is at an error unless guards set it.
func runWideningGuarded(test *testing.T, files map[string]string, guards rule_testing.Guards) rule_testing.Result {
	test.Helper()
	withSupport := map[string]string{}
	for name, contents := range adamicSupport {
		withSupport[name] = contents
	}
	for name, contents := range files {
		withSupport[name] = contents
	}
	withClasses := rule_testing.Guards{NominalClass.Name: rule_testing.GuardOnEverywhere}
	for name, setting := range guards {
		withClasses[name] = setting
	}
	return rule_testing.RunTypedFilesGuarded(test, NoOptionalWidening, withSupport, "Case.ts",
		rule.Given[NoOptionalWideningOptions]{}, withClasses)
}

// TestNoOptionalWideningNameIsOneName: the name exactConstGuards and the messages use is the rule's own.
func TestNoOptionalWideningNameIsOneName(test *testing.T) {
	test.Parallel()
	if noOptionalWideningName != NoOptionalWidening.Name {
		test.Errorf("noOptionalWideningName is %q and NoOptionalWidening.Name %q", noOptionalWideningName,
			NoOptionalWidening.Name)
	}
}

// expectFindingLines asserts that a result's findings sit on exactly the given lines of source, in order.
func expectFindingLines(test *testing.T, source string, result rule_testing.Result, lines ...int) {
	test.Helper()
	text := rule_testing.FixtureText(source)
	var found []int
	for _, diagnostic := range result.Diagnostics {
		found = append(found, strings.Count(text[:diagnostic.Range.Pos()], "\n")+1)
	}
	if !slices.Equal(found, lines) {
		test.Errorf("findings on lines %v, want %v", found, lines)
	}
}

// TestNoOptionalWideningReportsANestedObjectAnyWriteCanReach: Adamic's ruling on #wj299b1. An exact const's nested
// object is exact only through readonly members, and widens only to readonly optional keys, with the exact-const
// trust's guards on everywhere. Each row is a hole tsc accepts and Node shows.
func TestNoOptionalWideningReportsANestedObjectAnyWriteCanReach(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		id     string
		lines  []int
	}{
		// Adamic's probe: `asText.Switch = 'not a theme'` leaves `asShape.Switch` the string 'not a theme', typed
		// `{ on: boolean } | undefined` (Node on #wj299b1). The writable `components` makes `parts` inexact, so both
		// widenings are reported, the second among them.
		"Adamic's probe": {
			`const ProjectTheme = { components: { Button: { radius: 2 } } } satisfies { components: object };
const parts = ProjectTheme.components;
const asText: { Button: { radius: number }; Switch?: string } = parts;
const asShape: { Button: { radius: number }; Switch?: { on: boolean } } = parts;`,
			"optionalWidening", []int{3, 4},
		},
		// `ProjectTheme.components = wide` swaps in a value hiding `Switch` with no widening at the write, and the
		// readonly view reads it: Node prints `string not a theme` (#wj299b1).
		"a writable member swapped, then seen readonly": {
			`const ProjectTheme = { components: { Button: { radius: 2 } } };
const holding = { Button: { radius: 3 }, Switch: 'not a theme' };
const wide: { Button: { radius: number } } = holding;
ProjectTheme.components = wide;
const asShape: { Button: { radius: number }; readonly Switch?: { on: boolean } } = ProjectTheme.components;`,
			"optionalWidening", []int{5},
		},
		// #1144's row, under the guards: no trust in a part makes a writable member exact.
		"a readonly key under an exact source's writable member": {
			`const First = { inner: { x: 1 } };
const wide: { inner: { x: number; readonly y?: number } } = First;`,
			"optionalWidening", []int{2},
		},
		"the toy's shape, its writable member seen readonly": {
			`const ButtonTheme = { variants: { Brand: 'brand' } };
const ProjectTheme = { components: { Button: ButtonTheme } } satisfies { components: object };
const settings: { readonly components?: { readonly Button?: object; readonly Card?: object } } = ProjectTheme;`,
			"optionalWidening", []int{3},
		},
		// `as const` is a type: `asText.Switch = 'not a theme'` still lands on the value, and Node reads it through
		// asShape as a string (#wj299b1). A readonly source admits nothing a writable view could add.
		"Adamic's probe with as const": {
			`const ProjectTheme = { components: { Button: { radius: 2 } } } as const satisfies { components: object };
const parts = ProjectTheme.components;
const asText: { Button: { radius: number }; Switch?: string } = parts;
const asShape: { Button: { radius: number }; Switch?: { on: boolean } } = parts;`,
			"exactWidening", []int{3, 4},
		},
		"a member path": {
			`const Schema = { types: { a: 1 } } as const;
const wide: { readonly a: number; b?: string } = Schema.types;`,
			"exactWidening", []int{2},
		},
		// Adamic's composition on #835xbe4, at a member path and at a part.
		"a member path seen with an unknown key": {
			`const Schema = { types: { a: 1 } } as const;
const loose: { readonly a: number; url?: unknown } = Schema.types;`,
			"exactWidening", []int{2},
		},
		"a key typed unknown inside an exact source": {
			`const First = { inner: { a: 1 } } as const;
const loose: { readonly inner: { readonly a: number; url?: unknown } } = First;`,
			"exactWidening", []int{2},
		},
		"a readonly nested object's own path seen with a writable key": {
			`const Theme = { components: { radius: 2 } } as const;
const asText: { readonly radius: number; Switch?: string } = Theme.components;`,
			"exactWidening", []int{2},
		},
		"a readonly nested object under its const seen with a writable key": {
			`const Theme = { components: { radius: 2 } } as const;
const view: { readonly components: { readonly radius: number; Switch?: string } } = Theme;`,
			"exactWidening", []int{2},
		},
		"a nested writable index signature": {
			`const Theme = { components: { radius: 2 } } as const;
const view: { readonly components: Record<string, number> } = Theme;`,
			"exactIndexWidening", []int{2},
		},
		"a nested object reached through a cast": {
			`const Theme = { components: { radius: 2 } as { radius: number } } as const;
const view: { readonly components: { radius: number; readonly Switch?: string } } = Theme;`,
			"optionalWidening", []int{2},
		},
		"a nested object's path through a type assertion": {
			`const Theme = { components: <{ radius: number }>{ radius: 2 } } as const;
const view: { radius: number; readonly Switch?: string } = Theme.components;`,
			"optionalWidening", []int{2},
		},
		// An element of a readonly tuple and a value a container holds are not trusted yet: an array literal and a
		// `new Map` are no exact value, so no part past them is exact, whichever step reaches it.
		"an element of a readonly tuple": {
			`const Theme = { list: [{ radius: 2 }] } as const;
const view: { readonly list: readonly [{ readonly radius: number; readonly Switch?: string }] } = Theme;`,
			"optionalWidening", []int{2},
		},
		"an element of a readonly tuple, read by index": {
			`const Theme = { list: [{ radius: 2 }] } as const;
const view: { readonly radius: number; readonly Switch?: string } = Theme.list[0];`,
			"optionalWidening", []int{2},
		},
		"a value a readonly map holds": {
			`const Theme = { byName: new Map([['a', { radius: 2 }]]) } as const;
const view: { readonly byName: ReadonlyMap<string, { readonly radius: number; readonly Switch?: string }> } = Theme;`,
			"optionalWidening", []int{2},
		},
		"a binding of a writable member": {
			`const Theme = { components: { radius: 2 } };
const parts = Theme.components;
const view: { radius: number; readonly Switch?: string } = parts;`,
			"optionalWidening", []int{3},
		},
		"an annotated binding of a member": {
			`const Theme = { components: { radius: 2 } } as const;
const parts: { readonly radius: number } = Theme.components;
const view: { readonly radius: number; readonly Switch?: string } = parts;`,
			"optionalWidening", []int{3},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runWideningGuarded(test, map[string]string{"Case.ts": fixture.source}, exactConstGuardsOn)
			rule_testing.ExpectFindings(test, result, repeated(fixture.id, len(fixture.lines))...)
			expectFindingLines(test, fixture.source, result, fixture.lines...)
		})
	}
}

// TestNoOptionalWideningLetsAReadonlyNestedObjectBeSeenReadonly: Adamic's ruling on #wj299b1. A nested object reached
// through readonly members alone carries exactly the keys its type names, so a view whose added optional keys are all
// readonly reads them truly absent, at the const, at the member path and at a binding of it, while the exact-const
// trust's guards are on everywhere.
func TestNoOptionalWideningLetsAReadonlyNestedObjectBeSeenReadonly(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a readonly member path view": `const Schema = { types: { a: 1 } } as const;
const view: { readonly a: number; readonly b?: string } = Schema.types;`,
		"Adamic's probe, as const, with readonly keys": `const ProjectTheme = { components: { Button: { radius: 2 } } } as const satisfies { components: object };
const parts = ProjectTheme.components;
const asText: { readonly Button: { readonly radius: number }; readonly Switch?: string } = parts;
const asShape: { readonly Button: { readonly radius: number }; readonly Switch?: { on: boolean } } = parts;`,
		"the member path itself": `const ProjectTheme = { components: { Button: { radius: 2 } } } as const;
const view: { readonly Button: { readonly radius: number }; readonly Switch?: string } = ProjectTheme.components;`,
		"under the const": `const ProjectTheme = { components: { radius: 2 } } as const;
const view: { readonly components: { readonly radius: number; readonly Switch?: string } } = ProjectTheme;`,
		"two levels down": `const ProjectTheme = { components: { Button: { radius: 2 } } } as const;
const view: { readonly components: { readonly Button: { readonly radius: number; readonly shadow?: string } } } = ProjectTheme;`,
		"a nested literal through satisfies": `const ProjectTheme = { components: { radius: 2 } satisfies { radius: number } } as const;
const view: { readonly components: { readonly radius: number; readonly Switch?: string } } = ProjectTheme;`,
		"a readonly index signature": `const ProjectTheme = { components: { radius: 2 } } as const;
const view: { readonly components: Readonly<Record<string, number>> } = ProjectTheme;`,
		"a member naming another exact const": `const ButtonTheme = { radius: 2 };
const ProjectTheme = { components: { Button: ButtonTheme } } as const;
const view: { readonly components: { readonly Button: { radius: number; readonly shadow?: string } } } = ProjectTheme;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test,
				runWideningGuarded(test, map[string]string{"Case.ts": source}, exactConstGuardsOn))
		})
	}
}

// TestNoOptionalWideningLeavesAReadonlyMemberToInvariantMutable: Adamic's ruling on #wj299b1. A writable view over a
// readonly member, `const view: { components: ... } = Theme`, lets `view.components = wide` swap in a value hiding
// `Switch` under a member the trust holds exact, and the readonly widening after it then reads that value. tsc accepts
// every line, and Node prints `string not a theme` for asShape.Switch. adamic/invariant-mutable refuses the view,
// which is why it guards the trust; no-optional-widening, trusting it, leaves the widening alone.
func TestNoOptionalWideningLeavesAReadonlyMemberToInvariantMutable(test *testing.T) {
	test.Parallel()
	const source = `const Theme = { components: { radius: 2 } } as const;
const holding = { radius: 2, Switch: 'not a theme' } as const;
const view: { components: { readonly radius: 2 } } = Theme;
view.components = holding;
const asShape: { readonly radius: number; readonly Switch?: { on: boolean } } = Theme.components;`
	test.Run("invariant-mutable refuses the writable view", func(test *testing.T) {
		test.Parallel()
		result := runAdamic(test, InvariantMutable, source)
		rule_testing.ExpectFindings(test, result, "readonlyMadeWritable")
		expectFindingLines(test, source, result, 3)
	})
	test.Run("no-optional-widening trusts the guard", func(test *testing.T) {
		test.Parallel()
		rule_testing.ExpectClean(test,
			runWideningGuarded(test, map[string]string{"Case.ts": source}, exactConstGuardsOn))
	})
}

// TestNoOptionalWideningTrustsAnExactPartOnlyWithItsGuardsOnEverywhere: Adamic's ruling on #wj299b1. A part of an exact
// source, a member path and a binding of one are exact only while the exact-const trust's three rules are on for
// every file the program lints, since any file can open the writable view or add the key. With one off elsewhere,
// each is judged as any other source, and a const named directly keeps its readonly amendment.
func TestNoOptionalWideningTrustsAnExactPartOnlyWithItsGuardsOnEverywhere(test *testing.T) {
	test.Parallel()
	const theme = "const Theme = { components: { radius: 2 } } as const;\n"
	const partView = "const view: { readonly components: { readonly radius: number; readonly Switch?: string } } = Theme;"
	invariantMutableOff := rule_testing.Guards{
		NoOptionalWidening.Name: rule_testing.GuardOnEverywhere,
		NoHiddenKeyWrite.Name:   rule_testing.GuardOnEverywhere,
		InvariantMutable.Name:   rule_testing.GuardOnHereOffElsewhere,
	}
	keyWriteOff := rule_testing.Guards{
		NoOptionalWidening.Name: rule_testing.GuardOnEverywhere,
		NoHiddenKeyWrite.Name:   rule_testing.GuardOnHereOffElsewhere,
	}
	for name, fixture := range map[string]struct {
		source string
		guards rule_testing.Guards
	}{
		"a part, invariant-mutable off elsewhere": {theme + partView, invariantMutableOff},
		"a member path, invariant-mutable off elsewhere": {
			theme + `const view: { readonly radius: number; readonly Switch?: string } = Theme.components;`,
			invariantMutableOff,
		},
		"a binding of a member path, invariant-mutable off elsewhere": {
			theme + `const parts = Theme.components;
const view: { readonly radius: number; readonly Switch?: string } = parts;`,
			invariantMutableOff,
		},
		"a part, no-hidden-key-write off elsewhere": {theme + partView, keyWriteOff},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runWideningGuarded(test, map[string]string{"Case.ts": fixture.source}, fixture.guards)
			rule_testing.ExpectFindings(test, result, "optionalWidening")
		})
	}
	test.Run("a const named directly, invariant-mutable off elsewhere", func(test *testing.T) {
		test.Parallel()
		source := `const First = { a: 1 }; const view: { a: number; readonly b?: string } = First;`
		rule_testing.ExpectClean(test,
			runWideningGuarded(test, map[string]string{"Case.ts": source}, invariantMutableOff))
	})
}

// TestNoOptionalWideningJudgesTheToyThemeAcrossFiles: phi's theme on #wj299b1, its const imported into the file that
// widens it. With `as const` on both themes every member on the way is readonly, and the settings' optional keys are
// readonly, so it is clean. Without it on the project theme, its `components` can be swapped, and it is reported.
func TestNoOptionalWideningJudgesTheToyThemeAcrossFiles(test *testing.T) {
	test.Parallel()
	const settings = `export interface SettingsInterface {
	readonly title: string;
	readonly theme?: {
		readonly components?: {
			readonly Button?: { readonly variants?: { readonly Brand?: string; readonly A?: string } };
			readonly Card?: object;
		};
	};
}
`
	const buttonTheme = `export const ButtonTheme = { variants: { Brand: 'brand' } } as const;`
	for name, fixture := range map[string]struct {
		projectTheme string
		clean        bool
	}{
		"as const": {
			`export const ProjectTheme = { components: { Button: ButtonTheme } } as const;`, true,
		},
		"a writable components": {
			`export const ProjectTheme = { components: { Button: ButtonTheme } };`, false,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{
				"ButtonTheme.ts":  buttonTheme,
				"ProjectTheme.ts": "import { ButtonTheme } from './ButtonTheme.ts';\n" + fixture.projectTheme,
				"Case.ts": settings + "import { ProjectTheme } from './ProjectTheme.ts';\n" +
					"export const Project: SettingsInterface = { title: 'x', theme: ProjectTheme };",
			}
			result := runWideningGuarded(test, files, exactConstGuardsOn)
			if fixture.clean {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "optionalWidening")
			expectSpans(test, files["Case.ts"], result, "ProjectTheme")
		})
	}
}
