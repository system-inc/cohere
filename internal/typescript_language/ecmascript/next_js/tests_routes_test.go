package next_js

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// A `tests` folder Next serves as a route is one below the app directory, outside every private folder, that holds a
// `page` or a `route`: www-connected-app's `app/(main-layout)/tests/`, holding `page.tsx` and `TestsPage.tsx`, is one.
// A tests folder inside a route folder, `checkout/tests/`, holds no page of its own, and stays a tests folder, as does
// one holding tests and no page, and one under a private folder whatever it holds. A `page` outside the app directory
// routes nothing, and `src/app` is the app directory only where `app` holds no file.
func TestATestsFolderHoldingAPageOrARouteIsARoute(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name      string
		fileNames []string
		want      []string
	}{
		{
			"www-connected-app's route",
			[]string{"/project/app/(main-layout)/tests/page.tsx", "/project/app/(main-layout)/tests/TestsPage.tsx"},
			[]string{"/app/(main-layout)/tests"},
		},
		{
			"a route handler",
			[]string{"/project/app/api/tests/route.ts"},
			[]string{"/app/api/tests"},
		},
		{
			"a tests folder inside a route folder",
			[]string{"/project/app/(main-layout)/checkout/page.tsx",
				"/project/app/(main-layout)/checkout/tests/Checkout.Test.tsx"},
			nil,
		},
		{
			"a tests folder with tests and no page",
			[]string{"/project/app/(app-layout)/chat/tests/ChatPage.WebBrowser.Test.tsx",
				"/project/app/(app-layout)/chat/page.tsx"},
			nil,
		},
		{
			"a page in a tests folder under a private folder",
			[]string{"/project/app/_components/media/tests/page.tsx"},
			nil,
		},
		{
			"a page in a tests folder outside the app directory",
			[]string{"/project/app/layout.tsx", "/project/source/tests/page.tsx"},
			nil,
		},
		{
			"src/app where app holds nothing",
			[]string{"/project/src/app/tests/page.tsx"},
			[]string{"/src/app/tests"},
		},
		{
			"a page named in no page extension",
			[]string{"/project/app/tests/page.mdx"},
			nil,
		},
	} {
		hasFileUnder := func(directory string) bool {
			return slices.ContainsFunc(row.fileNames, func(fileName string) bool {
				return strings.HasPrefix(fileName, directory)
			})
		}
		got := slices.Sorted(maps.Keys(TestsRoutes("/project", row.fileNames, hasFileUnder)))
		if !slices.Equal(got, row.want) {
			test.Errorf("%s: TestsRoutes = %v, want %v", row.name, got, row.want)
		}
	}
}
