package nexus

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// placeCalls are generic calls whose types are read from what they are handed, a package's type, and a condition.
const placeCalls = `import type { DeviceInterface, PlainInterface } from 'device-kit';
declare function run<Result>(work: () => Result): Result;
declare function runAsync<Result>(work: () => Promise<Result>): Promise<Result>;
declare function hold<Value>(value: Value): Value;
declare function combine<Value>(first: Value, second: Value): Value;
declare function pipe<Value>(value: Value, read: (value: Value) => unknown): void;
declare function find<Entity>(entity: new () => Entity, options: { where: Partial<Entity> }): Entity;
declare const flag: boolean;
declare const label: string | undefined;
declare const device: DeviceInterface;
declare const plain: PlainInterface;
export {};
`

// placeTag and placeDrive are generic calls of the two rarer kinds: a tag of a template, and one handed a generator.
const (
	placeTag   = "declare function tag<Value>(text: TemplateStringsArray, ...values: Value[]): Value; "
	placeDrive = "declare function drive<Value>(work: () => Generator<Value, void, unknown>): Value; "
)

// placeFiles is the program a row runs in: its source after placeCalls, and a package that declares a device.
func placeFiles(source string) map[string]string {
	return map[string]string{
		"subject.ts": placeCalls + source,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022", "DOM"], ` +
			`"types": [] }, "include": ["**/*.ts"] }`,
		"node_modules/device-kit/index.d.ts": "export interface DeviceInterface " +
			"{ claimed: boolean; synced?: boolean }\nexport interface PlainInterface { claimed: boolean }\n",
	}
}

// placeAnswers is the text each finding of the last of subjects covers, on a checker that type-checked the file first,
// or on one that didn't. The others run before it on the same checker. Each call builds a program of its own, since a
// checker keeps what it was asked.
func placeAnswers(test *testing.T, files map[string]string, way string, subjects ...rule.Bound) []string {
	test.Helper()
	graph, sourceFile := placeProgram(test, files)
	if way != "unchecked" {
		for _, problem := range graph.Program.GetSemanticDiagnostics(context.Background(), sourceFile) {
			if way == "checked" {
				test.Errorf("the row's own code has type error %d at %q", problem.Code(),
					sourceFile.Text()[problem.Pos():problem.End()])
			}
		}
	}
	typeChecker, release := graph.CheckerForFile(context.Background(), sourceFile)
	defer release()
	return placeFindings(graph, sourceFile, typeChecker, subjects)
}

// placeTypes is the type of each identifier of subject.ts, in order, once subjects have run on a checker that didn't
// check the file.
func placeTypes(test *testing.T, files map[string]string, subjects ...rule.Bound) []string {
	test.Helper()
	graph, sourceFile := placeProgram(test, files)
	typeChecker, release := graph.CheckerForFile(context.Background(), sourceFile)
	defer release()
	placeFindings(graph, sourceFile, typeChecker, subjects)
	types := []string{}
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if ast.IsIdentifier(node) {
			types = append(types, node.Text()+": "+typeChecker.TypeToString(typeChecker.GetTypeAtLocation(node)))
		}
		return node.ForEachChild(visit)
	}
	sourceFile.AsNode().ForEachChild(visit)
	return types
}

// placeProgram builds files in memory and finds the subject, a .ts file or a .tsx one.
func placeProgram(test *testing.T, files map[string]string) (*program.Graph, *ast.SourceFile) {
	test.Helper()
	const directory = "/place"
	written := map[string]string{}
	for name, text := range files {
		written[directory+"/"+name] = text
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: directory + "/tsconfig.json",
		CurrentDirectory:      directory,
		FileSystem:            program.NewMemoryFileSystem(written),
		SingleThreaded:        true,
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	for _, file := range graph.ProjectFiles() {
		if strings.HasPrefix(file.FileName().AsString(), directory+"/subject.ts") {
			return graph, file
		}
	}
	test.Fatal("the subject is not in the program")
	return nil, nil
}

// placeFindings runs subjects over a file in turn, and is the text each finding of the last one covers.
func placeFindings(
	graph *program.Graph,
	sourceFile *ast.SourceFile,
	typeChecker *checker.Checker,
	subjects []rule.Bound,
) []string {
	covered := []string{}
	fileCache := rule.NewFileCache()
	for _, bound := range subjects {
		covered = []string{}
		listeners := bound.Run(rule.Context{
			SourceFile:  sourceFile,
			Program:     rule.ViewProgram(graph.Program, sourceFile, bound.Traits),
			TypeChecker: typeChecker,
			FileCache:   fileCache,
			RecordNote: func(string) {
				// The rows hold what a rule reports, and a note is for a run's own counts.
			},
			Asking: &bound.Traits,
			Report: func(finding rule.Diagnostic) {
				covered = append(covered, sourceFile.Text()[finding.Range.Pos():finding.Range.End()])
			},
		})
		var visit ast.Visitor
		visit = func(node *ast.Node) bool {
			if listener := listeners[node.Kind]; listener != nil {
				listener(node)
			}
			return node.ForEachChild(visit)
		}
		sourceFile.AsNode().ForEachChild(visit)
	}
	return covered
}

// boundOf is a rule as a config writing its bare severity runs it.
func boundOf[Options any](subject rule.Rule[Options]) rule.Bound {
	return rule.Bind(subject, rule.Given[Options]{})
}

// placeCase is one row: its source after placeCalls, and what each finding covers, whichever checker is asked.
type placeCase struct {
	name, source string
	want         []string
}

// expectPlaceAnswers holds a rule to one answer for a row on both checkers.
func expectPlaceAnswers(test *testing.T, subject rule.Bound, files map[string]string, want []string) {
	test.Helper()
	for _, way := range []string{"checked", "unchecked"} {
		if covered := placeAnswers(test, files, way, subject); !slices.Equal(covered, want) {
			test.Errorf("%s: reported %q, want %q", way, covered, want)
		}
	}
}

func runPlaceCases(test *testing.T, rows []placeCase) {
	test.Helper()
	for _, row := range rows {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			expectPlaceAnswers(test, boundOf(ConsistencyRequireBooleanName), placeFiles(row.source), row.want)
		})
	}
}

