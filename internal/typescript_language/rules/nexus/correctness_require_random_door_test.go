package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// randomDoorSubject is the file each case judges, a module of the product.
const randomDoorSubject = "source/orders/Orders.ts"

// randomDoorRandomFile is where the fixture's `paths` map `@nexus/source/security/Random`.
const randomDoorRandomFile = "libraries/nexus/source/security/Random.ts"

// randomDoorTsconfig is a project that reaches nexus by its alias, as every Structure project does, with the DOM's
// globals, which declare `crypto` as a browser has it.
const randomDoorTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022", "DOM"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

// randomDoorRandomFixture stands in for nexus's Random: the random in effect, a fraction and a UUID drawn from it, and
// bytes, a name a file can import from the module first.
const randomDoorRandomFixture = `
export interface RandomInterface {
    readonly fillBytes: (bytes: Uint8Array<ArrayBuffer>) => void;
    readonly fillWords: (words: Uint32Array<ArrayBuffer>) => void;
}
declare const randomInEffect: RandomInterface;
export function currentRandom(): RandomInterface {
    return randomInEffect;
}
export function randomBytes(length: number): Uint8Array<ArrayBuffer> {
    const bytes = new Uint8Array(length);
    currentRandom().fillBytes(bytes);
    return bytes;
}
export function randomFraction(): number {
    const word = new Uint32Array(1);
    currentRandom().fillWords(word);
    return (word[0] ?? 0) / 0x1_0000_0000;
}
export function randomUuid(): string {
    return Array.from(randomBytes(16)).join('-');
}
`

// randomDoorWorld is what the product's code calls, in a module of its own: a helper, and a value named as a global
// is.
const randomDoorWorld = `
export function helper(value: number): number {
    return value;
}
export const crypto = { randomUUID: (): string => 'local' };
`

// randomDoorOtherNexus are two more of nexus's modules, one whose specifier sorts before the random's and one after,
// so a case can place the import between them.
var randomDoorOtherNexus = map[string]string{
	"libraries/nexus/source/coordination/Delay.ts": "export function delay(milliseconds: number): number {\n" +
		"    return milliseconds;\n}\n",
	"libraries/nexus/source/values/Values.ts": "export const zero = 0;\n",
}

// randomDoorFiles is the fixture's program with source as the subject at subject, and any other files a case adds.
func randomDoorFiles(subject string, source string, others map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":         randomDoorTsconfig,
		randomDoorRandomFile:    randomDoorRandomFixture,
		"source/world/World.ts": randomDoorWorld,
	}
	for name, contents := range randomDoorOtherNexus {
		files[name] = contents
	}
	for name, contents := range others {
		files[name] = contents
	}
	files[subject] = source
	return files
}

// randomDoorFractionImport is the import a file that imported nothing gets for `randomFraction`, in its organized
// group.
const randomDoorFractionImport = "// Dependencies - Nexus\n" +
	"import { randomFraction } from '@nexus/source/security/Random';\n\n"

// randomDoorUuidImport is the import a file that imported nothing gets for `randomUuid`, in its organized group.
const randomDoorUuidImport = "// Dependencies - Nexus\nimport { randomUuid } from '@nexus/source/security/Random';\n\n"

// randomDoorFixedCase is one draw the rule reports and fixes, in a file at subject.
type randomDoorFixedCase struct {
	name    string
	subject string
	source  string
	wantId  string
	fixed   string
}

// randomDoorFixedCases are each draw the rule fixes, each spelling of it, and each kind of file it judges: a module
// of the product, a test, and nexus's own source outside its native files.
func randomDoorFixedCases() []randomDoorFixedCase {
	jitter := "export function jitter(): number {\n    return Math.random() * 100;\n}\n"
	jitterFixed := randomDoorFractionImport +
		"export function jitter(): number {\n    return randomFraction() * 100;\n}\n"
	return []randomDoorFixedCase{
		{"Math.random()", randomDoorSubject, jitter, "mathRandom", jitterFixed},
		{"globalThis.Math.random()", randomDoorSubject,
			"export function jitter(): number {\n    return globalThis.Math.random() * 100;\n}\n", "mathRandom",
			jitterFixed},
		{"crypto.randomUUID()", randomDoorSubject,
			"export function name(): string {\n    return crypto.randomUUID();\n}\n", "randomUuid",
			randomDoorUuidImport + "export function name(): string {\n    return randomUuid();\n}\n"},
		{"globalThis.crypto.randomUUID()", randomDoorSubject,
			"export function name(): string {\n    return globalThis.crypto.randomUUID();\n}\n", "randomUuid",
			randomDoorUuidImport + "export function name(): string {\n    return randomUuid();\n}\n"},
		{"a test", "source/orders/Orders.test.ts", jitter, "mathRandom", jitterFixed},
		{"nexus's own source", "libraries/nexus/source/numbers/Jitter.ts", jitter, "mathRandom", jitterFixed},
		{"a file outside nexus named as nexus's native files are", "source/orders/NativeOrders.ts", jitter,
			"mathRandom", jitterFixed},
	}
}

