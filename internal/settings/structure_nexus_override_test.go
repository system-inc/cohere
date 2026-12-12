package settings

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// structureHouseStyleInNexus names the structure rules Nexus follows as Structure does, so they stay on in
// Nexus's source. Every other structure rule asks for something of Structure's own, which Nexus sits below
// and cannot import.
var structureHouseStyleInNexus = map[string]bool{
	"structure/consistency-require-organized-imports": true,
}

// cohere:system-inc/structure turns its own rules off for Nexus's source, once, rather than in every project
// that vendors Structure (#qxpk88c). Read from the real embedded set: every structure rule the tier runs on a
// Structure file is either off on a Nexus file or named house style above, so a structure rule added to the
// tier later fails here until someone decides which it is.
func TestStructureRulesStayOutOfNexus(test *testing.T) {
	test.Parallel()
	directory := writeConfigs(test, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(`{"extends": "cohere:system-inc/structure"}`),
	})
	loaded, loadError := Load(filepath.Join(directory, "Cohere.ts"))
	if loadError != nil {
		test.Fatal(loadError)
	}

	structureFile := loaded.Resolve(
		filepath.Join(directory, "libraries/structure/source/services/network/NetworkService.ts"),
	)
	var structureRules []string
	for name := range structureFile.Rules {
		if strings.HasPrefix(name, "structure/") && structureFile.Enabled(name) {
			structureRules = append(structureRules, name)
		}
	}
	sort.Strings(structureRules)
	// The tier runs two dozen structure rules; a read that found almost none would pass vacuously
	if len(structureRules) < 20 {
		test.Fatalf("a Structure file runs only %d structure rules, so the tier wasn't read: %v",
			len(structureRules), structureRules)
	}
	for name := range structureHouseStyleInNexus {
		if !structureFile.Enabled(name) {
			test.Errorf("%s is named house style for Nexus, but the tier doesn't run it on Structure's own source",
				name)
		}
	}

	// Nexus where each consumer vendors it: inside Structure, and as a repository of its own
	for _, file := range []string{
		"libraries/structure/libraries/nexus/source/protocols/json-rpc/JsonRpcClient.ts",
		"libraries/nexus/source/coordination/PromiseTimeout.ts",
	} {
		nexusFile := loaded.Resolve(filepath.Join(directory, file))
		for _, name := range structureRules {
			if structureHouseStyleInNexus[name] {
				if !nexusFile.Enabled(name) {
					test.Errorf("%s: %s is house style Nexus follows, so it stays on there", file, name)
				}
				continue
			}
			if nexusFile.Enabled(name) {
				test.Errorf("%s: %s runs on Nexus's source; turn it off in structure.json's Nexus override, "+
					"or name it house style in structureHouseStyleInNexus", file, name)
			}
		}
	}
}
