package go_language

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/go_language/rules"
)

// lockedElsewhere are a module whose held package declares Held, which near copies and far copies through between,
// importing between alone. Nothing here gives Held a lock, so no build finds a copy of one: a case gives it one on
// windows. steady imports nothing, and marker's windows file is what makes the run check windows at all.
var lockedElsewhere = map[string]string{
	"go.mod": "module example.com/locked\n\ngo 1.24\n",
	"held/held.go": "// Package held declares Held.\npackage held\n\n// Held is copied.\n" +
		"type Held struct{ State int }\n",
	"near/near.go": "// Package near copies held's Held.\npackage near\n\nimport \"example.com/locked/held\"\n\n" +
		"// Copy copies given.\nfunc Copy(given *held.Held) held.Held { return *given }\n",
	"between/between.go": "// Package between holds a Held.\npackage between\n\n" +
		"import \"example.com/locked/held\"\n\n// Outer holds one.\n" +
		"type Outer struct{ Inner held.Held }\n\n// Make makes one.\nfunc Make() *Outer { return &Outer{} }\n",
	"far/far.go": "// Package far copies a Held it never names.\npackage far\n\n" +
		"import \"example.com/locked/between\"\n\n// Copy copies what between makes.\n" +
		"func Copy() between.Outer {\n\tmade := between.Make()\n\treturn *made\n}\n",
	"steady/steady.go": "// Package steady is every build's.\npackage steady\n\n// One is one.\n" +
		"func One() int { return 1 }\n",
	"marker/marker.go": "// Package marker has a windows file.\npackage marker\n\n// Two is two.\n" +
		"func Two() int { return 2 }\n",
	"marker/marker_windows.go": "package marker\n\n// Three is three.\nfunc Three() int { return 3 }\n",
}

// heldLock gives Held the methods that make it a lock.
const heldLock = "package held\n\n// Lock locks.\nfunc (held *Held) Lock() { held.State++ }\n\n" +
	"// Unlock unlocks.\nfunc (held *Held) Unlock() { held.State-- }\n"

// lockCopies are the names of the files run found a copy of a lock in, sorted.
func lockCopies(run buildRun) []string {
	var files []string
	for _, finding := range run.result.Findings {
		if strings.HasSuffix(finding.Rule, "copylocks") {
			files = append(files, filepath.Base(finding.File))
		}
	}
	slices.Sort(files)
	return files
}

// requireCopiesOnWindowsAlone requires pipeline's windows build to find the copies of a lock in want, and its host's
// build none.
func requireCopiesOnWindowsAlone(test *testing.T, pipeline *pipeline, when string, want ...string) {
	test.Helper()
	host, windows := lockCopies(pipeline.buildRuns[0]), lockCopies(buildRunOf(test, pipeline, "windows"))
	if len(host) > 0 || !slices.Equal(windows, want) {
		test.Errorf("%s, the host found a copied lock in %q and windows in %q, want none and %q", when, host, windows,
			want)
	}
}

