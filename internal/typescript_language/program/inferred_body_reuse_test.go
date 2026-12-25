package program_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// bodyRow is one library and one edit inside a function body of it: `EDIT` in its text is before, then after.
type bodyRow struct {
	library       string
	before, after string

	// safe is why an importer sees nothing of the edit, for a row whose cold walk is the same on both sides, and empty
	// for one whose importer sees it.
	safe string
}

// numbered is a row whose edit turns one number into another, which no inferred type and no emitted declaration shows.
func numbered(library string) bodyRow { return bodyRow{library: library, before: "1", after: "2"} }

// unseen is numbered for a body no type carries anything out of.
func unseen(why string, library string) bodyRow {
	return bodyRow{library: library, before: "1", after: "2", safe: why}
}

const (
	writtenReturn = "the written return type is what the importer gets, and nothing of the body"
	noExpando     = "the assignment inside the body adds no member the export's type has"
)

// inferredBodyRows are the ways a type can carry a declaration out of a function's body to an importer, and the
// written forms beside them that can't.
func inferredBodyRows() map[string]bodyRow {
	run := "declare function run<T>(callback: (text: string) => T): T;\n"
	// Which argument a type parameter is inferred from moves with whether the other function is context-sensitive, and
	// `this` in its body makes it so. Its own return type is written.
	steered := func(declaration string, call string) bodyRow {
		return bodyRow{
			library: "const external = { status: \"ready\" as string };\n" + declaration + "\n" + call + "\n",
			before:  "", after: "void this;",
		}
	}
	written := "(): { status: string } { EDIT return { status: \"\" }; }"

	return map[string]bodyRow{
		"a function":            numbered("export function made() { return { a: EDIT }; }"),
		"a contextual callback": numbered(run + "export const made = run((text) => ({ b: text, b2: EDIT }));"),
		"a generator":           numbered("export function* made() { yield { d: EDIT }; }"),
		"a generator's return":  numbered("export function* made() { yield 0; return { d: EDIT }; }"),
		"an async function":     numbered("export async function made() { return { f: EDIT }; }"),
		"a getter":              numbered("export class Made { get one() { return { h: EDIT }; } }"),
		"an object's getter":    numbered("export const made = { get three() { return { j: EDIT }; } };"),
		"a method":              numbered("export class Made { inferred() { return { gg: EDIT, self: this }; } }"),
		"a class expression":    numbered("export function made() { return class { l = { l2: EDIT }; }; }"),
		"an arrow in an object": numbered("export const made = { inferred: () => ({ p: EDIT }) };"),
		"a satisfied object": numbered("export const made = { run() { return { o: EDIT }; } } " +
			"satisfies Record<string, () => unknown>;"),
		"a constructor's field":  numbered("export class Made { field; constructor() { this.field = { r: EDIT }; } }"),
		"a static block's field": numbered("export class Made { static field; static { this.field = { s: EDIT }; } }"),
		"a parameter's default":  numbered("export function made(value = () => ({ bb: EDIT })): void { void value; }"),
		"a namespace's function": numbered("export namespace Made { " +
			"export function inside() { return { dd: EDIT }; } }"),
		"a default export": numbered("export default () => ({ ee: EDIT });"),
		"a mixin": numbered("type Constructor = new (...values: any[]) => object;\n" +
			"function mixin<Base extends Constructor>(base: Base) { return class extends base { aa = EDIT; }; }\n" +
			"export class Made extends mixin(Object) {}"),
		"a local type predicate": numbered("export function made(value: unknown) " +
			"{ class Local { k = EDIT; } return value instanceof Local; }"),
		"typeof a local": numbered("export function made() " +
			"{ const local = { n: EDIT }; type LocalType = typeof local; return null as unknown as LocalType; }"),
		"ReturnType of another function": numbered("function other() { return { rt: EDIT }; }\n" +
			"export function made(): ReturnType<typeof other> { return other(); }"),
		"a private member": numbered("function secret() { return { sc: EDIT }; }\n" +
			"export class Made { private readonly secret = secret(); shown() { return this.secret; } }"),

		"steered by an object's method, first": steered(
			"declare function pick<T>(parts: { m(): T; b: () => T }): T;",
			"export const made = pick({ m"+written+", b: () => external });"),
		"steered by an object's method, last": steered(
			"declare function pick<T>(parts: { m(): T; b: () => T }): T;",
			"export const made = pick({ b: () => external, m"+written+" });"),
		"steered by a function argument, first": steered(
			"declare function pick<T>(m: () => T, b: () => T): T;",
			"export const made = pick(function "+written+", () => external);"),

		"a written callback": unseen(writtenReturn,
			run+"export const made = run((text): { c: string } => ({ c: text + EDIT }));"),
		"a written generator": unseen(writtenReturn,
			"export function* made(): Generator<{ e: number }> { yield { e: EDIT }; }"),
		"a written async function": unseen(writtenReturn,
			"export async function made(): Promise<{ g: number }> { const g = { g: EDIT }; return g; }"),
		"a written getter": unseen(writtenReturn,
			"export class Made { get two(): { i: number } { return { i: EDIT }; } }"),
		"a written class expression": unseen(writtenReturn,
			"export function made(): new () => { m: number } { return class { m = EDIT; }; }"),
		"a written arrow in an object": unseen(writtenReturn,
			"export const made = { written: (): { q: number } => ({ q: EDIT }) };"),
		"a written variable": unseen("the variable's own type is written, and the arrow only has to fit it",
			"export const made: () => { cc: number } = () => { const cc = { cc: EDIT }; return cc; };"),
		"a written overload": unseen("an importer sees the overloads and never the implementation",
			"export function made(value: string): { ff: number };\n"+
				"export function made(value: unknown) { return { ff: Number(value) + EDIT }; }"),
		"a written immediate call": unseen(writtenReturn,
			"export const made = ((): { hh: number } => ({ hh: EDIT }))();"),
		"a written function inside another": unseen(writtenReturn,
			"export function made() { function inner(): { z: number } { const deep = { z: EDIT }; return deep; } return inner; }"),
		"an evolving variable": unseen("an importer sees the variable as any, whatever a function assigns it",
			"export let made; export function sets(): void { made = { x: EDIT }; }"),
		"a member assigned through any": unseen(noExpando,
			"export function target(): void {}\nexport function made(): void { (target as any).meta = { t: EDIT }; }"),
		"a member assigned to itself": unseen(noExpando,
			"export function made(): void { (made as any).meta = { v: EDIT }; }"),
		"steered by a function argument, last": {
			library: "const external = { status: \"ready\" as string };\n" +
				"declare function pick<T>(b: () => T, m: () => T): T;\n" +
				"export const made = pick(() => external, function " + written + ");",
			before: "", after: "void this;",
			safe: "the first argument already decides the type, context-sensitive or not",
		},
	}
}

