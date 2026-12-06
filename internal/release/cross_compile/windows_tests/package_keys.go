package windows_tests

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/system-inc/cohere/internal/testing/verdict_store"
)

// PackageKeys is each of directories, slash paths below root, as the verdict store covers it: its path, and a digest
// of every directory of the workspace a type-check of its package with its tests could read. That is the directory
// itself and every workspace directory it imports, transitively, each by everything in it (directoryContents). An
// import is read from every Go file's import block with build constraints ignored, which names more imports than any
// one target compiles and never fewer, so a directory's key moves whenever anything its check reads moves, and
// sometimes when it doesn't, which only costs a judging. An import outside the workspace, the standard library or a
// module from the module cache, is pinned by the judging's context instead (its Go version, its `GOROOT`, and the
// workspace's go.mod, go.sum, go.work and go.work.sum files). A workspace that vendors is refused (vendorRefusal),
// since its imports from outside it build from vendor/, which neither the keys nor the context hold.
func PackageKeys(root string, directories []string) ([]verdict_store.Covered, error) {
	modules, modulesError := workspaceModules(root)
	if modulesError != nil {
		return nil, modulesError
	}
	keys := packageKeys{root: root, modules: modules, read: map[string]directoryRead{}}
	covered := make([]verdict_store.Covered, 0, len(directories))
	for _, directory := range directories {
		digest, keyError := keys.closureDigest(directory)
		if keyError != nil {
			return nil, keyError
		}
		covered = append(covered, verdict_store.Covered{Path: directory, Digest: digest})
	}
	return covered, nil
}

// ModuleDirectories are the directories of every module whose source is in the workspace at root, slash separated
// and relative to root, sorted, each once: every module its go.work uses, or root's own module without one, and every
// module a directory replace in any of their go.mod files points into (workspaceModules), or the refusal of a
// workspace that vendors (vendorRefusal). It reads go.work and the go.mod files and asks whether root's vendor
// directory is there, and runs no git.
func ModuleDirectories(root string) ([]string, error) {
	modules, modulesError := workspaceModules(root)
	if modulesError != nil {
		return nil, modulesError
	}
	directories := make([]string, 0, len(modules))
	for _, module := range modules {
		directories = append(directories, module.directory)
	}
	slices.Sort(directories)
	return slices.Compact(directories), nil
}

// workspaceModule is a module whose source is in the workspace: its module path, and its directory, slash separated
// and relative to the root.
type workspaceModule struct {
	path      string
	directory string
}

// directoryRead is what one directory holds for a key: the digest of its contents (directoryContents), and the
// workspace directories its Go files import, other than itself.
type directoryRead struct {
	digest  string
	imports []string
}

// packageKeys reads the directories of the workspace at root, each once, to key its packages.
type packageKeys struct {
	root    string
	modules []workspaceModule
	read    map[string]directoryRead
}

// workspaceModules are the modules whose source is in the workspace at root, longest module path first so the first
// that holds an import path is the one go resolves it to: every module its go.work uses, or root's own module without
// one, and every module a directory replace in any of their go.mod files points into. A replace pointing outside root
// is refused, since nothing outside root is keyed. A vendor directory at root is refused too (vendorRefusal).
func workspaceModules(root string) ([]workspaceModule, error) {
	if refusal := vendorRefusal(root); refusal != nil {
		return nil, refusal
	}
	uses := []string{"."}
	workContents, workError := os.ReadFile(filepath.Join(root, "go.work"))
	switch {
	case errors.Is(workError, fs.ErrNotExist):
		// A root with no go.work is its own module alone.
	case workError != nil:
		return nil, workError
	default:
		work, parseError := modfile.ParseWork("go.work", workContents, nil)
		if parseError != nil {
			return nil, parseError
		}
		uses = uses[:0]
		for _, use := range work.Use {
			uses = append(uses, use.Path)
		}
	}
	var modules []workspaceModule
	for _, use := range uses {
		directory, insideError := insideRoot(root, filepath.Join(root, filepath.FromSlash(use)))
		if insideError != nil {
			return nil, insideError
		}
		modContents, readError := os.ReadFile(filepath.Join(root, filepath.FromSlash(directory), "go.mod"))
		if readError != nil {
			return nil, readError
		}
		// Parse, never ParseLax: every module here is a main module, whose replace directives go reads, and ParseLax
		// drops them.
		parsed, parseError := modfile.Parse("go.mod", modContents, nil)
		if parseError != nil {
			return nil, parseError
		}
		if parsed.Module == nil {
			return nil, fmt.Errorf("%s/go.mod names no module", directory)
		}
		modules = append(modules, workspaceModule{path: parsed.Module.Mod.Path, directory: directory})
		for _, replace := range parsed.Replace {
			if replace.New.Version != "" {
				continue
			}
			replaced, replacedError := insideRoot(
				root,
				filepath.Join(root, filepath.FromSlash(directory), filepath.FromSlash(replace.New.Path)),
			)
			if replacedError != nil {
				return nil, replacedError
			}
			modules = append(modules, workspaceModule{path: replace.Old.Path, directory: replaced})
		}
	}
	slices.SortStableFunc(modules, func(first workspaceModule, second workspaceModule) int {
		return len(second.path) - len(first.path)
	})
	return modules, nil
}

