`structure/consistency-require-organized-imports` keeps every comment somebody wrote (#cqwd7jb). `--fix` kept the first
comment after an import and deleted the rest, and it deleted a comment that shared its line with another above an
import, one that spoke of "client-only features", and one beside a `'use client'`. Now each goes along with its import.
One beside or inside a `'use client'` or `'use server'` has no place in what the fix writes, so there the imports are
reported without a fix. A file in order with two comments after an import is no longer reported.

Under `'use client'`, a block comment below a `// Dependencies` header now belongs to its import. It was taken for the
file's description, so a second `--fix` could move a comment the first had just placed.

A line comment that opens like one of the rule's own headers, such as `// Dependencies - keep this first`, is still
taken for a header: the fix writes its own there, and the words after the hyphen are gone.