// TestCorrectnessRequireRandomDoorFixesEachDraw is the positive baseline: every draw from the machine's random the
// rule fixes is reported, rewritten to the same draw from the random in effect with the import written above it, and
// the fixed program type-checks.
func TestCorrectnessRequireRandomDoorFixesEachDraw(test *testing.T) {
	test.Parallel()
	for _, fixedCase := range randomDoorFixedCases() {
		test.Run(fixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := randomDoorFiles(fixedCase.subject, fixedCase.source, nil)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireRandomDoor, files, fixedCase.subject)
			rule_testing.ExpectFindings(test, result, fixedCase.wantId)
			rule_testing.ExpectFixedSource(test, result, fixedCase.fixed)
			expectDoorTypeChecks(test, files, fixedCase.subject, fixedCase.fixed)
		})
	}
}

// TestCorrectnessRequireRandomDoorWritesTheImportOnceForTwoFindings: each finding carries the import with its call,
// the fix pass applies the first, and the second, asked again over a file that imports the name, lands with no import
// of its own, so the import is written once.
func TestCorrectnessRequireRandomDoorWritesTheImportOnceForTwoFindings(test *testing.T) {
	test.Parallel()
	source := "export function spread(): number {\n    const low = Math.random();\n" +
		"    return Math.random() - low;\n}\n"
	files := randomDoorFiles(randomDoorSubject, source, nil)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireRandomDoor, files, randomDoorSubject)
	rule_testing.ExpectFindings(test, result, "mathRandom", "mathRandom")
	for index, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) != 1 {
			test.Fatalf("finding %d carries %d fixes, want its call and import as one", index, len(diagnostic.Fixes))
		}
	}
	want := randomDoorFractionImport + "export function spread(): number {\n    const low = randomFraction();\n" +
		"    return randomFraction() - low;\n}\n"
	fixed := doorFixedThroughTheFixPass(test, CorrectnessRequireRandomDoor, files, randomDoorSubject)
	if fixed != want {
		test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
	}
	expectDoorTypeChecks(test, files, randomDoorSubject, fixed)
}

// TestCorrectnessRequireRandomDoorImportsBothNamesOnce: a file drawing both ways ends with one import naming both, in
// the order the names sort.
func TestCorrectnessRequireRandomDoorImportsBothNamesOnce(test *testing.T) {
	test.Parallel()
	source := "export function draws(): [string, number] {\n    return [crypto.randomUUID(), Math.random()];\n}\n"
	files := randomDoorFiles(randomDoorSubject, source, nil)
	want := "// Dependencies - Nexus\nimport { randomFraction, randomUuid } from '@nexus/source/security/Random';\n\n" +
		"export function draws(): [string, number] {\n    return [randomUuid(), randomFraction()];\n}\n"
	fixed := doorFixedThroughTheFixPass(test, CorrectnessRequireRandomDoor, files, randomDoorSubject)
	if fixed != want {
		test.Fatalf("the fix pass produced:\n%s\nwant:\n%s", fixed, want)
	}
	expectDoorTypeChecks(test, files, randomDoorSubject, fixed)
}

// randomDoorImportCase is one file whose fix writes its import in a particular place.
type randomDoorImportCase struct {
	name   string
	source string
	fixed  string
}

