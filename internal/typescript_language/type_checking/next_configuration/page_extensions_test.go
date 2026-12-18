package next_configuration

import (
	"slices"
	"testing"
)

func TestPageExtensionsOf(test *testing.T) {
	test.Parallel()
	defaults := []string{"tsx", "ts", "jsx", "js"}
	cases := []struct {
		name       string
		fileName   string
		text       string
		want       []string
		wantUnread bool
	}{
		{"none set", "next.config.ts", "export default {};\n", defaults, false},
		{"an array literal", "next.config.ts", "export default { pageExtensions: ['tsx', 'mdx'] };\n",
			[]string{"tsx", "mdx"}, false},
		{"through satisfies and a const", "next.config.ts",
			"const configuration = { pageExtensions: ['page.tsx'] } satisfies Config;\nexport default configuration;\n",
			[]string{"page.tsx"}, false},
		{"module.exports", "next.config.js", "module.exports = { pageExtensions: [`ts`] };\n", []string{"ts"}, false},
		{"a call around the object", "next.config.mjs", "export default withMdx({ pageExtensions: ['mdx'] });\n",
			defaults, true},
		{"a spread", "next.config.ts", "export default { ...base, pageExtensions: ['mdx'] };\n", defaults, true},
		{"a computed array", "next.config.ts", "export default { pageExtensions: extensions };\n", defaults, true},
		{"an element that is no literal", "next.config.ts", "export default { pageExtensions: [extension] };\n",
			defaults, true},
	}
	for _, each := range cases {
		readFile := func(path string) (string, bool) {
			if path == "/p/"+each.fileName {
				return each.text, true
			}
			return "", false
		}
		got, unread := PageExtensionsOf(readFile, "/p")
		if !slices.Equal(got, each.want) || (unread != "") != each.wantUnread {
			test.Errorf("%s: got %q unread %q, want %q, unread %v", each.name, got, unread, each.want, each.wantUnread)
		}
	}
	if got, unread := PageExtensionsOf(func(string) (string, bool) { return "", false }, "/p"); unread != "" ||
		!slices.Equal(got, defaults) {
		test.Errorf("no next.config: got %q unread %q, want the defaults", got, unread)
	}
}
