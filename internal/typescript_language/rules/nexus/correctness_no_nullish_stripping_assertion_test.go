package nexus

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

const correctnessNoNullishStrippingAssertionFile = "/repository/source/CorrectnessNoNullishStrippingAssertion.ts"

// correctnessNoNullishStrippingAssertionTsConfiguration is the fixture program's compiler options, matching
// the tree the rule was measured on in the two that decide its verdicts: `noUncheckedIndexedAccess`,
// which is what puts `undefined` into `options.hours` and `parts[1]`, and the DOM library, which types
// `event.target` as `EventTarget | null`. The harness's default has neither, and without them every
// modeled site below would be silent for a reason that is not the rule's.
const correctnessNoNullishStrippingAssertionTsConfiguration = `{
	"compilerOptions": {
		"strict": true,
		"noUncheckedIndexedAccess": true,
		"target": "ES2022",
		"lib": ["ES2022", "DOM"],
		"moduleDetection": "force",
		"types": []
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// correctnessNoNullishStrippingAssertionPrelude declares every name the cases use, so the checker
// resolves each one and no verdict rests on an unresolved identifier. A parsed flag is a string, a
// bare `--flag`'s `true`, or an object standing for a value not yet taken from the next argument, so a
// flag read is never a plain `string | undefined`. `numberFlag` is the reader the rule's message names.
var correctnessNoNullishStrippingAssertionPrelude = strings.Join([]string{
	"type DeferredFlagValueType = { deferred: true; nextArgument: string; argumentIndex: number };",
	"type FlagsType = Record<string, string | boolean | DeferredFlagValueType>;",
	"declare function numberFlag(flags: FlagsType, key: string, fallback: number): number;",
	"declare function required<T>(value: T, message: string): NonNullable<T>;",
	"declare function use(value: unknown): void;",
	"declare const maybe: string | undefined;",
	"declare const nullable: string | null;",
	"declare const cache: Map<string, string>;",
	"declare const parts: string[];",
	"declare const record: Record<string, unknown>;",
	"declare const formData: FormData;",
	"",
}, "\n")

func correctnessNoNullishStrippingAssertionSource(lines ...string) string {
	return correctnessNoNullishStrippingAssertionPrelude + strings.Join(lines, "\n") + "\n"
}

// correctnessNoNullishStrippingAssertionRunRule builds a one-file program under the fixture tsconfig
// and runs one rule on it. A program per case, so no two cases share interned types: the partition
// with the style rule is decided by type identity, and identity across files is the instrument bug
// that rule's doc comment records.
func correctnessNoNullishStrippingAssertionRunRule(
	test *testing.T,
	subject rule.Rule[rule.NoOptions],
	sourceText string,
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithSetup(test, subject, map[string]string{
		correctnessNoNullishStrippingAssertionFile: sourceText,
	}, correctnessNoNullishStrippingAssertionFile, func(directory string) {
		configurationPath := filepath.Join(directory, "tsconfig.json")
		if writeError := os.WriteFile(
			configurationPath,
			[]byte(correctnessNoNullishStrippingAssertionTsConfiguration),
			0o644,
		); writeError != nil {
			test.Fatalf("writing the fixture tsconfig: %v", writeError)
		}
	})
}

func correctnessNoNullishStrippingAssertionRun(test *testing.T, sourceText string) rule_testing.Result {
	test.Helper()
	return correctnessNoNullishStrippingAssertionRunRule(test, CorrectnessNoNullishStrippingAssertion, sourceText)
}

// correctnessNoNullishStrippingAssertionSpans is every finding's text in source order. The harness
// trims the subject file before writing it, so spans are read from the program's own text.
func correctnessNoNullishStrippingAssertionSpans(result rule_testing.Result) []string {
	diagnostics := append(result.Diagnostics[:0:0], result.Diagnostics...)
	sort.SliceStable(diagnostics, func(left int, right int) bool {
		return diagnostics[left].Range.Pos() < diagnostics[right].Range.Pos()
	})
	text := result.SourceFile.Text()
	spans := make([]string, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		spans = append(spans, text[diagnostic.Range.Pos():diagnostic.Range.End()])
	}
	return spans
}

// correctnessNoNullishStrippingAssertionExpect asserts the findings by message id and by the exact
// text each one points at, in source order, and that none carries a fix.
func correctnessNoNullishStrippingAssertionExpect(test *testing.T, result rule_testing.Result, wantSpans ...string) {
	test.Helper()
	wantIds := make([]string, 0, len(wantSpans))
	for range wantSpans {
		wantIds = append(wantIds, correctnessNoNullishStrippingAssertionId)
	}
	rule_testing.ExpectFindings(test, result, wantIds...)
	for _, diagnostic := range result.Diagnostics {
		if len(diagnostic.Fixes) != 0 || len(diagnostic.Suggestions) != 0 {
			test.Fatalf(
				"expected no fix and no suggestion, got %d and %d",
				len(diagnostic.Fixes),
				len(diagnostic.Suggestions),
			)
		}
	}
	got := correctnessNoNullishStrippingAssertionSpans(result)
	if strings.Join(got, "\x00") != strings.Join(wantSpans, "\x00") {
		test.Fatalf("findings point at %q, want %q", got, wantSpans)
	}
}

// correctnessNoNullishStrippingAssertionReadingWindow picks the window of a weather station's report
// from its command-line flags, the shape the rule was built on in `#c3afxe9`. `fixed` reads the hour
// count through `numberFlag`, which is what the flag readers exist for. The `options.from as string`
// reads stay in both: they sit under `if(options.from && options.until)`, which has already removed
// the undefined, so they are the nearest legitimate shape and must stay silent.
func correctnessNoNullishStrippingAssertionReadingWindow(fixed bool) string {
	hours := "    const hours = parseInt(options.hours as string, 10) || defaultHours;"
	if fixed {
		hours = "    const hours = numberFlag(options, 'hours', defaultHours);"
	}
	return correctnessNoNullishStrippingAssertionSource(
		"type ReportOptionsType = FlagsType;",
		"interface ReadingWindowInterface { fromTime: string; untilTime: string }",
		"export function getReadingWindow(options: ReportOptionsType, defaultHours = 24): ReadingWindowInterface {",
		"    if(options.from && options.until) {",
		"        return { fromTime: options.from as string, untilTime: options.until as string };",
		"    }",
		hours,
		"    return { fromTime: `${hours}hoursAgo`, untilTime: 'now' };",
		"}",
		"export function getWindowLabel(options: ReportOptionsType, defaultHours = 24): string {",
		"    if(options.from && options.until) return `${options.from as string} until ${options.until as string}`;",
		hours,
		"    return `past ${hours} hours`;",
		"}",
	)
}

