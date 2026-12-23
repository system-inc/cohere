package check

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/cache"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
	"github.com/system-inc/cohere/internal/go_language/rules/vet/printf"
)

// The write-through fixture's packages, which every build declares alike.
const (
	throughBasePath = "example.com/through/base"
	throughUserPath = "example.com/through/user"
)

// throughFiles are a module of two packages every build declares alike: base, with a printf wrapper Logf, which
// printf's port learns a fact about, and a pure Double; and user, which hands Logf a format its argument does not fit,
// calls Double, whose purity the probe reports by its answer, and declares a wrapper of its own, Say, so its entry
// holds a fact, findings and answers alike.
var throughFiles = map[string]string{
	"go.mod": "module example.com/through\n\ngo 1.24\n",
	"base/base.go": "// Package base logs and doubles.\npackage base\n\nimport \"fmt\"\n\n" +
		"// Logf formats as fmt.Sprintf does.\nfunc Logf(format string, arguments ...any) string {\n" +
		"\treturn fmt.Sprintf(format, arguments...)\n}\n\n" +
		"// Double is twice value.\nfunc Double(value int) int {\n\treturn value * 2\n}\n",
	"user/user.go": "// Package user logs through base.\npackage user\n\nimport \"example.com/through/base\"\n\n" +
		"// Say formats as base.Logf does.\nfunc Say(format string, arguments ...any) string {\n" +
		"\treturn base.Logf(format, arguments...)\n}\n\n" +
		"// Use hands Logf a format its argument does not fit.\nfunc Use() string {\n" +
		"\treturn base.Logf(\"%d\", \"text\") + Say(\"%d\", base.Double(2))\n}\n",
}

// throughRules are printf's port, whose facts and findings an entry holds, and the purity probe, whose findings read
// answers of another package.
func throughRules() []rule.Rule {
	return []rule.Rule{
		{
			Name:         rule.Namespace + "test-printf",
			Origin:       rule.OriginVet,
			UpstreamName: "printf",
			Analyzer:     printf.Analyzer,
		},
		ownRule(purityProbe),
	}
}

// throughHost is the host's run over root, with its store in storeDirectory, keeping its packages for the builds as
// cohere-go's host does, once every read of them is whole.
func throughHost(test *testing.T, root string, storeDirectory string) *HostRun {
	test.Helper()
	host, _ := throughHostSession(test, root, storeDirectory)
	return host
}

// throughHostSession is throughHost with the host's session.
func throughHostSession(test *testing.T, root string, storeDirectory string) (*HostRun, *CacheSession) {
	test.Helper()
	return hostSessionOf(test, root, storeDirectory, throughRules())
}

// hostSessionOf is throughHostSession under rules.
func hostSessionOf(test *testing.T, root string, storeDirectory string, rules []rule.Rule) (*HostRun, *CacheSession) {
	test.Helper()
	result, session := hostSessionWith(test, root, cachingAt(storeDirectory, rules), rules, nil)
	return result.Host, session
}

// hostSessionWith is hostSessionOf with caching, as under `--no-cache`, whose caching has no store, returning the
// host's result. afterLoad, when not nil, is given the session once the load has restored what it hits and before
// anything is analyzed.
func hostSessionWith(
	test *testing.T,
	root string,
	caching *Caching,
	rules []rule.Rule,
	afterLoad func(session *CacheSession),
) (*Result, *CacheSession) {
	test.Helper()
	session := NewCacheSession(caching, rules)
	session.KeepForBuilds()
	loaded, loadError := load.PackagesCached(root, []string{"./..."}, []string{"GOWORK=off"}, nil,
		load.Caching{Restorer: session, RecordReads: load.EveryPackage})
	if loadError != nil || len(loaded.Diagnostics) > 0 {
		test.Fatalf("loading the host's build: %v %+v", loadError, loaded.Diagnostics)
	}
	if afterLoad != nil {
		afterLoad(session)
	}
	result, runError := Run(loaded.Packages, rules, Options{Cache: session, Withheld: loaded.Withheld,
		Bodiless: loaded.Bodiless, Reads: loaded.Reads, WalkSlots: loaded.WalkSlots, KeepForBuilds: true})
	// A run that failed hands back no result, so its error is said alone.
	if runError != nil {
		test.Fatalf("running the host's build: %v", runError)
	}
	if len(result.Crashes) > 0 {
		test.Fatalf("running the host's build: %+v", result.Crashes)
	}
	// The builds judge the host's reads, which are whole only once their walks end, as cohere-go waits for them.
	result.ReadWalks.Wait()
	return result, session
}

