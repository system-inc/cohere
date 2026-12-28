# `base/consistency-no-hand-compared-caller`

|                        |                                                                       |
| ---------------------- | --------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at `error` in Base's set and the library sets made from it   |
| Plugin                 | cohere-native, `base`                                                 |
| Auto-fixable           | no: the function a comparison sits in may be handed no request to ask |
| Needs type information | yes; without a checker the rule registers nothing                     |

## What it checks

An access table says once who somebody is to an entity:

```ts
export const LoanAccess = Access.fromEntity(LoanEntitySchema, {
    namedBy: 'id',
    notFound: 'LoanNotFound',
    relationships: {
        Holder: { holderProfileId: Caller.profileId },
        Guest: { holderProfileId: null, visit: Access.linked(VisitEntitySchema, { deviceKey: Caller.deviceId }) },
    },
});
```

`loan.holderProfileId === account.profileId` says it a second time, and the two drift apart: a table that comes to let a
loan's sponsor in changes every function that asks it, and leaves the comparison as it was. The rule reports the
comparison and names the relationships to ask for, `await request.isCallerTo(LoanAccess.Holder, loan)`.

It reports only where both sides are certain:

- **One is the caller's own,** by where Base declares it: `accountId`, `actorId` and `profileId` of the session's and the
  account's context, `deviceId` of a request, and what `heldDeviceIdFromRequest`, `provenEmailAddressFromRequest` and the
  functions that return an account's proven addresses return. A `profileId` of anything else is somebody's, and not the
  caller's.
- **The other reads a column a table holds to something of `Caller`'s,** its own column or one through `Access.linked`,
  by the field's declaration in the entity. A review's `holderProfileId` is no finding because a loan's table has one.

A comparison is `===`, `!==`, `==`, `!=`, a list's `includes`, Nexus's `isSameEmailAddress`, and a column handed to
`isProvenEmailAddressOfAccount` or `isUnderProvenPrimaryEmailAddress`, which compare it with an account's own themselves.

A value is followed through a `const`, a destructuring, a parameter nothing writes, `??` with something written out, `!`,
`as`, parentheses and `await`.

## A helper is followed one step

`isMine(loan, account.profileId)` is reported where `isMine` is a function of the same file, not exported, that compares
that parameter with such a column. The finding is at the call: `isMine(loan, member.profileId)` beside it is right.

## How it knows the names

A name of Base's or Nexus's is known by the library that declares it, wherever the project's `paths` reach it by `@base/*`
or `@nexus/*`. The folder is never read, so a file moved inside a library is still found. A renamed declaration isn't. A
project that has a table, and whose files of Base's declare none of the names, is skipped and says so.

## What it lets by

- A column no table goes by, and one a table holds only to something that isn't the caller's: `holderProfileId: null`.
- The caller's own in a query or a new row, two of the caller's own compared, two rows compared, and null.
- Test material, and a table in it.

## Known limits

- **A spread column is never reported.** Every entity that spreads `{ ...KeptFields }` has the one declaration, so no
  row's type says which entity it is of.
- **An entity made with another's fields is judged by the other's table.** A row of
  `Schema.entity('ClosedLoan', { ...LoanEntitySchema.fields, closedAt })` reads the loan's own fields, so a comparison on
  it is reported though it has no table itself.
- A row whose type is written out by hand, a union with another entity that has no table for the column, a `switch`, a
  field one status alone of a status entity holds, and a comparison in a callback handed a list's own element,
  `addresses.some((address) => isSameEmailAddress(address, loan.emailAddress))`, are missed.
- A helper handed the column as bare text, one that is exported, and one that hands the caller's own on to another are
  missed.

## How it was verified

By rows both ways for everything above, and a planted bug for each condition. The findings cache has rows for a table
added, changed and deleted in a file the comparison never imports, and for edits elsewhere that leave it replaying.
