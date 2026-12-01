package front_door

// projectKind is what the project at a root is, which says what checks it. Its value is what
// `COHERE_PROJECT_KIND` names (projectKindVariable); a reader sees its label.
type projectKind string

const (
	// projectKindTypeScriptProgram is the program a tsconfig defines, checked by this binary's own pipeline.
	projectKindTypeScriptProgram projectKind = "TypeScriptProgram"

	// projectKindSwiftPackage is a Swift package, checked by cohere-swift, which this binary runs and whose records
	// it renders.
	projectKindSwiftPackage projectKind = "SwiftPackage"

	// projectKindGoModule is a workspace a go.work defines or a module a go.mod does, checked by cohere-go.
	projectKindGoModule projectKind = "GoModule"

	// projectKindFolder is a repository root no TypeScript project holds, checked by this binary's format phase
	// alone: the JSON, Markdown and the rest the house formatter reads there, which no other language formats. It
	// has no marker, since discovery adds it (see addRootFormatProject).
	projectKindFolder projectKind = "Folder"
)

// label is how a reader sees the kind, in a project's heading and label and the summary's counts: the language
// its files are written in, and Formats for the root's format-only project, the word its flag, `--formats`, uses.
func (kind projectKind) label() string {
	switch kind {
	case projectKindTypeScriptProgram:
		return "TypeScript"
	case projectKindSwiftPackage:
		return "Swift"
	case projectKindGoModule:
		return "Go"
	case projectKindFolder:
		return "Formats"
	}
	return string(kind)
}

// summaryLanguage is the language a run of kind names in its `--json` summary (runSummary.Language): the words its own
// run's summary says, so a summary this run writes for a project's run that never finished says the same, and a reader
// that tells the format-only run from a project's by it, as the integrate job's report does, never counts a crashed
// format run as a project (the Go Square's should on #377).
func (kind projectKind) summaryLanguage() string {
	switch kind {
	case projectKindTypeScriptProgram:
		return typeScriptSummaryLanguage
	case projectKindSwiftPackage:
		return swiftLanguage.Name
	case projectKindGoModule:
		return goLanguage("").Name
	case projectKindFolder:
		return formatSummaryLanguage
	}
	return ""
}