// correctnessNoNullishStrippingAssertionShelving reads a library catalog's shelving settings. The
// outer read already rules out `null` with a truthiness test and stays silent in both forms; the inner
// one tests only `typeof === 'object'`, which `null` passes, so a shelf configured with `overrides:
// null` hands `null` on as a record. `fixed` adds the missing `!== null`.
func correctnessNoNullishStrippingAssertionShelving(fixed bool) string {
	inner := "            typeof shelfFromSettings.overrides === 'object'"
	if fixed {
		inner += " && shelfFromSettings.overrides !== null"
	}
	return correctnessNoNullishStrippingAssertionSource(
		"export function resolveShelving(settings: Record<string, unknown>) {",
		"    const shelfFromSettings =",
		"        settings.shelfFrom && typeof settings.shelfFrom === 'object'",
		"            ? (settings.shelfFrom as Record<string, unknown>)",
		"            : null;",
		"    if(shelfFromSettings) {",
		"        const placementSettings =",
		inner,
		"                ? (shelfFromSettings.overrides as Record<string, unknown>)",
		"                : shelfFromSettings;",
		"        return placementSettings;",
		"    }",
		"    return null;",
		"}",
	)
}

// correctnessNoNullishStrippingAssertionNoteDialog focuses the first field of a dialog once it opens,
// reading the dialog from the event. `fixed` narrows with `instanceof`.
func correctnessNoNullishStrippingAssertionNoteDialog(fixed bool) string {
	body := []string{
		"    const dialogElement = event.target as HTMLElement;",
		"    const noteField = dialogElement.querySelector('textarea');",
	}
	if fixed {
		body = []string{
			"    if(!(event.target instanceof HTMLElement)) return;",
			"    const noteField = event.target.querySelector('textarea');",
		}
	}
	lines := []string{"export function focusNoteField(event: Event) {"}
	lines = append(lines, body...)
	lines = append(lines,
		"    setTimeout(function() {",
		"        noteField?.focus();",
		"    }, 50);",
		"}",
	)
	return correctnessNoNullishStrippingAssertionSource(lines...)
}

