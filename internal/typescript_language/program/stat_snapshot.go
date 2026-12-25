package program

import (
	"os"
	"strings"
	"sync"
)

// StatSnapshot holds what the run cache's check found at every path it statted: a file or a directory with its
// stat, or nothing there. A run the check could not replay has just statted every input it recorded, the files
// the last build read, the directories holding them and the paths it looked for and did not find, and the build
// that follows asks the disk the same questions again. Two consumers read the answers instead (#kdee854):
//
//   - the content pack validates a file it serves against the check's stat rather than taking one: about 18ms of
//     a graph phase's 32ms of serving on a large project, at 12 workers;
//   - the build's existence checks and stats are answered from it (Options.CheckedStats), most of all module
//     resolution's, which asks whether a path exists about 35,000 times on an edit run of a large project and is told
//     no for most of them, two stats each beneath the recorder.
//
// It is sound because nothing the run reads can be newer than its clock. The run-cache clock starts before the
// check (startRunCacheClock), so a path that changed after its stat here, a file edited or a file created where
// the build was told nothing is, moved its own times or its directory's past the run's readSince, and either
// RecordRunCache refuses to record that run or the next run's check finds the absent path present. Every other
// cache keys on what the build actually saw. The run reports the tree as it stood at the check, and nothing
// replays it past a later change.
//
// The one writer that clock cannot see is the run itself. A graph rebuilt after the fix phase rewrote files must
// not read through a snapshot taken before the rewrite (distrustCheckStats in the command).
type StatSnapshot struct {
	// answers maps a path to its os.FileInfo, or to absentAnswer when the check found nothing there.
	answers sync.Map
}

// absentAnswer is a path the check found nothing at.
type absentAnswer struct{}

// NewStatSnapshot returns an empty snapshot for a check to fill.
func NewStatSnapshot() *StatSnapshot {
	return &StatSnapshot{}
}

// note keeps what a stat already taken said about path: its information, or that nothing is there. An error
// other than nothing being there, a permission error, notes nothing, so a build asks the disk itself.
func (snapshot *StatSnapshot) note(path string, information os.FileInfo, statError error) {
	switch {
	case statError == nil:
		snapshot.answers.Store(path, information)
	case os.IsNotExist(statError):
		snapshot.answers.Store(path, absentAnswer{})
	}
}

// answer is what the check found at path: present with its information, absent, or not statted at all. Any
// spelling the check did not stat, a trailing slash, a doubled separator or a dot segment, is not found here and
// goes to the disk.
func (snapshot *StatSnapshot) answer(path string) (information os.FileInfo, present bool, known bool) {
	// The disk refuses a name with a trailing slash, the root excepted: since typed file paths (#64159) a stat
	// goes through io/fs, whose paths have none, where before the separator was removed first.
	if snapshot == nil || len(path) > 1 && strings.HasSuffix(path, "/") {
		return nil, false, false
	}
	value, found := snapshot.answers.Load(path)
	if !found {
		return nil, false, false
	}
	if information, isPresent := value.(os.FileInfo); isPresent {
		return information, true, true
	}
	return nil, false, true
}

// SizeListed is the size directory had at the check, before the build or another process listed it, and whether the
// check statted a directory there.
func (snapshot *StatSnapshot) SizeListed(directory string) (int64, bool) {
	information, isPresent, _ := snapshot.answer(directory)
	if !isPresent || !information.IsDir() {
		return 0, false
	}
	return information.Size(), true
}

// identityOf is the identity noted for path, if the check statted a file there.
func (snapshot *StatSnapshot) identityOf(path string) (fileIdentity, bool) {
	information, present, _ := snapshot.answer(path)
	if !present || information.IsDir() {
		return fileIdentity{}, false
	}
	return identityFromInformation(information)
}
