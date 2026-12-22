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
}
