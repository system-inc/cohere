The sets that judge Nexus, nexus-project and Structure from their own roots now hold all three to
`nexus/consistency-require-boolean-name` and `nexus/consistency-require-time-unit` (#gevw4cs). Only nexus-project's set
had one of the two on, the boolean rule. Base's set had both already.

If your library's own `Cohere.ts` turns either rule on, take those lines out in the change that takes this release. Your
settings still load with them, but a departure that only repeats the set is an error, `settings/restated-rule`, which
`cohere --fix` takes out with its row. A project that holds an older copy of one of these libraries sees findings in
that copy until it takes the newer one.
