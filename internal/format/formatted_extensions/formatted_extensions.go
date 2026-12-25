// Package formatted_extensions is the kinds of file cohere formats, by extension. It links no printer, so a program
// that only asks whether cohere formats a file, as steward does of each file a change touches, isn't built again by
// every change to a printer.
package formatted_extensions

import (
	"path/filepath"
	"slices"
	"strings"
)

// extensions is every extension a printer of internal/format/native is registered for, sorted, in lower case. That
// package's TestEveryPrintersExtensionIsListed holds the two equal.
var extensions = []string{
	".a", ".cjs", ".css", ".cts", ".gql", ".graphql", ".js", ".json", ".jsonc", ".jsx", ".md", ".mjs", ".mts", ".ts",
	".tsx", ".yaml", ".yml",
}

// All is every extension cohere formats, with its dot, sorted, in lower case.
func All() []string {
	return slices.Clone(extensions)
}

// Holds is whether cohere formats a file named fileName, by its extension in any case.
func Holds(fileName string) bool {
	return slices.Contains(extensions, strings.ToLower(filepath.Ext(fileName)))
}
