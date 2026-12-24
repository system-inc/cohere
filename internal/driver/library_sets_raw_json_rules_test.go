//go:build cohere_rules

package driver

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/settings/library_sets"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// Every library's set refuses `JSON.parse` and `JSON.stringify` in the library's own files, tests among them, and
// leaves nexus's NativeJson.ts alone, the one file that holds the platform's calls (#dqj94t9). Each run is over a small
// project whose Cohere.ts extends the set, with nexus's JSON modules where the library finds them: at its own root in
// nexus, and under libraries in the rest.
func TestEveryLibrarySetRefusesRawJsonOutsideItsHome(test *testing.T) {
	test.Parallel()
	const rule = "nexus/correctness-no-raw-json"
	for _, library := range library_sets.Libraries {
		test.Run(library.Name, func(test *testing.T) {
			test.Parallel()
			nexus := "libraries/nexus/"
			if library.SetName() == "cohere:system-inc/nexus" {
				nexus = ""
			}
			root := test.TempDir()
			writeTree(test, root, map[string]string{
				"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends":["` + library.SetName() + `"]}`),
				"tsconfig.json": `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",` +
					`"module":"esnext","moduleResolution":"bundler","types":[],` +
					`"paths":{"@nexus/*":["./` + nexus + `*"]}},"include":["**/*.ts"],"exclude":["Cohere.ts"]}`,
				nexus + "source/serialization/NativeJson.ts": "export const NativeJson = {\n    parse: JSON.parse,\n" +
					"    stringify: JSON.stringify,\n};\n",
				nexus + "source/serialization/Json.ts": "import { NativeJson } from './NativeJson';\n\n" +
					"export const Json = {\n    deserialize: (text: string): unknown => NativeJson.parse(text),\n" +
					"    serialize: (value: unknown): string => NativeJson.stringify(value),\n};\n",
				"source/order/Read.ts": "export function read(text: string): unknown {\n" +
					"    return JSON.parse(text);\n}\n",
				"source/order/Write.ts": "export function write(value: unknown): string {\n" +
					"    return JSON.stringify(value);\n}\n",
				"source/order/Read.Test.ts": "import { read } from './Read';\n\n" +
					"export const same = read('1') === JSON.parse('1');\n",
			})
			output, _ := runInProcess(test, root, nil, "--no-fix", "--no-cache", "--no-format", "--json")
			reported := []string{}
			for _, finding := range ruleFindingsIn(test, root, output, rule) {
				reported = append(reported, finding.Path)
			}
			slices.Sort(reported)
			want := []string{"source/order/Read.Test.ts", "source/order/Read.ts", "source/order/Write.ts"}
			if !slices.Equal(reported, want) {
				test.Errorf("under %s, %s reports %q, want %q\n%s", library.SetName(), rule, reported, want, output)
			}
		})
	}
}
