package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// uncreatedFieldTypes are what a class's field is given as and seen as. Seen so, a value behind the field could hold a
// `note` of any type, which is no-optional-widening's finding, and take a `kind` it can't read, invariant-mutable's.
const uncreatedFieldTypes = `interface Narrow { kind: 'a' }
interface Wide { kind: string; note?: string }
`

// uncreatedFieldSeen is an instance of Token given as a wider one, which invariant-mutable judges where nominal-class is
// off or only warns, and as a plain readonly view of that, which both rules judge at any setting.
const uncreatedFieldSeen = `declare const given: Token<Narrow>;
export const seen: Token<Wide> = given;
export const plain: Readonly<Token<Wide>> = given;
`

// expectFieldJudged holds the field of a class called Token, as class and the files beside it write it, to a finding of
// each rule wherever that rule judges it, or to none at any setting where nothing creates the field.
func expectFieldJudged(test *testing.T, class string, more map[string]string, isJudged bool) {
	test.Helper()
	files := withFiles(more, map[string]string{"Case.ts": uncreatedFieldTypes + class + uncreatedFieldSeen})
	expectNoTypeErrors(test, files)
	for name, setting := range classSettings {
		widening := rule_testing.RunTypedFilesGuarded(test, NoOptionalWidening, withFiles(adamicSupport, files), "Case.ts",
			rule.Given[NoOptionalWideningOptions]{}, rule_testing.Guards{
				NoOptionalWidening.Name: setting.own,
				NoHiddenKeyWrite.Name:   rule_testing.GuardOnEverywhere,
				InvariantMutable.Name:   rule_testing.GuardOnEverywhere,
			})
		mutable := runInvariantMutableBeside(test, files, setting.classes, setting.own)
		wantWidening, wantMutable := 0, 0
		if isJudged {
			wantWidening, wantMutable = 1, 1
			if setting.takesOver {
				wantMutable = 2
			}
		}
		if len(widening.Diagnostics) != wantWidening || len(mutable.Diagnostics) != wantMutable {
			test.Errorf("%s: want %d of no-optional-widening and %d of invariant-mutable, got\n%s%s", name, wantWidening,
				wantMutable, messagesOf(widening), messagesOf(mutable))
		}
	}
}

// TestAFieldNothingCreatesIsPassedBy: a `declare readonly` field is there for the type checker alone, as an injection
// token's type or an ORM column's configuration is, so no value sits behind it for either rule to judge.
func TestAFieldNothingCreatesIsPassedBy(test *testing.T) {
	test.Parallel()
	for name, class := range map[string]string{
		"an injection token's type": `class Token<Value> {
	declare readonly type?: Value;
	readonly key: string;
	constructor(key: string) { this.key = key; }
}
`,
		"an ORM column's configuration": `class Token<Config> { declare readonly _: Config; readonly name = 'id'; }
`,
		"one an abstract class's subclasses inherit": `abstract class Schema<Output> {
	declare readonly _output: Output;
	abstract accepts(data: unknown): boolean;
}
class Token<Output> extends Schema<Output> {
	accepts(data: unknown): boolean { return data !== undefined; }
}
`,
		"one its subclass declares again": `class Named<Value> { declare readonly type?: Value; }
class Token<Value> extends Named<Value> { declare readonly type?: Value; }
`,
		"one under a symbol": `declare const brand: unique symbol;
class Token<Value> { declare readonly [brand]?: Value; readonly key = 'a'; }
`,
		"one beside fields the class writes, and a method that returns the instance": `class Token<Value> {
	declare readonly type?: Value;
	key = 'a';
	count = 0;
	named(key: string): this { this.key = key; this['count'] += 1; return this; }
	typed(): boolean { return this.type !== undefined; }
}
`,
		"one a static member is handed its class beside": `class Token<Value> {
	declare readonly type?: Value;
	static readonly every: unknown[] = [];
	static { this.every.push(this); }
}
`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectFieldJudged(test, class, nil, false)
		})
	}
}

