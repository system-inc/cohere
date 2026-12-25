A range of silenced code runs from its `disable` comment to its `enable` comment, as it does in ESLint, and no longer
over whole lines (#ynzrxq4). A file's findings change only where one of a range's comments shares its line with
something else, or where its `enable` names some of the range's rules and not all, or spells one another way.

In `/* cohere-disable no-eval */ one(); /* cohere-enable no-eval */`, cohere skipped the `enable`, since it stood on the
line of its `disable`, and silenced the rest of the file. So some projects will see new findings, on code that ESLint
counts outside the range too:

- below a range that opens and closes on one line
- before a `disable`, on its line
- after an `enable`, on its line

Where `'use client';` stands before a `disable` on the first line, the findings that start at the first statement come
back: `max-classes-per-file`, `strict`, `structure/next-require-page-default-export`, and a Tailwind rule saying it
can't read the project's design system. One about the file itself, such as its name, stays silenced there, unless the
range ends on that line.

And some findings and warnings are gone:

- An `enable` that names one rule ends the range for that rule alone. In a range that names two rules, or none, cohere
  took it to end the range for all of them.
- A range opened again on the line that closed it was reported as unused, and `--fix` took its comment out, though the
  code behind it needed it.

An `enable` may name a rule by any spelling a `disable` may, whichever of them the `disable` used.