// A key nobody declared is chosen where it is written, though the call around it infers a type from it or from a
// literal beside it.
func TestAKeyNobodyDeclaredIsJudgedInAGenericCall(test *testing.T) {
	test.Parallel()
	both := []string{"claimed", "claimed"}
	runPlaceCases(test, []placeCase{
		{"two returns", "run(() => { if(flag) { return { claimed: false }; } return { claimed: true }; });", both},
		{"one return", "run(() => { return { claimed: true }; });", both[:1]},
		{
			"three returns",
			"run(() => { if(flag) { return { claimed: false }; } if(label) { return { claimed: true }; } " +
				"return { claimed: flag }; });",
			[]string{"claimed", "claimed", "claimed"},
		},
		{"a condition", "run(() => flag ? { claimed: false } : { claimed: true });", both},
		{
			"a fallback",
			"run(() => { if(flag) { return label ?? { claimed: false }; } return { claimed: true }; });",
			both,
		},
		{"a list", "run(() => { if(flag) { return [{ claimed: false }]; } return [{ claimed: true }]; });", both},
		{
			"an async callback",
			"void runAsync(async () => { if(flag) { return { claimed: false }; } return { claimed: true }; });",
			both,
		},
		{
			"a call in a call",
			"hold(run(() => { if(flag) { return { claimed: false }; } return { claimed: true }; }));",
			both,
		},
		{
			"Promise.all",
			"void Promise.all([runAsync(async () => { if(flag) { return { claimed: false }; } " +
				"return { claimed: true }; })]);",
			both,
		},
		{"two arguments", "combine({ claimed: true }, { claimed: false });", both},
		{
			"a const of an outer callback the call is handed to",
			"run(() => { const idle = { claimed: false }; return run(() => flag ? idle : { claimed: true }); });",
			both,
		},
		{
			"a pattern the result is taken apart by",
			"const { claimed } = run(() => ({ claimed: true })); void claimed;", both[:1],
		},
		{
			"a function in the callback that returns a declared one",
			"run(() => { const other = () => { return device; }; void other; return { claimed: true }; });", both[:1],
		},
		{"a key written over a spread", "hold({ ...plain, claimed: true });", both[:1]},
		{"a tagged template", placeTag + "tag`${{ claimed: false }} ${{ claimed: true }}`;", both},
		{
			"a tagged template's callback",
			placeTag + "tag`${run(() => { if(flag) { return { claimed: false }; } " +
				"return { claimed: true }; })}`;",
			both,
		},
		{
			"a callee that may be missing",
			"declare const keep: (<Value>(value: Value) => Value) | undefined; keep?.({ claimed: true });", both[:1],
		},
		{
			"a callee whose type is a parameter's",
			"export function use<Keep extends <Value>(value: Value) => Value>(keep: Keep) { " +
				"keep({ claimed: true }); }",
			both[:1],
		},
		{"yields", placeDrive + "drive(function*() { yield { claimed: false }; yield { claimed: true }; });", both},
		{"a list alone", "hold([{ claimed: true }]);", both[:1]},
		{
			"a list whose place is each of its elements'",
			"void Promise.all([Promise.resolve(plain), run(() => ({ claimed: true }))]);", both[:1],
		},
		{
			"an overload that doesn't declare it",
			"declare function load(options: DeviceInterface): void; declare function load<Value>(value: Value, " +
				"count: number): Value; load({ claimed: true }, 1);",
			both[:1],
		},
		{
			"a const of the callback's own beside it",
			"run(() => { const idle = { claimed: false }; if(flag) { return idle; } return { claimed: true }; });",
			both,
		},
	})
}

