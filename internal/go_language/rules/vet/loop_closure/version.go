package loop_closure

import (
	"go/ast"
	"go/version"
	"strings"

	"github.com/system-inc/cohere/internal/go_language/rule"
)

// perIterationVersion is the Go version from which each iteration of a loop declares its own variables
// (go.dev/issue/60078), x/tools' versions.Go1_22.
const perIterationVersion = "go1.22"

// fileGoVersion is the Go version file is read at, and whether it is known, x/tools' analyzerutil.FileGoVersion. It is
// unknown where the type checker recorded no valid version for the file: one it was never handed, which it records
// nothing for, or one recorded empty, as a type check given no Config.GoVersion records, which cohere's loader never
// gives a package of a module or of none (load's languageVersion). A file of unknown version is not known to share one
// variable across iterations, so it is not judged.
func fileGoVersion(context *rule.Context, file *ast.File) (string, bool) {
	fileVersion := context.TypeInformation.FileVersions[file]
	if !version.IsValid(fileVersion) {
		return "", false
	}
	// A bootstrap package must build with the bootstrap toolchain, so its files use no Go newer than that, whatever
	// their module says. Its tests are not built by the bootstrap, and some rely on being judged at their own version.
	// The file is named as it is on disk, not as a `//line` directive renames it, as the original's token.File.Name.
	if bootstrapPackages[context.Package.Path()] &&
		!strings.HasSuffix(context.FileSet.PositionFor(file.Pos(), false).Filename, "_test.go") {
		fileVersion = bootstrapVersion
	}
	return fileVersion, true
}

// versionBefore reports whether the language version of goVersion, a valid version, is older than release's, x/tools'
// versions.Before, which go/version's Lang and Compare answer the same way for a valid version.
func versionBefore(goVersion string, release string) bool {
	return version.Compare(version.Lang(goVersion), version.Lang(release)) < 0
}
