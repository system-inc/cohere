package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// integerFiles is a typed program around one subject file with ES2022's library loaded, so a name the platform
// declares, `parseInt`, `BigInt`, `Int8Array`, `Intl` and DataView's `getInt8`, resolves to the library's declaration.
func integerFiles(source string) map[string]string {
	return map[string]string{
		"subject.ts": source,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"] }, ` +
			`"include": ["subject.ts"] }`,
	}
}

// `int` is refused in our own names, advising integer, and its plural `ints` integers, with no fix, since a name may
// mean an interrupt (#hgf0d5c). The platform's spellings keep theirs by what a name resolves to: `parseInt`, `BigInt`,
// `Int8Array`, `BigInt64Array` and `Intl` are the library's, called or read and never declared here, a key a literal
// writes where DataView's type declares it, and a static method restating the Number constructor's `parseInt`, are the
// library's member, and a member of an External type is the outside contract's. A name of ours that quotes a
// platform's whole name holds it as an allowed segment, `bytesToBigInt`. The words that only hold `int`'s letters read
// clean. Each row names the text every finding covers, in order, and the message the first one carries.
func TestConsistencyNoAbbreviatedIdentifierAdvisesIntegerAndKeepsThePlatformsNames(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         []string
		message      string
	}{
		{
			"int as the whole name, judged at its declaration and not at its read",
			"export function double(int: number) { return int * 2; }\n",
			[]string{"int"},
			`Use "Integer" for an integer`,
		},
		{
			"int as a prefix",
			"export const intValue = 1;\n",
			[]string{"intValue"},
			`Use "Integer" for an integer`,
		},
		{
			"Int as a suffix",
			"export function toInt(text: string) { return Number(text); }\n",
			[]string{"toInt"},
			`Use "Integer" for an integer`,
		},
		{
			"Int as a segment closed by a digit",
			"export function readInt16() { return 1; }\n",
			[]string{"readInt16"},
			`Use "Integer" for an integer`,
		},
		{
			"ints, the plural",
			"export const ints: number[] = [];\n",
			[]string{"ints"},
			`Use "Integers" for integers`,
		},
		// The library declares each of these, so a file that calls, constructs or reads one declares nothing, and the
		// one name the file declares for it is ours.
		{
			"the platform's parseInt, BigInt, typed arrays and Intl, beside a name we give one",
			"export const parsed = parseInt('7', 10) + Number.parseInt('8', 10);\n" +
				"export const big: bigint = BigInt(9);\nexport const small = new Int8Array(4);\n" +
				"export const wide = new BigInt64Array(2);\nexport const formatter = new Intl.NumberFormat('en');\n" +
				"export const toInt = parseInt;\n",
			[]string{"toInt"},
			`Use "Integer" for an integer`,
		},
		// A name of ours quoting a platform's whole name means the platform's thing, and a bare `Int` beside them is
		// ours.
		{
			"names of ours that quote the platform's whole names, beside a bare Int of ours",
			"export function bytesToBigInt(bytes: number[]): bigint { return BigInt(bytes.length); }\n" +
				"export const bigIntPowerOfTen = 10n;\nexport function isAParseIntCallee() { return true; }\n" +
				"export function toInt32(value: number) { return value | 0; }\nexport const readInt32Array = 1;\n" +
				"export const maxInt = 2;\n",
			[]string{"maxInt"},
			`Use "Integer" for an integer`,
		},
		// DataView's type declares `getInt8` and `getInt16`, so a literal it types writes the library's keys.
		{
			"a literal typed by DataView's members",
			"export const reader: Pick<DataView, 'getInt8' | 'getInt16'> = " +
				"{ getInt8: () => 0, getInt16: () => 0 };\n",
			nil,
			"",
		},
		// A key DataView does not declare is ours, which shows the library resolves: an unresolved contextual
		// type would leave every key unjudged.
		{
			"control, a key DataView's type does not declare",
			"export const reader: Pick<DataView, 'getInt8'> = { getInt8: () => 0, readInt24: () => 0 };\n",
			[]string{"readInt24"},
			`Use "Integer" for an integer`,
		},
		// The static method's name is the Number constructor's `parseInt`, and a static Number does not declare is the
		// class's own.
		{
			"a static method restating Number's parseInt beside one of the class's own",
			"export class Numeral extends Number {\n" +
				"    static parseInt(text: string) { return Number.parseInt(text, 10); }\n" +
				"    static toInt(text: string) { return Number(text); }\n}\n",
			[]string{"toInt"},
			`Use "Integer" for an integer`,
		},
		// An outside service's spelling keeps it, and our own is judged at its declaration.
		{
			"an External interface's maxInt key",
			"interface CounterExternalInterface { maxInt: number } " +
				"export const counter: CounterExternalInterface = { maxInt: 7 };\n",
			nil,
			"",
		},
		{
			"control, a maxInt key of our own interface",
			"interface CounterShape { maxInt: number } export const counter: CounterShape = { maxInt: 7 };\n",
			[]string{"maxInt"},
			`Use "Integer" for an integer`,
		},
		// Each form needs a word boundary after `int`, and a suffix or a segment its capital.
		{
			"words that hold int's letters",
			"export const interval = 1;\nexport const isInternal = true;\nexport const integerValue = 2;\n" +
				"export const InterfaceName = 'a';\nexport const userIntent = 'b';\nexport const showHint = true;\n" +
				"export const printLine = 3;\nexport const endpoint = '/';\nexport const MAX_INT = 4;\n" +
				"export const readUint16 = 5;\n",
			nil,
			"",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				integerFiles(testCase.source),
				"subject.ts",
			)
			covered := []string{}
			for _, diagnostic := range result.Diagnostics {
				covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
				// A word with two meanings is never fixed, since only its author knows which one is meant.
				if len(diagnostic.Fixes) != 0 {
					test.Errorf("a finding offered a fix at %q", covered[len(covered)-1])
				}
			}
			if strings.Join(covered, ",") != strings.Join(testCase.want, ",") {
				test.Fatalf("expected findings at %v, got %v", testCase.want, covered)
			}
			if testCase.message == "" {
				return
			}
			description := result.Diagnostics[0].Message.Description
			if !strings.Contains(description, testCase.message) {
				test.Errorf("expected the message to contain %q, got %q", testCase.message, description)
			}
		})
	}
}
