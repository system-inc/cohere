A repair no longer empties the body of a loop, or joins two statements. The fixes of `prefer-object-spread`,
`prefer-template` and `prefer-exponentiation-operator` wrote a `;` in front of a statement that is the whole body of a
`while`, a `for` or an `else`: `while(flag) Object.assign({}, make());` became `while(flag) ;({ ...make()});`, an empty
loop with the statement behind it. Now they write one only where the line above would go on into the statement.

The suggestions of `@typescript-eslint/no-array-constructor`, `@typescript-eslint/consistent-type-assertions` and
`require-await` now write that `;` where it's missing: `log` over `Array(1, 2)` was rewritten to `log` over `[1, 2]`,
which reads an element of `log`. `require-await` also stops writing one inside a statement, as in
`const load = ;() => { … }` under a line with no semicolon. (#rdmxe5a)
