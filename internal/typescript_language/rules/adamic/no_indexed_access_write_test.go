package adamic

import (
	"os"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

func TestIndexedAccessWrite(test *testing.T) {
	test.Parallel()
	refused, readError := os.ReadFile("testdata/indexed-access/refused.ts")
	if readError != nil {
		test.Fatal(readError)
	}
	accepted, readError := os.ReadFile("testdata/indexed-access/accepted.ts")
	if readError != nil {
		test.Fatal(readError)
	}
	for name, source := range map[string]string{
		"runtime probe": string(refused),
		"original": `function test<T extends { readonly value: number }>(): T | undefined {
 const value: T['value'] = 2;
 console.log(String(value));
 return undefined;
}
test<{ readonly value: 1 }>();`,
		"assignment": `function make<T extends { readonly value: number }>(source: T): T['value'] {
 let value: T['value'] = source.value;
 value = 2;
 return value;
}`,
		"return":      `function make<T extends { readonly value: number }>(): T['value'] { return 2; }`,
		"nested":      `function make<T extends { readonly inner: { readonly value: number } }>(): T['inner']['value'] { const value: T['inner']['value'] = 2; return value; }`,
		"nested slot": `function make<T extends { readonly value: number }>(): { readonly value: T['value'] } { return { value: 2 }; }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			result := runAdamic(test, NoIndexedAccessWrite, source)
			rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
			expectSpans(test, source, result, "2")
			if len(result.Diagnostics) == 1 {
				message := result.Diagnostics[0].Message.Description
				for _, text := range []string{"T[", "2", "number"} {
					if !strings.Contains(message, text) {
						test.Errorf("message %q lacks %q", message, text)
					}
				}
			}
		})
	}
	for name, source := range map[string]string{
		"read from T":        string(accepted),
		"nested slot from T": `function make<T extends { readonly value: number }>(source: T): { readonly value: T['value'] } { return source; }`,
		"generic key":        `function make<T extends { readonly value: number }, K extends 'value'>(source: T, key: K): T[K] { const value: T[K] = source[key]; return value; }`,
		"nested read":        `function make<T extends { readonly inner: { readonly value: number } }>(source: T): T['inner']['value'] { const value: T['inner']['value'] = source.inner.value; return value; }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			rule_testing.ExpectClean(test, runAdamic(test, NoIndexedAccessWrite, source))
			// Plant a concrete source into the same slot: each clean fixture must expose a refusal.
			plant := strings.NewReplacer(
				"source.value",
				"2",
				"source[key]",
				"2",
				"source.inner.value",
				"2",
				"return source;",
				"return { value: 2 };",
			).Replace(source)
			result := runAdamic(test, NoIndexedAccessWrite, plant)
			rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
			expectSpans(test, plant, result, "2")
		})
	}
}

