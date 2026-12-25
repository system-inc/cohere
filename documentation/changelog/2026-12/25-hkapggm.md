Formatting leaves a file as it is when it would move code away from the one-line disable comment that covers it. A
`cohere-disable-next-line` or `cohere-disable-line` covers one line, so once formatting had broken that line up, the
comment no longer covered its code. Now `--fix`, `--no-fix` and an editor's save say so at the comment, with the line of
the code and the `cohere-disable` and `cohere-enable` pair to write in its place, which covers the statement however it
is formatted. The rules' own fixes to the file still land, and the finding (`format/parted`) stays until the pair is
written. A file whose comments keep their code is formatted as before.
In those runs this closes the three losses that #k39ea5r names: two statements on one line, code moved away from a
comment that still silences something, and code in an opening tag with something between it and the comment. Three ways
to format don't ask the rules, and so don't check this: `--format-only`, files in nested repositories, and a run that
fixes nothing because a file the project needs is missing. Code that `--format-only` has moved can still be lost by a
later `--fix` (#ngydke6). One shape is still parted without a word: a function used as the tag of a template, with the
comment between the two. (#hkapggm)
