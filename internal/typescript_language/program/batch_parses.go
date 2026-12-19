package program

import (
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/zeebo/xxh3"
)

// BatchParses is one parse of each project file a batch reads from disk, shared by every program the batch builds
// (Options.BatchParses, over Options.Batch). Every record's program parses the same thousands of files, and 53% of a
// build in the profile on #g6fdvd4 is the memory those parse trees take.
//
// # Why sharing a parsed project file is safe
//
// A parse is a function of its key: the parse options (file name, path, and the two bits that decide whether the file
// is a module: JSX and Force), the script kind, and the text. parser.ParseSourceFile reads nothing else, so a global
// script and the same file under another moduleDetection or jsx setting are two keys and never share a tree.
//
// Nothing a program does afterward writes the file. Binding reads only the file and runs once (SourceFile.BindOnce),
// so the first program to bind a shared tree binds it for all of them. Checking clones a binder symbol before it
// writes (mergeSymbol), and keeps every other write on symbols and nodes it creates, in tables that belong to one
// checker. The loader writes to a source file only for a content-mapped one, which cohere never configures.
// typescript-go's language server shares bound project files across programs the same way (project/parsecache.go).
//
// Only files read from the batch's disk are shared. A file a record overlays is its buffer, differs per record and
// would grow this cache by one tree each, so the host parses it per program as ever. That also bounds the cache by the
// project rather than by the number of records.
type BatchParses struct {
	mutex   sync.Mutex
	entries map[batchParseKey]*batchParse
}

// batchParseKey is upstream's parse cache key (project/parsecache.go): the parse options, the script kind and a hash
// of the text.
type batchParseKey struct {
	options    ast.SourceFileParseOptions
	scriptKind core.ScriptKind
	hash       xxh3.Uint128
}

// batchParse is one key's parse, made once by whichever program asks first.
type batchParse struct {
	once sync.Once
	file *ast.SourceFile
}

// NewBatchParses returns an empty cache, for one batch.
func NewBatchParses() *BatchParses {
	return &BatchParses{entries: map[batchParseKey]*batchParse{}}
}

// Length is how many distinct parses the cache holds.
func (parses *BatchParses) Length() int {
	parses.mutex.Lock()
	defer parses.mutex.Unlock()
	return len(parses.entries)
}

// parse answers one key from the cache, parsing on first use. It reports false for a parse that produced nothing, which
// the caller loads the ordinary way.
func (parses *BatchParses) parse(options ast.SourceFileParseOptions, read *batchRead) (*ast.SourceFile, bool) {
	key := batchParseKey{
		options:    options,
		scriptKind: core.EnsureScriptKindFromFileName(options.FileName),
		hash:       read.textHash(),
	}
	parses.mutex.Lock()
	entry, found := parses.entries[key]
	if !found {
		entry = &batchParse{}
		parses.entries[key] = entry
	}
	parses.mutex.Unlock()

	entry.once.Do(func() {
		entry.file = parser.ParseSourceFile(options, read.text, key.scriptKind)
	})
	return entry.file, entry.file != nil
}
