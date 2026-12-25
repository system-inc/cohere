`structure/consistency-require-organized-imports` leaves a Windows file alone when its imports are in order (#m0rfag6).
It compared them with lines that end in plain line feeds, so it reported every file with Windows line endings. Out of
order, the lines `--fix` wrote had line feeds in the middle of a Windows file, with one blank line too many under the
imports. Now they have the line endings of the file's first line. A `--fix` that formats too still ends in line feeds
throughout, since the formatter writes those.
