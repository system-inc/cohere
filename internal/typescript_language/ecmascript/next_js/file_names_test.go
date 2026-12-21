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

// A route module of its own is a route handler, global-error or a metadata route, an image with its one digit among
// them, and never a file Next renders inside a layout.
func TestIsOwnRouteModule(test *testing.T) {
	test.Parallel()

	cases := []struct {
		baseName string
		want     bool
	}{
		{"route", true},
		{"global-error", true},
		{"sitemap", true},
		{"robots", true},
		{"manifest", true},
		{"icon", true},
		{"icon1", true},
		{"apple-icon", true},
		{"opengraph-image", true},
		{"twitter-image2", true},
		{"icon12", false},
		{"layout", false},
		{"page", false},
		{"template", false},
		{"not-found", false},
		{"error", false},
		{"loading", false},
		{"middleware", false},
	}
	for _, testCase := range cases {
		if got := IsOwnRouteModule(testCase.baseName); got != testCase.want {
			test.Errorf("IsOwnRouteModule(%q) = %v, want %v", testCase.baseName, got, testCase.want)
		}
	}
}

// Middleware and proxy run before a request reaches a route; instrumentation and the browser's entry don't.
func TestIsRequestEntryName(test *testing.T) {
	test.Parallel()

	cases := []struct {
		baseName string
		want     bool
	}{
		{"middleware", true},
		{"proxy", true},
		{"instrumentation", false},
		{"instrumentation-client", false},
		{"route", false},
	}
	for _, testCase := range cases {
		if got := IsRequestEntryName(testCase.baseName); got != testCase.want {
			test.Errorf("IsRequestEntryName(%q) = %v, want %v", testCase.baseName, got, testCase.want)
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
