package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// adapterNameSubject is the file each case judges, a module of the product.
const adapterNameSubject = "source/orders/Orders.ts"

// adapterNameClock stands in for a capability module: what an adapter of the clock fills, what code calls, the
// capability object itself, an adapter of it, and an interface named `AdapterInterface` alone.
const adapterNameClock = `
export interface ClockAdapterInterface {
    readonly nowInMilliseconds: () => number;
}
export interface ClockInterface extends ClockAdapterInterface {
    readonly nowAsDate: () => Date;
}
export const ClockNativeAdapter: ClockAdapterInterface = { nowInMilliseconds: () => 0 };
export const Clock: ClockInterface = {
    nowInMilliseconds: () => ClockNativeAdapter.nowInMilliseconds(),
    nowAsDate: () => new Date(ClockNativeAdapter.nowInMilliseconds()),
};
export interface AdapterInterface {
    readonly start: () => void;
}
`

// adapterNameOthers are an abstract template filling the clock's adapter interface, and two more capabilities'
// adapter interfaces: a generic one, and one written as a type alias of an object type.
const adapterNameOthers = `
import type { ClockAdapterInterface } from '../time/Clock';
export abstract class ClockTemplate implements ClockAdapterInterface {
    abstract readonly nowInMilliseconds: () => number;
}
export interface CacheAdapterInterface<Entry> {
    readonly read: (key: string) => Entry | undefined;
}
export type LogAdapterInterface = {
    readonly write: (line: string) => void;
};
`

// adapterNameImports brings in every name the cases use.
const adapterNameImports = "import type { AdapterInterface, ClockAdapterInterface, ClockInterface } " +
	"from '../time/Clock';\n" +
	"import { Clock, ClockNativeAdapter } from '../time/Clock';\n" +
	"import type { CacheAdapterInterface, LogAdapterInterface } from '../others/Others';\n\n"

// adapterNameMembers is a body that fills ClockAdapterInterface.
const adapterNameMembers = "{ nowInMilliseconds: () => 0 }"

// adapterNameClassBody is a class body that fills ClockAdapterInterface.
const adapterNameClassBody = "{\n    readonly nowInMilliseconds = (): number => 0;\n}\n"

// adapterNameAbstractBody is an abstract class body that leaves ClockAdapterInterface's member to its subclasses.
const adapterNameAbstractBody = "{\n    abstract readonly nowInMilliseconds: () => number;\n}\n"

// adapterNameTwoBody is a class body that fills ClockAdapterInterface and CacheAdapterInterface<string>.
const adapterNameTwoBody = "{\n    readonly nowInMilliseconds = (): number => 0;\n" +
	"    readonly read = (): undefined => undefined;\n}\n"

// adapterNameFiles is the fixture's program with source, below the imports, as the subject.
func adapterNameFiles(source string) map[string]string {
	return map[string]string{
		"source/time/Clock.ts":    adapterNameClock,
		"source/others/Others.ts": adapterNameOthers,
		adapterNameSubject:        adapterNameImports + source,
	}
}

// adapterNameCase is one declaration, with the shape its message names where it is reported.
type adapterNameCase struct {
	name   string
	source string
	shape  string
}

