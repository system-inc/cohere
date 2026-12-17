package settings_file

// Recognized is the row that recognized a project's library, and how its module was reached.
type Recognized struct {
	Recognition Recognition

	// Pattern and Target are the tsconfig `paths` entry that led to the module, or for an AliasRoot row the enclosing
	// project's entry that maps the alias onto the project, as written: `@structure/*` and its first target. Empty for
	// a Marker row, which reads no tsconfig.
	Pattern string
	Target  string

	// Module is the file that exports the row's name, absolute, the marker itself for a Marker row, and for an
	// AliasRoot row, which reads no module, the directory the alias resolved to, the project's own: with the row, the
	// outcome the caches key on.
	Module string

	// Beside is the row's beside sets whose package the project's package.json depends on, in the row's order.
	Beside []BesideSet
}

// Extends is the sets the project gets, as a written `extends` would list them: the beside sets that applied, then
// the row's own, so the library's set applies over them.
func (recognized *Recognized) Extends() []string {
	extends := make([]string, 0, len(recognized.Beside)+len(recognized.Recognition.Extends))
	for _, beside := range recognized.Beside {
		extends = append(extends, beside.Set)
	}
	return append(extends, recognized.Recognition.Extends...)
}
