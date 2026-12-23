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
// content is of an underlying type, under, whichever type names have it.
type readKey struct {
	kind  string
	of    *types.TypeName
	name  string
	under types.Type
}

// collector gathers what one action read, on every goroutine it ran on, as own's.
type collector struct {
	own *types.Package

	// by is the action's analyzer, and labels the goroutine labels its reads are heard under.
	by     string
	labels unsafe.Pointer

	lock sync.Mutex

	// origins are each instance's underlying type the action was handed, by which its generic's is read.
	origins map[types.Type]types.Type

	// reads are what it read, each with the stack of the first time.
	reads map[readKey][]uintptr
}

// newCollector is an empty collector of own's reads by the analyzer named by.
func newCollector(own *types.Package, by string) *collector {
	return &collector{own: own, by: by, origins: map[types.Type]types.Type{}, reads: map[readKey][]uintptr{}}
}

// stackDepth is the most frames kept of a read's stack: past a rule's own, under its dispatcher and the checker.
const stackDepth = 128

// add records key, with the stack of the first read of it. The caller holds the lock.
func (into *collector) add(key readKey) {
	if _, known := into.reads[key]; known {
		return
	}
	var frames [stackDepth]uintptr
	// The frames of runtime.Callers, add and record are no reader's. What is kept is as long as the stack is, since a
	// tree's packages make many reads.
	into.reads[key] = slices.Clone(frames[:runtime.Callers(3, frames[:])])
}
