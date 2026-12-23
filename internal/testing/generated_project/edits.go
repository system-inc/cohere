package generated_project

import "strings"

// editsOf is every named edit, over the fixed files' texts by path. It leaves an edited file well formatted, so a
// run's formatting finds nothing.
func editsOf(written map[string]string) []Edit {
	var edits []Edit
	for _, place := range []struct {
		name string
		path string
	}{{name: "hub", path: hubPath}, {name: "middle", path: middlePath + ".ts"}, {name: "leaf", path: leafPath + ".ts"}} {
		text := written[place.path]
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
	return append(edits,
		// The new file is the first to hold an accessor of this name, and nothing imports it, so a copy elsewhere is
		// reported though nothing it can see has moved.
		Edit{Name: "getter-added", Files: []File{{Path: glimmerLampPath, Text: `import type { GlimmerShapeInterface } from '@project/source/findings/GlimmerShape';

export class GlimmerLamp {
    private readonly brightness: number = 3;

    get glimmer(): string {
        return ` + "`glimmer ${this.brightness}`" + `;
    }
}

export function glimmering(): GlimmerShapeInterface {
    return new GlimmerLamp();
}
`}}, Finds: []string{glimmerCopyPath}},
		// The class now fits the interface its value already reached, so a copy that never imports it is reported.
		Edit{Name: "member-retyped", Files: []File{{Path: tallyGaugePath, Text: strings.NewReplacer(
			"readonly span: string = 'wide';", "readonly span: number = 12;",
			"return this.span.length;", "return this.span;").Replace(written[tallyGaugePath])}},
			Finds: []string{tallyCopyPath}},
	)
}