// throughBuild is windows's run over root, with its store in storeDirectory, restoring from host when it is not nil,
// and loaded again as cohere-go loads an extra build, until no reload is asked, with its session.
func throughBuild(test *testing.T, root string, storeDirectory string, host *HostRun) (*Result, *CacheSession) {
	test.Helper()
	return buildOf(test, root, storeDirectory, host, throughRules())
}

// buildOf is throughBuild under rules.
func buildOf(
	test *testing.T,
	root string,
	storeDirectory string,
	host *HostRun,
	rules []rule.Rule,
) (*Result, *CacheSession) {
	test.Helper()
	return buildWith(test, root, windowsCachingAt(storeDirectory, rules), host, rules)
}

// windowsCachingAt is windows's cache in storeDirectory, keyed for rules.
func windowsCachingAt(storeDirectory string, rules []rule.Rule) *Caching {
	caching := cachingAt(storeDirectory, rules)
	// The build's keys hold its target, as cohere-go's do, so they never meet the host's.
	caching.Context.Build = append(caching.Context.Build, "GOOS=windows")
	return caching
}

// buildWith is buildOf with caching, windows's, as under `--no-cache`, whose caching has no store.
func buildWith(test *testing.T, root string, caching *Caching, host *HostRun, rules []rule.Rule) (*Result,
	*CacheSession,
) {
	test.Helper()
	session := NewCacheSession(caching, rules)
	session.RestoreFromHost(host)
	return buildIn(test, root, session, rules), session
}

// buildIn is the result of windows's run over root in session, loaded again as cohere-go loads an extra build, until no
// reload is asked.
func buildIn(test *testing.T, root string, session *CacheSession, rules []rule.Rule) *Result {
	test.Helper()
	for {
		loaded, loadError := load.PackagesCached(root, []string{"./..."}, []string{"GOWORK=off", "GOOS=windows"},
			nil, load.Caching{Restorer: session})
		if loadError != nil || len(loaded.Diagnostics) > 0 {
			test.Fatalf("loading windows's build: %v %+v", loadError, loaded.Diagnostics)
		}
		result, runError := Run(loaded.Packages, rules, Options{Cache: session, Withheld: loaded.Withheld,
			Bodiless: loaded.Bodiless})
		if runError != nil {
			test.Fatalf("running windows's build: %v", runError)
		}
		if len(result.Reloads) == 0 || !session.Reload(result.Reloads) {
			if len(result.Crashes) > 0 {
				test.Fatalf("windows's build crashed: %+v", result.Crashes)
			}
			return result
		}
	}
}

// throughPackage is the package of session's last load at path, failing the test when it has none.
func throughPackage(test *testing.T, session *CacheSession, path string) *packages.Package {
	test.Helper()
	for keyed := range session.keys {
		if keyed.PkgPath == path {
			return keyed
		}
	}
	test.Fatalf("the build keyed no package %s", path)
	return nil
}

// throughEntry is the entry session's store holds of the package at path under the package's first key in the
// session's last load, decoded, with that key, failing the test when the store holds none.
func throughEntry(test *testing.T, session *CacheSession, path string) (restoredPackage, cache.Key) {
	test.Helper()
	keyed := throughPackage(test, session, path)
	key := session.keys[keyed]
	restored, decodeError := decodedStoredEntry(test, session.caching.Store, session.known, keyed, key, true)
	if decodeError != nil {
		test.Fatalf("decoding the entry of %s: %v", path, decodeError)
	}
	return comparableRestored(restored), key
}