// adapterNameFiringCases are each form of declaration that defines an adapter, misnamed, and each way of naming the
// interface it fills: by its own name, under an import alias, through a type alias, and as a generic instance.
func adapterNameFiringCases() []adapterNameCase {
	return []adapterNameCase{
		{"a class that implements it", "export class ManualClock implements ClockAdapterInterface " +
			adapterNameClassBody, "`Clock<Variant>Adapter`"},
		{"an exported const annotated with it",
			"export const NativeClock: ClockAdapterInterface = " + adapterNameMembers + ";\n",
			"`Clock<Variant>Adapter`"},
		{"a file's own const annotated with it",
			"const fakeClock: ClockAdapterInterface = " + adapterNameMembers + ";\nexport const used = fakeClock;\n",
			"`clock<Variant>Adapter`"},
		{"a let annotated with it",
			"export let swappedClock: ClockAdapterInterface = ClockNativeAdapter;\n", "`clock<Variant>Adapter`"},
		{"a const that satisfies it",
			"export const fakeClock = " + adapterNameMembers + " satisfies ClockAdapterInterface;\n",
			"`clock<Variant>Adapter`"},
		{"an annotation in parentheses",
			"export const NativeClock: (ClockAdapterInterface) = " + adapterNameMembers + ";\n",
			"`Clock<Variant>Adapter`"},
		{"a const that satisfies it in parentheses",
			"export const fakeClock = (" + adapterNameMembers + " satisfies ClockAdapterInterface);\n",
			"`clock<Variant>Adapter`"},
		{"a name with no variant", "export class ClockAdapter implements ClockAdapterInterface " +
			adapterNameClassBody, "`Clock<Variant>Adapter`"},
		{"a variant that is no word of its own", "export class ClockworkAdapter implements ClockAdapterInterface " +
			adapterNameClassBody, "`Clock<Variant>Adapter`"},
		{"a name that doesn't end in Adapter",
			"export class ClockManual implements ClockAdapterInterface " + adapterNameClassBody,
			"`Clock<Variant>Adapter`"},
		{"a name holding the capability in another case",
			"export class CLockManualAdapter implements ClockAdapterInterface " + adapterNameClassBody,
			"`Clock<Variant>Adapter`"},
		{"a class inside a function",
			"export function make(): ClockAdapterInterface {\n" +
				"    class Ticking implements ClockAdapterInterface " +
				strings.ReplaceAll(adapterNameClassBody, "\n", "\n    ") +
				"return new Ticking();\n}\n", "`Clock<Variant>Adapter`"},
		{"an import alias", "import type { ClockAdapterInterface as Plug } from '../time/Clock';\n" +
			"export class ManualClock implements Plug " + adapterNameClassBody, "`Clock<Variant>Adapter`"},
		{"a namespace import's member", "import type * as Clocks from '../time/Clock';\n" +
			"export const NativeClock: Clocks.ClockAdapterInterface = " + adapterNameMembers + ";\n",
			"`Clock<Variant>Adapter`"},
		{"a class implementing a namespace import's member", "import type * as Clocks from '../time/Clock';\n" +
			"export class ManualClock implements Clocks.ClockAdapterInterface " + adapterNameClassBody,
			"`Clock<Variant>Adapter`"},
		{"an adapter interface aliased under another adapter interface's name",
			"type ClockTickingAdapterInterface = ClockAdapterInterface;\n" +
				"export class ManualClock implements ClockTickingAdapterInterface " + adapterNameClassBody,
			"`ClockTicking<Variant>Adapter`"},
		{"a generic instance",
			"export const memoryCache: CacheAdapterInterface<string> = { read: () => undefined };\n",
			"`cache<Variant>Adapter`"},
		{"an adapter interface written as a type alias",
			"export const consoleLog: LogAdapterInterface = { write: () => {} };\n", "`log<Variant>Adapter`"},
		{"a concrete subclass of an abstract template",
			"abstract class ClockTemplate implements ClockAdapterInterface " + adapterNameAbstractBody +
				"export class Ticking extends ClockTemplate " + adapterNameClassBody, "`Clock<Variant>Adapter`"},
		{"a subclass two templates down",
			"abstract class ClockTemplate implements ClockAdapterInterface " + adapterNameAbstractBody +
				"abstract class ClockSteadyTemplate extends ClockTemplate {}\n" +
				"export class Ticking extends ClockSteadyTemplate " + adapterNameClassBody, "`Clock<Variant>Adapter`"},
		{"a subclass of an adapter", "class ClockBaseAdapter implements ClockAdapterInterface " +
			adapterNameClassBody + "export class Ticking extends ClockBaseAdapter {}\n", "`Clock<Variant>Adapter`"},
		{"a subclass of an imported template under another name",
			"import { ClockTemplate as Template } from '../others/Others';\n" +
				"export class Ticking extends Template " + adapterNameClassBody, "`Clock<Variant>Adapter`"},
		{"a class filling two, named for neither",
			"export class Both implements ClockAdapterInterface, CacheAdapterInterface<string> " + adapterNameTwoBody,
			"`Clock<Variant>Adapter` or `Cache<Variant>Adapter`"},
	}
}

