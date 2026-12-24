Base's own repository is known by one folder fewer (#z4h0cgd). cohere told it by `BaseModule.ts` with `source/api` and
`source/modules` beside it, and Base keeps no code in `source/api` any more. Without that folder its files would have
been judged by the plain TypeScript rules, with nothing said of it. `BaseModule.ts` and `source/modules` are enough now.
