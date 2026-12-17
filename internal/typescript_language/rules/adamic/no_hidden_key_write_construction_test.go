package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// constructionVerify is a validator's declared type, a call signature beside a readonly `check`, and verifyArrow
// and checkArrow the two functions the fixtures build it from.
const (
	constructionVerify = "interface Verify {\n" +
		"    (value: string): boolean;\n" +
		"    readonly check: (value: unknown) => boolean;\n" +
		"}\n"
	verifyArrow = "(value: string): boolean => value.length > 0"
	checkArrow  = "(value: unknown): boolean => typeof value === 'string'"
)

// constructionApi is an API function's declaration and its callable type, which carries the declaration readonly
// beside its call signature.
const constructionApi = "interface DeclarationInterface {\n" +
	"    readonly path: string;\n" +
	"}\n" +
	"type ApiFunctionType<Declaration extends DeclarationInterface> =\n" +
	"    & ((...parameters: unknown[]) => Promise<Declaration>)\n" +
	"    & { readonly declaration: Declaration };\n" +
	"declare function callApiFunction<Declaration extends DeclarationInterface>(\n" +
	"    declaration: Declaration,\n" +
	"    parameters: unknown[],\n" +
	"): Promise<Declaration>;\n"

// TestNoHiddenKeyWriteAdmitsACallableBuiltWithItsMembers: Adamic.md#shapes.callable-construction (#z8m7w3r) admits
// lib's `Object.assign` of a function or arrow written in place and an object literal of written keys, directly a
// `return` or a `const` initializer whose declared type has a call signature and names each key readonly. An API
// function returned at its declared generic type is silent, as are a validator held by a const, a key written as a
// string literal, a member written as a method, readonly through `Readonly<...>`, and a return inside an arrow's
// block body. Each program compiles.
func TestNoHiddenKeyWriteAdmitsACallableBuiltWithItsMembers(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"an API function returned at its declared type": constructionApi +
			"export function apiFunction<const Declaration extends DeclarationInterface>(\n" +
			"    declaration: Declaration,\n" +
			"): ApiFunctionType<Declaration> {\n" +
			"    return Object.assign(\n" +
			"        function(...parameters: unknown[]): Promise<Declaration> {\n" +
			"            return callApiFunction(declaration, parameters);\n" +
			"        },\n" +
			"        { declaration },\n" +
			"    );\n" +
			"}",
		"a validator held by a const": constructionVerify +
			"export const VerifyText: Verify = Object.assign(" + verifyArrow + ", { check: " + checkArrow + " });",
		"a key written as a string literal": constructionVerify +
			"export const VerifyText: Verify = Object.assign(" + verifyArrow + ", { 'check': " + checkArrow + " });",
		"a member written as a method": constructionVerify +
			"export const VerifyText: Verify = Object.assign(" + verifyArrow + ", {\n" +
			"    check(value: unknown): boolean {\n        return typeof value === 'string';\n    },\n" +
			"});",
		"readonly through Readonly": "type Checked = ((value: string) => boolean) & " +
			"Readonly<{ check: (value: unknown) => boolean }>;\n" +
			"export const VerifyText: Checked = Object.assign(" + verifyArrow + ", { check: " + checkArrow + " });",
		"a return inside an arrow's block body": constructionVerify +
			"export const makeVerify = (): Verify => {\n" +
			"    return Object.assign(" + verifyArrow + ", { check: " + checkArrow + " });\n" +
			"};",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if sourceErrors := runAdamic(test, predicateCompileProbe, source).MessageIds(); len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			rule_testing.ExpectClean(test, runAdamic(test, NoHiddenKeyWrite, source))
		})
	}
}

