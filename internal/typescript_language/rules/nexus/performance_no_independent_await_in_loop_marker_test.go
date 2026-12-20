package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// performanceNoIndependentAwaitInLoopMarkedFile is the subject beside the marker files.
const performanceNoIndependentAwaitInLoopMarkedFile = "/repository/source/Modules.ts"

// performanceNoIndependentAwaitInLoopMarkedHooks is a module list whose setup hook returns returned, after imports and
// declarations, and a loop over the list calling the hook through receiver's type.
func performanceNoIndependentAwaitInLoopMarkedHooks(imports string, returned string, declarations string,
	receiver string) string {
	return imports + `
interface ConfigurationInterface {
    readonly name: string;
}
interface ModuleInterface {
    onInitialize(configuration: ConfigurationInterface): ` + returned + `;
}
` + declarations + `
declare const configuration: ConfigurationInterface;
declare const modules: ` + receiver + `[];
export async function initialize(): Promise<void> {
    for(const module of modules) {
        await module.onInitialize(configuration);
    }
}
`
}

// A method whose return type is marked RunsInOrderType, or that overrides or implements one that is, is awaited in
// turn by contract: read from the return type as written, through a renamed import, a namespace import, a re-export
// and one non-generic alias, and through a class whose own method carries no marker when the interface it implements
// does. A name declared in another shape, a generic alias wrapping the marker and a method that only shares the marked
// one's name leave the loop reported, as the unmarked baseline is. A tag beside a marker is reported and declines
// nothing, so its own loop reports while the marked one stays declined (#6bjfem3).
func TestPerformanceNoIndependentAwaitInLoopReadsTheRunsInOrderMarker(test *testing.T) {
	test.Parallel()

	markers := "import type { RunsInOrderType } from './Markers';"
	marked := "RunsInOrderType<Promise<void>>"
	implementer := `
declare function prepare(name: string): Promise<void>;
class LightingModule implements ModuleInterface {
    async onInitialize(configuration: ConfigurationInterface): Promise<void> {
        await prepare(configuration.name);
    }
}
`
	subclass := `
abstract class BaseModule {
    abstract onInitialize(configuration: ConfigurationInterface): RunsInOrderType<Promise<void>>;
}
declare function prepare(name: string): Promise<void>;
class StageModule extends BaseModule {
    async onInitialize(configuration: ConfigurationInterface): Promise<void> {
        await prepare(configuration.name);
    }
}
`
	unrelated := `
declare function prepare(name: string): Promise<void>;
class SoundModule {
    async onInitialize(configuration: ConfigurationInterface): Promise<void> {
        await prepare(configuration.name);
    }
}
`
	tagged := `
interface StepInterface {
    /** @runsInOrder each step reads what the step before it stored */
    run(): Promise<void>;
}
declare const steps: StepInterface[];
export async function runSteps(): Promise<void> {
    for(const step of steps) {
        await step.run();
    }
}
`
	cases := []struct {
		name     string
		source   string
		findings []string
	}{
		{"an unmarked interface method, the baseline",
			performanceNoIndependentAwaitInLoopMarkedHooks("", "Promise<void>", "", "ModuleInterface"),
			[]string{"independentAwaitInLoop"}},
		{"the marker on an interface method called through the interface",
			performanceNoIndependentAwaitInLoopMarkedHooks(markers, marked, "", "ModuleInterface"),
			nil},
		{"a renamed import",
			performanceNoIndependentAwaitInLoopMarkedHooks(
				"import type { RunsInOrderType as InOrderType } from './Markers';", "InOrderType<Promise<void>>", "",
				"ModuleInterface"),
			nil},
		{"a namespace import",
			performanceNoIndependentAwaitInLoopMarkedHooks(
				"import type * as Markers from './Markers';", "Markers.RunsInOrderType<Promise<void>>", "",
				"ModuleInterface"),
			nil},
		{"a re-export",
			performanceNoIndependentAwaitInLoopMarkedHooks(
				"import type { RunsInOrderType } from './Reexport';", marked, "", "ModuleInterface"),
			nil},
		{"one non-generic alias",
			performanceNoIndependentAwaitInLoopMarkedHooks(
				markers+"\ntype SetupType = RunsInOrderType<Promise<void>>;", "SetupType", "", "ModuleInterface"),
			nil},
		{"an unmarked class implementing an unmarked interface, the baseline",
			performanceNoIndependentAwaitInLoopMarkedHooks("", "Promise<void>", implementer, "LightingModule"),
			[]string{"independentAwaitInLoop"}},
		{"an unmarked class implementing a marked interface method",
			performanceNoIndependentAwaitInLoopMarkedHooks(markers, marked, implementer, "LightingModule"),
			nil},
		{"an unmarked override of a marked abstract method",
			performanceNoIndependentAwaitInLoopMarkedHooks(markers, "Promise<void>", subclass, "StageModule"),
			nil},
		{"a method that only shares the marked one's name",
			performanceNoIndependentAwaitInLoopMarkedHooks(markers, marked, unrelated, "SoundModule"),
			[]string{"independentAwaitInLoop"}},
		{"a same-named alias that is no identity",
			performanceNoIndependentAwaitInLoopMarkedHooks(
				"import type { RunsInOrderType } from './NotIdentity';", marked, "", "ModuleInterface"),
			[]string{"independentAwaitInLoop"}},
		{"a generic alias wrapping the marker",
			performanceNoIndependentAwaitInLoopMarkedHooks(
				"import type { LocalRunsInOrderType } from './Wrapper';", "LocalRunsInOrderType<Promise<void>>", "",
				"ModuleInterface"),
			[]string{"independentAwaitInLoop"}},
		{"the tag beside the marker",
			performanceNoIndependentAwaitInLoopMarkedHooks(markers, marked, tagged, "ModuleInterface"),
			[]string{"contractTag", "independentAwaitInLoop"}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			files := map[string]string{performanceNoIndependentAwaitInLoopMarkedFile: testCase.source}
			result := rule_testing.RunTypedFiles(test, PerformanceNoIndependentAwaitInLoop,
				contractMarkerProgram(files), performanceNoIndependentAwaitInLoopMarkedFile)
			if len(testCase.findings) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.findings...)
		})
	}
}
