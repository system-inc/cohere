`adamic/no-indexed-access-write` is an error again where `@typescript-eslint/no-unsafe-return` only warns (#pkjhz78).
Outside generic code it stays quiet beside that rule, and it asked only whether that rule was on, so a project with
that rule at `warn` got a warning, or nothing, for an `any` that fills a generic slot, and its gate went green. The
finding is now reported in each file where that rule is less severe than this one, and says why. Nothing changes where
both are at `error`, as they are in cohere's own sets.