// A key somebody declared is given, and judged where it was declared: by a package here, so nowhere.
func TestAKeySomebodyDeclaredIsGivenInAGenericCall(test *testing.T) {
	test.Parallel()
	const wide = "declare const wide: PlainInterface & { extra: boolean }; "
	runPlaceCases(test, []placeCase{
		{
			"a constraint",
			"declare function set<Value extends DeviceInterface>(work: () => Value): Value; " +
				"set(() => { if(flag) { return { claimed: false }; } return { claimed: true }; });",
			nil,
		},
		{
			"an annotated callback",
			"run((): DeviceInterface => { if(flag) { return { claimed: false }; } return { claimed: true }; });",
			nil,
		},
		{"an annotated parameter", "pipe({ claimed: true }, (held: DeviceInterface) => held);", nil},
		{
			"a written type argument",
			"run<DeviceInterface>(() => { if(flag) { return { claimed: false }; } return { claimed: true }; });",
			nil,
		},
		{
			"an annotated const",
			"const held: DeviceInterface = run(() => { if(flag) { return { claimed: false, synced: true }; } " +
				"return { claimed: true }; }); void held;",
			nil,
		},
		{
			"a class beside it",
			"class User { isActive = true; claimed = true; } find(User, { where: { claimed: true } });",
			[]string{"claimed"},
		},
		{
			"a class in the same object",
			"class User { isActive = true; claimed = true; } declare function load<Entity>(options: { " +
				"entity: new () => Entity; where: Partial<Entity> }): Entity; " +
				"load({ entity: User, where: { claimed: true } });",
			[]string{"claimed"},
		},
		{
			"a class a second type parameter is held to",
			"class User { isActive = true; claimed = true; } declare function update<Entity, " +
				"Change extends Partial<Entity>>(entity: new () => Entity, change: Change): Change; " +
				"update(User, { claimed: true });",
			[]string{"claimed"},
		},
		{
			"a record keyed by nothing but the literal",
			"declare function table<Key extends string>(flags: Record<Key, boolean>): Key; table({ verbose: true });",
			nil,
		},
		{"a function already given its types", "const set = hold<DeviceInterface>; set({ claimed: true });", nil},
		{
			"a type keyed by two names, and a key more",
			"declare function mark<Key extends string>(name: Key, other: Key, " +
				"read: () => { [Name in Key]: boolean }): void; " +
				"mark('claimed', 'synced', () => ({ claimed: true, synced: true, extra: true }));",
			[]string{"extra"},
		},
		{
			"a type keyed by one name of two words, and a key more",
			"declare function mark<Key extends string>(name: Key, read: () => { [Name in Key]: boolean }): void; " +
				"declare const name: 'claimed' | 'synced'; " +
				"mark(name, () => ({ claimed: true, synced: true, extra: true }));",
			[]string{"extra"},
		},
		{
			"an overload that declares it",
			"declare function load(options: DeviceInterface): void; declare function load<Value>(value: Value, " +
				"count: number): Value; load({ claimed: true });",
			nil,
		},
		{"a declared const first", "run(() => { if(flag) { return device; } return { claimed: true }; });", nil},
		{"a declared const last", "run(() => { if(flag) { return { claimed: true }; } return device; });", nil},
		{
			"a const of the literal's own shape first",
			"run(() => { if(flag) { return plain; } return { claimed: true }; });", nil,
		},
		{
			"a const of the literal's own shape last",
			"run(() => { if(flag) { return { claimed: true }; } return plain; });", nil,
		},
		{
			"an argument of the literal's own shape",
			"combine(plain, { claimed: true }); combine({ claimed: true }, plain);", nil,
		},
		{
			"two declared consts, one with a key more",
			wide + "run(() => { if(flag) { return plain; } if(label) { return wide; } " +
				"return { claimed: true, extra: true }; });",
			[]string{"extra"},
		},
		{"a tagged template's other value", placeTag + "tag`${plain} ${{ claimed: true }}`;", nil},
		{"a yield before it", placeDrive + "drive(function*() { yield plain; yield { claimed: true }; });", nil},
		{
			"a yield in a loop after it, and none in a function between",
			placeDrive + "drive(function*() { yield { claimed: true, extra: true }; for(const each of [plain]) { " +
				"yield each; } const other = function*() { yield { extra: flag }; }; void other; });",
			[]string{"extra", "extra"},
		},
		{
			"a declared one in the same list",
			"hold([plain, { claimed: true }]); run(() => [{ claimed: true }, plain]);", nil,
		},
		{"a const in a condition's second half", "run(() => flag ? { claimed: true } : plain);", nil},
		{"a const in parentheses", "run(() => (flag ? plain : { claimed: true }));", nil},
		{
			"two consts in parentheses, one with a key more",
			wide + "run(() => (flag ? plain : label ? wide : { claimed: true, extra: true }));", []string{"extra"},
		},
		{
			"a fallback of a declared one for another with a key more",
			wide + "declare const maybe: PlainInterface | undefined; " +
				"combine(maybe ?? wide, wide); run(() => { if(flag) { return maybe ?? wide; } " +
				"return { claimed: true, extra: true }; });",
			[]string{"extra"},
		},
		{
			"another fallback of a declared one for another with a key more",
			wide + "declare const maybe: PlainInterface | undefined; " +
				"run(() => { if(flag) { return maybe || wide; } return { claimed: true, extra: true }; });",
			[]string{"extra"},
		},
		{
			"a fallback for a declared one",
			"declare const maybe: PlainInterface | undefined; " +
				"combine(maybe ?? { claimed: false }, { claimed: true });",
			nil,
		},
		{
			"another fallback for a declared one",
			"declare const maybe: PlainInterface | undefined; " +
				"combine(maybe || { claimed: false }, { claimed: true });",
			nil,
		},
		{
			"in a list, a declared one and one spread",
			"declare function append<Item>(items: Item[]): Item[]; append([plain, { claimed: true }]); " +
				"append([...[plain], { claimed: true }]);",
			nil,
		},
		{
			"a class given by its own name in the same object",
			"class User { claimed = true; } const entity = User; declare function load<Entity>(options: { " +
				"entity: new () => Entity; where: Partial<Entity> }): Entity; " +
				"load({ entity, where: { claimed: true } });",
			[]string{"claimed"},
		},
		{
			"a method's return in the same object",
			"declare function make<Value>(options: { first(): Value; second: () => Value }): Value; " +
				"make({ first() { return plain; }, second: () => ({ claimed: true }) });",
			nil,
		},
		{
			"a method's annotated parameter in the same object",
			"declare function make<Value>(options: { value: Value; read(value: Value): unknown }): Value; " +
				"make({ value: { claimed: true }, read(value: PlainInterface) { return value; } });",
			nil,
		},
		{
			"another callback's annotated return",
			"declare function either<Value>(first: () => Value, second: () => Value): Value; " +
				"either((): PlainInterface => { throw new Error(); }, () => ({ claimed: true }));",
			nil,
		},
		{
			"an optional callback's annotated parameter",
			"declare function read<Value>(value: Value, step?: (value: Value) => unknown): Value; " +
				"read({ claimed: true }, (value: PlainInterface) => value);",
			nil,
		},
		{
			"a call beside it that is handed a declared one and a literal",
			"combine(run(() => { if(flag) { return plain; } return { claimed: false }; }), { claimed: true });",
			nil,
		},
		{
			"a call beside it that is handed a literal and then a declared one",
			"combine(run(() => { if(flag) { return { claimed: false }; } return plain; }), { claimed: true });",
			nil,
		},
		{
			"a call beside it that resolves to its own literal's type",
			"combine(combine({ claimed: false }, plain), { claimed: true }); " +
				"combine({ claimed: true }, combine(plain, { claimed: false }));",
			nil,
		},
		{
			"a const of a callback the call isn't handed to",
			"run(() => { const idle = { claimed: false }; const next = run(() => flag ? idle : { claimed: true }); " +
				"return next; });",
			[]string{"claimed"},
		},
		{
			"a schema the call is made on",
			"declare function schema<Value>(value: Value): { default(value: Value): void }; " +
				"schema({ claimed: true }).default({ claimed: false });",
			[]string{"claimed"},
		},
		{
			"a schema made in a callback",
			"declare function schema<Value>(value: Value): { default(value: Value): Value }; " +
				"run(() => schema({ claimed: true }).default({ claimed: false }));",
			[]string{"claimed"},
		},
		{
			"a schema whose own method infers",
			"declare function schema<Value>(value: Value): { " +
				"extend<More extends Partial<Value>>(more: More): More }; " +
				"schema({ claimed: true }).extend({ claimed: false });",
			[]string{"claimed"},
		},
		{
			"a declared argument beside one of any type and one unknown",
			"declare const loose: any; declare const unread: unknown; " +
				"run(() => { if(flag) { return loose; } if(label) { return unread; } if(device) { return plain; } " +
				"return { claimed: true }; });",
			nil,
		},
		{"a declared argument", "combine(device, { claimed: true }); combine({ claimed: true }, device);", nil},
		{
			"a declared const, and an annotation with more",
			"interface WideInterface extends DeviceInterface { extra?: boolean } const held: WideInterface = " +
				"run(() => { if(flag) { return device; } return { claimed: true, extra: true }; }); void held;",
			[]string{"extra"},
		},
		{
			"a mapped type",
			"type LoadsType = { [Relation in 'role' | 'team']?: boolean }; const loads: LoadsType = " +
				"run(() => { if(flag) { return { role: true }; } return { team: true }; }); void loads;",
			nil,
		},
		{
			"an index signature",
			"const flags: Record<string, boolean> = run(() => { if(flag) { return { verbose: true }; } " +
				"return { verbose: false }; }); void flags;",
			nil,
		},
		{
			"a callback's tuple",
			"export function seen(rows: { id: string }[]): Map<string, DeviceInterface> { " +
				"return new Map(rows.map(function(row) { return [row.id, { claimed: true }]; })); }",
			nil,
		},
	})
}

