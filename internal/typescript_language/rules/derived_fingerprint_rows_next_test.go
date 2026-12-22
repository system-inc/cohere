package rules

// fingerprintRowNavigation is an anchor to the route a page at /about would define.
const fingerprintRowNavigation = "export const Navigation = () => <a href=\"/about\">About</a>;\n"

// nextFingerprintRows are the rows of Next's derived rules.
var nextFingerprintRows = []fingerprintRow{
	{
		rule:   "@next/next/no-html-link-for-pages",
		data:   "a page in the pages directory",
		files:  map[string]string{"pages/index.tsx": "export {};\n"},
		judged: "components/Navigation.tsx",
		source: fingerprintRowNavigation,
		edit:   writing("pages/about.tsx", "export {};\n"),
	},
	{
		rule:   "@next/next/no-html-link-for-pages",
		data:   "a page in the app directory",
		files:  map[string]string{"app/page.tsx": "export {};\n"},
		judged: "components/Navigation.tsx",
		source: fingerprintRowNavigation,
		// A dynamic segment, since a static app route never matches: an href gains a trailing slash, and an app
		// route has none, as upstream reads them.
		edit: writing("app/[slug]/page.tsx", "export {};\n"),
	},
	{
		// Aside.tsx is the root's and walked first, so the root asks for its fingerprint first.
		rule: "@next/next/no-html-link-for-pages",
		data: "a page of a nested repository whose option reads as the root's does",
		files: map[string]string{
			"Aside.tsx":                         fingerprintRowValue,
			"site-pages/home.tsx":               "export {};\n",
			"projects/shop/site-pages/home.tsx": "export {};\n",
		},
		judged: "projects/shop/Navigation.tsx",
		source: "export const Navigation = () => <a href=\"/cart\">Cart</a>;\n",
		option: `"site-pages"`,
		nested: "projects/shop",
		edit:   writing("projects/shop/site-pages/cart.tsx", "export {};\n"),
	},
	{
		// The configuration includes no JSX file, so the page is on disk and in no program.
		rule:   "@next/next/no-html-link-for-pages",
		data:   "a page the tsconfig leaves out",
		files:  map[string]string{"app/page.tsx": "export {};\n"},
		judged: "components/Navigation.tsx",
		source: fingerprintRowNavigation,
		edit:   writing("app/[slug]/page.jsx", "export {};\n"),
	},
}