// The report window flags, before the fix: both hour-count reads are reported, the narrowed window
// reads are not.
func TestCorrectnessNoNullishStrippingAssertionFiresOnReadingWindowHours(test *testing.T) {
	test.Parallel()

	result := correctnessNoNullishStrippingAssertionRun(
		test,
		correctnessNoNullishStrippingAssertionReadingWindow(false),
	)
	correctnessNoNullishStrippingAssertionExpect(test, result, "options.hours as string", "options.hours as string")
}

func TestCorrectnessNoNullishStrippingAssertionStaysSilentOnFixedReadingWindowHours(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(
		test,
		correctnessNoNullishStrippingAssertionRun(test, correctnessNoNullishStrippingAssertionReadingWindow(true)),
	)
}

// The `typeof null === 'object'` read, before the fix: the inner assertion is reported, the outer
// one, already guarded by truthiness, is not.
func TestCorrectnessNoNullishStrippingAssertionFiresOnShelvingOverrides(test *testing.T) {
	test.Parallel()

	result := correctnessNoNullishStrippingAssertionRun(test, correctnessNoNullishStrippingAssertionShelving(false))
	correctnessNoNullishStrippingAssertionExpect(
		test,
		result,
		"shelfFromSettings.overrides as Record<string, unknown>",
	)
}

func TestCorrectnessNoNullishStrippingAssertionStaysSilentOnFixedShelvingOverrides(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(
		test,
		correctnessNoNullishStrippingAssertionRun(test, correctnessNoNullishStrippingAssertionShelving(true)),
	)
}

// The dialog focus handler, before the fix: `event.target` is `EventTarget | null`.
func TestCorrectnessNoNullishStrippingAssertionFiresOnNoteDialog(test *testing.T) {
	test.Parallel()

	result := correctnessNoNullishStrippingAssertionRun(test, correctnessNoNullishStrippingAssertionNoteDialog(false))
	correctnessNoNullishStrippingAssertionExpect(test, result, "event.target as HTMLElement")
}

func TestCorrectnessNoNullishStrippingAssertionStaysSilentOnFixedNoteDialog(test *testing.T) {
	test.Parallel()

	rule_testing.ExpectClean(
		test,
		correctnessNoNullishStrippingAssertionRun(test, correctnessNoNullishStrippingAssertionNoteDialog(true)),
	)
}

