package recorded_reads

import (
	"go/types"
	"runtime"
	"slices"
	"sync"
	"unsafe"
)

// readKey is one read of another package's type name, of: its kind, its methods, one method by name, a lookup of a
// name, its method set, its type parameters, one type parameter's constraint, or what an alias stands for. A read of
// content is of an underlying type, under, whichever type names have it, one of a package's name or of its scope is by
// that scope, and one of an object whose own line a verdict writes by the object.
type readKey struct {
	kind  string
	of    *types.TypeName
	name  string
	under types.Type

	scope  *types.Scope
	object types.Object

	// asked is a type whose properties are written, each a rule's walk of it finds, for another package's hidden field.
	asked types.Type
}

// collector gathers what one action read, on every goroutine it ran on, as own's.
type collector struct {
	own *types.Package

	// by is the action's analyzer, and labels the goroutine labels its reads are heard under.
	by     string
	labels unsafe.Pointer

	lock sync.Mutex

	// reads are what it read, each with the stack of the first time.
	reads map[readKey][]uintptr

	// walks are what it read asking each question it asked of a type and all that type holds, and isWalk is set for
	// such a question's own collector.
	walks  map[walk]*collector
	isWalk bool

	// verdict is set for a verdict's reads, which are gathered by the line they are made for and nowhere else.
	verdict *verdictReads
}

// newCollector is an empty collector of own's reads by the analyzer named by.
func newCollector(own *types.Package, by string) *collector {
	return &collector{own: own, by: by, reads: map[readKey][]uintptr{}, walks: map[walk]*collector{}}
}

// stackDepth is the most frames kept of a read's stack: past a rule's own, under its dispatcher and the checker. Of
// the type checker's own, checkerDepth are, which its innermost functions are told from (checkedAt).
const (
	stackDepth   = 128
	checkerDepth = 24
)

// add records key, with the stack of the first read of it. The caller holds the lock.
func (into *collector) add(key readKey) {
	if into.verdict != nil {
		into.verdict.add(key)
		return
	}
	if _, known := into.reads[key]; known {
		return
	}
	var frames [stackDepth]uintptr
	depth := stackDepth
	if into.by == byChecker {
		depth = checkerDepth
	}
	// The frames of runtime.Callers, add and record are no reader's. What is kept is as long as the stack is, since a
	// tree's packages make millions of reads.
	into.reads[key] = slices.Clone(frames[:runtime.Callers(3, frames[:depth])])
}