// No literal's key is given because of itself, wherever in a call the literal stands.
func TestAKeyVouchesForItselfNowhereInAGenericCall(test *testing.T) {
	test.Parallel()
	const make = "declare function make<Value>(made: new () => { held: Value }): Value; "
	const makeMethod = "declare function make<Value>(made: new () => { held(): Value }): Value; "
	const step = "declare function step<Value>(work: (value: Value) => void): Value; "
	const mark = "declare function mark<Value>(value: Value): (target: unknown, context: unknown) => void; "
	once := []string{"claimed"}
	runPlaceCases(test, []placeCase{
		{"a list a generator hands on", placeDrive + "drive(function*() { yield* [{ claimed: true }]; });", once},
		{"a class's field", make + "make(class { held = { claimed: true }; });", once},
		{"a class's method", makeMethod + "make(class { held() { return { claimed: true }; } });", once},
		{"what a callback throws", "run(() => { throw { claimed: true }; });", once},
		{"a parameter's default", step + "step((value = { claimed: true }) => { void value; });", once},
		{"a decorator's argument", mark + "@mark({ claimed: true }) class Marked {} void Marked;", once},
		{"a getter", "hold({ get held() { return { claimed: true }; } });", once},
	})
}

// Two declared types told apart by a kind give a literal of one kind what that one declares, whether a call is handed a
// value of each or an annotation writes both. A key only the other kind declares is chosen here, and TypeScript itself
// refuses it under the annotation, so these rows are read past their own type errors.
func TestAKeyOfAKindInAGenericCallAsUnderAnAnnotation(test *testing.T) {
	test.Parallel()
	const kinds = "interface FirstInterface { kind: 'A'; inner: { claimed: boolean } } " +
		"interface SecondInterface { kind: 'B'; inner: { extra: boolean } } " +
		"declare const first: FirstInterface; declare const second: SecondInterface; "
	for key, want := range map[string][]string{
		"claimed": {"claimed", "extra"}, "extra": {"claimed", "extra", "extra"},
	} {
		literal := "{ kind: 'A', inner: { " + key + ": true } }"
		for name, source := range map[string]string{
			"a call": "run(() => { if(flag) { return first; } if(label) { return second; } return " +
				literal + "; });",
			"an annotation": "const held: FirstInterface | SecondInterface = " + literal + "; void held;",
		} {
			for _, way := range []string{"after its errors", "unchecked"} {
				covered := placeAnswers(test, placeFiles(kinds+source), way, boundOf(ConsistencyRequireBooleanName))
				if !slices.Equal(covered, want) {
					test.Errorf("%s in %s, %s: reported %q, want %q", key, name, way, covered, want)
				}
			}
		}
	}
}

// What a constraint declares is given whatever else fixes the type parameter: a null or a word returned beside the
// literal, a declared value with fewer keys, or a class. A constraint that declares no key gives none.
func TestAKeyAConstraintDeclaresInAGenericCall(test *testing.T) {
	test.Parallel()
	limited := func(constraint string) string {
		return "declare function limited<Value extends " + constraint + ">(work: () => Value): Value; " +
			"declare function both<Value extends " + constraint + ">(first: Value, second: Value): Value; "
	}
	beside := func(other string, literal string) string {
		return "limited(() => { if(flag) { return " + other + "; } return " + literal + "; });"
	}
	extra := []string{"extra"}
	runPlaceCases(test, []placeCase{
		{"beside null", limited("DeviceInterface | null") + beside("null", "{ claimed: true, synced: true }"), nil},
		{"beside undefined", limited("DeviceInterface | undefined") + beside("undefined", "{ claimed: true }"), nil},
		{"beside a string", limited("DeviceInterface | string") + beside("'none'", "{ claimed: true }"), nil},
		{"beside a number", limited("DeviceInterface | number") + beside("0", "{ claimed: true }"), nil},
		{"beside a boolean", limited("DeviceInterface | boolean") + beside("false", "{ claimed: true }"), nil},
		{"beside null, as an argument", limited("DeviceInterface | null") + "both(null, { claimed: true });", nil},
		{
			"beside null, a record's entry",
			limited("Record<string, boolean> | null") + beside("null", "{ claimed: true }"), nil,
		},
		{
			"beside null, a key the constraint lacks",
			limited("DeviceInterface | null") + beside("null", "{ claimed: true, extra: true }"), extra,
		},
		{
			"beside a declared value with fewer keys",
			limited("DeviceInterface") + beside("plain", "{ claimed: true, synced: true }"), nil,
		},
		{
			"beside one, a key neither has",
			limited("DeviceInterface") + beside("plain", "{ claimed: true, synced: true, extra: true }"), extra,
		},
		{
			"a call in a call, beside one with fewer keys",
			limited("DeviceInterface") + "both(plain, run(() => ({ claimed: true, synced: true })));", nil,
		},
		{
			"a class that lacks the constraint's optional key",
			"class User { claimed = true; } declare function find<Entity extends DeviceInterface>(entity: new () => " +
				"Entity, read: () => Partial<Entity>): void; find(User, () => ({ claimed: true, synced: true }));",
			[]string{"claimed"},
		},
		{
			"an annotation that lacks it",
			"declare function step<Value extends DeviceInterface>(value: Value, read: (value: Value) => void): void; " +
				"step({ claimed: true, synced: true }, (value: PlainInterface) => { void value; });",
			nil,
		},
		{"object", limited("object | null") + beside("null", "{ extra: true }"), extra},
		{
			"object, beside a declared value",
			limited("object") + beside("plain", "{ claimed: true, extra: true }"), extra,
		},
		{"unknown", limited("unknown") + beside("null", "{ extra: true }"), extra},
		{
			"a record of unknown, beside a declared value",
			limited("Record<string, unknown> | PlainInterface") + beside("plain", "{ claimed: true, extra: true }"),
			extra,
		},
	})
}

