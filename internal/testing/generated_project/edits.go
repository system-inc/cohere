package generated_project

import (
	_ "embed" // for go:embed
	"strings"
)

// addedText is the file the edit `getter-added` adds.
//
//go:embed added.txtar
var addedText []byte

// The files the edits change, and those whose findings are known.
const (
	hubPath         = "source/foundation/Hub.ts"
	glowCopyPath    = "source/findings/GlowCopy.ts"
	tallyGaugePath  = "source/findings/TallyGauge.ts"
	tallyCopyPath   = "source/findings/TallyCopy.ts"
	glimmerCopyPath = "source/findings/GlimmerCopy.ts"
)

// editedPlace is a file two edits are made to, a comment and a type, and what they are named for.
type editedPlace struct {
	name string
	path string
}

// editedPlaces are the files whose reach is known.
var editedPlaces = []editedPlace{
	{name: "hub", path: hubPath},
	{name: "middle", path: middlePath + ".ts"},
	{name: "leaf", path: leafPath + ".ts"},
}

// editsOf is every named edit, over the fixed files' texts by path. It leaves an edited file well formatted, so a
// run's formatting finds nothing.
func editsOf(fixed map[string]string) []Edit {
	var edits []Edit
	for _, place := range editedPlaces {
		text := fixed[place.path]
		added := strings.ToUpper(place.name[:1]) + place.name[1:] + "AddedInterface"
		edits = append(edits,
			// A comment moves no file's types.
			Edit{Name: place.name + "-comment", Files: []File{{Path: place.path,
				Text: "// A note on what this file is for.\n" + text}}},
			// A type nothing names yet still moves every file that reaches this one.
			Edit{Name: place.name + "-type", Files: []File{{Path: place.path,
				Text: text + "\nexport interface " + added + " {\n    readonly added: string;\n}\n"}}},
		)
	}
	// Nothing imports the file, so a copy elsewhere is reported though nothing it can see has moved.
	getterAdded := Edit{Name: "getter-added", Finds: []string{glimmerCopyPath}}
	for path, text := range filesOf(addedText) {
		getterAdded.Files = append(getterAdded.Files, File{Path: path, Text: text})
	}
	// The class now fits the interface its value already reached, so a copy that never imports it is reported.
	memberRetyped := Edit{Name: "member-retyped", Finds: []string{tallyCopyPath}, Files: []File{{Path: tallyGaugePath,
		Text: strings.NewReplacer(
			"readonly span: string = 'wide';", "readonly span: number = 12;",
			"return this.span.length;", "return this.span;").Replace(fixed[tallyGaugePath])}}}
	return append(edits, getterAdded, memberRetyped)
}
