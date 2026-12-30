package go_language

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/tools/go/packages"
	"honnef.co/go/tools/config"
)

// staticcheckConfigurationInputs is what the findings cache keys a package on beyond its own files: the
// staticcheck.conf files staticcheck's config analyzer reads for it, which ST1001 and ST1013 require. The analyzer
// reads one in the package's directory and in every directory above it up to the root of the file system, outside the
// repository too, merging what it finds, and a malformed one fails the pass. So a package's inputs are each of those
// directories' staticcheck.conf, absent or by its sha256, and an edit to any of them misses every package below it.
// Packages share their ancestors, so each directory is read once, and the inputs of all of them that start from one
// directory are made once.
type staticcheckConfigurationInputs struct {
	// clauses says where a package's files are, the run's, read once for every build's inputs.
	clauses *clauseFiles

	mutex sync.Mutex

	// directories is the input for each directory's staticcheck.conf, and chains the inputs of a package that starts
	// from a directory, its own and every one's above it.
	directories map[string]string
	chains      map[string][]string
}

// newStaticcheckConfigurationInputs reads nothing until a package asks.
func newStaticcheckConfigurationInputs(clauses *clauseFiles) *staticcheckConfigurationInputs {
	return &staticcheckConfigurationInputs{clauses: clauses, directories: map[string]string{},
		chains: map[string][]string{}}
}

// inputs is every staticcheck.conf the config analyzer would read for keyed, as cache.Keys' extraInputs hook. It
// never fails: a file it cannot read is an input saying so, which the analyzer fails on too. A package's key is made
// before any of its files is parsed, and an extra build's equals the host's only when both read the same, so its
// directories are read from its files' bytes whether or not it has been parsed since. The inputs it returns may be
// another package's too, so no caller may change them.
func (configurationInputs *staticcheckConfigurationInputs) inputs(keyed *packages.Package) ([]string, error) {
	starts := configurationInputs.clauses.configurationStarts(keyed.GoFiles, keyed.OtherFiles)
	configurationInputs.mutex.Lock()
	defer configurationInputs.mutex.Unlock()
	if len(starts) != 1 {
		return configurationInputs.readAll(starts), nil
	}
	chain, made := configurationInputs.chains[starts[0]]
	if !made {
		chain = configurationInputs.readAll(starts)
		configurationInputs.chains[starts[0]] = chain
	}
	return chain, nil
}

// readAll is the input for each directory a package starting from starts reads a staticcheck.conf in. The caller holds
// the mutex.
func (configurationInputs *staticcheckConfigurationInputs) readAll(starts []string) []string {
	var inputs []string
	for _, directory := range configurationDirectories(starts) {
		inputs = append(inputs, configurationInputs.read(directory))
	}
	return inputs
}

// read is the input for the staticcheck.conf in one directory, read once. The caller holds the mutex.
func (configurationInputs *staticcheckConfigurationInputs) read(directory string) string {
	if input, read := configurationInputs.directories[directory]; read {
		return input
	}
	input := configurationInput(directory)
	configurationInputs.directories[directory] = input
	return input
}

// configurationDirectories are starts and every directory above each, up to the root of the file system, each once,
// one start's whole chain before the next's.
func configurationDirectories(starts []string) []string {
	var directories []string
	seen := map[string]bool{}
	for _, start := range starts {
		for directory := start; !seen[directory]; directory = filepath.Dir(directory) {
			seen[directory] = true
			directories = append(directories, directory)
		}
	}
	return directories
}

// configurationInput is the staticcheck.conf in directory as the analyzer reads it: absent when there is no regular
// file of that name, which it walks past, else the sha256 of its bytes, or why it could not be read.
func configurationInput(directory string) string {
	path := filepath.Join(directory, config.ConfigName)
	prefix := config.ConfigName + " at " + directory + ": "
	information, statError := os.Stat(path)
	if errors.Is(statError, fs.ErrNotExist) || (statError == nil && !information.Mode().IsRegular()) {
		return prefix + "absent"
	}
	if statError != nil {
		return prefix + "unreadable, " + statError.Error()
	}
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return prefix + "unreadable, " + readError.Error()
	}
	digest := sha256.Sum256(contents)
	return prefix + hex.EncodeToString(digest[:])
}
