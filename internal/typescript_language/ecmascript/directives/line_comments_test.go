package directives

import "testing"

// Each comment is one its tool reads, or one that is a little off what the tool reads (#nhsgb9r).
func TestIsReadAsALineComment(test *testing.T) {
	test.Parallel()
	for commentText, want := range map[string]bool{
		"//! Name 1.0":  true,
		"//!":           true,
		"// ! Name 1.0": false,
		"/*! Name */":   false,

		"// region Words":               true,
		"//region":                      true,
		"// endregion":                  true,
		"// #region Words":              true,
		"//\t#endregion":                true,
		"// region names are sorted":    true,
		"// regional sales":             false,
		"// Region names are sorted":    false,
		"// the region ends here":       false,
		"// endregional":                false,
		"/* region Words */":            false,
		"/// region names in three":     false,
		"// istanbul ignore next":       true,
		"// cohere-format-ignore":       true,
		"// prettier-ignore":            false,
		"// biome-ignore lint: why":     false,
		"// tslint:disable-next-line":   true,
		"// # a heading, not a region":  false,
		"// words that end in #region ": false,

		"//# sourceMappingURL=Thing.js.map":  true,
		"//@ sourceMappingURL=Thing.js.map":  true,
		"//# sourceMappingURL=":              false,
		"// # sourceMappingURL=Thing.js.map": false,
		"// sourceMappingURL=Thing.js.map":   false,

		`/// <amd-module name="Thing" />`:            true,
		`///<amd-module />`:                          true,
		`/// <amd-dependency path="Thing" />`:        true,
		`// <amd-module name="Thing" />`:             false,
		`/// <amd-module name="Thing">`:              false,
		`/// <amd-modules name="Thing" />`:           false,
		`/// words about <amd-module name="Thing"/>`: false,

		"// deno-lint-ignore no-explicit-any":     true,
		"//deno-lint-ignore":                      true,
		"// deno-lint-ignore-file":                true,
		"// deno-lint-ignore-file no-empty":       true,
		"// deno-lint-ignored by nobody":          false,
		"// deno-lint-ignore-files":               false,
		"// see deno-lint-ignore no-explicit-any": false,
	} {
		if got := IsReadAsALineComment(commentText); got != want {
			test.Errorf("%q is read: %v, want %v", commentText, got, want)
		}
	}
}