// TestConsistencyRequireAdapterNameReportsAMisnamedAdapter is the positive baseline: each declaration that defines an
// adapter under a name that doesn't say its capability is reported once, on its name, with the shape it would take.
func TestConsistencyRequireAdapterNameReportsAMisnamedAdapter(test *testing.T) {
	test.Parallel()
	for _, firingCase := range adapterNameFiringCases() {
		test.Run(firingCase.name, func(test *testing.T) {
			test.Parallel()
			files := adapterNameFiles(firingCase.source)
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireAdapterName, files, adapterNameSubject)
			rule_testing.ExpectFindings(test, result, consistencyRequireAdapterNameId)
			description := result.Diagnostics[0].Message.Description
			if !strings.Contains(description, "named "+firingCase.shape+":") {
				test.Fatalf("the message %q doesn't name the shape %s", description, firingCase.shape)
			}
			if !strings.Contains(description, "Interface`") {
				test.Fatalf("the message %q doesn't name the interface", description)
			}
		})
	}
}

// TestConsistencyRequireAdapterNameNamesTheInterfaceNotTheAlias: the message names the interface by its own name, the
// one its capability is read from, where the file imports it under another.
func TestConsistencyRequireAdapterNameNamesTheInterfaceNotTheAlias(test *testing.T) {
	test.Parallel()
	source := "import type { ClockAdapterInterface as Plug } from '../time/Clock';\n" +
		"export class ManualClock implements Plug " + adapterNameClassBody
	result := rule_testing.RunTypedFiles(test, ConsistencyRequireAdapterName, adapterNameFiles(source),
		adapterNameSubject)
	rule_testing.ExpectFindings(test, result, consistencyRequireAdapterNameId)
	description := result.Diagnostics[0].Message.Description
	if !strings.Contains(description, "`ManualClock` fills `ClockAdapterInterface`") {
		test.Fatalf("the message %q doesn't name the class and the interface it fills", description)
	}
	reported := result.SourceFile.Text()[result.Diagnostics[0].Range.Pos():result.Diagnostics[0].Range.End()]
	if strings.TrimSpace(reported) != "ManualClock" {
		test.Fatalf("the finding covers %q, want the class's name", reported)
	}
}

// adapterNameWellNamedCases are each form, named as the rule wants: the pair of each firing case.
func adapterNameWellNamedCases() []adapterNameCase {
	return []adapterNameCase{
		{name: "a class that implements it",
			source: "export class ClockManualAdapter implements ClockAdapterInterface " + adapterNameClassBody},
		{name: "an exported const annotated with it",
			source: "export const ClockNativeTwinAdapter: ClockAdapterInterface = " + adapterNameMembers + ";\n"},
		{name: "a file's own const annotated with it",
			source: "const clockFakeAdapter: ClockAdapterInterface = " + adapterNameMembers + ";\n" +
				"export const used = clockFakeAdapter;\n"},
		{name: "a let annotated with it",
			source: "export let clockSwappedAdapter: ClockAdapterInterface = ClockNativeAdapter;\n"},
		{name: "a const that satisfies it",
			source: "export const clockFakeAdapter = " + adapterNameMembers + " satisfies ClockAdapterInterface;\n"},
		{name: "a variant of several words",
			source: "export const ClockNativeUnheldAdapter: ClockAdapterInterface = " + adapterNameMembers + ";\n"},
		{name: "an import alias", source: "import type { ClockAdapterInterface as Plug } from '../time/Clock';\n" +
			"export class ClockManualAdapter implements Plug " + adapterNameClassBody},
		{name: "a generic instance",
			source: "export const cacheMemoryAdapter: CacheAdapterInterface<string> = { read: () => undefined };\n"},
		{name: "an adapter interface written as a type alias",
			source: "export const logConsoleAdapter: LogAdapterInterface = { write: () => {} };\n"},
		{name: "a class filling two, named for one",
			source: "export class CacheClockedAdapter implements ClockAdapterInterface, " +
				"CacheAdapterInterface<string> " + adapterNameTwoBody},
	}
}

