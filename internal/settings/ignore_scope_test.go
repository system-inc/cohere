package settings

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// A scope answers whether its entries leave a path out, the question every walk that writes or reports a file asks:
// a plain glob and a brace list alike, each path read relative to the settings file's directory, a path outside it
// matching none, a directory matching only an entry that takes all below it, and the first entry that matches named.
func TestAnIgnoreScopeMatchesEachPathAsTheSettingsFileReadsIt(test *testing.T) {
	test.Parallel()
	from := filepath.Join(string(filepath.Separator), "project")
	scope := settings_file.IgnoreScope{
		File: filepath.Join(from, "Cohere.jsonc"),
		From: from,
		Entries: []settings_file.IgnoreEntry{
			{Pattern: "vendored/plain/**", Kind: settings_file.IgnoreKindThirdParty},
			{Pattern: "bench/{nbody,fasta}/**", Kind: settings_file.IgnoreKindThirdParty},
			{Pattern: "*.generated.go", Kind: settings_file.IgnoreKindGenerated},
		},
	}
	for _, row := range []struct {
		path      string
		directory bool
		want      string
	}{
		{path: "vendored/plain/plain.go", want: "vendored/plain/**"},
		{path: "bench/nbody/nbody.go", want: "bench/{nbody,fasta}/**"},
		{path: "bench/fasta/deep/fasta.go", want: "bench/{nbody,fasta}/**"},
		{path: "bench/harness/harness.go"},
		{path: "kept/kept.go"},
		{path: "model.generated.go", want: "*.generated.go"},
		{path: "bench/nbody", directory: true, want: "bench/{nbody,fasta}/**"},
		{path: "model.generated.go", directory: true},
		{path: "../outside/vendored/plain/plain.go"},
	} {
		entry, matched := scope.Matching(filepath.Join(from, filepath.FromSlash(row.path)), row.directory)
		if matched != (row.want != "") || entry.Pattern != row.want {
			test.Errorf("%s (directory %t): matched %t by %q, want %q", row.path, row.directory, matched,
				entry.Pattern, row.want)
		}
	}
	if _, matched := (settings_file.IgnoreScope{}).Matching(filepath.Join(from, "kept.go"), false); matched {
		test.Error("a scope with no entries matched a file")
	}
}
