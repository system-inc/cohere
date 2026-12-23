package driver

import (
	"sync"

	"github.com/system-inc/cohere/internal/edit"
)

// judgedFiles is the settled files the type guard judges before any is written, by name.
type judgedFiles struct {
	mutex sync.Mutex
	files map[string]edit.SettledFile
}

// add keeps settled, from any worker.
func (judged *judgedFiles) add(settled edit.SettledFile) {
	judged.mutex.Lock()
	defer judged.mutex.Unlock()
	judged.files[settled.Result.FileName] = settled
}
