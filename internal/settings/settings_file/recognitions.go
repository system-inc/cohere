package settings_file

// ExportKind is what a recognizing module's name must be: a class or a function.
type ExportKind string

const (
	// ExportClass is a top-level class declaration.
	ExportClass ExportKind = "Class"
	// ExportFunction is a top-level function declaration.
	ExportFunction ExportKind = "Function"
)

// Recognition is one row of the table: a module only one library has, the name and kind it exports, and the sets a
// project whose `paths` reach that module gets.
type Recognition struct {
	// Library is the library's name, for the account a run gives.
	Library string

	// Specifier is the import that reaches the module, `@structure/source/services/network/NetworkService`, resolved
	// through the project's tsconfig `paths`, its first segment the alias the account names.
	Specifier string

	// Export and Kind are what the module declares and exports at its top level.
	Export string
	Kind   ExportKind

	// Extends is the sets the project gets, each a `cohere:` name, applied in order as a written `extends` list is.
	Extends []string

	// Beside is the sets the project gets before Extends, each only when its package.json depends on the set's
	// package, for a library whose projects use that package some of the time and not always.
	Beside []BesideSet
}

// BesideSet is a set a row gives beside its own, and the package the project's package.json must depend on, in
// `dependencies`, `devDependencies` or `peerDependencies`, for it to apply.
type BesideSet struct {
	// Set is the set's `cohere:` name.
	Set string

	// Dependency is the package's name, as package.json lists it.
	Dependency string
}

// Recognitions are tried in order, and the first whose module the project's `paths` reach, exporting its name as its
// kind, gives the project its sets (#v0bpjbt). The table is cohere's, beside the sets it ships, since a library
// carries none of its linter's configuration. Structure comes before nexus: Structure vendors nexus, so a project on
// Structure reaches both, and Structure's row is the one that describes it.
var Recognitions = []Recognition{
	{
		// NetworkService is the class every Structure page reads the network through, and the one Structure's own
		// rules point a page to (structure/network-no-direct-fetch), so it is as old and as settled as Structure's
		// contract with a page, and no other library has a class of that name at that path.
		Library:   "Structure",
		Specifier: "@structure/source/services/network/NetworkService",
		Export:    "NetworkService",
		Kind:      ExportClass,
		Extends:   []string{"cohere:react", "cohere:next", "cohere:tailwind", "cohere:system-inc/structure"},
	},
	{
		// defineCapability is the function every capability nexus exports is declared through, so it moves only when
		// nexus's own shape does, and a stranger's @nexus alias has no reason to reach a function of that name there.
		// A project on Base writes React only some of the time, its email templates among them, so cohere:react
		// applies beside Base's set only to a project whose package.json depends on react.
		Library:   "nexus",
		Specifier: "@nexus/source/capabilities/Capability",
		Export:    "defineCapability",
		Kind:      ExportFunction,
		Extends:   []string{"cohere:system-inc/base"},
		Beside:    []BesideSet{{Set: "cohere:react", Dependency: "react"}},
	},
}
