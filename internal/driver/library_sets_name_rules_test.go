//go:build cohere_rules

package driver

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/settings/library_sets"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// Every library's set holds the library's own files, tests among them, to the names of its booleans and of its numbers
// of time (#gevw4cs). Each run is over a small project whose Cohere.ts extends the set alone, with a file whose names
// are right beside the ones whose names aren't.
func TestEveryLibrarySetJudgesBooleanAndTimeNames(test *testing.T) {
	test.Parallel()
	for _, library := range library_sets.Libraries {
		test.Run(library.SetName(), func(test *testing.T) {
			test.Parallel()
			root := test.TempDir()
			writeTree(test, root, map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends":["` + library.SetName() + `"]}`),
				"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",` +
					`"module":"esnext","moduleResolution":"bundler","types":[]},` +
					`"include":["**/*.ts"],"exclude":["Cohere.ts"]}`,
				"source/order/Order.ts": "export interface OrderInterface {\n" +
					"    readonly paid: boolean;\n    readonly timeout: number;\n}\n",
				"source/order/Order.Test.ts": "export interface OrderCaseInterface {\n" +
					"    readonly open: boolean;\n    readonly delay: number;\n}\n",
				"source/order/Parcel.ts": "export interface ParcelInterface {\n" +
					"    readonly isPaid: boolean;\n    readonly timeoutInMilliseconds: number;\n}\n",
			})
			output, _ := runInProcess(test, root, nil, "--no-fix", "--no-cache", "--no-format", "--json")
			want := []string{"source/order/Order.Test.ts", "source/order/Order.ts"}
			for _, rule := range []string{
				"nexus/consistency-require-boolean-name",
				"nexus/consistency-require-time-unit",
			} {
				test.Run(rule, func(test *testing.T) {
					test.Parallel()
					reported := []string{}
					for _, finding := range ruleFindingsIn(test, root, output, rule) {
						reported = append(reported, finding.Path)
					}
					slices.Sort(reported)
					if !slices.Equal(reported, want) {
						test.Errorf("under %s, %s reports %q, want %q\n%s", library.SetName(), rule, reported, want,
							output)
					}
				})
			}
		})
	}
}
