// Package project_kind is what a project says it is, in the `project` key of its own settings file. A package of its
// own, importing nothing, so the settings file's reader, the lint configuration and the rules that judge a file by
// who imports it all name the one type, and a rule's change never reaches the reader.
package project_kind

// Kind is what a project says it is in the `project` key of its own settings file: an application, which nothing
// outside it imports, or a library, whose files other projects import. A rule that judges a file by who imports it
// reads it, since a library's importers are not all in its own program.
type Kind string

const (
	// Application is every project that declares nothing: what imports its files is all in its program.
	Application Kind = "Application"
	// Library is a project other projects import, so its own program holds only some of its importers.
	Library Kind = "Library"
)

// Kinds are the kinds a settings file may declare, in the order the schema lists them.
var Kinds = []Kind{Application, Library}
