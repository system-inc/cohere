package findings_account

// Reason is why a step of a run did not hand a finding on, as the lint record names it. A reason explains a finding
// only while it's true of the finding's file: Settle takes each for a file the project's census holds and no other,
// but WrittenByCgo and PlacedNotOurs, each true only of files the census doesn't hold that a list of the run's names.
// A finding a step dropped with no reason that holds is unaccounted, and a new reason is a claim about the finding,
// never a way to make a sum come out.
type Reason string

// Duplicate is a finding the build already holds, the same rule, place and message, as a rule that reaches one place in
// two ways makes, or as two packages that hold one file would each make of it. A finding another build of the run holds
// too is FromAnotherBuild.
const Duplicate Reason = "duplicate"

// Generated is one of our own rules' findings in a file another party's tool generated.
const Generated Reason = "generated"

// Copied is one of our own rules' findings in a file that declares itself a copy of upstream source.
const Copied Reason = "copied"

// WrittenByCgo is a finding in the file cgo makes of its own for a package that imports "C", `_cgo_gotypes.go` as cgo
// names it, which nobody in the project wrote and no file of the project's is the source of. A finding in cgo's
// translation of a file of the project's own has a source line, so it has no such reason (see Account.WrittenByCgo).
const WrittenByCgo Reason = "writtenByCgo"

// PlacedNotOurs is a finding in a file the settings' placedPackages place beside the project's own so a package
// compiles, and the census doesn't hold, as a harness below testdata: the settings ask for it to be compiled, never
// judged (see Account.PlacedNotOurs).
const PlacedNotOurs Reason = "placedNotOurs"

// CheckedWherePlaced is a finding a build of the workspace makes in a file the project record says its placed package's
// build checks: vet's buildtag and directive read a package's files the constraints leave out, and the placed build,
// which compiles the file, makes the finding and writes it.
const CheckedWherePlaced Reason = "checkedWherePlaced"

// Crashed is a finding of a rule on a package it did not finish on, which the run records a crash for: what a rule
// reported before it stopped is not what it would have reported.
const Crashed Reason = "crashed"

// ReplacedByHost is an extra build's own finding in a function body it left to the host, whose findings there it took.
const ReplacedByHost Reason = "replacedByHost"

// IgnoredByGit is a finding in a file git's ignore rules leave out.
const IgnoredByGit Reason = "ignoredByGit"

// IgnoredBySettings is a finding in a file the settings' ignorePatterns leave out.
const IgnoredBySettings Reason = "ignoredBySettings"

// InRepositoryOfItsOwn is a finding in a file below a directory that is a repository of its own.
const InRepositoryOfItsOwn Reason = "inRepositoryOfItsOwn"

// OutsideNamedPaths is a finding in a file of ours outside the paths the run was narrowed to.
const OutsideNamedPaths Reason = "outsideNamedPaths"

// LeftOutByConstraints is a finding in a file the project record names as left out for its build constraints, in a run
// that checks the host's build alone: vet's buildtag and directive read such a file all the same.
const LeftOutByConstraints Reason = "leftOutByConstraints"

// Suppressed is a finding a `//cohere:ignore` comment withheld.
const Suppressed Reason = "suppressed"

// FromAnotherBuild is a finding another build of the run made too, which is written once.
const FromAnotherBuild Reason = "fromAnotherBuild"

// NotInEveryBuild is a finding of a rule that keeps only what every build with a say on the file reports, which some
// build did not.
const NotInEveryBuild Reason = "notInEveryBuild"

// RuleOff is a finding about a `//cohere:ignore` comment whose rule the settings turn off.
const RuleOff Reason = "ruleOff"
