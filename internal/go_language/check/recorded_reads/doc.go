// Package recorded_reads exists only for its tests, which hold every read a rule makes of another package's types to
// what the recorder keeps (#qca0fjc). An extra build takes the host's findings for a package where what the package
// read of others is the same there, and what it read is what build_reads recorded, by kinds fitted to what the rules
// read. Nothing in a rule's code holds it to them, so a rule that reads more loses its finding on a platform, in
// silence. What the type checker reads as it checks a package is held too, since it decides the package's type errors.
//
// The tests build this package again with an overlay that has go/types tell a listener of each read of what a type is
// (writeOverlay), and run it as a child that runs every rule. A read is heard with the goroutine's labels, which the
// child sets around each analyzer's run, so it is told whose it is, on every goroutine the run starts. What the type
// checker fills in for itself on the way, whenever a type is first asked for, is silenced where it does so.
//
// Then the engine's own verdict judges each package against itself, dependencies included, and what it compares is
// heard the same way (hearCompared). What it reads to write a line is marked in the line's own text, and counts once
// the verdict has compared a digest that text went into, so a line that is dropped on the way counts for nothing
// (verdictReads). A read none of that says is a gap, named with its rule, its line and what it read. It judges reads
// and not findings, so it needs no two platforms that differ, and it is red for a gap no finding has been lost through
// yet.
//
// Some rules ask a question of a type and of all it holds, as whether a copy copies a lock. Another package's hidden
// field is compared by the answers alone (type_predicates.Observe), so what such a walk reads behind one is held by
// them, and only what that walk reads there (walkedTypes).
//
// Three things show the check can fail. pastRecorder reads types its package never names, and must be named for each
// kind of read. askingRule asks everything a rule may of the type of every expression, one step into what that type
// declares, so a use the recorder stops keeping is red though no rule reads it yet. A use of a whole type goes further
// than that step, and is held only where a fixture makes one: testdata/restore-recorded-types and
// restore-recorded-compile-error have one for each way we know the recorder comes to keep a type whole. And each line
// that says what a verdict compares names the comparison it stands on, and the overlay is refused when the engine's
// code no longer holds it.
//
// What a green doesn't cover:
//
//   - A read no fixture or tree makes. Every rule makes a finding over the fixtures, which shows it runs there, and
//     not that each of its paths did.
//   - A package with type errors, or one whose reads no verdict can hold: no build takes the host's findings for
//     either, and the report counts them.
//   - What another package's object is, past its type's: a function's signature, a variable's type, a constant's value.
//     A read of a type name's own type is heard, and one of an unnamed type, a union's terms among them, only through
//     the type name it is part of.
//   - A verdict that asks the host twice. The build judged is the host's own here, so a verdict that compares the host
//     with itself reads the same as one that compares the two. The pipeline's tests over two platforms hold that, each
//     losing its finding (TestAnExtraBuildFindsWhatTurnsOnAnotherPackagesTypes and those beside it), and so does
//     TestASelectionIsJudgedByItsIndexPath for a selection.
//   - A property type_predicates.Observe works out and leaves out of what it writes, or a kind KindOf writes less of,
//     while the text its mark stands on is still there. TestTheReadsRenderingsStayAsTheGoldenHoldsThem holds what each
//     writes, and TestAHiddenFieldsKindIsWritten the kind.
//   - An unexported method only an interface of no name holds: one an exported interface of its package holds is asked
//     about as an exported one is (isSeen).
//   - A fact, which FactsHold compares, another package's list of imports, and a generic alias's own type parameters.
//   - A question a rule records as a Method, Interface or Variants lookup, or whether a package has a name, whose reads
//     are left to that lookup's own argument (rules_source_repository's methodLookupRules, and Lookup.Reask).
//   - Whether the two builds' packages are chosen right: a build no one asks for has no verdict to be wrong.
//   - A read types.TypeString makes and leaves out of what it writes: the rest of each line is held to the text its
//     reads go into (comparedPlacings).
//   - A read of go/types' own that none of heardFields names, as a field a later Go release adds. A field, a function
//     or a line of cohere's the overlay marks that is renamed or moves is no such gap: the overlay is refused, naming
//     it.
package recorded_reads
