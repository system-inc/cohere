package check

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"go/types"
	"maps"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/objectpath"

	"github.com/system-inc/cohere/internal/go_language/bounded"
	"github.com/system-inc/cohere/internal/go_language/cache"
	"github.com/system-inc/cohere/internal/go_language/cgo_translation"
	"github.com/system-inc/cohere/internal/go_language/check/checker"
	"github.com/system-inc/cohere/internal/go_language/fact_resolver"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
)

// Caching is the per-package findings cache a run reads and writes: the store, what every key shares but the
// loader, which the load names, the inputs a rule reads outside its pass, or nil for none, the system cache's store
// of the standard library, or nil for none, and the digests of files the run already hashed, which the keys read
// rather than hash again (see cache.Keys), the zero value none. Under `--no-cache` it has no store, and the session
// reads and writes the system cache alone: it keys only the standard library (keyStandardLibraryApart).
type Caching struct {
	Store           *cache.Store
	Context         cache.Context
	ExtraInputs     func(*packages.Package) ([]string, error)
	StandardLibrary *StandardLibraryCaching
	Files           cache.FileDigests

	// Held is the bytes the run holds for a file, which its load parsed, and the keys hash in place of the disk's (see
	// cache.Keys), nil for a caller that holds none. Every run of cohere-go sets it, so its entries are keyed by what
	// it checked without a second read of each file (#1sxhadk), and the editor's save, whose one file is the buffer,
	// keys what it checked rather than the file the editor has not saved.
	Held func(file string) ([]byte, bool)

	// ToolchainReads, nil in every real run, are a test process's reads of the Go installation (load.ToolchainReads),
	// which every key of the session hashes each file there through, once for the process rather than once a run.
	ToolchainReads *load.ToolchainReads

	// Pool is the run's one set of slots, which every load and check of the run shares (#ckm0hsp): the session's own
	// work on every core, reading its hits, saving its misses, deciding a restore from the host, runs under its slots
	// (fanOut, typesHoldFunction). Nil, that work takes a goroutine per core of its own.
	Pool *bounded.Pool

	// CgoToolchain is the C toolchain go env reports, "CC=clang" and the rest, in load.CgoToolchainNames' order, which
	// every key holds under the cgo-translated loader (keyContextOf), as the standard library's context holds it
	// (cache.StandardLibraryContext.CgoToolchain).
	CgoToolchain []string

	// Platform is the target of the build the session is of, as Options.Platform is its run's. A package with assembly
	// that the rules run on restores nothing from a host's run on another (restoreFromHost).
	Platform rule.Platform

	// AnswersInPart names, by import path, the packages whose entry the run writes with only the answers its
	// questions computed in them, never whole, as an entry from a build before format 10 holds them: an entry a later
	// run's question can find no answer in, so that run reloads the package (see Reload). Only a test of the reload
	// sets it.
	AnswersInPart map[string]bool
}

// StandardLibraryCaching is the standard library's entries as a run keeps them (#syscache): System, the system
// cache's store, which holds each standard-library package's entry under its standard-library key in its build's
// context, and what every such key shares but the fact analyzers and the loader, which the session names. System is
// never nil: a run that keeps no system cache is given no StandardLibraryCaching. It keeps the standard library alone,
// so no standard-library package keyed apart is written to the project's store (storeFor).
type StandardLibraryCaching struct {
	System  *cache.Store
	Context cache.StandardLibraryContext

	// Toolchain is the Go version and `GOROOT` go env reports, which every standard-library dependence record's key
	// holds beside cohere-go (StandardLibraryDependenceRecordKey, #6a3kjvz).
	Toolchain string
}

// CacheCounts is what the cache did in one run, by package: every package the load reached is a hit, restored from
// the store or from the system cache, or a miss, and a miss is written, unstorable, or neither, when it had a load
// error, an action on it did not finish, or its write failed.
type CacheCounts struct {
	// On is whether the run read and wrote the store. A run without it counts nothing but FromSystemCache,
	// FactsSkipped of what it restored, and Problems.
	On bool

	// HostReadCold is why the host's session read the project's store cold this run (ReadColdWhen, #s8e6z0n), empty
	// when it did not: every package of that store is then a miss, though the store may hold it.
	HostReadCold string

	// Hit is the packages restored from an entry in the store, which nothing analyzed, and on the load from source
	// nothing parsed or type-checked unless the second key restored it (see SecondKeyHit).
	Hit int

	// FromSystemCache is the standard-library packages restored from the system cache's store under the build's
	// context's keys, which nothing analyzed, apart from Hit. Under `--no-cache` it and SystemCacheWritten are the
	// counts of a store a run can have, beside an extra build's SharedBodyHits among them.
	FromSystemCache int

	// SystemCacheWritten is the standard-library packages whose entries the run wrote to the system cache's store,
	// its misses and those it wrote through from the host's run, apart from Written.
	SystemCacheWritten int

	// SecondKeyHit is the hits restored by their second key, once their dependencies' analyses came out as before:
	// the load had checked them, since only an analysis of what is below them could say they would hit.
	SecondKeyHit int

	// Waves is how many times the run analyzed packages: at most two, the packages whose own inputs moved, and then
	// everything else that missed (see firstWave), and 0 when every package hit.
	Waves int

	// Missed is the packages checked and analyzed from source.
	Missed int

	// Written is the misses whose entry was written.
	Written int

	// SharedBodyHits is the hits the run kept, past dropShortHits, whose body was taken from the run's memo of decoded
	// bodies (decodedBodies), which the session neither read from the store at BodyAt nor decoded, of Hit and
	// FromSystemCache alike: in an extra build, those whose own record names a body the host's session or an earlier
	// build decoded, and 0 for a session with no memo. Under `--no-cache` the host's session keeps a memo still
	// (KeepForBuilds), filled by its hits in the system cache, so an extra build counts the standard library's bodies
	// it names there. A body the host never decoded counts in every build that took it after another decoded it, and
	// which build decoded it first turns on the schedule when builds run side by side.
	SharedBodyHits int

	// WrittenThrough is, in an extra build, the packages restored from the host's run whose entry the build wrote
	// under its own key once their restore had settled (writeThrough), so its next run hits them in its own store.
	// They are hits, never misses, so Written leaves them out.
	WrittenThrough int

	// Unstorable is the misses an entry cannot hold, a fact gob refuses or types export data cannot carry, which
	// therefore got no entry.
	Unstorable int

	// FactsDropped is the facts the written entries left out because nothing outside their package can name their
	// object, which has no objectpath (see encodeEntry).
	FactsDropped int

	// FactsSkipped is the restored facts whose object the package's export data does not hold (see restore), once for
	// each action that restores them: a build restores a package's facts only where a pass above it inherits them, so
	// it counts only the facts of the restores it makes (#xqbqcbt).
	FactsSkipped int

	// WriteFailed is the misses whose entry could not be written, or whose dependence record could not be written
	// beside it, the first reason among Problems.
	WriteFailed int

	// Packs are what an extra build's session did with its packs over every load of the run (#b2t9xmf), nil for any
	// other session and before the save.
	Packs *PackCounts

	// DependenceRecords are what the host's session did with block 1's dependence records under
	// `--build-dependence` (#6a3kjvz), nil for any other session.
	DependenceRecords *DependenceRecordCounts

	// Reloads is the packages the run loaded from source, though the cache held them, because a question of a fact
	// computed on demand reached one restored and no store answered it (#w7zmvat wave 3), or, in an extra build, a
	// package restored from the host's run was declined (#b2t9xmf), over every load of the run, and ReloadRounds how
	// many times the run loaded and linted again to do so. ReloadRoundsBy counts each round under each reason its
	// packages were loaded again for: missingAnswer or hostDecline.
	Reloads        int
	ReloadRounds   int
	ReloadRoundsBy map[string]int

	// Problems are what kept the cache from being read or written: keys that could not be computed, which leaves
	// every package a miss and none written, an entry that could not be encoded, and the first write that failed.
	// A problem never changes a finding.
	Problems []string
}