// scriptBodyRows are inferredBodyRows for a JavaScript library, whose bodies give members to what they are in.
func scriptBodyRows() map[string]bodyRow {
	return map[string]bodyRow{
		"a constructor function": unseen("the compiler no longer reads `this.a =` in a plain function as a member",
			"export function Made() { this.a = { b: EDIT }; }"),
		"a method that adds a field": numbered(
			"export class Made { /** @returns {void} */ setup() { this.late = { c: EDIT }; } }"),
		"a written function": unseen(writtenReturn,
			"/** @returns {{ d: number }} */\nexport function made() { return { d: EDIT }; }"),
	}
}

// handedOutRule reports every declaration of the project's that a type an import hands out leads to, by its text, or
// by its kind and name alone when it holds a function's body. It stands for any rule keyed on shapes: whatever one can
// read of an imported declaration without descending into a body, this reads.
func handedOutRule() rule.Rule[rule.NoOptions] {
	return rule.Rule[rule.NoOptions]{
		Name:             "fixture/handed-out",
		NeedsTypeChecker: true,
		TypeReach:        rule.TypeReachShapes,
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindImportDeclaration: func(node *ast.Node) {
				module := ruleContext.TypeChecker.GetSymbolAtLocation(node.AsImportDeclaration().ModuleSpecifier)
				if module == nil {
					return
				}
				ruleContext.ReportNode(node, rule.Message{
					Id:          "handedOut",
					Description: strings.Join(handedOut(ruleContext.TypeChecker, module), "\n"),
				})
			}}
		},
	}
}

