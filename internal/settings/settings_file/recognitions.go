package settings_file

// ExportKind is what a recognizing module's name must be: a class or a function.
type ExportKind string

const (
	// ExportClass is a top-level class declaration.
	ExportClass ExportKind = "Class"
	// ExportFunction is a top-level function declaration.
	ExportFunction ExportKind = "Function"
)

// Recognition is one row of the table: what only one library has, and the sets a project that has it gets. A row names
// exactly one of Specifier, Marker and AliasRoot, which say how it is looked for.
type Recognition struct {
	// Library is the library's name, for the account a run gives.
	Library string

	// Specifier is the import that reaches the module, `@structure/source/services/network/NetworkService`, resolved
	// through the project's tsconfig `paths`, its first segment the alias the account names.
	Specifier string

	// Marker is the module looked for in the project's own directory instead, a slash path from it,
	// `source/capabilities/Capability.ts`: the library is the project, a checkout of the library's own repository,
	// which keeps no tsconfig to reach itself through.
	Marker string

	// Directories are slash paths from the project's directory that a Marker row also needs to be directories there.
	Directories []string

	// AliasRoot is an alias, `@nexus-project`, that the enclosing project's tsconfig, the run's own, maps onto a nested
	// repository's root, as `<AliasRoot>/*` to a target that resolves there: the repository is the code the alias
	// names. Only a nested repository the run loads is asked (Detection.EnclosingDirectory).
	AliasRoot string

	// Export and Kind are what the module, reached by Specifier or found at Marker, declares and exports at its top
	// level. An AliasRoot row reads no module and names neither.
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

// Recognitions are tried in order, and the first that matches gives the project its sets (#v0bpjbt): a Specifier row
// when the project's `paths` reach its module, exporting its name as its kind, a Marker row when its marker exports
// the name and every directory is there, an AliasRoot row when the enclosing project's tsconfig maps the alias onto the
// project. The table
// is cohere's, beside the sets it ships, since a library carries none of its linter's configuration.
//
// The rows that recognize a library's own repository come first (#c8hbhd2): such a repository is judged by its own
// set, though its tree may hold what a project on another library reaches, as Base holds nexus under libraries/. Each
// reads the project's own directory, never a library below it, so a project on a library is never taken for the
// library. Then Structure's `paths` row comes before nexus's: Structure vendors nexus, so a project on Structure
// reaches both, and Structure's row is the one that describes it.
var Recognitions = []Recognition{
	{
		// defineCapability is the function every capability nexus exports is declared through, so it moves only when
		// nexus's own shape does, and source/capabilities/Capability.ts at the root of a tree is where nexus's own
		// repository keeps it. A project on nexus reaches the same file below libraries/, through @nexus, and the
		// rows below recognize it there.
		Library: "nexus",
		Marker:  "source/capabilities/Capability.ts",
		Export:  "defineCapability",
		Kind:    ExportFunction,
		Extends: []string{"cohere:system-inc/nexus"},
	},
	{
		// BaseModule is the class every Base module is declared through, at the root of Base's foundation layer, and
		// source/modules is Base's modules layer beside it. A project on Base keeps modules of its own, and reaches
		// BaseModule below libraries/ through @base, so only Base's own repository holds both at its root.
		Library:     "Base",
		Marker:      "source/foundation/module/BaseModule.ts",
		Export:      "BaseModule",
		Kind:        ExportClass,
		Directories: []string{"source/modules"},
		Extends:     []string{"cohere:system-inc/base-library"},
	},
	{
		// A Base with no foundation folder, whose BaseModule stands beside source/modules. A project vendors a Base of
		// either layout, so each has its row. source/module says less than source/foundation/module does, and a
		// stranger's framework may well keep a BaseModule there, so source/worker, which holds the runtime every Base
		// worker starts in, has to be there too.
		Library:     "Base",
		Marker:      "source/module/BaseModule.ts",
		Export:      "BaseModule",
		Kind:        ExportClass,
		Directories: []string{"source/modules", "source/worker"},
		Extends:     []string{"cohere:system-inc/base-library"},
	},
	{
		// NetworkService is the class every Structure page reads the network through, and
		// source/services/network/NetworkService.ts at the root of a tree is where Structure's own repository keeps
		// it, with source/components and source/theme, Structure's components and its theme, beside it. A project on
		// Structure reaches NetworkService only below libraries/structure, through @structure, and the Structure row
		// below recognizes it there, so only Structure's own repository holds the three at its root.
		Library:     "Structure",
		Marker:      "source/services/network/NetworkService.ts",
		Export:      "NetworkService",
		Kind:        ExportClass,
		Directories: []string{"source/components", "source/theme"},
		Extends:     []string{"cohere:system-inc/structure-library"},
	},
	{
		// @nexus-project is the alias every project mounts its shared code under, libraries/nexus-project, and the
		// shared code keeps no tsconfig of its own, so the project it is checked out in names it: a nested repository
		// the run's own tsconfig maps the alias onto is that shared code. The project mapping it is never taken for it,
		// since its own detection names no enclosing project.
		Library:   "nexus-project",
		AliasRoot: "@nexus-project",
		Extends:   []string{"cohere:system-inc/nexus-project"},
	},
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
