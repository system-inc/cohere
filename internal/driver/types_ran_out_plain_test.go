//go:build cohere_rules && !race

package driver

import (
	"fmt"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A body too large to follow, whose error the project expects, makes no finding in the files after it, on one checker
// or on many, though a rule asks about the body again and the checker then follows no reference until told to.
//
// It is left out of the race build: one goroutine follows one long function, which the detector has nothing to see in,
// and it cost more there than any other test of types that run out (#fxdsexm).
func TestABodyTooLargeToFollowMakesNoFindingElsewhere(test *testing.T) {
	test.Parallel()
	var large strings.Builder
	large.WriteString("export function large(): number {\n    // @ts-expect-error: too large to follow\n" +
		"    const data = [];\n")
	for index := range 2100 {
		fmt.Fprintf(&large, "    data.push(%d);\n", index)
	}
	large.WriteString("    return data.length;\n}\n")
	files := map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{ "rules": { ` +
			`"@typescript-eslint/no-unsafe-member-access": "error", "@typescript-eslint/no-unsafe-call": "error" } }`),
		"source/ALarge.ts": large.String(),
	}
	for index := range 8 {
		files[fmt.Sprintf("source/Later%d.ts", index)] = "export function later(value: string): string {\n" +
			"    return value.trim();\n}\n"
	}
	root := writeOneTypeScriptProject(test)
	writeTree(test, root, files)
	for _, arguments := range [][]string{{"--single-threaded"}, nil} {
		output, _ := runInProcess(test, root, nil,
			append([]string{"--json", "--no-fix", "--no-format", "--no-cache"}, arguments...)...)
		if summary := summaryOfRun(test, output); summary.TypeErrors != 0 ||
			strings.Contains(output, `"rule":"@typescript-eslint/no-unsafe`) && strings.Contains(output, "Later") {
			test.Errorf("under %v the plain files have findings:\n%s", arguments, output)
		}
	}
}
