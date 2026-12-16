package program

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/incremental"
)

// writeBuildInformationProject writes files under directory and builds the tsconfig.json at its root.
func writeBuildInformationProject(test *testing.T, directory string, files map[string]string) *Graph {
	test.Helper()
	for name, text := range files {
		path := filepath.Join(directory, name)
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte(text), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	graph, buildError := Build(Options{ConfigurationFileName: "tsconfig.json", CurrentDirectory: directory})
	if buildError != nil {
		test.Fatalf("building: %v", buildError)
	}
	return graph
}

// checkAndKeep runs a session over graph in store and writes its build info, failing the test when there is none.
func checkAndKeep(test *testing.T, graph *Graph, store BuildInformationStore) {
	test.Helper()
	session := graph.NewIncrementalSession(store)
	if session == nil {
		test.Fatal("NewIncrementalSession returned nil on an incremental config")
	}
	session.Diagnostics(context.Background())
	if diagnostics := session.Write(context.Background()); len(diagnostics) != 0 {
		test.Fatalf("writing the build info reported %d diagnostics", len(diagnostics))
	}
}

const incrementalStoreConfiguration = `{"compilerOptions":{"incremental":true,"noEmit":true,"strict":true},` +
	`"include":["*.ts"]}`

// sharedBuildInformationConfiguration is a config in a folder beside another's, both naming one build-info path above
// them.
const sharedBuildInformationConfiguration = `{"compilerOptions":{"incremental":true,"noEmit":true,"strict":true,` +
	`"tsBuildInfoFile":"../shared/x.tsbuildinfo"},"include":["*.ts"]}`

// A build info another cohere wrote is never read: the compiler's own version check compares a constant every build
// shares, so only the name can tell two binaries' texts apart, and a new binary starts cold.
func TestABuildInformationAnotherBinaryWroteIsNeverRead(test *testing.T) {
	test.Parallel()
	graph := writeBuildInformationProject(test, test.TempDir(), map[string]string{
		"tsconfig.json": incrementalStoreConfiguration,
		"main.ts":       "export const answer = 42;\n",
	})
	directory := test.TempDir()
	written := BuildInformationStore{Directory: directory, Binary: "cohere 0.2.785"}
	checkAndKeep(test, graph, written)
	if _, statError := os.Stat(written.File(graph)); statError != nil {
		test.Fatalf("the writing binary kept no build info, so the read below proves nothing: %v", statError)
	}

	upgraded := BuildInformationStore{Directory: directory, Binary: "cohere 0.2.806"}
	if upgraded.File(graph) == written.File(graph) {
		test.Fatalf("two binaries keep one build info, %s, so the new one reads the old one's verdicts",
			written.File(graph))
	}
	if _, statError := os.Stat(upgraded.File(graph)); !os.IsNotExist(statError) {
		test.Errorf("the upgraded binary finds a build info it never wrote (stat: %v)", statError)
	}
}

// The names inside a build info are read against the config's build-info path as it is now, so a config whose
// tsBuildInfoFile moved reads none of the build info kept under the old one.
func TestABuildInformationIsKeyedByTheConfigsBuildInformationPath(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	before := writeBuildInformationProject(test, directory, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"incremental":true,"noEmit":true,` +
			`"tsBuildInfoFile":"./one/x.tsbuildinfo"},"include":["*.ts"]}`,
		"main.ts": "export const answer = 42;\n",
	})
	after := writeBuildInformationProject(test, directory, map[string]string{
		"tsconfig.json": `{"compilerOptions":{"incremental":true,"noEmit":true,` +
			`"tsBuildInfoFile":"./two/x.tsbuildinfo"},"include":["*.ts"]}`,
	})
	store := BuildInformationStore{Directory: test.TempDir(), Binary: "test"}
	if store.File(before) == store.File(after) {
		test.Errorf("moving tsBuildInfoFile keeps one build info, %s, whose names are then read against the new "+
			"folder", store.File(before))
	}
}

// Two configs whose runs share a cache directory each keep their own build info: after the other's run writes, each
// still reads back a build info that names its own files, not the other's. Both name one tsBuildInfoFile, so only
// the config's own path tells their build infos apart.
func TestTwoConfigsInOneCacheDirectoryKeepTheirOwnBuildInformation(test *testing.T) {
	test.Parallel()
	parent := test.TempDir()
	first := writeBuildInformationProject(test, filepath.Join(parent, "first"), map[string]string{
		"tsconfig.json": sharedBuildInformationConfiguration,
		"first.ts":      "export const first = 1;\n",
	})
	second := writeBuildInformationProject(test, filepath.Join(parent, "second"), map[string]string{
		"tsconfig.json": sharedBuildInformationConfiguration,
		"second.ts":     "export const second = 2;\n",
	})
	if first.Configuration.GetBuildInfoFileName() != second.Configuration.GetBuildInfoFileName() {
		test.Fatal("the two configs name different build-info paths, so this cannot show the config path keys them")
	}
	store := BuildInformationStore{Directory: test.TempDir(), Binary: "test"}
	checkAndKeep(test, first, store)
	checkAndKeep(test, second, store)

	for _, kept := range []struct {
		graph *Graph
		own   string
		other string
	}{{first, "first.ts", "second.ts"}, {second, "second.ts", "first.ts"}} {
		buildInformation := incremental.StoredBuildInformationReader(func() ([]byte, bool) {
			text, readError := os.ReadFile(store.File(kept.graph))
			return text, readError == nil
		}).ReadBuildInfo(kept.graph.Configuration)
		if buildInformation == nil {
			test.Fatalf("the config holding %s kept no build info it can read", kept.own)
		}
		names := ""
		for _, name := range buildInformation.FileNames {
			names += string(name) + " "
		}
		if !strings.Contains(names, kept.own) || strings.Contains(names, kept.other) {
			test.Errorf("the build info of the config holding %s names %s", kept.own, names)
		}
	}
}
