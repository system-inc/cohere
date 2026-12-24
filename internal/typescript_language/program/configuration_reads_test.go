package program

import (
	"crypto/sha256"
	"strings"
	"testing"
)

// A config's digest is of the text the build was handed. One it was handed twice with another text each time has none,
// since the options came from no one text, and so has a file that is no config of the program's.
func TestAConfigurationsDigestIsOfTheTextTheBuildRead(test *testing.T) {
	test.Parallel()
	reads := newConfigurationReads()
	reads.note("/project/tsconfig.json", "{}")
	reads.note("/project/tsconfig.json", "{}")
	reads.note("/project/base.json", "{}")
	reads.note("/project/base.json", "{ }")
	reads.note("/project/source.ts", "export {};")
	reads.finish([]string{"/project/tsconfig.json", "/project/base.json", "/project/never.json"})
	// Read by a later phase, which a build's digests are not of.
	reads.note("/project/tsconfig.json", "{ \"files\": [] }")

	graph := &Graph{configurationReads: reads}
	digest, digestError := graph.ConfigurationDigest("/project/tsconfig.json")
	if digestError != nil || digest != sha256.Sum256([]byte("{}")) {
		test.Errorf("the tsconfig's digest is %x (%v), want its text's as the build read it", digest, digestError)
	}
	if spelled, spelledError := graph.ConfigurationDigest(`\project\tsconfig.json`); spelledError != nil ||
		spelled != digest {
		test.Errorf("asked by a path with backslashes, as Windows spells one: %x (%v)", spelled, spelledError)
	}
	for path, why := range map[string]string{
		"/project/base.json":  "changed while the program was being built",
		"/project/never.json": "is no config this program read",
		"/project/source.ts":  "is no config this program read",
	} {
		if _, refusal := graph.ConfigurationDigest(path); refusal == nil || !strings.Contains(refusal.Error(), why) {
			test.Errorf("%s: %v, want an error saying it %s", path, refusal, why)
		}
	}
	if _, refusal := (&Graph{}).ConfigurationDigest("/project/tsconfig.json"); refusal == nil {
		test.Error("a graph that kept no record of its configs answered for one")
	}
}
