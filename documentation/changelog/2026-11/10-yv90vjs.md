A rule key in `Cohere.jsonc` that names no rule cohere has, at the top level or in an override, in the
project's own file or any file it extends, is refused at load: the run exits 1 naming the key and the file, and
checks nothing. A typo or a rule from a newer cohere loaded, applied to nothing and read green, and only
`--verbose` said so, as `config: key "..." matches no registered rule`, a line that is gone. `unused-disable`
is a setting and still loads. `--format-only` reads no rules, so it is unchanged.
