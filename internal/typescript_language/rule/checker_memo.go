package rule

import (
	"slices"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
)

// checkerMemos is every CheckerMemo the process has made, for LetGoOf to clear.
var checkerMemos struct {
	sync.Mutex
	all []letGoer
}

// letGoer is a CheckerMemo of any value, as LetGoOf reads it.
type letGoer interface {
	// letGoOf drops what is kept for the program identity names, and answers whether anything was.
	letGoOf(identity ProgramIdentity) bool
	// memoName is the name the memo was made under.
	memoName() string
}

// CheckerMemo keeps one Value for each checker of the last program that asked, for a derivation that holds the
// checker's own symbols or types. Those belong to one checker and lead back to it, and through it to its whole
// program, so what is kept here keeps the program in memory. The driver frees a program it has replaced by calling
// LetGoOf, which reaches every memo made by NewCheckerMemo. State that holds a checker's symbols or types across files
// belongs in one of these rather than in a package variable of its own, which LetGoOf can't reach.
type CheckerMemo[Value any] struct {
	name  string
	fresh func() *Value

	mutex     sync.Mutex
	program   ProgramIdentity
	byChecker map[*checker.Checker]*Value
}

// NewCheckerMemo is an empty memo, called name where a test says which memo held a program. fresh makes a checker's
// value when it is first asked for.
func NewCheckerMemo[Value any](name string, fresh func() *Value) *CheckerMemo[Value] {
	memo := &CheckerMemo[Value]{name: name, fresh: fresh}
	checkerMemos.Lock()
	defer checkerMemos.Unlock()
	checkerMemos.all = append(checkerMemos.all, memo)
	return memo
}

// For is typeChecker's value in program, made when first asked. Another program's values are dropped, since a memo
// keeps one program's at a time. The value is handed out unlocked: a checker is held by one worker at a time (the
// graph's CheckerForFile), and a value more than one worker reads keeps a lock of its own.
func (memo *CheckerMemo[Value]) For(program Program, typeChecker *checker.Checker) *Value {
	identity := program.Identity()
	memo.mutex.Lock()
	defer memo.mutex.Unlock()
	if memo.byChecker == nil || memo.program != identity {
		memo.program, memo.byChecker = identity, map[*checker.Checker]*Value{}
	}
	value := memo.byChecker[typeChecker]
	if value == nil {
		value = memo.fresh()
		memo.byChecker[typeChecker] = value
	}
	return value
}

func (memo *CheckerMemo[Value]) letGoOf(identity ProgramIdentity) bool {
	memo.mutex.Lock()
	defer memo.mutex.Unlock()
	if memo.program != identity {
		return false
	}
	memo.program, memo.byChecker = ProgramIdentity{}, nil
	return true
}

func (memo *CheckerMemo[Value]) memoName() string {
	return memo.name
}

// LetGoOf drops everything the process's checker memos keep for program, and answers the sorted names of the memos
// that kept something. Another program's values stay, since runs over several projects share the process and one may
// still be walking. The caller is done asking rules about program: a rule that asks afterwards fills a memo again.
func LetGoOf(program *compiler.Program) []string {
	identity := identityOf(program)
	// Copied, so no memo's lock is ever taken under the list's.
	checkerMemos.Lock()
	memos := slices.Clone(checkerMemos.all)
	checkerMemos.Unlock()
	names := []string{}
	for _, memo := range memos {
		if memo.letGoOf(identity) {
			names = append(names, memo.memoName())
		}
	}
	slices.Sort(names)
	return names
}
