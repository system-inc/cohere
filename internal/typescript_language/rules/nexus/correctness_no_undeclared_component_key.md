# `nexus/correctness-no-undeclared-component-key`

|                        |                        |
| ---------------------- | ---------------------- |
| Plugin                 | cohere-native, `nexus` |
| Auto-fixable           | no                     |
| Needs type information | yes                    |
| Options                | none                   |

## What it checks

Every object literal that reaches a component, through a property or a spread, for keys the component's type doesn't
declare. TypeScript refuses such a key only in an object written in place. Store the object first, or return it from
a callback, and the key passes in silence and the component never reads it:

```tsx
interface MenuItemInterface {
    id: string;
    isSelected?: boolean;
}

// Nothing is ever shown as selected, and nothing says why.
const items = rows.map(function (row) {
    return { id: row.id, selected: row.id === current };
});
return <Menu items={items} />;
```

It is most often what a rename leaves behind. Renaming an optional `selected` to `isSelected` breaks no caller that
builds its items this way.

The key is reported where it is written. There are two ways out:

- **Write the type** on the object, or on the return of the callback that makes it:
  `rows.map(function (row): MenuItemInterface { ... })`. A wrong name is then refused by TypeScript itself, now and
  after the next rename.
- **Add the key to the component's type**, when the component is meant to take it.

The doc comment on `CorrectnessNoUndeclaredComponentKey` holds how a key is followed and which questions are the
compiler's own.

## What it leaves alone

- **A key something accounts for.** Another component given the same object declares it, the file reads that same key
  off the object, or the object is an argument whose written type declares it. A read is followed to its key, so
  `other.selected` doesn't excuse this object's `selected`.
- **An object written in place.** TypeScript has judged it. If a `@ts-expect-error` accepts the error, that is an
  answer too. A key that comes into it by a spread, `{ ...base }`, was never judged, and is reported.
- **A type that takes any key**: an index signature, `object`, `{}`, `any`, or one inferred from the object itself.
- **A schema's output.** Its type points at the keys the schema was written with, and those hold schemas rather than
  the values, so it is read as a written type.

An object that is exported, copied, or passed to something that takes anything is still reported, since none of those
shows the key is meant.

## What it can't see

- An object made in another file. The key would be reported in a file that names no component.
- A key that another member of a union declares, which TypeScript lets pass too.
- A component whose type is unknown, a component's children, what a function given to a component returns, and an
  intersection, which `Object.assign` gives.

## Why components and not every argument

The same question can be asked of a function's argument, so it was counted before the rule was built. Over six
projects (December 2026), with faults planted in each to show that a zero had been looked for, and all of them found:

| Where the object goes                            | Undeclared keys |
| ------------------------------------------------ | --------------- |
| A component                                      | 5               |
| A component, from an object made in another file | 0               |
| A function's argument                            | 170             |

About 2,900 objects reached a component. The 5 keys were each missing from the component's type, and none was a live
fault. Of the 170, 130 were in a compiler's own fixtures, and most of the
others were in tests, where an assertion compares two objects that differ on purpose. So the rule judges components
alone.

## Cost

Between 0.1% and 0.5% of a cold lint's instructions in the three projects measured, each below the difference between
two runs of the same build. A value's own type is asked first, and nearly every value stops there. What reads a key is
looked for only in a file that has one to report.
