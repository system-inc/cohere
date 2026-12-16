package load

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"

	copiedbuild "github.com/system-inc/cohere/internal/go_language/load/build"
)

// ToolchainReads is a test process's reads of the real Go installation, which every run of the process reads the
// installation's files through (NewSharedReadsOver): each directory's entries, each file's head and its rest past the
// head, each Go file's header, each path's links and kind, the prefetch's walk of the standard library, and each Go
// file whole as a load parses it (Held.readThrough), read once for the process rather than once a run. A test binary
// makes hundreds of runs, and every listing of every run reads about half of the standard library, so each path of the
// installation was read about 535 times a test process, 64% of go_language's test log (#s3c3fwf).
//
// Nothing a run does reaches these reads. Only a path in the installation is read here (covers), never a file the run
// holds, and what the disk says there does not change while the tests run: no test writes there, and a test that
// changes a Go installation changes a copy of its own under its temporary directory, which is no path here. Only a read
// that succeeded is kept. No real run has one: each reads through its own reads alone (NewSharedReads).
type ToolchainReads struct {
	// root is the installation's directory, cleaned, as `go env GOROOT` spells it, and reads the reads of every path
	// at or below it, which count each read of the disk in diskReads, a *atomic.Int64 by ToolchainRead.
	root      string
	reads     *SharedReads
	diskReads sync.Map

	// walks is the directories the standard library's prefetch starts a read of below each source it walks, in the
	// walk's order, a []string by source, kept once a walk read every directory (walked), and files each Go file the
	// loader parses, a *toolchainFile by path (readFile).
	walks sync.Map
	files sync.Map

	// otherRoot is the first `GOROOT` a listing reading through these reads named that is not root, nil while every
	// listing named root (listsUnder): a path spelled under another root never reaches these reads, so the test
	// process says so rather than read it once a run unseen.
	otherRoot atomic.Pointer[string]

	// digests are the sha256 of each file of the installation a key hashed, once for the process, a *toolchainDigest
	// by path (FileDigest).
	digests sync.Map

	// resolved is each path below root as written with its links resolved, empty where they could not be, a
	// string by path, and rootResolved root's, resolved once (resolveRoot): what covers decides a path is the
	// installation's by, once for the process (resolvedPath).
	resolved     sync.Map
	resolveRoot  sync.Once
	rootResolved string
}

// ToolchainRead is one read of the disk the reads of the Go installation made: what was read, of which path.
type ToolchainRead struct {
	Kind ToolchainReadKind
	Path string
}

// ToolchainReadKind is what a read of the Go installation read of a path.
type ToolchainReadKind string

// The reads ToolchainReads makes of the disk: a directory's entries, a file's head, the rest of a file past its head,
// which the first reader that reads on past the head reads and keeps for every reader after, a Go file's header, a
// path's links, whether a path is a directory, the tree of directories the standard library's prefetch walks below a
// path, and a file whole, as the loader parses it.
const (
	DirectoryRead ToolchainReadKind = "Directory"
	HeadRead      ToolchainReadKind = "Head"
	RestRead      ToolchainReadKind = "Rest"
	HeaderRead    ToolchainReadKind = "Header"
	LinksRead     ToolchainReadKind = "Links"
	KindRead      ToolchainReadKind = "Kind"
	TreeRead      ToolchainReadKind = "Tree"
	FileRead      ToolchainReadKind = "File"
)

// toolchainFile is one file of the installation whole, as the loader parses it, and kept set once a read of it
// succeeded, which every load after parses.
type toolchainFile struct {
	mutex    sync.Mutex
	contents []byte
	kept     bool
}

// NewToolchainReads is reads of the Go installation at root, which no run has read yet.
func NewToolchainReads(root string) *ToolchainReads {
	toolchain := &ToolchainReads{root: filepath.Clean(root)}
	reads := newSharedReads(runtime.Version())
	reads.ofToolchain = toolchain
	if reads.headers != nil {
		reads.headers = copiedbuild.NewToolchainHeaders(func(name string) { toolchain.counted(HeaderRead, name) })
	}
	// A directory's read under a build is kept with the build's workspace (copiedbuild.PackageReads), which no two runs
	// of a test process share, so each run keeps its own.
	reads.packageReads = nil
	toolchain.reads = reads
	return toolchain
}

