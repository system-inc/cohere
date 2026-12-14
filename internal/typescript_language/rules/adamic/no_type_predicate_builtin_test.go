package adamic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// runAdamicWithDom is runAdamic under Adamic's options with the DOM library beside es2024's, where lib declares
// `File`, `Blob` and `Image`.
func runAdamicWithDom[Options any](test *testing.T, subject rule.Rule[Options], source string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithSetup(test, subject, map[string]string{"Case.ts": source}, "Case.ts",
		func(directory string) {
			writeAdamicSupport(test)(directory)
			configuration := strings.Replace(adamicConfiguration, `"lib": ["es2024"]`, `"lib": ["es2024", "dom"]`, 1)
			if configuration == adamicConfiguration {
				test.Fatal("adamicConfiguration no longer names its lib as this setup expects")
			}
			path := filepath.Join(directory, "tsconfig.json")
			if writeError := os.WriteFile(path, []byte(configuration), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		})
}

// TestNoTypePredicateTrustsInstanceofOnlyADefaultLibraryBuiltin holds Adamic.md#narrowing.builtin-instanceof both
// ways. `instanceof` a default library's non-generic built-in, Date, File or Blob, proves a written predicate, an
// arrow's and a function's, and an inferred one, as a class does. A `declare var` of the program's, with the
// interface beside it, a construct signature returning another type, an `any` prototype, a generic target such as
// Array or Uint8Array, lib's `Image`, whose construct signature returns HTMLImageElement with no `Image` interface
// beside it, and lib's Date once the program merges a construct signature into DateConstructor that returns another
// type or is generic, each stay reported.
func TestNoTypePredicateTrustsInstanceofOnlyADefaultLibraryBuiltin(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		dom    bool
		want   []string
	}{
		"Date, in an arrow's written predicate": {
			source: "export const isDate = (value: unknown): value is Date => value instanceof Date;",
		},
		"Date, in a function's written predicate over a union": {
			source: "export function isDate(value: Date | string): value is Date { return value instanceof Date; }",
		},
		"Date, in an inferred predicate": {
			source: "const values: readonly unknown[] = [new Date(0), 'not a date'];\n" +
				"export const dates = values.filter((value) => value instanceof Date);",
		},
		"Error and ArrayBuffer, joined by ||": {
			source: "export function isThrownOrBytes(value: unknown): value is Error | ArrayBuffer {\n" +
				"    return value instanceof Error || value instanceof ArrayBuffer;\n" +
				"}",
		},
		"File, in an arrow's written predicate": {
			source: "export const isFile = (value: unknown): value is File => value instanceof File;",
			dom:    true,
		},
		"Blob, in a function's written predicate": {
			source: "export function isBlob(value: unknown): value is Blob { return value instanceof Blob; }",
			dom:    true,
		},
		"a program's declare var with its interface": {
			source: "interface Thing { readonly name: string; }\n" +
				"declare var Thing: { new (): Thing; prototype: Thing };\n" +
				"export const isThing = (value: unknown): value is Thing => value instanceof Thing;",
			want: []string{"unprovenPredicate"},
		},
		"a program's declare var whose construct signature returns another type": {
			source: "interface Thing { readonly name: string; }\n" +
				"interface Other { readonly name: string; }\n" +
				"declare var Thing: { new (): Other; prototype: Thing };\n" +
				"export const isThing = (value: unknown): value is Thing => value instanceof Thing;",
			want: []string{"unprovenPredicate"},
		},
		"a program's declare var whose prototype is any": {
			source: "interface Thing { readonly name: string; }\n" +
				"declare var Thing: { new (): Thing; prototype: any };\n" +
				"export const isThing = (value: unknown): value is Thing => value instanceof Thing;",
			want: []string{"unprovenPredicate"},
		},
		"Date, once the program merges in a construct signature returning another type": {
			source: "declare global { interface DateConstructor { new (flag: boolean): string; } }\n" +
				"export const isDate = (value: unknown): value is Date => value instanceof Date;",
			want: []string{"unprovenPredicate"},
		},
		"Date, once the program merges in a generic construct signature": {
			source: "declare global { interface DateConstructor { new <Seed>(seed: Seed): Date; } }\n" +
				"export const isDate = (value: unknown): value is Date => value instanceof Date;",
			want: []string{"unprovenPredicate"},
		},
		"Date, once the program merges a member into its interface": {
			source: "declare global { interface Date { readonly zone: string; } }\n" +
				"export const isDate = (value: unknown): value is Date => value instanceof Date;",
			want: []string{"unprovenPredicate"},
		},
		"Array, whose prototype is any[]": {
			source: "export const isList = (value: unknown): value is unknown[] => value instanceof Array;",
			want:   []string{"unprovenPredicate"},
		},
		"Uint8Array, a generic built-in": {
			source: "export const isBytes = (value: unknown): value is Uint8Array => value instanceof Uint8Array;",
			want:   []string{"unprovenPredicate"},
		},
		"Image, whose construct signature returns HTMLImageElement": {
			source: "export const isImage = (value: unknown): value is HTMLImageElement => value instanceof Image;",
			dom:    true,
			want:   []string{"unprovenPredicate"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			run := runAdamic[rule.NoOptions]
			if fixture.dom {
				run = runAdamicWithDom[rule.NoOptions]
			}
			if sourceErrors := run(test, predicateCompileProbe, fixture.source).MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			result := run(test, NoTypePredicate, fixture.source)
			if len(fixture.want) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, fixture.want...)
		})
	}
}
