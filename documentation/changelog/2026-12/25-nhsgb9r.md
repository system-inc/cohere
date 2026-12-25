`nexus/consistency-no-long-line-comment` leaves more comments out of the fold that another tool reads only as line
comments (#nhsgb9r). In a block these stop working:

- a `//!` license, which esbuild and terser keep in a bundle
- VS Code's `// region` and `// endregion`, without the `#`
- `//# sourceMappingURL=`
- `/// <amd-module />` and `/// <amd-dependency />`
- `// deno-lint-ignore` and `// deno-lint-ignore-file`

VS Code takes any line comment that opens with the word `region` for one, so a sentence such as
`// region names are sorted` stays out as well.

The header of a group of imports, such as `// Dependencies - Local`, stays out too. With four lines of notes beside it,
`--fix` folded it into their block, and `structure/consistency-require-organized-imports` wrote a second one below.

None of these counts as one of the five lines any more, so some files that were reported are clean now.
