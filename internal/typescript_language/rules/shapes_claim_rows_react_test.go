package rules

// reactShapesClaimRows are the React plugin's rows. An imported name resolves to its import in the judged file, so
// the rules that read a `const`'s initializer reach another file's only through a script's global.
var reactShapesClaimRows = []shapesClaimRow{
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
}