// adapterNameNeverJudgedCases are the declarations that hold or describe an adapter, or fill no adapter interface
// that names a capability, each misnamed, so only the rule's reading of what it judges keeps it quiet.
func adapterNameNeverJudgedCases() []adapterNameCase {
	return []adapterNameCase{
		{name: "a parameter",
			source: "export function tick(plugged: ClockAdapterInterface): number {\n" +
				"    return plugged.nowInMilliseconds();\n}\n"},
		{name: "a local inside a function",
			source: "export function tick(): number {\n    const plugged: ClockAdapterInterface = " +
				adapterNameMembers + ";\n    return plugged.nowInMilliseconds();\n}\n"},
		{name: "a local that satisfies it inside a function",
			source: "export function tick(): number {\n    const plugged = " + adapterNameMembers +
				" satisfies ClockAdapterInterface;\n    return plugged.nowInMilliseconds();\n}\n"},
		{name: "a property", source: "export class Ticker {\n" +
			"    constructor(private readonly plugged: ClockAdapterInterface) {}\n" +
			"    readonly spare: ClockAdapterInterface = ClockNativeAdapter;\n" +
			"    tick(): number {\n" +
			"        return this.plugged.nowInMilliseconds() + this.spare.nowInMilliseconds();\n    }\n}\n"},
		{name: "a function that returns one",
			source: "export function currentClock(): ClockAdapterInterface {\n    return ClockNativeAdapter;\n}\n" +
				"export function makeClock(): ClockAdapterInterface {\n    return " + adapterNameMembers + ";\n}\n"},
		{name: "a destructured binding",
			source: "export const { nowInMilliseconds }: ClockAdapterInterface = ClockNativeAdapter;\n"},
		{name: "the capability object",
			source: "export const WallClock: ClockInterface = Clock;\n"},
		{name: "the capability object typed by an alias of its adapter interface",
			source: "export type CalendarInterface = ClockAdapterInterface;\n" +
				"export const Calendar: CalendarInterface = ClockNativeAdapter;\n"},
		{name: "a class implementing a type alias of another name",
			source: "type Plug = ClockAdapterInterface;\n" +
				"export class ManualClock implements Plug " + adapterNameClassBody},
		{name: "an interface", source: "export interface ManualClockInterface extends ClockAdapterInterface {\n" +
			"    readonly advance: (milliseconds: number) => void;\n}\n"},
		{name: "a type alias", source: "export type ManualClockType = ClockAdapterInterface;\n"},
		{name: "an interface named AdapterInterface alone",
			source: "export class Scaffolded implements AdapterInterface {\n    readonly start = (): void => {};\n}\n" +
				"export const started: AdapterInterface = new Scaffolded();\n"},
		{name: "a value that fills it by shape alone",
			source: "export const wallTime = " + adapterNameMembers + ";\n" +
				"export const plugged = ClockNativeAdapter;\n"},
		{name: "a value that is cast to it",
			source: "export const castClock = " + adapterNameMembers + " as ClockAdapterInterface;\n"},
		{name: "a type read off an adapter",
			source: "export const copiedClock: typeof ClockNativeAdapter = " + adapterNameMembers + ";\n"},
		{name: "a union of it and undefined",
			source: "export let pageClock: ClockAdapterInterface | undefined;\n"},
		{name: "an abstract class that implements it",
			source: "export abstract class ClockTemplate implements ClockAdapterInterface " +
				adapterNameAbstractBody},
		{name: "a concrete subclass of an abstract template",
			source: "abstract class ClockTemplate implements ClockAdapterInterface " + adapterNameAbstractBody +
				"export class ClockTickingAdapter extends ClockTemplate " + adapterNameClassBody},
		{name: "a subclass of an adapter",
			source: "class ClockBaseAdapter implements ClockAdapterInterface " + adapterNameClassBody +
				"export class ClockTickingAdapter extends ClockBaseAdapter {}\n"},
		{name: "a class that extends a class merged with an adapter interface",
			source: "export interface StoreAdapterInterface {\n    readonly size: number;\n}\n" +
				"export class StoreAdapterInterface {\n    read(): number {\n        return 0;\n    }\n}\n" +
				"export class Shelf extends StoreAdapterInterface {}\n"},
		{name: "a default class with no name",
			source: "export default class implements ClockAdapterInterface " + adapterNameClassBody},
	}
}

