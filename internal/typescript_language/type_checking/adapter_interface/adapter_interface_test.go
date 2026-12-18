package adapter_interface

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// readingSubject is the file whose top-level declarations the table reads.
const readingSubject = "libraries/nexus/source/time/Subject.ts"

// readingTsconfig is the fixture's project, which imports nexus by its alias, so the program's `paths` say which
// files are nexus's.
const readingTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

// readingFiles is nexus's Capability.ts, a Clock module whose adapter interfaces are defined in each way a module can
// define one or not, and the subject, which declares each form of adapter the reading tells apart.
var readingFiles = map[string]string{
	"tsconfig.json": readingTsconfig,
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
// checker, and answers each declaration's interfaces as `Interface:Capability:owner:capability`, where owner says
// whether the interface is nexus's (Filled.IsNexus) and capability whether isCapabilityAdapterInterface counts the
// interface as a capability's. A default class is read under `default`. projectFolder is the folder below the
// fixture's directory the project is written into, and empty for the fixture's directory itself.
func readingsOf(
	test *testing.T,
	files map[string]string,
	subject string,
	projectFolder string,
) map[string][]string {
	test.Helper()
	readings := map[string][]string{}
	record := func(name string, filled []Filled, ruleContext rule.Context) {
		answers := []string{}
		for _, adapterInterface := range filled {
			owner := "foreign"
			if adapterInterface.IsNexus {
				owner = "nexus"
			}
			capability := "other"
			if isCapabilityAdapterInterface(ruleContext.Program, ruleContext.TypeChecker, adapterInterface.symbol) {
				capability = "capability"
			}
			answers = append(answers,
				adapterInterface.InterfaceName+":"+adapterInterface.CapabilityName+":"+owner+":"+capability)
		}
		sort.Strings(answers)
		readings[name] = answers
	}
	probe := rule.Rule[rule.NoOptions]{
		Name:             "adapter-interface-probe",
		NeedsTypeChecker: true,
		ProgramReads:     rule.ReadsCompilerOptions,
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
					record(name, OfClass(ruleContext.Program, ruleContext.TypeChecker, node), ruleContext)
				},
				ast.KindVariableDeclaration: func(node *ast.Node) {
					if node.Name().Kind == ast.KindIdentifier {
						filled := OfVariable(ruleContext.Program, ruleContext.TypeChecker, node)
						record(node.Name().Text(), filled, ruleContext)
					}
				},
				ast.KindFunctionDeclaration: func(node *ast.Node) {
					filled := OfFactory(ruleContext.Program, ruleContext.TypeChecker, node)
					record(node.Name().Text(), filled, ruleContext)
				},
			}
		},
	}
	if projectFolder == "" {
		rule_testing.RunTypedFiles(test, probe, files, subject)
	} else {
		rule_testing.RunTypedFilesUnderFolder(test, probe, projectFolder, files, subject,
			rule.Given[rule.NoOptions]{})
	}
	return readings
}

// Each form a declaration fills an adapter interface by, read as the reading reads it: a default class, a class
// through the template it extends, a value that satisfies one, an interface under an import alias, a generic
// interface, a factory, and the forms that fill none. And which interfaces are a capability's: one defined by a
// written type argument through an aliased defineCapability, a generic one, one defined by an annotation, while one
// no capability defines, and one defined by inference alone, whose type comes from a body, count as no capability's.
func TestTheReadingTellsEachFormAndEachDefinition(test *testing.T) {
	test.Parallel()
	readings := readingsOf(test, readingFiles, readingSubject, "")
	clock := []string{"ClockAdapterInterface:Clock:nexus:capability"}
	want := map[string][]string{
		"default":                clock,
		"ClockTemplate":          clock,
		"ClockInheritedAdapter":  clock,
		"clockSatisfyingAdapter": clock,
		"ClockAliasedAdapter":    clock,
		"CacheMemoryAdapter":     {"CacheAdapterInterface:Cache:nexus:capability"},
		"TimerNativeAdapter":     {"TimerAdapterInterface:Timer:nexus:capability"},
		"DriftNativeAdapter":     {"DriftAdapterInterface:Drift:nexus:other"},
		"GuessedNativeAdapter":   {"GuessedAdapterInterface:Guessed:nexus:other"},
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

// readingFilesWith is readingFiles with its tsconfig's `paths` mapping nexus's alias as paths says, and each file under
// libraries/nexus moved under folder.
func readingFilesWith(paths string, folder string) map[string]string {
	files := map[string]string{}
	for name, contents := range readingFiles {
		if moved, inNexus := strings.CutPrefix(name, "libraries/nexus/"); inNexus {
			name = folder + moved
		}
		files[name] = contents
	}
	files["tsconfig.json"] = strings.Replace(readingTsconfig, `"paths": { "@nexus/*": ["./libraries/nexus/*"] }`,
		paths, 1)
	return files
}

// An interface is nexus's when the program imports the file declaring it by nexus's alias, never by a folder named
// libraries/nexus (#cqzwpnc). A copy of nexus vendored under another folder and mapped there is nexus, and a project
// rooted under a folder named libraries/nexus whose own files the alias doesn't map holds none of nexus's, as at a
// plain root. A copy at libraries/nexus the alias doesn't name is no nexus either.
func TestTheReadingTellsNexusByItsAlias(test *testing.T) {
	test.Parallel()
	vendored := readingFilesWith(`"paths": { "@nexus/*": ["./vendor/kernel/*"] }`, "vendor/kernel/")
	vendoredSubject := "vendor/kernel/" + strings.TrimPrefix(readingSubject, "libraries/nexus/")
	unmapped := readingFilesWith(`"paths": { "@project/*": ["./source/*"] }`, "libraries/nexus/")
	nexusClock := []string{"ClockAdapterInterface:Clock:nexus:capability"}
	foreignClock := []string{"ClockAdapterInterface:Clock:foreign:other"}
	for _, readingCase := range []struct {
		name          string
		files         map[string]string
		subject       string
		projectFolder string
		want          []string
	}{
		{"a copy mapped under another folder", vendored, vendoredSubject, "", nexusClock},
		{"a copy no alias names", unmapped, readingSubject, "", foreignClock},
		{"a copy no alias names, rooted under libraries/nexus", unmapped, readingSubject,
			"work/libraries/nexus/project", foreignClock},
		{"nexus by its alias, rooted under libraries/nexus", readingFiles, readingSubject,
			"work/libraries/nexus/project", nexusClock},
	} {
		test.Run(readingCase.name, func(test *testing.T) {
			test.Parallel()
			got := readingsOf(test, readingCase.files, readingCase.subject, readingCase.projectFolder)["ClockTemplate"]
			if !reflect.DeepEqual(got, readingCase.want) {
				test.Errorf("ClockTemplate reads as %v, want %v", got, readingCase.want)
			}
		})
	}
}