// CacheSession is one run's use of the findings cache, from the load to the save. The load asks it which packages it
// holds once go list has run (Restore, as a load.Restorer), so those are never parsed; Run then restores their
// findings and facts, analyzes the rest, and writes an entry for each package that missed.
type CacheSession struct {
	caching *Caching
	ruleOf  map[*analysis.Analyzer]rule.Rule
	known   *cacheAnalyzers

	// opened is set once Restore has run; keys and hits are read only after.
	opened bool
	keys   map[*packages.Package]cache.Key
	hits   map[*packages.Package]*restoredPackage

	// own is each package's own digest (cache.Keyed), which its second key starts from.
	own map[*packages.Package]cache.Key

	// files are the digests of every file the last Restore keyed (cache.Keyed's Files), for Files.
	files cache.FileDigests

	// stored is where each hit's entry is: under its key, or the key an alias led to.
	stored map[*packages.Package]cache.Key

	// aliases is the build's alias table (aliasTable), nil for a session without a store.
	aliases *aliasTable

	// secondKeyHits are the packages the second key restored.
	secondKeyHits map[*packages.Package]bool

	// earlier are the packages the first wave analyzed and saved, which the second wave restores from the entries just
	// encoded rather than analyzing them again.
	earlier map[*packages.Package]*restoredPackage

	// outputs are the output digests of the packages this run analyzed and saved; a hit's is in its entry.
	outputs map[*packages.Package]cache.Key

	// closures memoizes closureOf, and is cleared whenever outputs grow.
	closures map[*packages.Package]closureDigest

	// attempted are the misses a wave tried to save, so no miss is saved, or counted, twice.
	attempted map[*packages.Package]bool

	// knownFiles is every file of every package the load reached, for positionDependent, made once.
	knownFiles *knownFiles

	// given is the packages to analyze, as the load named them.
	given map[*packages.Package]bool

	// standardLibraryKeys are the standard-library packages' keys, by which the system cache's store holds their
	// entries (storeFor), nil when the run keeps no system cache.
	standardLibraryKeys map[*packages.Package]cache.Key

	// standardLibraryByPath are the packages of standardLibraryKeys by import path, each path's in ID order, which
	// readsOf names an answer's owner by when the session was never told of it (standardLibraryOwnerOf).
	standardLibraryByPath map[string][]*packages.Package

	// standardLibraryContext is what every standard-library key of the last Restore shared, the fact analyzers
	// named, nil before a Restore keyed any.
	standardLibraryContext *cache.StandardLibraryContext

	counts       CacheCounts
	factsSkipped atomic.Int64

	// systemCacheFailure is the first write to the system cache's store that failed, nil when none did, which is why
	// the run could not keep the system cache as it should (SystemCacheFailure), never an error or a problem of the
	// project's store: the next run computes what this one could not keep. problemsLock guards it, since a session's
	// writes run on many goroutines (systemCacheFailed).
	systemCacheFailure error

	// sharedBodyHits are this load's store hits whose body readHit took from the run's memo of decoded bodies, of
	// which save counts those still hits (SharedBodyHits).
	sharedBodyHits map[*packages.Package]bool

	// bodies is the run's memo of decoded bodies (decodedBodies) on the host's session, which KeepForBuilds makes and
	// every keepForBuilds hands to the host's run for the extra builds, nil for any other session. The session keeps it
	// too, so a host that analyzes again after a reload reads the bodies its earlier loads decoded and hands them on;
	// the run's Release empties it once the last build has run. An extra build reads the host run's (sharedBodies).
	bodies *decodedBodies

	// exportDataReads counts the export data read from the store, which the load asks only of a package something
	// that missed imports.
	exportDataReads atomic.Int64

	// problemsLock guards counts.Problems, which the load's goroutines never write but Run's may.
	problemsLock sync.Mutex

	// answering is what the resolver's questions read of the session (see cache_session_answers.go), and resolver
	// the last run's, whose answers each entry written keeps. previous are the answers of each package loaded from
	// source to answer a question, from its entry under its own key, which the run did not restore.
	answering answering
	resolver  *fact_resolver.Resolver
	previous  map[*packages.Package]entryDemand

	// bodiless is the last run's load's record of what each package checked from source declares without a body,
	// which each entry written keeps (see load.Bodiless), nil for none.
	bodiless *load.Bodiless

	// translations are the last run's load's files that import "C" (Options.Translations), which each entry written
	// places its findings by, nil for none.
	translations *cgo_translation.Translations

	// folderPackages is the last Restore's load's answer of whether each external test package's own package has files
	// in its build, which that package's key holds (keyInputs), nil for none.
	folderPackages *load.FolderPackages

	// trusted are the hits whose entry's findings and answers hold for the package as the run finds it (see
	// cache_session_reads.go), and byIdentifier every package the load reached, by ID, which a read names its owner by.
	trusted      map[*packages.Package]bool
	byIdentifier map[string]*packages.Package

	// keepsForBuilds is set on the host's session of a run with extra builds (KeepForBuilds), whose every Restore keys
	// the load, a store or none, into keptKeys, for the portable digests and the reads' owners of the entries it keeps
	// for them (keepForBuilds). written are the misses whose entry this run wrote to the store, which it reads back
	// rather than encode again, held those a session reading its store cold did not write, since the store held their
	// key already (ReadColdWhen), which the keep reads back from there as it reads a written one, and nothing else
	// counts, and buildKeys the keys a run without a store names an entry's reads' owners by (readsOf).
	keepsForBuilds bool
	keptKeys       *cache.Keyed
	written        map[*packages.Package]bool
	held           map[*packages.Package]bool
	buildKeys      map[*packages.Package]cache.Key

	// keeping is the time the host's run spent keeping its packages for the extra builds over every load: the keys a
	// run without a store computes only to keep them, and keepForBuilds.
	keeping time.Duration

	// host is the restore from the host's run of an extra build's session, nil for any other (see RestoreFromHost).
	host *hostState

	// stood are the IDs of the packages something stood in, in any load of an extra build's session, as its
	// Options.StandingBodies answered (markStood, #e4rd5dw): their findings in the standing bodies are the
	// host's, which the build's own entry must never carry, so none is written (savable, writeThrough). stoodLock
	// guards it, since the actions on a run's packages ask at once.
	stoodLock sync.Mutex
	stood     map[string]bool

	// dependence is the host's session's block 1 dependence records, under `--build-dependence`, nil for any other
	// session (KeepDependenceRecords, #6a3kjvz).
	dependence *dependenceRecords

	// packs are an extra build's packs of its stores (KeepBuildPacks), nil for any other session.
	packs *buildPacks

	// decideReadCold is what the host's session asks, once, at its first Restore, whether it reads the project's store
	// cold this run, nil once asked and for any other session (ReadColdWhen); readCold is its answer, why the session
	// reads cold, empty when it does not (readsColdFrom).
	decideReadCold func() string
	readCold       string

	// kept is set once keepForBuilds has let go of the resolver and the answer memo, and cleared by the next Restore,
	// which starts both afresh. A read of either while it is set is a problem the run reports (readAfterKeep), never
	// a quiet empty answer (#px1yxq8).
	kept atomic.Bool
}

// NewCacheSession is a session for the rules a run will run, and the report analyzers it will run beside them (see
// Options.Report), which a package's entry must hold to be restored. An analyzer the cache cannot tell from another
// leaves the cache out of the run, which reads and writes nothing then, with the reason among the counts' problems.
func NewCacheSession(caching *Caching, rules []rule.Rule, reports ...*analysis.Analyzer) *CacheSession {
	session := &CacheSession{
		caching: caching,
		ruleOf:  map[*analysis.Analyzer]rule.Rule{},
		counts:  CacheCounts{On: caching.Store != nil},
	}
	analyzers := make([]*analysis.Analyzer, 0, len(rules))
	for _, enabled := range rules {
		session.ruleOf[enabled.Analyzer] = enabled
		analyzers = append(analyzers, enabled.Analyzer)
	}
	known, knownError := newCacheAnalyzers(session.ruleOf, analyzers, reports)
	if knownError != nil {
		session.problem(knownError.Error())
		return session
	}
	session.known = known
	if caching.Store != nil {
		session.aliases = newAliasTable(caching.Store, caching.Context)
	}
	return session
}