// The differential of a write-through (#b2t9xmf): the entry windows writes of a package it restored from the host's
// run, judged or left untouched by its walk (#qbvtkfm), decodes to the entry it writes when it checks the package from
// source itself, with the restore off and a store
// of its own: the same findings, facts, answers, reads and output digest, byte for byte, and placed answers that agree
// wherever both hold one. A digest that differed would have the package's importers hit after one run and miss after
// the other.
func TestAnEntryWrittenThroughIsTheOneTheBuildWritesFromSource(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeFiles(test, root, throughFiles)
	stores := test.TempDir()
	host := throughHost(test, root, filepath.Join(stores, "host"))
	through, throughSession := throughBuild(test, root, filepath.Join(stores, "through"), host)
	_, sourceSession := throughBuild(test, root, filepath.Join(stores, "source"), nil)
	for _, path := range []string{throughBasePath, throughUserPath} {
		if !slices.Contains(through.FromHost.Restored, path) {
			test.Fatalf("windows restored %q from the host, want %s among them", through.FromHost.Restored, path)
		}
	}
	// What the walk left untouched is written through as what it restored and judged (#qbvtkfm).
	if through.Cache.WrittenThrough != len(through.FromHost.Restored)+len(through.FromHost.Untouched) {
		test.Fatalf("windows wrote %d entries through of the %d it restored and the %d it left untouched, want "+
			"every one", through.Cache.WrittenThrough, len(through.FromHost.Restored), len(through.FromHost.Untouched))
	}
	if len(through.FromHost.Untouched) == 0 {
		test.Fatal("windows left nothing untouched, so no untouched entry is compared with its own")
	}
	// A held restore names every read's owner in the build (readsInBuild), so writing it through reports no problem.
	if len(through.Cache.Problems) > 0 {
		test.Errorf("windows reported problems writing through: %q", through.Cache.Problems)
	}
	placedCompared := 0
	for _, path := range append([]string{throughBasePath, throughUserPath}, through.FromHost.Untouched...) {
		written, writtenKey := throughEntry(test, throughSession, path)
		checked, checkedKey := throughEntry(test, sourceSession, path)
		if writtenKey != checkedKey {
			test.Fatalf("%s: the two builds keyed it %x and %x, want one key", path, writtenKey[:], checkedKey[:])
		}
		if !written.hasOutput || !checked.hasOutput || !bytes.Equal(written.output[:], checked.output[:]) {
			test.Errorf("%s: written through with output %x (held %t), checked from source with %x (held %t), want "+
				"the same digest", path, written.output[:], written.hasOutput, checked.output[:], checked.hasOutput)
		}
		// user reads Double's purity, an answer of base, so its entry holds that read, named in this build.
		if written.readsIncomplete || path == throughUserPath && len(written.reads) == 0 {
			test.Errorf("%s: written through with %d reads, incomplete %t, want every read named", path,
				len(written.reads), written.readsIncomplete)
		}
		// Placed answers are what each run held about the package, which follows the questions each asked
		// (demandOf), so the two agree at every place both hold an answer of one kind at, and differ only in which.
		disagreeing, compared := placedDisagreeing(written.placed, checked.placed)
		placedCompared += compared
		if len(disagreeing) > 0 {
			test.Errorf("%s: written through and checked from source, the placed answers disagree at %q", path,
				disagreeing)
		}
		written.placed, checked.placed = nil, nil
		if !reflect.DeepEqual(written, checked) {
			test.Errorf("%s: the entry written through\n%+v\nthe entry checked from source\n%+v", path, written,
				checked)
		}
	}
	// Agreement where both hold an answer says nothing when they hold none at one place.
	if placedCompared == 0 {
		test.Error("the entries written through and checked from source hold no placed answer at one place, so " +
			"none was compared")
	}
}

// The seam of a write-through (#b2t9xmf): an entry written through stands under the build's key only while
// everything its reads were judged against is as it was, which the key covers through every dependency's key. A
// comment edited in base leaves its output as it was and moves its key, so user's key moves with it, and the entry
// windows wrote through of user is never hit by its first key again; whatever windows does with user then, its
// findings are a run's that restores nothing from the host.
func TestAWrittenThroughEntryMissesOnceADependencysKeyMoves(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeFiles(test, root, throughFiles)
	stores := test.TempDir()
	hostStore, buildStore := filepath.Join(stores, "host"), filepath.Join(stores, "build")
	cold, coldSession := throughBuild(test, root, buildStore, throughHost(test, root, hostStore))
	if !slices.Contains(cold.FromHost.Restored, throughUserPath) || cold.Cache.WrittenThrough == 0 {
		test.Fatalf("windows restored %q and wrote %d through, want %s written through", cold.FromHost.Restored,
			cold.Cache.WrittenThrough, throughUserPath)
	}
	_, writtenKey := throughEntry(test, coldSession, throughUserPath)

	editFile(test, root, "base/base.go", replaced(test, "// Double is twice value.", "// Double is value times two."))
	edited, editedSession := throughBuild(test, root, buildStore, throughHost(test, root, hostStore))
	user := throughPackage(test, editedSession, throughUserPath)
	if editedSession.keys[user] == writtenKey {
		test.Fatalf("user's key stayed %x when base's comment moved, so its entry written through would stand",
			writtenKey[:])
	}
	if stored, hit := editedSession.stored[user]; hit && stored == writtenKey {
		test.Errorf("windows restored user by the first key of the entry it wrote through, %x", writtenKey[:])
	}
	reference, _ := throughBuild(test, root, filepath.Join(stores, "reference"), nil)
	if !reflect.DeepEqual(edited.Findings, reference.Findings) {
		test.Errorf("after the edit windows found\n%+v\nand a run restoring nothing from the host\n%+v",
			edited.Findings, reference.Findings)
	}
	if !slices.ContainsFunc(reference.Findings, func(finding Finding) bool {
		return strings.HasSuffix(finding.File, "user.go") && finding.Rule == throughRules()[0].Name
	}) {
		test.Errorf("windows found no printf finding in user.go, which the fixture plants: %+v", reference.Findings)
	}
}

