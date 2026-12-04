package front_door

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
)

// programExtensions are the extensions a tsconfig can put into a program at all. Anything else, a
// markdown file or a JSON file, is outside every program by construction, whatever the config says.
// Adamic's `.a` is one, since a tsconfig's "sourceExtensions" can claim it (#6mhafvb).
var programExtensions = map[string]bool{
	".ts": true, ".tsx": true, ".mts": true, ".cts": true,
	".js": true, ".jsx": true, ".mjs": true, ".cjs": true,
	source_name.AdamicExtension: true,
}

// namedPathsOutsideProgramError is the refusal for a named-path run that reached no program file,
// carrying explainNamedPathsOutsideProgram's reason.
func namedPathsOutsideProgramError(location projectLocation, names []string) error {
	return errors.New(explainNamedPathsOutsideProgram(location, names))
}

// explainNamedPathsOutsideProgram says why none of the paths named on the command line reached the
// program, one sentence per path.
//
// The walk refuses an empty file set, which is right, and used to say only "nothing to walk: the
// file set is empty". Measured on ahra: `cohere --lint modules/tasks/data/attachments/pt64fq7/score.mjs`
// printed exactly that, with nothing saying the file is left out by the tsconfig's `exclude` and
// ignored by .gitignore besides, so a reader could not tell a scratch file from a broken invocation.
// The refusal stays; it now carries the reason, with the ignore line that matched when one does,
// which is what a reader needs to change it. See ignoreSource.
func explainNamedPathsOutsideProgram(location projectLocation, names []string) string {
	configurationName := location.ConfigurationFileName
	if relative, relativePathError := filepath.Rel(
		location.Root,
		configurationName,
	); relativePathError == nil && !strings.HasPrefix(relative, "..") {
		configurationName = relative
	}
	return "nothing to check: none of the named paths is in the program. " + outsideSentences(
		location.Root,
		location.ArgumentBase,
		names,
		"is a directory holding no file the program contains, because the tsconfig at "+configurationName+
			" leaves every file in it out with its `include` and `exclude` lists",
		"is not one of the program's files, because the tsconfig at "+configurationName+
			" leaves it out with its `include` and `exclude` lists",
	)
}

// namedPathsOutsideEveryProgramError is the refusal for a run whose named paths no project discovered here owns, at a
// solution root whose tsconfig includes no file of its own, say (#sx0kc64), carrying
// explainNamedPathsOutsideEveryProgram's reason.
func namedPathsOutsideEveryProgramError(root string, argumentBase string, names []string) error {
	return errors.New("nothing to check: none of the named paths is in any program here. " +
		explainNamedPathsOutsideEveryProgram(root, argumentBase, names))
}

// explainNamedPathsOutsideEveryProgram says why each of the named paths is in no program discovered under root, one
// sentence per path, as explainNamedPathsOutsideProgram does for the one program a run builds.
func explainNamedPathsOutsideEveryProgram(root string, argumentBase string, names []string) string {
	return outsideSentences(root, argumentBase, names,
		"is a directory no program here holds, since no tsconfig at or above it is a project's",
		"is in no program here, since no tsconfig here includes it")
}

// outsideSentences is one sentence per named path saying why it is in no program: directoryReason or fileReason
// after its name, or that no tsconfig can hold a file of its kind, with the ignore line that leaves it out too when
// one does, which is what a reader needs to change it. See ignoreSource.
func outsideSentences(
	root string,
	argumentBase string,
	names []string,
	directoryReason string,
	fileReason string,
) string {
	sentences := make([]string, 0, len(names))
	for _, name := range names {
		path := name
		if !filepath.IsAbs(path) {
			path = filepath.Join(argumentBase, name)
		}
		path = filepath.Clean(path)

		var sentence string
		information, statError := os.Stat(path)
		switch {
		case statError == nil && information.IsDir():
			sentence = name + " " + directoryReason
		case !programExtensions[strings.ToLower(filepath.Ext(path))]:
			sentence = name + " is not a TypeScript or JavaScript file, so no tsconfig can put it in the program"
		default:
			sentence = name + " " + fileReason
		}

		if ignoredBy := ignoreSource(root, path); ignoredBy != "" {
			sentence += ", and git's ignore rules leave it out too (" + ignoredBy + ")"
		}
		sentences = append(sentences, sentence+".")
	}
	return strings.Join(sentences, " ")
}

// ignoreSource names the ignore file and line that exclude a path, with the pattern in backticks, or
// answers empty when nothing excludes it or the files cannot be read.
//
// Read natively, with the matcher the format walk uses (internal/gitignore), so the line named is the one
// git check-ignore would name: a nested `.gitignore` or info/exclude when one decides, or the line that
// excluded a directory above the path. Only the user's global excludes file is not read. The clause is
// part of an explanation and decides nothing.
func ignoreSource(root string, path string) string {
	relative, relativePathError := filepath.Rel(root, path)
	if relativePathError != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return ""
	}
	matcher, newGitignoreError := gitignore.New(root)
	if newGitignoreError != nil {
		return ""
	}
	information, statError := os.Lstat(path)
	ignored, source, ignoredPathError := matcher.IgnoredPath(
		filepath.ToSlash(relative),
		statError == nil && information.IsDir(),
	)
	if ignoredPathError != nil || !ignored {
		return ""
	}
	return fmt.Sprintf("%s line %d, `%s`", source.File, source.Line, source.Pattern)
}
