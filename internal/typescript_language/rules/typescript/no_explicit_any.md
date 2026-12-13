# `@typescript-eslint/no-explicit-any`

|                        |                                   |
| ---------------------- | --------------------------------- |
| Violations in ahra     | none (measured 2026-12-04)        |
| Plugin                 | `@typescript-eslint`              |
| Auto-fixable           | only under `fixToUnknown`         |
| Needs type information | yes, for a member restating a lib |

## What it checks

Disallow the `any` type

## Deliberate divergence: a callback's rest arguments

Upstream reports every `any`. Cohere leaves alone one that is the element type of a callback's rest
parameter: `...args: any[]`, `...args: readonly any[]`, `...args: Array<any>` or
`...args: ReadonlyArray<any>` on a function type, a constructor type, or a call signature of a type
literal, that is itself a parameter's type, directly or through parentheses and union members. lib's own
`String.prototype.replace` is the shape:

```ts
replace(searchValue: string | RegExp, replacer: (substring: string, ...args: any[]) => string): string;
```

No other element type is honest there. Under `strictFunctionTypes`, `unknown[]` refuses every
annotated callback, since a caller's `(match: string, group: string) => ...` cannot take `unknown`
for `group` (TS2345), and `never[]` types every unannotated argument as `never`, so
`(match, group) => group.toUpperCase()` stops compiling (TS2339). A constructor type is compared the
same way: `make(ctor: new (...args: unknown[]) => Thing)` refuses a `Thing` whose constructor takes
`name: string` (TS2345), where `new (...args: any[]) => Thing` accepts it. The rule tells this from
syntax alone and needs no option.

Still reported, as upstream reports them:

- an outer function's or method's own `...args: any[]`;
- the same rest parameter on a function or constructor type that is a type alias, a return type or a
  variable's type;
- a method signature's rest, even in a parameter's type literal, because method parameters are
  compared bivariantly and `unknown[]` accepts an annotated implementation;
- a callback an even number of parameter positions deep, such as
  `register: (callback: (...args: any[]) => void) => void`, because each position flips the
  variance: there `unknown[]` accepts a caller's `(callback: (name: string) => void) => ...`, so
  only an odd count (one level, three levels) is exempt;
- `...args: any`, `...args: any[][]` and any other `any` in the callback, its return type or a
  non-rest parameter.

The fixture is `TestNoExplicitAnyLeavesACallbacksRestArgumentsAlone` (#4xmtpak).

## Deliberate divergence: a mixin constraint's rest arguments

Upstream reports every `any`. Cohere leaves alone the one TypeScript requires of a mixin's base
constructor:

```ts
type Constructor<T = object> = new (...args: any[]) => T;

function Timestamped<Base extends Constructor>(base: Base) {
    return class extends base {};
}
```

A class extending a value whose type is a type parameter needs that parameter's constraint to be a
mixin constructor: one construct signature, with no type parameters and a single rest parameter typed
`any` or an array of `any`. Write `unknown[]` or `never[]` there and tsc refuses the class with TS2545,
"A mixin class must have a constructor with a single rest parameter of type 'any[]'". So the rule
reports no `any` that is the element type of that rest parameter, spelled `any[]`, `readonly any[]`,
`Array<any>` or `ReadonlyArray<any>` (tsc accepts each as a mixin base), in a constructor type or a type
literal's lone construct signature, `{ new (...args: any[]): object }`, when that type is:

- a type parameter's constraint, directly or in parentheses, or
- the whole type of a type alias that a type parameter's constraint in the same file names.

Still reported, as upstream reports them:

- a construct type with a second parameter, `new (name: string, ...args: any[]) => object`, or a
  non-rest one, `new (args: any[]) => object`, which tsc refuses as a mixin base whatever the element
  type is;
- a function type as a constraint, `<Callback extends (...args: any[]) => object>`, which TS2545 does
  not bind;
- an alias of the mixin shape that no constraint in its own file names. An alias exported and used as
  a constraint only in another file reports too: the rule's findings are cached against the file and
  what it imports, never against the files importing it, so reading those would replay a stale verdict.

The fixture is `TestNoExplicitAnyLeavesAMixinConstraintsRestArgumentsAlone` (#ff77ee3).

## Deliberate divergence: a member restating a library's

A property or index signature under a name a default library or an installed package also declares,
and a method, call or construct signature or global function identical to one of the library's own
overloads, keeps the library's `any`; see the rule's doc comment and
`TestNoExplicitAnyLeavesAMemberRestatingALibraryAlone`.
