package typescript

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestUnboundMethodInfersThisVoid holds cohere's inferred `this: void` (#7942kfm) both ways: a reference is
// safe when the declaration the checker resolves is the function that will run and its body reads no `this`,
// and reported otherwise, as upstream reports it.
func TestUnboundMethodInfersThisVoid(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		wantSpans  []string
	}{
		// Silent: the function that runs reads no `this`.
		{
			name: "the house's toggle, a function value in the object a hook returns",
			sourceText: `export function useCollapse(onToggle: (open: boolean) => void) {
	let open = false;
	return {
		toggle: function () {
			open = !open;
			onToggle(open);
		},
	};
}
const collapse = useCollapse(() => {});
export const handlers = [collapse.toggle];`,
		},
		{
			name: "an object literal's method reading no this",
			sourceText: `const counter = { count(values: number[]) { return values.length; } };
export const count = counter.count;`,
		},
		{
			name: "a static fromEntity reached through its class's name",
			sourceText: `class UserDeviceView {
	name = '';
	static fromEntity(entity: { name: string }): UserDeviceView {
		const view = new UserDeviceView();
		view.name = entity.name;
		return view;
	}
}
export const views = [{ name: 'phone' }].map(UserDeviceView.fromEntity);`,
		},
		{
			name: "a static method reached through its class's name in parentheses",
			sourceText: `class UserDeviceView {
	static fromEntity(entity: { name: string }) { return entity.name; }
}
export const names = [{ name: 'phone' }].map((UserDeviceView).fromEntity);`,
		},
		{
			name: "a nested function reading its own this inside a body that does not",
			sourceText: `const builder = {
	build() {
		return function (this: { label: string }) { return this.label; };
	},
};
export const build = builder.build;`,
		},
		{
			name: "a function declaration bound to a const and held in an object, which upstream leaves too",
			sourceText: `function format(value: number) { return value.toFixed(2); }
const formatters = { format };
export const formatValue = formatters.format;`,
		},
		// Reported: the function reads `this`, may be overridden, or has no body to read.
		{
			name: "an object literal's method reading this",
			sourceText: `const counter = { total: 0, add(value: number) { this.total += value; } };
export const add = counter.add;`,
			wantSpans: []string{"counter.add"},
		},
		{
			name: "an object literal's method whose nested arrow reads this",
			sourceText: `const counter = { total: 0, later() { return () => this.total; } };
export const later = counter.later;`,
			wantSpans: []string{"counter.later"},
		},
		{
			name: "an object literal's function value reading super",
			sourceText: `const base = { describe() { return 'base'; } };
const derived = { __proto__: base, describe: function () { return 'derived'; }, both() { return super.describe(); } };
export const both = derived.both;`,
			wantSpans: []string{"derived.both"},
		},
		{
			name: "a class instance method reading no this, which a subclass may override",
			sourceText: `class Formatter { format(value: number) { return value.toFixed(2); } }
const formatter = new Formatter();
export const format = formatter.format;`,
			wantSpans: []string{"formatter.format"},
		},
		{
			name: "a static method reached through this.constructor",
			sourceText: `class UserDeviceView {
	static fromEntity(entity: { name: string }) { return entity.name; }
	views(entities: { name: string }[]) {
		return entities.map((this.constructor as typeof UserDeviceView).fromEntity);
	}
}
export const view = new UserDeviceView();`,
			wantSpans: []string{"(this.constructor as typeof UserDeviceView).fromEntity"},
		},
		{
			name: "a static method reached through another name for its class",
			sourceText: `class UserDeviceView {
	static fromEntity(entity: { name: string }) { return entity.name; }
}
const Views: typeof UserDeviceView = UserDeviceView;
export const names = [{ name: 'phone' }].map(Views.fromEntity);`,
			wantSpans: []string{"Views.fromEntity"},
		},
		{
			name: "a signature with no body",
			sourceText: `interface Counter { count(values: number[]): number }
declare const counter: Counter;
export const count = counter.count;`,
			wantSpans: []string{"counter.count"},
		},
		{
			name: "a this parameter of another type, which says the function expects one",
			sourceText: `const counter = { count(this: { size: number }, values: number[]) { return values.length; } };
export const count = counter.count;`,
			wantSpans: []string{"counter.count"},
		},
		{
			name: "a function value's this parameter of another type",
			sourceText: `const counter = { count: function (this: { size: number }, values: number[]) { return values.length; } };
export const count = counter.count;`,
			wantSpans: []string{"counter.count"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runUnboundMethod(test, testCase.sourceText, "")
			expectUnboundSpans(test, testCase.sourceText, result, testCase.wantSpans)
		})
	}
}

// A static method reached through its class's name imported from another module is still that class's: the
// import is an alias, and the class it names is the declaring one.
func TestUnboundMethodInfersThisVoidThroughAnImportedClass(test *testing.T) {
	test.Parallel()
	const views = `export class UserDeviceView {
	name = '';
	static fromEntity(entity: { name: string }): UserDeviceView {
		const view = new UserDeviceView();
		view.name = entity.name;
		return view;
	}
}
`
	sourceText := "import { UserDeviceView } from './views';\n" +
		"export const views = [{ name: 'phone' }].map(UserDeviceView.fromEntity);\n"
	result := rule_testing.RunTypedFiles(test, UnboundMethod, map[string]string{
		unboundMethodFile:             sourceText,
		"/repository/source/views.ts": views,
	}, unboundMethodFile)
	rule_testing.ExpectClean(test, result)
}

// expectUnboundSpans asserts the findings' count and the text each covers.
func expectUnboundSpans(test *testing.T, sourceText string, result rule_testing.Result, wantSpans []string) {
	test.Helper()
	if len(result.Diagnostics) != len(wantSpans) {
		test.Fatalf("wanted %d findings, got %d: %v", len(wantSpans), len(result.Diagnostics), result.MessageIds())
	}
	written := asTheTypedUnboundMethodHarnessWroteIt(sourceText)
	for index, wantSpan := range wantSpans {
		reported := result.Diagnostics[index]
		if gotSpan := written[reported.Range.Pos():reported.Range.End()]; gotSpan != wantSpan {
			test.Errorf("finding %d points at %q, wanted %q", index, gotSpan, wantSpan)
		}
	}
}
