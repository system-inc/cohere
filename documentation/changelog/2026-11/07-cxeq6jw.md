### `cohere:next`

- Setting changed: `ignorePatterns`

### `cohere:style`

- On: `consistency-no-abbreviated-folder-name (error)`
- On: `nexus/consistency-no-label (error)`
- On: `nexus/consistency-no-warning-comment (error)`
- On: `nexus/consistency-require-separated-folder-words (error)`
- Off: `nexus/consistency-no-abbreviated-file-name`
- Off: `nexus/consistency-no-utils-file-name`
- Off: `no-labels`
- Off: `no-warning-comments`
- Setting changed: `reasons`

### `cohere:system-inc/base`

- On: `nexus/consistency-require-identifier-casing (error)`
- Setting changed: `departures`
- Setting changed: `ignorePatterns`
- Setting changed: `overrides`

### `cohere:system-inc/structure`

- On: `nexus/consistency-require-identifier-casing (error)`
- Setting changed: `departures`
- Setting changed: `ignorePatterns`

### `cohere:typescript`

- On: `adamic/no-unchecked-cast (error)`
- Setting changed: `departures`
- Setting changed: `reasons`

An `ignorePatterns` entry says why. It's a glob, as before, or an object,
`{ "pattern": "dist/**", "reason": "Build output.", "kind": "Generated" }`, whose `kind` is `Input`,
`Generated` or `ThirdParty`, and whose optional `check` is `Types` (see below), PascalCase as every value
cohere defines in its settings is. A lower-case `kind` or `check`, such as `"kind": "generated"`, is refused
at load, naming the spelling that replaced it. In a
chain extending a `cohere:system-inc` set, and in every set cohere carries, an entry with no reason is
refused at load, as an off with none is, and the sets' own entries each say why. `--verbose` lists every
entry with its reason, kind, file and how many paths it matched, and `--json` carries the same, on the
summary, or as an `ignorePatterns` record when several projects run. An entry a settings file writes that
matches nothing is a finding, `correctness-no-unused-ignore`, which fails the run, unless its `kind` is
`Generated`, since build output may not exist yet; it's still listed, with its count of 0.

A plain `ignorePatterns` entry means never checked at all: the type errors of the files it matches are
dropped too, `--types` included, and they're in no count. An entry with `"check": "Types"` keeps the type
check: its files' type errors are reported, they're never linted or formatted, and the footer counts them as
`types-only`, as `typesOnly` in `--json`. Where both match a file, the entry naming `Types` wins. `--verbose`
and `--json` also list cohere's own defaults, `testdata` (kind `Input`) and `Vendor` (kind `ThirdParty`), with
their reasons. Each holds only where its tree is already skipped, by cohere-go, the format walk and the
cohere-swift, so a file a tsconfig includes under either is still type-checked and linted, and neither is
ever an unused ignore.
