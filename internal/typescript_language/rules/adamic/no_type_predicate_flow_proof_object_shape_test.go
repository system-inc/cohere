package adamic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// runAdamicShape is runAdamic with exactOptionalPropertyTypes as exactOptional says. Adamic's configuration turns it
// on; the trees the rule runs on, www, api and ahra, leave it off.
func runAdamicShape[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	source string,
	exactOptional bool,
) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithSetup(test, subject, map[string]string{"Case.ts": source}, "Case.ts",
		func(directory string) {
			writeAdamicSupport(test)(directory)
			configuration := adamicConfiguration
			if !exactOptional {
				configuration = strings.Replace(configuration, `"exactOptionalPropertyTypes": true`,
					`"exactOptionalPropertyTypes": false`, 1)
			}
			if exactOptional != strings.Contains(configuration, `"exactOptionalPropertyTypes": true`) {
				test.Fatal("adamicConfiguration no longer names exactOptionalPropertyTypes as this setup expects")
			}
			path := filepath.Join(directory, "tsconfig.json")
			if writeError := os.WriteFile(path, []byte(configuration), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		})
}

// objectShapeFilterGroup is www's table filter group in phi_api's respelling of Structure's
// TableColumnFilterTypes.ts:87: the value tested directly, lib's typeof and Array.isArray, the operator by its
// literals, each condition by a predicate of this file the gate proves, and the nested groups by recursion.
const objectShapeFilterGroup = `export interface ConditionInputInterface {
    id?: string;
    column: string;
    operator: 'Equals' | 'Contains';
    value?: string;
    caseSensitive?: boolean;
}
export interface GroupInputInterface {
    id?: string;
    operator: 'And' | 'Or';
    conditions: readonly ConditionInputInterface[];
    filters?: readonly GroupInputInterface[];
}
export function isConditionInput(value: unknown): value is ConditionInputInterface {
    return (
        typeof value === 'object' &&
        value !== null &&
        (!('id' in value) || value.id === undefined || typeof value.id === 'string') &&
        'column' in value &&
        typeof value.column === 'string' &&
        'operator' in value &&
        (value.operator === 'Equals' || value.operator === 'Contains') &&
        (!('value' in value) || value.value === undefined || typeof value.value === 'string') &&
        (!('caseSensitive' in value) || value.caseSensitive === undefined || typeof value.caseSensitive === 'boolean')
    );
}
export function isGroupInput(value: unknown): value is GroupInputInterface {
    return (
        typeof value === 'object' &&
        value !== null &&
        (!('id' in value) || value.id === undefined || typeof value.id === 'string') &&
        'operator' in value &&
        (value.operator === 'And' || value.operator === 'Or') &&
        'conditions' in value &&
        Array.isArray(value.conditions) &&
        value.conditions.every(isConditionInput) &&
        (!('filters' in value) ||
            value.filters === undefined ||
            (Array.isArray(value.filters) && value.filters.every(isGroupInput)))
    );
}
`

// objectShapeNamed is a claim with one required member and one optional member, and a predicate for it whose body is
// expression.
func objectShapeNamed(expression string) string {
	return "export interface NamedInterface {\n    name: string;\n    nickname?: string;\n}\n" +
		"export function isNamed(value: unknown): value is NamedInterface {\n" +
		"    return " + expression + ";\n}\n"
}

// objectShapeNamedTests is objectShapeNamed's body with the object test before tests.
func objectShapeNamedTests(tests string) string {
	return objectShapeNamed("typeof value === 'object' && value !== null && " + tests)
}

// objectShapeTree is a tree whose children, an optional readonly array of trees, its predicate checks by recursion.
const objectShapeTree = "export interface TreeInterface {\n    label: string;\n" +
	"    children?: readonly TreeInterface[];\n}\n"

// objectShapeNicknameAnyway is the optional nickname tested absent, undefined or a string.
const objectShapeNicknameAnyway = "(!('nickname' in value) || value.nickname === undefined || " +
	"typeof value.nickname === 'string')"

