package rule

import (
	"maps"
	"slices"
	"strings"
	"sync"
	"weak"

	"github.com/microsoft/TypeScript/tsc/shim/compiler"
)

// designSystemRecordings keeps every recording file system DesignSystemFileSystem handed out, by the program it was
// handed out for, so the findings cache can learn what the design system read without importing the reader
// (#35nqkwc).
//
// Keyed per program rather than in one slot, because "not loaded" has to be evidence. A slot that another
// program could take would answer "not loaded" for a program whose rules did read the stylesheets, and the
// cache would record their findings as independent of every stylesheet: replayed over any edit to one.
// Production walks one program at a time, but parallel tests do not, and neither would a future concurrent
// graph (@system_cohere_lint, reviewing 5d0cc66).
//
// Weakly, so a program nothing else holds is not kept alive by its entry here; entries for collected programs
// are swept on the next registration.
var designSystemRecordings struct {
	sync.Mutex
	byProgram map[weak.Pointer[compiler.Program]][]*RecordingFileSystem
}

func recordDesignSystemFileSystem(program *compiler.Program, recorder *RecordingFileSystem) {
	designSystemRecordings.Lock()
	defer designSystemRecordings.Unlock()
	if designSystemRecordings.byProgram == nil {
		designSystemRecordings.byProgram = map[weak.Pointer[compiler.Program]][]*RecordingFileSystem{}
	}
	for key := range designSystemRecordings.byProgram {
		if key.Value() == nil {
			delete(designSystemRecordings.byProgram, key)
		}
	}
	key := weak.Make(program)
	designSystemRecordings.byProgram[key] = append(designSystemRecordings.byProgram[key], recorder)
}

// DesignSystemReads is everything the design system read for program, and whether it was loaded at all. False
// means no rule asked for it on this program, so nothing they reported can depend on a stylesheet.
//
// The reads of every load are merged, so a second load that asked about more than the first widens the set rather than
// replacing it. A path that changed between two loads, or within one, is left with no kind (FileRead.Kinds): no one
// state of it is what every finding was made under, so a key over it is refused (designSystemKeyFromReads in the
// program package).
func DesignSystemReads(program *compiler.Program) ([]FileRead, bool) {
	designSystemRecordings.Lock()
	defer designSystemRecordings.Unlock()
	recorders := designSystemRecordings.byProgram[weak.Make(program)]
	if len(recorders) == 0 {
		return nil, false
	}
	merged := recordedReads{}
	for _, recorder := range recorders {
		for _, read := range recorder.Reads() {
			merged.add(read)
		}
	}
	return slices.SortedFunc(maps.Values(merged), func(first FileRead, second FileRead) int {
		return strings.Compare(first.Path, second.Path)
	}), true
}
