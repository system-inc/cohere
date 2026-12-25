//go:build cohere_rules

package driver

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// no-misused-promises says a loss once, at the function handed on, and leaves the one around it alone (#x2ds211). A
// comment that silences the line of the first is somebody's answer to it, so the second stays quiet with it. With no
// comment that line is reported, or a rule that never reached the file would pass.
func TestASilencedFunctionHandedOnLeavesTheOneAroundItQuiet(test *testing.T) {
	test.Parallel()
	const misused = "@typescript-eslint/no-misused-promises"
	program := func(comment string) string {
		return "declare const orders: string[];\n" +
			"declare function send(order: string): Promise<void>;\n\n" +
			"setInterval(async () => {\n    try {\n" + comment +
			"        orders.forEach(async (order) => {\n            await send(order);\n        });\n" +
			"    } catch (error) {\n        console.error(error);\n    }\n}, 1000);\n\nexport { orders };\n"
	}
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
		`"lib":["ES2022","DOM"],"types":[],"module":"esnext","moduleResolution":"bundler"},"include":["source"]}`)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"rules": {"`+misused+`": "error"}}`))
	fixture.write("source/Said.ts", program(""))
	fixture.write("source/Silenced.ts",
		program("        // cohere-disable-next-line "+misused+" -- the queue tells of what fails\n"))
	fixture.commit()
	output, _ := fixture.run(false, "--no-fix")
	var found []string
	for _, line := range strings.Split(librarySetsFindings(output), "\n") {
		if place, _, isFinding := strings.Cut(line, " - "); isFinding && strings.Contains(line, misused) {
			found = append(found, place[strings.LastIndex(place, "/")+1:])
		}
	}
	if want := []string{"Said.ts:6:24"}; !slices.Equal(found, want) {
		test.Errorf("no-misused-promises reported at %v, want %v:\n%s", found, want, output)
	}
}
