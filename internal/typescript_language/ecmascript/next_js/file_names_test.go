package next_js

import "testing"

// A project entry is told by its name and where it sits: at the project root or in the root's src folder, and
// nowhere deeper, where the same name is the project's own. Each entry starts the compilation Next runs it in, the
// browser's for instrumentation-client and the server's for the rest.
func TestProjectEntryAt(test *testing.T) {
	test.Parallel()

	cases := []struct {
		baseName string
		folders  []string
		want     ProjectEntry
	}{
		{"middleware", nil, ServerEntry},
		{"proxy", nil, ServerEntry},
		{"instrumentation", nil, ServerEntry},
		{"instrumentation-client", nil, BrowserEntry},
		{"middleware", []string{"src"}, ServerEntry},
		{"proxy", []string{"src"}, ServerEntry},
		{"instrumentation", []string{"src"}, ServerEntry},
		{"instrumentation-client", []string{"src"}, BrowserEntry},
		{"middleware", []string{"source", "modules"}, NoProjectEntry},
		{"middleware", []string{"src", "server"}, NoProjectEntry},
		{"middleware", []string{"app"}, NoProjectEntry},
		{"proxy", []string{"source", "network"}, NoProjectEntry},
		{"instrumentation-client", []string{"src", "client"}, NoProjectEntry},
		{"page", nil, NoProjectEntry},
		{"Middleware", nil, NoProjectEntry},
		{"Proxy", nil, NoProjectEntry},
	}
	for _, testCase := range cases {
		if got := ProjectEntryAt(testCase.baseName, testCase.folders); got != testCase.want {
			test.Errorf("ProjectEntryAt(%q, %q) = %v, want %v", testCase.baseName, testCase.folders, got,
				testCase.want)
		}
	}
}

// The name alone tells a project entry for a reader that doesn't ask where it sits, and a name that is no entry's
// stays no entry.
func TestIsProjectEntryName(test *testing.T) {
	test.Parallel()

	cases := []struct {
		baseName string
		want     bool
	}{
		{"middleware", true},
		{"proxy", true},
		{"instrumentation", true},
		{"instrumentation-client", true},
		{"page", false},
		{"next.config", false},
		{"Proxy", false},
		{"instrumentation-server", false},
	}
	for _, testCase := range cases {
		if got := IsProjectEntryName(testCase.baseName); got != testCase.want {
			test.Errorf("IsProjectEntryName(%q) = %v, want %v", testCase.baseName, got, testCase.want)
		}
	}
}
