# `structure/localization-no-literal-text`

|                        |                                                                         |
| ---------------------- | ----------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at error in `system-inc/structure` (#4n3x6jy)                  |
| Findings               | 84 in Structure, 2,056 in ahra, 1,704 in www on 2026-12-17              |
| Plugin                 | cohere-native, `structure`                                              |
| Auto-fixable           | no, deliberately (a word needs a key and a translation in every locale) |
| Needs type information | yes, for the notification position, known by its symbol                 |
| Options                | `names`, more attribute and property names whose value a person reads   |

## What it checks

A string literal, or a template literal with text, holding a letter in a place a person reads, in a `.tsx` or
`.jsx` file of a project that reads its words through Structure's translations.

Positions:

- `literalChild`: JSX text children, and an expression container among an element's or a fragment's children.
  The children of an intrinsic `<script>` or `<style>`, and of Next's script component imported by default from
  `next/script`, are code a page runs, and are left alone.
- `literalAttribute`: a JSX attribute named `title`, `label`, `content`, `description`, `placeholder`, `alt`,
  `aria-label`, `tooltip`, `heading`, `buttonText` or `emptyMessage`, on an element or a component alike, and any
  name the `names` option adds.
- `literalNotification`: a key of the same list in the object literal handed to Structure's `addNotification`.

A position's value is read through what leaves a word in place: parentheses, `as`, `satisfies` and `!`, both
branches of a conditional, both sides of `||`, `??` and `+`, the right side of `&&`, and each substitution of a
template.

Allowed:

- a word read from a `useTranslations` result by reach, `translations.Page.title`, since it is no literal;
- Nexus's `untranslated(...)` for a brand or a code name, since no call is read into;
- a string with no letter, `/`, `·`, `%` or `100`, read decoded where JSX decodes it, so `&nbsp;` is no letter and
  `&eacute;` is one.

## Decisions

**No call is read into.** `untranslated('Stripe')` passes because a call's arguments are not what it answers, and
the same holds for `value.toLocaleString('en-US')` and `name.replace('Icon', '')`, whose letters are code. So
`untranslated` needs no recognition by its import: a project's own function of that name is as opaque as any
call. Pinned by `untranslated, in each position` and `a call's arguments`.

**The notification position by symbol.** A call is Structure's when its callee, written `addNotification`,
resolves to the member of that name declared in the file the program's `paths` map
`@structure/source/components/notifications/NotificationsProvider` to. A look-alike provider is not judged, and
neither is a notification handed by name rather than written as an object literal. Structure declares no dialog
entry point that takes an object: a dialog is a component, whose attributes this rule reads as any element's.
Pinned by `a look-alike provider's addNotification` and `a notification handed by name`.

**Which programs.** Only a program whose `paths` map `@structure/source/localization/hooks/useTranslations` to a
file, so a project with no translations to read a word from isn't judged. The files that name maps to are the
rule's program fingerprint. Pinned by the gate rows.

**Test material isn't judged.** That is the one notion every rule asks (`test_material.IsTestMaterial`): a test,
`Slot.Test.tsx` or a tier's `Dialog.WebBrowser.Test.tsx`; a web browser test's scenes file,
`Dialog.WebBrowser.Scenes.tsx`; and any file in a `tests` folder, unless Next serves that folder as a page. They hold
fixtures the test renders and asserts on, and no person reads them, so putting their words behind keys would tie each
test to a locale file and protect no reader. A name holding the marker in its middle, `Order.Test.Helpers.tsx`, or in
lowercase, `Slot.test.tsx`, is no test, and is judged outside a `tests` folder. Pinned by
`TestLocalizationNoLiteralTextLeavesTestsAlone`.

**Not a port of react/jsx-no-literals.** That rule has no attribute list, no notification position and no notion
of a word read from translations.

## Census

On 2026-12-17, main against the branch, every other count unchanged:

- Structure, read as its own root with the structure set, since in ahra and www its files take its own settings,
  which hold no set: 84 (45 children, 34 attributes, 5 notification keys). Wave 1's claim that Structure reads 0
  does not hold: hard-coded `aria-label`s and placeholders, fallbacks such as `properties.placeholder ?? 'Search'`,
  `GlobalErrorPage`'s copy, the team page's demo, and code names such as `JPEG` and `CONNECTING` that want
  `untranslated`.
- ahra: 2,056 (1,510 children, 523 attributes, 23 notification keys), nearly all in `app/(os-layout)`.
- www: 1,704 (1,511 children, 192 attributes, 1 notification key), the app pages wave 2 converts.

On 2026-12-18, leaving tests alone, main against the branch: Structure at a898fdb1f, read as its own root, drops
from 888 to 848, the 40 in its tests (`Slot.test.tsx` 19, `ToggleButton.test.tsx` 6, `ApiFunctionHooks.test.tsx`,
`Label.test.tsx` and `VisuallyHidden.test.tsx` 4 each, `Presence.test.tsx` 2, `InputCheckbox.test.tsx` 1), and
nothing else moves. ahra, whose Structure holds no test file, is unchanged. The 122 in Structure's scenes files, still
counted that day, are left alone too.