// randomDoorImportCases are the places the import goes: joined into the module's import in the order the names sort,
// beside an import of the module it can't join, among nexus's other imports by specifier, and as a new group before a
// later group's header.
func randomDoorImportCases() []randomDoorImportCase {
	body := "export function draw(): number {\n    return randomBytes(1).length + Math.random();\n}\n"
	fixedBody := "export function draw(): number {\n    return randomBytes(1).length + randomFraction();\n}\n"
	plain := "export function jitter(): number {\n    return helper(Math.random());\n}\n"
	plainFixed := "export function jitter(): number {\n    return helper(randomFraction());\n}\n"
	return []randomDoorImportCase{
		{"joined into an existing import",
			"// Dependencies - Nexus\nimport { currentRandom, randomBytes } from '@nexus/source/security/Random';\n\n" +
				"export const random = currentRandom;\n" + body,
			"// Dependencies - Nexus\n" +
				"import { currentRandom, randomBytes, randomFraction } from '@nexus/source/security/Random';\n\n" +
				"export const random = currentRandom;\n" + fixedBody},
		{"beside a type-only import of the module",
			"// Dependencies - Nexus\nimport type { RandomInterface } from '@nexus/source/security/Random';\n" +
				"import { randomBytes } from '@nexus/source/security/Random';\n\n" +
				"export type Random = RandomInterface;\n" + body,
			"// Dependencies - Nexus\nimport type { RandomInterface } from '@nexus/source/security/Random';\n" +
				"import { randomBytes, randomFraction } from '@nexus/source/security/Random';\n\n" +
				"export type Random = RandomInterface;\n" + fixedBody},
		{"among nexus's imports by specifier",
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				"export function jitter(): number {\n    return delay(zero) + Math.random();\n}\n",
			"// Dependencies - Nexus\nimport { delay } from '@nexus/source/coordination/Delay';\n" +
				"import { randomFraction } from '@nexus/source/security/Random';\n" +
				"import { zero } from '@nexus/source/values/Values';\n\n" +
				"export function jitter(): number {\n    return delay(zero) + randomFraction();\n}\n"},
		{"a new group before a later group",
			"// Dependencies - Utilities\nimport { helper } from '../world/World';\n\n" + plain,
			randomDoorFractionImport + "// Dependencies - Utilities\nimport { helper } from '../world/World';\n\n" +
				plainFixed},
	}
}

// TestCorrectnessRequireRandomDoorWritesTheImportWhereTheHouseOrdersIt: each fix's import lands where the house's
// import rules want it, and the fixed program type-checks.
func TestCorrectnessRequireRandomDoorWritesTheImportWhereTheHouseOrdersIt(test *testing.T) {
	test.Parallel()
	for _, importCase := range randomDoorImportCases() {
		test.Run(importCase.name, func(test *testing.T) {
			test.Parallel()
			files := randomDoorFiles(randomDoorSubject, importCase.source, nil)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireRandomDoor, files, randomDoorSubject)
			rule_testing.ExpectFindings(test, result, "mathRandom")
			rule_testing.ExpectFixedSource(test, result, importCase.fixed)
			expectDoorTypeChecks(test, files, randomDoorSubject, importCase.fixed)
		})
	}
}

// TestCorrectnessRequireRandomDoorNeedsNoImportWhereTheNameIsInScope: a file that imports the name already gets the
// call alone.
func TestCorrectnessRequireRandomDoorNeedsNoImportWhereTheNameIsInScope(test *testing.T) {
	test.Parallel()
	source := "// Dependencies - Nexus\nimport { randomUuid } from '@nexus/source/security/Random';\n\n" +
		"export function names(): [string, string] {\n    return [randomUuid(), crypto.randomUUID()];\n}\n"
	files := randomDoorFiles(randomDoorSubject, source, nil)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireRandomDoor, files, randomDoorSubject)
	rule_testing.ExpectFindings(test, result, "randomUuid")
	want := "// Dependencies - Nexus\nimport { randomUuid } from '@nexus/source/security/Random';\n\n" +
		"export function names(): [string, string] {\n    return [randomUuid(), randomUuid()];\n}\n"
	rule_testing.ExpectFixedSource(test, result, want)
	expectDoorTypeChecks(test, files, randomDoorSubject, want)
}

// randomDoorUnfixedCase is one draw the rule reports with no fix, in a file at subject, under the note that says why
// where there is one.
type randomDoorUnfixedCase struct {
	name     string
	subject  string
	source   string
	wantIds  []string
	wantNote string
}

