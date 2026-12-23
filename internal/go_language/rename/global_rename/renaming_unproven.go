package global_rename

import (
	"go/token"
	"strconv"
)

// refuseUnproven refuses a rename whose name something may read as the program runs, where the encoding guard found no
// reader and so could not say there is none: it follows a value back from each encoder along the ways it knows, and
// says nothing of one that arrives by another. A changed name there changes what a program writes, and nothing fails.
// So these are reported and a person renames them:
//   - an exported field's, which every encoder reads. Four in five hold a value some door takes, so all are refused;
//   - an unexported field's and a type's, where a value that holds it goes through a door (interfaceDoors);
//   - an exported method's, in a workspace that uses a template, which calls it by name.
//
// Options.RenameUnproven renames them all the same, for a caller whose person reads the result.
func (renaming *renaming) refuseUnproven(outside *outsideFiles) {
	if renaming.options.RenameUnproven {
		return
	}
	var doors *interfaceDoors
	behindADoor := func(candidate *candidate) string {
		if doors == nil {
			doors = readInterfaceDoors(renaming, importersOutside(outside))
		}
		return doors.refusal(candidate)
	}
	readers := renaming.encodersImported()
	for _, key := range renaming.sortedCandidateKeys() {
		candidate := renaming.candidates[key]
		if _, open := renaming.accepted[key]; !open {
			continue
		}
		reason := ""
		switch candidate.Kind {
		case KindField, KindEmbeddedField:
			if !token.IsExported(candidate.OldName) {
				reason = behindADoor(candidate)
				break
			}
			reason = "an exported field's name can be a key the program writes or reads, and cohere can't " +
				"yet tell that nothing does: give it a tag that spells the key it has now, or make sure " +
				"nothing reads it, and rename it by hand"
		case KindType:
			reason = behindADoor(candidate)
		case KindMethod:
			if token.IsExported(candidate.OldName) && readers&encoderTemplate != 0 {
				reason = "this workspace uses a template, which can call a method by its name, and cohere can't yet " +
					"tell that nothing hands it this type: rename it by hand"
			}
		}
		if reason != "" {
			renaming.reject(key, "encoding guard", reason)
		}
	}
}

// encodersImported is every encoder family a file of the workspace imports.
func (renaming *renaming) encodersImported() encoder {
	families := encoder(0)
	for _, rootsPackage := range renaming.roots {
		for _, file := range rootsPackage.Syntax {
			for _, spec := range file.Imports {
				if path, unquoteError := strconv.Unquote(spec.Path.Value); unquoteError == nil {
					families |= encoderOfPath(path)
				}
			}
		}
	}
	return families
}