// handedOut is every project declaration a type of module's exports leads to, sorted.
func handedOut(typeChecker *checker.Checker, module *ast.Symbol) []string {
	found := map[string]bool{}
	seen := map[*checker.Type]bool{}
	pending := []*checker.Type{}
	push := func(reached *checker.Type) {
		if reached != nil && !seen[reached] {
			seen[reached] = true
			pending = append(pending, reached)
		}
	}
	note := func(symbol *ast.Symbol) {
		if symbol == nil {
			return
		}
		for _, declaration := range symbol.Declarations() {
			if file := ast.GetSourceFileOfNode(declaration); file != nil && !file.IsDeclarationFile {
				found[declarationSeen(file, declaration)] = true
			}
		}
	}
	for _, exported := range typeChecker.GetExportsOfModule(module) {
		note(exported)
		if exported.Flags()&ast.SymbolFlagsValue != 0 {
			push(typeChecker.GetTypeOfSymbol(exported))
		}
		if exported.Flags()&ast.SymbolFlagsType != 0 {
			push(typeChecker.GetDeclaredTypeOfSymbol(exported))
		}
		// A namespace's own exports, which its type holds as properties.
	}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		note(current.Symbol())
		if current.Flags()&checker.TypeFlagsUnionOrIntersection != 0 {
			for _, part := range current.Types() {
				push(part)
			}
		}
		if current.Flags()&checker.TypeFlagsObject == 0 {
			continue
		}
		if current.ObjectFlags()&checker.ObjectFlagsReference != 0 {
			for _, argument := range checker.CheckerGetTypeArguments(typeChecker, current) {
				push(argument)
			}
		}
		if current.Symbol() != nil && rule.IsDeclaredOnlyInDeclarationFiles(current.Symbol()) {
			continue
		}
		for _, property := range typeChecker.GetPropertiesOfType(current) {
			note(property)
			push(typeChecker.GetTypeOfSymbol(property))
		}
		for _, kind := range []checker.SignatureKind{checker.SignatureKindCall, checker.SignatureKindConstruct} {
			for _, signature := range typeChecker.GetSignaturesOfType(current, kind) {
				for _, parameter := range signature.Parameters() {
					push(typeChecker.GetTypeOfSymbol(parameter))
				}
				push(typeChecker.GetReturnTypeOfSignature(signature))
				if predicate := typeChecker.GetTypePredicateOfSignature(signature); predicate != nil {
					push(predicate.Type())
				}
			}
		}
	}
	lines := make([]string, 0, len(found))
	for line := range found {
		lines = append(lines, line)
	}
	slices.Sort(lines)
	return lines
}

// declarationSeen is a declaration's text, or its kind and name when it holds a function's body.
func declarationSeen(file *ast.SourceFile, declaration *ast.Node) string {
	var holdsBody func(node *ast.Node) bool
	holdsBody = func(node *ast.Node) bool {
		return ast.IsFunctionLikeDeclaration(node) && node.Body() != nil ||
			ast.IsClassStaticBlockDeclaration(node) || node.ForEachChild(holdsBody)
	}
	if !holdsBody(declaration) {
		return strings.TrimSpace(file.Text()[declaration.Pos():declaration.End()])
	}
	if name := declaration.Name(); name != nil && ast.IsIdentifier(name) {
		return declaration.Kind.String() + " " + name.Text()
	}
	return declaration.Kind.String()
}

const inferredBodyConfiguration = `{"compilerOptions": {"lib": ["ES2022"], "target": "ES2022", "module": "esnext",
	"moduleResolution": "bundler", "strict": true, "allowJs": true, "checkJs": true, "noEmit": true},
	"include": ["./*.ts", "./*.js"]}`

