package rule

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// FilePathFromRoot is the file's path from the project root, "/" and the path below the root with forward slashes:
// `/source/tests/Thing.test.ts`. A rule that tests a file's path for text, `/tests/`, `/node_modules/`, an owner
// folder or a settings pattern, tests this and never the absolute file name, so its verdict reads the same wherever
// the checkout sits. The findings cache replays a checkout's findings at another path (#1285), and a verdict that read
// a directory above the root would replay one location's answer at the other (#cqzwpnc).
//
// A file outside the root, a package hoisted to a node_modules above it, say, has no path from the root and reads as
// empty: every other answer names directories above the root, whose names are wherever the checkout sits, and empty
// matches no path pattern, so such a file reads the same at any location. A rule asking whether a file is an
// installed package asks the program (Program.IsSourceFileFromExternalLibrary), not the path.
//
// The root is ProjectRoot's, so a rule calling this declares ReadsCompilerOptions. A context with no Program, a
// syntax-only fixture harness's, reads its file name as already rooted at the project, which is how those harnesses
// name a fixture's file (rule_testing.Run).
func (ruleContext Context) FilePathFromRoot() string {
	if ruleContext.Program == nil {
		return PathFromRoot("/", ruleContext.SourceFile.FileName().AsString())
	}
	return PathFromRoot(ProjectRoot(ruleContext.Program), ruleContext.SourceFile.FileName().AsString())
}

// PathFromRoot is path's path from root, as FilePathFromRoot answers for a rule's own file, for code that holds a
// path and no Context: a rule's helper reading other files, a derivation over the program. The root itself reads as
// "/", and a path outside root as empty, for the reason FilePathFromRoot gives. Backslashes in either read as forward
// slashes. The two are compared byte for byte, since a program names its files from its config's directory, so a
// file below the root spells the root as the root does.
func PathFromRoot(root string, path string) string {
	if path == "" {
		return ""
	}
	directory := strings.TrimSuffix(tspath.NormalizeSlashes(root), "/")
	normalized := tspath.NormalizeSlashes(path)
	if normalized == directory || normalized == directory+"/" {
		return "/"
	}
	if below, under := strings.CutPrefix(normalized, directory+"/"); under {
		return "/" + below
	}
	return ""
}
