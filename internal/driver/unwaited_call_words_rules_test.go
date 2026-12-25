//go:build cohere_rules

package driver

import (
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// no-floating-promises tells whoever has thought of what can go wrong to write `void pay();`, and to write
// `await pay();` where that can be (#qfr228d). Whoever does is done: no rule reports either line, in any set that has
// the rule. The line with neither is reported, or a set that never reached the file would pass.
func TestWhatIsWrittenForAnUnwaitedCallIsReportedByNoSet(test *testing.T) {
	test.Parallel()
	const contents = `import { load } from './Shop';

async function pay(): Promise<void> {
    try {
        await load();
    } catch (error) {
        globalThis.reportError(error);
    }
}

export function openShop(): void {
    pay();
    void pay();
}

export async function closeShop(): Promise<void> {
    await pay();
}
`
	lineOf := func(written string) int {
		return strings.Count(contents[:strings.Index(contents, written)], "\n") + 1
	}
	for _, set := range []string{
		"cohere:next", "cohere:react", "cohere:system-inc/base", "cohere:system-inc/structure", "cohere:tailwind",
		"cohere:typescript",
	} {
		test.Run(set, func(test *testing.T) {
			test.Parallel()
			fixture := newRunCacheFixture(test)
			fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
				`"lib":["ES2022","DOM"],"module":"esnext","moduleResolution":"bundler"},"include":["source"]}`)
			fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"extends": ["`+set+`"]}`))
			fixture.write("source/Shop.ts", "export async function load(): Promise<void> {\n"+
				"    await Promise.resolve();\n}\n")
			fixture.write("source/OpenShop.ts", contents)
			fixture.commit()
			output, _ := fixture.run(false, "--no-fix")
			findings := librarySetsFindings(output)
			at := func(written string) string {
				place := "/source/OpenShop.ts:" + strconv.Itoa(lineOf(written)) + ":"
				var found []string
				for _, line := range strings.Split(findings, "\n") {
					if strings.Contains(line, place) {
						found = append(found, line)
					}
				}
				return strings.Join(found, "\n")
			}
			if got := at("    pay();"); !strings.Contains(got, "Nothing waits for `pay()`") {
				test.Errorf("the line with neither was not reported:\n%s", output)
			}
			for _, written := range []string{"void pay();", "await pay();"} {
				if got := at(written); got != "" {
					test.Errorf("`%s` is reported:\n%s", written, got)
				}
			}
		})
	}
}