// keyContextOf is the context the session keys a load under loader by: the run's, its build with the loader, and under
// the cgo-translated loader the C toolchain too (Caching.CgoToolchain), since every package with cgo files is then
// checked from what the cgo tool made with it, and the toolchain's flags and headers change that (#syscache). Under the
// source loader the cgo tool never runs, so the toolchain changes no key.
func (session *CacheSession) keyContextOf(loader string) cache.Context {
	return keyContextOf(session.caching.Context, session.caching.CgoToolchain, loader)
}

// keyInputs is the extra inputs the session keys a package by: Caching.ExtraInputs', and for an external test package
// whether the package it tests has files in this build, from the load's own table (load.FolderPackages, #zmryat5). A
// rule that judges folders reports the folder from the external tests only when that package has none, so their
// findings read the bit, and an entry keyed without it would restore a finding gone stale once the folder's package
// lost its last file or gained its first. The bit is in the portable part too, as every extra input is (see
// cache.Keys): an extra build whose bit differs from the host's has other findings there, and must never restore the
// external tests' findings from the host's run.
func (session *CacheSession) keyInputs() func(*packages.Package) ([]string, error) {
	extraInputs, folderPackages := session.caching.ExtraInputs, session.folderPackages
	return func(keyed *packages.Package) ([]string, error) {
		var inputs []string
		if extraInputs != nil {
			read, readError := extraInputs(keyed)
			if readError != nil {
				return nil, readError
			}
			inputs = read
		}
		if hasFiles, external := folderPackages.HasFiles(keyed.ID); external {
			inputs = append(slices.Clone(inputs), "folder package has files: "+strconv.FormatBool(hasFiles))
		}
		return inputs, nil
	}
}

// keyContextOf is the context a session whose Caching holds context and cgoToolchain keys a load under loader by
// (CacheSession.keyContextOf), for one who names a build's pack before that session is made (ProjectPackPlace).
func keyContextOf(context cache.Context, cgoToolchain []string, loader string) cache.Context {
	keyContext := context
	keyContext.Build = append(slices.Clone(keyContext.Build), "loader="+loader)
	if loader == load.LoaderCgoTranslated {
		keyContext.Build = append(keyContext.Build, cgoToolchain...)
	}
	return keyContext
}

// keyStandardLibraryApart keys each standard-library package by its standard-library key in a session that keeps a
// system cache, the key the system cache's store holds its entry under (storeFor), so every project on the machine
// reads what one wrote: in place of its project key with a project store, and alone under `--no-cache`, which keys no
// project package. A standard-library package has a first key only, no second key and no alias: its inputs change
// only with `GOROOT`, the toolchain or the build's context, each of which changes its key, and it imports only the
// standard library, whose outputs change with it. A package Analyze was given is never keyed apart (KeptBySystemCache).
// A project package's own key still holds cache.Keys' key of each standard-library package it imports; the two forms
// mix by design, and nothing reads a standard-library key out of a project key.
func (session *CacheSession) keyStandardLibraryApart() {
	if !session.KeepsSystemCache() || len(session.standardLibraryKeys) == 0 {
		return
	}
	keys := make(map[*packages.Package]cache.Key, len(session.keys)+len(session.standardLibraryKeys))
	maps.Copy(keys, session.keys)
	own := maps.Clone(session.own)
	for keyed, key := range session.standardLibraryKeys {
		if !session.KeptBySystemCache(keyed) {
			continue
		}
		keys[keyed] = key
		delete(own, keyed)
	}
	session.keys, session.own = keys, own
}

// Restore computes the key of every package the load reached, reads each one's entry, and returns those that decode
// whole and hold every analyzer the run can ask of them. A standard-library package the session keys apart is looked
// up in the system cache's store under its standard-library key (keyStandardLibraryApart, storeFor); without the
// project's store nothing else is keyed. A package with a list error is always analyzed again. Which
// analyzers a package can be asked for depends on what misses: a package to analyze is asked for its rules'
// findings, and any package a missed package to analyze imports, directly or not, is asked for its facts, since a
// fact analyzer on that importer runs on everything it imports. So a hit that falls short becomes a miss, which can
// ask more of the rest, until nothing changes. A package the run reloads to answer a question (see Reload) is never
// restored, from either store. sizes are the load's, which only the restore from the host's run reads: every key
// holds the build's target already. folderPackages is the load's, which every key of an external test package holds
// (keyInputs).
func (session *CacheSession) Restore(
	loader string,
	sizes types.Sizes,
	reachable []*packages.Package,
	analyzed []*packages.Package,
	folderPackages *load.FolderPackages,
) map[*packages.Package]*load.Restored {
	// Before anything is keyed, and replaced on every load, so a key never reads an earlier load's table.
	session.folderPackages = folderPackages
	// Before anything of the project's store is read, and before the counts start over, which carry the answer.
	session.takeReadCold()
	session.opened = true
	// Every map starts empty, the keys and the files' digests too, since cohere-go restores a second load when the
	// long-line wrap wrote a file, and keys this restore could not compute must not leave the first load's in their
	// place, which the lint phase would save entries under, for packages it never analyzed, nor digests of the bytes
	// the wrap replaced, which an extra build would read.
	session.keys, session.own, session.files = nil, nil, cache.FileDigests{}
	session.hits = map[*packages.Package]*restoredPackage{}
	session.stored = map[*packages.Package]cache.Key{}
	session.secondKeyHits = map[*packages.Package]bool{}
	session.earlier = map[*packages.Package]*restoredPackage{}
	session.outputs = map[*packages.Package]cache.Key{}
	session.closures = map[*packages.Package]closureDigest{}
	session.attempted = map[*packages.Package]bool{}
	session.written = map[*packages.Package]bool{}
	session.held = map[*packages.Package]bool{}
	session.buildKeys = nil
	session.standardLibraryKeys = nil
	session.standardLibraryByPath = nil
	session.standardLibraryContext = nil
	session.sharedBodyHits = map[*packages.Package]bool{}
	session.given = make(map[*packages.Package]bool, len(analyzed))
	for _, analyzedPackage := range analyzed {
		session.given[analyzedPackage] = true
	}
	// The packages questions reach are this load's; the reloads pending stay, for every load of the run. The last run's
	// resolver, its syntax and program of every package it learned, is let go before this load parses anything.
	session.resolver = nil
	session.answering.lock.Lock()
	session.answering.byTypes = nil
	session.answering.lock.Unlock()
	session.kept.Store(false)
	// The counts are of the run over this load, the one whose result stands, which is the last: a load again to check
	// a package from source to answer a question drops the pass before it (see Reload), and its packages that pass
	// saved are this one's hits. The problems stay, since every one of them was met.
	session.counts = CacheCounts{On: session.counts.On, Problems: session.counts.Problems}
	session.factsSkipped.Store(0)
	if session.known == nil {
		return nil
	}
	// Only a session that reads at all says it read cold: one without analyzers sat the cache out.
	session.counts.HostReadCold = session.readCold
	// The digests of every file the run has hashed, which the standard library's keys read rather than hash again, so
	// each standard-library file is hashed once a run (#b9f3bg4): this load's keys' when it keys one, the host's in an
	// extra build that keys none, and none in a run with neither, which keys only the standard library.
	var hashed cache.FileDigests
	var keyed *cache.Keyed
	session.keptKeys = nil
	// The host's run keys its load here even without a store, as an extra build's restore keys its own (see
	// restoreFromHost): only before any package has its syntax do the extra inputs read what both builds read alike.
	if session.caching.Store != nil || session.keepsForBuilds {
		keysStarted := time.Now()
		var keysError error
		keyed, keysError = cache.Keys(reachable, session.keyContextOf(loader), session.keyInputs(),
			session.caching.Files, session.caching.Held, session.caching.ToolchainReads)
		// Keys a run with a store computes anyway; without one, they are the keep's alone.
		if session.caching.Store == nil {
			session.keeping += time.Since(keysStarted)
		}
		if keysError != nil {
			session.problem(fmt.Sprintf("computing the keys: %v", keysError))
			return nil
		}
		if session.keepsForBuilds {
			session.keptKeys = keyed
		}
	}
	if session.caching.Store != nil {
		session.keys, session.own = keyed.Keys, keyed.Own
		session.files = keyed.Files
	}
	// An extra build without a store keys its load here for the portable digests its restore from the host reads, as
	// restoreFromHost would after the system cache.s, so the standard library's keys read the files those keys hashed
	// rather than hash every one again. Keys that fail are left to restoreFromHost, which computes them again and says
	// why.
	if keyed == nil && session.host != nil && !session.host.off {
		keyed = session.hostPortableKeys(loader, reachable)
	}
	switch {
	case keyed != nil:
		hashed = keyed.Files
	case session.host != nil:
		hashed = session.host.host.files
	}
	session.keyStandardLibrary(loader, reachable, hashed)
	session.keyStandardLibraryApart()
	// Once the standard library is keyed, which names the system cache's pack, and before any record is read.
	session.openPacks(loader)
	session.readHits(reachable)
	session.readPrevious(reachable)
	session.holdAliasHits(reachable)
	// After holdAliasHits, so an alias hit it drops is a miss here rather than counted as skipped (#6a3kjvz).
	session.readDependenceRecords(reachable)
	hitsBeforeDropping := len(session.hits)
	// Each pass makes a hit that falls short a miss, which can only ask more of the rest.
	dropping := true
	for dropping {
		dropping = session.dropShortHits(reachable)
	}
	// A backfilled package is analyzed, so the facts of everything below it are asked: what that drops is counted.
	if session.dependence != nil && session.dependence.counts.Backfilled > 0 {
		session.dependence.counts.DroppedAfterBackfill = hitsBeforeDropping - len(session.hits)
	}
	// What the build's own store holds is restored by the build's key, exactly; only what it does not hold is restored
	// from the host's run, by what the package read (#b2t9xmf).
	session.restoreFromHost(loader, sizes, reachable, keyed)
	for dropping = true; dropping; {
		dropping = session.dropShortHits(reachable)
	}
	session.dropShortHostHits()
	restoring := make(map[*packages.Package]*load.Restored, len(session.hits))
	for hit, restored := range session.hits {
		restoring[hit] = restored.types
	}
	return restoring
}

