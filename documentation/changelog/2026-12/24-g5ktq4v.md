cohere reports the type errors of every file a project imports, as `tsc` does, and not only of those its tsconfig names
(#g5ktq4v). A project whose tsconfig includes `src` and that imports `../outside/Caller` read green over an error in
`outside/Caller.ts`, and one imported file that doesn't parse, a JSON module included, hid every other type error of the
project. Such a file is type-checked and never linted, the footer counts it as `types-only`, your ignores hold for it,
and a run over one file or one that replays its cache says the same. A package that a workspace links into
`node_modules` counts as your own. An installed package's files are still left out, and so is a declaration file under
`skipLibCheck`. Where another project of the same run names the file, that project reports it, once, under its own
options. A run over one file now also reaches the files that see it through one of these.