func TestCorrectnessNoNullishStrippingAssertionFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
		want  []string
	}{
		{"a Map read narrowed to a literal union", []string{
			"export const state = cache.get('job') as 'Ready' | 'Stale';",
		}, []string{"cache.get('job') as 'Ready' | 'Stale'"}},
		{"the angle-bracket spelling", []string{
			"export const state = <'Ready' | 'Stale'>cache.get('job');",
		}, []string{"<'Ready' | 'Stale'>cache.get('job')"}},
		{"a DOM lookup that may find nothing", []string{
			"export const canvas = document.getElementById('canvas') as HTMLCanvasElement;",
		}, []string{"document.getElementById('canvas') as HTMLCanvasElement"}},
		{"a form field, null when absent and a File when uploaded", []string{
			"export const titleQuery = formData.get('titleQuery') as string;",
		}, []string{"formData.get('titleQuery') as string"}},
		{"an unchecked array element", []string{
			"export const status = parts[1] as 'Draft' | 'Approved';",
		}, []string{"parts[1] as 'Draft' | 'Approved'"}},
		{"an optional chain", []string{
			"declare const routeParameters: { shelfId?: string } | undefined;",
			"export const shelfId = routeParameters?.shelfId as 'shelf';",
		}, []string{"routeParameters?.shelfId as 'shelf'"}},
		{"a fallback right after it, the as twin of a non-null asserted coalesce", []string{
			"type BindingType = 'Cloth' | 'Paper';",
			"export const binding = (maybe as BindingType) ?? 'Cloth';",
		}, []string{"maybe as BindingType"}},
		{"unknown narrowed past null leaves undefined behind", []string{
			"export const rainfall = record.rainfall_millimeters === null ? null : (record.rainfall_millimeters as number);",
		}, []string{"record.rainfall_millimeters as number"}},
		{"null removed, undefined never present", []string{
			"export const value = nullable as 'on' | 'off';",
		}, []string{"nullable as 'on' | 'off'"}},
		{"an asserted type parameter constrained to non-nullish", []string{
			"export function read<KeyType extends string>(): KeyType {",
			"    return maybe as KeyType;",
			"}",
		}, []string{"maybe as KeyType"}},
		{"an assertion read for a member that is then written", []string{
			"type ShelfSlotType = { kind: 'stack'; volumes: number[] } | { kind: 'label'; text: string };",
			"declare const slots: ShelfSlotType[];",
			"export function clear(slotIndex: number) {",
			"    (slots[slotIndex] as { kind: 'stack'; volumes: number[] }).volumes = [];",
			"}",
		}, []string{"slots[slotIndex] as { kind: 'stack'; volumes: number[] }"}},
		{"widened past the original while dropping undefined", []string{
			"export const value = maybe as string | number;",
		}, []string{"maybe as string | number"}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := correctnessNoNullishStrippingAssertionRun(
				test,
				correctnessNoNullishStrippingAssertionSource(testCase.lines...),
			)
			correctnessNoNullishStrippingAssertionExpect(test, result, testCase.want...)
		})
	}
}

