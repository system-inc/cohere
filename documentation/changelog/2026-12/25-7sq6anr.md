A comment behind a blank that isn't a plain space or a tab is no longer missed (#7sq6anr). In every file but a JSX one,
the rules that read comments passed over one that stands behind a no-break space, another space outside ASCII, or the
byte order mark a file can open with. In a JSX file they passed over one between a zero width space and a value.
`structure/consistency-require-organized-imports` even deleted one: `--fix` left out a comment behind such a blank when
it sorted the imports around it, and now keeps it.

A rule about comments can now report one it had missed.