// A go flags overlay can add the change only another platform sees (#8ckjpag), and the walk visits what is above it
// by the bytes go compiles, never the disk's: Held is a lock on windows alone, by a file the overlay adds to held
// whose name says windows, or whose build line does. An overlay that replaces a file on the disk is refused, so an
// added file is the one shape there is. windows finds the copy in near, which imports held, and the one in far,
// which reaches it through between. The first run's replacement gives Held no lock, and it is then edited under the
// same overlay, so a run with the store must tell the replacement's new bytes from its old ones.
// Not parallel: it sets the go environment of the process, which every go command of the run in it reads
func TestAnOverlaysChangeOnAnotherPlatformIsFoundAboveIt(test *testing.T) {
	for _, each := range []struct {
		name string
		// added is the name of the file the overlay adds to held, and its replacement's own, which must say the same
		// platform, and buildLine what each of the replacement's contents starts with.
		added     string
		buildLine string
	}{
		{"a file whose name says windows", "lock_windows.go", ""},
		{"a file whose build line says windows", "lock.go", "//go:build windows\n\n"},
	} {
		// Not parallel: it sets the go environment of the process, which every go command of the run in it reads
		test.Run(each.name, func(test *testing.T) {
			root := test.TempDir()
			writeFixtureFiles(test, root, lockedElsewhere)
			// Below testdata, which no walk of go's or the census's enters, so it is a member by the overlay alone.
			replacement := "replacements/testdata/" + each.added
			writeFixtureFiles(test, root, map[string]string{replacement: each.buildLine + "package held\n"})
			setFlagsOverlay(test, map[string]string{
				filepath.Join(root, "held", each.added): filepath.Join(root, filepath.FromSlash(replacement)),
			})

			before, _, _, _ := runOverExiting(test, root, rules.All(), nil, "--no-fix")
			requireCopiesOnWindowsAlone(test, before, "before the replacement is edited")

			writeFixtureFiles(test, root, map[string]string{replacement: each.buildLine + heldLock})
			warm, _, _, _ := runOverExiting(test, root, rules.All(), nil, "--no-fix")
			requireCopiesOnWindowsAlone(test, warm, "with the store of the run before", "far.go", "near.go")

			// With the store the host restored held, unchanged for it, so windows took it as changed for want of an
			// entry. With none the host keeps one, and its inputs are what windows tells held apart by.
			cold, _, _, _ := runOverExiting(test, root, rules.All(), nil, "--no-fix", "--no-cache")
			requireCopiesOnWindowsAlone(test, cold, "with no store", "far.go", "near.go")
			untouched := buildRunOf(test, cold, "windows").result.FromHost.Untouched
			if !slices.Contains(untouched, "example.com/locked/steady") {
				test.Errorf("windows left %q untouched, want steady among them, or no walk decided the case", untouched)
			}
		})
	}
}

// An editor's save checks no build but answers with one file's text (documentation/contract/Contract.md, #8ckjpag), so
// a change in its buffer that makes a mistake on another platform alone is no part of its answer: the save starts no
// extra build, and the next run over the saved text finds the copies windows alone sees, near's and far's.
func TestASaveLeavesAnotherPlatformsMistakesToTheNextRun(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeFixtureFiles(test, root, lockedElsewhere)
	writeFixtureFiles(test, root, map[string]string{
		"held/guard_other.go": "//go:build !windows\n\npackage held\n\n// Guard is no lock here.\n" +
			"type Guard struct{ State int }\n",
		"held/guard_windows.go": "package held\n\n// Guard is a lock.\ntype Guard struct{ State int }\n\n" +
			"// Lock locks.\nfunc (guard *Guard) Lock() { guard.State++ }\n\n" +
			"// Unlock unlocks.\nfunc (guard *Guard) Unlock() { guard.State-- }\n",
	})
	before, _, _, _ := runOverExiting(test, root, rules.All(), nil, "--no-fix")
	requireCopiesOnWindowsAlone(test, before, "before the save")

	saved := filepath.Join(root, "held", "held.go")
	buffer := "// Package held declares Held.\npackage held\n\n// Held is copied.\ntype Held struct{ State Guard }\n"
	var loaded []string
	answer, noted := saveConfigured(test, root, saved, []byte(buffer), func(pipeline *pipeline) {
		pipeline.extraBuildLoads = func(extra project.Build) { loaded = append(loaded, extra.String()) }
	})
	if answer != buffer || len(loaded) > 0 || strings.Contains(noted, "lock") {
		test.Errorf("the save answered\n%s\nloaded %q beside the host's build and noted\n%s\nwant its buffer, no "+
			"build and nothing of a lock", answer, loaded, noted)
	}
	if onDisk, readError := os.ReadFile(saved); readError != nil || string(onDisk) != lockedElsewhere["held/held.go"] {
		test.Fatalf("the save wrote the file, %v:\n%s", readError, onDisk)
	}

	writeFixtureFiles(test, root, map[string]string{"held/held.go": answer})
	after, _, _, _ := runOverExiting(test, root, rules.All(), nil, "--no-fix")
	requireCopiesOnWindowsAlone(test, after, "once the save is on the disk", "far.go", "near.go")
	// The save's load stored held as saved, so the run above restored it, and windows took it as changed for want of
	// the host's entry. With no store the host keeps one, and its inputs are what windows tells held apart by.
	cold, _, _, _ := runOverExiting(test, root, rules.All(), nil, "--no-fix", "--no-cache")
	requireCopiesOnWindowsAlone(test, cold, "once it is, with no store", "far.go", "near.go")
}