// A method may take its types from what it is called on, by a `this` parameter, as an API's request takes its input's
// from the function it is asked of. What that declares is given, and a key it lacks is judged.
func TestAKeyWhatAMethodIsCalledOnDeclares(test *testing.T) {
	test.Parallel()
	const asked = "interface InputInterface extends DeviceInterface { metadata?: Record<string, unknown> } " +
		"declare class Asked<Input> { readonly input: Input; " +
		"ask<This extends { readonly input: unknown }>(this: This, input: This['input']): void; " +
		"tag<This extends { readonly input: unknown }>(this: This, text: TemplateStringsArray, " +
		"...inputs: This['input'][]): void } " +
		"declare const shelf: Asked<InputInterface>; declare const missing: Asked<InputInterface> | undefined; " +
		"declare function from<Input>(input: Input): Asked<Input>; "
	claimed := []string{"claimed"}
	runPlaceCases(test, []placeCase{
		{"a declared key", asked + "shelf.ask({ claimed: true });", nil},
		{"by a computed name", asked + "shelf['ask']({ claimed: true });", nil},
		{"in parentheses", asked + "(shelf.ask)({ claimed: true });", nil},
		{"on one that may be missing", asked + "missing?.ask({ claimed: true });", nil},
		{"a tag of a template", asked + "shelf.tag`${{ claimed: true }}`;", nil},
		{"an entry of a record it declares", asked + "shelf.ask({ claimed: true, metadata: { stopped: true } });", nil},
		{"a key it lacks", asked + "shelf.ask({ claimed: true, ...{ stopped: true } });", []string{"stopped"}},
		{"on one made from a literal", asked + "from({ claimed: true }).ask({ claimed: false });",
			[]string{"claimed", "claimed"}},
		{
			"with nothing it is called on",
			"declare function alone<This, Input>(this: This, input: Input): void; alone({ claimed: true });", claimed,
		},
	})
}

// A key that only an index signature gives names an entry, so it is left alone however the object is written:
// `as const` declares nothing, and an outer call that takes any object says nothing of a key. A key no signature gives
// is judged.
func TestAnEntryOfAnIndexSignatureInAGenericCall(test *testing.T) {
	test.Parallel()
	const record = "declare function record<Value extends Record<string, unknown>>(value: Value): Value; "
	const anyObject = "declare function anyObject<Value extends object>(value: Value): Value; "
	claimed := []string{"claimed"}
	runPlaceCases(test, []placeCase{
		{"a record's", record + "record({ claimed: true });", nil},
		{"a record's, as const", record + "record({ claimed: true } as const);", nil},
		{"a record's, by an angle bracket", record + "record(<const>{ claimed: true });", nil},
		{"a record's, as const in parentheses", record + "record(({ claimed: true }) as const);", nil},
		{"a record's, one level down as const", record + "record({ inner: { claimed: true } as const });", claimed},
		{"frozen", "Object.freeze({ claimed: true });", nil},
		{"frozen as const", "Object.freeze({ claimed: true } as const);", nil},
		{"frozen inside a frozen one", "Object.freeze({ inner: Object.freeze({ claimed: true }) });", nil},
		{
			"frozen inside a frozen one, both as const",
			"Object.freeze({ inner: Object.freeze({ claimed: true } as const) } as const);", nil,
		},
		{"a record's inside any object", record + anyObject + "anyObject(record({ claimed: true }));", nil},
		{"a record's inside another's", record + "record({ inner: record({ claimed: true }) });", nil},
		{"any object's inside a record's", record + anyObject + "record(anyObject({ claimed: true }));", nil},
		{
			"a record's beside an empty value",
			record + "declare const empty: {}; record(flag ? empty : { claimed: true });", nil,
		},
		{"any object's", anyObject + "anyObject({ claimed: true });", claimed},
		{"any object's, as const", anyObject + "anyObject({ claimed: true } as const);", claimed},
		{"any object's inside another", anyObject + "anyObject(anyObject({ claimed: true }));", claimed},
		{"held as const", "hold({ claimed: true } as const);", claimed},
		{"two returns as const", "run(() => { if(flag) { return { claimed: false } as const; } " +
			"return { claimed: true } as const; });", []string{"claimed", "claimed"}},
		{"as const beside a declared value", "combine(plain, { claimed: true } as const);", nil},
		{"as a declared type", "combine({ claimed: true } as PlainInterface, { claimed: false });", nil},
	})
}

