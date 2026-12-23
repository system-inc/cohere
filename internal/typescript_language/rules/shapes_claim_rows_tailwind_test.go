package rules

// tailwindThemesOption names a theme by its declared type, as Structure's settings do.
const tailwindThemesOption = `{ "themes": [{ "declaredType": ".*ThemeInterface$" }] }`

// tailwindThemeFile is the file each row judges, which holds a theme.
const tailwindThemeFile = "BadgeTheme.ts"

// tailwindThemesUnderStylesheetOption is tailwindThemesOption for a rule that reads the design system.
const tailwindThemesUnderStylesheetOption = `{ "themes": [{ "declaredType": ".*ThemeInterface$" }], ` +
	`"cwd": "` + stylesheetsFolder + `", "entryPoint": "` + stylesheetsFolder + `/app/globals.css" }`

// tailwindStylesheets is a design system: a project's stylesheet, and a small Tailwind of the row's own for it to
// import.
var tailwindStylesheets = map[string]string{
	"app/globals.css": "@import \"tailwindcss\";\n",
	"node_modules/tailwindcss/index.css": "@layer theme {\n\t@theme default {\n\t\t--spacing: 0.25rem;\n" +
		"\t\t--breakpoint-sm: 40rem;\n\t}\n}\n@layer utilities {\n\t@tailwind utilities;\n}\n",
}

// tailwindThemeFiles is a project with a theme that holds one class string, written as source: a string or a template.
func tailwindThemeFiles(classString string) map[string]string {
	return map[string]string{
		"BadgeThemeInterface.ts": "export const shop = 'corner';\n// How a badge looks.\n" +
			"export interface BadgeThemeInterface {\n\tbase: string;\n}\n",
		tailwindThemeFile: "import { shop } from './BadgeThemeInterface';\n" +
			"import type { BadgeThemeInterface } from './BadgeThemeInterface';\n" +
			"export const Badge: BadgeThemeInterface = { base: " + classString + " };\nvoid shop;\n",
	}
}

// tailwindThemeOfOtherStrings types the theme's string as more than a string, so it is no class string.
var tailwindThemeOfOtherStrings = map[string]string{
	"BadgeThemeInterface.ts": "export const shop = 'corner';\n" +
		"export interface BadgeThemeInterface {\n\tbase: string | number;\n}\n",
}

// tailwindShapesClaimRows are the Tailwind rules' rows. Each reads a string in a theme as classes while the type
// another file declares for it is plain `string`, and the string holds what that rule reports.
var tailwindShapesClaimRows = []shapesClaimRow{
	{
		rule:        "better-tailwindcss/enforce-canonical-classes",
		option:      tailwindThemesUnderStylesheetOption,
		stylesheets: tailwindStylesheets,
		files:       tailwindThemeFiles("'px-4 py-4'"),
		judged:      tailwindThemeFile,
		edited:      tailwindThemeOfOtherStrings,
	},
	{
		rule:        "better-tailwindcss/enforce-consistent-class-order",
		option:      tailwindThemesUnderStylesheetOption,
		stylesheets: tailwindStylesheets,
		files:       tailwindThemeFiles("'items-center flex'"),
		judged:      tailwindThemeFile,
		edited:      tailwindThemeOfOtherStrings,
	},
	{
		rule:   "better-tailwindcss/enforce-consistent-important-position",
		option: tailwindThemesOption,
		files:  tailwindThemeFiles("'!flex'"),
		judged: tailwindThemeFile,
		edited: tailwindThemeOfOtherStrings,
	},
	{
		rule:   "better-tailwindcss/enforce-consistent-variable-syntax",
		option: tailwindThemesOption,
		files:  tailwindThemeFiles("'text-[var(--brand)]'"),
		judged: tailwindThemeFile,
		edited: tailwindThemeOfOtherStrings,
	},
	{
		rule:        "better-tailwindcss/enforce-consistent-variant-order",
		option:      tailwindThemesUnderStylesheetOption,
		stylesheets: tailwindStylesheets,
		files:       tailwindThemeFiles("'hover:sm:flex'"),
		judged:      tailwindThemeFile,
		edited:      tailwindThemeOfOtherStrings,
	},
	{
		rule:   "better-tailwindcss/enforce-shorthand-classes",
		option: tailwindThemesOption,
		files:  tailwindThemeFiles("'ps-4 pe-4'"),
		judged: tailwindThemeFile,
		edited: tailwindThemeOfOtherStrings,
	},
	{
		rule:   "better-tailwindcss/no-concatenated-classes",
		option: tailwindThemesOption,
		files:  tailwindThemeFiles("`px-${shop.length}`"),
		judged: tailwindThemeFile,
		edited: tailwindThemeOfOtherStrings,
	},
	{
		rule:        "better-tailwindcss/no-conflicting-classes",
		option:      tailwindThemesUnderStylesheetOption,
		stylesheets: tailwindStylesheets,
		files:       tailwindThemeFiles("'flex block'"),
		judged:      tailwindThemeFile,
		edited:      tailwindThemeOfOtherStrings,
	},
	{
		rule:   "better-tailwindcss/no-deprecated-classes",
		option: tailwindThemesOption,
		files:  tailwindThemeFiles("'flex-shrink-0'"),
		judged: tailwindThemeFile,
		edited: tailwindThemeOfOtherStrings,
	},
	{
		rule:   "better-tailwindcss/no-duplicate-classes",
		option: tailwindThemesOption,
		files:  tailwindThemeFiles("'flex flex'"),
		judged: tailwindThemeFile,
		edited: tailwindThemeOfOtherStrings,
	},
	{
		rule:        "better-tailwindcss/no-unknown-classes",
		option:      tailwindThemesUnderStylesheetOption,
		stylesheets: tailwindStylesheets,
		files:       tailwindThemeFiles("'flx'"),
		judged:      tailwindThemeFile,
		edited:      tailwindThemeOfOtherStrings,
	},
	{
		rule:   "better-tailwindcss/no-unnecessary-whitespace",
		option: tailwindThemesOption,
		files:  tailwindThemeFiles("'flex  items-center'"),
		judged: tailwindThemeFile,
		edited: tailwindThemeOfOtherStrings,
	},
	{
		rule:        "structure/tailwind-no-physical-direction",
		option:      tailwindThemesUnderStylesheetOption,
		stylesheets: tailwindStylesheets,
		files:       tailwindThemeFiles("'ml-4'"),
		judged:      tailwindThemeFile,
		edited:      tailwindThemeOfOtherStrings,
	},
}
