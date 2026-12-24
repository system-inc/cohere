Type checking writes no build output, whatever the tsconfig says: a composite or incremental tsconfig without
`noEmit` made a plain run write its JavaScript, declarations and `tsconfig.tsbuildinfo` beside it, or under an `outDir`
outside the project. A new cohere starts the type check cold once. Files an older cohere wrote in the tree are left as they are, and can be deleted where no tsc
build of your own uses them (#jcafqrh).