// TestAFieldSomethingMayCreateIsJudged: `declare` says only that its own line creates nothing. A base class's field, a
// write in the constructor, a constructor that hands out `this`, a decorator, a base whose code can't be read and a
// write from outside each put a value there, and a declaration file's class says nothing either way.
func TestAFieldSomethingMayCreateIsJudged(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		class string
		more  map[string]string
	}{
		"a base class's own field": {class: `declare function made<Value>(): Value;
class Held<Value> { readonly type: Value = made(); }
class Token<Value> extends Held<Value> { declare readonly type: Value; }
`},
		"a base class's field its constructor sets": {class: `class Held<Value> {
	readonly type: Value;
	constructor(type: Value) { this.type = type; }
}
class Token<Value> extends Held<Value> { declare readonly type: Value; }
`},
		"a real field beside an empty one": {class: `declare function made<Value>(): Value;
class Token<Value> { declare readonly type?: Value; readonly held: Value = made(); }
`},
		"a base class's constructor filling in its subclasses' fields": {class: `class Model {
	constructor(init: object) { Object.assign(this, init); }
}
class Token<Value> extends Model { declare readonly type: Value; }
`},
		"the class's own constructor filling it in": {class: `class Token<Value> {
	declare readonly type: Value;
	constructor(init: { type: Value }) { Object.assign(this, init); }
}
`},
		"a write in the constructor": {class: `class Token<Value> {
	declare readonly type: Value;
	constructor(type: Value) { this.type = type; }
}
`},
		"a write in the constructor by its key": {class: `class Token<Value> {
	declare readonly type: Value;
	constructor(type: Value) { this['type'] = type; }
}
`},
		"a method that hands the instance on": {class: `declare function filled(token: object): void;
class Token<Value> { declare readonly type: Value; fill(): void { filled(this); } }
`},
		"a class decorator": {class: `declare function filled(target: unknown, context: unknown): void;
@filled
class Token<Value> { declare readonly type: Value; }
`},
		"a method's decorator": {class: `declare function filled(target: unknown, context: unknown): void;
class Token<Value> { declare readonly type: Value; @filled run(): void {} }
`},
		"a base a function makes": {class: `declare function made(): new () => object;
class Token<Value> extends made() { declare readonly type: Value; }
`},
		"a base a declaration file declares": {
			class: "import { Model } from './Model.js';\n" +
				"class Token<Value> extends Model { declare readonly type: Value; }\n",
			more: map[string]string{"Model.d.ts": "export declare class Model { save(): void; }\n"},
		},
		"a declaration file's class": {
			class: "import type { Token } from './Token.js';\n",
			more:  map[string]string{"Token.d.ts": "export declare class Token<Value> { readonly type?: Value; }\n"},
		},
		"an ambient class": {class: "declare class Token<Value> { readonly type?: Value; }\n"},
		"a field that can be written from outside": {class: `class Token<Value> { declare type?: Value; }
`},
		"a field with an initializer": {class: `declare function made<Value>(): Value;
class Token<Value> { readonly type: Value = made(); }
`},
		"an interface's member, merged into the class": {class: `interface Token<Value> { readonly type?: Value }
class Token<Value> { declare readonly key?: Value; }
`},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectFieldJudged(test, row.class, row.more, true)
		})
	}
}

// TestAnUncreatedFieldSeenAsWritableIsJudged: a view that can write the field creates it, so invariant-mutable reports
// the view whatever nominal-class is at, though the class itself never creates one.
func TestAnUncreatedFieldSeenAsWritableIsJudged(test *testing.T) {
	test.Parallel()
	source := uncreatedFieldTypes + `class Token<Value> { declare readonly type?: Value; }
declare const given: Token<Narrow>;
export const seen: { type?: Wide } = given;
`
	files := map[string]string{"Case.ts": source}
	expectNoTypeErrors(test, files)
	for name, setting := range classSettings {
		result := runInvariantMutableBeside(test, files, setting.classes, setting.own)
		expectOneFinding(test, name, source, result, "mutableWidening", "given", "given.type")
	}
}