// randomDoorUnfixedCases are the draws the rule reports with no fix: `getRandomValues`, whose fit is the caller's
// judgment, and each draw where the fix would be wrong.
func randomDoorUnfixedCases() []randomDoorUnfixedCase {
	return []randomDoorUnfixedCase{
		{name: "crypto.getRandomValues", subject: randomDoorSubject,
			source: "export function fill(bytes: Uint8Array<ArrayBuffer>): void {\n" +
				"    crypto.getRandomValues(bytes);\n}\n",
			wantIds: []string{"getRandomValues"}},
		{name: "globalThis.crypto.getRandomValues", subject: randomDoorSubject,
			source: "export function fill(words: Uint32Array<ArrayBuffer>): void {\n" +
				"    globalThis.crypto.getRandomValues(words);\n}\n",
			wantIds: []string{"getRandomValues"}},
		{name: "a name the door uses, declared here", subject: randomDoorSubject,
			source: "function randomFraction(): number {\n    return 0;\n}\n" +
				"export function jitter(): number {\n    return randomFraction() + Math.random();\n}\n",
			wantIds: []string{"mathRandom"}, wantNote: "no fix: randomFraction names something else here"},
		{name: "the random's own module", subject: randomDoorRandomFile,
			source:  randomDoorRandomFixture + "export const coin = (): boolean => Math.random() < 0.5;\n",
			wantIds: []string{"mathRandom"}, wantNote: "no fix: the door's own module"},
		{name: "a comment inside the draw", subject: randomDoorSubject,
			source:  "export function jitter(): number {\n    return Math./* the machine's */random();\n}\n",
			wantIds: []string{"mathRandom"}, wantNote: "no fix: a comment inside the read"},
	}
}

// TestCorrectnessRequireRandomDoorReportsWithNoFix: each draw whose fix is the caller's judgment, or would be wrong,
// is reported with no fix.
func TestCorrectnessRequireRandomDoorReportsWithNoFix(test *testing.T) {
	test.Parallel()
	for _, unfixedCase := range randomDoorUnfixedCases() {
		test.Run(unfixedCase.name, func(test *testing.T) {
			test.Parallel()
			files := randomDoorFiles(unfixedCase.subject, unfixedCase.source, nil)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireRandomDoor, files, unfixedCase.subject)
			rule_testing.ExpectFindings(test, result, unfixedCase.wantIds...)
			for index, diagnostic := range result.Diagnostics {
				if len(diagnostic.Fixes) != 0 {
					test.Fatalf("finding %d carries a fix: %+v", index, diagnostic.Fixes)
				}
			}
			if unfixedCase.wantNote != "" && result.Notes[unfixedCase.wantNote] != len(unfixedCase.wantIds) {
				test.Fatalf("want the note %q on every finding, got notes %v", unfixedCase.wantNote, result.Notes)
			}
		})
	}
}

// TestCorrectnessRequireRandomDoorNamesTheDoorsFills: the message of `getRandomValues` names the door's draws of
// bytes and words, and the native source a secret draws from.
func TestCorrectnessRequireRandomDoorNamesTheDoorsFills(test *testing.T) {
	test.Parallel()
	source := "export function fill(bytes: Uint8Array<ArrayBuffer>): void {\n    crypto.getRandomValues(bytes);\n}\n"
	files := randomDoorFiles(randomDoorSubject, source, nil)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireRandomDoor, files, randomDoorSubject)
	rule_testing.ExpectFindings(test, result, "getRandomValues")
	description := result.Diagnostics[0].Message.Description
	for _, part := range []string{"randomBytes(", "fillBytes(", "fillWords(", "NativeRandom", randomDoorModule} {
		if !strings.Contains(description, part) {
			test.Fatalf("the message %q doesn't name %q", description, part)
		}
	}
}

// randomDoorSilentCase is one file the rule leaves alone.
type randomDoorSilentCase struct {
	name    string
	subject string
	source  string
}

// randomDoorSilentCases are the calls that draw nothing from the machine's random, a receiver that is no global, and
// nexus's files that reach it on purpose.
func randomDoorSilentCases() []randomDoorSilentCase {
	jitter := "export function jitter(): number {\n    return Math.random() * 100;\n}\n"
	return []randomDoorSilentCase{
		{"a local Math shadowing the global", randomDoorSubject,
			"const Math = { random: (): number => 0.5 };\nexport function jitter(): number {\n" +
				"    return Math.random();\n}\n"},
		{"a parameter named crypto", randomDoorSubject,
			"export function name(crypto: { randomUUID(): string }): string {\n    return crypto.randomUUID();\n}\n"},
		{"an import named crypto", randomDoorSubject,
			"// Dependencies - Utilities\nimport { crypto } from '../world/World';\n\n" +
				"export function name(): string {\n    return crypto.randomUUID();\n}\n"},
		{"a method named random on another object", randomDoorSubject,
			"class Dice {\n    random(): number {\n        return 4;\n    }\n}\n" +
				"export function roll(dice: Dice): number {\n    return dice.random();\n}\n"},
		{"Math.random read, not called", randomDoorSubject, "export const draw = Math.random;\n"},
		{"a native file in nexus", "libraries/nexus/source/security/random/NativeRandom.ts",
			"export function fill(bytes: Uint8Array<ArrayBuffer>): void {\n" +
				"    globalThis.crypto.getRandomValues(bytes);\n}\n"},
		{"a file in nexus's environment folder", "libraries/nexus/source/environment/BuildEnvironment.ts", jitter},
	}
}