// A function that stands for a type parameter is one part, and what the call goes into is another, and two functions
// with unlike parameters say what a callback returns each by itself.
func TestAKeyInACallbackHandedThroughAGenericCall(test *testing.T) {
	test.Parallel()
	const pass = "declare function pass<Given>(given: Given): Given; declare function fetchDevice(): " +
		"Promise<DeviceInterface>; "
	const pair = "declare function pair<Work>(first: Work, second: Work): Work; "
	const literal = "{ claimed: true, synced: true }"
	runPlaceCases(test, []placeCase{
		{
			"into a promise's catch",
			pass + "export async function use(): Promise<DeviceInterface> { " +
				"return await fetchDevice().catch(pass(() => (" + literal + "))); }",
			nil,
		},
		{
			"into a promise's catch, a key nobody declared",
			pass + "export async function use(): Promise<DeviceInterface> { " +
				"return await fetchDevice().catch(pass(() => ({ claimed: true, extra: true }))); }",
			[]string{"extra"},
		},
		{
			"into a promise's then with a written type",
			pass + "void fetchDevice().then<DeviceInterface>(pass(() => (" + literal + ")));", nil,
		},
		{
			"into a list's map with a written type",
			pass + "[1, 2].map<DeviceInterface>(pass(() => (" + literal + ")));", nil,
		},
		{
			"beside a declared function of two parameters",
			pair + "declare const kept: (name: string, count: number) => DeviceInterface; " +
				"pair(kept, () => (" + literal + "));",
			nil,
		},
		{
			"beside two declared functions, with the parameters of the longer",
			"declare const kept: (name: string) => DeviceInterface; " +
				"declare const other: (name: string, count: number) => PlainInterface; " +
				"run(() => { if(flag) { return kept; } if(label) { return other; } " +
				"return (name: string, count: number) => ({ claimed: count > 1, synced: name === '' }); });",
			nil,
		},
		{
			"beside a declared function that has the key itself",
			"declare const other: { extra: boolean }; declare const tool: { (): void; claimed: boolean }; " +
				"run(() => { if(flag) { return other; } if(label) { return tool; } " +
				"return { claimed: true, extra: true }; });",
			[]string{"extra", "claimed"},
		},
		{
			"beside two declared functions, one key from each",
			pair + "declare const kept: (name: string) => DeviceInterface; declare const other: (count: number) => " +
				"{ extra: boolean }; run(() => { if(flag) { return kept; } if(label) { return other; } " +
				"return () => ({ claimed: true, extra: true }); });",
			[]string{"extra"},
		},
	})
}

// A key that reaches a literal through a mapped type is still the one its type declares, for the rules that ask who
// declared a word as for the ones that ask whether anybody did.
func TestAWordAMappedResultDeclaresInAGenericCall(test *testing.T) {
	test.Parallel()
	const types = "type ShelfType = { width: number; cfg?: number }; interface ShelfInterface { width: number; " +
		"cfg?: number } declare function seal<Value>(value: Value): { readonly [Key in keyof Value]: Value[Key] }; "
	for _, row := range []placeCase{
		{"frozen, into an alias", "const shelf: ShelfType = Object.freeze({ width: 1, cfg: 2 }); void shelf;", nil},
		{
			"frozen, into an interface",
			"const shelf: ShelfInterface = Object.freeze({ width: 1, cfg: 2 }); void shelf;", nil,
		},
		{
			"frozen, into a read-only alias",
			"const shelf: Readonly<ShelfType> = Object.freeze({ width: 1, cfg: 2 }); void shelf;", nil,
		},
		{"sealed by a call of our own", "const shelf: ShelfType = seal({ width: 1, cfg: 2 }); void shelf;", nil},
		{"frozen, with no type", "const shelf = Object.freeze({ width: 1, cfg: 2 }); void shelf;", []string{"cfg"}},
		{
			"frozen, a word the type lacks",
			"const shelf: ShelfType = Object.freeze({ width: 1, cfg: 2, idx: 3 }); void shelf;", []string{"idx"},
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			// The two declarations are judged where they stand, once each.
			expectPlaceAnswers(test, boundOf(ConsistencyNoAbbreviatedIdentifier), placeFiles(types+row.source),
				append([]string{"cfg", "cfg"}, row.want...))
		})
	}
}

// placeReducers are the calls a state is folded or held by, whose callback says the state's type: a list's own reduce,
// and React's hooks as its 19 types them and as its 18 does, by the reducer whole.
const placeReducers = `interface RowInterface { id: string; isTaken: boolean }
declare const rows: RowInterface[];
declare function useReducer<State, Action>(
    reducer: (state: State, action: Action) => State, initial: State,
): [State, (action: Action) => void];
type ReducerType<State, Action> = (state: State, action: Action) => State;
type ReducerStateType<Reducer extends ReducerType<any, any>> =
    Reducer extends ReducerType<infer State, any> ? State : never;
declare function useOldReducer<Reducer extends ReducerType<any, any>>(
    reducer: Reducer, initial: ReducerStateType<Reducer>,
): ReducerStateType<Reducer>;
declare function useState<State>(initial: State | (() => State)): [State, (state: State) => void];
interface ActionInterface { name: string }
declare function reduceDevice(state: DeviceInterface, action: ActionInterface): DeviceInterface;
`

// What a callback's parameter is annotated as is declared, for what the callback returns and for the state it starts
// from. A key the annotation lacks is chosen here.
func TestAKeyOfAFoldedStateInAGenericCall(test *testing.T) {
	test.Parallel()
	const kept = "(state: DeviceInterface, action: ActionInterface) => state"
	const spread = "(state: DeviceInterface, action: ActionInterface) => ({ ...state, claimed: action.name === '' })"
	rows := []placeCase{
		{
			"a list's reduce",
			"rows.reduce((totals: DeviceInterface, row) => ({ ...totals, claimed: row.isTaken }), { claimed: false });",
			nil,
		},
		{
			"a list's reduce, a key more",
			"rows.reduce((totals: DeviceInterface, row) => ({ ...totals, claimed: row.isTaken, extra: true }), " +
				"{ claimed: false });",
			[]string{"extra"},
		},
		{"an annotated state", "useState<DeviceInterface>({ claimed: false });", nil},
		{"a state's own literal", "useState({ claimed: false });", []string{"claimed"}},
		{"a state's own literal, made when asked", "useState(() => ({ claimed: false }));", []string{"claimed"}},
	}
	for _, hook := range []string{"useReducer", "useOldReducer"} {
		rows = append(rows,
			placeCase{hook + ", a callback that keeps it", hook + "(" + kept + ", { claimed: false });", nil},
			placeCase{hook + ", a function declared elsewhere", hook + "(reduceDevice, { claimed: false });", nil},
		)
	}
	// React 18 types the reducer whole and its state from that, so nothing says what the callback returns, and a key it
	// writes over a spread is chosen there, as in a function by itself.
	rows = append(rows, placeCase{
		"useReducer, a callback that spreads it", "useReducer(" + spread + ", { claimed: false });", nil,
	}, placeCase{
		"useOldReducer, a callback that spreads it", "useOldReducer(" + spread + ", { claimed: false });",
		[]string{"claimed"},
	}, placeCase{
		"useReducer, a key more",
		"useReducer((state: DeviceInterface, action: ActionInterface) => ({ ...state, extra: action.name === '' }), " +
			"{ claimed: false });",
		[]string{"extra"},
	})
	for index := range rows {
		rows[index].source = placeReducers + rows[index].source
	}
	runPlaceCases(test, rows)
}

