//go:build cohere_rules

package driver

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/library_sets"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// skippingRuleExceptions are the rules that skip every file of a library whose set turns them on, by the set's
// `extends` name, each with the task that ends it. A rule that stops skipping fails the test until its row goes.
var skippingRuleExceptions = map[string]map[string]string{
	// A server's raw fetch has no rule of its own until #y4db3mn, and an off would read as though the gap were closed.
	"cohere:system-inc/nexus":         {"structure/network-no-direct-fetch": "#y4db3mn"},
	"cohere:system-inc/nexus-project": {"structure/network-no-direct-fetch": "#y4db3mn"},
}

// smallLibraries is a small project of each library's kind, by its set's `extends` name: ordinary modules and a test
// beside them, and for Structure the stylesheet and the NetworkService its own set names.
var smallLibraries = map[string]map[string]string{
	"cohere:system-inc/nexus": {
		"source/capabilities/Capability.ts": "export function defineCapability(name: string): string {\n" +
			"    return name;\n}\n",
		"source/text/Text.ts": "export function capitalize(text: string): string {\n" +
			"    return text.charAt(0).toUpperCase() + text.slice(1);\n}\n",
		"source/text/Text.Test.ts": "import { capitalize } from './Text';\n\n" +
			"export const capitalized = capitalize('a');\n",
	},
	"cohere:system-inc/nexus-project": {
		"source/Greeting.ts": "export function greet(name: string): string {\n    return `Hello, ${name}`;\n}\n",
		"source/Visitor.ts":  "import { greet } from './Greeting';\n\nexport const greeting = greet('visitor');\n",
	},
	"cohere:system-inc/base-library": {
		"source/foundation/module/BaseModule.ts": "export class BaseModule {\n    readonly name = 'base';\n}\n",
		"source/api/Api.ts": "import { BaseModule } from '../foundation/module/BaseModule';\n\n" +
			"export const api = new BaseModule();\n",
	},
	"cohere:system-inc/structure-library": {
		"source/theme/styles/global.css": structureTailwindStylesheet,
		"source/services/network/NetworkService.ts": "export class NetworkService {\n" +
			"    readonly name = 'network';\n}\n",
		"source/components/Card.ts": "export const cardClassName = 'structure-card';\n",
	},
}

// The lines a run's coverage says a rule's skips on, and the footer counts the rules that skipped every file on.
var (
	skippedFilesLine      = regexp.MustCompile(`(?m)^    (\S+): skipped on \d+ files?, `)
	skippedEveryFileCount = regexp.MustCompile(`⚠ (\d+) rules? skipped every file`)
)

// rulesSkippingSmallLibrary runs cohere over the small project of setName's kind, whose Cohere.ts extends that set and
// turns the rules in turnedOn on over it, and answers the rules that skipped every file, sorted. The names come from
// the coverage, which lists a rule that skipped any file, and their number from the footer, which counts only a rule
// that skipped them all with no other check covering it, so the two disagreeing fails.
func rulesSkippingSmallLibrary(test *testing.T, setName string, turnedOn ...string) []string {
	test.Helper()
	files, described := smallLibraries[setName]
	if !described {
		test.Fatalf("smallLibraries holds no project of %s's kind: add one, so its rules are run over it", setName)
	}
	tree := maps.Clone(files)
	rules := make([]string, 0, len(turnedOn))
	departures := make([]string, 0, len(turnedOn))
	for _, name := range turnedOn {
		rules = append(rules, `"`+name+`":"error"`)
		departures = append(departures, `"`+name+`":"The fixture turns it on."`)
	}
	tree["Cohere.ts"] = settings_fixture.CohereTypeScript(`{"extends":["` + setName + `"],"departures":{` +
		strings.Join(departures, ",") + `},"rules":{` + strings.Join(rules, ",") + `}}`)
	project := zeroConfigurationTailwindProject(test, tree)
	output, _ := runCohereInProcess(test, project, "--no-fix", "--no-cache", "--coverage")
	if strings.Contains(output, "error TS") || !strings.Contains(output, "coverage: ") {
		test.Fatalf("the run over %s's small project did not reach its rules:\n%s", setName, output)
	}
	var skipping []string
	for _, match := range skippedFilesLine.FindAllStringSubmatch(output, -1) {
		skipping = append(skipping, match[1])
	}
	slices.Sort(skipping)
	counted := "0"
	if match := skippedEveryFileCount.FindStringSubmatch(output); match != nil {
		counted = match[1]
	}
	if counted != fmt.Sprint(len(skipping)) {
		test.Fatalf("the footer counts %s rules that skipped every file, and the coverage names %d that skipped any, "+
			"%s:\n%s", counted, len(skipping), strings.Join(skipping, ", "), output)
	}
	return skipping
}

// No rule a library's set turns on skips every file of a small project of that library's kind, but the ones
// skippingRuleExceptions names, so a rule that can judge nothing there is seen when it's added to the set, and the
// count a run prints reads 0 until a rule goes quiet by mistake (#jtg95bh).
func TestNoRuleOnInALibrarySetSkipsEveryFile(test *testing.T) {
	test.Parallel()
	for _, library := range library_sets.Libraries {
		test.Run(library.Name, func(test *testing.T) {
			test.Parallel()
			want := slices.Sorted(maps.Keys(skippingRuleExceptions[library.SetName()]))
			if skipping := rulesSkippingSmallLibrary(test, library.SetName()); !slices.Equal(skipping, want) {
				test.Errorf("over a small project of its kind, the rules %s turns on that skip every file are %q, "+
					"want %q: turn a rule that can judge nothing there off in library_sets.Offs, with what would "+
					"make that wrong", library.SetName(), skipping, want)
			}
		})
	}
}

// A Tailwind rule turned back on over Nexus's set or nexus-project's skips every file and is named, so the row above
// sees the rules those sets leave off.
func TestATailwindRuleTurnedOnOverNexusSkipsEveryFile(test *testing.T) {
	test.Parallel()
	for _, setName := range []string{"cohere:system-inc/nexus", "cohere:system-inc/nexus-project"} {
		for _, rule := range []string{
			"better-tailwindcss/enforce-canonical-classes",
			"better-tailwindcss/enforce-consistent-class-order",
			"better-tailwindcss/enforce-consistent-variant-order",
			"better-tailwindcss/no-conflicting-classes",
			"better-tailwindcss/no-unknown-classes",
			"structure/tailwind-no-physical-direction",
		} {
			test.Run(setName+" "+rule, func(test *testing.T) {
				test.Parallel()
				if skipping := rulesSkippingSmallLibrary(test, setName, rule); !slices.Contains(skipping, rule) {
					test.Errorf("%s turned on over %s is not among the rules that skipped every file: %q", rule,
						setName, skipping)
				}
			})
		}
	}
}
