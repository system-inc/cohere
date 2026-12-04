# `@typescript-eslint/no-unnecessary-type-parameters`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Maybe**            |
| Violations in ahra     | **27**               |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow type parameters that aren't used multiple times

## Where cohere is deliberately quieter than ESLint

The exact type-equality idiom reports in ESLint and is silent here:

```ts
type IsIdenticalType<TExpected, TActual> =
    (<T>() => T extends TExpected ? 1 : 2) extends <T>() => T extends TActual ? 1 : 2 ? true : false;
```

`T` used once is the mechanism, not decoration. The checker defers a conditional type whose check
type is an unresolved type parameter and relates two deferred conditionals only when their extends
types are identical, which is how this asks "is L exactly R" where assignability would let `any`
through. The rule's suggestion, replacing `T` with its constraint, resolves both sides eagerly and
destroys the comparison, so both findings are false.

The principle (`isTypeWitnessParameter`, the maintainer's ruling of 2026-10-01): a type parameter is a
witness, not a disguised cast, when its owner has no value parameters (a `this` parameter counts as
one) and the parameter is referenced only inside the return type annotation. A cast needs something to
cast from, and a function nobody hands a value has nothing. The exact-equality idiom above meets it,
and so does a parameterless `shapeOf<Shape>(): Shape` returning null, the phantom-type witness shape
behind about 228 call sites on the tree this was built on. Both are silent here and reported by ESLint.

This replaced a narrower recognizer that matched the equality idiom by shape. Every case it silenced
has no value parameters and uses `T` only in its return, so the principle subsumes it.

A witness never produces a value of `T` (the maintainer's ruling of 2026-10-02). When the function has
a body, every value it returns must be `null`, `undefined` or `void`, read through `as`, `!`,
`satisfies` and parentheses. A parameterless function that reads the world and returns it as `T`
(`readConfig<T>(): T` over `JSON.parse`, or a `forecastFromEnvironment<ForecastType>()` that parses an
environment variable) is a cast from I/O, and it reports, as ESLint does. A signature with no body, a
function type or a `declare`, has nothing to read and stays silent.

The equality idiom drew two findings in ESLint, one for each `T`, and the witness one. Upstream's own
corpus pins the idiom as reporting (invalid57, `Equal<X, Y>` over `Compute`); that case is asserted
silent here. Fixtures live in `no_unnecessary_type_parameters_test.go`: the equality idiom's silent
rows, the witness rows, and reporting controls for a value parameter, a `this` parameter, and a
parameter that escapes the return type.

### A phantom brand on a `declare` property

A class type parameter whose use is the type of a `declare` property is silent here and reported by
ESLint (measured on 8.67.0). `isPhantomBrandParameter`, by @system_cohere's ruling of 2026-10-02
(#ye9s2jx), on a class of this shape:

```ts
export class ShipmentChannel<ParcelType = unknown> extends WarehouseChannel {
    declare private readonly __shipment: ParcelType;
}
```

A `declare` property emits nothing, so the parameter is not a value the class holds and hands back
unchecked. It ties `new ShipmentChannel<CrateParcel>(name)` to its parcel type so a decorator can
thread `Shipment<CrateParcel>` through, and the brand is what makes it part of the class's structure at
all; a second use would be invented to quiet the rule. A `StockQueryChannel<QueryInterface extends
object = object>` is the same shape with a constrained parameter. An ordinary property, a member of an
ambient `declare class` (which carries no `declare` modifier of its own), and a brand naming some other
type still report, as fixtures in `TestNoUnnecessaryTypeParametersPhantomBrands`.

### A member restating a library's

A type parameter of a member that restates one of a library's own overloads is silent here and
reported by ESLint. At a script's top level this copies lib's own call signature exactly:

```ts
interface BooleanConstructor {
    <T>(value?: T): boolean;
}
```

Its `T` is lib's, which is not ours to rewrite. Whether a member restates the library is the
checker's answer, never text: the member's merged symbol has a declaration in one of the program's
default library files, or in a file the compiler found by searching node_modules, like @types/node's
`NodeJS.Process`, whose signature is identical to this one, type parameters mapped by position
(`rule.InsideMemberRestatingLibrary`). A global function is judged the same way, and a property under
a library's name, whose type TypeScript requires to match the library's exactly, is left alone.

An overload the program adds under lib's name still reports, since it says something lib does not:

```ts
declare global {
    interface JSON {
        parse<T>(text: string): T;
    }
}
```

is the unchecked cast this rule exists for. So do a member under a name no library declares and a
module's own `interface BooleanConstructor`, which merges with nothing. The rule adds
`ReadsCompilerOptions | ReadsDefaultLibrary | ReadsModuleResolution` for this check. Fixtures:
`TestNoUnnecessaryTypeParametersLeavesAMemberRestatingALibraryAlone`.

### An export of a module implemented elsewhere

A type parameter of a declaration exported from an ambient module the program does not implement is
silent here and reported by ESLint (measured on 8.73.0). adamic declares its compiler intrinsics this
way:

```ts
declare module 'adamic' {
    export function encodeJson<T>(value: T): string;
    export function decodeJson<T>(
        text: string,
    ): { readonly kind: 'Ok'; readonly value: T } | { readonly kind: 'Error'; readonly message: string };
}
```

They have no body. Callers pass `T` explicitly, the compiler lowers each call by it, and `decodeJson`'s
`T` is only in its result by design. A runtime, a host or a package implements the module, so its
signatures are that module's contract with its callers, which the program cannot rewrite, the same
premise that leaves the module's names alone in `nexus/consistency-require-type-suffix`. Whether the
program implements the module is the checker's answer, never a name pattern
(`rule.InsideExportOfModuleImplementedElsewhere`): a module name that resolves to one of the program's
own files is the program's. So the same two functions exported from `declare module './Store'` beside
the program's `Store.ts` still report, as does an ordinary module's `export function f<T>(value: T):
string`. A method of an interface such a module exports is silent too. Fixtures:
`TestNoUnnecessaryTypeParametersLeavesAModuleImplementedElsewhereAlone`.

## Why this recommendation

Stylistic. Small enough to adopt if we want the convention, not urgent if we do not.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, which is what makes the count in the table above the real cost.
