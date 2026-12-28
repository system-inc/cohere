`base/consistency-no-hand-compared-caller` is new, at error in `cohere:system-inc/base`: what is the caller's own isn't
compared by hand with a column an access table goes by (#hfmtj1x). Where `LoanAccess` holds `holderProfileId` to
`Caller.profileId`, `loan.holderProfileId === account.profileId` says it a second time, and the two can drift apart. The
finding names the relationships and asks for `await request.isCallerTo(LoanAccess.Holder, loan)`. It reports only where
both sides are certain: the caller's own by where Base declares it, and the column by its field in the entity, so the
same name on an entity with no table is left alone. And only a relationship that goes by the column and nothing else
counts, since one that asks a status beside it answers another question. A function the file keeps to itself is followed
one step, and the finding is at the call that hands it the caller's own.

A project with no access table is never judged. One that has a table, and whose Base declares none of the names the rule
knows, is named as skipped.
