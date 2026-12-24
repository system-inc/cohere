Five rules are gone, since the GraphQL calls they judged are gone from Nexus and Structure (#y5htp0x):
`nexus/correctness-require-literal-graphql`, `structure/network-no-string-literal-query`,
`structure/network-require-hook-options-parameter`, `structure/network-require-hook-request-suffix` and
`structure/network-require-hook-variables-type`. If your `Cohere.ts` names one, each line that does is an error,
`settings/retired-rule`, and `cohere --fix` takes it out. A disable comment that names one is reported until you remove
it. A project that still makes those calls, on an older Structure, is no longer checked for how it makes them.

`nexus/testing-require-static-registration`, `nexus/consistency-require-test-material-in-tests-folder` and
`nexus/correctness-no-load-time-work` know Nexus's `Test` by `@nexus/source/test/Test` alone. A Nexus from before that
folder was renamed has it at `@nexus/source/testing/Test`, which they no longer read, so take a newer Nexus with this
release.
