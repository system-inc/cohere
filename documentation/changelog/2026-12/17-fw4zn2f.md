A rule that reads other files, such as `nexus/consistency-require-test-material-in-tests-folder`, which judges a
file by its importers, or `structure/network-no-direct-fetch`, which asks whether a module is reachable, never runs in
a runtime's program, which holds only what its roots load and judged them wrongly: it called a helper a runtime held
only a test's import of test material, and lost a `fetch` finding where the runtime's program reached no NetworkService
(#fw4zn2f). The project's own program runs those rules over the files the runtimes lint, so their findings are what a
run with no runtimes reports, and name no runtime; that walk keeps a findings section of its own, in `.cache/cohere/base-share`, and `--verbose` gives it its
own `lint under` line. A directive naming only such rules is judged by the project's own program alone. A blanket directive is
unused only if no program used it. In a file the project's own program walks for those rules, the fix phase holds its
removal, `not fixed: the project's own program alone judges the rules of this directive that read other files`, as it
holds one naming both kinds of rule, since no runtime can say whether the rules it did not run use it; in any other
file the runtime judges the directive whole, and removes it as a run with no runtimes would.
