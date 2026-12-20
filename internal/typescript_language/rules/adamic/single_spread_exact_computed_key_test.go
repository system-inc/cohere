package adamic

import "testing"

// settingSchema is a schema builder whose object factory marks its shape ExactType, a type parameter each call binds
// and the result names, and the declared names of the short keys a stored setting keeps, one `as const` field each.
const settingSchema = `class Schema {
	static object<Shape extends object>(shape: ExactType<Shape>): Shape {
		return { ...base, ...shape };
	}
	static number(): number {
		return 0;
	}
}
const SettingKey = { maximum: 'max', minimum: 'min' } as const;
`

// TestExactParameterReadsAComputedKeyNamingOneKey: Adamic's ruling on #08f9hp2. A computed key the checker types as
// exactly one string or number literal counts as the key it names, in a fresh literal and in an exact const holding
// one, and a key of any wider type or a `unique symbol` is still reported.
func TestExactParameterReadsAComputedKeyNamingOneKey(test *testing.T) {
	test.Parallel()
	runExactRows(test, map[string]exactRow{
		"a fresh literal keyed by a setting name": {source: settingSchema +
			`Schema.object({ [SettingKey.maximum]: Schema.number() });`},
		"an exact const keyed by a setting name": {source: settingSchema +
			`const shape = { [SettingKey.maximum]: Schema.number() };
Schema.object(shape);`},
		"two setting names beside a written key": {source: settingSchema +
			`Schema.object({ [SettingKey.minimum]: Schema.number(), [SettingKey.maximum]: Schema.number(), step: 1 });`},
		"an as const field into a slot naming it": {source: `const Key = { first: 'a' } as const;
strict({ [Key.first]: 1 });`},
		"a literal-typed const": {source: `const key = 'a';
const Shape = { [key]: 1 };
strict(Shape);`},
		"a negative zero":      {source: `merged({ [-0]: 1 });`},
		"an exponent":          {source: `merged({ [1e21]: 1 });`},
		"a hexadecimal number": {source: `merged({ [0x10]: 1 });`},
		"a computed proto key": {source: `merged({ ['__proto__']: 1 });`},

		// A quoted `'__proto__'` sets the prototype as the bare name does, so the literal's type names a key it lacks.
		"a quoted proto key": {`merged({ '__proto__': null, a: 1 });`, []string{"inexactArgument"},
			[]string{"{ '__proto__': null, a: 1 }"}},
		"an exact const holding a quoted proto key": {`const Shape = { '__proto__': null, a: 1 };
merged(Shape);`, []string{"inexactArgument"}, []string{"Shape"}},
		"a bare proto key": {`merged({ __proto__: null, a: 1 });`, []string{"inexactArgument"},
			[]string{"{ __proto__: null, a: 1 }"}},

		"a key typed string": {`declare const key: string;
merged({ [key]: 1 });`, []string{"inexactArgument"}, []string{"{ [key]: 1 }"}},
		"a union of literals": {`declare const key: 'a' | 'b';
merged({ [key]: 1 });`, []string{"inexactArgument"}, []string{"{ [key]: 1 }"}},
		"an exact const keyed by a union": {`declare const key: 'a' | 'b';
const Shape = { [key]: 1 };
merged(Shape);`, []string{"inexactArgument"}, []string{"Shape"}},
		"a template literal type": {"declare const key: `k${string}`;\nmerged({ [key]: 1 });",
			[]string{"inexactArgument"}, []string{"{ [key]: 1 }"}},
		"a widened let": {`let key = 'a';
merged({ [key]: 1 });`, []string{"inexactArgument"}, []string{"{ [key]: 1 }"}},
		"a unique symbol": {`const key: unique symbol = Symbol();
merged({ [key]: 1 });`, []string{"inexactArgument"}, []string{"{ [key]: 1 }"}},
	})
}

// numbered is a type whose three marked properties are named by number literals, as the language keys them: `0`,
// `16` and `1e+21`.
const numbered = `interface Numbered {
	readonly 0: ExactType<NameShape>;
	readonly 16: ExactType<NameShape>;
	readonly 1e21: ExactType<NameShape>;
}
const Shape = { name: isString };
declare const wide: NameShape;
`

// TestExactPropertyReadsAComputedKeyNamingOneKey: a literal's write of a marked property under a computed key that
// names it alone is judged as the field written out, so an exact value passes and any other is reported. A number
// key is the checker's own name for it, so each of `-0`, `1e21` and `0x10` writes the property the language makes.
func TestExactPropertyReadsAComputedKeyNamingOneKey(test *testing.T) {
	test.Parallel()
	runPropertyRows(test, map[string]exactRow{
		"an as const field": {source: `const FactKey = { shape: 'shape' } as const;
const made: Facts = { [FactKey.shape]: { name: isString }, exact: false };`},
		"a negative zero": {source: numbered + `const made: Numbered = { [-0]: Shape, 16: Shape, 1e21: Shape };`},
		"an exponent":     {source: numbered + `const made: Numbered = { 0: Shape, 16: Shape, [1e21]: Shape };`},
		"a hexadecimal number": {source: numbered +
			`const made: Numbered = { 0: Shape, [0x10]: Shape, 1e21: Shape };`},

		"an as const field holding a wide shape": {`declare const wide: NameShape;
const FactKey = { shape: 'shape' } as const;
const made: Facts = { [FactKey.shape]: wide, exact: false };`, []string{"inexactProperty"},
			[]string{"{ [FactKey.shape]: wide, exact: false }"}},
		"a negative zero holding a wide shape": {numbered +
			`const made: Numbered = { [-0]: wide, 16: Shape, 1e21: Shape };`, []string{"inexactProperty"},
			[]string{"{ [-0]: wide, 16: Shape, 1e21: Shape }"}},
		"an exponent holding a wide shape": {numbered +
			`const made: Numbered = { 0: Shape, 16: Shape, [1e21]: wide };`, []string{"inexactProperty"},
			[]string{"{ 0: Shape, 16: Shape, [1e21]: wide }"}},
		"a hexadecimal number holding a wide shape": {numbered +
			`const made: Numbered = { 0: Shape, [0x10]: wide, 1e21: Shape };`, []string{"inexactProperty"},
			[]string{"{ 0: Shape, [0x10]: wide, 1e21: Shape }"}},
		"a unique symbol naming a marked property": {`const key: unique symbol = Symbol();
interface Keyed {
	readonly [key]: ExactType<NameShape>;
}
const made: Keyed = { [key]: { name: isString } };`, []string{"inexactProperty"},
			[]string{"{ [key]: { name: isString } }"}},
	})
}
