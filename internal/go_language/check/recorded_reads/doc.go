// Package recorded_reads exists only for its tests, which hear every read a rule makes of another package's types
// (#qca0fjc). An extra build takes the host's findings for a package where what the package read of others is the same
// there, and what it read is what build_reads recorded, by kinds fitted to what the rules read. Nothing in a rule's
// code holds it to them, so a rule that reads more loses its finding on a platform, in silence.
//
// The tests build this package again with an overlay that has go/types tell a listener of each read of what a type is
// (writeOverlay), and run it as a child that runs every rule. A read is heard with the goroutine's labels, which the
// child sets around each analyzer's run, so it is told whose it is, on every goroutine the run starts. What the type
// checker fills in or asks for itself on the way is silenced where it does so.
//
// What a green doesn't cover:
//
//   - A read no fixture or tree makes. Every rule makes a finding over the fixtures, which shows it runs there, and
//     not that each of its paths did.
//   - A package whose load has type errors, on which the rules that need its types are skipped: the report counts them.
//   - What another package's object is, past its type's: a function's signature, a variable's type, a constant's value.
//     A read of a type name's own type is heard, and one of an unnamed type, a union's terms among them, only through
//     the type name it is part of.
//   - A type error only another platform's build has. The type checker's own reads are silenced, so a value that no
//     longer fits where it goes on another platform is out of sight unless a rule reads the type too.
//   - A question a rule records as a Method, Interface or Variants lookup, whose reads are left to that lookup's own
//     argument (rules_source_repository's methodLookupRules, and Lookup.Reask).
//   - A read of go/types' own that none of heardFields names, as a field a later Go release adds. A field, a function
//     or a line of cohere's the overlay marks that is renamed or moves is no such gap: the overlay is refused, naming
//     it.
package recorded_reads