// Files are the digests of every file the last Restore keyed, those its Caching gave it included, and none before a
// Restore, after one whose keys failed, or for a session without a store, which keys only the standard library.
func (session *CacheSession) Files() cache.FileDigests {
	return session.files
}

// HasStore reports whether the session reads and writes a store, which a session under `--no-cache`, reading the
// system cache alone, does not: such a run keeps neither go list's answer nor gofmt's verdicts.
func (session *CacheSession) HasStore() bool {
	return session.caching.Store != nil
}

// KeepsSystemCache reports whether the session reads and writes the system cache's store: a run keeping a system
// cache, under neither `--no-system-cache` nor a root it could not keep, which is the one run given a
// StandardLibraryCaching (lintCache), whose System is never nil.
func (session *CacheSession) KeepsSystemCache() bool {
	return session.caching.StandardLibrary != nil
}

// Kept is what a run kept in the session's store under key beside the entries, in its executable identity's
// directory, gofmt's verdicts among it, keyed by KeyFor, and nothing for a session without a store.
func (session *CacheSession) Kept(key [sha256.Size]byte) ([]byte, bool) {
	if session.caching.Store == nil {
		return nil, false
	}
	return session.caching.Store.Get(cache.Key(key))
}

// Keep keeps contents under key in the session's store, and refuses for a session without one.
func (session *CacheSession) Keep(key [sha256.Size]byte, contents []byte) error {
	if session.caching.Store == nil {
		return errors.New("keeping what the run read: the run has no store, under --no-cache")
	}
	return session.caching.Store.Put(cache.Key(key), contents)
}

// KeptListing is go list's answer kept under key in the session's store, for load.ListingStore, among the listings
// every executable identity of the project shares (cache.Store.GetListing), and nothing for a session without a
// store.
func (session *CacheSession) KeptListing(key [sha256.Size]byte) ([]byte, bool) {
	if session.caching.Store == nil {
		return nil, false
	}
	return session.caching.Store.GetListing(cache.Key(key))
}

// KeepListing keeps listing under key among the session's store's listings, and refuses for a session without a
// store.
func (session *CacheSession) KeepListing(key [sha256.Size]byte, listing []byte) error {
	if session.caching.Store == nil {
		return errors.New("keeping go list's answer: the run has no store, under --no-cache")
	}
	return session.caching.Store.PutListing(cache.Key(key), listing)
}

// KeyFor is the key of what a run keeps under label that depends on cohere-go itself and the build, as gofmt's
// verdicts depend on the gofmt cohere-go links: another executable or build never reads it.
func (session *CacheSession) KeyFor(label string) [sha256.Size]byte {
	digest := sha256.New()
	for _, part := range append([]string{label, session.caching.Context.FormatVersion,
		session.caching.Context.ExecutableIdentity}, session.caching.Context.Build...) {
		// Ignored: a hash.Hash never returns an error from Write, and the zero byte ends each part.
		_, _ = digest.Write(append([]byte(part), 0))
	}
	return [sha256.Size]byte(digest.Sum(nil))
}

// readHits makes a hit, as hitAt would, of every package among reachable that has a key, no list error and no reload
// pending (see Reload), when its store (storeFor) holds a whole entry of it. The entries are read and decoded as many
// at once as there are cores, since on a warm run of cohere's own root reading 1,167 of them one at a time was 119ms of
// a 268ms restore. A worker writes only its own slot of what it read: what it calls reads files, the session's
// analyzers and its store, none of which a restore writes, so the session's maps are written here alone, once every
// worker is done, in reachable's order. Each reads the run's memo of decoded bodies, when its analyzers decode alike
// the memo's, once for every worker (sharedBodies).
func (session *CacheSession) readHits(reachable []*packages.Package) {
	var reading []*packages.Package
	var keys []cache.Key
	for _, restoring := range reachable {
		key, hasKey := session.keys[restoring]
		if !hasKey || len(restoring.Errors) > 0 || session.reloading(restoring) {
			continue
		}
		reading = append(reading, restoring)
		keys = append(keys, key)
	}
	read := make([]storeHit, len(reading))
	bodies := session.sharedBodies()
	session.fanOut(len(reading), func(index int) {
		read[index] = session.readHit(reading[index], keys[index], bodies)
	})
	for index, restoring := range reading {
		session.holdHit(restoring, read[index])
	}
}

// storeHit is one package's entry as readHit read it: the entry decoded whole and the key it is stored under, or a nil
// restored for a miss, and whether its body was the run's memo's (sharedHit).
type storeHit struct {
	restored  *restoredPackage
	storedKey cache.Key
	shared    bool
}

// holdHit makes read, restoring's entry as readHit read it, a hit, and reports whether it was one.
func (session *CacheSession) holdHit(restoring *packages.Package, read storeHit) bool {
	if read.restored == nil {
		return false
	}
	session.hits[restoring] = read.restored
	session.stored[restoring] = read.storedKey
	if read.shared {
		session.sharedBodyHits[restoring] = true
	}
	return true
}

// hitAt makes a hit of restoring when the store holds a whole entry under key, directly or through an alias, and
// reports whether it did. Which analyzers the entry must hold is dropShortHits' to judge.
func (session *CacheSession) hitAt(restoring *packages.Package, key cache.Key) bool {
	return session.holdHit(restoring, session.readHit(restoring, key, session.sharedBodies()))
}

