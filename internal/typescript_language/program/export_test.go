package program

import "os"

// StaleStatSnapshotForTest is a snapshot that answers each of recorded's inputs as it was recorded rather than as
// the disk is now: absent where the recording found nothing, whatever has been created there since. It is the
// wrong snapshot a check that kept the recording's answers would hand a build, for a test to prove that its
// comparison would catch one.
func StaleStatSnapshotForTest(recorded *RunCache) *StatSnapshot {
	snapshot := NewStatSnapshot()
	for _, input := range recorded.Inputs {
		if !input.Exists {
			snapshot.answers.Store(input.Path, absentAnswer{})
			continue
		}
		information, statError := os.Stat(input.Path)
		snapshot.note(input.Path, information, statError)
	}
	return snapshot
}
