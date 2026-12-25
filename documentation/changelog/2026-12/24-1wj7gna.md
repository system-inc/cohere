When `--fix` drops an unused name from a disable comment, it no longer takes out the words `eslint-disable` with it
(#1wj7gna). It did where a block comment opens on one line and its directive starts on the next, after a star, so the
rule the comment still named came back. The stars that open a comment's other lines stay too, where the fix took the one
before a reason written on a line of its own.