func TestCorrectnessNoNullishStrippingAssertionStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		lines []string
	}{
		{"the pure removal, which is the style rule's", []string{
			"export const name = maybe as string;",
		}},
		{"the pure removal of a literal union through an alias", []string{
			"type StateType = 'Ready' | 'Stale';",
			"declare const state: StateType | undefined;",
			"export const ready = state as StateType;",
		}},
		{"undefined kept in the asserted type", []string{
			"export const state = maybe as 'Ready' | undefined;",
		}},
		{"null kept in the asserted type", []string{
			"export const value = nullable as 'on' | null;",
		}},
		{"asserting to any", []string{
			"export const value = maybe as any;",
		}},
		{"asserting to unknown, then onward", []string{
			"export const value = maybe as unknown as number;",
		}},
		{"asserting from unknown, a column read off an untyped row", []string{
			"export const rainfall = record.rainfall_millimeters as number;",
		}},
		{"asserting from any", []string{
			"export const parsed = JSON.parse('{}') as { name: string };",
		}},
		{"narrowed first, so nothing nullish is left (the report window's range)", []string{
			"if(maybe !== undefined) {",
			"    use(maybe as 'Ready');",
			"}",
		}},
		{"truthiness guarding the read (the shelving settings' outer read)", []string{
			"export const shelfFrom = record.shelfFrom && typeof record.shelfFrom === 'object'",
			"    ? (record.shelfFrom as Record<string, unknown>)",
			"    : null;",
		}},
		{"the fix through required", []string{
			"export const state = required(cache.get('job'), 'The job was enqueued above.') as 'Ready' | 'Stale';",
		}},
		{"as const on a nullable, a tsc error the rule must still decline", []string{
			"export const name = maybe as const;",
		}},
		{"an assignment target, which writes rather than reads", []string{
			"declare const holder: { value?: string | number };",
			"(holder.value as string) = 'set';",
		}},
		{"an all-nullish placeholder into a type parameter, as for a response with no body", []string{
			"export function empty<ResponseType>(): ResponseType {",
			"    return null as ResponseType;",
			"}",
		}},
		{"an unconstrained type parameter, which a caller may instantiate with undefined", []string{
			"declare const store: Map<string, unknown>;",
			"export function read<ValueType>(source: Map<string, ValueType>): ValueType {",
			"    return source.get('key') as ValueType;",
			"}",
		}},
		{"an unconstrained type parameter that is not the original's own", []string{
			"export function read<ValueType>(): ValueType {",
			"    return maybe as ValueType;",
			"}",
		}},
		{"an indexed access with no constraint to read", []string{
			"export function pick<ShapeType, KeyType extends keyof ShapeType>(shape: Partial<ShapeType>, key: KeyType): ShapeType[KeyType] {",
			"    return shape[key] as ShapeType[KeyType];",
			"}",
		}},
		{"as never, the escape hatch", []string{
			"declare function flagValue(name: string): string | undefined;",
			"type GaugeType = 'Manual' | 'Tipping';",
			"export const gauge: { kind: GaugeType } = { kind: (flagValue('--gauge') as never) ?? 'Manual' };",
		}},
		{"a void result, which is ignored rather than absent", []string{
			"declare function callback(): void | Promise<void>;",
			"export const pending = callback() as Promise<void>;",
		}},
		{"a placeholder made from undefined alone", []string{
			"export const placeholder = undefined as 'Ready';",
		}},
		{"asserting to void", []string{
			"export const ignored = maybe as void;",
		}},
		{"satisfies, which asserts nothing", []string{
			"export const name = maybe satisfies string | undefined;",
		}},
		{"a non-null assertion, which is no-non-null-assertion's", []string{
			"export const name = maybe!;",
		}},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, correctnessNoNullishStrippingAssertionRun(
				test,
				correctnessNoNullishStrippingAssertionSource(testCase.lines...),
			))
		})
	}
}

// The partition: on every cast, at most one of this rule and `non-nullable-type-assertion-style`
// reports, and each reports the casts it owns. Both rules run on the same program text, one program per
// rule, with the cast that must be reported named for each.
func TestCorrectnessNoNullishStrippingAssertionNeverReportsTheStyleRulesCast(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name      string
		line      string
		span      string
		styleOwns bool
		thisOwns  bool
	}{
		{"pure removal", "export const name = maybe as string;", "maybe as string", true, false},
		{"pure removal of null", "export const name = nullable as string;", "nullable as string", true, false},
		{
			"pure removal through an alias",
			"type StateType = 'Ready' | 'Stale'; declare const state: StateType | undefined; export const ready = state as StateType;",
			"state as StateType",
			true,
			false,
		},
		{"removal and narrowing", "export const state = maybe as 'Ready';", "maybe as 'Ready'", false, true},
		{
			"removal and widening",
			"export const value = maybe as string | number;",
			"maybe as string | number",
			false,
			true,
		},
		{
			"a Map read narrowed",
			"export const state = cache.get('job') as 'Ready' | 'Stale';",
			"cache.get('job') as 'Ready' | 'Stale'",
			false,
			true,
		},
		{"undefined kept", "export const state = maybe as string | undefined;", "", false, false},
	}

	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			source := correctnessNoNullishStrippingAssertionSource(testCase.line)

			thisResult := correctnessNoNullishStrippingAssertionRun(test, source)
			styleResult := correctnessNoNullishStrippingAssertionRunRule(
				test,
				typescript.NonNullableTypeAssertionStyle,
				source,
			)

			if testCase.thisOwns {
				correctnessNoNullishStrippingAssertionExpect(test, thisResult, testCase.span)
			} else {
				rule_testing.ExpectClean(test, thisResult)
			}

			styleSpans := correctnessNoNullishStrippingAssertionSpans(styleResult)
			wantStyleSpans := []string{}
			if testCase.styleOwns {
				wantStyleSpans = []string{testCase.span}
			}
			if strings.Join(styleSpans, "\x00") != strings.Join(wantStyleSpans, "\x00") {
				test.Fatalf("the style rule reported %q, want %q", styleSpans, wantStyleSpans)
			}
		})
	}
}

