`var` is a JavaScript keyword term, not an abbreviation. `policy/KeywordTerms.json` lists the exact names in
which a capitalized `Var` means the keyword, `VarDeclaration`, `VarDeclarations`, `VarDeclared`, `VarKeyword`
and `VarScoped`, each read only where the name's next word starts after it, so `isVarDeclaration` and
`TopLevelVarScopedDeclarations` read clean in every language, while `NoVar`, `themeVar` and `VarScopedness` are
still told to write `Variable` or say they mean the keyword. A name holding a keyword term and another
abbreviation still reports the other. The list is decided once for every language, and is never a project's
`allowedSegments` entry.
