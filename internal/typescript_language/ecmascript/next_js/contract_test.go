package next_js

import "testing"

// The five phi web routes that lost prerendering are the first rows, by their real paths, because
// they are the files this helper exists for.
func TestIsRouteContractExport(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name     string
		filePath string
		export   string
		want     bool
	}{
		{
			"a dynamic blog page",
			"/www-phi-health/app/(main-layout)/blog/[slugWithId]/page.tsx",
			"generateStaticParams",
			true,
		},
		{
			"a catch-all inside route groups",
			"/www-phi-health/app/(main-layout)/(shop)/shop/(products)/axis/[[...variant]]/page.tsx",
			"generateStaticParams",
			true,
		},
		{
			"the near miss is not the contract",
			"/www-phi-health/app/(main-layout)/blog/[slugWithId]/page.tsx",
			"generateStaticParameters",
			false,
		},

		{"segment configuration on a layout", "/repository/app/layout.tsx", "revalidate", true},
		{"the abbreviation gate's trap", "/repository/app/api/report/route.ts", "maxDuration", true},
		{"page metadata", "/repository/src/app/page.jsx", "generateMetadata", true},
		{"an http method on a route", "/repository/app/api/route.ts", "POST", true},
		// A page has no http methods and a route has no metadata, which is the types plugin's two arms.
		{"an http method on a page is not read", "/repository/app/page.tsx", "POST", false},
		{"metadata on a route is not read", "/repository/app/api/route.ts", "metadata", false},
		{"image metadata", "/repository/app/opengraph-image.tsx", "alt", true},
		{"a numbered image metadata file", "/repository/app/blog/icon2.tsx", "size", true},
		{"sitemaps", "/repository/app/sitemap.ts", "generateSitemaps", true},
		{"robots takes segment configuration only", "/repository/app/robots.ts", "generateSitemaps", false},
		// Read from the installed build: 16.2 dropped this one, and still reads the two that replaced it.
		{"a name the installed build no longer reads", "/repository/app/page.tsx", "experimental_ppr", false},
		{"its replacement", "/repository/app/page.tsx", "unstable_instant", true},

		// The `app` test is a segment test, unlike IsInApplicationDirectory's substring test, so a
		// checkout whose name ends in the word does not make every file in it a route.
		{"a checkout named for the word", "/www-connected-app/source/page.tsx", "revalidate", false},
		{"no app directory at all", "/repository/pages/index.tsx", "revalidate", false},
		{"a template exports only default", "/repository/app/template.tsx", "revalidate", false},
		{"a page with no module extension", "/repository/app/page.mdx", "revalidate", false},
		{"a file named app", "/repository/app", "revalidate", false},
		{"an empty path", "", "revalidate", false},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if got := IsRouteContractExport(testCase.filePath, testCase.export); got != testCase.want {
				test.Errorf(
					"IsRouteContractExport(%q, %q) = %v, want %v",
					testCase.filePath,
					testCase.export,
					got,
					testCase.want,
				)
			}
		})
	}
}

func TestIsRouteHandlerFile(test *testing.T) {
	test.Parallel()
	cases := []struct {
		appDirectory   string
		filePath       string
		pageExtensions []string
		want           bool
	}{
		{"/p/app", "/p/app/route.ts", DefaultPageExtensions, true},
		{"/p/app", "/p/app/api/x/route.tsx", DefaultPageExtensions, true},
		{"/p/src/app", "/p/src/app/api/route.js", DefaultPageExtensions, true},
		{"/p/app", "/p/src/app/api/route.ts", DefaultPageExtensions, false},
		{"/p/app", "/p/app/page.tsx", DefaultPageExtensions, false},
		{"/p/app", "/p/app/sitemap.ts", DefaultPageExtensions, false},
		{"/p/app", "/p/app/route.json", DefaultPageExtensions, false},
		{"/p/app", "/p/lib/route.ts", DefaultPageExtensions, false},
		{"/p/app", "/p/app/api/myroute.ts", DefaultPageExtensions, false},
		// A private folder, any directory segment below the app directory opening with `_`, is not routed.
		{"/p/app", "/p/app/_internal/route.ts", DefaultPageExtensions, false},
		{"/p/app", "/p/app/api/_parts/x/route.ts", DefaultPageExtensions, false},
		{"/p/app", "/p/app/api/x_/route.ts", DefaultPageExtensions, true},
		{"/p/app", "/p/app/api/_route.ts", DefaultPageExtensions, false},
		// The project's pageExtensions, not the defaults, say which extensions make a route handler.
		{"/p/app", "/p/app/api/route.mdx", []string{"mdx", "ts"}, true},
		{"/p/app", "/p/app/api/route.tsx", []string{"mdx", "ts"}, false},
		{"/p/app", "/p/app/api/route.page.ts", []string{"ts", "page.ts"}, true},
		{"/p/app", "/p/app/api/route.page.ts", []string{"page.ts"}, true},
	}
	for _, each := range cases {
		if got := IsRouteHandlerFile(each.appDirectory, each.filePath, each.pageExtensions); got != each.want {
			test.Errorf("IsRouteHandlerFile(%q, %q, %q) = %v, want %v", each.appDirectory, each.filePath,
				each.pageExtensions, got, each.want)
		}
	}
	if got := AppDirectoryOf("/p", func(directory string) bool { return directory == "/p/app/" }); got != "/p/app" {
		test.Errorf("the app directory with a root app is %q", got)
	}
	if got := AppDirectoryOf("/p", func(string) bool { return false }); got != "/p/src/app" {
		test.Errorf("the app directory with none is %q", got)
	}
}

