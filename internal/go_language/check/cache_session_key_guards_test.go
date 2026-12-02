package check

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/cache"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rule"
)

// What a run keeps under KeyFor, gofmt's verdicts in the project's store, is read only by the executable and build that
// kept it: the key changes with the label, the cache's format, the executable and each part of the build, alone, and
// parts that run together differently never key alike, since a store is one per project root and another engine after
// an upgrade would otherwise read the old engine's verdicts (#q5zzg6g).
func TestAKeyForChangesWithEveryInput(test *testing.T) {
	test.Parallel()

	keyOf := func(label string, context cache.Context) [32]byte {
		return (&CacheSession{caching: &Caching{Context: context}}).KeyFor(label)
	}
	base := cache.Context{FormatVersion: "16", ExecutableIdentity: "engine",
		Build: []string{"GOOS=darwin", "GOARCH=arm64"}}
	baseKey := keyOf("gofmt verdicts", base)
	if baseKey == [32]byte{} {
		test.Fatal("the key is all zero, so every input keys alike")
	}
	changed := func(change func(context *cache.Context)) cache.Context {
		context := base
		context.Build = append([]string{}, base.Build...)
		change(&context)
		return context
	}
	for _, each := range []struct {
		name  string
		label string
		other cache.Context
	}{
		{"the label", "kept listing", base},
		{"the format", "gofmt verdicts", changed(func(context *cache.Context) { context.FormatVersion = "17" })},
		{"the executable", "gofmt verdicts", changed(func(context *cache.Context) {
			context.ExecutableIdentity = "newer"
		})},
		{"a part of the build", "gofmt verdicts", changed(func(context *cache.Context) {
			context.Build[1] = "GOARCH=amd64"
		})},
		{"the build's length", "gofmt verdicts", changed(func(context *cache.Context) {
			context.Build = append(context.Build, "CGO_ENABLED=0")
		})},
	} {
		if keyOf(each.label, each.other) == baseKey {
			test.Errorf("changing %s kept the key", each.name)
		}
	}
	// Two lists whose parts run together alike: the zero byte ending each part keeps them apart.
	joined := keyOf("a", changed(func(context *cache.Context) { context.FormatVersion = "bc" }))
	split := keyOf("ab", changed(func(context *cache.Context) { context.FormatVersion = "c" }))
	if joined == split {
		test.Error("a label and format of a and bc key as ab and c do")
	}
}

// The host's session of a run with extra builds keys every package it loads for the keep (keptKeys). A second restore,
// after the long-line wrap wrote a file, whose keys fail leaves none of the first load's kept, since the keep would
// hand the builds the first load's digests, of bytes the wrap replaced (#q5zzg6g).
func TestARestoreWhoseKeysFailKeepsNoKeysOfTheLoadBeforeForTheBuilds(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeFiles(test, root, map[string]string{
		"go.mod":       "module example.com/twice\n\ngo 1.24\n",
		"base/base.go": "package base\n\n// Value is one.\nfunc Value() int { return 1 }\n",
		"user/user.go": "package user\n\nimport \"example.com/twice/base\"\n\n// Twice is two.\n" +
			"func Twice() int { return base.Value() * 2 }\n",
	})
	rules := []rule.Rule{structtagRule}
	session := NewCacheSession(testCaching(test, rules), rules)
	session.KeepForBuilds()
	loaded, loadError := load.PackagesCached(root, []string{"./..."}, []string{"GOWORK=off"}, nil,
		load.Caching{Restorer: session, Listings: session})
	if loadError != nil {
		test.Fatalf("loading %s: %v", root, loadError)
	}
	if session.keptKeys == nil || len(session.keptKeys.Keys) == 0 {
		test.Fatal("the first restore kept no keys for the builds, so the second could not leave them behind")
	}
	if removeError := os.Remove(filepath.Join(root, "base", "base.go")); removeError != nil {
		test.Fatal(removeError)
	}
	var reachable []*packages.Package
	packages.Visit(loaded.Packages, nil, func(visited *packages.Package) { reachable = append(reachable, visited) })
	session.Restore(load.LoaderSource, LoadedSizes(reachable), reachable, loaded.Packages, loaded.FolderPackages)
	if session.keptKeys != nil {
		test.Errorf("the restore whose keys failed kept %d keys of the load before for the builds",
			len(session.keptKeys.Keys))
	}
}
