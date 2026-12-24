package driver

import (
	"fmt"
	"slices"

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
	// the graph never reached a walk, and for a run the run cache does not record, unless it only fixes.
	findings *program.FindingsReuse
	// findingsReadOnly is a run that only fixes, which replays findings and records none (attachSavedFindings).
	findingsReadOnly bool
	// findingsKeyParts is the findings key's parts, recorded with the section. See runCacheSession.keyParts.
	findingsKeyParts program.RunCacheKeyParts
	// findingsMissed is why this program's files' findings were not replayed, when the findings section as a whole
	// was missing or under another key. See runCacheSession.missed.
	findingsMissed string

	// shapes is every project file's shape this run, recorded so the next computes only what changed. Nil when the
	// graph never reached a walk.
	shapes map[string]program.FileShape
	// computedShapes is how many shapes this run computed rather than carried from the table, which decides
	// whether a run nothing records writes them.
	computedShapes int

	// types is the types phase's section, what the table held and what this run records. Nil when the graph never
	// reached a walk.
	types *program.TypeDiagnosticsReuse

	// location is the project the slot's keys were taken for, and options the compiler options they hold
	// (compilerOptionsFacts), which a program built again has to have too (isKeyOf).
	location projectLocation
	options  []string
}

// keepOptionsOf keeps the compiler options of graph, the program of the project at location that the slot's keys were
// taken from. With none to be had the slot answers for no program built again.
func (caches *programCaches) keepOptionsOf(graph *program.Graph, location projectLocation) {
	caches.location = location
	// Ignored: a key was taken from the same facts, so they were there to be read, and none kept matches no program.
	caches.options, _ = compilerOptionsFacts(graph, location.Root, location.ConfigurationFileName)
}

// isKeyOf is whether the slot's keys hold for graph, a program of the same project built since: whether it read its
// compiler options from the same configs, each with the same bytes.
func (caches *programCaches) isKeyOf(graph *program.Graph) bool {
	options, optionsError := compilerOptionsFacts(graph, caches.location.Root, caches.location.ConfigurationFileName)
	return optionsError == nil && caches.options != nil && slices.Equal(options, caches.options)
}

// readParts is what the rules that keep parts kept of this program last time, read from the table when a rule first
// needs it. Only a project that turns one on pays for it. A section that can't be read is one nobody kept, said when
// the rest of the table was read.
func (caches *programCaches) readParts(invocation *cohereInvocation) *program.KeptPartsSection {
	release := invocation.readTable(caches.directory)
	defer release()
	// Ignored: the parts are read again from the files they came from, and why they were dropped was said with the
	// rest.
	table, _ := program.ReadCacheTable(
		caches.directory,
		cacheTableIdentity(invocation),
		program.CacheTableSections{Parts: true},
		caches.anchor,
	)
	return table.Parts
}

// recorded is the findings, with their key parts, and the types this program records, each nil when it has none to
// write. Shapes are the caller's to add, since a recorded run writes them whenever it has them and one nothing
// records only when it computed any.
func (caches *programCaches) recorded() (*program.LintCache, *program.TypesSection) {
	var findings *program.LintCache
	if caches.recordsFindings() {
		findings = caches.findings.Recorded()
		findings.KeyParts = caches.findingsKeyParts
	}
	var types *program.TypesSection
	if caches.types != nil {
		types = caches.types.Recorded()
	}
	return findings, types
}

// recordsFindings is whether this program's findings, and the parts rules kept beside them, are written for the next
// run. None of a run in which the checker gave up on a type are (program.FindingsReuse.IsRefused).
func (caches *programCaches) recordsFindings() bool {
	return caches.findings != nil && !caches.findingsReadOnly && !caches.findings.IsRefused()
}

// hasUnsaved is whether write would write anything: types that moved, a shape computed, or findings to record, which a
// runtime's slot holds on a recorded run and which move with every walk, as the session's always written findings do. A
// run with nothing to save has no lock to wait for, and neither has one that only read its findings or that keeps none.
func (caches *programCaches) hasUnsaved() bool {
	return caches.types != nil && !caches.types.Unchanged() || caches.computedShapes > 0 || caches.recordsFindings()
}

// write puts the types section, and the shapes when any was computed, into their files. For a run the run cache does
// not record, which carries no recording; those runs pay the table only for what changed (#hfv0ae3, hasUnsaved). And
// for every runtime's slot, in every run, since the run cache records the base program's table alone
// (attachRuntimeTypesCache). The caller holds the table's lock.
func (caches *programCaches) write(invocation *cohereInvocation) {
	table := program.NewCacheTable()
	var sections program.CacheTableSections
	table.Findings, table.Types = caches.recorded()
	sections.Findings, sections.Types = table.Findings != nil, table.Types != nil
	if caches.recordsFindings() {
		table.Parts = caches.findings.RecordedParts()
		sections.Parts = table.Parts != nil
	}
	if caches.computedShapes > 0 {
		table.Shapes = caches.shapes
		sections.Shapes = true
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
