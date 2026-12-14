package adapter_interface

import (
	"reflect"
	"sort"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// readingSubject is the file whose top-level declarations the table reads.
const readingSubject = "libraries/nexus/source/time/Subject.ts"

// readingFiles is nexus's Capability.ts, a Clock module whose adapter interfaces are defined in each way a module can
// define one or not, and the subject, which declares each form of adapter the reading tells apart.
var readingFiles = map[string]string{
	"libraries/nexus/source/capabilities/Capability.ts": `
export interface CapabilityDefinitionInterface<AdapterInterface> {
    readonly currentAdapter: () => AdapterInterface;
}
export function defineCapability<AdapterInterface>(
    name: string,
    select: () => AdapterInterface,
): CapabilityDefinitionInterface<AdapterInterface> {
    void name;
    return { currentAdapter: select };
}
`,
	"libraries/nexus/source/time/Clock.ts": `
import type { CapabilityDefinitionInterface } from '../capabilities/Capability';
import { defineCapability as define } from '../capabilities/Capability';
export interface ClockAdapterInterface {
    readonly nowInMilliseconds: () => number;
}
export interface CacheAdapterInterface<Entry> {
    readonly read: (key: string) => Entry | undefined;
}
export interface TimerAdapterInterface {
    readonly start: () => void;
}
export interface DriftAdapterInterface {
    readonly drift: () => number;
}
export interface GuessedAdapterInterface {
    readonly guess: () => number;
}
declare const clockInEnvironment: ClockAdapterInterface;
declare const guessedInEnvironment: GuessedAdapterInterface;
const clocks = define<ClockAdapterInterface>('Clock', () => clockInEnvironment);
const caches = define<CacheAdapterInterface<string>>('Cache', () => ({ read: () => undefined }));
export declare const timers: CapabilityDefinitionInterface<TimerAdapterInterface>;
const guesses = define('Guessed', function() {
    return guessedInEnvironment;
});
export const definitions = [clocks, caches, guesses];
`,
	readingSubject: `
import type { ClockAdapterInterface as Timepiece } from './Clock';
import type {
    CacheAdapterInterface,
    ClockAdapterInterface,
    DriftAdapterInterface,
    GuessedAdapterInterface,
    TimerAdapterInterface,
} from './Clock';
export default class implements Timepiece {
    readonly nowInMilliseconds = (): number => 0;
}
abstract class ClockTemplate implements ClockAdapterInterface {
    abstract readonly nowInMilliseconds: () => number;
}
export class ClockInheritedAdapter extends ClockTemplate {
    readonly nowInMilliseconds = (): number => 0;
}
export const clockSatisfyingAdapter = { nowInMilliseconds: () => 0 } satisfies ClockAdapterInterface;
export const ClockAliasedAdapter: Timepiece = { nowInMilliseconds: () => 0 };
export const CacheMemoryAdapter: CacheAdapterInterface<string> = { read: () => undefined };
export const TimerNativeAdapter: TimerAdapterInterface = { start: () => undefined };
export const DriftNativeAdapter: DriftAdapterInterface = { drift: () => 0 };
export const GuessedNativeAdapter: GuessedAdapterInterface = { guess: () => 0 };
export const unfilled: number = 0;
export function clockWallAdapter(): ClockAdapterInterface {
    return { nowInMilliseconds: () => 0 };
}
export interface LocalAdapterInterface {
    readonly local: () => void;
}
export function currentLocal(): LocalAdapterInterface {
    return { local: () => undefined };
}
`,
}

// readingsOf runs the reading over every top-level class, variable and function the subject declares, through a real
// checker, and answers each declaration's interfaces as `Interface:capability`, where capability says whether
// isCapabilityAdapterInterface counts the interface as a capability's. A default class is read under `default`.
func readingsOf(test *testing.T) map[string][]string {
	test.Helper()
	readings := map[string][]string{}
	record := func(name string, filled []Filled, ruleContext rule.Context) {
		answers := []string{}
		for _, adapterInterface := range filled {
			capability := "other"
			if isCapabilityAdapterInterface(ruleContext.TypeChecker, adapterInterface.symbol) {
				capability = "capability"
			}
			answers = append(answers, adapterInterface.InterfaceName+":"+adapterInterface.CapabilityName+":"+capability)
		}
		sort.Strings(answers)
		readings[name] = answers
	}
	probe := rule.Rule[rule.NoOptions]{
		Name:             "adapter-interface-probe",
		NeedsTypeChecker: true,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			if ruleContext.TypeChecker == nil {
				test.Fatal("the probe ran without a checker, so nothing could be read")
			}
			return rule.Listeners{
				ast.KindClassDeclaration: func(node *ast.Node) {
					name := "default"
					if node.Name() != nil {
						name = node.Name().Text()
					}
					record(name, OfClass(ruleContext.TypeChecker, node), ruleContext)
				},
				ast.KindVariableDeclaration: func(node *ast.Node) {
					if node.Name().Kind == ast.KindIdentifier {
						record(node.Name().Text(), OfVariable(ruleContext.TypeChecker, node), ruleContext)
					}
				},
				ast.KindFunctionDeclaration: func(node *ast.Node) {
					record(node.Name().Text(), OfFactory(ruleContext.TypeChecker, node), ruleContext)
				},
			}
		},
	}
	rule_testing.RunTypedFiles(test, probe, readingFiles, readingSubject)
	return readings
}

// Each form a declaration fills an adapter interface by, read as the reading reads it: a default class, a class
// through the template it extends, a value that satisfies one, an interface under an import alias, a generic
// interface, a factory, and the forms that fill none. And which interfaces are a capability's: one defined by a
// written type argument through an aliased defineCapability, a generic one, one defined by an annotation, while one
// no capability defines, and one defined by inference alone, whose type comes from a body, count as no capability's.
func TestTheReadingTellsEachFormAndEachDefinition(test *testing.T) {
	test.Parallel()
	readings := readingsOf(test)
	clock := []string{"ClockAdapterInterface:Clock:capability"}
	want := map[string][]string{
		"default":                clock,
		"ClockTemplate":          clock,
		"ClockInheritedAdapter":  clock,
		"clockSatisfyingAdapter": clock,
		"ClockAliasedAdapter":    clock,
		"CacheMemoryAdapter":     {"CacheAdapterInterface:Cache:capability"},
		"TimerNativeAdapter":     {"TimerAdapterInterface:Timer:capability"},
		"DriftNativeAdapter":     {"DriftAdapterInterface:Drift:other"},
		"GuessedNativeAdapter":   {"GuessedAdapterInterface:Guessed:other"},
		"unfilled":               {},
		"clockWallAdapter":       clock,
		"currentLocal":           {},
	}
	for name, wanted := range want {
		got, read := readings[name]
		if !read {
			test.Errorf("%s was never read", name)
			continue
		}
		if !reflect.DeepEqual(got, wanted) {
			test.Errorf("%s reads as %v, want %v", name, got, wanted)
		}
	}
}
