A `disable-next-line` comment written over several lines silences the line after its last one, as it does in ESLint
(#zwnbytr). cohere counted from the comment's first line, so it reported the code below and called the comment unused,
and `--fix` took out the comment, and the code too where its rule has a fix. The same count kept
`nexus/correctness-require-standard-streams` from seeing such a comment for a console rule, so `--fix` rewrote the call.

Some projects will see fewer findings, and some a new one, on code beside the end of such a comment. Where its last line
reads `why */ debugger;`, cohere silenced that `debugger` by mistake. It is reported now, as ESLint reports it, and the
line below is silenced.