// TypeScript takes two like object types for one and keeps the one it met first, so what it calls a mix of a literal
// and a value from outside turns on which stands higher, in which file, and on who else imports it. The key is given
// however they stand.
func TestAKeyBesideALikeValueInAGenericCallWhateverTheOrder(test *testing.T) {
	test.Parallel()
	calls := []struct{ name, body string }{
		{"returned first", "run(() => { if(flag) { return shared; } return { claimed: true }; })"},
		{"returned last", "run(() => { if(flag) { return { claimed: true }; } return shared; })"},
		{"a condition", "hold(flag ? { claimed: true } : shared)"},
		{"a condition, turned", "hold(flag ? shared : { claimed: true })"},
		{"two arguments", "[combine(shared, { claimed: true }), combine({ claimed: true }, shared)]"},
	}
	const shared = "export const shared = { claimed: false };"
	const declares = "import type { PlainInterface } from 'device-kit';\nexport declare const shared: PlainInterface;"
	expect := func(test *testing.T, files map[string]string, order string, want []string) {
		test.Helper()
		files["tsconfig.json"] = `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"module": "ESNext", "moduleResolution": "Bundler", "types": [] }, "files": [` + order + `] }`
		expectPlaceAnswers(test, boundOf(ConsistencyRequireBooleanName), files, want)
	}
	for _, call := range calls {
		test.Run(call.name, func(test *testing.T) {
			test.Parallel()
			use := "export function use() { return " + call.body + "; }"
			expect(test, placeFiles(shared+"\n"+use), `"subject.ts"`, []string{"claimed"})
			expect(test, placeFiles(use+"\n"+shared), `"subject.ts"`, []string{"claimed"})
			for _, value := range []string{shared, declares} {
				for _, order := range []string{
					`"subject.ts", "shared.ts"`, `"shared.ts", "subject.ts"`,
					`"third.ts", "subject.ts", "shared.ts"`, `"shared.ts", "subject.ts", "third.ts"`,
				} {
					for _, third := range []string{"subject", "shared"} {
						files := placeFiles("import { shared } from './shared';\n" + use)
						files["shared.ts"] = "import type { use } from './subject';\n" + value +
							"\nexport type UseType = typeof use;\n"
						files["third.ts"] = "import * as other from './" + third + "';\n" +
							"export const kept = { claimed: true };\n" +
							"export const names = [kept, Object.keys(other)];\n"
						expect(test, files, order, nil)
					}
				}
			}
		})
	}
}

