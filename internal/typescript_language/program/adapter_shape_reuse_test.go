package program_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// adapterShapeConfiguration reaches nexus by its alias, as every Structure project does, so the clock rule finds
// its capability module.
const adapterShapeConfiguration = `{
    "compilerOptions": {
        "target": "ES2022",
        "module": "esnext",
        "moduleResolution": "bundler",
        "strict": true,
        "noEmit": true,
        "lib": ["ES2022", "DOM"],
        "types": [],
        "paths": { "@nexus/*": ["./libraries/nexus/*"] }
    },
    "include": ["**/*.ts"]
}`

// adapterShapeCapability stands in for nexus's capabilities/Capability.ts.
const adapterShapeCapability = `export interface CapabilityDefinitionInterface<AdapterInterface> {
    readonly currentAdapter: () => AdapterInterface;
}
export function defineCapability<AdapterInterface>(
    name: string,
    select: () => AdapterInterface,
): CapabilityDefinitionInterface<AdapterInterface> {
    void name;
    return { currentAdapter: select };
}
`

// adapterShapeInferredClock is the Clock module with its capability defined by inference alone,
// `defineCapability('Clock', function() { ... })`, the type argument read from what the function's body returns.
func adapterShapeInferredClock(returned string) string {
	return strings.Replace(
		adapterShapeClock("ClockAdapterInterface", "1"),
		"const clocks = defineCapability<ClockAdapterInterface>('Clock', () => clockInEnvironment);\n",
		"declare const clockDriftInEnvironment: ClockDriftAdapterInterface;\n"+
			"const clocks = defineCapability('Clock', function() {\n    return "+returned+";\n});\n",
		1,
	)
}

// adapterShapeClock stands in for nexus's Clock module: the capability object the clock rule sends a read to, and
// ClockAdapterInterface, defined as the Clock capability's by a non-exported const, as all of nexus's are, beside
// ClockDriftAdapterInterface, named like one. definedWith is the interface the const defines the capability with, and
// version what a function's body returns, an edit no shape carries.
func adapterShapeClock(definedWith string, version string) string {
	return `import { defineCapability } from '../capabilities/Capability';
export interface ClockAdapterInterface {
    readonly nowInMilliseconds: () => number;
}
export interface ClockDriftAdapterInterface {
    readonly nowInMilliseconds: () => number;
}
export interface ClockInterface {
    readonly nowInMilliseconds: () => number;
    readonly elapsedInMilliseconds: () => number;
    readonly schedule: (work: () => void, delayInMilliseconds: number) => void;
    readonly scheduleRepeating: (work: () => void, intervalInMilliseconds: number) => void;
    readonly nowAsDate: () => Date;
}
declare const clockInEnvironment: ClockAdapterInterface;
const clocks = defineCapability<` + definedWith + `>('Clock', () => clockInEnvironment);
void clocks;
export declare const Clock: ClockInterface;
export function clockVersion(): number {
    return ` + version + `;
}
`
}

// adapterShapeAdapter is ClockNativeAdapter's shape, a value typed as ClockAdapterInterface, which reads the
// machine's clock and writes to the console.
const adapterShapeAdapter = `import type { ClockAdapterInterface } from '@nexus/source/time/Clock';
export const ClockNativeAdapter: ClockAdapterInterface = {
    nowInMilliseconds: function() {
        console.log('now');
        return Date.now();
    },
};
`

// adapterShapeClockModule is where the fixture keeps the Clock module.
var adapterShapeClockModule = filepath.Join("libraries", "nexus", "source", "time", "Clock.ts")

// adapterShapeProject writes the fixture: nexus's Capability.ts, the Clock module defining ClockAdapterInterface as
// the Clock capability's, and ClockNativeAdapter filling it.
func adapterShapeProject(test *testing.T) string {
	test.Helper()
	nexusSource := filepath.Join("libraries", "nexus", "source")
	return writeProject(test, map[string]string{
		"tsconfig.json": adapterShapeConfiguration,
		filepath.Join(nexusSource, "capabilities", "Capability.ts"): adapterShapeCapability,
		adapterShapeClockModule: adapterShapeClock("ClockAdapterInterface", "1"),
		filepath.Join(nexusSource, "time", "clock", "ClockNativeAdapter.ts"): adapterShapeAdapter,
	})
}

// registeredRule is the rule registered under name, as a walk runs it.
func registeredRule(test *testing.T, name string) rule.Entry {
	test.Helper()
	for _, registered := range registry.All() {
		if registered.Name == name {
			return registered
		}
	}
	test.Fatalf("%s is not registered, so this test proves nothing", name)
	return rule.Entry{}
}

