package rule

import (
	"reflect"
	"runtime"
	"slices"
	"testing"
	"weak"

	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/system-inc/cohere/internal/testing/collected_memory"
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

// An identity is one weak pointer to its program and nothing else, so comparing two compares weak pointers. That is
// what keeps a cache that knew one program from answering for a later one put at the same address once the first is
// freed: Go promises a weak pointer never equals one made to another object, and promises nothing of a bare address.
//
// The type is what is tested, since a program at a freed one's address can't be made on demand: whether the allocator
// hands an address out again is its own affair.
func TestAnIdentityIsAWeakPointerAlone(test *testing.T) {
	test.Parallel()
	identity := reflect.TypeFor[ProgramIdentity]()
	want := reflect.TypeFor[weak.Pointer[compiler.Program]]()
	if identity.NumField() != 1 || identity.Field(0).Type != want {
		test.Errorf("an identity is %+v, want one field of type %v", reflect.VisibleFields(identity), want)
	}
	program, otherProgram := &compiler.Program{}, &compiler.Program{}
	first, again := identityOf(program), identityOf(program)
	if first != again {
		test.Error("two identities of one program differ")
	}
	if first == identityOf(otherProgram) {
		test.Error("two programs have one identity")
	}
}

// An identity kept by a cache doesn't keep its program in memory.
func TestAnIdentityDoesNotHoldItsProgram(test *testing.T) {
	test.Parallel()
	identity, gone := func() (ProgramIdentity, weak.Pointer[compiler.Program]) {
		program := &compiler.Program{}
		return viewOf(program).Identity(), weak.Make(program)
	}()
	if !collected_memory.IsLetGo(func() bool { return gone.Value() == nil }) {
		test.Error("a program whose identity alone is kept was not collected")
	}
	runtime.KeepAlive(identity)
}
