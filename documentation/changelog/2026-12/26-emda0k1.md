Expect new findings from six rules that judge a name: `nexus/consistency-require-boolean-name`,
`nexus/consistency-require-time-unit`, `nexus/consistency-no-abbreviated-identifier`,
`nexus/consistency-no-duration-at-name`, `nexus/consistency-no-replaced-word` and
`nexus/consistency-no-answer-in-outcome-name`. They now report a key of an object that a generic call reads its type
from, when nobody declared the key. Most stand in tests, as a column of a table that a generic function runs:

```ts
Test.cases('charges the buyer', [
    { name: 'a member', signedIn: true },
    { name: 'a guest', signedIn: false },
], body);
```

TypeScript works out the row's type from these very objects, so each `signedIn` vouched for the other and none was
reported. Outside a call the same objects always were.

To mend one, rename the key, or declare it: write the call's type argument, or give a type to the row, to what the
callback returns or to what the result goes into. The name is then judged there, once. A key that something declares is
still left alone: a type parameter's constraint, an annotation, a class handed to the call as in
`find(User, { where: { isActive: true } })`, what a method is called on, a declared value beside it, or the state a
reducer annotates.

Two kinds of key that `nexus/consistency-require-boolean-name` reported by mistake are left alone. One is a key that
holds something else in another row of its list, `[{ asks: 5000 }, { asks: false }]`. The other is a key of a value that
a test makes up for a check that takes it through a view of its type, as `equal(first: Readonly<Value>, second:
Readonly<Value>)` does.

These rules also take far less time where generic calls stand inside each other (#emda0k1).
