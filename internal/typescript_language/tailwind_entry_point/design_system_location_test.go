package tailwind_entry_point

import "testing"

// TestFindPathRecursiveIsUpstreamsSearch pins the port of async-utils/fs.js: the path against start,
// then the same file name a directory up, stopping at the filesystem root or once the directory
// searched is cwd.
func TestFindPathRecursiveIsUpstreamsSearch(test *testing.T) {
	test.Parallel()
	present := map[string]bool{
		"/repo/styles/theme.css":   true,
		"/repo/theme.css":          true,
		"/outside/brand.css":       true,
		"/repo/packages/web/a.css": true,
	}
	exists := func(path string) bool { return present[path] }
	testCases := []struct {
		name, cwd, entry, want string
	}{
		{"found where written", "/repo", "styles/theme.css", "/repo/styles/theme.css"},
		{"found one directory up, keeping the name", "/repo", "missing/theme.css", "/repo/theme.css"},
		{"not searched above cwd", "/repo/packages", "x/brand.css", ""},
		{"an absolute path stands", "/repo", "/outside/brand.css", "/outside/brand.css"},
		{"nested", "/repo/packages/web", "a.css", "/repo/packages/web/a.css"},
	}
	for _, testCase := range testCases {
		if got := findPathRecursive(testCase.cwd, testCase.cwd, testCase.entry, exists); got != testCase.want {
			test.Errorf("%s: found %q, want %q", testCase.name, got, testCase.want)
		}
	}
}