// TestNoHiddenKeyWriteReportsACallableOneConditionShort: each near miss of Adamic.md#shapes.callable-construction,
// one condition short, stays reported as the write onto a function it is. The first argument a named function, a
// named function expression or a cast; a spread, a computed key, a key the declared type doesn't name, a source that
// is no literal or a second source; a `let`, no declared type, a call that isn't the initializer itself, a union or
// a declared type with no call signature; a `name` or `toString` key; lib's `Object.defineProperties` in place of
// `Object.assign`, and a look-alike `Object.assign`, whose own write stays reported; a writable member, an accessor
// in the literal and an accessor in the declared type; and the statement-form expando. Each program compiles.
func TestNoHiddenKeyWriteReportsACallableOneConditionShort(test *testing.T) {
	test.Parallel()
	built := "Object.assign(" + verifyArrow + ", { check: " + checkArrow + " })"
	for name, fixture := range map[string]struct {
		source string
		id     string
		span   string
	}{
		"a named function first": {
			source: constructionVerify +
				"function verifyText(value: string): boolean {\n    return value.length > 0;\n}\n" +
				"export const VerifyText: Verify = Object.assign(verifyText, { check: " + checkArrow + " });",
			id:   "hiddenKeyOnFunction",
			span: "Object.assign(verifyText, { check: " + checkArrow + " })",
		},
		"a named function expression first": {
			source: constructionVerify +
				"export const VerifyText: Verify = Object.assign(function verifyText(value: string): boolean {\n" +
				"    return value.length > 0;\n" +
				"}, { check: " + checkArrow + " });",
			id: "hiddenKeyOnFunctionExpression",
			span: "Object.assign(function verifyText(value: string): boolean {\n" +
				"    return value.length > 0;\n" +
				"}, { check: " + checkArrow + " })",
		},
		"a cast around the arrow": {
			source: constructionVerify +
				"export const VerifyText: Verify = Object.assign(" +
				"(" + verifyArrow + ") as (value: string) => boolean, " +
				"{ check: " + checkArrow + " });",
			id: "hiddenKeyOnFunctionExpression",
			span: "Object.assign((" + verifyArrow + ") as (value: string) => boolean, " +
				"{ check: " + checkArrow + " })",
		},
		"a spread in the literal": {
			source: constructionVerify +
				"const members = { check: " + checkArrow + " };\n" +
				"export const VerifyText: Verify = Object.assign(" + verifyArrow + ", { ...members });",
			id:   "hiddenKeyOnFunctionExpression",
			span: "Object.assign(" + verifyArrow + ", { ...members })",
		},
		"a computed key": {
			source: constructionVerify +
				"const key = 'check';\n" +
				"export const VerifyText: Verify = Object.assign(" + verifyArrow + ", { [key]: " + checkArrow + " });",
			id:   "hiddenKeyOnFunctionExpression",
			span: "Object.assign(" + verifyArrow + ", { [key]: " + checkArrow + " })",
		},
		"a __proto__ key": {
			source: "interface Rooted {\n" +
				"    (value: string): boolean;\n" +
				"    readonly check: (value: unknown) => boolean;\n" +
				"    readonly __proto__: object;\n" +
				"}\n" +
				"export const VerifyText: Rooted = Object.assign(" + verifyArrow + ", {\n" +
				"    check: " + checkArrow + ",\n" +
				"    __proto__: {},\n" +
				"});",
			id: "hiddenKeyOnFunctionExpression",
			span: "Object.assign(" + verifyArrow + ", {\n" +
				"    check: " + checkArrow + ",\n" +
				"    __proto__: {},\n" +
				"})",
		},
		"a key the declared type doesn't name": {
			source: constructionVerify +
				"export const VerifyText: Verify = Object.assign(" + verifyArrow + ", {\n" +
				"    check: " + checkArrow + ",\n" +
				"    label: 'text',\n" +
				"});",
			id: "hiddenKeyOnFunctionExpression",
			span: "Object.assign(" + verifyArrow + ", {\n" +
				"    check: " + checkArrow + ",\n" +
				"    label: 'text',\n" +
				"})",
		},
		"a source that is no literal": {
			source: constructionVerify +
				"const members = { check: " + checkArrow + " } as const;\n" +
				"export const VerifyText: Verify = Object.assign(" + verifyArrow + ", members);",
			id:   "hiddenKeyOnFunctionExpression",
			span: "Object.assign(" + verifyArrow + ", members)",
		},
		"a second source": {
			source: constructionVerify +
				"export const VerifyText: Verify = Object.assign(" + verifyArrow + ", " +
				"{ check: " + checkArrow + " }, {});",
			id:   "hiddenKeyOnFunctionExpression",
			span: "Object.assign(" + verifyArrow + ", { check: " + checkArrow + " }, {})",
		},
		"a let initializer": {
			source: constructionVerify + "export let VerifyText: Verify = " + built + ";",
			id:     "hiddenKeyOnFunctionExpression",
			span:   built,
		},
		"a const with no declared type, as Base's validators were written": {
			source: "export const VerifyText = " + built + ";",
			id:     "hiddenKeyOnFunctionExpression",
			span:   built,
		},
		"a const with no declared type, readonly by the call's type arguments": {
			source: "export const VerifyText = Object.assign<\n" +
				"    (value: string) => boolean,\n" +
				"    { readonly check: (value: unknown) => boolean }\n" +
				">(" + verifyArrow + ", { check: " + checkArrow + " });",
			id: "hiddenKeyOnFunctionExpression",
			span: "Object.assign<\n" +
				"    (value: string) => boolean,\n" +
				"    { readonly check: (value: unknown) => boolean }\n" +
				">(" + verifyArrow + ", { check: " + checkArrow + " })",
		},
		"a return from a function with no declared return type": {
			source: "export function makeVerify() {\n    return " + built + ";\n}",
			id:     "hiddenKeyOnFunctionExpression",
			span:   built,
		},
		"a call handed to another before the return": {
			source: constructionVerify +
				"function held<Value>(value: Value): Value {\n    return value;\n}\n" +
				"export function makeVerify(): Verify {\n    return held(" + built + ");\n}",
			id:   "hiddenKeyOnFunctionExpression",
			span: built,
		},
		"a union declared type": {
			source: constructionVerify +
				"interface Labeled {\n" +
				"    (value: string): boolean;\n" +
				"    readonly check: (value: unknown) => boolean;\n" +
				"    readonly label?: string;\n" +
				"}\n" +
				"export const VerifyText: Verify | Labeled = " + built + ";",
			id:   "hiddenKeyOnFunctionExpression",
			span: built,
		},
		"a declared type with no call signature": {
			source: "export const VerifyText: { readonly check: (value: unknown) => boolean } = " + built + ";",
			id:     "hiddenKeyOnFunctionExpression",
			span:   built,
		},
		"a name key": {
			source: "interface Named {\n" +
				"    (value: string): boolean;\n" +
				"    readonly check: (value: unknown) => boolean;\n" +
				"    readonly name: string;\n" +
				"}\n" +
				"export const VerifyText: Named = Object.assign(" + verifyArrow + ", {\n" +
				"    check: " + checkArrow + ",\n" +
				"    name: 'text',\n" +
				"});",
			id: "hiddenKeyOnFunctionExpression",
			span: "Object.assign(" + verifyArrow + ", {\n" +
				"    check: " + checkArrow + ",\n" +
				"    name: 'text',\n" +
				"})",
		},
		"a toString key": {
			source: "interface Printed {\n" +
				"    (value: string): boolean;\n" +
				"    readonly check: (value: unknown) => boolean;\n" +
				"    readonly toString: () => string;\n" +
				"}\n" +
				"export const VerifyText: Printed = Object.assign(" + verifyArrow + ", {\n" +
				"    check: " + checkArrow + ",\n" +
				"    toString: (): string => 'text',\n" +
				"});",
			id: "hiddenKeyOnFunctionExpression",
			span: "Object.assign(" + verifyArrow + ", {\n" +
				"    check: " + checkArrow + ",\n" +
				"    toString: (): string => 'text',\n" +
				"})",
		},
		"Object.defineProperties in place of Object.assign": {
			source: "interface Described {\n" +
				"    (value: string): boolean;\n" +
				"    readonly check?: (value: unknown) => boolean;\n" +
				"}\n" +
				"export const VerifyText: Described = Object.defineProperties(" + verifyArrow + ", {\n" +
				"    check: { value: " + checkArrow + " },\n" +
				"});",
			id: "hiddenKeyOnFunctionExpression",
			span: "Object.defineProperties(" + verifyArrow + ", {\n" +
				"    check: { value: " + checkArrow + " },\n" +
				"})",
		},
		"a look-alike Object.assign": {
			source: constructionVerify +
				"const Object = {\n" +
				"    assign<Made extends (value: string) => boolean, Added>(" +
				"made: Made, added: Added): Made & Added {\n" +
				"        return globalThis.Object.assign(made, added);\n" +
				"    },\n" +
				"};\n" +
				"export const VerifyText: Verify = " + built + ";",
			id:   "unknownKey",
			span: "globalThis.Object.assign(made, added)",
		},
		"a writable member": {
			source: "interface Writable {\n" +
				"    (value: string): boolean;\n" +
				"    check: (value: unknown) => boolean;\n" +
				"}\n" +
				"export const VerifyText: Writable = " + built + ";",
			id:   "hiddenKeyOnFunctionExpression",
			span: built,
		},
		"an accessor in the literal": {
			source: constructionVerify +
				"export const VerifyText: Verify = Object.assign(" + verifyArrow + ", {\n" +
				"    get check(): (value: unknown) => boolean {\n        return " + checkArrow + ";\n    },\n" +
				"});",
			id: "hiddenKeyOnFunctionExpression",
			span: "Object.assign(" + verifyArrow + ", {\n" +
				"    get check(): (value: unknown) => boolean {\n        return " + checkArrow + ";\n    },\n" +
				"})",
		},
		"an accessor in the declared type": {
			source: "interface Getter {\n" +
				"    (value: string): boolean;\n" +
				"    get check(): (value: unknown) => boolean;\n" +
				"}\n" +
				"export const VerifyText: Getter = " + built + ";",
			id:   "hiddenKeyOnFunctionExpression",
			span: built,
		},
		"the statement-form expando": {
			source: constructionApi +
				"export function apiFunction<const Declaration extends DeclarationInterface>(\n" +
				"    declaration: Declaration,\n" +
				"): ApiFunctionType<Declaration> {\n" +
				"    const run = function(...parameters: unknown[]): Promise<Declaration> {\n" +
				"        return callApiFunction(declaration, parameters);\n" +
				"    };\n" +
				"    run.declaration = declaration;\n" +
				"    return run;\n" +
				"}",
			id:   "hiddenKeyOnFunction",
			span: "run.declaration = declaration",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			sourceErrors := runAdamic(test, predicateCompileProbe, fixture.source).MessageIds()
			if len(sourceErrors) != 0 {
				test.Fatalf("the program carries %v, want one that compiles", sourceErrors)
			}
			result := runAdamic(test, NoHiddenKeyWrite, fixture.source)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, fixture.source, result, fixture.span)
		})
	}
}