// The message gives the repairs in the order `no-non-null-assertion` does, since the two rules report
// the same claim in two spellings: guard it, fix the type, then the proof with its reason. The proof is nexus's
// `required` where the project can import it, imported yet or not, and a check that throws anywhere else, which names
// nothing of nexus's.
func TestCorrectnessNoNullishStrippingAssertionMessageGivesTheRepairsInOrder(test *testing.T) {
	test.Parallel()
	const source = "declare const held: string | undefined;\nexport const state = held as 'Ready';\n"
	for name, row := range map[string]struct {
		files map[string]string
		parts []string
		lacks []string
	}{
		"nexus with Assert": {unimportedNexus(source, "errors/Assert"), []string{"guard it", "fix the type",
			"`stringFlag` or `numberFlag`",
			"`required(value, 'why it is present')` from `@nexus/source/errors/Assert`"},
			[]string{"throw new Error"}},
		"nexus with no Assert": {unimportedNexus(source), []string{"guard it", "fix the type",
			"`if(value === undefined) { throw new Error('why it is present'); }`"},
			[]string{"@nexus", "stringFlag", "required("}},
		"a project of no nexus": {map[string]string{unimportedNexusSubject: source}, []string{"guard it",
			"fix the type", "`if(value === undefined) { throw new Error('why it is present'); }`"},
			[]string{"@nexus", "stringFlag", "required("}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, CorrectnessNoNullishStrippingAssertion, row.files,
				unimportedNexusSubject)
			if len(result.Diagnostics) == 0 {
				test.Fatal("want a finding to read the message from")
			}
			text := result.Diagnostics[0].Message.Description
			rest := text
			for _, part := range row.parts {
				index := strings.Index(rest, part)
				if index < 0 {
					test.Fatalf("message lacks %q after the parts before it:\n%s", part, text)
				}
				rest = rest[index+len(part):]
			}
			for _, words := range row.lacks {
				if strings.Contains(text, words) {
					test.Errorf("message says %q:\n%s", words, text)
				}
			}
		})
	}
}

// The plain proof checks for what the assertion strips, so somebody who writes the check the message spells, as it
// spells it, has a value that compiles and an assertion with nothing left to report.
func TestCorrectnessNoNullishStrippingAssertionPlainProofHoldsToTheLetter(test *testing.T) {
	test.Parallel()
	for missing, isMissing := range map[string]string{
		"undefined":        "value === undefined",
		"null":             "value === null",
		"null | undefined": "value === undefined || value === null",
	} {
		test.Run(missing, func(test *testing.T) {
			test.Parallel()
			const use = "export const state = value as 'Ready';\nexport const size = value.length;\n"
			declared := "declare const value: string | " + missing + ";\n"
			run := func(source string) (map[string]string, rule_testing.Result) {
				files := unimportedNexus(source)
				return files, rule_testing.RunTypedFiles(test, CorrectnessNoNullishStrippingAssertion, files,
					unimportedNexusSubject)
			}
			files, reported := run(declared + use)
			rule_testing.ExpectFindings(test, reported, correctnessNoNullishStrippingAssertionId)
			if len(rule_testing.TypeErrors(test, files)) == 0 {
				test.Fatal("the value compiles unchecked, so the check below would prove nothing")
			}
			check := "if(" + isMissing + ") { throw new Error('why it is present'); }"
			if said := reported.Diagnostics[0].Message.Description; !strings.Contains(said, "`"+check+"`") {
				test.Fatalf("the message doesn't spell %q:\n%s", check, said)
			}
			files, repaired := run(declared + check + "\n" + use)
			rule_testing.ExpectClean(test, repaired)
			if errors := rule_testing.TypeErrors(test, files); len(errors) != 0 {
				test.Errorf("the check as the message spells it leaves %q", errors)
			}
		})
	}
}
