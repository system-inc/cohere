package adamic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// objectShapeObjectTest is the object test that turns no function away.
const objectShapeObjectTest = "value !== null && (typeof value === 'object' || typeof value === 'function')"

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

// runObjectShapeGuarded runs adamic/no-type-predicate over source as runAdamicShape does, told guards about the rules
// it asks after: the object-shape form's guard, adamic/no-hidden-key-write, and the exact-const pair it shares.
func runObjectShapeGuarded(
	test *testing.T,
	source string,
	exactOptional bool,
	guards rule_testing.Guards,
) rule_testing.Result {
	test.Helper()
	configuration := adamicConfiguration
	if !exactOptional {
		configuration = strings.Replace(configuration, `"exactOptionalPropertyTypes": true`,
			`"exactOptionalPropertyTypes": false`, 1)
	}
	files := map[string]string{"Case.ts": source}
	for name, contents := range adamicSupport {
		files[name] = contents
	}
	files["tsconfig.json"] = configuration
	return rule_testing.RunTypedFilesGuarded(test, NoTypePredicate, files, "Case.ts",
		rule.Given[rule.NoOptions]{}, guards)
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
        value !== null &&
        (typeof value === 'object' || typeof value === 'function') &&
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
        value !== null &&
        (typeof value === 'object' || typeof value === 'function') &&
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

// objectShapeFilterGroupNotArray is the same filter tree as Structure spelled it at d6f4d56e: each object test joined
// by `!Array.isArray`, and the condition's operator by a predicate of this file over its literals.
const objectShapeFilterGroupNotArray = `type OperatorKindType = 'Equal' | 'NotEqual' | 'Like';
export interface ConditionInputInterface {
    id?: string;
    column: string;
    operator: OperatorKindType;
    value?: string;
    caseSensitive?: boolean;
}
export interface GroupInputInterface {
    id?: string;
    operator: 'And' | 'Or';
    conditions: readonly ConditionInputInterface[];
    filters?: readonly GroupInputInterface[];
}
function isOperatorKind(value: unknown): value is OperatorKindType {
    return value === 'Equal' || value === 'NotEqual' || value === 'Like';
}
function isConditionInput(condition: unknown): condition is ConditionInputInterface {
    return (
        condition !== null &&
        (typeof condition === 'object' || typeof condition === 'function') &&
        !Array.isArray(condition) &&
        (!('id' in condition) || condition.id === undefined || typeof condition.id === 'string') &&
        'column' in condition &&
        typeof condition.column === 'string' &&
        'operator' in condition &&
        isOperatorKind(condition.operator) &&
        (!('value' in condition) || condition.value === undefined || typeof condition.value === 'string') &&
        (!('caseSensitive' in condition) ||
            condition.caseSensitive === undefined ||
            typeof condition.caseSensitive === 'boolean')
    );
}
export function isGroupInput(group: unknown): group is GroupInputInterface {
    return (
        group !== null &&
        (typeof group === 'object' || typeof group === 'function') &&
        !Array.isArray(group) &&
        (!('id' in group) || group.id === undefined || typeof group.id === 'string') &&
        'operator' in group &&
        (group.operator === 'And' || group.operator === 'Or') &&
        'conditions' in group &&
        Array.isArray(group.conditions) &&
        group.conditions.every(isConditionInput) &&
        (!('filters' in group) ||
            group.filters === undefined ||
            (Array.isArray(group.filters) && group.filters.every(isGroupInput)))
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
	return objectShapeNamed(objectShapeObjectTest + " && " + tests)
}

// objectShapeSized is a claim an array is a value of and no primitive is, a length and no `charAt`, which a string has,
// and a predicate for it whose object test is followed by beside, then the members' tests.
func objectShapeSized(beside string) string {
	return "export interface SizedInterface {\n    length: number;\n    charAt?: undefined;\n}\n" +
		"export function isSized(value: unknown): value is SizedInterface {\n" +
		"    return " + objectShapeObjectTest + " && " + beside + "'length' in value &&\n" +
		"        typeof value.length === 'number' && (!('charAt' in value) || value.charAt === undefined);\n}\n"
}

// objectShapeGuardOffElsewhere is the settings with adamic/no-hidden-key-write off for another linted file.
var objectShapeGuardOffElsewhere = rule_testing.Guards{
	NoOptionalWidening.Name: rule_testing.GuardOnEverywhere,
	NoHiddenKeyWrite.Name:   rule_testing.GuardOnHereOffElsewhere,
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

		// guards is how the row's settings have the guards, both on everywhere when nil.
		guards rule_testing.Guards
	}
	guardsOf := func(fixture row) rule_testing.Guards {
		if fixture.guards == nil {
			return exactConstGuardsOn
		}
		return fixture.guards
	}
	proven := map[string]row{
		"www's table filter group in phi_api's respelling": {source: objectShapeFilterGroup},
		"www's table filter group with not-array tests beside the object tests": {
			source: objectShapeFilterGroupNotArray,
		},
		// A function a class's statics make a value of the claim passes every member test, and the predicate says so.
		"a function passing every member test": {
			source: "export interface LabeledInterface {\n    label: string;\n}\n" +
				"export class Widget {\n    static label = 'widget';\n}\n" +
				"export function isLabeled(value: unknown): value is LabeledInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'label' in value &&\n" +
				"        typeof value.label === 'string';\n}\n" +
				"export const widgetLabel: string | undefined = isLabeled(Widget) ? Widget.label : undefined;\n",
		},
		// The guard keeps arrays bare only for the not-array test; without it an array is tested as any value is.
		"the guard off for another linted file, with no not-array test": {
			source: objectShapeNamedTests("'name' in value && typeof value.name === 'string' && " +
				objectShapeNicknameAnyway),
			guards: objectShapeGuardOffElsewhere,
		},
		"a claim an array is a value of, with no not-array test": {
			source: objectShapeSized(""),
		},
		"a not-array test beside the object test": {
			source: objectShapeNamedTests("!Array.isArray(value) && 'name' in value && " +
				"typeof value.name === 'string' && " +
				objectShapeNicknameAnyway),
		},
		"a required member by typeof and an optional one absent, undefined or a string": {
			source: objectShapeNamedTests("'name' in value && typeof value.name === 'string' && " +
				objectShapeNicknameAnyway),
		},
		"the object test the other way round": {
			source: objectShapeNamed("('function' === typeof value || 'object' === typeof value) && " +
				"null !== value && " +
				"'name' in value && " +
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
				"    return " + objectShapeObjectTest + " && 'parent' in value &&\n" +
				"        (value.parent === null || typeof value.parent === 'string');\n}\n",
		},
		"a member by a proven predicate of this file": {
			source: "export interface LabelInterface {\n    text: string;\n}\n" +
				"export interface CardInterface {\n    label: LabelInterface;\n}\n" +
				"export function isLabel(value: unknown): value is LabelInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'text' in value &&\n" +
				"        typeof value.text === 'string';\n}\n" +
				"export function isCard(value: unknown): value is CardInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'label' in value && isLabel(value.label);\n}\n",
		},
		"a member any array, by Array.isArray alone": {
			source: "export interface BagInterface {\n    items: readonly unknown[];\n}\n" +
				"export function isBag(value: unknown): value is BagInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'items' in value &&\n" +
				"        Array.isArray(value.items);\n}\n",
		},
		"recursion through an optional readonly member": {
			source: objectShapeTree +
				"export function isTree(value: unknown): value is TreeInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'label' in value &&\n" +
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
			rule_testing.ExpectClean(test,
				runObjectShapeGuarded(test, fixture.source, fixture.exactOptional, guardsOf(fixture)))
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
				"    return " + objectShapeObjectTest + " && 'operator' in value &&\n" +
				"        value.operator === 'And';\n}\n",
		},
		// A member tested through an alias, the copy a helper returns, is no test of the parameter.
		"a member tested through an alias": {
			source: "function copyOf(value: object): Record<string, unknown> {\n    return { ...value };\n}\n" +
				"export interface NamedInterface {\n    name: string;\n}\n" +
				"export function isNamed(value: unknown): value is NamedInterface {\n" +
				"    if (typeof value !== 'object' || value === null) {\n        return false;\n    }\n" +
				"    const record = copyOf(value);\n" +
				"    return " + objectShapeObjectTest + " && typeof record.name === 'string';\n}\n",
		},
		// The parameter is tested an object first.
		"no null test before the members": {
			source: objectShapeNamed("(typeof value === 'object' || typeof value === 'function') && !!value && " +
				"'name' in value && " +
				"typeof value.name === 'string' && " + objectShapeNicknameAnyway),
		},
		// The parameter's type names the members, so they read with the typeof alone, and the ruled form still asks
		// for the null test beside it.
		"only a typeof test before the members": {
			source: "export interface NamedInterface {\n    name: string;\n}\n" +
				"export function isNamed(value: { name?: unknown } | string): value is NamedInterface {\n" +
				"    return (typeof value === 'object' || typeof value === 'function') && 'name' in value &&\n" +
				"        typeof value.name === 'string';\n}\n",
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
				"    return " + objectShapeObjectTest + " &&\n" +
				"        (value.note === undefined || typeof value.note === 'string');\n}\n",
		},
		// Presence is said of the parameter itself: an `in` on another object, or on a binding holding the parameter,
		// says nothing of whether the parameter has the member.
		"a required member said present on another object": {
			source: "export interface IdInterface {\n    id: string | undefined;\n}\n" +
				"declare const other: object;\n" +
				"export function hasId(value: { id?: unknown }): value is IdInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'id' in other &&\n" +
				"        (value.id === undefined || typeof value.id === 'string');\n}\n",
		},
		"a required member said present through an alias of the parameter": {
			source: "export interface IdInterface {\n    id: string | undefined;\n}\n" +
				"export function hasId(value: { id?: unknown }): value is IdInterface {\n" +
				"    const alias = value;\n" +
				"    return " + objectShapeObjectTest + " && 'id' in alias &&\n" +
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
				"    return " + objectShapeObjectTest + " && 'name' in value &&\n" +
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
				"    return " + objectShapeObjectTest + " && 'name' in value &&\n" +
				"        typeof value.name === 'string';\n}\n",
		},
		"a claim with a method member": {
			source: "export interface ButtonInterface {\n    label: string;\n    press(): void;\n}\n" +
				"export function isButton(value: unknown): value is ButtonInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'label' in value &&\n" +
				"        typeof value.label === 'string' && 'press' in value &&\n" +
				"        typeof value.press === 'function';\n}\n",
		},
		"a claim with a function-typed member": {
			source: "export interface HookInterface {\n    run: () => void;\n}\n" +
				"export function isHook(value: unknown): value is HookInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'run' in value &&\n" +
				"        typeof value.run === 'function';\n}\n",
		},
		// Step 4: every element by a predicate the gate proves, into a readonly member.
		"an opaque check per element": {
			source: "declare const ConditionSchema: { check(value: unknown): value is { column: string } };\n" +
				"export interface GroupInterface {\n    conditions: readonly { column: string }[];\n}\n" +
				"export function isGroup(value: unknown): value is GroupInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'conditions' in value &&\n" +
				"        Array.isArray(value.conditions) && value.conditions.every(ConditionSchema.check);\n}\n",
		},
		"elements by a predicate of this file the gate doesn't prove": {
			source: "export interface ConditionInterface {\n    column: string;\n}\n" +
				"export interface GroupInterface {\n    conditions: readonly ConditionInterface[];\n}\n" +
				"export function isCondition(value: unknown): value is ConditionInterface {\n" +
				"    return " + objectShapeObjectTest + ";\n}\n" +
				"export function isGroup(value: unknown): value is GroupInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'conditions' in value &&\n" +
				"        Array.isArray(value.conditions) && value.conditions.every(isCondition);\n}\n",
			// isCondition is reported for its own body, and isGroup for handing it to `every`.
			reports: 2,
		},
		"elements proven into a writable array member": {
			source: "export interface LabelInterface {\n    text: string;\n}\n" +
				"export interface ListInterface {\n    labels: LabelInterface[];\n}\n" +
				"export function isLabel(value: unknown): value is LabelInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'text' in value &&\n" +
				"        typeof value.text === 'string';\n}\n" +
				"export function isList(value: unknown): value is ListInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'labels' in value &&\n" +
				"        Array.isArray(value.labels) && value.labels.every(isLabel);\n}\n",
		},
		// Step 5: recursion by the predicate itself, never written, through an optional member.
		// A function declaration's name can't be written in a program that compiles, so the written name is a `let`'s.
		"a written predicate name in the recursion": {
			source: objectShapeTree +
				"export let isTree = (value: unknown): value is TreeInterface =>\n" +
				"    " + objectShapeObjectTest + " && 'label' in value &&\n" +
				"    typeof value.label === 'string' &&\n" +
				"    (!('children' in value) || value.children === undefined ||\n" +
				"        (Array.isArray(value.children) && value.children.every(isTree)));\n" +
				"export function replace(other: typeof isTree): void {\n    isTree = other;\n}\n",
		},
		"recursion through a required member": {
			source: "export interface ChainInterface {\n    links: readonly ChainInterface[];\n}\n" +
				"export function isChain(value: unknown): value is ChainInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'links' in value &&\n" +
				"        Array.isArray(value.links) && value.links.every(isChain);\n}\n",
		},
		"recursion through a required member, inside its test's disjunction": {
			source: "export interface ChainInterface {\n    links: readonly ChainInterface[] | null;\n}\n" +
				"export function isChain(value: unknown): value is ChainInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'links' in value &&\n" +
				"        (value.links === null || (Array.isArray(value.links) && value.links.every(isChain)));\n}\n",
		},
		// I is one object type.
		// The members share only `name`, and a test of it alone proves neither member's other field.
		"a union claim": {
			source: "export interface CatInterface {\n    name: string;\n    meows: number;\n}\n" +
				"export interface DogInterface {\n    name: string;\n    barks: number;\n}\n" +
				"export function isPet(value: unknown): value is CatInterface | DogInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'name' in value &&\n" +
				"        typeof value.name === 'string';\n}\n",
		},
		// The guard: no-hidden-key-write on for every linted file, else the form proves nothing.
		"the guard off for another linted file, with a not-array test": {
			source: objectShapeNamedTests("!Array.isArray(value) && 'name' in value && " +
				"typeof value.name === 'string' && " +
				objectShapeNicknameAnyway),
			guards: objectShapeGuardOffElsewhere,
		},
		// The object test admits functions, so it turns away no value of the claim.
		"typeof object alone, which turns every function away": {
			source: objectShapeNamed("value !== null && typeof value === 'object' && 'name' in value && " +
				"typeof value.name === 'string' && " + objectShapeNicknameAnyway),
		},
		// With the not-array test, no array may be a value of the claim by its type.
		"a claim an array is a value of, with a not-array test": {
			source: objectShapeSized("!Array.isArray(value) && "),
		},
		// The not-array test beside the object test is of the parameter itself.
		"a not-array test of another value": {
			source: "declare const other: unknown;\n" + objectShapeNamed("value !== null && "+
				"(typeof value === 'object' || typeof value === 'function') && !Array.isArray(other) && "+
				"'name' in value && typeof value.name === 'string' && "+objectShapeNicknameAnyway),
		},
		// No primitive is a value of I: the object test turns every primitive away.
		"a claim a string is a value of": {
			source: "export interface SizedInterface {\n    length: number;\n}\n" +
				"export function isSized(value: unknown): value is SizedInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'length' in value &&\n" +
				"        typeof value.length === 'number';\n}\n",
		},
		// A symbol is a value of I through lib's Symbol, which declares `description`, and no string is, so only the
		// symbol probe refuses it.
		"a claim a symbol is a value of": {
			source: "export interface DescribedInterface {\n    readonly description: string | undefined;\n}\n" +
				"export function isDescribed(value: unknown): value is DescribedInterface {\n" +
				"    return " + objectShapeObjectTest + " && 'description' in value &&\n" +
				"        (value.description === undefined || typeof value.description === 'string');\n}\n",
		},
		"a class's instance claimed": {
			source: "export class Point {\n    x = 0;\n}\n" +
				"export function isPoint(value: unknown): value is Point {\n" +
				"    return " + objectShapeObjectTest + " && 'x' in value && typeof value.x === 'number';\n}\n",
		},
	}
	for name, fixture := range refused {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			sourceErrors := runAdamicShape(test, predicateCompileProbe, fixture.source, fixture.exactOptional)
			if ids := sourceErrors.MessageIds(); len(ids) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", ids)
			}
			result := runObjectShapeGuarded(test, fixture.source, fixture.exactOptional, guardsOf(fixture))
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