// A JSX element of a generic component is a call too.
func TestAKeyInAGenericComponentsAttributes(test *testing.T) {
	test.Parallel()
	const components = `declare global { namespace JSX { interface Element { type: string } ` +
		`interface ElementChildrenAttribute { children: object } interface IntrinsicElements { main: object } } }
declare function Runner<Result>(properties: { work: () => Result }): JSX.Element;
declare function Holder<Value extends DeviceInterface>(properties: { work: () => Value }): JSX.Element;
declare function Table<Row>(properties: { entity: new () => Row; where: Partial<Row> }): JSX.Element;
declare class Shelf<Value> { constructor(properties: { work: () => Value }) }
declare function Around<Result>(properties: { children: () => Result }): JSX.Element;
`
	const work = "() => { if(flag) { return { claimed: false }; } return { claimed: true }; }"
	for _, row := range []placeCase{
		{"nobody declared", "void <Runner work={" + work + "} />;", []string{"claimed", "claimed"}},
		{"in a child", "void <Around>{" + work + "}</Around>;", []string{"claimed", "claimed"}},
		{
			"in a child, beside a const of its own",
			"void <Around>{() => { const idle = { claimed: false }; if(flag) { return idle; } " +
				"return { claimed: true }; }}</Around>;",
			[]string{"claimed", "claimed"},
		},
		{
			"in a child, beside a declared const",
			"void <Around>{() => { if(flag) { return device; } return { claimed: true }; }}</Around>;", nil,
		},
		{"a constraint", "void <Holder work={" + work + "} />;", nil},
		{"a class component", "void <Shelf work={" + work + "} />;", []string{"claimed", "claimed"}},
		{"a written type argument", "void <Runner<DeviceInterface> work={" + work + "} />;", nil},
		{
			"a class beside it",
			"class User { claimed = true; } void <Table entity={User} where={{ claimed: true }} />;",
			[]string{"claimed"},
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := placeFiles(components + row.source)
			files["subject.tsx"] = files["subject.ts"]
			delete(files, "subject.ts")
			files["tsconfig.json"] = `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
				`"jsx": "preserve", "types": [] }, "include": ["**/*.tsx"] }`
			expectPlaceAnswers(test, boundOf(ConsistencyRequireBooleanName), files, row.want)
		})
	}
}

// Each rule that asks gives one answer for a name that two literals of one generic call hold.
func TestEachNameRuleJudgesAKeyInAGenericCall(test *testing.T) {
	test.Parallel()
	pair := func(first string, second string) string {
		return "run(() => { if(flag) { return { " + first + " }; } return { " + second + " }; });"
	}
	twoReturns := func(key string) map[string]string { return placeFiles(pair(key+": 5", key+": 6")) }
	outcomes := placeFiles("import { serve } from './outcomes';\n" + pair("answer: serve('/')", "answer: serve('/a')"))
	outcomes["outcomes.ts"] = answerNameOutcomes
	moments := durationAtNameFiles("subject.ts", placeCalls+durationAtNameDuration+
		"const first = Duration.fromSeconds(1); const second = Duration.fromSeconds(2);\n"+
		pair("startsAt: first", "startsAt: second"))
	moments["node_modules/device-kit/index.d.ts"] = placeFiles("")["node_modules/device-kit/index.d.ts"]
	for _, row := range []struct {
		name    string
		subject rule.Bound
		files   map[string]string
		want    []string
	}{
		{"an abbreviation", boundOf(ConsistencyNoAbbreviatedIdentifier), twoReturns("cfg"), []string{"cfg", "cfg"}},
		{
			"a replaced word", boundOf(ConsistencyNoReplacedWord), twoReturns("fetchedCount"),
			[]string{"fetchedCount", "fetchedCount"},
		},
		{"a time's unit", boundOf(ConsistencyRequireTimeUnit), twoReturns("delay"), []string{"delay", "delay"}},
		{"a duration", boundOf(ConsistencyNoDurationAtName), moments, []string{"startsAt", "startsAt"}},
		{"an outcome", boundOf(ConsistencyNoAnswerInOutcomeName), outcomes, []string{"answer", "answer"}},
		{
			// The first key holds a timer's handle and the second a length. Were each taken for the other's
			// declaration, the length would outweigh the handle, and both would be reported.
			"a timer's handle", boundOf(ConsistencyRequireTimeUnit),
			placeFiles(pair("openTimeout: window.setTimeout(() => undefined, 5)", "openTimeout: 5")),
			[]string{"openTimeout"},
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			expectPlaceAnswers(test, row.subject, row.files, row.want)
		})
	}
}

// Code the checker can't resolve crashes nothing and gets one answer, whatever that is on the half that is written.
func TestAKeyInAGenericCallTheCheckerCannotResolve(test *testing.T) {
	test.Parallel()
	for _, row := range []placeCase{
		{"a callee that doesn't resolve", "missing({ claimed: true });", nil},
		{"a callee of a missing package", "import { load } from 'missing-kit'; load({ claimed: true });", nil},
		{
			"a constraint that doesn't resolve, beside a declared value",
			"declare function limited<Value extends MissingInterface>(work: () => Value): Value; " +
				"limited(() => { if(flag) { return plain; } return { claimed: true, extra: true }; });",
			nil,
		},
		{"too few arguments", "combine({ claimed: true });", []string{"claimed"}},
		{"too few, a declared parameter", "find({ claimed: true });", []string{"claimed"}},
		{"a half-written call", "run(() => { return { claimed: true", []string{"claimed"}},
		{"a spread before it", "declare const pair: [number, number]; combine(...pair, { claimed: true });", nil},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := placeFiles(row.source)
			checked := placeAnswers(test, files, "after its errors", boundOf(ConsistencyRequireBooleanName))
			unchecked := placeAnswers(test, files, "unchecked", boundOf(ConsistencyRequireBooleanName))
			if !slices.Equal(checked, row.want) || !slices.Equal(unchecked, row.want) {
				test.Errorf("reported %q checked and %q unchecked, want %q", checked, unchecked, row.want)
			}
		})
	}
}

// Asking whose a key is changes nothing a rule after it is told: a callback in the same call, before the literal or
// after it, keeps the parameter types the call gives. A type held on an argument for the question and left there would
// show here, in a rule that knows nothing of names.
func TestAskingWhatAPlaceDeclaresLeavesTheFileAsItWas(test *testing.T) {
	test.Parallel()
	const calls = `declare function read<Value>(read: (value: Value) => unknown, value: Value): void;
declare function change<Value, Change extends Partial<Value>>(
    value: Value, change: Change, read: (value: Value, change: Change) => unknown,
): Change;
declare const loose: any;
class User { claimed = true; name = 'a'; }
`
	later := []rule.Bound{boundOf(typescript.NoUnsafeMemberAccess), boundOf(ConsistencyRequireBooleanName)}
	names := []rule.Bound{
		boundOf(ConsistencyRequireBooleanName), boundOf(ConsistencyNoAbbreviatedIdentifier),
		boundOf(ConsistencyRequireTimeUnit),
	}
	for _, row := range []placeCase{
		{
			"the literal first",
			"pipe({ claimed: true, cfg: loose, delay: 5 }, (held) => [held.claimed, held.cfg.deep]);", nil,
		},
		{
			"the callback first",
			"read((held) => [held.claimed, held.cfg.deep], { claimed: true, cfg: loose, delay: 5 });", nil,
		},
		{
			"a call in a call",
			"pipe(run(() => { if(flag) { return { claimed: true, cfg: loose }; } " +
				"return { claimed: false, cfg: loose }; }), " +
				"(held) => pipe({ claimed: held.claimed, cfg: held.cfg }, (inner) => inner.cfg.deep));",
			nil,
		},
		{
			"a constraint on another parameter",
			"change(new User(), { claimed: true }, (held, given) => [held.name, given.claimed, loose.deep]);",
			nil,
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			files := placeFiles(calls + row.source)
			typesWithout := placeTypes(test, files)
			if typesWith := placeTypes(test, files, names...); !slices.Equal(typesWith, typesWithout) {
				test.Errorf("the names' types are\n%q\nafter the name rules, and without them\n%q", typesWith,
					typesWithout)
			}
			for _, each := range later {
				without := placeAnswers(test, files, "unchecked", each)
				with := placeAnswers(test, files, "unchecked", append(slices.Clone(names), each)...)
				if len(without) == 0 || !slices.Equal(with, without) {
					test.Errorf("%s reported %q after the name rules, and %q without them", each.Name, with, without)
				}
			}
		})
	}
}
