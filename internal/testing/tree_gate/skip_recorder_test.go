package tree_gate

import "testing"

// skipRecorder is a test that records a skip rather than ending there, so a gate's direction reads without a skip.
type skipRecorder struct {
	testing.TB
	skipped bool
}

// Skip records the skip and goes on.
func (recorder *skipRecorder) Skip(...any) { recorder.skipped = true }