// readHit is restoring's entry under key, directly or through an alias, decoded whole, and a nil restored when the
// store holds none that decodes. It writes nothing of the session's but bodies, which is locked, so readHits runs it
// on many packages at once.
//
// bodies is the run's memo of decoded bodies, nil when there is none or the session's analyzers decode unlike it
// (sharedBodies). A record whose body the memo holds is answered from it (sharedHit), with neither the record at BodyAt
// nor the body read: the record names its body by the sha256 of the bytes it was judged good with, so a decode of the
// bytes with that digest is the one the store would give, wherever they were read. So a record whose host record at
// BodyAt has moved on to another body since, as the host's run may rewrite it with more answers, still hits from the
// memo, on purpose: what the holder's compare proves on disk, that these are the bytes the record judged, the digest
// proves here. One the memo lacks is read and decoded from the store, as with no memo, the holder's compare included,
// and its decode is added, so the next build that names the body shares it.
func (session *CacheSession) readHit(restoring *packages.Package, key cache.Key, bodies *decodedBodies) storeHit {
	store := session.storeFor(restoring)
	// A session reading its store cold looks up nothing there, by its first key or its second.
	if store == nil || session.readsColdFrom(store) {
		return storeHit{}
	}
	contents, storedKey, found := session.entryAt(store, key)
	if !found {
		return storeHit{}
	}
	record, recordError := decodeRecord(contents)
	if recordError != nil {
		return storeHit{}
	}
	// A record that neither holds a body nor names one by a whole key is a miss, from the memo as from disk.
	if !holdsOrNamesBody(record) {
		return storeHit{}
	}
	// decodeRecord refuses a record in another format, as entryOf refuses a body whose format is not its record's, so
	// a record answered from the memo is in this format, the format of every decode the memo holds (restoredOf).
	if shared, held := bodies.of(record.Body); held && record.Version == CacheFormatVersion {
		session.markSystemCacheUsed(store, storedKey, record)
		return storeHit{restored: session.sharedHit(restoring, shared, record), storedKey: storedKey, shared: true}
	}
	body, whole := recordBody(store, record)
	if !whole {
		return storeHit{}
	}
	restored, decodeError := decodeEntry(session.known, restoring, body, record, nil, false)
	if decodeError != nil {
		return storeHit{}
	}
	bodies.add(restored)
	restored.types.ReadExportData = session.exportDataReader(restoring, restored.exportDigest)
	session.markSystemCacheUsed(store, storedKey, record)
	return storeHit{restored: restored, storedKey: storedKey}
}

// markSystemCacheUsed marks a hit of the system cache's store used, so its trim keeps what runs read
// (cache.TrimSystemCache), which deletes what has gone unread for days: the record under key, the record that holds
// its body when it names one, and its export data, each of which a trim could otherwise take apart from the rest. A
// hit of the project's store is never trimmed, and marks nothing.
func (session *CacheSession) markSystemCacheUsed(store *cache.Store, key cache.Key, record entryRecord) {
	if store == session.caching.Store {
		return
	}
	store.MarkUsed(key)
	if len(record.BodyAt) == len(cache.Key{}) {
		store.MarkUsed(cache.Key(record.BodyAt))
	}
	if record.ExportData != nil {
		store.MarkContentUsed(exportDataKey(record.ExportData))
	}
}

// sharedHit is shared, a body's decode from the run's memo, as restoring's hit under record, which names that body:
// the memo's decode with record laid over it, which is all of a hit that is not the body's. Its reads, which name each
// owner by its key in the build that wrote record, and its export data's digest, the export data of the record's own
// target, are record's, read by the session's own reader; and its types are its own, as restoredForBuild gives them,
// since a build's restore writes their Holds, Declined and Untouched.
func (session *CacheSession) sharedHit(
	restoring *packages.Package,
	shared *restoredPackage,
	record entryRecord,
) *restoredPackage {
	restored := restoredForBuild(shared)
	restored.reads, restored.readsIncomplete = record.Reads, record.ReadsIncomplete
	restored.exportDigest, restored.bodyDigest = record.ExportData, record.Body
	restored.types.ReadExportData = session.exportDataReader(restoring, restored.exportDigest)
	return restored
}

// sharedBodies is the run's memo of decoded bodies the session reads and adds to: the host's session's own, an extra
// build's the host's run's, and nil for a session with neither, or whose analyzers decode a body unlike the memo's,
// which decodes every body itself.
func (session *CacheSession) sharedBodies() *decodedBodies {
	bodies := session.bodies
	if bodies == nil && session.host != nil {
		bodies = session.host.host.bodies
	}
	if bodies == nil || !decodesAlike(session.known, bodies.known) {
		return nil
	}
	return bodies
}

// storeFor is the store keyed's entry is read from and written to: the system cache's store for a standard-library
// package in a session that keeps one (KeptBySystemCache), the machine's, and the project's store for every other
// package, nil in a run without it, under `--no-cache`. Every entry, its record and its body's holder are in the one
// store its package's is, in the system cache's directory or in the project's directory of the executable identity
// (cache.Open), and its export data, named by digest, is in that store's content: the system cache's own directory, or
// the project's `go/content`, which every identity shares. The project's census, verdicts, aliases and dependence
// records stay in its identity's directory, and its listings in `go/listings`, which every identity shares.
func (session *CacheSession) storeFor(keyed *packages.Package) *cache.Store {
	if session.KeptBySystemCache(keyed) {
		return session.caching.StandardLibrary.System
	}
	return session.caching.Store
}

// exportDataReader reads from the store the export data an entry of keyed names by digest, for the load. Export data
// that is not there, or not whole, is the load's to decline, and the package is checked from source: an entry whose
// export data went from under it is a miss, never an error and never a half restore.
func (session *CacheSession) exportDataReader(keyed *packages.Package, digest []byte) func() ([]byte, error) {
	return func() ([]byte, error) {
		session.exportDataReads.Add(1)
		return readExportDataByDigest(session.storeFor(keyed), keyed, digest)
	}
}

// readExportDataByDigest is the export data whose sha256 is digest, read from store's content (cache.Store.GetContent),
// which every executable identity of the project shares, for keyed, whose entry names it.
func readExportDataByDigest(store *cache.Store, keyed *packages.Package, digest []byte) ([]byte, error) {
	if digest == nil {
		return nil, fmt.Errorf("the entry of %s names no export data", keyed.ID)
	}
	exportData, stored := store.GetContent(exportDataKey(digest))
	if !stored {
		return nil, fmt.Errorf("the store holds no export data for %s", keyed.ID)
	}
	return exportData, nil
}

// dropShortHits makes a miss of every hit that does not hold what the run can ask of it, and reports whether there
// was one.
func (session *CacheSession) dropShortHits(reachable []*packages.Package) bool {
	askedForFacts := map[*packages.Package]bool{}
	var reach func(importer *packages.Package)
	reach = func(importer *packages.Package) {
		for _, imported := range importer.Imports {
			if !askedForFacts[imported] {
				askedForFacts[imported] = true
				reach(imported)
			}
		}
	}
	// Only a given miss asks facts of what it imports, not an extra build's fact root, a package it checks from source
	// though not given (factRootsOf, #xqbqcbt), whose fact analyzers reach what it imports too. Such a package is plain
	// p beside a given "p [p.test]", which imports everything p does, so the host's run reached each of them with its
	// fact analyzers and kept them with facts. Were one ever a hit short of a fact, it fails closed: the fact root's
	// action on it errors ("the cache entry holds nothing of it", restore), which keeps the fact root from being saved
	// (savable) and declines any restore that read a fact of it (buildFacts.factsHold).
	for _, each := range reachable {
		if _, hit := session.hits[each]; session.given[each] && !hit && session.earlier[each] == nil {
			reach(each)
		}
	}
	dropped := false
	for hit, restored := range session.hits {
		// The second clause is reachable: a package the load reaches that nothing analyzes or imports, as plain p
		// beside "p [p.test]" when nothing imports p, gets no action and is stored without facts. Once a root that
		// missed imports it, a fact analyzer on that root runs on it, so it must miss and be analyzed again
		// (TestAPackageStoredWithoutFactsMissesOnceARootImportsIt).
		short := session.given[hit] && !covers(restored, session.known.rules) ||
			askedForFacts[hit] && !covers(restored, session.known.facts)
		if short {
			delete(session.hits, hit)
			delete(session.secondKeyHits, hit)
			dropped = true
		}
	}
	return dropped
}

