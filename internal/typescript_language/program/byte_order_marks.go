package program

import (
	"sync"
	"sync/atomic"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// byteOrderMarks is the mark each file was read with, by the path it was read under. The reader drops the mark from the
// text it hands on, so what reads the bytes notes it here, and no file is opened to ask. It holds the marked files
// alone, which are few or none.
type byteOrderMarks struct {
	// noted is whether any file was ever marked, so a project with none takes no lock.
	noted  atomic.Bool
	mutex  sync.RWMutex
	byPath map[string]rule.ByteOrderMark
}

// note keeps mark as the one the file at path was last read with.
func (marks *byteOrderMarks) note(path string, mark rule.ByteOrderMark) {
	if marks == nil || mark == rule.ByteOrderMarkNone && !marks.noted.Load() {
		return
	}
	marks.mutex.Lock()
	defer marks.mutex.Unlock()
	if mark == rule.ByteOrderMarkNone {
		delete(marks.byPath, path)
		return
	}
	if marks.byPath == nil {
		marks.byPath = map[string]rule.ByteOrderMark{}
	}
	marks.byPath[path] = mark
	marks.noted.Store(true)
}

// of is the mark the file at path was read with, none for a file nobody read.
func (marks *byteOrderMarks) of(path string) rule.ByteOrderMark {
	if marks == nil || !marks.noted.Load() {
		return rule.ByteOrderMarkNone
	}
	marks.mutex.RLock()
	defer marks.mutex.RUnlock()
	return marks.byPath[path]
}