// Both spread copies and contextual methods can move a concrete value into an
// indexed generic slot. Each refused file is also a tsc-accepted Node failure.
// TestIndexedAccessWriteJudgesAnAsyncReturnAgainstTheAwaitedType: a return in an async function is judged as the sync
// form is, the returned value's awaited type against the awaited type of the annotation (#12qds7t), since the
// promise hands the caller what the sync return would. A value typed as the indexed access stays silent.
func TestIndexedAccessWriteJudgesAnAsyncReturnAgainstTheAwaitedType(test *testing.T) {
	test.Parallel()
	const constraint = "T extends { readonly value: number }"
	for name, fixture := range map[string]struct {
		source string
		span   string
	}{
		"the sync form":     {`function make<` + constraint + `>(): T['value'] { return 2; }`, "2"},
		"an async function": {`async function make<` + constraint + `>(): Promise<T['value']> { return 2; }`, "2"},
		"an async arrow":    {`const make = async <` + constraint + `>(): Promise<T['value']> => 2;`, "2"},
		"a promise of a number": {
			`declare const pending: Promise<number>;
async function make<` + constraint + `>(): Promise<T['value']> { return pending; }`,
			"pending",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoIndexedAccessWrite, fixture.source)
			rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
	for name, source := range map[string]string{
		"the indexed access itself": `async function make<` + constraint + `>(source: T): Promise<T['value']> { return source.value; }`,
		"no annotated return":       `async function make<` + constraint + `>() { return 2; }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoIndexedAccessWrite, source))
		})
	}
}

func TestIndexedAccessWriteEdges(test *testing.T) {
	test.Parallel()
	for name, span := range map[string]string{
		"spread": "source", "spread-override": "2", "method-return": "get", "method-argument": "put",
		"method-reused": "result", "method-mixed-return": "get",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			bytes, readError := os.ReadFile("testdata/indexed-access/" + name + ".ts")
			if readError != nil {
				test.Fatal(readError)
			}
			source := string(bytes)
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			result := runAdamic(test, NoIndexedAccessWrite, source)
			rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
			expectSpans(test, source, result, span)
		})
	}
}

func TestIndexedAccessWriteEdgesStayClean(test *testing.T) {
	test.Parallel()
	read := func(name string) string {
		bytes, readError := os.ReadFile("testdata/indexed-access/" + name + ".ts")
		if readError != nil {
			test.Fatal(readError)
		}
		return string(bytes)
	}
	for name, fixture := range map[string]struct{ source, old, plant, span string }{
		"plain block method":  {read("accepted-method"), "source.value", "2", "get"},
		"expression arrow":    {read("accepted-arrow"), "source.value", "2", "() => 2"},
		"function expression": {read("accepted-function"), "source.value", "2", "function () { return 2; }"},
		"spread from T": {
			`function make<T extends { readonly value: number }>(source: T): { readonly value: T['value'] } { return { ...source }; }`,
			"source: T", "source: { readonly value: number }", "source",
		},
		"overridden spread": {
			`function make<T extends { readonly value: number }>(source: T, other: { readonly value: number }): { readonly value: T['value'] } { return { ...other, value: source.value }; }`,
			"source.value", "2", "2",
		},
		"contextual method read": {
			`function make<T extends { readonly value: number }>(source: T): { get(): T['value'] } { return { get() { const ignored = () => 2; return source.value; } }; }`,
			"source.value", "2", "get",
		},
		"method accepts constraint": {
			`function make<T extends { readonly value: number }>(source: T): { put(value: number): T['value'] } { return { put(value: number): T['value'] { return source.value; } }; }`,
			"put(value: number): T['value'] { return source.value; }",
			"put(value: T['value']): T['value'] { return value; }",
			"put",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if count := typeErrorCount(test, fixture.source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			rule_testing.ExpectClean(test, runAdamic(test, NoIndexedAccessWrite, fixture.source))
			plant := strings.Replace(fixture.source, fixture.old, fixture.plant, 1)
			if count := typeErrorCount(test, plant); count != 0 {
				test.Fatalf("plant tsgo diagnostics: %d, want 0", count)
			}
			result := runAdamic(test, NoIndexedAccessWrite, plant)
			rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
			expectSpans(test, plant, result, fixture.span)
		})
	}
}

// TestIndexedAccessWriteCorrelatedKey: #p3c4n1g, Adamic.md#shapes.correlated-key-write. A value read at one key and
// written back at that same key is `T[k]` both times, though the checker types the union `keyof T` as every property
// at once. Each row is accepted by tsc; the reported ones break one of the four conditions.
func TestIndexedAccessWriteCorrelatedKey(test *testing.T) {
	test.Parallel()
	const definedOver = `function definedOver<T extends object>(base: T, override: Partial<T>, keys: readonly (keyof T)[]): T {
 const result = { ...base };
 for(const key of keys) {
  const value = override[key];
  if(value !== undefined) {
   result[key] = value;
  }
 }
 return result;
}`
	const read = "const value = override[key];"
	// secondKey reads the value through another binding of the same key, which breaks only the correlation.
	secondKey := [2]string{read, "const other = key;\n  const value = override[other];"}
	for name, fixture := range map[string]struct {
		edits    [][2]string
		reported bool
	}{
		"the definedOver loop":   {},
		"an index-signature T":   {edits: [][2]string{{"T extends object", "T extends { [name: string]: number }"}}},
		"a null test":            {edits: [][2]string{{"value !== undefined", "value != null"}}},
		"a second key binding":   {edits: [][2]string{secondKey}, reported: true},
		"a value a let may hold": {edits: [][2]string{{read, "let value = override[key];"}}, reported: true},
		"a key a let may reassign": {
			edits: [][2]string{{
				"for(const key of keys) {\n  " + read,
				"for(let key of keys) {\n  " + read + "\n  key = keys[0] ?? key;",
			}},
			reported: true,
		},
		"a source typed U, not T or Partial<T>": {
			edits: [][2]string{{
				"<T extends object>(base: T, override: Partial<T>,",
				"<T extends object, U extends T>(base: T, override: U,",
			}},
			reported: true,
		},
		// Mapped over T's keys like Partial<T>, but each key may hold any of T's values, so k's value may be another
		// key's.
		"a source mapping each key to every value": {
			edits:    [][2]string{{"override: Partial<T>,", "override: { [P in keyof T]?: T[keyof T] },"}},
			reported: true,
		},
		// The one renamed source tsc lets this loop read and write: renamed to itself, indexed by its own keys. Sound,
		// and refused whole, since a renaming that moves a value to another key's name is refused only by tsc (2322).
		"a source renaming its keys": {
			edits: [][2]string{
				{"override: Partial<T>,", "override: { [P in keyof T as P]?: T[P] },"},
				{"keys: readonly (keyof T)[]", "keys: readonly (keyof typeof override)[]"},
			},
			reported: true,
		},
		"T with a readonly index signature": {
			edits:    [][2]string{{"T extends object", "T extends { readonly [name: string]: number }"}},
			reported: true,
		},
		"a key that is a parameter, not a loop or block const": {
			edits: [][2]string{
				{"keys: readonly (keyof T)[]): T {", "key: keyof T): T {"},
				{"for(const key of keys) {", "{"},
			},
			reported: true,
		},
		"T with a readonly member": {
			edits:    [][2]string{{"T extends object", "T extends { readonly id: string }"}},
			reported: true,
		},
		// tsc lets only a test that takes away undefined or null write a Partial<T> read back, so this one reads T.
		"a test other than undefined or null": {
			edits: [][2]string{
				{"override: Partial<T>,", "override: T,"},
				{"value !== undefined", "typeof value === 'string'"},
			},
			reported: true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			edit := func(original string, edits [][2]string) string {
				edited := original
				for _, pair := range edits {
					next := strings.Replace(edited, pair[0], pair[1], 1)
					if next == edited {
						test.Fatalf("the fixture does not hold %q", pair[0])
					}
					edited = next
				}
				return edited
			}
			source := edit(definedOver, fixture.edits)
			if count := typeErrorCount(test, source); count != 0 {
				test.Fatalf("tsgo diagnostics: %d, want 0", count)
			}
			result := runAdamic(test, NoIndexedAccessWrite, source)
			if fixture.reported {
				rule_testing.ExpectFindings(test, result, "indexedAccessWrite")
				expectSpans(test, source, result, "value")
				return
			}
			rule_testing.ExpectClean(test, result)
			// The control: the same write through a second key binding reports, so the silence is the correlation's.
			control := edit(source, [][2]string{secondKey})
			if count := typeErrorCount(test, control); count != 0 {
				test.Fatalf("control tsgo diagnostics: %d, want 0", count)
			}
			controlResult := runAdamic(test, NoIndexedAccessWrite, control)
			rule_testing.ExpectFindings(test, controlResult, "indexedAccessWrite")
			expectSpans(test, control, controlResult, "value")
		})
	}
}
