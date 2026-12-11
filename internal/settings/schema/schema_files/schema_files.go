// Package schema_files names the files the settings schema's generator writes. A package of its own, importing
// nothing, so steward's generator owns the files by these names without linking the schema's builder, which reaches
// every rule, and a change to a rule never rebuilds steward.
package schema_files

// The files schema.Build makes, relative to the module root.
const (
	Project   = "schema/Cohere.schema.json"
	Nexus     = "schema/NexusCohere.schema.json"
	Reference = "schema/Cohere.md"
)

// Paths are every file schema.Build makes, sorted, as a generator owns them.
var Paths = []string{Reference, Project, Nexus}
