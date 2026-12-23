package rule

import (
	"fmt"
	"runtime"
	"slices"
	"testing"
	"weak"

	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
)

// memoOfCounts is a memo of its own for one test, whose every value is a new number, so a value read twice and a value
// made afresh are told apart.
func memoOfCounts(name string) *CheckerMemo[int] {
	made := 0
	return NewCheckerMemo(name, func() *int {
		made++
		number := made
		return &number
	})
}

// viewOf is program as a rule that declares nothing sees it, which is all a memo asks.
func viewOf(program *compiler.Program) Program {
	return ViewProgram(program, nil, Traits{Name: "memo-test"})
}

// A memo asked again for one checker of one program answers the value it made, and makes another for another checker
// and for another program.
func TestACheckerMemoKeepsOneValueForEachChecker(test *testing.T) {
	test.Parallel()
	memo := memoOfCounts("keeps one value")
	program, otherProgram := &compiler.Program{}, &compiler.Program{}
	first, second := &checker.Checker{}, &checker.Checker{}
	asked := []int{
		*memo.For(viewOf(program), first),
		*memo.For(viewOf(program), first),
		*memo.For(viewOf(program), second),
		*memo.For(viewOf(program), first),
		*memo.For(viewOf(otherProgram), first),
	}
	if want := []int{1, 1, 2, 1, 3}; !slices.Equal(asked, want) {
		test.Errorf("the memo answered %v, want %v", asked, want)
	}
}

// Letting go of one program drops what a memo keeps for it and names the memo, and leaves alone a memo that has moved
// on to another program, which another run in the process may still be walking.
func TestLettingGoOfAProgramLeavesAnotherPrograms(test *testing.T) {
	test.Parallel()
	replaced, walking := &compiler.Program{}, &compiler.Program{}
	owner := &checker.Checker{}
	holding, movedOn := memoOfCounts("holding the replaced"), memoOfCounts("moved on")
	holding.For(viewOf(replaced), owner)
	movedOn.For(viewOf(replaced), owner)
	kept := movedOn.For(viewOf(walking), owner)

	if names := LetGoOf(replaced); !slices.Equal(names, []string{"holding the replaced"}) {
		test.Errorf("letting go of the replaced program named %q, want the one memo that held it", names)
	}
	if holding.byChecker != nil {
		test.Errorf("the memo that held the replaced program still keeps %d checkers", len(holding.byChecker))
	}
	if again := movedOn.For(viewOf(walking), owner); again != kept {
		test.Errorf("the program still walking lost its value: %d, then %d", *kept, *again)
	}
	if names := LetGoOf(replaced); len(names) != 0 {
		test.Errorf("letting go a second time named %q, want none", names)
	}
}

// A cache that knew one program answers nothing for a program built after it is gone, even one the allocator puts at
// the very same address. An identity is a weak pointer, and comparing the addresses instead would serve the dead
// program's answers for the new one.
func TestAProgramAtAFreedProgramsAddressIsAnotherProgram(test *testing.T) {
	test.Parallel()
	memo := memoOfCounts("freed address")
	owner := &checker.Checker{}
	// Many programs are let go rather than one, so that one of their addresses is soon taken again.
	const programs = 200
	freed := map[string]ProgramIdentity{}
	func() {
		held := make([]*compiler.Program, programs)
		for index := range held {
			held[index] = &compiler.Program{}
			freed[fmt.Sprintf("%p", held[index])] = identityOf(held[index])
		}
		runtime.KeepAlive(held)
	}()
	runtime.GC()
	runtime.GC()

	later := make([]*compiler.Program, 0, programs)
	for range 100 * programs {
		program := &compiler.Program{}
		later = append(later, program)
		old, reused := freed[fmt.Sprintf("%p", program)]
		if !reused {
			continue
		}
		if old.program.Value() != nil {
			test.Fatal("the first program is still in memory, so its address was never free")
		}
		if old == identityOf(program) {
			test.Error("a new program's identity equals that of the freed one whose address it took")
		}
		// The memo as the freed program's asks left it.
		stale := -1
		memo.program, memo.byChecker = old, map[*checker.Checker]*int{owner: &stale}
		if answer := *memo.For(viewOf(program), owner); answer == stale {
			test.Error("the memo served the freed program's value for the program at its address")
		}
		runtime.KeepAlive(later)
		return
	}
	test.Fatal("no new program took a freed one's address, so nothing was compared")
}

// An identity kept by a cache doesn't keep its program in memory.
func TestAnIdentityDoesNotHoldItsProgram(test *testing.T) {
	test.Parallel()
	identity, gone := func() (ProgramIdentity, weak.Pointer[compiler.Program]) {
		program := &compiler.Program{}
		return viewOf(program).Identity(), weak.Make(program)
	}()
	runtime.GC()
	if gone.Value() != nil {
		test.Error("a program whose identity alone is kept was not collected")
	}
	runtime.KeepAlive(identity)
}
