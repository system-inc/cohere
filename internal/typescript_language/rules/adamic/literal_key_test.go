package adamic

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// expectLiteralsNamedAsTyped holds literalKey to the checker over a file just read: each object literal it names is
// named as keysOf names the literal's type. It gives how many it named and how many it left to the checker.
func expectLiteralsNamedAsTyped(test *testing.T, reading *flowReading, sourceFile *ast.SourceFile) (int, int) {
	test.Helper()
	named, left := 0, 0
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindObjectLiteralExpression {
			key, isNamed := reading.names.literalKey(node)
			if isNamed {
				named++
				typed := reading.names.keysOf(reading.typeChecker.GetTypeAtLocation(node))
				if !slices.Equal(typed, []flowKey{key}) {
					test.Errorf("%s: the literal %s is named %+v, and its type %+v", sourceFile.FileName(),
						strings.TrimSpace(sourceFile.Text()[node.Pos():node.End()]), key, typed)
				}
			} else {
				left++
			}
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	return named, left
}

// TestALiteralIsNamedAsItsTypeIs: an object literal is named from its own node just as its type is, whatever is around
// it or in it, but for one with a spread and one in a `with` statement, which are left to the checker.
func TestALiteralIsNamedAsItsTypeIs(test *testing.T) {
	test.Parallel()
	javaScript := strings.Replace(adamicConfiguration, `"noEmit": true,`,
		`"noEmit": true, "allowJs": true, "checkJs": true,`, 1)
	for name, row := range map[string]struct {
		// file is the literals' file, Case.ts where there is none, read under javaScript where it is one.
		file   string
		source string
		named  int
		left   int
	}{
		"in a generic function and what it holds": {
			source: "export function made<Value>(value: Value): object {\n" +
				"\tconst held: { x: Value } = { x: value };\n\treturn { held, plain: { y: 1 } };\n}\n",
			named: 3,
		},
		"in a generic class's method and field": {
			source: "export class Made<Value> {\n\theld?: Value;\n\tfield: object = { a: 1 };\n" +
				"\tmake(): object {\n\t\treturn { b: {} };\n\t}\n}\n",
			named: 3,
		},
		"into a mapped and a conditional type": {
			source: "type Mapped<Value> = { [Key in keyof Value]: Value[Key] };\n" +
				"type Chosen<Value> = Value extends string ? { a: Value } : { b: Value };\n" +
				"export const mapped: Mapped<{ x: 1 }> = { x: 1 };\nexport const chosen: Chosen<'x'> = { a: 'x' };\n",
			named: 2,
		},
		"a destructuring target and its defaults": {
			source: "let a: unknown;\nlet b: { c: number } = { c: 1 };\n" +
				"({ a = { d: 1 }, b = { c: 2 } } = { a: {}, b: { c: 3 } });\nvoid a;\nvoid b;\n",
			named: 7,
		},
		"with values whose types are errors": {
			source: "export const wrong: { x: number } = { x: missing, x: 2, [alsoMissing]: 3 };\n" +
				"export const circular: object = { x: circular };\n",
			named: 2,
		},
		"under as const, satisfies, a cast and parentheses": {
			source: "export const constant: object = { x: { y: 1 } } as const;\n" +
				"export const satisfied = { x: 1 } satisfies object;\nexport const cast: object = <object>{ x: 1 };\n" +
				"export const wrapped: object = (({ x: 1 }));\n",
			named: 5,
		},
		"widened into a let": {
			source: "let widened = { x: null };\nwidened = { x: null };\nexport const held: object = widened;\n",
			named:  2,
		},
		"two in a condition and more in an array": {
			source: "declare const either: boolean;\nexport const chosen: object = either ? { x: 1 } : { y: 1 };\n" +
				"export const listed: object[] = [{ x: 1 }, { y: 2 }, {}];\n",
			named: 5,
		},
		"empty": {source: "export const empty: {} = {};\n", named: 1},
		"with a getter and a method that use this": {
			source: "export const held: object = {\n\tx: 1,\n\tget y() {\n\t\treturn { z: this.x };\n\t},\n" +
				"\tmethod() {\n\t\treturn { held: this };\n\t},\n};\n",
			named: 3,
		},
		"with functions typed by their context": {
			source: "interface Handlers {\n\ton: (held: { x: number }) => object;\n}\n" +
				"export const handlers: Handlers = { on(held) {\n\tconst seen: { x: number } = held;\n" +
				"\treturn { seen };\n} };\n" +
				"declare function use<Value>(options: { value: Value; done: (value: Value) => object }): void;\n" +
				"use({ value: { x: 1 }, done: function(value) {\n\tconst seen: { x: number } = value;\n" +
				"\treturn { seen };\n} });\n",
			named: 5,
		},
		"in JavaScript, a member assigned later among them": {
			file: "Case.js",
			source: "const later = {};\nlater.x = { a: 1 };\n" +
				"/** @type {{ x?: number }} */\nexport const typed = { x: 1 };\n" +
				"export const cast = /** @type {object} */ ({ y: 1 });\n" +
				"/** @satisfies {object} */\nexport const satisfied = { z: 1 };\n/** @type {object} */\n" +
				"export const held = later;\n/** @template Value @param {Value} value @returns {object} */\n" +
				"export function made(value) {\n\treturn { value };\n}\n",
			named: 6,
		},
		"with a spread": {
			source: "declare const loose: any;\ndeclare const either: { x: number } | { y: number };\n" +
				"export const first: object = { ...loose, a: 1 };\nexport const last: object = { a: 1, ...loose };\n" +
				"export const chosen: object = { ...either };\nexport const nested: object = { a: { ...loose } };\n" +
				"export function made<Value extends { x: number }>(value: Value): object {\n" +
				"\treturn { ...value, z: 1 };\n}\n",
			named: 1, left: 5,
		},
		"in a with statement": {
			source: "declare const holder: { x: number };\nwith(holder) {\n\tconst held: { x: number } = { x: 1 };\n" +
				"\tvoid held;\n}\n",
			left: 1,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			file, configuration := row.file, javaScript
			if file == "" {
				file, configuration = "Case.ts", adamicConfiguration
			}
			// fixtureParts holds every literal of a fixture to the checker's name.
			fixtureParts(test, map[string]string{file: row.source}, indexBuild{configuration: configuration})
			graph := indexGraph(test, map[string]string{file: row.source},
				indexBuild{checkers: 1, configuration: configuration})
			walkProbe(test, graph, func(ruleContext rule.Context) {
				reading := newFlowReading(ruleContext.TypeChecker, ruleContext.Program)
				for _, sourceFile := range graph.ProjectFiles() {
					if !strings.HasSuffix(sourceFile.FileName().AsString(), "/"+file) {
						continue
					}
					named, left := expectLiteralsNamedAsTyped(test, reading, sourceFile)
					if named != row.named || left != row.left {
						test.Errorf("%d literals are named by themselves and %d left to the checker, want %d and %d",
							named, left, row.named, row.left)
					}
					return
				}
				test.Errorf("%s is not among the program's files, so nothing was compared", file)
			})
		})
	}
}

// TestALiteralsRoadStartsAtItsOwnName: a literal written into a slot gives its file's part the road from the literal's
// own type to the slot's, an open one in a generic function, and none where the slot names no type.
func TestALiteralsRoadStartsAtItsOwnName(test *testing.T) {
	test.Parallel()
	part := fixtureParts(test, map[string]string{
		"Case.ts": "export interface Style {\n\tcontent?: string;\n}\n" +
			"export const styled: Style = { content: 'made' };\n" +
			"export function made<Value>(): Style {\n\treturn { content: 'made' };\n}\n" +
			"export const plain = { content: 'plain' };\n",
	}, indexBuild{})["Case.ts"]
	style := flowKey{declaration: "Case.ts#265:Style"}
	want := []copyRoad{
		{from: flowKey{declaration: "Case.ts#261:styled/211:~1"}, to: style},
		{from: flowKey{declaration: "Case.ts#263:made/211:~1", open: true}, to: style},
	}
	if !slices.Equal(part.roads, want) {
		test.Errorf("the part's roads are %+v, want %+v", part.roads, want)
	}
}