// An extra build writing through a package whose record the host wrote to the same store writes a record holding no
// body of its own (#fq7dxvx): windows's records of base and user name the host's records, by their keys, and the
// bodies those hold, by their digests, and name the host's export data, so the store keeps one body and one export
// data for each, however many builds write the package through (#5s1x2hg).
func TestARecordWrittenThroughNamesTheHostsBody(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeFiles(test, root, throughFiles)
	store := filepath.Join(test.TempDir(), "shared")
	host, hostSession := throughHostSession(test, root, store)
	through, throughSession := throughBuild(test, root, store, host)
	if through.Cache.WrittenThrough == 0 {
		test.Fatal("windows wrote nothing through, so it tells nothing")
	}
	for _, path := range []string{throughBasePath, throughUserPath} {
		hostKey := hostSession.keys[throughPackage(test, hostSession, path)]
		hostRecord := storedRecordAt(test, hostSession.caching.Store, hostKey)
		_, throughKey := throughEntry(test, throughSession, path)
		throughRecord := storedRecordAt(test, throughSession.caching.Store, throughKey)
		if throughRecord.Inline != nil || !bytes.Equal(throughRecord.BodyAt, hostKey[:]) ||
			!bytes.Equal(throughRecord.Body, hostRecord.Body) {
			test.Errorf("%s: windows's record holds %d bytes of body and names %x at %x, want none held and the "+
				"host's %x at %x", path, len(throughRecord.Inline), throughRecord.Body, throughRecord.BodyAt,
				hostRecord.Body, hostKey[:])
		}
		if !bytes.Equal(throughRecord.ExportData, hostRecord.ExportData) {
			test.Errorf("%s: windows's record names the export data %x, the host's %x, want the host's", path,
				throughRecord.ExportData, hostRecord.ExportData)
		}
	}
}

// A record written through whose host's record is gone from the store, or holds another body, as the host's next run
// may rewrite it with more answers, is a miss, never an error and never a half restore (#fq7dxvx): windows's next run
// checks base from source, still hits user, whose host record stands, and finds what its first run found, with no
// problem said.
func TestARecordWrittenThroughWhoseHostRecordMovedIsAMiss(test *testing.T) {
	test.Parallel()

	for name, move := range map[string]func(test *testing.T, store *cache.Store, key cache.Key, path string){
		"removed": func(test *testing.T, _ *cache.Store, key cache.Key, path string) {
			name := key.String()
			if removeError := os.Remove(
				filepath.Join(identityDirectory(path, testsExecutable), name[:2], name),
			); removeError != nil {
				test.Fatal(removeError)
			}
		},
		"holding another body": func(test *testing.T, store *cache.Store, key cache.Key, _ string) {
			rewriteStoredEntry(test, store, key, func(entry *cacheEntry) { entry.Answers = nil })
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			root := test.TempDir()
			writeFiles(test, root, throughFiles)
			store := filepath.Join(test.TempDir(), "shared")
			host, hostSession := throughHostSession(test, root, store)
			first, _ := throughBuild(test, root, store, host)
			hostBase := hostSession.keys[throughPackage(test, hostSession, throughBasePath)]
			move(test, hostSession.caching.Store, hostBase, store)

			again, _ := throughBuild(test, root, store, nil)
			if again.Cache.Missed != 1 || len(again.Cache.Problems) != 0 {
				test.Fatalf("want base alone a miss and no problem, got %+v", again.Cache)
			}
			if !reflect.DeepEqual(again.Findings, first.Findings) {
				test.Fatalf("the run after\n%+v\nthe first run\n%+v", again.Findings, first.Findings)
			}
		})
	}
}
