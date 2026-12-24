package module_roots

import "testing"

// TestSetSparesFrameworkFiles is the half that proves the root set declines. Every path here is
// alive by convention with no import statement anywhere in the tree, and reporting one would be the
// failure that gets the unused report closed and never reopened.
func TestSetSparesFrameworkFiles(test *testing.T) {
	test.Parallel()
	roots := &Set{dynamicImportDirectories: []string{"/translations/"}}

	for _, testCase := range []struct {
		name string
		path string
		want Reason
	}{
		{"app router page", "/repo/app/os/page.tsx", ReasonNextAppRoute},
		{"app router route handler", "/repo/app/api/tasks/route.ts", ReasonNextAppRoute},
		{"app router layout", "/repo/app/layout.tsx", ReasonNextAppRoute},
		{"app router error", "/repo/app/error.tsx", ReasonNextAppRoute},
		{"app router not-found", "/repo/app/not-found.tsx", ReasonNextAppRoute},
		{"nested project app router", "/repo/projects/www-ahra-ai/app/page.tsx", ReasonNextAppRoute},
		{"pages directory route", "/repo/pages/about.tsx", ReasonNextPagesRoute},
		{"next config", "/repo/next.config.ts", ReasonBuildConfiguration},
		{"open next config", "/repo/open-next.config.ts", ReasonBuildConfiguration},
		{"instrumentation", "/repo/instrumentation.ts", ReasonBuildConfiguration},
		{"middleware", "/repo/middleware.ts", ReasonBuildConfiguration},
		{"proxy", "/repo/proxy.ts", ReasonBuildConfiguration},
		{"proxy in src", "/repo/src/proxy.ts", ReasonBuildConfiguration},
		{"instrumentation-client", "/repo/instrumentation-client.ts", ReasonBuildConfiguration},
		{"nested project proxy", "/repo/projects/www-ahra-ai/proxy.ts", ReasonBuildConfiguration},
		{"project", "/repo/Project.tsx", ReasonBuildConfiguration},
		{"tailwind", "/repo/Tailwind.ts", ReasonBuildConfiguration},
		{"lint configuration loaded by eslint", "/repo/LintConfiguration.ts", ReasonBuildConfiguration},
		{"declaration file", "/repo/next-env.d.ts", ReasonDeclaration},
		{"global declarations", "/repo/libraries/structure/GlobalDeclarations.d.ts", ReasonDeclaration},
		{"test file", "/repo/modules/Thing.Test.ts", ReasonTest},
		{"tsx test file", "/repo/modules/Thing.Test.tsx", ReasonTest},
		{"adamic test file", "/repo/modules/Thing.Test.a", ReasonTest},
		{
			"dynamically imported locale",
			"/repo/libraries/structure/source/localization/translations/de.ts",
			ReasonDynamicImportTarget,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			isRoot, reason := roots.IsRoot(testCase.path)
			if !isRoot {
				test.Fatalf("%s was not spared, so a live file would be reported as unused", testCase.path)
			}
			if reason != testCase.want {
				test.Fatalf("spared for %q, want %q", reason, testCase.want)
			}
		})
	}
}

// TestSetDoesNotSpareOrdinaryFiles is the half that proves the root set can still report. A root
// set that spares everything is indistinguishable from a broken analysis, and it produces exactly
// the clean-looking empty report this project exists to make impossible.
func TestSetDoesNotSpareOrdinaryFiles(test *testing.T) {
	test.Parallel()
	roots := &Set{dynamicImportDirectories: []string{"/translations/"}}

	for _, path := range []string{
		"/repo/libraries/structure/source/utilities/Strings.ts",
		"/repo/app/(shop-layout)/_components/profile/ShopProfilePage.tsx",
		"/repo/modules/orders/OrdersCommandLineInterface.ts",
		// A private component parked under pages/ is not a route, so it stays reportable.
		"/repo/pages/_components/Widget.tsx",
		// Named like a route but not in a route directory.
		"/repo/modules/errors/error.ts",
		// A near-miss on the marker word, which must not be read as a convention.
		"/repo/modules/apple/Pages.ts",
		// No Structure project keeps these names at its root, so sparing one would only hide a stale
		// file nobody deleted.
		"/repo/ProjectSettings.tsx",
		"/repo/TailwindConfiguration.ts",
		// Nothing loads ProjectRoot.ts by its name: the product imports it, or only tests do.
		"/repo/ProjectRoot.ts",
		// Next reads its entries by their exact names, so a name beside one is the project's own.
		"/repo/Proxy.ts",
		"/repo/proxy-server.ts",
		"/repo/instrumentation-server.ts",
		// Structure's own theme module keeps the old name, and the root Tailwind.ts imports it, so it
		// is judged by its importers like any other module.
		"/repo/libraries/structure/source/theme/TailwindConfiguration.ts",
		// A test is test_material.IsTestFile's: a `.spec` name and a test's helper, `.test.` in the
		// middle of its name, are modules a runner never loads by glob.
		"/repo/modules/Thing.spec.tsx",
		"/repo/modules/Thing.spec.ts",
		"/repo/modules/Thing.test.helpers.ts",
	} {
		test.Run(path, func(test *testing.T) {
			test.Parallel()
			if isRoot, reason := roots.IsRoot(path); isRoot {
				test.Fatalf("%s was spared as %q, so a genuine finding would be hidden", path, reason)
			}
		})
	}
}

// TestSetReadsFoldersFromTheProjectRoot holds the folder conventions to the path from the project root (#cqzwpnc). A
// project checked out under a folder named app, pages or translations spares none of its ordinary files for it, as a
// plain root spares none, and its own app folder's page is spared under either.
func TestSetReadsFoldersFromTheProjectRoot(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		fromRoot string
		want     bool
	}{
		{"/source/error.ts", false},
		{"/source/Thing.ts", false},
		{"/app/page.tsx", true},
		{"/pages/about.tsx", true},
		{"/source/translations/de.ts", true},
	} {
		for _, projectRoot := range []string{
			"/work/project",
			"/work/app/project",
			"/work/pages/project",
			"/work/translations/project",
		} {
			roots := &Set{projectRoot: projectRoot, dynamicImportDirectories: []string{"/translations/"}}
			if isRoot, reason := roots.IsRoot(projectRoot + testCase.fromRoot); isRoot != testCase.want {
				test.Errorf("%s under %s: spared %t (%q), want %t", testCase.fromRoot, projectRoot, isRoot, reason,
					testCase.want)
			}
		}
	}
}