// SystemCacheFailure is the first write to the system cache's store the session's saves failed at, nil when none did,
// which the run says as why it could not keep the system cache.
func (session *CacheSession) SystemCacheFailure() error {
	session.problemsLock.Lock()
	defer session.problemsLock.Unlock()
	return session.systemCacheFailure
}

// systemCacheFailed keeps failure, a write to the system cache's store that failed, as SystemCacheFailure when it is
// the first: never a problem of the project's store, since the next run computes what this one could not keep.
func (session *CacheSession) systemCacheFailed(failure error) {
	session.problemsLock.Lock()
	defer session.problemsLock.Unlock()
	if session.systemCacheFailure == nil {
		session.systemCacheFailure = failure
	}
}

// restoredFromSystemCache reports whether keyed is a hit of the system cache's store: a standard-library package the
// session keyed apart (KeptBySystemCache), restored from its own entry there rather than from the host's run.
func (session *CacheSession) restoredFromSystemCache(keyed *packages.Package) bool {
	return session.restored(keyed) && session.KeptBySystemCache(keyed) && session.fromHost(keyed) == nil
}

// systemCacheHits counts the hits of the system cache's store (restoredFromSystemCache).
func (session *CacheSession) systemCacheHits() int {
	hits := 0
	for hit := range session.hits {
		if session.restoredFromSystemCache(hit) {
			hits++
		}
	}
	return hits
}

// restored reports whether the run restores a package rather than analyzing it.
func (session *CacheSession) restored(restoring *packages.Package) bool {
	_, hit := session.hits[restoring]
	return hit
}

// restoredInWave reports whether a wave restores a package rather than analyzing it, for checker.Options.Restored: a
// hit, or a package an earlier wave analyzed.
func (session *CacheSession) restoredInWave(restoring *packages.Package) bool {
	return session.restored(restoring) || session.earlier[restoring] != nil
}

// restore gives an action on a restored package its package's own facts from the entry, for
// checker.Options.Restore. Each object fact names its object by objectpath, looked up in the package's types, which
// come from its export data. A fact whose object the export data does not hold is skipped and counted: export data
// is exactly what an importer can see of the package, so no importer can name that object, and no importer's
// finding can read its fact.
func (session *CacheSession) restore(action *checker.Action) error {
	restoring, hit := session.hits[action.Package]
	if !hit {
		restoring = session.earlier[action.Package]
	}
	if restoring == nil {
		return fmt.Errorf("restoring %s on %s: the run holds no entry of it", action.Analyzer.Name, action.Package.ID)
	}
	restored, held := restoring.analyses[action.Analyzer]
	if !held {
		// dropShortHits keeps no hit that falls short of an analyzer an action on it can be for, so this is a
		// checker that made an action nobody expected, which reads as a crash rather than a rule that found nothing.
		return fmt.Errorf("restoring %s on %s: the cache entry holds nothing of it", action.Analyzer.Name,
			action.Package.ID)
	}
	if action.Package.Types == nil {
		return fmt.Errorf("restoring %s on %s: the load gave the package no types", action.Analyzer.Name,
			action.Package.ID)
	}
	// A question of a fact computed on demand reaches a restored package only once an action on it has restored it,
	// so the resolver's store knows the package by its types by then, the run beside the load's included.
	session.know(action.Package)
	for _, objectFact := range restored.objectFacts {
		object, objectError := objectpath.Object(action.Package.Types, objectFact.path)
		if objectError != nil {
			session.factsSkipped.Add(1)
			continue
		}
		action.RestoreObjectFact(object, objectFact.fact)
	}
	for _, packageFact := range restored.packageFacts {
		action.RestorePackageFact(packageFact)
	}
	return nil
}

// restoredOf is a restored package's entry, which holds what each analyzer found on it, and nil for a package that
// missed or a run without the cache.
func (session *CacheSession) restoredOf(analyzedPackage *packages.Package) *restoredPackage {
	if session == nil {
		return nil
	}
	return session.hits[analyzedPackage]
}

// reportOf is a report analyzer's result on a restored package, from its entry, and false for a package that missed or
// a run without the cache.
func (session *CacheSession) reportOf(analyzer *analysis.Analyzer, analyzedPackage *packages.Package) (any, bool) {
	if session == nil {
		return nil, false
	}
	restored, hit := session.hits[analyzedPackage]
	if !hit {
		return nil, false
	}
	return restored.analyses[analyzer].report, true
}

// filesOf is the stored walk of a restored package Analyze was given, or of one the first wave analyzed, whose
// syntax the second let go of as of any package it restores, and false for one that missed or a run without the
// cache.
func (session *CacheSession) filesOf(analyzedPackage *packages.Package) ([]storedFile, bool) {
	if session == nil {
		return nil, false
	}
	restored, hit := session.hits[analyzedPackage]
	if !hit {
		restored = session.earlier[analyzedPackage]
	}
	if restored == nil {
		return nil, false
	}
	return restored.files, true
}

// awaitLoaded waits, for a run beside the load, until ready has closed for every package the save and the keep for the
// extra builds read (save, keepForBuilds), and the restored facts and answers (unnamedFacts, restoredAnswers), and
// reports whether the run may go on to them: false once abandon is closed (#641hyrh). The checker waits for a package
// only where an action runs on it, but the save asks about every package keyed, the standard library's that no action
// reached among them, as every one is when nothing is analyzed, the restored packages are keyed ones too, and the keep
// reads every package the load reached: each may still be in the load's check, which writes its types, errors and
// IllTyped, or in its restore, which writes its types from export data. The pass's result is read only once the load
// has ended (speculativePass), so waiting here costs the run nothing, and the rules ran beside the load all the same.
func (session *CacheSession) awaitLoaded(ready func(*packages.Package) <-chan struct{}, abandon <-chan struct{}) bool {
	read := []map[*packages.Package]cache.Key{session.keys}
	if session.keptKeys != nil {
		read = append(read, session.keptKeys.Keys)
	}
	for _, keys := range read {
		for loading := range keys {
			select {
			case <-ready(loading):
			case <-abandon:
				return false
			}
		}
	}
	// Both may be closed, and a select takes either: an abandoned pass saves nothing however its waits fell.
	return !abandoned(abandon)
}

// save writes the entry of every miss no wave has saved yet, from the last wave's graph, with every answer of its
// package (see demandOf), writes again each entry the first wave saved whose answers grew since, and counts every
// package the load reached as a hit, from the store or the system cache, or a miss. A session without a store writes
// nothing and counts only what it restored and reloaded.
func (session *CacheSession) save(
	graph *checker.Graph,
	withheld map[*packages.Package]load.PackageWithheld,
	files map[*packages.Package][]storedFile,
) {
	session.counts.FactsSkipped = int(session.factsSkipped.Load())
	session.counts.FromSystemCache = session.systemCacheHits()
	sharedBodyHits := 0
	for shared := range session.sharedBodyHits {
		if session.restored(shared) {
			sharedBodyHits++
		}
	}
	session.counts.SharedBodyHits = sharedBodyHits
	session.answering.lock.Lock()
	session.counts.Reloads = len(session.answering.reloaded)
	session.counts.ReloadRounds = session.answering.rounds
	session.counts.ReloadRoundsBy = maps.Clone(session.answering.roundsBy)
	session.answering.lock.Unlock()
	// A session without the project's store keys the standard library alone when it keeps a system cache, and saves
	// those misses to it; it ran no wave to rewrite, and counts only what it restored and wrote.
	if session.caching.Store != nil {
		session.rewriteEarlier()
	}
	var missed []*packages.Package
	for keyed := range session.keys {
		if !session.restored(keyed) {
			missed = append(missed, keyed)
		}
	}
	if session.keys != nil {
		session.saveMisses([]*checker.Graph{graph}, missed, withheld, files)
	}
	// Once every entry of the run is written, the waves' and this save's, written through and rewritten.
	session.writePacks()
	session.sweepOtherIdentities()
	if session.caching.Store == nil {
		return
	}
	// A package restored from the host's run is neither a hit of the build's store nor a miss: saveMisses wrote its
	// entry through to the build's store once its restore settled, and WrittenThrough counts it there.
	hostRestored := 0
	if session.host != nil {
		hostRestored = len(session.host.restoring)
	}
	// The counts themselves, not a copy: the standard library's records are written once the side load has ended,
	// after this save, and the record of the run is written after that (WriteStandardLibraryRecords).
	if session.dependence != nil {
		session.counts.DependenceRecords = &session.dependence.counts
	}
	session.counts.Hit = len(session.hits) - session.counts.FromSystemCache - hostRestored
	session.counts.Missed = len(session.keys) - len(session.hits)
	session.counts.SecondKeyHit = len(session.secondKeyHits)
}

