package nexus

import (
	"github.com/system-inc/cohere/internal/settings/project_kind"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// TestMaterialOptions is never written in a config, as ProjectRootOptions is not: the rule takes no options and its
// decoder refuses any. It carries what the run knows of the project, its root, so only the folders inside it are
// judged, and its kind, so a single file of test support is judged only in an application.
type TestMaterialOptions struct {
	// ProjectRoot is the project's absolute root, spelled as tspath spells a file name.
	ProjectRoot string `json:"-"`
	// ProjectKind is what the project's own settings file declares, project_kind.Application when it declares
	// nothing or the run does not say.
	ProjectKind project_kind.Kind `json:"-"`
}

// decodeTestMaterialOptions takes the project root and kind from the run, for a bare severity, and refuses any
// option element as decodeProjectRootOptions does.
func decodeTestMaterialOptions(raw []byte, base rule.OptionsBase) (TestMaterialOptions, error) {
	rooted, decodeError := decodeProjectRootOptions(raw, base)
	if decodeError != nil {
		return TestMaterialOptions{}, decodeError
	}
	options := TestMaterialOptions{ProjectRoot: rooted.ProjectRoot, ProjectKind: base.ProjectKind}
	if options.ProjectKind == "" {
		options.ProjectKind = project_kind.Application
	}
	return options, nil
}
