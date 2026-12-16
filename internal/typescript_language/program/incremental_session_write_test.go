package program

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/incremental"
)

// The session's write is handed the build info alone. Upstream's Program.Emit writes the build info by itself only
// under noEmit, and emits JavaScript and declarations otherwise; routing all of that into the cache directory would
// keep the tree clean while paying for a whole emit on every writing run and leaving the cache file holding whichever
// text came last. So a composite config without noEmit, the case that emits most, hands the write exactly one text,
// and that text is a build info for this compiler.
func TestTheBuildInformationWriteIsHandedTheBuildInformationAlone(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	files := map[string]string{
		"tsconfig.json": `{"compilerOptions":{"composite":true,"declaration":true,"sourceMap":true,"strict":true},` +
			`"include":["*.ts"]}`,
		"main.ts":  "export const answer = 42;\n",
		"other.ts": "export const other = 1;\n",
	}
	for name, text := range files {
		if writeError := os.WriteFile(filepath.Join(directory, name), []byte(text), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	graph, buildError := Build(Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory})
	if buildError != nil {
		test.Fatalf("building: %v", buildError)
	}
	session := graph.NewIncrementalSession(BuildInformationStore{Directory: test.TempDir(), Binary: "test"})
	if session == nil {
		test.Fatal("NewIncrementalSession returned nil on a composite config")
	}
	session.Diagnostics(context.Background())

	var written []string
	result := incremental.EmitBuildInformation(context.Background(), session.program, func(text string) error {
		written = append(written, text)
		return nil
	})
	if result != nil && len(result.Diagnostics) != 0 {
		test.Fatalf("the build-info emit reported %d diagnostics", len(result.Diagnostics))
	}
	if len(written) != 1 {
		test.Fatalf("the write was handed %d texts, want the build info alone", len(written))
	}
	// Read back as the next run reads it, through upstream's own decoding.
	buildInformation := incremental.StoredBuildInformationReader(func() ([]byte, bool) {
		return []byte(written[0]), true
	}).ReadBuildInfo(graph.Configuration)
	if buildInformation == nil || !buildInformation.IsValidVersion() || !buildInformation.IsIncremental() {
		test.Fatalf("the text handed to the write is no incremental build info for this compiler: %.200s", written[0])
	}
}
