package adamic

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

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
// object is exact only through readonly members, and widens only to readonly optional keys. Each row is a hole tsc
// accepts and Node shows.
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
		"the toy's shape, its writable member seen readonly": {
			`const ButtonTheme = { variants: { Brand: 'brand' } };
const ProjectTheme = { components: { Button: ButtonTheme } } satisfies { components: object };
const settings: { readonly components?: { readonly Button?: object; readonly Card?: object } } = ProjectTheme;`,
			"optionalWidening", []int{3},
		},
		// `as const` is a type: `asText.Switch = 'not a theme'` still lands on the value, and Node reads it through
		// asShape as a string. A readonly source admits nothing a writable view could add.
		"a readonly nested object seen with a writable key": {
			`const Theme = { components: { radius: 2 } } as const;
const parts = Theme.components;
const asText: { readonly radius: number; Switch?: string } = parts;
const asShape: { readonly radius: number; Switch?: { on: boolean } } = parts;`,
			"exactWidening", []int{3, 4},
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
			result := runAdamic(test, NoOptionalWidening, fixture.source)
			rule_testing.ExpectFindings(test, result, repeated(fixture.id, len(fixture.lines))...)
			expectFindingLines(test, fixture.source, result, fixture.lines...)
		})
	}
}

// TestNoOptionalWideningLetsAReadonlyNestedObjectBeSeenReadonly: Adamic's ruling on #wj299b1. A nested object reached
// through readonly members alone carries exactly the keys its type names, so a view whose added optional keys are all
// readonly reads them truly absent, at the const, at the member path and at a binding of it.
func TestNoOptionalWideningLetsAReadonlyNestedObjectBeSeenReadonly(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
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
			rule_testing.ExpectClean(test, runAdamic(test, NoOptionalWidening, source))
		})
	}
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
				"Project.ts": settings + "import { ProjectTheme } from './ProjectTheme.ts';\n" +
					"export const Project: SettingsInterface = { title: 'x', theme: ProjectTheme };",
			}
			result := rule_testing.RunTypedFilesWithSetup(test, NoOptionalWidening, files, "Project.ts",
				writeAdamicSupport(test))
			if fixture.clean {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "optionalWidening")
			expectSpans(test, files["Project.ts"], result, "ProjectTheme")
		})
	}
}