// TestConsistencyRequireAdapterNameStaysQuiet: a well-named adapter of each form passes, and each declaration the
// rule never judges is left alone, misnamed as each is.
func TestConsistencyRequireAdapterNameStaysQuiet(test *testing.T) {
	test.Parallel()
	cases := append(adapterNameWellNamedCases(), adapterNameNeverJudgedCases()...)
	for _, quietCase := range cases {
		test.Run(quietCase.name, func(test *testing.T) {
			test.Parallel()
			files := adapterNameFiles(quietCase.source)
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireAdapterName, files, adapterNameSubject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestConsistencyRequireAdapterNameJudgesEachDeclarationOfAStatement: a statement declaring two adapters, one named
// well, reports the other alone.
func TestConsistencyRequireAdapterNameJudgesEachDeclarationOfAStatement(test *testing.T) {
	test.Parallel()
	source := "export const clockFakeAdapter: ClockAdapterInterface = " + adapterNameMembers +
		", fakeClock: ClockAdapterInterface = " + adapterNameMembers + ";\n"
	result := rule_testing.RunTypedFiles(test, ConsistencyRequireAdapterName, adapterNameFiles(source),
		adapterNameSubject)
	rule_testing.ExpectFindings(test, result, consistencyRequireAdapterNameId)
	if !strings.Contains(result.Diagnostics[0].Message.Description, "`fakeClock`") {
		test.Fatalf("the finding %q isn't the misnamed one", result.Diagnostics[0].Message.Description)
	}
}

// TestConsistencyRequireAdapterNameNeedsTheChecker: with no checker the rule registers nothing, rather than reading a
// nil one.
func TestConsistencyRequireAdapterNameNeedsTheChecker(test *testing.T) {
	test.Parallel()
	if !ConsistencyRequireAdapterName.NeedsTypeChecker {
		test.Fatal("the rule reads the checker and must declare it")
	}
	result := rule_testing.Run(test, ConsistencyRequireAdapterName, adapterNameSubject,
		"export class ManualClock implements ClockAdapterInterface "+adapterNameClassBody)
	rule_testing.ExpectClean(test, result)
}

// TestConsistencyRequireAdapterNameNamesAnInheritedInterfaceOnce: a class implementing the interface the class it
// extends implements too is told of it once.
func TestConsistencyRequireAdapterNameNamesAnInheritedInterfaceOnce(test *testing.T) {
	test.Parallel()
	source := "class ClockBaseAdapter implements ClockAdapterInterface " + adapterNameClassBody +
		"export class Ticking extends ClockBaseAdapter implements ClockAdapterInterface {}\n"
	result := rule_testing.RunTypedFiles(test, ConsistencyRequireAdapterName, adapterNameFiles(source),
		adapterNameSubject)
	rule_testing.ExpectFindings(test, result, consistencyRequireAdapterNameId)
	description := result.Diagnostics[0].Message.Description
	if !strings.Contains(description, "`Ticking` fills `ClockAdapterInterface`, so") {
		test.Fatalf("the message %q doesn't name the interface once", description)
	}
}