// Whether a nexus file is an adapter rests on a non-exported const in the interface's module,
// `const clocks = defineCapability<ClockAdapterInterface>(...)`, whose written type argument decides
// (adapter_interface.writesCapabilityDefinition). An edit that only retypes that const changes the adapter file's
// verdict while the adapter's own bytes stay put, so neither the console rule, which claims TypeReach Shapes, nor the
// clock rule may replay its cached verdict on the adapter: each must run again and report what an uncached walk does.
func TestRetypingACapabilityDefinitionRerunsTheAdapterExemption(test *testing.T) {
	test.Parallel()
	for _, name := range []string{"base/consistency-no-console", "nexus/correctness-require-clock"} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := adapterShapeProject(test)
			counter := &countingRule{ran: map[string]int{}}
			subject := registeredRule(test, name)
			rules := []rule.Entry{counter.wrap(subject)}

			before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
			if len(before.Diagnostics) != 0 {
				test.Fatalf("the adapter reported before the edit, so the exemption proves nothing: %v",
					diagnosticKeys(before.Diagnostics))
			}

			if writeError := os.WriteFile(
				filepath.Join(root, adapterShapeClockModule),
				[]byte(adapterShapeClock("ClockDriftAdapterInterface", "1")),
				0o644,
			); writeError != nil {
				test.Fatal(writeError)
			}
			counter.ran = map[string]int{}
			after, _, _ := shapeWalk(test, root, rules, recorded, shapes)
			ran := counter.snapshot()
			truth := plainWalk(test, root, rules)

			if len(truth.Diagnostics) == 0 {
				test.Fatal("the adapter is still exempt uncached after the edit, so the fixture proves nothing")
			}
			for _, key := range diagnosticKeys(truth.Diagnostics) {
				if !strings.HasPrefix(key, "ClockNativeAdapter.ts|") {
					test.Fatalf("an uncached walk reported outside the adapter: %s", key)
				}
			}
			if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
				test.Fatalf(
					"a cached verdict was replayed over a retyped capability definition:\n cached %v\n truth  %v",
					diagnosticKeys(after.Diagnostics),
					diagnosticKeys(truth.Diagnostics),
				)
			}
			if ran["ClockNativeAdapter.ts"] == 0 {
				test.Error("the rule did not run again on the adapter after its capability's definition was retyped")
			}
		})
	}
}

// The control: an edit inside a body of the same module changes no shape, so the console rule, keyed on shapes,
// replays its verdict on the adapter rather than running again. It shows the cache was live in the row above, so the
// rerun there is the retyped definition's doing.
func TestABodyEditInACapabilityModuleReplaysTheConsoleVerdict(test *testing.T) {
	test.Parallel()
	root := adapterShapeProject(test)
	counter := &countingRule{ran: map[string]int{}}
	rules := []rule.Entry{counter.wrap(registeredRule(test, "base/consistency-no-console"))}

	_, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
	if writeError := os.WriteFile(
		filepath.Join(root, adapterShapeClockModule),
		[]byte(adapterShapeClock("ClockAdapterInterface", "2")),
		0o644,
	); writeError != nil {
		test.Fatal(writeError)
	}
	counter.ran = map[string]int{}
	after, _, _ := shapeWalk(test, root, rules, recorded, shapes)
	ran := counter.snapshot()
	truth := plainWalk(test, root, rules)

	if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
		test.Fatalf("findings after a body edit differ from an uncached walk:\n cached %v\n truth  %v",
			diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics))
	}
	if ran["ClockNativeAdapter.ts"] != 0 {
		test.Error("the console rule ran again on the adapter after an edit inside a body, so the cache was not live")
	}
	if ran["Clock.ts"] == 0 {
		test.Error("the edited module itself was not walked again")
	}
}

// A definition whose type is only inferred, `defineCapability('Clock', function() { ... })`, takes its type from a
// function body, which a shape cuts out, so it defines no capability (adapter_interface.writesCapabilityDefinition):
// the adapter reports before any edit. Then an edit inside that body, returning a ClockDriftAdapterInterface value,
// must leave each rule's keyed walk agreeing with an uncached one. Were the inferred type read, the console rule's
// shape-keyed verdict would replay an exemption the uncached walk no longer grants.
func TestAnInferredCapabilityDefinitionCountsForNothing(test *testing.T) {
	test.Parallel()
	for _, name := range []string{"base/consistency-no-console", "nexus/correctness-require-clock"} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := adapterShapeProject(test)
			if writeError := os.WriteFile(
				filepath.Join(root, adapterShapeClockModule),
				[]byte(adapterShapeInferredClock("clockInEnvironment")),
				0o644,
			); writeError != nil {
				test.Fatal(writeError)
			}
			rules := []rule.Entry{registeredRule(test, name)}

			before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
			if len(before.Diagnostics) == 0 {
				// Not fatal, so the comparison below still says whether a keyed walk then replays a stale verdict.
				test.Error("the adapter is exempt by a definition whose type is only inferred")
			}

			if writeError := os.WriteFile(
				filepath.Join(root, adapterShapeClockModule),
				[]byte(adapterShapeInferredClock("clockDriftInEnvironment")),
				0o644,
			); writeError != nil {
				test.Fatal(writeError)
			}
			after, _, _ := shapeWalk(test, root, rules, recorded, shapes)
			truth := plainWalk(test, root, rules)
			if len(truth.Diagnostics) == 0 {
				test.Fatal("an uncached walk reports nothing after the edit, so the comparison proves nothing")
			}
			if !reflect.DeepEqual(diagnosticKeys(after.Diagnostics), diagnosticKeys(truth.Diagnostics)) {
				test.Fatalf(
					"a keyed walk disagrees with an uncached one over an inferred definition's body edit:\n"+
						" cached %v\n truth  %v",
					diagnosticKeys(after.Diagnostics),
					diagnosticKeys(truth.Diagnostics),
				)
			}
		})
	}
}
