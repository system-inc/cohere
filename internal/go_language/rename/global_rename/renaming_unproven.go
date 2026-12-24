package global_rename

import "go/token"

// refuseUnproven is the encoding guard: it refuses a rename whose name something may read as the program runs, an
// encoder, a template, reflect or fmt's %T. A changed name there changes what a program writes, and nothing fails. It
// asks where a value goes and never what is done with it there, so these are reported and a person renames them:
//   - an exported field's, which every encoder reads. Four in five hold a value some door takes, so all are refused;
//   - an unexported field's and a type's, where a value that holds it goes through a door (interfaceDoors);
//   - a method's, where a value of its receiver goes through a door and something the workspace holds or imports can
//     look it up by its name (methodLookups), or where the text of a type that goes through one spells it.
//
// Options.RenameUnproven renames them all the same, for a test of the other guards.
func (renaming *renaming) refuseUnproven() {
	if renaming.options.RenameUnproven {
		return
	}
	var doors *interfaceDoors
	readDoors := func() *interfaceDoors {
		if doors == nil {
			doors = readInterfaceDoors(renaming)
		}
		return doors
	}
	for _, key := range renaming.sortedCandidateKeys() {
		candidate := renaming.candidates[key]
		if _, open := renaming.accepted[key]; !open {
			continue
		}
		reason := ""
		switch candidate.Kind {
		case KindField, KindEmbeddedField:
			if !token.IsExported(candidate.OldName) {
				reason = readDoors().refusal(candidate)
				break
			}
			reason = "an exported field's name can be a key the program writes or reads, and cohere can't " +
				"yet tell that nothing does: give it a tag that spells the key it has now, or make sure " +
				"nothing reads it, and rename it by hand"
		case KindType:
			reason = readDoors().refusal(candidate)
		case KindMethod:
			reason = readDoors().methodRefusal(candidate, renaming.readMethodLookups)
		}
		if reason != "" {
			renaming.reject(key, "encoding guard", reason)
		}
	}
}