// saveMisses writes the entry of each of missed that no wave tried to save, has no load error, and on which every
// action of graphs finished without one, from those actions, its types and what the load withheld of it, and returns
// each one's encoded entry. A written entry whose package names no file outside it in a finding gets an alias under
// its second key, once every output below it is known. The entries are encoded as many at once as there are cores, and
// written with no core held (fanOutWriting): writing a package's export data is most of a cold run's save, each
// package's is its own, and a write blocked in the file system leaves its core to the run's other work (#g2e4mz8).
func (session *CacheSession) saveMisses(
	graphs []*checker.Graph,
	missed []*packages.Package,
	withheld map[*packages.Package]load.PackageWithheld,
	files map[*packages.Package][]storedFile,
) map[*packages.Package]encodedEntry {
	actionsOf := map[*packages.Package][]*checker.Action{}
	for _, graph := range graphs {
		if graph == nil {
			continue
		}
		for action := range graph.All() {
			actionsOf[action.Package] = append(actionsOf[action.Package], action)
		}
	}
	knownFiles := session.allFiles()
	// A package above one restored from the host's run whose restore is not settled, or was declined, read what the
	// restore gave, which may not stand: it is saved by a later wave, or by the build's next load, never now.
	unsettled := session.unsettledBelow()
	var saving []*packages.Package
	for _, keyed := range missed {
		if session.attempted[keyed] || unsettled[keyed] {
			continue
		}
		session.attempted[keyed] = true
		if session.savable("saveMisses", keyed, actionsOf[keyed]) {
			saving = append(saving, keyed)
		}
	}
	encoded := map[*packages.Package]encodedEntry{}
	var written []*packages.Package
	var countsLock sync.Mutex
	session.fanOutWriting(len(saving), func(index int) func() {
		saved := saving[index]
		demanded := session.withBodiless(saved, session.demandOf(saved, session.previous[saved]))
		entry, encodeError := encodeEntry(session.known, session.ruleOf, session.translations, saved,
			actionsOf[saved], withheld[saved], demanded, files[saved], knownFiles, nil, true)
		record, keepsRecord := session.dependenceRecordToWrite(saved)
		// The writes and their counting run with no slot held: the counting is a map's and a counter's, under a lock.
		// A standard-library package's entry goes to the system cache's store, so no project holds a copy of what
		// every project shares, and its dependence record to the project's, beside every other (storeFor).
		store := session.storeFor(saved)
		toSystemCache := store != nil && store != session.caching.Store
		return func() {
			// A session reading its store cold writes no entry the store holds already, under the same key, so a warm
			// store it read nothing of stays exactly as it was, and a cold one is filled as any run fills it
			// (ReadColdWhen). Its keep reads what it did not write back from the store, as it reads one it wrote
			// (keepForBuilds). Holds is true for any file under the key, damaged, short of slots or answers, or a
			// facts-only entry written when the package was only a dependency, so the cold host keeps the stored one
			// over its own better entry: a build then restores less from it, the keep's read failing closed, and a
			// later warm run, missing or reloading the package, writes it whole and heals the store.
			heldAlready := encodeError == nil && session.readsColdFrom(store) && store.Holds(session.keys[saved])
			var putError error
			if encodeError == nil && store != nil && !heldAlready {
				putError = session.putRecord(store, session.keys[saved], entry)
			}
			writesRecord := keepsRecord && store != nil && !heldAlready
			// A dependence record follows its entry, and only an entry whose write held (#6a3kjvz).
			var recordError error
			if writesRecord && encodeError == nil && putError == nil {
				recordError = session.caching.Store.Put(DependenceRecordKey(session.keys[saved]), record)
			}
			countsLock.Lock()
			defer countsLock.Unlock()
			switch {
			case recordError != nil:
				if session.counts.WriteFailed == 0 {
					session.problem(fmt.Sprintf("writing the dependence record of %s: %v", saved.ID, recordError))
				}
				session.counts.WriteFailed++
			case writesRecord && encodeError == nil && putError == nil:
				session.dependence.counts.Written++
			}
			if encodeError == nil {
				encoded[saved] = entry
				if entry.hasOutput {
					session.outputs[saved] = entry.output
				}
			}
			switch {
			case errors.Is(encodeError, errorUnstorable):
				session.counts.Unstorable++
			case encodeError != nil:
				session.problem(encodeError.Error())
			case store == nil:
				// A run without the project's store keys only the standard library (keyStandardLibraryApart), so no
				// package without a store is saved; nothing keeps it.
			case heldAlready:
				// Not written, since the store holds its key: neither a write nor a failure, and a miss all the same.
				session.held[saved] = true
			case putError != nil && toSystemCache:
				session.systemCacheFailed(putError)
			case putError != nil:
				if session.counts.WriteFailed == 0 {
					session.problem(putError.Error())
				}
				session.counts.WriteFailed++
			case toSystemCache:
				// Written to the system cache's store, counted apart from the project's, under a first key only, so
				// with no alias (keyStandardLibraryApart).
				session.counts.FactsDropped += entry.dropped
				session.counts.SystemCacheWritten++
				session.written[saved] = true
			default:
				session.counts.FactsDropped += entry.dropped
				session.counts.Written++
				session.written[saved] = true
				written = append(written, saved)
			}
		}
	})
	// The packages restored from the host's run that have settled are written beside the misses, by the same rule of
	// what is settled below them, and given an alias under their second key with them.
	throughPositionDependent := session.writeThrough(actionsOf, unsettled, knownFiles)
	clear(session.closures)
	aliases := map[cache.Key]cache.Key{}
	session.aliasWritten(written, encoded, aliases)
	for through, dependent := range throughPositionDependent {
		if dependent {
			continue
		}
		if second, known := session.secondKey(through); known {
			aliases[second] = session.keys[through]
		}
	}
	session.alias(aliases)
	return encoded
}

// savable reports whether keyed, a package the run checked, can be saved from actions, every action on it: it has no
// load error, every action finished clean, its analysis ran on no guess, as one handed a placeholder did
// (fact_resolver.Unsure), which the round that loads what the placeholder stood for analyzes again, and nothing stood
// in it (stoodIn), whose findings there are the host's. saver names the caller, which a read of the resolver after the
// keep names as its reader (readAfterKeep).
func (session *CacheSession) savable(saver string, keyed *packages.Package, actions []*checker.Action) bool {
	unsure := !session.readAfterKeep(saver+", asking whether "+keyed.ID+" ran on a guess") &&
		session.resolver != nil && keyed.Types != nil && session.resolver.Unsure(keyed.Types)
	return len(keyed.Errors) == 0 && !keyed.IllTyped && finishedClean(actions) && !unsure &&
		!session.stoodIn(keyed.ID)
}