// vendorRefusal is an error when root holds a vendor directory, and nil when it holds none. go reads the vendor
// directory beside root's go.work, or beside its go.mod without one, and nowhere else, and at go 1.14 and later it
// builds every import from outside the workspace from there by default, with or without a vendor/modules.txt
// (cmd/go/internal/modload/init.go's setDefaultBuildMod, read in go1.27.4). No key holds those files, and the module
// files that pin such an import in the context stay as they are when one changes, so a change there would replay a
// stale pass.
// It is refused whatever the go version and whatever modules.txt says, which refuses a few trees go would not vendor
// as well, rather than keying vendor/.
func vendorRefusal(root string) error {
	vendor := filepath.Join(root, "vendor")
	information, statError := os.Stat(vendor)
	switch {
	case errors.Is(statError, fs.ErrNotExist):
		return nil
	case statError != nil:
		return statError
	case !information.IsDir():
		return nil
	}
	return fmt.Errorf(
		"%s is a vendor directory, and go builds the workspace's imports from outside it from there, from files "+
			"no key holds, so a change there would replay a stale pass: windows_tests refuses a vendored workspace",
		vendor,
	)
}

// insideRoot is absolute as a slash path relative to root, or an error when it is outside root.
func insideRoot(root string, absolute string) (string, error) {
	relative, relativeError := filepath.Rel(root, absolute)
	if relativeError != nil {
		return "", relativeError
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is outside %s, so nothing keys what a package reads there", absolute, root)
	}
	return filepath.ToSlash(relative), nil
}

// directoryOf is the workspace directory importPath names, slash separated and relative to the root, and whether it
// names one at all: an import of the standard library or of a module outside the workspace names none.
func (keys *packageKeys) directoryOf(importPath string) (string, bool) {
	for _, module := range keys.modules {
		if importPath == module.path {
			return module.directory, true
		}
		if rest, holds := strings.CutPrefix(importPath, module.path+"/"); holds {
			return path.Join(module.directory, rest), true
		}
	}
	return "", false
}

