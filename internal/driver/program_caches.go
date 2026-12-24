package driver

import (
	"crypto/sha256"
	"fmt"
	"slices"

	"github.com/system-inc/cohere/internal/cache_directory"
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

// attachFindingsCache gives this run's graph the findings cache, the run cache's second layer: when
// the run as a whole cannot be replayed, files whose bytes are unchanged replay their cacheable rules'
// findings and coverage, and only their uncacheable rules are walked. See program.FindingsReuse.
//
// Only a run being recorded gets one to record into, so what a later run replays is exactly as narrow as the run cache.
// A run that only fixes is given what such runs recorded, to read (attachSavedFindings).
//
// Mutates: graph the caller's graph is what lints and checks, so the caches it reads are attached to it here
func attachFindingsCache(invocation *cohereInvocation, graph *program.Graph, location projectLocation) {
	session := invocation.runCache
	if session == nil || graph == nil {
		return
	}
	caches := &programCaches{directory: session.directory, anchor: session.anchor, table: session.table}
	caches.keepOptionsOf(graph, location)
	if !reuseFindings(invocation, graph, location, caches) {
		return
	}
	session.caches = caches
	session.caches.findings.DeclareDesignSystem(session.recorder)

	// The types section is keyed on shapes, and so are some rules. They start from the table's, so only what changed
	// since is computed.
	graph.Shapes, _ = graph.FileShapes(session.caches.table.Shapes)
	session.caches.shapes = graph.Shapes
	if typesKey, typesCacheKeyError := typesCacheKey(
		invocation,
		graph,
		location.Root,
		location.ConfigurationFileName,
	); typesCacheKeyError == nil {
		session.caches.types = program.NewTypeDiagnosticsReuse(session.caches.table.Types, typesKey)
	}
}

// reuseFindings has graph's walk replay the findings in caches' table that this run can prove still hold, and says
// whether it does: not when a key can't be had, which is noted.
//
// Mutates: graph its walk consults caches' findings
//
// Mutates: caches its findings are the table's under this run's key
func reuseFindings(
	invocation *cohereInvocation,
	graph *program.Graph,
	location projectLocation,
	caches *programCaches,
) bool {
	// Before the key, and before anything walks: a file's entry is looked up and recorded under its own settings.
	if keepSettingsFingerprintsError := keepSettingsFingerprints(
		graph,
		location,
	); keepSettingsFingerprintsError != nil {
		// Without a file's settings nothing of it can be proven unchanged, so nothing is replayed or recorded, and
		// the run says so: a findings cache that is never kept otherwise looks like one that is merely cold.
		cacheNote(invocation, caches.directory, fmt.Sprintf("no findings cache this run, so every file is walked: "+
			"its settings could not be read: %v", firstLine(keepSettingsFingerprintsError.Error())))
		return false
	}
	parts, findingsCacheKeyError := findingsCacheKey(invocation, graph, location.Root, location.ConfigurationFileName)
	if findingsCacheKeyError != nil {
		// Without a key nothing can be proven unchanged, so nothing is replayed or recorded, said as above.
		cacheNote(invocation, caches.directory, fmt.Sprintf("no findings cache this run, so every file is walked: "+
			"its key could not be read: %v", firstLine(findingsCacheKeyError.Error())))
		return false
	}
	key := sha256.Sum256([]byte(parts.Key()))
	caches.findingsKeyParts = parts
	switch previous := caches.table.Findings; {
	case previous == nil:
		caches.findingsMissed = "no findings are on record"
	case previous.Key != key:
		caches.findingsMissed = "the findings on record were taken under another key: " +
			parts.Changed(previous.KeyParts)
	}
	caches.findings = program.NewFindingsReuse(key, caches.table.Findings, caches.anchor)
	caches.findings.KeepParts(func() *program.KeptPartsSection { return caches.readParts(invocation) })
	graph.FindingsReuse = caches.findings
	// An entry recorded by a run that did not measure readiness was never measured, so a run that does must
	// miss on it rather than replay it as clean (#drbrp8c).
	if graph.Readiness != nil {
		caches.findings.MeasureReadiness()
	}
	return true
}

// movedConfiguration is why the run after one whose configs changed under it, its own formatting among the changes,
// checks every file again and may judge it again: the types are kept under no key (carryCaches), and each finding is
// kept with the settings it was judged under, which were read when the run began.
const movedConfiguration = "a tsconfig this run began with changed while it ran, or the run formatted one, so the " +
	"next run checks every file's types again and may judge each again"

// carryCaches gives the graph rebuilt after a fix rewrite the shapes of the graph it replaces, recomputed only for the
// files whose bytes the fixer changed (#891h54d).
//
// With no shapes the types section cannot replay, so a run whose fixer rewrote one file would check the whole program
// again. Shapes are keyed per file on its bytes (Graph.FileShapes), so starting from the replaced graph's recomputes
// exactly the rewritten files.
//
// A program built again reads its configs again, and one saved since the first build gives it other options than the
// ones the types are keyed on. They are kept under no key then, and it replays none (#fnxg0d6). A config this run
// formatted is such a one too, so the run after it starts colder, once. The findings' key is worked out again instead
// (handOnFindings).
//
// Mutates: rebuilt the graph the caller lints after the fix is handed the shapes the replaced graph had
//
// Mutates: caches the slot's shapes are the rebuilt graph's, which are what the run records, and its types section is
// let go when the rebuilt graph's options are others
func carryCaches(caches *programCaches, replaced *program.Graph, rebuilt *program.Graph) {
	rebuilt.GoOnFrom(replaced)
	if caches != nil && !caches.isKeyOf(rebuilt) {
		caches.types = nil
		// Said, since a config something rewrites before each run and cohere formats back costs the cache every time.
		caches.findingsMissed = movedConfiguration
	}
	// A graph the type guard checked has its shapes, and the slot has them too (keepWhenLanded).
	if replaced.Shapes == nil || rebuilt.Shapes != nil {
		return
	}
	shapes, computed := rebuilt.FileShapes(replaced.Shapes)
	rebuilt.Shapes = shapes
	// The graph has shapes only when the slot was given them with it, so a slot is here whenever they are.
	if caches != nil {
		caches.shapes = shapes
		caches.computedShapes += computed
	}
}

// attachTypesCache gives a run the run cache does not record the types section, and the shapes it is keyed
// on. A recorded run already has both from attachFindingsCache, and a run that only fixes from attachSavedFindings.
//
// Mutates: graph the caller's graph is what checks, so the shapes the types section is keyed on are set on it
//
// Mutates: invocation the types section this run records is the run's, kept for finishRunCache
func attachTypesCache(invocation *cohereInvocation, graph *program.Graph, location projectLocation) {
	if invocation.cacheOff || invocation.runCache != nil || invocation.pendingTypes != nil || graph == nil {
		return
	}
	typesKey, typesCacheKeyError := typesCacheKey(invocation, graph, location.Root, location.ConfigurationFileName)
	if typesCacheKeyError != nil {
		return
	}
	prepareCacheDirectory(invocation, location.Root)
	caches := readTypesSlot(
		invocation,
		graph,
		invocation.cacheDirectory(location.Root),
		program.NewPathAnchor(location.Root),
		typesKey,
		readsSavedFindings(invocation),
	)
	caches.keepOptionsOf(graph, location)
	invocation.pendingTypes = caches
}

// attachRuntimeTypesCache gives a runtime's program its own types section and shapes, read from the runtime's own
// directory (cache_directory.Runtime) whether or not the run cache records the run, since its session reads the base
// program's table alone. Nil under `--no-cache`, and when the key or the directory can't be had, so the runtime checks
// cold and writes nothing; either of those is noted, as a table that can't be written is, so a runtime that is cold on
// every run says why.
//
// Mutates: graph the runtime's program is what checks, so the shapes its types section is keyed on are set on it
//
// Mutates: invocation the slot is among the run's runtime slots, which finishRunCache writes after the verdict
func attachRuntimeTypesCache(
	invocation *cohereInvocation,
	graph *program.Graph,
	location projectLocation,
	runtime projectRuntime,
) *programCaches {
	if invocation.cacheOff {
		return nil
	}
	projectDirectory := invocation.cacheDirectory(location.Root)
	typesKey, typesCacheKeyError := runtimeTypesCacheKey(invocation, graph, location, runtime)
	if typesCacheKeyError != nil {
		cacheNote(invocation, projectDirectory, fmt.Sprintf(
			"the runtime %s keeps no types cache this run, so it is checked whole: its key could not be read: %v",
			runtime.spoken(), firstLine(typesCacheKeyError.Error())))
		return nil
	}
	prepareCacheDirectory(invocation, location.Root)
	directory := cache_directory.Runtime(projectDirectory, runtime.repository, runtime.runtime.Name)
	if createDirectoryError := cache_directory.Make(directory); createDirectoryError != nil {
		cacheNote(invocation, projectDirectory, fmt.Sprintf(
			"the runtime %s keeps no types cache this run, so it is checked whole: its directory could not be "+
				"made: %v", runtime.spoken(), firstLine(createDirectoryError.Error())))
		return nil
	}
	// A runtime's slot reads its findings too on a run the run cache records, the one kind that keeps them
	// (attachRuntimeFindingsCache).
	caches := readTypesSlot(
		invocation,
		graph,
		directory,
		program.NewPathAnchor(location.Root),
		typesKey,
		invocation.runCache != nil,
	)
	invocation.runtimeCaches = append(invocation.runtimeCaches, caches)
	return caches
}

// readTypesSlot is the slot of graph whose table lives in directory, its types section under key: the types section
// and the shapes it held, with graph's shapes computed from them, only what changed since. A table missing or
// unreadable reads as empty, so both start cold and are written whole; beginRunCache is where a discarded table is
// said. findings is whether the slot's findings are read with them.
//
// Mutates: graph its shapes are the slot's, which the types section is keyed on
func readTypesSlot(
	invocation *cohereInvocation,
	graph *program.Graph,
	directory string,
	anchor program.PathAnchor,
	key [sha256.Size]byte,
	findings bool,
) *programCaches {
	release := invocation.readTable(directory)
	// Ignored: a table missing or unreadable reads as empty, as the comment above says.
	table, _ := program.ReadCacheTable(
		directory,
		cacheTableIdentity(invocation),
		program.CacheTableSections{Shapes: true, Types: true, Findings: findings},
		anchor,
	)
	release()
	caches := &programCaches{
		directory: directory,
		anchor:    anchor,
		table:     table,
		types:     program.NewTypeDiagnosticsReuse(table.Types, key),
	}
	caches.shapes, caches.computedShapes = graph.FileShapes(table.Shapes)
	graph.Shapes = caches.shapes
	return caches
}

// attachRuntimeFindingsCache gives a runtime's program, graph, the findings section of its own slot, as
// attachFindingsCache gives the base program the run cache's: only for a run the run cache records, so it is exactly
// as narrow as the base's, and only once graph is configured for lint and answers RuleOffSomewhere from the base's
// files (lintRuntime), which its key holds. Its key is the base's with the runtime's own tsconfig chain and facts
// (runtimeKeyFacts), so no runtime's findings serve another's, whatever directory holds them. Nothing with no slot:
// the runtime then walks every file.
//
// Mutates: graph its findings cache is its slot's, which its walk consults and records
//
// Mutates: slot its findings section is what this run records into it
func attachRuntimeFindingsCache(
	invocation *cohereInvocation,
	graph *program.Graph,
	location projectLocation,
	runtime projectRuntime,
	slot *programCaches,
) {
	// Without the base program's own findings the settings fingerprints an entry is keyed on may never have been kept.
	// One kept with none would replay under any settings whose fingerprint could not be had either.
	if slot == nil || invocation.runCache == nil || invocation.runCache.caches == nil {
		return
	}
	parts, findingsCacheKeyError := findingsCacheKey(invocation, graph, location.Root, runtime.runtime.Configuration,
		runtimeKeyFacts(runtime)...)
	if findingsCacheKeyError != nil {
		cacheNote(invocation, slot.directory, fmt.Sprintf(
			"the runtime %s keeps no findings cache this run, so every file it lints is walked: its key could not "+
				"be read: %v", runtime.spoken(), firstLine(findingsCacheKeyError.Error())))
		return
	}
	slot.findingsKeyParts = parts
	slot.findings = program.NewFindingsReuse(sha256.Sum256([]byte(parts.Key())), slot.table.Findings, slot.anchor)
	slot.findings.DeclareDesignSystem(invocation.runCache.recorder)
	graph.FindingsReuse = slot.findings
	// An entry recorded by a run that did not measure readiness was never measured, as attachFindingsCache says.
	if graph.Readiness != nil {
		slot.findings.MeasureReadiness()
	}
}

// attachBaseShareFindingsCache gives the project's own program's walk of the rules that read other files, over the
// files runtimes lint, a findings section of its own, in the directory cache_directory.BaseShare names, keyed as the
// base program's is, since no program reads another's directory. The base program's own section holds one entry per
// file, and the fix phase's walk of every rule would replace this walk's entry for a file as this walk replaced that
// one, so neither would ever replay. Nil, so that walk is not cached, for a run the run cache does not record and
// whenever the base program has no findings cache or the key or the directory can't be had, which is noted as a
// runtime's is.
//
// Mutates: invocation the slot is among the run's slots, which finishRunCache writes after the verdict
func attachBaseShareFindingsCache(
	invocation *cohereInvocation,
	graph *program.Graph,
	location projectLocation,
) *program.FindingsReuse {
	// Without the base program's own cache the settings fingerprints its entries are keyed on were never kept.
	if invocation.runCache == nil || graph.FindingsReuse == nil {
		return nil
	}
	projectDirectory := invocation.cacheDirectory(location.Root)
	// No fact names the share: the section lives in a directory of its own, which no other program reads.
	parts, findingsCacheKeyError := findingsCacheKey(invocation, graph, location.Root, location.ConfigurationFileName)
	if findingsCacheKeyError != nil {
		cacheNote(invocation, projectDirectory, fmt.Sprintf(
			"the rules that read other files keep no findings cache this run, so every file runtimes lint is walked "+
				"for them: its key could not be read: %v", firstLine(findingsCacheKeyError.Error())))
		return nil
	}
	directory := cache_directory.BaseShare(projectDirectory)
	if createDirectoryError := cache_directory.Make(directory); createDirectoryError != nil {
		cacheNote(invocation, projectDirectory, fmt.Sprintf(
			"the rules that read other files keep no findings cache this run, so every file runtimes lint is walked "+
				"for them: its directory could not be made: %v", firstLine(createDirectoryError.Error())))
		return nil
	}
	anchor := program.NewPathAnchor(location.Root)
	release := invocation.readTable(directory)
	// Ignored: a table missing or unreadable reads as empty, as readTypesSlot's does.
	table, _ := program.ReadCacheTable(
		directory,
		cacheTableIdentity(invocation),
		program.CacheTableSections{Findings: true},
		anchor,
	)
	release()
	slot := &programCaches{directory: directory, anchor: anchor, table: table, findingsKeyParts: parts}
	slot.findings = program.NewFindingsReuse(sha256.Sum256([]byte(parts.Key())), table.Findings, anchor)
	slot.findings.DeclareDesignSystem(invocation.runCache.recorder)
	// An entry recorded by a run that did not measure readiness was never measured, as attachFindingsCache says.
	if graph.Readiness != nil {
		slot.findings.MeasureReadiness()
	}
	invocation.runtimeCaches = append(invocation.runtimeCaches, slot)
	return slot.findings
}
