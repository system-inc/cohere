A finding names a module of Nexus only to a project that can import it (#hfz1cvf). `cohere:typescript` and the sets over
it told everybody to import `@nexus/source/...`, which most projects don't have. Where the project's `paths` lead to the
module, imported yet or not, no word changes.

Everywhere else, `nexus/consistency-no-hand-rolled-delay` reports nothing, since there is no `delay` for the wait to
spell again. `@typescript-eslint/no-non-null-assertion` and `nexus/correctness-no-nullish-stripping-assertion` say to
state a proof as a check that throws. `nexus/consistency-no-iso-string-date-cut` says to name the zone whose day is
meant, with `Intl.DateTimeFormat`'s `formatToParts`, and how to keep a cut that means the UTC day.
