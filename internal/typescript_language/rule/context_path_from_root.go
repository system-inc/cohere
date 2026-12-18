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
	return PathFromRoot(ruleContext.ProjectRoot(), ruleContext.SourceFile.FileName().AsString())
}

// ProjectRoot is the project root a rule measures paths from: rule.ProjectRoot's, so a rule calling this declares
// ReadsCompilerOptions. A context with no Program, a syntax-only fixture harness's, names a fixture's file as already
// rooted at the project (rule_testing.Run), so its root is the root of the file's own name, "/" or a drive's `C:/`. A
// rule that measures another path from the root, an import's target say, reads it here and hands it to PathFromRoot
// or RelativePathFromRoot, never tests its text.
func (ruleContext Context) ProjectRoot() string {
	if ruleContext.Program == nil {
		fileName := tspath.NormalizeSlashes(ruleContext.SourceFile.FileName().AsString())
		return fileName[:tspath.GetRootLength(fileName)]
	}
	return ProjectRoot(ruleContext.Program)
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

// RelativePathFromRoot is path from root as the folders between them, with forward slashes and no leading slash:
// `source/Thing.ts` below the root, `.` for the root itself, and `../x/internal/Y` for a path the root's parent holds.
// Where PathFromRoot reads a path outside the root as empty, this keeps the climb out, for a rule that judges where an
// import lands even when it lands outside the project. It names no folder above the root but the ones a climb back
// down passes through, which the path itself chose, so it reads the same wherever the checkout sits (#cqzwpnc).
//
// Both are normalized first, backslashes read as forward slashes and `.` and `..` resolved. A path on another drive
// than root shares no folder with it, and reads as every climb out of root followed by the path's own folders.
func RelativePathFromRoot(root string, path string) string {
	rootFolders := pathFolders(root)
	folders := pathFolders(path)
	shared := 0
	for shared < len(rootFolders) && shared < len(folders) && rootFolders[shared] == folders[shared] {
		shared++
	}
	relative := make([]string, 0, len(rootFolders)-shared+len(folders)-shared)
	for range rootFolders[shared:] {
		relative = append(relative, "..")
	}
	relative = append(relative, folders[shared:]...)
	if len(relative) == 0 {
		return "."
	}
	return strings.Join(relative, "/")
}

// pathFolders is a path's folders, its name last, normalized and split at its slashes, with the empty name before a
// leading slash kept so two rooted paths share it.
func pathFolders(path string) []string {
	return strings.Split(strings.TrimSuffix(tspath.NormalizePath(tspath.NormalizeSlashes(path)), "/"), "/")
}
