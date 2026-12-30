Expect new findings from six rules that judge a name: `nexus/consistency-require-boolean-name`,
`nexus/consistency-require-time-unit`, `nexus/consistency-no-abbreviated-identifier`,
`nexus/consistency-no-duration-at-name`, `nexus/consistency-no-replaced-word` and
`nexus/consistency-no-answer-in-outcome-name`. They now report a key of an object that a generic call reads its type
from, when nobody declared the key:

```ts
run(() => {
    if(isLate) {
        return { claimed: false };
    }
    return { claimed: true };
});
```

Before, some of these passed on every run, and others were reported on one run and passed on the next with nothing
changed. That turned on whether a file's types had been checked in that run or read from the cache, and on which files
were checked together. Over one made-up project the same names came to 3,600 in one run and 2,460 in another. Now the
answer is the same every time, however the files are split.

To mend one, rename the key, or declare it: write the call's type argument, or give a type to what the callback returns
or to what the result goes into. The name is then judged there, once. A key that something declares is still left alone:
a type parameter's constraint, an annotation, a class handed to the call as in
`find(User, { where: { isActive: true } })`, a declared value beside it, or the state a reducer annotates.

These rules also take far less time where generic calls stand inside each other (#emda0k1).