// TestNoTypePredicateProvesAnObjectShapeFieldByField: Adamic.md#narrowing.object-shape. The unchanged parameter tested
// an object, then every member of the claim tested by reading it directly, proves the claim; and each near miss of a
// condition reports. Each program compiles clean under the exactOptionalPropertyTypes it runs with.
func TestNoTypePredicateProvesAnObjectShapeFieldByField(test *testing.T) {
	test.Parallel()
	type row struct {
		source        string
		exactOptional bool

		// reports is how many predicates a refused row reports, one when zero.
		reports int
	}
	proven := map[string]row{
		"www's table filter group in phi_api's respelling": {source: objectShapeFilterGroup},
		"a required member by typeof and an optional one absent, undefined or a string": {
			source: objectShapeNamedTests("'name' in value && typeof value.name === 'string' && " +
				objectShapeNicknameAnyway),
		},
		"the object test the other way round": {
			source: objectShapeNamed("null !== value && 'object' === typeof value && 'name' in value && " +
				"typeof value.name === 'string' && " + objectShapeNicknameAnyway),
		},
		"an optional member under exactOptionalPropertyTypes, absent or a string": {
			source: objectShapeNamedTests("'name' in value && typeof value.name === 'string' && " +
				"(!('nickname' in value) || typeof value.nickname === 'string')"),
			exactOptional: true,
		},
		"a member that is a string or null": {
			source: "export interface LinkInterface {\n    parent: string | null;\n}\n" +
				"export function isLink(value: unknown): value is LinkInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'parent' in value &&\n" +
				"        (value.parent === null || typeof value.parent === 'string');\n}\n",
		},
		"a member by a proven predicate of this file": {
			source: "export interface LabelInterface {\n    text: string;\n}\n" +
				"export interface CardInterface {\n    label: LabelInterface;\n}\n" +
				"export function isLabel(value: unknown): value is LabelInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'text' in value &&\n" +
				"        typeof value.text === 'string';\n}\n" +
				"export function isCard(value: unknown): value is CardInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'label' in value && isLabel(value.label);\n}\n",
		},
		"a member any array, by Array.isArray alone": {
			source: "export interface BagInterface {\n    items: readonly unknown[];\n}\n" +
				"export function isBag(value: unknown): value is BagInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'items' in value &&\n" +
				"        Array.isArray(value.items);\n}\n",
		},
		"recursion through an optional readonly member": {
			source: objectShapeTree +
				"export function isTree(value: unknown): value is TreeInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'label' in value &&\n" +
				"        typeof value.label === 'string' &&\n" +
				"        (!('children' in value) || value.children === undefined ||\n" +
				"            (Array.isArray(value.children) && value.children.every(isTree)));\n}\n",
		},
	}
	for name, fixture := range proven {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			sourceErrors := runAdamicShape(test, predicateCompileProbe, fixture.source, fixture.exactOptional)
			if ids := sourceErrors.MessageIds(); len(ids) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", ids)
			}
			rule_testing.ExpectClean(test, runAdamicShape(test, NoTypePredicate, fixture.source, fixture.exactOptional))
		})
	}

	refused := map[string]row{
		// Every member tested, and nothing else.
		"an untested member": {
			source: objectShapeNamedTests("'name' in value && typeof value.name === 'string'"),
		},
		"a member tested twice": {
			source: objectShapeNamedTests("'name' in value && typeof value.name === 'string' && " +
				"typeof value.name === 'string' && " + objectShapeNicknameAnyway),
		},
		"a test of a member the claim doesn't name": {
			source: objectShapeNamedTests("'name' in value && typeof value.name === 'string' && " +
				objectShapeNicknameAnyway + " && 'age' in value && typeof value.age === 'number'"),
		},
		"a literal union tested one literal short": {
			source: "export interface GroupInterface {\n    operator: 'And' | 'Or';\n}\n" +
				"export function isGroup(value: unknown): value is GroupInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'operator' in value &&\n" +
				"        value.operator === 'And';\n}\n",
		},
		// A member tested through an alias, the copy a helper returns, is no test of the parameter.
		"a member tested through an alias": {
			source: "function copyOf(value: object): Record<string, unknown> {\n    return { ...value };\n}\n" +
				"export interface NamedInterface {\n    name: string;\n}\n" +
				"export function isNamed(value: unknown): value is NamedInterface {\n" +
				"    if (typeof value !== 'object' || value === null) {\n        return false;\n    }\n" +
				"    const record = copyOf(value);\n" +
				"    return typeof value === 'object' && value !== null && typeof record.name === 'string';\n}\n",
		},
		// The parameter is tested an object first.
		"no null test before the members": {
			source: objectShapeNamed("typeof value === 'object' && !!value && 'name' in value && " +
				"typeof value.name === 'string' && " + objectShapeNicknameAnyway),
		},
		// A required member's test implies presence, or `in` says so; an optional one accepts it absent.
		"a required member whose test accepts it absent": {
			source: objectShapeNamedTests("(!('name' in value) || typeof value.name === 'string') && " +
				objectShapeNicknameAnyway),
		},
		// The parameter's own type names the member, so it reads without `in`, and nothing says it is present.
		"a required member that may be undefined, with no in saying it is present": {
			source: "export interface MaybeInterface {\n    note: string | undefined;\n}\n" +
				"export function isMaybe(value: { note?: unknown } | null): value is MaybeInterface {\n" +
				"    return typeof value === 'object' && value !== null &&\n" +
				"        (value.note === undefined || typeof value.note === 'string');\n}\n",
		},
		// Presence is said of the parameter itself: an `in` on another object, or on a binding holding the parameter,
		// says nothing of whether the parameter has the member.
		"a required member said present on another object": {
			source: "export interface IdInterface {\n    id: string | undefined;\n}\n" +
				"declare const other: object;\n" +
				"export function hasId(value: { id?: unknown }): value is IdInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'id' in other &&\n" +
				"        (value.id === undefined || typeof value.id === 'string');\n}\n",
		},
		"a required member said present through an alias of the parameter": {
			source: "export interface IdInterface {\n    id: string | undefined;\n}\n" +
				"export function hasId(value: { id?: unknown }): value is IdInterface {\n" +
				"    const alias = value;\n" +
				"    return typeof value === 'object' && value !== null && 'id' in alias &&\n" +
				"        (value.id === undefined || typeof value.id === 'string');\n}\n",
		},
		"an optional member said present by in": {
			source: objectShapeNamedTests("'name' in value && typeof value.name === 'string' && " +
				"'nickname' in value && (value.nickname === undefined || typeof value.nickname === 'string')"),
		},
		// The parameter's own type names the members, so the optional one reads without `in`.
		"an optional member whose test refuses it absent": {
			source: "export interface NamedInterface {\n    name: string;\n    nickname?: string;\n}\n" +
				"export function isNamed(\n    value: { name?: unknown; nickname?: unknown } | null,\n" +
				"): value is NamedInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'name' in value &&\n" +
				"        typeof value.name === 'string' && typeof value.nickname === 'string';\n}\n",
			// Under the option the declared type has no undefined, so only the absence requirement refuses it.
			exactOptional: true,
		},
		"an optional member taking undefined under exactOptionalPropertyTypes": {
			source: objectShapeNamedTests("'name' in value && typeof value.name === 'string' && " +
				objectShapeNicknameAnyway),
			exactOptional: true,
		},
		// The claim has no index, call or construct signature, no method and no function-typed member.
		"a claim with an index signature": {
			source: "export interface TableInterface {\n    name: string;\n    [column: string]: string;\n}\n" +
				"export function isTable(value: unknown): value is TableInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'name' in value &&\n" +
				"        typeof value.name === 'string';\n}\n",
		},
		"a claim with a method member": {
			source: "export interface ButtonInterface {\n    label: string;\n    press(): void;\n}\n" +
				"export function isButton(value: unknown): value is ButtonInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'label' in value &&\n" +
				"        typeof value.label === 'string' && 'press' in value && typeof value.press === 'function';\n}\n",
		},
		"a claim with a function-typed member": {
			source: "export interface HookInterface {\n    run: () => void;\n}\n" +
				"export function isHook(value: unknown): value is HookInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'run' in value &&\n" +
				"        typeof value.run === 'function';\n}\n",
		},
		// Step 4: every element by a predicate the gate proves, into a readonly member.
		"an opaque check per element": {
			source: "declare const ConditionSchema: { check(value: unknown): value is { column: string } };\n" +
				"export interface GroupInterface {\n    conditions: readonly { column: string }[];\n}\n" +
				"export function isGroup(value: unknown): value is GroupInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'conditions' in value &&\n" +
				"        Array.isArray(value.conditions) && value.conditions.every(ConditionSchema.check);\n}\n",
		},
		"elements by a predicate of this file the gate doesn't prove": {
			source: "export interface ConditionInterface {\n    column: string;\n}\n" +
				"export interface GroupInterface {\n    conditions: readonly ConditionInterface[];\n}\n" +
				"export function isCondition(value: unknown): value is ConditionInterface {\n" +
				"    return typeof value === 'object' && value !== null;\n}\n" +
				"export function isGroup(value: unknown): value is GroupInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'conditions' in value &&\n" +
				"        Array.isArray(value.conditions) && value.conditions.every(isCondition);\n}\n",
			// isCondition is reported for its own body, and isGroup for handing it to `every`.
			reports: 2,
		},
		"elements proven into a writable array member": {
			source: "export interface LabelInterface {\n    text: string;\n}\n" +
				"export interface ListInterface {\n    labels: LabelInterface[];\n}\n" +
				"export function isLabel(value: unknown): value is LabelInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'text' in value &&\n" +
				"        typeof value.text === 'string';\n}\n" +
				"export function isList(value: unknown): value is ListInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'labels' in value &&\n" +
				"        Array.isArray(value.labels) && value.labels.every(isLabel);\n}\n",
		},
		// Step 5: recursion by the predicate itself, never written, through an optional member.
		// A function declaration's name can't be written in a program that compiles, so the written name is a `let`'s.
		"a written predicate name in the recursion": {
			source: objectShapeTree +
				"export let isTree = (value: unknown): value is TreeInterface =>\n" +
				"    typeof value === 'object' && value !== null && 'label' in value &&\n" +
				"    typeof value.label === 'string' &&\n" +
				"    (!('children' in value) || value.children === undefined ||\n" +
				"        (Array.isArray(value.children) && value.children.every(isTree)));\n" +
				"export function replace(other: typeof isTree): void {\n    isTree = other;\n}\n",
		},
		"recursion through a required member": {
			source: "export interface ChainInterface {\n    links: readonly ChainInterface[];\n}\n" +
				"export function isChain(value: unknown): value is ChainInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'links' in value &&\n" +
				"        Array.isArray(value.links) && value.links.every(isChain);\n}\n",
		},
		"recursion through a required member, inside its test's disjunction": {
			source: "export interface ChainInterface {\n    links: readonly ChainInterface[] | null;\n}\n" +
				"export function isChain(value: unknown): value is ChainInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'links' in value &&\n" +
				"        (value.links === null || (Array.isArray(value.links) && value.links.every(isChain)));\n}\n",
		},
		// I is one object type.
		// The members share only `name`, and a test of it alone proves neither member's other field.
		"a union claim": {
			source: "export interface CatInterface {\n    name: string;\n    meows: number;\n}\n" +
				"export interface DogInterface {\n    name: string;\n    barks: number;\n}\n" +
				"export function isPet(value: unknown): value is CatInterface | DogInterface {\n" +
				"    return typeof value === 'object' && value !== null && 'name' in value &&\n" +
				"        typeof value.name === 'string';\n}\n",
		},
		"a class's instance claimed": {
			source: "export class Point {\n    x = 0;\n}\n" +
				"export function isPoint(value: unknown): value is Point {\n" +
				"    return typeof value === 'object' && value !== null && 'x' in value && typeof value.x === 'number';\n}\n",
		},
	}
	for name, fixture := range refused {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			sourceErrors := runAdamicShape(test, predicateCompileProbe, fixture.source, fixture.exactOptional)
			if ids := sourceErrors.MessageIds(); len(ids) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", ids)
			}
			result := runAdamicShape(test, NoTypePredicate, fixture.source, fixture.exactOptional)
			want := max(fixture.reports, 1)
			if len(result.Diagnostics) != want {
				test.Fatalf("want %d predicates reported, got %d", want, len(result.Diagnostics))
			}
			for _, diagnostic := range result.Diagnostics {
				if diagnostic.Message.Id != "unprovenPredicate" {
					test.Errorf("want unprovenPredicate, got %s: %s", diagnostic.Message.Id,
						diagnostic.Message.Description)
				}
			}
		})
	}
}