func TestIsRenderedFile(test *testing.T) {
	test.Parallel()
	cases := []struct {
		filePath       string
		pageExtensions []string
		want           bool
	}{
		{"/p/app/page.tsx", DefaultPageExtensions, true},
		{"/p/app/shop/[id]/layout.js", DefaultPageExtensions, true},
		{"/p/app/template.ts", DefaultPageExtensions, true},
		{"/p/app/error.tsx", DefaultPageExtensions, true},
		{"/p/app/not-found.tsx", DefaultPageExtensions, true},
		{"/p/app/global-error.tsx", DefaultPageExtensions, true},
		{"/p/app/route.ts", DefaultPageExtensions, false},
		{"/p/app/sitemap.ts", DefaultPageExtensions, false},
		{"/p/app/_parts/page.tsx", DefaultPageExtensions, false},
		{"/p/app/page.json", DefaultPageExtensions, false},
		{"/p/lib/page.tsx", DefaultPageExtensions, false},
		{"/p/app/page.mdx", DefaultPageExtensions, false},
		{"/p/app/page.mdx", []string{"mdx"}, true},
		{"/p/app/page.tsx", []string{"mdx"}, false},
	}
	for _, each := range cases {
		if got := IsRenderedFile("/p/app", each.filePath, each.pageExtensions); got != each.want {
			test.Errorf("IsRenderedFile(%q, %q) = %v, want %v", each.filePath, each.pageExtensions, got, each.want)
		}
	}
}

func TestIsPagesRouterPage(test *testing.T) {
	test.Parallel()
	cases := []struct {
		filePath       string
		pageExtensions []string
		want           bool
	}{
		{"/p/pages/index.tsx", DefaultPageExtensions, true},
		{"/p/pages/blog/[slug].js", DefaultPageExtensions, true},
		{"/p/pages/_app.tsx", DefaultPageExtensions, true},
		{"/p/pages/_document.tsx", DefaultPageExtensions, true},
		{"/p/pages/_error.tsx", DefaultPageExtensions, true},
		{"/p/pages/api/hello.ts", DefaultPageExtensions, false},
		{"/p/pages/blog/api/x.ts", DefaultPageExtensions, true},
		{"/p/pages/_parts/index.tsx", DefaultPageExtensions, false},
		{"/p/pages/index.json", DefaultPageExtensions, false},
		{"/p/pages/index.mdx", []string{"mdx"}, true},
		{"/p/src/pages/index.tsx", DefaultPageExtensions, false},
		{"/p/lib/index.tsx", DefaultPageExtensions, false},
	}
	for _, each := range cases {
		if got := IsPagesRouterPage("/p/pages", each.filePath, each.pageExtensions); got != each.want {
			test.Errorf("IsPagesRouterPage(%q, %q) = %v, want %v", each.filePath, each.pageExtensions, got, each.want)
		}
	}
	rootPages := func(directory string) bool { return directory == "/p/pages" }
	if got := PagesDirectoryOf("/p", rootPages); got != "/p/pages" {
		test.Errorf("the pages directory with a root pages is %q", got)
	}
	if got := PagesDirectoryOf("/p", func(string) bool { return false }); got != "/p/src/pages" {
		test.Errorf("the pages directory with none is %q", got)
	}
}
