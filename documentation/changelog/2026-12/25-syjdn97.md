A comment behind a blank that isn't a plain space or a tab is no longer missed (#syjdn97). In every file but a JSX one,
the rules that read comments passed over one that stands behind a no-break space, another of the wide or narrow spaces,
or the byte order mark a file can open with. `structure/consistency-require-organized-imports` lost the most by it:
`--fix` deleted such a comment from among the imports, and in a file that opens with a byte order mark it reported
imports it then never sorted. Now it sorts them, and the mark stays, unless `unicode-bom` is on, whose own fix takes it
out.

A rule about comments can now report one it had missed.
