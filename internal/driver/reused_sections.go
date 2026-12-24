package driver

import (
	"sync"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// reusedSections is what a run that misses the run cache reuses of an earlier one's: the findings, shapes and types the
// cache table keeps. They are read on a goroutine of their own from the first moved input on, beside the rest of the
// inputs' check, which on a large project takes as long (#t6fjv4v). A run that replays whole never reads them.
type reusedSections struct {
	begin func()
	done  chan struct{}

	// table is nil when the run reuses none of the three. Both are set before done closes.
	table     *program.CacheTable
	readError error
}

func newReusedSections(
	directory string,
	identity program.CacheTableIdentity,
	sections program.CacheTableSections,
	anchor program.PathAnchor,
) *reusedSections {
	reused := &reusedSections{done: make(chan struct{})}
	reused.begin = sync.OnceFunc(func() {
		go func() {
			defer close(reused.done)
			if sections.Findings || sections.Shapes || sections.Types {
				reused.table, reused.readError = program.ReadCacheTable(directory, identity, sections, anchor)
			}
		}()
	})
	return reused
}

// takeInto waits for the read, beginning it when no input did, and puts what was read into table.
//
// Mutates: table its findings, shapes and types are those read
func (reused *reusedSections) takeInto(table *program.CacheTable) error {
	reused.begin()
	<-reused.done
	if reused.table != nil {
		table.Findings, table.Shapes, table.Types = reused.table.Findings, reused.table.Shapes, reused.table.Types
	}
	return reused.readError
}
