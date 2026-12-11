package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/git_tree"
	"golang.org/x/mod/module"
)

// modulePins is each module version a judged go.sum pins, by module path and version, true when it pins the module's
// whole source and false when it pins its go.mod alone (a `/go.mod` line).
type modulePins map[string]map[string]bool

// judgedModulePins reads every go.sum and go.work.sum of the tree reader judges by content, at root: the module
// versions its go child may read from the module cache, which those files pin by hash. A submodule whose gitlink
// reader judges is judged whole, so every go.sum and go.work.sum it holds at its pinned commit is read too, listed and
// read from the submodule's own repository, since the tree lists nothing inside one:
// `libraries/typescript_go/tsc/go.sum` pins what go.work's ./libraries/typescript_go/tsc requires.
func judgedModulePins(root string, listing *treeListing, reader whole_tree_readers.Reader) (modulePins, error) {
	pins := modulePins{}
	for _, entryPath := range slices.Sorted(maps.Keys(listing.objects)) {
		if _, isJudged := reader.JudgedBy(entryPath); !isJudged {
			continue
		}
		if listing.modes[entryPath] == git_tree.ModeGitlink {
			if submoduleError := pins.readSubmodule(filepath.Join(root, filepath.FromSlash(entryPath)),
				listing.objects[entryPath]); submoduleError != nil {
				return nil, fmt.Errorf("reading the go.sum files of the submodule %s: %w", entryPath, submoduleError)
			}
			continue
		}
		if !isSumFile(entryPath) {
			continue
		}
		contents, readError := os.ReadFile(filepath.Join(root, filepath.FromSlash(entryPath)))
		if readError != nil {
			return nil, readError
		}
		pins.read(contents)
	}
	return pins, nil
}

// isSumFile reports whether entryPath names a go.sum or a go.work.sum.
func isSumFile(entryPath string) bool {
	base := path.Base(entryPath)
	return base == "go.sum" || base == "go.work.sum"
}

// readSubmodule adds the pins of every go.sum and go.work.sum the submodule at directory holds at commit, its
// gitlink's.
func (pins modulePins) readSubmodule(directory string, commit string) error {
	listing, listError := readTreeListing(directory, commit)
	if listError != nil {
		return listError
	}
	objects := []string{}
	for entryPath, object := range listing.objects {
		if isSumFile(entryPath) {
			objects = append(objects, object)
		}
	}
	contents, readError := listing.readObjects(directory, objects)
	if readError != nil {
		return readError
	}
	for _, object := range objects {
		pins.read(contents[object])
	}
	return nil
}

// read adds the pins of one go.sum's contents: each `<module> <version>[/go.mod] <hash>` line.
func (pins modulePins) read(contents []byte) {
	for line := range strings.SplitSeq(string(contents), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		version, goModOnly := strings.CutSuffix(fields[1], "/go.mod")
		if pins[fields[0]] == nil {
			pins[fields[0]] = map[string]bool{}
		}
		pins[fields[0]][version] = pins[fields[0]][version] || !goModOnly
	}
}

// moduleDownloadSuffixes are the files go keeps of a module version in the module cache's download cache.
var moduleDownloadSuffixes = []string{".info", ".mod", ".zip", ".ziphash", ".lock"}

// vouched is why pins don't cover relative, a slash-separated path below the module cache, empty when they do: a module
// version's extracted source, `<module>@<version>/...`, which needs its whole source pinned, or one of its download
// files, `cache/download/<module>/@v/<version><suffix>`, whose go.mod alone a `/go.mod` line pins. The cache's root
// itself is its own. A listing of a module's versions, a directory above them, or any other path there names no pinned
// version, so it is refused.
func (pins modulePins) vouched(relative string) string {
	if relative == "." {
		return ""
	}
	if download, isDownload := strings.CutPrefix(relative, "cache/download/"); isDownload {
		escapedModule, file, found := strings.Cut(download, "/@v/")
		if !found {
			return "in the module cache's download cache, naming no module version"
		}
		for _, suffix := range moduleDownloadSuffixes {
			if escapedVersion, isFile := strings.CutSuffix(file, suffix); isFile {
				return pins.pinned(escapedModule, escapedVersion, suffix == ".mod" || suffix == ".info")
			}
		}
		return "in the module cache's download cache, naming no module version"
	}
	segments := strings.Split(relative, "/")
	for index, segment := range segments {
		escapedLast, escapedVersion, found := strings.Cut(segment, "@")
		if !found {
			continue
		}
		return pins.pinned(strings.Join(append(slices.Clone(segments[:index]), escapedLast), "/"), escapedVersion,
			false)
	}
	return "in the module cache, naming no module version"
}

// onTheWayToPin reports whether relative, a slash-separated path below the module cache, is a directory strictly on the
// way down to what pins vouch for there (vouched): to `<module>@<version>`, a version whose whole source a pin holds,
// or to `cache/download/<module>/@v`, the download files of a module any pin names, each spelled as the cache escapes
// it, so `github.com/Microsoft/go-winio` is reached through `github.com/!microsoft`. A stat of one, as go's module
// lookup makes of each directory it passes, says only that a directory lies on the way to a version whose own reads
// the pins already vouch for. A pin the cache can't spell leads nowhere, so a stat on its way stays refused.
func (pins modulePins) onTheWayToPin(relative string) bool {
	for modulePath, versions := range pins {
		escapedModule, moduleError := module.EscapePath(modulePath)
		if moduleError != nil {
			continue
		}
		if strings.HasPrefix("cache/download/"+escapedModule+"/@v", relative+"/") {
			return true
		}
		for version, whole := range versions {
			escapedVersion, versionError := module.EscapeVersion(version)
			if whole && versionError == nil && strings.HasPrefix(escapedModule+"@"+escapedVersion, relative+"/") {
				return true
			}
		}
	}
	return false
}

// pinned is why pins don't pin the module version escapedModule and escapedVersion name, as the module cache spells
// them, empty when they do: its whole source, or, when goModEnough, its go.mod alone.
func (pins modulePins) pinned(escapedModule string, escapedVersion string, goModEnough bool) string {
	modulePath, moduleError := module.UnescapePath(escapedModule)
	version, versionError := module.UnescapeVersion(escapedVersion)
	if joined := errors.Join(moduleError, versionError); joined != nil {
		return "in the module cache, naming no module version: " + joined.Error()
	}
	whole, isPinned := pins[modulePath][version]
	if !isPinned || (!whole && !goModEnough) {
		return "in the module cache, of " + modulePath + "@" + version + ", which no go.sum it judges pins"
	}
	return ""
}
