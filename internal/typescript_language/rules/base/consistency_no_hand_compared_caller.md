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
        Guest: { visit: Access.linked(VisitEntitySchema, { deviceKey: Caller.deviceId }) },
    },
});
```

`loan.holderProfileId === account.profileId` says it a second time, and the two drift apart: a table that comes to go by
another column changes every function that asks it, and leaves the comparison as it was. The rule reports the comparison
and names the relationships to ask for, `await request.isCallerTo(LoanAccess.Holder, loan)`.

**Only a relationship that goes by the column and nothing else counts.** One that asks more is another question. With

```ts
Holder: { holderProfileId: Caller.profileId, status: 'Active' },
```

`loan.status === 'Ended' && loan.holderProfileId === account.profileId` is let by: `isCallerTo(LoanAccess.Holder, loan)` is
false for every ended loan, so asking it there would break the code. A status, a date, a null or a second column beside
the column does that, and so does one beside a link or within it. A table with no relationship by the column alone says
nothing of that column, and where some go by it alone, those are the ones named.

It reports only where both sides are certain:

- **One is the caller's own,** by where Base declares it. A `profileId` of anything else is somebody's, and not the
  caller's:
    - a profile: `actorId` and `profileId` of the session's and the account's context, and `getProfile().id` of the
      account's;
    - a device: `deviceId` of a request, and what `heldDeviceIdFromRequest` returns;
    - an address: what `provenEmailAddressFromRequest` returns, and what `provenEmailAddressesFromAccount`,
      `provenPrimaryEmailAddressFromAccount` and `emailAddressesOfAccountAlone` return for the caller's own account, which
      is what `getAccount()` of the account's context returns, directly or through a `const`.
- **The other reads a column a table holds to something of `Caller`'s,** its own column or one through `Access.linked`,
  by the field's declaration in the entity. A review's `holderProfileId` is no finding because a loan's table has one.

And it names a relationship only where the advice would work:

- **It is held to the same thing.** A column held to `Caller.profileId` goes with a profile, one held to
  `Caller.deviceId` with a device, and one held to either address with an address. `Caller` has no account, so an
  `accountId` goes with nothing.
- **The row has the column, and the link to it,** and neither is optional or of a type that may be undefined, since
  `isCallerTo` throws on a row that lacks one. A `Partial<LoanType>` filter is let by.
- **A linked column is read through its link,** `loan.visit.deviceKey`, or the same through a `const` or a destructuring.
  A visit on its own is let by: the table says who somebody is to a loan, and not to a visit.

A comparison is `===`, `!==`, `==`, `!=`, a list's `includes`, Nexus's `isSameEmailAddress`, and a column handed to
`isProvenEmailAddressOfAccount` or `isUnderProvenPrimaryEmailAddress`, which compare it with an account's own themselves,
where that account is the caller's.

A value is followed through a `const`, a destructuring, a parameter nothing writes, `??` with something written out, `!`,
`as`, parentheses and `await`.

## A helper is followed one step

`isMine(loan, account.profileId)` is reported where `isMine` is a function of the same file, not exported, that compares
that parameter with such a column. The finding is at the call: `isMine(loan, member.profileId)` beside it is right.

## How it knows the names

A name of Base's or Nexus's is known by the library that declares it, wherever the project's `paths` reach it by `@base/*`
or `@nexus/*`. The folder is never read, so a file moved inside a library is still found. A renamed declaration isn't. A
project that has a table, and whose files of Base's declare none of the names, is skipped, which `--verbose` names.

## What it lets by

- A column no table goes by, and one a table holds only to something that isn't the caller's: `holderProfileId: null`.
- The caller's own in a query or a new row, two of the caller's own compared, two rows compared, and null.
- A column a type has renamed, `nextHolderProfileId`, and a member read of a copied context, `{ ...account }`.
- Test material, and a table in it: a file with `.Test` or `.Scenes` before its extension, and anything in a `tests`
  folder. `Loan.test.ts`, `Loan.spec.ts` and a `__tests__` folder aren't cohere's names for one, so they are judged.

## Known limits

- **A spread column is never reported.** Every entity that spreads `{ ...KeptFields }` has the one declaration, so no
  row's type says which entity it is of.
- **An entity made with another's fields is judged by the other's table.** A row of
  `Schema.entity('ClosedLoan', { ...LoanEntitySchema.fields, closedAt })` reads the loan's own fields, so a comparison on
  it is reported though it has no table itself.
- A row typed by a mapped type over names, `{ readonly [Name in 'id' | 'holderProfileId']: LoanType[Name] }`, is missed,
  where `Pick` and `Omit` are read.
- A row whose type is written out by hand, or by a mapped type over names,
  `{ readonly [Name in 'id' | 'holderProfileId']: LoanType[Name] }`, is missed. `Pick` and `Omit` are read.
- A union with another entity that has no table for the column, a `switch`, a field one status alone of a status entity
  holds, and a comparison in a callback handed a list's own element,
  `addresses.some((address) => isSameEmailAddress(address, loan.emailAddress))`, are missed.
- A helper handed the column as bare text or its arguments in an object, one that is exported, a private method, and one
  that hands the caller's own on to another are missed.
- **Somebody else's context reads as the caller's.** A socket that keeps its account's `AccountContextInterface`, and a
  job that makes a context for each account, are reported, since nothing in the type says whose it is.
- **An input typed with the column of a row reads as a row,** `Pick<LoanType, 'title' | 'holderProfileId'>` for a loan
  about to be opened.
- A helper is missed where its own row type is written out by hand, or where the column is a linked one and that type has
  no column of the table's own entity. So is a helper handed the caller's account, `isInvitee(loan, account.getAccount())`,
  that hands it on to `isProvenEmailAddressOfAccount`.
- These ways to write a table aren't read: fields handed to `Schema.entity` by name, a link kept in a `const`, `Caller`
  destructured, and a table made in a function. A relationship with a part that can't be read, a computed name or a
  spread that leads nowhere, is left out whole.
- One of Base's functions that another file re-exports under a name of its own is missed in a file that holds none of the
  names this rule knows, since such a file is never judged.
- A declaration of Base's under another name is no longer found. With one name gone and the others there, nothing says so.
- These reads of the caller's own aren't followed: a ternary, `&&`, `||`, a `let` nothing writes,
  `getAccount().profileId`, `provenEmailAddressesFromAccount(...)[0]`, `Promise.all` by position, `.toLowerCase()`
  and `getActor()`. Nor are `indexOf` and a list mapped to its ids.

## How it was verified

By rows both ways for everything above, and a planted bug for each condition. The findings cache has rows for a table
added, changed and deleted in a file the comparison never imports, and for edits elsewhere that leave it replaying. It
was also run on several hundred programs written from this page alone, by somebody who hadn't seen the rule.
