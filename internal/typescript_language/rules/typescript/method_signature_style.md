# `@typescript-eslint/method-signature-style`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Maybe**            |
| Violations in ahra     | **39**               |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | yes                  |
| Needs type information | no                   |

## What it checks

Enforce using a particular method signature syntax

## Where cohere is deliberately quieter than ESLint

A member of an interface that merges with a library's declaration, TypeScript's own or an installed
package's, is neither reported nor repaired. Written at a script's top level or inside `declare global`, this adds an overload to lib's
own `ArrayConstructor`:

```ts
interface ArrayConstructor {
    isArray(arg: unknown): arg is readonly unknown[];
}
```

The property spelling cannot sit beside lib's method of the same name, so ESLint's repair turns a
program that compiles into one that does not (TS2717 from stock tsc, TS2300 from cohere's checker,
which merges in the other order). Under `method`, turning lib's function property into a method
beside it is TS2300. Lib cannot be rewritten to match, so the finding could never be fixed honestly,
and zero false positives wins over parity with ESLint here. An installed package's global interface
is no more ours to rewrite: `interface Process` inside `declare global { namespace NodeJS { ... } }`
merges with @types/node's `NodeJS.Process`, and is left alone the same way.

Whether an interface merges is the checker's answer, never a list of names: its merged symbol has a
declaration in one of the program's default library files, or in a file the compiler found by
searching node_modules (`rule.MergesWithLibrary`). A module's own `interface ArrayConstructor`, which
merges with nothing, and a global interface of a name no library declares still report. The rule
declares `NeedsTypeChecker` and `ReadsCompilerOptions | ReadsDefaultLibrary | ReadsModuleResolution`
for this check alone.

The same holds inside such a member. Merged into String, this adds an overload to lib's `replace`:

```ts
interface String {
    replace(
        searchValue: {
            [Symbol.replace](string: string, replacer: (substring: string, ...args: any[]) => unknown): string;
        },
        replacer: (substring: string, ...args: any[]) => unknown,
    ): string;
}
```

The method signature in the type literal decides which arguments that overload accepts. TypeScript
checks a method's parameters bivariantly and a function property's strictly, so a call that compiles
against the method fails against ESLint's property rewrite (TS2769), and the other direction lets
through a call that failed. The form is meaning there, not style, so a method signature or function
property in a type literal anywhere inside a member that merges by name with a library's is left
alone (`rule.InsideMemberMergingWithLibrary`). One inside a member the program adds under a name the
library does not declare, or inside a module's own interface, still reports.

Fixtures: `TestMethodSignatureStyleLeavesAnInterfaceMergingWithTheLibraryAlone` in
`method_signature_style_test.go`, which type-checks each row's source and the rewrite it would take.

## A parameter's type literal is asked what it is passed

The same question comes back outside any merge, wherever a type literal is a parameter's declared
type:

```ts
export function replaceWith(
    text: string,
    pattern: { [Symbol.replace](string: string, replacer: (substring: string, ...args: any[]) => unknown): string },
): string {
    return pattern[Symbol.replace](text, () => 1);
}

export const replaced = replaceWith('x', /x/g);
```

TypeScript compares a method member bivariantly and a function property strictly. lib's RegExp fits
the method above, and its `[Symbol.replace]`, whose replacer must return a string, fails the property
ESLint's repair writes, so the call becomes TS2345. A repair that writes code that does not compile
costs more than the finding is worth. So for a method signature in a type literal that is a
parameter's declared type, and only there, cohere asks the checker what may be passed:

- **A library witness:** a global interface or class a default library declares, whose type fits the
  literal as written and whose member of that name fails the property form.
- **This file's arguments:** each argument at a call in this file that resolves to the declaring
  function, at that parameter's position, tested the same way. `run({ m(x: 'a') {} })` fits
  `run(target: { m(x: string): void })` and is TS2322 under the property form.

Any witness and the finding is dropped: the method form is carrying meaning there, and the author
cannot change lib. With none, the repair is offered only when every caller is provably in this file:
the function is not exported nor global, and every reference to it in the file is a call. An exported
function, one passed somewhere as a value, or a method of an interface or class still reports, but
without a repair, since what another file passes cannot be proved to fit the property form from here.
Every other method signature is judged as before, with no checker ask.

Fixtures: `TestMethodSignatureStyleAsksWhatAParameterIsPassed`, which type-checks each row with the
member as written and as a property.

## Why this recommendation

Stylistic. Small enough to adopt if we want the convention, not urgent if we do not.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.
