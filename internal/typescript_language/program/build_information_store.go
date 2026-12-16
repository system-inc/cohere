package program

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
)

// BuildInformationStore is where an incremental session keeps its build info, and which cohere checks against it. The
// zero store is none: a session needs both, and without them the type check runs the full pass.
type BuildInformationStore struct {
	// Directory is cohere's cache directory for the project, never a folder of the project's own.
	Directory string

	// Binary identifies the cohere doing the checking, as the run cache's key does (RunCacheKeyParts.Binary). The text
	// says which compiler wrote it only by typescript-go's version, which is a constant every build of cohere shares,
	// so a build info another cohere wrote would hand its checker's verdicts to this one for every file whose text has
	// not moved. Kept in the file's name, a new binary reads nothing and starts cold.
	Binary string
}

// File is where graph's build info is kept: a name hashed from everything the text depends on beyond the files it
// names, each part apart. The binary, as Binary says. The tsconfig's path, so two configs whose runs share a cache
// directory never read each other's. And the config's own build-info path, since the file names inside are relative
// to it and read against wherever it points now: an edit to outDir, rootDir or tsBuildInfoFile would otherwise read
// the old names against a new folder. Empty when the store is none.
func (store BuildInformationStore) File(graph *Graph) string {
	if store.Directory == "" || store.Binary == "" {
		return ""
	}
	hash := sha256.New()
	for _, part := range []string{
		store.Binary,
		graph.Configuration.ConfigFileName().AsString(),
		graph.Configuration.GetBuildInfoFileName().AsString(),
	} {
		hash.Write([]byte(part))
		hash.Write([]byte{0})
	}
	return filepath.Join(store.Directory, "typescript-"+hex.EncodeToString(hash.Sum(nil)[:8])+".tsbuildinfo")
}