// A type the checker infers from a function's body can carry a declaration inside that body to an importer. The emitted
// declaration writes such a type by its structure, so an edit to the declaration moves no signature, and only the
// syntax of the body holds it (#qbqfw0w). Every row's replay says what a cold walk says.
func TestAShapeKeyedRuleSeesWhatAnInferredTypeCarriesOutOfABody(test *testing.T) {
	test.Parallel()
	rows := map[string]bodyRow{}
	names := map[string]string{}
	for name, row := range inferredBodyRows() {
		rows[name], names[name] = row, "library.ts"
	}
	for name, row := range scriptBodyRows() {
		rows["JavaScript, "+name], names["JavaScript, "+name] = row, "library.js"
	}
	for name, row := range rows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := writeProject(test, map[string]string{
				"tsconfig.json": inferredBodyConfiguration,
				names[name]:     strings.ReplaceAll(row.library, "EDIT", row.before) + "\n",
				"consumer.ts":   "import * as library from \"./library\";\nvoid library;\n",
			})
			rules := []rule.Entry{rule_testing.EntryOf(test, handedOutRule())}
			before, recorded, shapes := shapeWalk(test, root, rules, nil, nil)
			path := filepath.Join(root, names[name])
			edited := strings.ReplaceAll(row.library, "EDIT", row.after) + "\n"
			if writeError := os.WriteFile(path, []byte(edited), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
			after, _, _ := shapeWalk(test, root, rules, recorded, shapes)
			cold := diagnosticKeys(plainWalk(test, root, rules).Diagnostics)
			if len(cold) != 1 {
				test.Fatalf("the rule reports once, on consumer.ts, but a cold walk reports %v", cold)
			}
			if seen := !reflect.DeepEqual(diagnosticKeys(before.Diagnostics), cold); seen != (row.safe == "") {
				test.Fatalf("a cold walk sees the edit: %v, though the row says safe because %q\n%v",
					seen, row.safe, cold)
			}
			if cached := diagnosticKeys(after.Diagnostics); !reflect.DeepEqual(cached, cold) {
				test.Errorf("a stale replay:\n cached %v\n cold   %v", cached, cold)
			}
		})
	}
}

// The type check replays on the same shapes. A type declared inside a body is emitted by its name alone, so an edit to
// its members moves no signature and makes a type error in an importer all the same (#qbqfw0w).
func TestATypeCheckSeesATypeDeclaredInAnImportedBody(test *testing.T) {
	test.Parallel()
	local := "interface Local { value: EDIT }"
	for name, row := range map[string]struct{ library, read string }{
		"a function": {"export function make() { " + local + " return null! as Local; }", "library.make().value"},
		"an arrow":   {"export const make = () => { " + local + " return null! as Local; };", "library.make().value"},
		"a class": {
			"export function make() { class Local { value!: EDIT; } return new Local(); }",
			"library.make().value",
		},
		"a method": {
			"export class Maker { make() { " + local + " return null! as Local; } }",
			"new library.Maker().make().value",
		},
		"a getter": {
			"export class Maker { get made() { " + local + " return null! as Local; } }",
			"new library.Maker().made.value",
		},
		"a generator": {
			"export function* make() { " + local + " yield null! as Local; }",
			"[...library.make()][0]!.value",
		},
		"a predicate": {
			"export function is(input: unknown) { class Local { value!: EDIT; } return input instanceof Local; }",
			"(library.is(input) ? input.value : 0)",
		},
		"a field": {
			"export class Maker { made; constructor() { " + local + " this.made = null! as Local; } }",
			"new library.Maker().made.value",
		},
		"a private": {
			"function secret() { " + local + " return null! as Local; }\n" +
				"export class Maker { private made = secret(); }",
			"new library.Maker()[\"made\"].value",
		},
	} {
		edit := reachRow{edited: "library.ts", files: map[string]string{
			"library.ts": strings.ReplaceAll(row.library, "EDIT", "TYPE") + "\n",
			"consumer.ts": "import * as library from \"./library\";\n" +
				"export function read(input: unknown): number { void input; return " + row.read + "; }\n",
		}}
		for _, turn := range edit.turns() {
			test.Run(name+"/"+turn[0]+" to "+turn[1], func(test *testing.T) {
				test.Parallel()
				root := writeReachRow(test, edit, turn[0])
				if !requireTypeCheckReplaysTheTruth(test, root, func() { editReachRow(test, root, edit, turn[1]) }) {
					test.Fatal("nothing was replayed, so this proves nothing about a replay")
				}
			})
		}
	}
}

// leakRow is a library whose edit sits in a body that writes its return type, and what consumer.ts returns of it as
// result. `EDIT` turns between the two edits.
type leakRow struct {
	library, read, result string
	edits                 [2]string
}

