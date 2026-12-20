package adamic

import (
	"crypto/sha256"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// exactMarkerFingerprintOver is single-spread's program fingerprint over files, read through a probe that runs the
// rule's own ProgramFingerprint with the view the walk hands it.
func exactMarkerFingerprintOver(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := SingleSpread
	probe.Run = func(ruleContext rule.Context, given rule.Given[rule.NoOptions]) rule.Listeners {
		fingerprint = SingleSpread.ProgramFingerprint(ruleContext.Program, given)
		return nil
	}
	rule_testing.RunTypedFilesWithSetup(test, probe, files, "Case.ts", writeAdamicSupport(test))
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// TestExactContractFingerprintIgnoresTheTag: the `@exact` tag is read only in its own file, to be refused there, so a
// tag in a file nothing imports leaves the fingerprint where it was, as an edit holding no marker does (#6bjfem3).
func TestExactContractFingerprintIgnoresTheTag(test *testing.T) {
	test.Parallel()
	const caseSource = "export const value = { a: 1 };\n"
	untagged := exactMarkerFingerprintOver(test, map[string]string{
		"Case.ts": caseSource, "Other.ts": "export function other(shape: { a: number }): number { return 1; }\n",
	})
	tagged := exactMarkerFingerprintOver(test, map[string]string{
		"Case.ts":  caseSource,
		"Other.ts": "/** @exact shape */\nexport function other(shape: { a: number }): number { return 1; }\n",
	})
	if tagged != untagged {
		test.Error("a tag in a file nothing imports moved the fingerprint, though no rule reads it beyond its file")
	}
	edited := exactMarkerFingerprintOver(test, map[string]string{
		"Case.ts": caseSource, "Other.ts": "export function other(shape: { a: number }): number { return 2; }\n",
	})
	if edited != untagged {
		test.Error("an edit holding no marker moved the fingerprint, so every file would run again on any edit")
	}
}

// TestExactContractFingerprintMovesWithAHolder (#3b0v08n): the holder set reads the names of every holder of a
// property declared exact, in files a file's import closure may not hold, so the fingerprint moves with a holder's
// file and stays put for an edit to a file that can declare none.
func TestExactContractFingerprintMovesWithAHolder(test *testing.T) {
	test.Parallel()
	const marker = "export type ExactType<T> = T;\n"
	holderOf := func(property string) string {
		return "import type { ExactType } from './Markers.ts';\n" +
			"export interface Holder { readonly " + property + ": ExactType<{ a: number }> }\n"
	}
	fingerprintOf := func(holder string, other string) [sha256.Size]byte {
		return exactMarkerFingerprintOver(test, map[string]string{
			"Case.ts": "export const value = 1;\n", "Markers.ts": marker, "Holder.ts": holder, "Other.ts": other,
		})
	}
	before := fingerprintOf(holderOf("shape"), "export const other = 1;\n")
	if fingerprintOf(holderOf("facts"), "export const other = 1;\n") == before {
		test.Error("a holder's property renamed in a file nothing imports left the fingerprint where it was")
	}
	if fingerprintOf(holderOf("shape"), "export const other = 2;\n") != before {
		test.Error("an edit to a file that can declare no holder moved the fingerprint")
	}
}

// TestSingleSpreadRefusesTheTagInAProgramWithNoMarker: the refusal reads the tag's own file and nothing else, so a
// program holding no marker, whose contract checks the gate spares, still has its tag reported, a bare one on a
// property and one naming a parameter alike (#6bjfem3).
func TestSingleSpreadRefusesTheTagInAProgramWithNoMarker(test *testing.T) {
	test.Parallel()
	const source = "/** @exact shape */\nexport function named(shape: { a: number }): object { return shape; }\n" +
		"export interface Holder {\n\t/** @exact */\n\treadonly shape: { a: number };\n}\n"
	result := runGuarded(test, map[string]string{"Case.ts": source}, heldGuardsOn)
	rule_testing.ExpectFindings(test, result, "contractTag", "contractTag")
	expectSpans(test, source, result, "@exact shape ", "@exact ")
}

// TestSingleSpreadJudgesAFieldOverrideInAProgramWithNoMarker: a field held exact needs no marker, so a program
// holding none still has its overriding fields judged, while the rest of the contract is spared.
func TestSingleSpreadJudgesAFieldOverrideInAProgramWithNoMarker(test *testing.T) {
	test.Parallel()
	const source = `declare const wide: { a: number };
class Holder { readonly shape = { a: 1 }; }
class Loose extends Holder { override readonly shape: { a: number } = wide; }
`
	result := runGuarded(test, map[string]string{"Case.ts": source}, heldGuardsOn)
	rule_testing.ExpectFindings(test, result, "inexactFieldOverride")
	expectSpans(test, source, result, "shape")
}

// TestExactContractFingerprintMovesWithTheFirstMarker: a program whose only contract is an ExactType marker is one
// whose contract is checked, so the marker's home moves the fingerprint, and a misplaced marker is still reported
// (#6bjfem3).
func TestExactContractFingerprintMovesWithTheFirstMarker(test *testing.T) {
	test.Parallel()
	const caseSource = "export const value = { a: 1 };\n"
	unmarked := exactMarkerFingerprintOver(test, map[string]string{
		"Case.ts": caseSource, "Other.ts": "export function other(shape: { a: number }): number { return 1; }\n",
	})
	marked := exactMarkerFingerprintOver(test, map[string]string{
		"Case.ts": caseSource, "Markers.ts": exactMarkerHome,
	})
	if marked == unmarked {
		test.Error("a program holding the ExactType marker left the fingerprint where it was, so its first marker " +
			"would replay findings judged with the contract's checks off")
	}
	const misplaced = "import type { ExactType } from './Markers.ts';\n" +
		"export const made: ExactType<{ a: number }> = { a: 1 };\n"
	result := runGuarded(test, map[string]string{"Case.ts": misplaced, "Markers.ts": exactMarkerHome}, heldGuardsOn)
	rule_testing.ExpectFindings(test, result, "misplacedExactMarker")
}

// TestTheExactGateOpensWhereverTheMarkerCanGrantTrust: the gate and the marker's trust share one switch, so the gate
// opens on a program whose only markers reach a body through a name no file's text spells: a declaration file
// re-exporting the marker under another name, and a marker and home spelled with a unicode escape. In both the body's
// spread is trusted, so each call passing a value the contract can't see is exact is reported. With the gate closed
// while the trust stands, both would pass in silence.
func TestTheExactGateOpensWhereverTheMarkerCanGrantTrust(test *testing.T) {
	test.Parallel()
	const caller = `declare const base: { z: number };
declare const wide: { a: number };
export function marked(shape: Exact<{ a: number }>): object {
	return { ...base, ...shape };
}
marked(wide);
`
	for name, files := range map[string]map[string]string{
		"a declaration file's renamed re-export": {
			"Case.ts":      "import type { Exact } from './Renamed.js';\n" + caller,
			"Home.d.ts":    "export type ExactType<T> = T;\n",
			"Renamed.d.ts": "export type { ExactType as Exact } from './Home.js';\n",
		},
		"a unicode escape": {
			"Case.ts": "import type { Exact\\u0054ype as Exact } from './Home.ts';\n" + caller,
			"Home.ts": "export type Exact\\u0054ype<T> = T;\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runGuarded(test, files, heldGuardsOn)
			rule_testing.ExpectFindings(test, result, "inexactArgument")
			expectSpans(test, files["Case.ts"], result, "wide")
		})
	}
}

// TestTheExactGateOpensWhereverAMarkedResultIsTrusted (#3b0v08n): a result declared exact is trusted by the same
// resolution a marked parameter is, so the gate opens on a program whose only marker reaches a result through a name no
// file's text spells, and the body's return of a value the contract can't see is exact is reported. With the gate
// closed while the trust stands, every call would hand that value on as exact in silence.
func TestTheExactGateOpensWhereverAMarkedResultIsTrusted(test *testing.T) {
	test.Parallel()
	const maker = `declare const loose: { a: number };
export function make(): Exact<{ a: number }> {
	return loose;
}
`
	for name, files := range map[string]map[string]string{
		"a declaration file's renamed re-export": {
			"Case.ts":      "import type { Exact } from './Renamed.js';\n" + maker,
			"Home.d.ts":    "export type ExactType<T> = T;\n",
			"Renamed.d.ts": "export type { ExactType as Exact } from './Home.js';\n",
		},
		"a unicode escape": {
			"Case.ts": "import type { Exact\\u0054ype as Exact } from './Home.ts';\n" + maker,
			"Home.ts": "export type Exact\\u0054ype<T> = T;\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runGuarded(test, files, heldGuardsOn)
			rule_testing.ExpectFindings(test, result, "inexactReturn")
			expectSpans(test, files["Case.ts"], result, "loose")
		})
	}
}

// TestExactMarkerInADeclarationFileIsReported: a declaration file's marker is never read, and it is reported where it
// is written, so a reader sees why it grants nothing.
func TestExactMarkerInADeclarationFileIsReported(test *testing.T) {
	test.Parallel()
	const declarations = `import type { ExactType } from './Markers.ts';
export declare function declared(shape: ExactType<{ a: number }>): object;
`
	result := rule_testing.RunTypedFilesGuarded(test, SingleSpread, map[string]string{
		"Declared.d.ts": declarations, "Markers.ts": exactMarkerHome, "tsconfig.json": adamicConfiguration,
		"package.json": `{ "type": "module" }`,
	}, "Declared.d.ts", rule.Given[rule.NoOptions]{}, heldGuardsOn)
	rule_testing.ExpectFindings(test, result, "declaredExactMarker")
	expectSpans(test, declarations, result, "ExactType<{ a: number }>")
}
