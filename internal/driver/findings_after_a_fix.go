package driver

import (
	"crypto/sha256"
	"fmt"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// handOnFindings gives the graph rebuilt after a fix rewrite what the walks of this run found of the graph it replaces,
// to replay as the next run would (FindingsReuse.After). Without it a run that fixed one file judged every other one
// again.
//
// The findings' key is worked out again from the rebuilt graph, of the configs that graph read, since a fix can move
// it. Without one nothing can be proven unchanged, so nothing is replayed or recorded from here on, and the run says
// so.
//
// Mutates: rebuilt its walks consult the findings so far
//
// Mutates: invocation the base program's slot holds the rebuilt graph's findings, which are what the run records
func handOnFindings(
	invocation *cohereInvocation,
	location projectLocation,
	replaced *program.Graph,
	rebuilt *program.Graph,
) {
	caches := invocation.baseCaches()
	if caches == nil || caches.findings == nil || replaced.FindingsReuse != caches.findings {
		return
	}
	parts, keyError := findingsCacheKey(invocation, rebuilt, location.Root, location.ConfigurationFileName)
	if keyError != nil {
		caches.findings = nil
		cacheNote(invocation, caches.directory, fmt.Sprintf("no findings cache after a fix, so every file is walked: "+
			"its key could not be read: %v", firstLine(keyError.Error())))
		return
	}
	key, saved := sha256.Sum256([]byte(parts.Key())), caches.table.Findings
	// Configs that moved it have said so already, and what it costs the next run (carryCaches).
	if caches.isKeyOf(rebuilt) && parts != caches.findingsKeyParts && (saved == nil || saved.Key != key) {
		caches.findingsMissed = "a fix moved what findings are kept under: " + parts.Changed(caches.findingsKeyParts)
	}
	caches.findingsKeyParts = parts
	caches.findings = replaced.FindingsReuse.After(key, saved)
	rebuilt.FindingsReuse = caches.findings
}