// TestCorrectnessRequireRandomDoorStaysSilent: none of these draws from the machine's random through its global, or
// each is one of nexus's files that reaches it on purpose.
func TestCorrectnessRequireRandomDoorStaysSilent(test *testing.T) {
	test.Parallel()
	for _, silentCase := range randomDoorSilentCases() {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := randomDoorFiles(silentCase.subject, silentCase.source, nil)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireRandomDoor, files, silentCase.subject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestCorrectnessRequireRandomDoorJudgesOnlyAProgramWithTheDoor: a program whose nexus has no Random, or a Random that
// exports neither name or only one, has no door to send a draw through, so none of its files is judged.
func TestCorrectnessRequireRandomDoorJudgesOnlyAProgramWithTheDoor(test *testing.T) {
	test.Parallel()
	source := "export function draws(): [string, number] {\n    return [crypto.randomUUID(), Math.random()];\n}\n"
	cases := []struct {
		name   string
		random string
	}{
		{"no Random mapped", ""},
		{"a Random that exports neither name", "export const randomVersion = 1;\n"},
		{"a Random that exports only randomFraction", "export function randomFraction(): number {\n    return 0;\n}\n"},
		{"a Random that exports only randomUuid", "export function randomUuid(): string {\n    return '';\n}\n"},
	}
	for _, programCase := range cases {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := randomDoorFiles(randomDoorSubject, source, nil)
			if programCase.random == "" {
				delete(files, randomDoorRandomFile)
			} else {
				files[randomDoorRandomFile] = programCase.random
			}
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireRandomDoor, files, randomDoorSubject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// randomDoorNodeGlobals declares Node's `crypto` as `@types/node` does, a global declared from a module.
const randomDoorNodeGlobals = `
export {};
declare global {
    var crypto: {
        randomUUID(): string;
        getRandomValues<Values extends Uint8Array<ArrayBuffer>>(values: Values): Values;
    };
}
`

// TestCorrectnessRequireRandomDoorReadsNodesGlobals: Node's `crypto`, which `@types/node` declares from a module
// inside `declare global`, is the global too, `getRandomValues` reported with no fix and `randomUUID()` fixed.
func TestCorrectnessRequireRandomDoorReadsNodesGlobals(test *testing.T) {
	test.Parallel()
	source := "export function name(bytes: Uint8Array<ArrayBuffer>): string {\n" +
		"    crypto.getRandomValues(bytes);\n    return crypto.randomUUID();\n}\n"
	nodeGlobals := map[string]string{"types/node-globals.d.ts": randomDoorNodeGlobals}
	files := randomDoorFiles(randomDoorSubject, source, nodeGlobals)
	// Node's project has no DOM, so `crypto` is declared only where `@types/node` declares it.
	files["tsconfig.json"] = strings.Replace(randomDoorTsconfig, `["ES2022", "DOM"]`, `["ES2022"]`, 1)
	result := rule_testing.RunTypedFiles(test, CorrectnessRequireRandomDoor, files, randomDoorSubject)
	rule_testing.ExpectFindings(test, result, "getRandomValues", "randomUuid")
	if len(result.Diagnostics[0].Fixes) != 0 {
		test.Fatalf("getRandomValues carries a fix: %+v", result.Diagnostics[0].Fixes)
	}
	want := randomDoorUuidImport + "export function name(bytes: Uint8Array<ArrayBuffer>): string {\n" +
		"    crypto.getRandomValues(bytes);\n    return randomUuid();\n}\n"
	rule_testing.ExpectFixedSource(test, result, want)
	expectDoorTypeChecks(test, files, randomDoorSubject, want)
}
