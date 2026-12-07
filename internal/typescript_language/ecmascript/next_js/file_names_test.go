package next_js

import "testing"

// A project entry is told by its name and where it sits: at the project root or in the root's src folder, and
// nowhere deeper, where the same name is the project's own.
func TestIsProjectEntryFile(test *testing.T) {
	test.Parallel()

	cases := []struct {
		baseName string
		folders  []string
		want     bool
	}{
		{"middleware", nil, true},
		{"instrumentation", nil, true},
		{"middleware", []string{"src"}, true},
		{"instrumentation", []string{"src"}, true},
		{"middleware", []string{"source", "modules"}, false},
		{"middleware", []string{"src", "server"}, false},
		{"middleware", []string{"app"}, false},
		{"page", nil, false},
		{"Middleware", nil, false},
	}
	for _, testCase := range cases {
		if got := IsProjectEntryFile(testCase.baseName, testCase.folders); got != testCase.want {
			test.Errorf("IsProjectEntryFile(%q, %q) = %v, want %v", testCase.baseName, testCase.folders, got,
				testCase.want)
		}
	}
}
