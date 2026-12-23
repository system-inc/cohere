package findings_account

import (
	"maps"
	"slices"
	"testing"
)

// heldFile is a Go file the planted census holds.
const heldFile = "/project/a.go"

// heldAssembly is an assembly file the planted census holds.
const heldAssembly = "/project/a_arm64.s"

// cachedFile is cgo's translation of a file, in the build cache, which the planted census doesn't hold.
const cachedFile = "/cache/cb69e8-d"

// plantedCensus is whether the tests' census holds file.
func plantedCensus(file string) bool {
	return file == heldFile || file == heldAssembly
}

// requireSettled holds settled to wanted, field by field, and to its own arithmetic.
func requireSettled(test *testing.T, settled Settlement, wanted Settlement) {
	test.Helper()
	if settled.Made != wanted.Made || settled.Taken != wanted.Taken || settled.Printed != wanted.Printed ||
		!maps.Equal(settled.Dropped, wanted.Dropped) || !slices.Equal(settled.Unaccounted, wanted.Unaccounted) {
		test.Errorf("the account settled as\n%+v\nwant\n%+v", settled, wanted)
	}
	sum := settled.Printed
	for _, count := range settled.Dropped {
		sum += count
	}
	for _, each := range settled.Unaccounted {
		sum += each.Count
	}
	if sum != settled.Made+settled.Taken {
		test.Errorf("%d made and %d taken came in, and the settlement adds up to %d", settled.Made, settled.Taken, sum)
	}
}

// An account whose every finding went out names nothing, made and taken alike, whatever reason explains each drop.
func TestAnAccountThatAddsUpNamesNothing(test *testing.T) {
	test.Parallel()
	account := New()
	account.Made("asmdecl", heldAssembly, 2)
	account.Made("printf", heldFile, 3)
	account.Taken("printf", heldFile, 1)
	account.Printed("asmdecl", heldAssembly, 2)
	account.Printed("printf", heldFile, 1)
	account.Dropped(Suppressed, "printf", heldFile, 1)
	account.Dropped(Duplicate, "printf", heldFile, 2)
	requireSettled(test, account.Settle(plantedCensus), Settlement{Made: 5, Taken: 1, Printed: 3,
		Dropped: map[Reason]int{Suppressed: 1, Duplicate: 2}})
}

// Every way the two sides can differ is named by its rule and file, sorted by file: a finding that never went out, one
// that went out twice, and one that went out and never came in. Two that differ in opposite directions don't cancel.
func TestADifferenceIsNamedInEitherDirection(test *testing.T) {
	test.Parallel()
	account := New()
	account.Made("printf", heldFile, 2)
	account.Printed("printf", heldFile, 1)
	account.Made("asmdecl", heldFile, 1)
	account.Printed("asmdecl", heldFile, 1)
	account.Dropped(Duplicate, "asmdecl", heldFile, 1)
	account.Printed("buildtag", heldAssembly, 1)
	requireSettled(test, account.Settle(plantedCensus), Settlement{Made: 3, Printed: 3,
		Dropped: map[Reason]int{Duplicate: 1},
		Unaccounted: []Unaccounted{
			{Rule: "asmdecl", File: heldFile, Count: -1},
			{Rule: "printf", File: heldFile, Count: 1},
			{Rule: "buildtag", File: heldAssembly, Count: -1},
		}})
}

// No reason holds in a file the census never saw, so a finding there is named however the step that dropped it
// explained it.
func TestNoReasonHoldsInAFileTheCensusNeverSaw(test *testing.T) {
	test.Parallel()
	for _, reason := range []Reason{Duplicate, Generated, Copied, Crashed, ReplacedByHost, IgnoredByGit,
		IgnoredBySettings, InRepositoryOfItsOwn, OutsideNamedPaths, JudgedWhereCompiled, Suppressed,
		FromAnotherBuild, NotInEveryBuild, CheckedWherePlaced, WrittenByCgo, PlacedNotOurs} {
		account := New()
		account.Made("nilness", cachedFile, 1)
		account.Dropped(reason, "nilness", cachedFile, 1)
		requireSettled(test, account.Settle(plantedCensus), Settlement{Made: 1, Dropped: map[Reason]int{},
			Unaccounted: []Unaccounted{{Rule: "nilness", File: cachedFile, Count: 1}}})
	}
}

