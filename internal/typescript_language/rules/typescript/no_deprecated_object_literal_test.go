package typescript

import "testing"

// noDeprecatedSettingsDeclarations is the subject most rows below share: one deprecated member, one
// that is not, and a function whose parameter gives a literal argument its contextual type.
const noDeprecatedSettingsDeclarations = "" +
	"interface SettingsInterface {\n" +
	"  /** @deprecated Use timeoutMilliseconds instead. */\n" +
	"  timeout?: number;\n" +
	"  timeoutMilliseconds?: number;\n" +
	"}\n" +
	"declare function configure(settings: SettingsInterface): void;\n"

// noDeprecatedShapeSource writes a literal to a union whose members disagree: only SquareInterface
// declares `side`, and it deprecates it.
const noDeprecatedShapeSource = "" +
	"interface CircleInterface {\n" +
	"  radius: number;\n" +
	"}\n" +
	"interface SquareInterface {\n" +
	"  /** @deprecated Use width instead. */\n" +
	"  side?: number;\n" +
	"  width: number;\n" +
	"}\n" +
	"const square: CircleInterface | SquareInterface = { side: 1, width: 1 };\n"

// TestNoDeprecatedReadsAnObjectLiteralKeyAgainstItsContextualType covers upstream's Property listener,
// `checkObjectLiteralProperty` in typescript-eslint 8.73 (#6asy9e8).
//
// A key in an object literal names a property of the type the literal is written to, and the tag is
// on that type's member. The literal's own type has a property of the same name declared by the key
// itself, untagged, so a rule that asks it is silent on every row that reports here while the control
// read keeps reporting: that was this rule until this test, and the generic `Readonly` intersection
// row is the shape typescript-eslint's own RuleCreator takes, `defaultOptions` beside `create`.
//
// Every expectation, place included, is what typescript-eslint 8.73.0 printed through ESLint 10.15
// for the same text under the harness's compiler options, and the five rows on unions what 8.74.0
// printed through ESLint 10.16.
func TestNoDeprecatedReadsAnObjectLiteralKeyAgainstItsContextualType(test *testing.T) {
	test.Parallel()

	timeoutFinding := func(line int, column int) noDeprecatedFinding {
		return noDeprecatedFinding{
			messageId: "deprecatedWithReason",
			name:      "timeout",
			reason:    "Use timeoutMilliseconds instead.",
			line:      line,
			column:    column,
		}
	}

	sideFinding := noDeprecatedFinding{
		messageId: "deprecatedWithReason",
		name:      "side",
		reason:    "Use width instead.",
		line:      9,
		column:    53,
	}

	cases := []noDeprecatedCase{
		{
			name:       "a key in an argument, against a plain parameter type",
			sourceText: noDeprecatedSettingsDeclarations + "configure({ timeout: 5, timeoutMilliseconds: 5 });\n",
			expected:   []noDeprecatedFinding{timeoutFinding(7, 13)},
		},
		{
			name: "a key in an argument, against a generic Readonly intersection",
			sourceText: "" +
				"interface BuilderInterface<Value> {\n" +
				"  build: (value: Value) => Value;\n" +
				"  /** @deprecated Use meta.defaults instead. */\n" +
				"  defaults?: Readonly<Value>;\n" +
				"}\n" +
				"declare function makeBuilder<Value>(\n" +
				"  options: Readonly<BuilderInterface<Value> & { label: string }>,\n" +
				"): string;\n" +
				"makeBuilder({\n" +
				"  label: 'first',\n" +
				"  defaults: [1],\n" +
				"  build(value: number[]) {\n" +
				"    return value;\n" +
				"  },\n" +
				"});\n",
			// `label` and `build` sit beside it untagged, through the same mapped type and
			// intersection, and stay silent.
			expected: []noDeprecatedFinding{{
				messageId: "deprecatedWithReason",
				name:      "defaults",
				reason:    "Use meta.defaults instead.",
				line:      11,
				column:    3,
			}},
		},
		{
			name:       "a key in a literal written to an annotated variable",
			sourceText: noDeprecatedSettingsDeclarations + "const annotated: SettingsInterface = { timeout: 3 };\n",
			expected:   []noDeprecatedFinding{timeoutFinding(7, 40)},
		},
		{
			name: "a shorthand key, whose binding is not deprecated",
			sourceText: noDeprecatedSettingsDeclarations +
				"const timeout = 1;\n" +
				"configure({ timeout });\n",
			// Once: the key reports through the contextual type, and the binding it reads, an
			// untagged local, does not.
			expected: []noDeprecatedFinding{timeoutFinding(8, 13)},
		},
		{
			name: "a method shorthand",
			sourceText: "" +
				"interface RunnerInterface {\n" +
				"  /** @deprecated */\n" +
				"  start(): void;\n" +
				"  stop(): void;\n" +
				"}\n" +
				"const runner: RunnerInterface = { start() {}, stop() {} };\n",
			expected: []noDeprecatedFinding{{messageId: "deprecated", name: "start", line: 6, column: 35}},
		},
		{
			name: "a getter",
			sourceText: noDeprecatedSettingsDeclarations +
				"const reader: SettingsInterface = {\n" +
				"  get timeout() {\n" +
				"    return 1;\n" +
				"  },\n" +
				"};\n",
			expected: []noDeprecatedFinding{timeoutFinding(8, 7)},
		},
		{
			name:       "a computed key with a literal type, reported inside the brackets",
			sourceText: noDeprecatedSettingsDeclarations + "configure({ ['timeout']: 1 });\n",
			expected:   []noDeprecatedFinding{timeoutFinding(7, 14)},
		},
		{
			name: "a computed key that reads a deprecated binding",
			sourceText: "" +
				"/** @deprecated Use freshKey instead. */\n" +
				"const staleKey = 'label';\n" +
				"const freshKey = 'label';\n" +
				"const entry = { [staleKey]: 1, [freshKey]: 2 };\n",
			// Where cohere differs from upstream on purpose: typescript-eslint 8.73.0 prints nothing
			// here. Its `isDeclaration` counts an identifier that is a Property's key as the key's
			// declaration, computed or not, so `staleKey` inside the brackets is never asked about.
			// The brackets hold an expression, and evaluating it reads the deprecated binding, which
			// is the use this rule exists to report.
			expected: []noDeprecatedFinding{{
				messageId: "deprecatedWithReason",
				name:      "staleKey",
				reason:    "Use freshKey instead.",
				line:      4,
				column:    18,
			}},
		},
		{
			name: "a key in a literal nested in another",
			sourceText: noDeprecatedSettingsDeclarations +
				"interface OuterInterface {\n" +
				"  settings: SettingsInterface;\n" +
				"}\n" +
				"const outer: OuterInterface = { settings: { timeout: 1 } };\n",
			expected: []noDeprecatedFinding{timeoutFinding(10, 45)},
		},
		{
			name: "a key in a literal written to a union, as motion's variants take a transition",
			sourceText: "" +
				"interface ValueTransitionInterface {\n" +
				"  delayChildren?: number;\n" +
				"  /** @deprecated Use delayChildren: stagger(interval) instead. */\n" +
				"  staggerChildren?: number;\n" +
				"}\n" +
				"type TransitionType =\n" +
				"  | ValueTransitionInterface\n" +
				"  | (ValueTransitionInterface & { layout?: ValueTransitionInterface });\n" +
				"type VariantType =\n" +
				"  | { opacity?: number; transition?: TransitionType }\n" +
				"  | ((custom: unknown) => string);\n" +
				"interface VariantsInterface {\n" +
				"  [key: string]: VariantType;\n" +
				"}\n" +
				"const variants: VariantsInterface = {\n" +
				"  hidden: {},\n" +
				"  visible: { transition: { staggerChildren: 0.1, delayChildren: 0 } },\n" +
				"};\n",
			// The transition literal's contextual type is a union the checker has no single
			// `staggerChildren` for, since the optional property brings `undefined` into it, so the key
			// is asked of each member.
			expected: []noDeprecatedFinding{{
				messageId: "deprecatedWithReason",
				name:      "staggerChildren",
				reason:    "Use delayChildren: stagger(interval) instead.",
				line:      17,
				column:    28,
			}},
		},
		{
			name:       "a key only one member of a union declares",
			sourceText: noDeprecatedShapeSource,
			expected:   []noDeprecatedFinding{sideFinding},
		},
		{
			name:       "a key on a union member the allowlist names",
			sourceText: noDeprecatedShapeSource,
			options:    `{"allow":[{"from":"file","name":"SquareInterface"}]}`,
			// The allowlist is matched against the member that carried the tag. Matched against the
			// whole union it would report, since a union matches only when every member does.
			expected: nil,
		},
		{
			name:       "a key on a union member beside the one the allowlist names",
			sourceText: noDeprecatedShapeSource,
			options:    `{"allow":[{"from":"file","name":"CircleInterface"}]}`,
			expected:   []noDeprecatedFinding{sideFinding},
		},
		{
			name: "a key in named values typed by a union holding string",
			sourceText: "" +
				"type ValueType = null | number | string;\n" +
				"type NamedValuesType = Readonly<Record<string, ValueType>>;\n" +
				"declare function read(sql: string, ...values: (ValueType | NamedValuesType)[]): void;\n" +
				"read('SELECT date(@anchor)', { anchor: '2026-12-15' });\n",
			// Where cohere differs from upstream on purpose: typescript-eslint 8.74.0 reports `anchor`
			// here, `A legacy feature for browser compatibility`, because it asks the union's `string`
			// member, whose apparent type is `String`. An object literal is never a string, so the
			// key names nothing on that member, and the record member it can be deprecates nothing.
			expected: nil,
		},
		{
			name: "the control, a read of the deprecated member",
			sourceText: noDeprecatedSettingsDeclarations +
				"function read(settings: SettingsInterface) {\n" +
				"  return settings.timeout;\n" +
				"}\n",
			expected: []noDeprecatedFinding{timeoutFinding(8, 19)},
		},
		{
			name:       "a key the contextual type does not deprecate",
			sourceText: noDeprecatedSettingsDeclarations + "configure({ timeoutMilliseconds: 5 });\n",
			expected:   nil,
		},
		{
			name:       "a deprecated name in a literal with no contextual type",
			sourceText: noDeprecatedSettingsDeclarations + "const loose = { timeout: 1 };\n",
			expected:   nil,
		},
		{
			name: "a destructuring assignment, which is a pattern rather than a literal",
			sourceText: noDeprecatedSettingsDeclarations +
				"let local: number | undefined;\n" +
				"declare const source: SettingsInterface;\n" +
				"({ timeout: local } = source);\n",
			expected: nil,
		},
		{
			name:       "a contextual type on the allowlist",
			sourceText: noDeprecatedSettingsDeclarations + "configure({ timeout: 5 });\n",
			options:    `{"allow":[{"from":"file","name":"SettingsInterface"}]}`,
			expected:   nil,
		},
	}
	runNoDeprecatedCases(test, cases)
}