// KeptBySystemCache reports whether keyed is a standard-library package the session keys apart in a run that keeps a
// system cache, whose entry the system cache's store holds rather than the project's (storeFor, #syscache). A run that
// keeps no system cache, under `--no-system-cache` or with no root, keys no package apart, and the project's store
// takes every one as it always has.
//
// A standard-library package Analyze was given, as in a run over the standard library's own tree, is never kept
// there: its entry holds its rules' findings, which its rule set, its rules' options, its extra inputs such as
// staticcheck.conf and the process's own variables decide, and none of those is in a standard-library key, which
// holds only what an entry of a package no rule reports on depends on. So it keeps its project key in the project's
// store, which holds them all.
func (session *CacheSession) KeptBySystemCache(keyed *packages.Package) bool {
	if !session.KeepsSystemCache() {
		return false
	}
	_, standard := session.standardLibraryKeys[keyed]
	return standard && !session.given[keyed]
}

// aliasWritten gives each package of written whose entry, of encoded, has no finding naming a file outside it an alias
// under its second key, once that key is known, leading to its own. An entry encoded without that judgment is refused
// as a problem of the session and given no alias, never read as one whose findings stay put.
//
// Mutates: aliases gains each alias given
func (session *CacheSession) aliasWritten(
	written []*packages.Package,
	encoded map[*packages.Package]encodedEntry,
	aliases map[cache.Key]cache.Key,
) {
	for _, saved := range written {
		dependent, judgeError := encoded[saved].positionDependent.read(saved.ID)
		if judgeError != nil {
			session.problem(judgeError.Error())
			continue
		}
		if dependent {
			continue
		}
		if second, known := session.secondKey(saved); known {
			aliases[second] = session.keys[saved]
		}
	}
}

// putEntry writes entry's record under key in store, the package's (storeFor), its export data first, so a record is
// never in the store before what it needs to be read, and returns the record's bytes as written. saveMisses and
// writeThrough run it with no slot of the run's pool held (fanOutWriting). The export data is kept by its digest in the
// store's content (cache.Store.PutContent), which every executable identity of the project shares, and not written
// again when it is there whole, as it is for a package another build, or another executable, wrote with the same
// types. The record holds its body, or names the record that does (throughEntry).
func putEntry(store *cache.Store, key cache.Key, entry encodedEntry) ([]byte, error) {
	if entry.exportData != nil {
		digest := exportDataDigest(entry.exportData)
		if putError := store.PutContent(exportDataKey(digest), entry.exportData); putError != nil {
			return nil, putError
		}
	}
	record, encodeError := encodeRecord(entry.record)
	if encodeError != nil {
		return nil, encodeError
	}
	return record, store.Put(key, record)
}

// storedEntry is the body and the record of an entry whose record's bytes are contents, read from store, and whether
// both are there whole: a record that does not decode is a miss, and so is one naming a body (BodyAt) whose record is
// gone from the store, or holds another body there, as the host's next run may rewrite it (#fq7dxvx).
func storedEntry(store *cache.Store, contents []byte) ([]byte, entryRecord, bool) {
	record, recordError := decodeRecord(contents)
	if recordError != nil {
		return nil, entryRecord{}, false
	}
	body, whole := recordBody(store, record)
	if !whole {
		return nil, entryRecord{}, false
	}
	return body, record, true
}

// recordBody is the body record holds or names, read from store, and whether it is there whole: a record naming a body
// (BodyAt) whose record is gone from the store, or holds another body there, has none.
func recordBody(store *cache.Store, record entryRecord) ([]byte, bool) {
	if record.Inline != nil {
		return record.Inline, true
	}
	if !holdsOrNamesBody(record) {
		return nil, false
	}
	holderContents, stored := store.Get(cache.Key(record.BodyAt))
	if !stored {
		return nil, false
	}
	holder, holderError := decodeRecord(holderContents)
	if holderError != nil || holder.Inline == nil || !bytes.Equal(holder.Body, record.Body) {
		return nil, false
	}
	return holder.Inline, true
}

// holdsOrNamesBody reports whether record is of a whole shape: it holds its body (Inline), or names the record that
// does by a whole key (BodyAt).
func holdsOrNamesBody(record entryRecord) bool {
	return record.Inline != nil || len(record.BodyAt) == len(cache.Key{})
}

// storedEntryAt is the entry the store keeps under key, decoded from its record and body, with its record, and whether
// it holds one whole in this format.
func storedEntryAt(store *cache.Store, key cache.Key) (cacheEntry, entryRecord, bool) {
	contents, stored := store.Get(key)
	if !stored {
		return cacheEntry{}, entryRecord{}, false
	}
	body, record, whole := storedEntry(store, contents)
	if !whole {
		return cacheEntry{}, entryRecord{}, false
	}
	entry, decodeError := entryOf(body, record)
	if decodeError != nil || entry.Version != CacheFormatVersion {
		return cacheEntry{}, entryRecord{}, false
	}
	return entry, record, true
}

// alias keeps each alias, a second key or the first key of a package a second key restored, with the key of the entry
// it stands for, in the build's alias table, one write for the round (#m7w1ncy), so the next run with the same inputs
// hits on it. The table keeps the newest four times as many as the packages the run keyed, or aliasTableFloor. A
// failed write is a problem, never a finding: the next run misses where it would have hit. A session reading its store
// cold writes the aliases of what it wrote, as any run does: over a warm store it wrote nothing, so it adds none and
// the table is not written (aliasTable.add), and over a store new to the executable its second keys are what the
// first edit after it restores the packages above the edit by (#s8e6z0n).
func (session *CacheSession) alias(aliases map[cache.Key]cache.Key) {
	if session.aliases == nil {
		return
	}
	if addError := session.aliases.add(aliases, max(aliasTableFloor, 4*len(session.keys))); addError != nil {
		session.problem(addError.Error())
	}
}

// fanOut runs work for every index below count, as many at once as there are cores: on the run's pool when the session
// has one (Caching.Pool), under its slots at the priority below every load's and check's work, so the session's own
// work beside another build's never runs more at once than the run's cores; otherwise on a goroutine per core of its
// own. work must keep what it makes in its own index's place.
func (session *CacheSession) fanOut(count int, work func(index int)) {
	if session.caching.Pool != nil {
		session.caching.Pool.ForEach(count, 0, work)
		return
	}
	bounded.ForEach(count, false, work)
}

// fanOutDeciding is fanOut for verdicts, under slots taken at the top of the scale as a single verdict's are
// (typesHoldFunction): the build waits on every one of them, and at priority 0 they would queue behind the other
// builds' analysis, one slot at a time, which is how the decide ran on one core in all but name (#9fer4tx).
func (session *CacheSession) fanOutDeciding(count int, work func(index int)) {
	if session.caching.Pool != nil {
		session.caching.Pool.ForEach(count, bounded.PriorityScale, work)
		return
	}
	bounded.ForEach(count, false, work)
}

// fanOutWriting is fanOut for work that writes to the store: compute runs for every index as fanOut runs work, and the
// writes it returns run with no slot of the run's pool held (bounded.Pool.ForEachWriting), so a write blocked in the
// file system holds none of the run's cores (#g2e4mz8). Without a pool, each index's writes run straight after its
// compute. Every write has run when it returns, so what the session counts of them is whole.
func (session *CacheSession) fanOutWriting(count int, compute func(index int) (write func())) {
	if session.caching.Pool != nil {
		session.caching.Pool.ForEachWriting(count, 0, compute)
		return
	}
	bounded.ForEach(count, false, func(index int) {
		if write := compute(index); write != nil {
			write()
		}
	})
}

// allFiles is every file of every package the load reached, made on first use.
func (session *CacheSession) allFiles() *knownFiles {
	if session.knownFiles != nil {
		return session.knownFiles
	}
	session.knownFiles = newKnownFiles()
	for keyed := range session.keys {
		session.knownFiles.addPackage(keyed)
	}
	return session.knownFiles
}

// problem records one reason the cache was not read or written.
func (session *CacheSession) problem(reason string) {
	session.problemsLock.Lock()
	defer session.problemsLock.Unlock()
	session.counts.Problems = append(session.counts.Problems, reason)
}

// finishedClean reports whether every action finished without an error, which an entry needs: an action that
// failed on its own or because a prerequisite did has no analysis worth keeping.
func finishedClean(actions []*checker.Action) bool {
	for _, action := range actions {
		if action.Err != nil {
			return false
		}
	}
	return true
}