// NewSharedReadsOver is NewSharedReads for a run of a test process, which reads every path of the Go installation
// through toolchain, the process's, and every other path through its own reads.
func NewSharedReadsOver(toolchain *ToolchainReads) *SharedReads {
	shared := NewSharedReads()
	shared.toolchain = toolchain
	if shared.headers != nil {
		shared.headers = copiedbuild.NewHeadersOver(toolchain.reads.headers, toolchain.covers)
	}
	return shared
}

// Root is the installation's directory, cleaned, which every path these reads hold is at or below.
func (toolchain *ToolchainReads) Root() string {
	return toolchain.root
}

// newToolchainOnlyReads is the reads of a load that shares nothing of the run, in a test process: every path of the Go
// installation read through toolchain, the process's, and every other read from the disk at each ask, as a load with
// no reads reads it. Each Go file is read through go/build, as with no reads, never through the copy's headers, so the
// load reads its directories as it does in a real run.
func newToolchainOnlyReads(toolchain *ToolchainReads) *SharedReads {
	return &SharedReads{toolchain: toolchain, passesThrough: true}
}

// covers reports whether path is the installation's, the one test every read these reads serve asks: the root or
// below it as written, clean, and still the root or below it with both their links resolved, so no `..` element, no
// link out of the installation and no directory beside it whose name starts with the root's ever reaches a file that
// can change while the tests run. A path that is not is read from the disk at every ask, as a run reads any path of
// its own.
func (toolchain *ToolchainReads) covers(path string) bool {
	if path != toolchain.root && !inside(toolchain.root, path) || filepath.Clean(path) != path {
		return false
	}
	resolved, rootResolved := toolchain.resolvedPath(path), toolchain.resolvedRoot()
	return resolved != "" && rootResolved != "" && (resolved == rootResolved || inside(rootResolved, resolved))
}

// resolvedPath is path, clean and at or below the root as written, with its links resolved, empty where they cannot
// be, kept for the process whether or not they could: a path kept unresolved is read at every ask, which costs a read
// and never serves bytes that changed. Each path below the root is resolved from its directory's resolved path, kept
// too, and one lstat of its own, resolving the whole path with filepath.EvalSymlinks only where it is a link, so the
// files of one directory resolve the directories above them once between them rather than once a file.
func (toolchain *ToolchainReads) resolvedPath(path string) string {
	if path == toolchain.root {
		return toolchain.resolvedRoot()
	}
	if stored, found := toolchain.resolved.Load(path); found {
		// Only resolvedPath stores here, and only strings, so a value of another type is never met.
		if resolved, isString := stored.(string); isString {
			return resolved
		}
	}
	resolved := ""
	if directory := toolchain.resolvedPath(filepath.Dir(path)); directory != "" {
		if fileInformation, statError := os.Lstat(
			path,
		); statError == nil && fileInformation.Mode()&fs.ModeSymlink != 0 {
			// Ignored: a link that cannot be resolved leaves the path unresolved, as a path that is not there.
			resolved, _ = filepath.EvalSymlinks(path)
		} else if statError == nil {
			resolved = filepath.Join(directory, filepath.Base(path))
		}
	}
	// Resolved before it is stored, so no read waits on another's system calls: two asking at once both resolve it, to
	// the same answer, since nothing in the tests moves a link of the installation.
	toolchain.resolved.Store(path, resolved)
	return resolved
}

// resolvedRoot is the installation's root with its links resolved, read once, and empty when they cannot be, which no
// path is below.
func (toolchain *ToolchainReads) resolvedRoot() string {
	toolchain.resolveRoot.Do(func() {
		// Ignored: a root whose links cannot be resolved leaves rootResolved empty, so covers holds no path.
		toolchain.rootResolved, _ = filepath.EvalSymlinks(toolchain.root)
	})
	return toolchain.rootResolved
}