// closureDigest is the digest of directory and every workspace directory it imports, transitively, each by its slash
// path and its contents' digest, in path order.
func (keys *packageKeys) closureDigest(directory string) (string, error) {
	reached := map[string]string{}
	pending := []string{directory}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if _, seen := reached[current]; seen {
			continue
		}
		read, readError := keys.directory(current)
		if readError != nil {
			return "", readError
		}
		reached[current] = read.digest
		pending = append(pending, read.imports...)
	}
	ordered := make([]string, 0, len(reached))
	for reachedDirectory := range reached {
		ordered = append(ordered, reachedDirectory)
	}
	slices.Sort(ordered)
	digest := sha256.New()
	for _, reachedDirectory := range ordered {
		writeParts(digest, reachedDirectory, reached[reachedDirectory])
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// directory is directory read once (directoryContents).
func (keys *packageKeys) directory(directory string) (directoryRead, error) {
	if read, isRead := keys.read[directory]; isRead {
		return read, nil
	}
	read, readError := keys.directoryContents(directory)
	if readError != nil {
		return directoryRead{}, readError
	}
	keys.read[directory] = read
	return read, nil
}

// directoryContents digests everything in directory a type-check could read: each entry by its name and type, a
// subdirectory by those alone, a symbolic link by its target too, and every other entry's bytes whole, Go or not, so a
// `.s` or `.syso` file or a file a build constraint leaves out moves the key as a Go file does. A file whose name
// starts with a dot or an underscore is digested by its name and type alone, as a subdirectory is, since go/build
// ignores it, and its bytes are never read: a worktree's `.git` is such a file at the module root, and an integrate
// job's read proof refuses a test that opens it. A directory with a `//go:embed` line has its whole subtree digested
// with every file's bytes (digestSubtree), since a pattern can reach below it, an `all:` pattern embeds dot and
// underscore files, and go list refuses one that matches nothing. A directory that isn't there digests as absent, so
// an import of one keys on its absence. The imports are those of every Go file's import block go/build reads, read
// even from a file that doesn't parse whole.
func (keys *packageKeys) directoryContents(directory string) (directoryRead, error) {
	absolute := filepath.Join(keys.root, filepath.FromSlash(directory))
	entries, readError := os.ReadDir(absolute)
	if errors.Is(readError, fs.ErrNotExist) {
		return directoryRead{digest: "absent"}, nil
	}
	if readError != nil {
		return directoryRead{}, readError
	}
	digest := sha256.New()
	imported := map[string]bool{}
	embeds := false
	fileSet := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		writeParts(digest, name, entry.Type().String())
		if entry.IsDir() || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		contents, embedding, entryError := entryBytes(digest, filepath.Join(absolute, name), entry)
		if entryError != nil {
			return directoryRead{}, entryError
		}
		embeds = embeds || embedding
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		// Ignored: a file that doesn't parse whole still yields the imports read before its error, and its bytes are
		// digested above, so its package is judged again and fails on it.
		parsed, _ := parser.ParseFile(fileSet, name, contents, parser.ImportsOnly)
		if parsed == nil {
			continue
		}
		for _, spec := range parsed.Imports {
			importPath, unquoteError := strconv.Unquote(spec.Path.Value)
			if unquoteError != nil {
				continue
			}
			if importedDirectory, inWorkspace := keys.directoryOf(importPath); inWorkspace &&
				importedDirectory != directory {
				imported[importedDirectory] = true
			}
		}
	}
	if embeds {
		if subtreeError := digestSubtree(digest, absolute); subtreeError != nil {
			return directoryRead{}, subtreeError
		}
	}
	imports := make([]string, 0, len(imported))
	for importedDirectory := range imported {
		imports = append(imports, importedDirectory)
	}
	slices.Sort(imports)
	return directoryRead{digest: hex.EncodeToString(digest.Sum(nil)), imports: imports}, nil
}

// entryBytes digests one entry that isn't a directory into digest and returns its bytes, and whether it holds a
// `//go:embed` line: a symbolic link by its target and, when the target can be read, the target's bytes, and any other
// entry by its bytes. A link whose target can't be read digests as unreadable, the state go list would meet too.
func entryBytes(digest hash.Hash, file string, entry fs.DirEntry) ([]byte, bool, error) {
	if entry.Type()&fs.ModeSymlink != 0 {
		target, linkError := os.Readlink(file)
		if linkError != nil {
			return nil, false, linkError
		}
		writeParts(digest, target)
	}
	contents, readError := os.ReadFile(file)
	if readError != nil {
		if entry.Type()&fs.ModeSymlink != 0 {
			writeParts(digest, "unreadable")
			return nil, false, nil
		}
		return nil, false, readError
	}
	sum := sha256.Sum256(contents)
	writeParts(digest, string(sum[:]))
	return contents, bytes.Contains(contents, []byte("//go:embed")), nil
}

// digestSubtree digests every entry below directory into digest, by its slash path below directory, its type and, for
// an entry that isn't a directory, its bytes (entryBytes), never following a symbolic link. A file whose name starts
// with a dot or an underscore is read too, since an `all:` pattern embeds it.
func digestSubtree(digest hash.Hash, directory string) error {
	return filepath.WalkDir(directory, func(walked string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if walked == directory {
			return nil
		}
		relative, relativeError := filepath.Rel(directory, walked)
		if relativeError != nil {
			return relativeError
		}
		writeParts(digest, "below", filepath.ToSlash(relative), entry.Type().String())
		if entry.IsDir() {
			return nil
		}
		_, _, entryError := entryBytes(digest, walked, entry)
		return entryError
	})
}

// writeParts hashes each of parts prefixed by its length, so no two lists of parts hash alike.
func writeParts(digest hash.Hash, parts ...string) {
	for _, part := range parts {
		var length [8]byte
		binary.BigEndian.PutUint64(length[:], uint64(len(part)))
		// Ignored: a hash.Hash never returns an error from Write.
		_, _ = digest.Write(length[:])
		// Ignored: as above.
		_, _ = io.WriteString(digest, part)
	}
}
