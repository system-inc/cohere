package program

import (
	"crypto/sha256"
	"fmt"
	"sync"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// programFingerprintEntry is one fingerprint, computed by the first to ask or to begin it while the rest wait on once.
// usable is false when the fingerprint panicked, and crash is then that panic.
type programFingerprintEntry struct {
	// subject is the rule bound to the options the fingerprint is of, as the first to ask bound it.
	subject rule.Bound

	once        sync.Once
	fingerprint [sha256.Size]byte
	usable      bool
	crash       *FingerprintCrash
}

// compute fills the entry the first time it is called, and returns once it is filled.
func (entry *programFingerprintEntry) compute(graph *Graph) {
	entry.once.Do(func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				entry.usable = false
				entry.crash = &FingerprintCrash{RuleName: entry.subject.Name, Cause: fmt.Errorf("%v", recovered)}
			}
		}()
		entry.fingerprint = ruleFingerprint(graph, entry.subject)
		entry.usable = true
	})
}
