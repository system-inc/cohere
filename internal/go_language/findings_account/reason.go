package findings_account

// Reason is why a step of a run did not hand a finding on, as the lint record names it. A reason explains a finding
// only while it's true of the finding's file: Settle takes each for a file the project's census holds and no other,
// but PlacedNotOurs, true only of files the census doesn't hold, and WrittenByCgo and Crashed, which also hold in
// those that a list of the run's names. A finding a step dropped with no reason that holds is unaccounted, and a new
// reason is a claim about the finding, never a way to make a sum come out.
type Reason string

// Unexplained is no reason: what a step that knows none gives, and what the project says of a file it says nothing of.
const Unexplained Reason = ""

// Duplicate is a finding the build already holds, the same rule, place and message, as a rule that reaches one place in
// two ways makes, or as two packages that hold one file would each make of it. A finding another build of the run holds
// too is FromAnotherBuild.
const Duplicate Reason = "duplicate"

// Generated is one of our own rules' findings in a file another party's tool generated.
const Generated Reason = "generated"

// Copied is one of our own rules' findings in a file that declares itself a copy of upstream source.
const Copied Reason = "copied"

// WrittenByCgo is a finding in what cgo wrote for a package that imports "C": in the file it makes of its own,
// `_cgo_gotypes.go` as cgo names it, or at the name it gave one of C's in a file of the project's
// (cgo_translation.Edits), which its author wrote as `C.name` and has nothing there to change.
const WrittenByCgo Reason = "writtenByCgo"

// PlacedNotOurs is a finding in a file the settings' placedPackages place beside the project's own so a package
// compiles, and the census doesn't hold, as a harness below testdata: the settings ask for it to be compiled, never
// judged (see Account.PlacedNotOurs).
const PlacedNotOurs Reason = "placedNotOurs"

// PlacedUnchecked is a finding in a placed file the project record names as checked by no build, its placed package's
// module missing or its own constraints leaving it out: the record says so of the file, and vet's buildtag and
// directive read it all the same.
const PlacedUnchecked Reason = "placedUnchecked"

// CheckedWherePlaced is a finding a build of the workspace makes in a file the project record says its placed package's
// build checks: vet's buildtag and directive read a package's files the constraints leave out, and the placed build,
// which compiles the file, makes the finding and writes it.
const CheckedWherePlaced Reason = "checkedWherePlaced"

// Crashed is a finding the run says it could not finish with: of a rule on a package it did not finish on, since what a
// rule reported before it stopped is not what it would have reported, or in cgo's translation of a file the run could
// not read as that file (Account.Unread), which has no place there. The run records a crash for each.
const Crashed Reason = "crashed"

// ReplacedByHost is an extra build's own finding in a function body it left to the host, whose findings there it took.
const ReplacedByHost Reason = "replacedByHost"

// IgnoredByGit is a finding in a file git's ignore rules leave out.
const IgnoredByGit Reason = "ignoredByGit"

// IgnoredBySettings is a finding in a file the settings' ignorePatterns leave out.
const IgnoredBySettings Reason = "ignoredBySettings"

// InRepositoryOfItsOwn is a finding in a file below a directory that is a repository of its own.
const InRepositoryOfItsOwn Reason = "inRepositoryOfItsOwn"

// OutsideNamedPaths is a finding in a file below the root outside the paths the run was narrowed to.
const OutsideNamedPaths Reason = "outsideNamedPaths"

// Suppressed is a finding a `//cohere:ignore` comment withheld.
const Suppressed Reason = "suppressed"

// FromAnotherBuild is a finding another build of the run made too, which is written once.
const FromAnotherBuild Reason = "fromAnotherBuild"

// NotInEveryBuild is a finding of a rule that keeps only what every build with a say on the file reports, which some
// build did not.
const NotInEveryBuild Reason = "notInEveryBuild"

// JudgedWhereCompiled is a finding about a `//cohere:ignore` comment that a build which leaves the file out makes, by
// the few rules that judge such a file, where another build compiles the file and judges the comment by every rule.
const JudgedWhereCompiled Reason = "judgedWhereCompiled"

// RuleOff is a finding about a `//cohere:ignore` comment whose rule the settings turn off.
const RuleOff Reason = "ruleOff"
