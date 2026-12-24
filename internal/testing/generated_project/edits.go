package generated_project

import "strings"

// The files the edits change, and those whose findings are known.
const (
	hubPath            = "source/foundation/Hub.ts"
	compassHeadingPath = "source/findings/CompassHeading.ts"
	tidePath           = "source/findings/Tide.ts"
	tideChangePath     = "source/findings/TideChange.ts"
)

// tideNarrowed is the name of the edit that takes a finding away.
const tideNarrowed = "tide-narrowed"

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
		// A type nothing names yet still moves every file that reaches this one.
		typed := Edit{Name: place.name + "-type", Files: []File{{Path: place.path,
			Text: text + "\nexport interface " + added + " {\n    readonly added: string;\n}\n"}}}
		if place.path == hubPath {
			// The hub's names a region more instead, which a switch over the regions doesn't handle.
			typed.Files[0].Text = strings.Replace(text, "'East' | 'West'", "'East' | 'West' | 'Center'", 1)
			typed.Finds = []string{compassHeadingPath}
		}
		// A comment moves no file's types.
		edits = append(edits, Edit{Name: place.name + "-comment", Files: []File{{Path: place.path,
			Text: "// A note on what this file is for.\n" + text}}}, typed)
	}
	// The two tides left are the two its switch handles, so the finding the project stands with is gone.
	return append(edits, Edit{Name: tideNarrowed, Clears: []string{tideChangePath}, Files: []File{{Path: tidePath,
		Text: strings.Replace(fixed[tidePath], " | 'Slack'", "", 1)}}})
}
