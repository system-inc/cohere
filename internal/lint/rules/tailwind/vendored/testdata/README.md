# tailwindcss 4.3.3, vendored for tests

These files are copied unchanged from the published npm package tailwindcss@4.3.3
(https://www.npmjs.com/package/tailwindcss/v/4.3.3, source https://github.com/tailwindlabs/tailwindcss),
which is MIT licensed. Its LICENSE is kept beside them in tailwindcss/LICENSE.

Only what cohere's Tailwind design-system loader reads is here: index.css (what `@import 'tailwindcss'`
resolves to, with the framework's layers inline), theme.css (the default theme a design system falls back
to), utilities.css, and package.json. preflight.css is left out, since index.css holds the base styles itself
and no test theme imports `tailwindcss/preflight`. Nothing here is built into cohere's binary; it is test input.

To refresh to another version, copy the same five files from that version's installed package and
update TailwindVersion in vendored.go.
