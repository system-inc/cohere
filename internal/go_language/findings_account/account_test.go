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
const cachedFile = "/cache/a.cgo1.go"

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
		IgnoredBySettings, InRepositoryOfItsOwn, OutsideNamedPaths, LeftOutByConstraints, Suppressed,
		FromAnotherBuild, NotInEveryBuild, WrittenByCgo} {
		account := New()
		account.Made("nilness", cachedFile, 1)
		account.Dropped(reason, "nilness", cachedFile, 1)
		requireSettled(test, account.Settle(plantedCensus), Settlement{Made: 1, Dropped: map[Reason]int{},
			Unaccounted: []Unaccounted{{Rule: "nilness", File: cachedFile, Count: 1}}})
	}
}

// A finding in a file the census holds is never one nobody in the project wrote, whatever the step said.
func TestAFileTheCensusHoldsIsNeverWrittenByCgo(test *testing.T) {
	test.Parallel()
	account := New()
	account.Made("nilness", heldFile, 1)
	account.Dropped(WrittenByCgo, "nilness", heldFile, 1)
	requireSettled(test, account.Settle(plantedCensus), Settlement{Made: 1, Dropped: map[Reason]int{},
		Unaccounted: []Unaccounted{{Rule: "nilness", File: heldFile, Count: 1}}})
}

// Cgo's own file explains whatever is dropped in it, and only what is dropped: one no step counted is named. The
// translation beside it, in the same directory and compiled into the same package, is a file of the project's own, so
// it explains nothing, and neither does a file of cgo's name that the package's own files hold or the census does.
func TestOnlyCgosOwnFileIsWrittenByCgo(test *testing.T) {
	test.Parallel()
	const cgoTypes = "/cache/_cgo_gotypes.go"
	account := New()
	account.WrittenByCgo([]string{cgoTypes, cachedFile}, []string{heldFile})
	account.Made("no-any", cgoTypes, 3)
	account.Dropped(Generated, "no-any", cgoTypes, 1)
	account.Dropped(Duplicate, "no-any", cgoTypes, 1)
	account.Made("no-any", cachedFile, 1)
	account.Dropped(Generated, "no-any", cachedFile, 1)
	requireSettled(test, account.Settle(plantedCensus), Settlement{Made: 4, Dropped: map[Reason]int{WrittenByCgo: 2},
		Unaccounted: []Unaccounted{
			{Rule: "no-any", File: cgoTypes, Count: 1},
			{Rule: "no-any", File: cachedFile, Count: 1},
		}})

	written := New()
	written.WrittenByCgo([]string{cgoTypes}, []string{cgoTypes})
	written.Made("no-any", cgoTypes, 1)
	written.Dropped(Generated, "no-any", cgoTypes, 1)
	requireSettled(test, written.Settle(plantedCensus), Settlement{Made: 1, Dropped: map[Reason]int{},
		Unaccounted: []Unaccounted{{Rule: "no-any", File: cgoTypes, Count: 1}}})
	requireSettled(test, account.Settle(func(string) bool { return true }), Settlement{Made: 4,
		Dropped:     map[Reason]int{Generated: 2, Duplicate: 1},
		Unaccounted: []Unaccounted{{Rule: "no-any", File: cgoTypes, Count: 1}}})
}

// A run's account is its builds' joined: a finding the host made and a build took is one made and one taken, and a
// difference of either build's stays named. The account joined is left as it was.
func TestJoiningAddsEveryCount(test *testing.T) {
	test.Parallel()
	const cgoTypes = "/cache/_cgo_gotypes.go"
	host, build := New(), New()
	host.Made("printf", heldFile, 1)
	host.Printed("printf", heldFile, 1)
	build.Taken("printf", heldFile, 1)
	build.Dropped(FromAnotherBuild, "printf", heldFile, 1)
	build.Made("asmdecl", heldAssembly, 1)
	build.WrittenByCgo([]string{cgoTypes}, nil)
	build.Made("no-any", cgoTypes, 1)
	build.Dropped(Generated, "no-any", cgoTypes, 1)
	host.Join(build)
	lost := []Unaccounted{{Rule: "asmdecl", File: heldAssembly, Count: 1}}
	requireSettled(test, host.Settle(plantedCensus), Settlement{Made: 3, Taken: 1, Printed: 1,
		Dropped: map[Reason]int{FromAnotherBuild: 1, WrittenByCgo: 1}, Unaccounted: lost})
	requireSettled(test, build.Settle(plantedCensus), Settlement{Made: 2, Taken: 1,
		Dropped: map[Reason]int{FromAnotherBuild: 1, WrittenByCgo: 1}, Unaccounted: lost})
}