// A finding in a file the census holds is never explained by the file being placed and not the project's, whatever the
// step said and whatever the account names the file, while one at a name cgo gave is explained as cgo's there.
func TestAFileTheCensusHoldsIsNeverPlacedAndNotOurs(test *testing.T) {
	test.Parallel()
	account := New()
	account.PlacedNotOurs(heldFile)
	account.Made("nilness", heldFile, 2)
	account.Dropped(PlacedNotOurs, "nilness", heldFile, 1)
	account.Dropped(WrittenByCgo, "nilness", heldFile, 1)
	requireSettled(test, account.Settle(plantedCensus), Settlement{Made: 2, Dropped: map[Reason]int{WrittenByCgo: 1},
		Unaccounted: []Unaccounted{{Rule: "nilness", File: heldFile, Count: 1}}})
}

// A file outside the census that the account names explains whatever is dropped in it, by its own reason whatever the
// step said, and only what is dropped: one no step counted is named. Cgo's translation of the project's file, compiled
// beside cgo's own, is named by neither, so it explains nothing, and a file the census does hold is explained by the
// step's own reason.
func TestAFileOutsideTheCensusHasTheOneReasonNamedForIt(test *testing.T) {
	test.Parallel()
	const cgoTypes = "/cache/7f1483-d"
	const harness = "/project/testdata/main.go"
	account := New()
	account.WrittenByCgo(cgoTypes)
	account.PlacedNotOurs(harness)
	account.Made("no-any", cgoTypes, 3)
	account.Dropped(Generated, "no-any", cgoTypes, 1)
	account.Dropped(Duplicate, "no-any", cgoTypes, 1)
	account.Made("no-any", cachedFile, 1)
	account.Dropped(Generated, "no-any", cachedFile, 1)
	account.Made("no-any", harness, 1)
	account.Dropped(WrittenByCgo, "no-any", harness, 1)
	requireSettled(test, account.Settle(plantedCensus), Settlement{Made: 5,
		Dropped: map[Reason]int{WrittenByCgo: 2, PlacedNotOurs: 1},
		Unaccounted: []Unaccounted{
			{Rule: "no-any", File: cgoTypes, Count: 1},
			{Rule: "no-any", File: cachedFile, Count: 1},
		}})
	requireSettled(test, account.Settle(func(string) bool { return true }), Settlement{Made: 5,
		Dropped:     map[Reason]int{Generated: 2, Duplicate: 1, WrittenByCgo: 1},
		Unaccounted: []Unaccounted{{Rule: "no-any", File: cgoTypes, Count: 1}}})
}

// What the rules found in a translation the run could not read as its file is explained by the crash that says so,
// whichever step dropped it, and only what was dropped: one no step counted is named. A rule's own crash stands in any
// file that has a reason.
func TestWhatIsInATranslationNobodyCouldReadIsCrashed(test *testing.T) {
	test.Parallel()
	const cgoTypes = "/cache/7f1483-d"
	account := New()
	account.Unread(cachedFile)
	account.WrittenByCgo(cgoTypes)
	account.Made("printf", cachedFile, 3)
	account.Dropped(WrittenByCgo, "printf", cachedFile, 1)
	account.Dropped(Duplicate, "printf", cachedFile, 1)
	account.Made("printf", cgoTypes, 1)
	account.Dropped(Crashed, "printf", cgoTypes, 1)
	joined := New()
	joined.Join(account)
	requireSettled(test, joined.Settle(plantedCensus), Settlement{Made: 4, Dropped: map[Reason]int{Crashed: 3},
		Unaccounted: []Unaccounted{{Rule: "printf", File: cachedFile, Count: 1}}})
}

// A run's account is its builds' joined: a finding the host made and a build took is one made and one taken, and a
// difference of either build's stays named. The account joined is left as it was.
func TestJoiningAddsEveryCount(test *testing.T) {
	test.Parallel()
	const cgoTypes = "/cache/7f1483-d"
	host, build := New(), New()
	host.Made("printf", heldFile, 1)
	host.Printed("printf", heldFile, 1)
	build.Taken("printf", heldFile, 1)
	build.Dropped(FromAnotherBuild, "printf", heldFile, 1)
	build.Made("asmdecl", heldAssembly, 1)
	build.WrittenByCgo(cgoTypes)
	build.Made("no-any", cgoTypes, 1)
	build.Dropped(Generated, "no-any", cgoTypes, 1)
	host.Join(build)
	lost := []Unaccounted{{Rule: "asmdecl", File: heldAssembly, Count: 1}}
	requireSettled(test, host.Settle(plantedCensus), Settlement{Made: 3, Taken: 1, Printed: 1,
		Dropped: map[Reason]int{FromAnotherBuild: 1, WrittenByCgo: 1}, Unaccounted: lost})
	requireSettled(test, build.Settle(plantedCensus), Settlement{Made: 2, Taken: 1,
		Dropped: map[Reason]int{FromAnotherBuild: 1, WrittenByCgo: 1}, Unaccounted: lost})
}
