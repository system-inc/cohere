# `nexus/consistency-require-api-key-name`

|                        |                                                                               |
| ---------------------- | ----------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at error in every `cohere:system-inc` set                            |
| Plugin                 | cohere-native, `nexus`                                                        |
| Auto-fixable           | no, deliberately (every caller spells the key, in files the rule doesn't see) |
| Needs type information | yes, to tell an Api from another object, and a write from a read              |

## What it checks

The keys of the object handed to Nexus's `Api.fromEntity` or `Api.group`, one written `as const` or with `satisfies`
too. Nobody types an API function's name: it is worked out from the keys that lead to it, and so are its address, its
command and its tool. So the key is where a slip has to be caught.

- **Every key is UpperCamelCase.** `cancel` is told `Cancel`.
- **A write's key opens with a verb in its plain form.** `Publsh` is told `Publish`, `Cancelled` is told `Cancel`,
  `Checkout` is told `CheckOut`, and `Thing` is asked for a verb.
- **A write's key is one function.** `AssignOrUnassign` is refused, since `Or` joins two verbs. `Or` and `And` count
  only right after the first word and right before a verb, so `PrintBlackAndWhite` passes.
- **A read's key is `Read`, `List`, or the thing you get.** `ReadNewest` is asked whether it is `Newest`. `ListByShelf`
  and `ReadMe` are asked for the thing, since no thing's name opens with a small word such as `By` or `Me`.

A write and a read are told by the class of the key's value, the streaming kinds included, wherever the value was made.
Any other value, a nested Api among them, has only its key's casing judged.

Of a write's words only the first is judged as a verb: `CheckOut` by `Check`. A verb and a small word run together are
taken apart whatever follows, so `CleanupReport` is told `CleanUpReport`. Where the first word is a thing and the last
is a verb programs use, the last is what the function does: `MeetingCancel` is told `CancelMeeting`. After a plural
either may be, so `NotesUpdate` is told both `UpdateNotes` and `NoteUpdate`.

A key gets one finding at most. A name it suggests is one the rule accepts and the Api doesn't have yet, so
`readShelves` is told `Shelves` and not `ReadShelves`. Where there is no such name, it suggests none.

## What it leaves

It refuses a write's first word only when something shows it is no verb, so a project never has to teach it a word.
These pass:

- A thing that is a verb too: `Order`.
- A quality right before a verb, which says how the verb is done: `DeepClone`. `Deep` alone and `DeepShelf` are refused.
  A quality that is a verb's form too needs a verb programs use behind it: `ForcedRefresh` passes, and `CancelledOrder`
  is told `CancelOrder`.
- A British spelling: `Favourite`.
- A prefix on a verb, `Reprint`, and a verb made with `-ify`, `-ize` or `-ise`.
- Initials of up to four letters, `OtpSend` and `TotpEnroll`, unless they are a verb's with two neighbors swapped.
- A word with a number in it, `E2eRun`.
- A word nobody knows that isn't one slip from a verb in common use: `Zorblat`.

## A read of a thing whose own name opens with Read or List

`ReadReceipts`, `ReadStatus` and `ListPrice` can be exactly what a read gets. Nothing in the key says which was meant,
so the rule asks: is it `Receipts`? Where it isn't, name the thing by another word:

| Asked       | You meant                | Write          |
| ----------- | ------------------------ | -------------- |
| `Receipts`? | who has seen it          | `SeenReceipts` |
| `Status`?   | whether it has been seen | `SeenStatus`   |
| `Price`?    | the price in the catalog | `CatalogPrice` |

## Keys left to another rule

It says nothing of these keys, so that no key has two findings:

- `Msg`, an abbreviation, which `nexus/consistency-no-abbreviated-identifier` reports.
- `fetchOrder`, which holds a word we have replaced, and which `nexus/consistency-no-replaced-word` reports.
- `ReadURL`, an initialism in capitals, which `nexus/consistency-no-uppercase-initialism` reports.

It stays quiet even in a project that turns that rule off, so there nothing reports the key.

## Known limits

It says something wrong of these:

- `CheckrOrders`, told `CheckOrders`: a name of five letters or more, made from a common verb by one letter. Put the
  verb first, `SyncCheckrOrders`.
- A trade's own verb that no dictionary has as one, which can be refused as a thing or taken for a slip.
- `Feedback`, told `FeedBack`: `feed back` is a verb as well, though the thing was meant. Open the key with what the
  function does, `SendFeedback`.
- `CancelledClose`, told `CancelClose`: `Close` says how something is as often as what is done, so it doesn't count as
  the verb here.

It refuses these and suggests nothing, though there is a name to give:

- `Rollback`, for `RollBack`. A verb and a small word are told apart only where the dictionary has the two as one verb,
  as it has `CheckOut`.
- `LibraryPrint`, for `PrintLibrary`.

It says nothing of these:

- `SaveOrderAndClose`, which is two functions with a thing between them.
- `LibrariesPrint`, a plural that is no verb's form before a verb. `InvoicesPrint` is told, since `Invoice` is a verb
  too.
- `PrescriptionPrint`, a thing before a verb that the dictionary has as a quality too.
- `Lockdown`, a verb and a small word run together, where no dictionary the rule reads has them as one word.
- `Prnt`, a word of four letters with one missing. Of four letters only two swapped neighbors are a slip, `Lsit`, since
  so many words that short are initials.
- `GetOrder` on a read, which opens with a verb that isn't `Read` or `List`, and a write whose verb is a real one but
  the wrong one.
- A read's spelling.
- A key that isn't spelled out in the object: one computed from a value, or brought in by a spread.
- An object made elsewhere and handed over by its name, or one of two picked by a condition.
- Whether a method or a getter reads or writes. Only its key's casing is judged.
- `XPost`, whose first word is one capital alone. Nexus refuses that key itself when the file loads.

## Turning it off

In a project, set `'nexus/consistency-require-api-key-name': 'off'` under `rules` in `Cohere.ts`.