// leakRows are the ways out of a body that its written return type doesn't close, by name.
func leakRows() map[string]leakRow {
	oneOrText := [2]string{"1", "\"one\""}
	// value is narrowed to a string where reader closes over it, for as long as no function assigns it.
	narrowed := func(assigner string) string {
		return "function start(): string | number { return \"a\"; }\nlet value = start();\n" +
			"if (typeof value !== \"string\") throw new Error(\"no\");\nconst reader = () => value;\n" + assigner +
			"\nexport class Maker { private made = reader(); }"
	}
	assigns := func(assigner string, edit string) leakRow {
		return leakRow{narrowed(assigner), "new library.Maker()[\"made\"]", "string", [2]string{"", edit}}
	}
	// pick infers from its first part that isn't context-sensitive, which a `this` in m's body decides.
	steers := func(edit string) leakRow {
		return leakRow{
			"interface First { status: string; first?: 1 }\ninterface Second { status: string; second?: 2 }\n" +
				"const external: Second = { status: \"ready\" };\n" +
				"function mixin(value: unknown): new () => object { void value; return Object; }\n" +
				"declare function pick<T>(parts: { m(): T; b: () => T }): T;\n" +
				"export class Maker { private made = pick({ " +
				"m(): First { EDIT return { status: \"\" }; }, b: () => external }); }",
			"new library.Maker()[\"made\"].first", "1 | undefined", [2]string{"", edit},
		}
	}
	return map[string]leakRow{
		"a return type of a value in the body": {
			"export function make(): typeof local { const local = { value: EDIT }; return local; }",
			"library.make().value", "number", oneOrText,
		},
		"a type parameter bound to a value in the body": {
			"export function make<T extends typeof local>(input?: T): T { " +
				"const local = { value: EDIT }; return input ?? (local as T); }",
			"library.make().value", "number", oneOrText,
		},
		"a return type keyed by a value in the body": {
			"export function make(): { [key]: number } { const key = EDIT; return null!; }",
			"library.make().first", "number", [2]string{"\"first\"", "\"second\""},
		},
		"a getter's type of a value in the body": {
			"export class Maker { get made(): typeof local { const local = { value: EDIT }; return local; } }",
			"new library.Maker().made.value", "number", oneOrText,
		},
		"an arrow called where it is written": {
			"let state: string | number = Math.random();\n((): void => { state = EDIT; })();\n" +
				"const snapshot = state;\nexport class Maker { private made = snapshot; }",
			"new library.Maker()[\"made\"]", "number", oneOrText,
		},
		"a function called where it is written, which throws": {
			"let state: string | number = Math.random();\n" +
				"if (Math.random() > 2) { state = \"one\"; (function (): void { EDIT })(); }\n" +
				"const snapshot = state;\nexport class Maker { private made = snapshot; }",
			"new library.Maker()[\"made\"]", "number", [2]string{"", "throw new Error(\"stop\");"},
		},
		"a function that assigns a variable":    assigns("export function reset(): void { EDIT }", "value = 1;"),
		"a function that destructures into one": assigns("export function reset(): void { EDIT }", "[value] = [1];"),
		"a function that loops over one": assigns(
			"export function reset(): void { EDIT }", "for (value of [1]) break;"),
		"a function that assigns one its own block hides elsewhere": assigns(
			"export function reset(): void { { let value = 1; value = 2; void value; } EDIT }", "value = 1;"),
		"a setter that assigns a variable": assigns(
			"export class Other { set change(next: number) { EDIT } }", "value = next;"),
		"a constructor that assigns a variable": assigns(
			"export class Other { constructor(next: number) { EDIT } }", "value = next;"),
		"a cut function in a kept one": {
			"export class Maker { private made; constructor() { let value = Math.random() as string | number; " +
				"if (typeof value !== \"number\") throw new Error(\"no\"); " +
				"const reset = (): void => { EDIT }; const read = () => value; this.made = read(); reset(); } }",
			"new library.Maker()[\"made\"]", "number", [2]string{"", "value = \"one\";"},
		},
		"a parameter another's default closes over": {
			"export class Maker { private make(value: string | number, " +
				"read = typeof value === \"string\" ? () => value : () => \"\"): void { EDIT void read; } }",
			"null! as ReturnType<NonNullable<Parameters<library.Maker[\"make\"]>[1]>>",
			"string", [2]string{"", "value = 1;"},
		},
		"a member assigned to a function of its namespace": {
			"declare const inner: any;\nexport function outer(): void { inner.held = { value: EDIT }; }\n" +
				"export namespace outer { export function inner(): void { return; } }",
			"library.outer.inner.held.value", "number", oneOrText,
		},
		"a `this` in an arrow, which is its function's": {
			"interface First { status: string; first?: 1 }\ninterface Second { status: string; second?: 2 }\n" +
				"const external: Second = { status: \"ready\" };\nconst own: First = { status: \"\" };\n" +
				"declare function pick<T>(parts: { m(): T; b: () => T }): T;\n" +
				"export class Maker { private made = pick({ " +
				"m() { const log = (): void => { EDIT }; log(); return own; }, b: () => external }); }",
			"new library.Maker()[\"made\"].first", "1 | undefined", [2]string{"", "void this;"},
		},
		"parameters destructured together, which narrow each other": {
			"type Choice = { kind: \"text\"; value: string } | { kind: \"count\"; value: number };\n" +
				"export class Maker { private make({ kind, value }: Choice, " +
				"extra = kind === \"text\" ? value : \"\"): void { EDIT void extra; } }",
			"null! as NonNullable<Parameters<library.Maker[\"make\"]>[1]>", "string",
			[2]string{"", "value = 1; void value;"},
		},
		"a method's key, outside its parameters": {
			narrowed("export function reset(): void { " +
				"class Inner { [String(EDIT)](value: number): void { void value; } } void Inner; }"),
			"new library.Maker()[\"made\"]", "string", [2]string{"0", "value = 1"},
		},
		"a member assigned past a loop's variable of its name": {
			"export function outer(): void { for (const inner of [{ held: { value: EDIT } }]) " +
				"{ if (inner) { inner.held = { value: EDIT }; } } }\n" +
				"export namespace outer { export function inner(): void { return; } }",
			"library.outer.inner.held.value", "number", oneOrText,
		},
		"`this` where it steers inference":      steers("void this;"),
		"`this` in a class's `extends`":         steers("class Inner extends mixin(this) {} void Inner;"),
		"`this` as the type of a class's field": steers("class Inner { next?: this; } void Inner;"),
		"`this` in a type predicate inside the body": steers(
			"let is: ((x: unknown) => asserts this) | undefined; void is;"),
	}
}

