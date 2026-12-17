package driver

import (
	"fmt"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// programCaches is one program's slot in the cache table: where its table lives, what was read from it when the run
// began, and what the run records into it. A run has one for its base program, kept on the run cache's session or,
// for a run nothing records, on the invocation (see baseCaches), and one for each runtime's program, on the
// invocation (runtimeCaches).
type programCaches struct {
	// directory is where this program's table lives, and anchor the root its paths are named relative to.
	directory string
	anchor    program.PathAnchor

	// table is what was read from directory when the run began: the findings, shapes and types sections this
	// program reuses.
	table *program.CacheTable

	// findings is the findings cache this program consults and records, the run cache's second layer. Nil when
	// the graph never reached a walk, and for a run the run cache does not record.
	findings *program.FindingsReuse
	// findingsKeyParts is the findings key's parts, recorded with the section. See runCacheSession.keyParts.
	findingsKeyParts program.RunCacheKeyParts
	// findingsMissed is why this program's files' findings were not replayed, when the findings section as a whole
	// was missing or under another key. See runCacheSession.missed.
	findingsMissed string

	// shapes is every project file's shape this run, recorded so the next computes only what changed. Nil when no
	// rule is keyed on shapes, since then nothing reads them and computing them would be waste.
	shapes map[string]program.SignatureEntry
	// shapesGraph is the graph shapes describe, the one rebuilt after a fix rewrite when there was one, kept so
	// the shapes still keyed on content can graduate after the verdict. See graduateSignatures.
	shapesGraph *program.Graph
	// computedShapes is how many shapes this run computed rather than carried from the table, which decides
	// whether a run nothing records writes them.
	computedShapes int

	// types is the types phase's section, what the table held and what this run records. Nil when the graph never
	// reached a walk.
	types *program.TypeDiagnosticsReuse
}

// hasTypes reports whether this slot carries a types section, false for a nil slot, which a run with the cache off
// has.
func (caches *programCaches) hasTypes() bool {
	return caches != nil && caches.types != nil
}

// recorded is the findings, with their key parts, and the types this program records, each nil when it has none to
// write. Shapes are the caller's to add, since a recorded run writes them whenever it has them and one nothing
// records only when it computed any.
func (caches *programCaches) recorded() (*program.LintCache, *program.TypesSection) {
	var findings *program.LintCache
	if caches.findings != nil {
		findings = caches.findings.Recorded()
		findings.KeyParts = caches.findingsKeyParts
	}
	var types *program.TypesSection
	if caches.types != nil {
		types = caches.types.Recorded()
	}
	return findings, types
}

// write puts the types section, and the shapes when any was computed, into their files, and writes nothing when
// neither moved. For a run the run cache does not record, which carries no recording; those runs pay the table
// only for what changed (#hfv0ae3). And for every runtime's slot, in every run, since the run cache records the
// base program's table alone (attachRuntimeTypesCache). The caller holds the table's lock.
func (caches *programCaches) write(invocation *cohereInvocation) {
	// A runtime's slot on a recorded run holds its findings, which move with every walk, as the session's always
	// written findings do.
	if (caches.types == nil || caches.types.Unchanged()) && caches.computedShapes == 0 && caches.findings == nil {
		return
	}
	table := program.NewCacheTable()
	var sections program.CacheTableSections
	table.Findings, table.Types = caches.recorded()
	sections.Findings, sections.Types = table.Findings != nil, table.Types != nil
	if caches.computedShapes > 0 {
		table.Signatures = caches.shapes
		sections.Signatures = true
	}
	if writeCacheTableError := program.WriteCacheTable(
		caches.directory,
		table,
		cacheTableIdentity(invocation),
		sections,
		caches.anchor,
	); writeCacheTableError != nil {
		cacheNote(
			invocation,
			caches.directory,
			fmt.Sprintf("the cache table could not be written: %v", firstLine(writeCacheTableError.Error())),
		)
	}
}