// counted adds one read of the disk of kind at path, for nil reads none: only the toolchain's reads count theirs.
func (toolchain *ToolchainReads) counted(kind ToolchainReadKind, path string) {
	if toolchain == nil {
		return
	}
	stored, _ := toolchain.diskReads.LoadOrStore(ToolchainRead{Kind: kind, Path: path}, new(atomic.Int64))
	// Only counted stores here, and only *atomic.Int64, so a value of another type is never met.
	if count, isCount := stored.(*atomic.Int64); isCount {
		count.Add(1)
	}
}

// DiskReads is how often the reads read each path of the installation from the disk, by what they read of it: once,
// whichever runs asked, but for a read that failed, which is read again, and two asking at once before either kept it.
func (toolchain *ToolchainReads) DiskReads() map[ToolchainRead]int64 {
	reads := map[ToolchainRead]int64{}
	toolchain.diskReads.Range(func(key any, value any) bool {
		// Only counted stores here, a ToolchainRead to an *atomic.Int64, so a pair of other types is never met.
		read, isRead := key.(ToolchainRead)
		count, isCount := value.(*atomic.Int64)
		if isRead && isCount {
			reads[read] = count.Load()
		}
		return true
	})
	return reads
}

// walked is the directories the standard library's prefetch starts a read of below source, in the order its walk
// starts them, as a whole walk of the disk found them, and whether a walk was kept, never for nil reads or a source
// that is not the installation's (keepWalk).
func (toolchain *ToolchainReads) walked(source string) ([]string, bool) {
	if toolchain == nil || !toolchain.covers(source) {
		return nil, false
	}
	stored, found := toolchain.walks.Load(source)
	if !found {
		return nil, false
	}
	// Only keepWalk stores here, and only a []string, so a value of another type is never met.
	directories, isDirectories := stored.([]string)
	return directories, isDirectories
}

// keepWalk keeps directories as the prefetch's walk below source, which every listing after takes rather than walk
// the disk again (walked). The installation does not change while the tests run, so two walks kept at once found the
// same directories, and the first kept stands.
func (toolchain *ToolchainReads) keepWalk(source string, directories []string) {
	toolchain.walks.LoadOrStore(source, directories)
}

// readFile is the file at path whole, as the loader parses it, read from the disk once for the process and kept for
// every load after. Only a read that succeeded is kept, so a failed one is read again at the next ask. The bytes are
// shared with every load, so no reader may modify them (Held).
func (toolchain *ToolchainReads) readFile(path string) ([]byte, error) {
	stored, found := toolchain.files.Load(path)
	if !found {
		stored, _ = toolchain.files.LoadOrStore(path, &toolchainFile{})
	}
	file, isFile := stored.(*toolchainFile)
	if !isFile {
		// Only readFile stores here, and only a *toolchainFile, so this is never met.
		return os.ReadFile(path)
	}
	file.mutex.Lock()
	defer file.mutex.Unlock()
	if file.kept {
		return file.contents, nil
	}
	toolchain.counted(FileRead, path)
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return nil, readError
	}
	file.contents, file.kept = contents, true
	return contents, nil
}

// listsUnder notes the `GOROOT` a listing reading through these reads names, nil reads noting nothing, so a listing
// under a root spelled otherwise is told (OtherRoot).
func (toolchain *ToolchainReads) listsUnder(goRoot string) {
	if toolchain == nil || filepath.Clean(goRoot) == toolchain.root {
		return
	}
	// A copy of the root, so the one kept is the reads' own.
	named := goRoot
	toolchain.otherRoot.CompareAndSwap(nil, &named)
}

// OtherRoot is the first `GOROOT` a listing reading through these reads named other than the installation's root,
// whose paths these reads never held, and empty when every listing named the root.
func (toolchain *ToolchainReads) OtherRoot() string {
	if other := toolchain.otherRoot.Load(); other != nil {
		return *other
	}
	return ""
}
