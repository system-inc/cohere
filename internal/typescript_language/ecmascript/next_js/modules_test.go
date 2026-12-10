package next_js

import "testing"

// Next's package is `next` and every path into it, and never another package whose name opens with the same letters.
func TestIsNextModuleSpecifier(test *testing.T) {
	test.Parallel()

	cases := []struct {
		module string
		want   bool
	}{
		{"next", true},
		{"next/navigation", true},
		{"next/server", true},
		{"next-auth", false},
		{"nextra", false},
		{"@next/font", false},
		{"./next", false},
		{"", false},
	}
	for _, testCase := range cases {
		if got := IsNextModuleSpecifier(testCase.module); got != testCase.want {
			test.Errorf("IsNextModuleSpecifier(%q) = %v, want %v", testCase.module, got, testCase.want)
		}
	}
}
