package rule

// ProjectKind is what a project says it is in the `project` key of its own settings file: an application, which
// nothing outside it imports, or a library, whose files other projects import. A rule that judges a file by who
// imports it reads it, since a library's importers are not all in its own program.
type ProjectKind string

const (
	// ProjectKindApplication is every project that declares nothing: what imports its files is all in its program.
	ProjectKindApplication ProjectKind = "Application"
	// ProjectKindLibrary is a project other projects import, so its own program holds only some of its importers.
	ProjectKindLibrary ProjectKind = "Library"
)

// ProjectKinds are the kinds a settings file may declare, in the order the schema lists them.
var ProjectKinds = []ProjectKind{ProjectKindApplication, ProjectKindLibrary}