// A written return type doesn't close a body: its header can name what the body declares, it can run where it is
// written, assign what a closure elsewhere reads narrowed, add a member to a function, and hold the `this` that decides
// what a call infers. An edit that changes an importer's types through one is checked again (#qbqfw0w).
func TestATypeCheckSeesWhatLeavesABodyWithItsReturnTypeWritten(test *testing.T) {
	test.Parallel()
	for name, row := range leakRows() {
		edit := reachRow{edited: "library.ts", files: map[string]string{
			"library.ts": strings.ReplaceAll(row.library, "EDIT", "TYPE") + "\n",
			"consumer.ts": "import * as library from \"./library\";\n" +
				"export function read(): " + row.result + " { return " + row.read + "; }\n",
		}}
		for turnName, turn := range map[string][2]string{
			"there": row.edits,
			"back":  {row.edits[1], row.edits[0]},
		} {
			test.Run(name+"/"+turnName, func(test *testing.T) {
				test.Parallel()
				root := writeReachRow(test, edit, turn[0])
				if !requireTypeCheckReplaysTheTruth(test, root, func() { editReachRow(test, root, edit, turn[1]) }) {
					test.Fatal("nothing was replayed, so this proves nothing about a replay")
				}
			})
		}
	}
}

// A comment is left out of a shape only when nothing reads it. The compiler reads `@jsx` on any line of a block comment
// at the head of a file, and it sets what the file's JSX is, here the type of a private member of library.tsx's, which
// the file's declaration output leaves out.
func TestATypeCheckSeesAPragmaOnALaterLineOfAnImportedComment(test *testing.T) {
	test.Parallel()
	row := reachRow{edited: "library.tsx", words: [2]string{"", "\n * @jsx other"}, files: map[string]string{
		"tsconfig.json": `{"compilerOptions": {"target": "ES2022", "module": "esnext", "moduleResolution": "bundler",
			"strict": true, "noEmit": true, "jsx": "react", "jsxFactory": "one"}, "include": ["./*.ts", "./*.tsx"]}`,
		"factories.ts": factoryOf("one", "number") + factoryOf("other", "string"),
		"library.tsx": "/* a noteTYPE */\nimport { one, other } from \"./factories\";\nvoid one;\nvoid other;\n" +
			"export class Maker { private made = <a />; }\n",
		"consumer.ts": "import { Maker } from \"./library\";\nexport const value: number = new Maker()[\"made\"].value;\n",
	}}
	for name, turn := range map[string][2]string{"added": row.words, "removed": {row.words[1], row.words[0]}} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root := writeReachRow(test, row, turn[0])
			if !requireTypeCheckReplaysTheTruth(test, root, func() { editReachRow(test, root, row, turn[1]) }) {
				test.Fatal("nothing was replayed, so this proves nothing about a replay")
			}
		})
	}
}

