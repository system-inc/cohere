package rules

// reactShapesClaimRows are the React plugin's rows. An imported name resolves to its import in the judged file, so
// the rules that read a `const`'s initializer reach another file's only through a script's global.
var reactShapesClaimRows = []shapesClaimRow{
	// A `displayName` written on `parts.Card` names the component there when the member is this file's own, which turns
	// on what the function that made `parts` returns.
	{
		rule: "react/display-name",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Parts.ts": "export const shop = 'corner';\n// Hands a page's parts back as they are.\n" +
				"export function define<Parts>(parts: Parts): Parts {\n\treturn parts;\n}\n",
			"Page.tsx": "import { memo } from 'react';\nimport { define } from './Parts';\n" +
				"export const parts = define({ Card: memo(() => <div />) });\nparts.Card.displayName = 'Card';\n",
		},
		judged: "Page.tsx",
		edited: map[string]string{
			"Parts.ts": "export const shop = 'corner';\n" +
				"export interface PartsInterface {\n\tCard: { displayName?: string };\n}\n" +
				"export function define(parts: PartsInterface): PartsInterface {\n\treturn parts;\n}\n",
		},
	},
	// A frame from another origin is held to less, and the address is read off the `const` it names.
	{
		rule: "react/iframe-missing-sandbox",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Embed.ts": "// The film on the front page.\ndeclare const film: string;\n" +
				"const embedUrl = `https://www.youtube.com/embed/${film}`;\n",
			"Page.tsx": "export const page = (\n" +
				"\t<iframe src={embedUrl} sandbox=\"allow-scripts allow-same-origin\" />\n);\n",
		},
		judged: "Page.tsx",
		edited: map[string]string{
			"Embed.ts": "declare const film: string;\nconst embedUrl = `/embed/${film}`;\n",
		},
	},
	{
		rule: "react/jsx-fragments",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Fragment.ts": "// Groups without an element.\n" +
				"declare const React: { Fragment: () => null; Suspense: () => null };\n" +
				"const Fragment = React.Fragment;\n",
			"Page.tsx": "export const page = (\n\t<Fragment>\n\t\t<li />\n\t</Fragment>\n);\n",
		},
		judged: "Page.tsx",
		edited: map[string]string{
			"Fragment.ts": "declare const React: { Fragment: () => null; Suspense: () => null };\n" +
				"const Fragment = React.Suspense;\n",
		},
	},
	// The class behind `Widgets.Card` is read where it is declared, for what it extends.
	{
		rule: "react/static-property-placement",
		files: map[string]string{
			"Widgets.ts": "// What the shop's pages are built of.\nimport * as React from 'react';\n" +
				"export class Card extends React.Component {}\n",
			"Page.ts": "import * as Widgets from './Widgets';\nWidgets.Card.propTypes = {};\n",
		},
		judged: "Page.ts",
		edited: map[string]string{
			"Widgets.ts": "class Layout {}\nexport class Card extends Layout {}\n",
		},
	},
	{
		rule: "react/style-prop-object",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Style.ts":      "// How a card looks.\nconst cardStyle = 'color: red';\n",
			"Page.tsx":      "export const page = <div style={cardStyle} />;\n",
		},
		judged: "Page.tsx",
		edited: map[string]string{"Style.ts": "const cardStyle = { color: 'red' };\n"},
	},
	// The properties a page spreads are read off the `const` they name, for whether they hold children.
	{
		rule: "react/no-danger-with-children",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Card.ts": "declare const shop: string;\n// What every card is given.\n" +
				"const cardProperties = { children: 'Cart' };\n",
			"Page.tsx": "export const card = (\n" +
				"\t<div {...cardProperties} dangerouslySetInnerHTML={{ __html: 'Cart' }} />\n);\n",
		},
		judged: "Page.tsx",
		edited: map[string]string{
			"Card.ts": "declare const shop: string;\nconst cardProperties = { title: 'Cart' };\n",
		},
	},
	// A `useMemo` nothing imports is React's unless the program declares its own, as a script in another file can.
	{
		rule: "react-hooks/use-memo",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Memo.ts": "declare const shop: string;\n// The shop's own, which may wait.\n" +
				"declare function useMemo(make: () => unknown, held: readonly unknown[]): unknown;\n",
			"Page.tsx": "export function Page() {\n\tconst size = useMemo(async () => 1, []);\n" +
				"\treturn <div>{size}</div>;\n}\n",
		},
		judged: "Page.tsx",
		edited: map[string]string{"Memo.ts": "declare const shop: string;\n"},
	},
	// A function is a component when what it returns is made by React's `createElement`, which a script in another file
	// can take from React.
	{
		rule: "react/boolean-prop-naming",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Element.ts": "declare const React: { createElement: (tag: string) => unknown };\n" +
				"// How the shop's pages make an element.\nconst createElement = React.createElement;\n",
			"Page.tsx": "interface PageProperties {\n\topen: boolean;\n}\n" +
				"export function Page(properties: PageProperties) {\n\tvoid properties;\n" +
				"\treturn createElement('div');\n}\n",
		},
		judged: "Page.tsx",
		option: `{ "rule": "^(is|has)[A-Z]" }`,
		edited: map[string]string{
			"Element.ts": "declare function createElement(tag: string): unknown;\n",
		},
	},
}
