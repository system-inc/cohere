package program

import (
	"crypto/sha256"
	"fmt"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/tsoptions"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// ConfigurationDigest is the digest of the config at path as this program read it: its tsconfig, a file that one
// extends, or either of a project it references. It is an error for a file the program read none of, and for one that
// changed while the program was being built, since then no one text is what its options came from.
func (graph *Graph) ConfigurationDigest(path string) ([sha256.Size]byte, error) {
	if graph.configurationReads == nil {
		return [sha256.Size]byte{}, fmt.Errorf("%s: this program kept no record of the configs it read", path)
	}
	// The compiler asks by its own spelling, slashes on every platform, and a caller may have a path of the platform's.
	asked := tspath.NormalizePath(path)
	if graph.configurationReads.moved[asked] {
		return [sha256.Size]byte{}, fmt.Errorf("%s changed while the program was being built", path)
	}
	digest, isRead := graph.configurationReads.digests[asked]
	if !isRead {
		return [sha256.Size]byte{}, fmt.Errorf("%s is no config this program read", path)
	}
	return digest, nil
}

// configurationFiles is the path of each config the options of a program came from: configuration's own, configured by
// the file at path, and that of every project it references, at any depth.
func configurationFiles(
	path string,
	configuration *tsoptions.ParsedCommandLine,
	references func(each func(
		path tspath.PathKey,
		referenced *tsoptions.ParsedCommandLine,
		parent *tsoptions.ParsedCommandLine,
		index int,
	) bool) bool,
) []string {
	paths := []string{path}
	for _, extended := range configuration.ExtendedSourceFiles() {
		paths = append(paths, extended.AsString())
	}
	references(func(
		_ tspath.PathKey,
		referenced *tsoptions.ParsedCommandLine,
		_ *tsoptions.ParsedCommandLine,
		_ int,
	) bool {
		if referenced != nil {
			paths = append(paths, referenced.ConfigName().AsString())
			for _, extended := range referenced.ExtendedSourceFiles() {
				paths = append(paths, extended.AsString())
			}
		}
		return true
	})
	slices.Sort(paths)
	return slices.Compact(paths)
}