// factoryOf declares a JSX factory by name whose elements hold a value of kind.
func factoryOf(name string, kind string) string {
	return "export declare function " + name + "(...parts: unknown[]): " + name + ".JSX.Element;\n" +
		"export declare namespace " + name + " { namespace JSX { interface Element { value: " + kind + " }\n" +
		"  interface IntrinsicElements { a: object } } }\n"
}

// A line break says which declaration a doc comment beside it belongs to, and where a statement ends, so a shape holds
// each on its own side of a comment. The type each edit moves is one the declaration output leaves out.
func TestATypeCheckSeesALineBreakMoveInAnImportedBody(test *testing.T) {
	test.Parallel()
	documented := func(before string, after string) reachRow {
		return reachRow{edited: "library.js", words: [2]string{before, after}, files: map[string]string{
			"tsconfig.json": inferredBodyConfiguration,
			"library.js": "function secret() { const held = { first: 1,TYPEsecond: 1 }; return held.second; }\n" +
				"export class Maker { /** @private */ made = secret(); }\n",
			"consumer.ts": "import { Maker } from \"./library\";\n" +
				"export const value: string = new Maker()[\"made\"];\n",
		}}
	}
	for name, row := range map[string]reachRow{
		"a doc comment that crosses one":         documented(" /** @type {any} */\n", "\n/** @type {any} */ "),
		"a doc comment that gets a line its own": documented(" /** @type {any} */\n", "\n/** @type {any} */\n"),
		"a line separator in a comment": {
			edited: "library.ts", words: [2]string{"", "// a note\u2028"},
			files: map[string]string{
				"library.ts": "function secret() { return TYPE1; }\nexport class Maker { private made = secret(); }\n",
				"consumer.ts": "import { Maker } from \"./library\";\n" +
					"export const value: number = new Maker()[\"made\"];\n",
			}},
	} {
		for turnName, turn := range map[string][2]string{"there": row.words, "back": {row.words[1], row.words[0]}} {
			test.Run(name+"/"+turnName, func(test *testing.T) {
				test.Parallel()
				root := writeReachRow(test, row, turn[0])
				if !requireTypeCheckReplaysTheTruth(test, root, func() { editReachRow(test, root, row, turn[1]) }) {
					test.Fatal("nothing was replayed, so this proves nothing about a replay")
				}
			})
		}
	}
}

// A computed name is printed as its file spells it, so an edit to a comment inside one changes the words of an error
// in another file.
func TestATypeCheckSeesACommentInAnImportedComputedName(test *testing.T) {
	test.Parallel()
	row := reachRow{edited: "library.ts", words: [2]string{"/* old */", "/* new */"}, files: map[string]string{
		"library.ts": "export const key: unique symbol = Symbol();\n" +
			"export interface Held { readonly [TYPE key]: number }\n",
		"consumer.ts": "import { key, type Held } from \"./library\";\n" +
			"export const write = (held: Held): void => { held[key] = 1; };\n",
	}}
	root := writeReachRow(test, row, row.words[0])
	if !requireTypeCheckReplaysTheTruth(test, root, func() { editReachRow(test, root, row, row.words[1]) }) {
		test.Fatal("nothing was replayed, so this proves nothing about a replay")
	}
}
