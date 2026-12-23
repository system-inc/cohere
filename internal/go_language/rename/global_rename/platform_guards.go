package global_rename

import (
	"path/filepath"

	"github.com/system-inc/cohere/internal/go_language/rename/workspace"
)

// platformGuards is what the platforms a plan loads say a rename would change with no identifier there to show it: an
// encoder, a string or a directive that reads the old name in a file the host does not build. The proof under a
// platform compares identifiers, and none of those is one, so the guards that answer for them on the host are run over
// each platform's load too, while the plan holds it, and what they find is kept here.
type platformGuards struct {
	// refusals are the candidates a guard refuses under a platform, by the candidate's key, each with the first
	// platform's reason.
	refusals map[Key]drop
	// fields and types are what reads each field's and each type's name under each platform.
	fields map[Key][]platformReach
	types  map[Key][]platformReach
	// methodLookup is where a platform's build first looks a method up by a name it computes, or "" when none does.
	methodLookup string
	// unloaded is why a platform that builds a file the host does not could say nothing, since it did not load or no
	// package type-checks there, or "" when each could.
	unloaded string
	// asked are the platforms whose load was read here.
	asked map[workspace.Platform]bool
	// typed are the files each platform's load type-checked, by absolute path, which the guards above answer for.
	typed map[string]bool
}

func newPlatformGuards() *platformGuards {
	return &platformGuards{
		refusals: map[Key]drop{},
		fields:   map[Key][]platformReach{},
		types:    map[Key][]platformReach{},
		typed:    map[string]bool{},
		asked:    map[workspace.Platform]bool{},
	}
}

// read runs the guards over the tree as load's platform builds it and keeps what they find of renaming's candidates.
func (guards *platformGuards) read(renaming *renaming, load *workspace.PlatformLoad) {
	guards.asked[load.Platform] = true
	if len(load.Clean.Roots) == 0 {
		if guards.unloaded == "" {
			guards.unloaded = "nothing type-checks as " + load.Platform.String()
		}
		return
	}
	view, candidateOf := renaming.viewOf(load.Clean)
	for filename := range view.variantsOfFile {
		guards.typed[filepath.Clean(filename)] = true
	}
	built := " as " + load.Platform.String() + " builds it"
	literals := view.scanStringLiterals()
	directed := view.scanDirectives()
	view.encoded = view.analyzeEncoding()
	view.sourceReadingTests = view.scanSourceReadingTests()
	for _, key := range view.sortedCandidateKeys() {
		candidate := view.candidates[key]
		if !view.packageVisible(candidate) {
			continue
		}
		if refused := view.spelledRefusal(candidate, literals, directed); refused.reason != "" {
			view.reject(key, refused.class, refused.reason)
		}
	}
	view.refuseForeignInterfaces()
	view.refuseChangedSatisfaction()
	for _, rejection := range view.result.Rejections {
		key := candidateOf[rejection.Key]
		if _, refused := guards.refusals[key]; !refused {
			guards.refusals[key] = drop{class: rejection.Class, reason: rejection.Reason + "," + built}
		}
	}
	record := func(reaches map[Key][]platformReach, found map[Key]encoder) {
		for key, set := range found {
			// A type or a field declared in a file both builds share has one key in each, a candidate or not: a
			// method's guard asks about its receiver's type, which may be none.
			hostKey, isCandidate := candidateOf[key]
			if !isCandidate {
				hostKey = key
			}
			// Where is said now, since the load it is read from is let go once the guards have run.
			reach := platformReach{set: set, built: built, at: view.encoded.causesOf(key, set)}
			reaches[hostKey] = append(reaches[hostKey], reach)
		}
	}
	record(guards.fields, view.encoded.fields)
	record(guards.types, view.encoded.types)
	if guards.methodLookup == "" {
		if where := view.computedMethodLookup(); where != "" {
			guards.methodLookup = where + built
		}
	}
}

// readersOf is what reads the name of key's field or type, of the families in wanted: found, what the host's build
// shows, and what each platform's does. Its second result is where a platform's build reads it that the host's does
// not, for a reason to end with, or "".
func readersOf(found map[Key]encoder, reaches map[Key][]platformReach, key Key, wanted encoder) (encoder, string) {
	set := found[key] & wanted
	where := ""
	for _, reach := range reaches[key] {
		added := reach.set & wanted &^ set
		if added == 0 {
			continue
		}
		if where == "" {
			where = "," + reach.built
			for _, entry := range encoderNames {
				if at := reach.at[added&entry.encoder]; at != "" {
					where = ", at " + at + reach.built
					break
				}
			}
		}
		set |= added
	}
	return set, where
}
