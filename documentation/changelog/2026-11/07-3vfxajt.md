`@typescript-eslint/no-redeclare` is off in `cohere:typescript` and every set that extends it. tsc reports
every real redeclaration (TS2300, TS2451); what the rule adds is a type and a value sharing a name, which is
valid declaration merging, as lib.es5.d.ts's own `interface Array<T>` plus `declare var Array`. A project
that wants it turns it on in its own settings. A `no-redeclare` disable comment is now unused, and so an
error: delete it.
