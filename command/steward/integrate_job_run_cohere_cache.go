package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/cache_directory"
	treestamp "github.com/system-inc/steward-go/source/tree"
)

// runnerCohereCacheVariable is Loom's runner's name for the folder it keeps cohere's own cache in across integrate jobs
// on Shackler (#0g9pbgt): `LOOM_CACHE_<NAME>_SHARED` for the cache it names `cohere`, as runnerSharedCacheVariable is
// the Go cache's and release's SwiftEngineSharedVariable cohere-swift's binaries'. The self-check runs cohere at the
// copied tree's root, which keeps its cache at `<tree>/.cache/cohere` (cache_directory.For), every project's under it,
// so this one link keeps swift_language's beside the root's (#f2dnhaz). The copy cleans the tree, so with none
// declared every self-check starts cold: about 229 s a job, where a Mac measured 222 s cold, most of it
// building cohere-swift into the cache's swift-build, and 1 s warm. Keeping it is safe: two builds of cohere from the
// same source are the same bytes, and the run cache keys on the binary, so a change to cohere's own code runs cold.
const runnerCohereCacheVariable = "LOOM_CACHE_COHERE_SHARED"

// linkCohereCache sets up the cohere cache the self-check runs on, just before it runs, and says which it is. With
// runnerCohereCacheVariable naming a folder, `<tree>/.cache/cohere` is made a link to it, the folder made when
// missing, so the self-check reads and writes what earlier integrations left there. A link already there, an earlier
// job's, is made anew, which removes the link alone and never what it names; anything else there is the tree's own,
// committed by what is judged, and refused rather than replaced. Unset or empty, nothing is made, and the self-check
// runs on the tree's own cache, empty since the copy cleaned it. It returns the exit code.
func (job *integrateJobRun) linkCohereCache() int {
	place := cache_directory.For(job.tree, ".")
	declared := strings.TrimSpace(os.Getenv(runnerCohereCacheVariable))
	if declared == "" {
		job.say("cohere cache the tree's own, %s, emptied by the copy, so the self-check runs cold", place)
		return 0
	}
	if !filepath.IsAbs(declared) {
		fmt.Fprintf(job.errorStream, "steward: %s=%q is no folder's whole path, so the self-check has no cohere "+
			"cache to keep\n", runnerCohereCacheVariable, declared)
		return 1
	}
	information, statError := os.Lstat(place)
	switch {
	case statError == nil && information.Mode()&fs.ModeSymlink != 0:
		if removeError := os.Remove(place); removeError != nil {
			fmt.Fprintf(job.errorStream, "steward: removing an earlier job's link at %s: %v\n", place, removeError)
			return 1
		}
	case statError == nil:
		fmt.Fprintf(job.errorStream, "steward: %s is the tree's own, not a link, so the self-check won't "+
			"replace it with the runner's cohere cache %s (%s)\n", place, declared, runnerCohereCacheVariable)
		return 1
	case !errors.Is(statError, fs.ErrNotExist):
		fmt.Fprintf(job.errorStream, "steward: reading %s before linking the runner's cohere cache: %v\n", place,
			statError)
		return 1
	}
	for _, directory := range []string{declared, filepath.Dir(place)} {
		if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
			fmt.Fprintf(job.errorStream, "steward: making %s for the self-check's cohere cache: %v\n", directory,
				makeError)
			return 1
		}
	}
	if linkError := os.Symlink(declared, place); linkError != nil {
		fmt.Fprintf(job.errorStream, "steward: linking %s to the runner's cohere cache %s: %v\n", place, declared,
			linkError)
		return 1
	}
	job.say("cohere cache the runner's kept cohere cache, %s, linked at %s and kept between integrations", declared,
		place)
	return 0
}

// The self-check runs before the tests (#1j7qd09), and a run of cohere makes its caches in the tree it checks: the run
// root's `.cache`, where linkCohereCache sets up the runner's link or the tree's own cache, and a nested repository's
// own, since a run makes the cache of every submodule the root declares (driver's prepareNestedCacheDirectories),
// the compiler's at `libraries/typescript_go/.cache/cohere` though the run never reads it. A cold cohere --no-fix on
// cohere's tree wrote nothing else: every path's time read the same before and after it, the compiler's among them.
// Left in, each folder is a path the stamp doesn't hold, and the tree off its stamp before the tests refuses the job
// (sayTree), so the self-check takes back what it made.

// cohereCacheFolder is the folder a cohere run makes its caches in at tree, a copied tree's root.
func cohereCacheFolder(tree string) string {
	return filepath.Dir(cache_directory.For(tree, "."))
}

// absentCohereCacheFolders is cohereCacheFolder of each copied tree that holds none yet, which withdrawCohereCaches
// removes once the self-check ends: a folder already there is no one the self-check made, and is left for the walk
// before the tests to name.
func (job *integrateJobRun) absentCohereCacheFolders() []string {
	absent := []string{}
	for _, tree := range job.copiedTrees(job.typeScriptPin()) {
		folder := cohereCacheFolder(tree)
		if _, statError := os.Lstat(folder); errors.Is(statError, fs.ErrNotExist) {
			absent = append(absent, folder)
		}
	}
	return absent
}

// withdrawCohereCaches removes each of absent the self-check made, the runner's link removed as a link and never what
// it names, and gives the root of each tree it was made in its stamp back (treestamp.StampRoot), so the tree the tests
// run on is the one the copy stamped. It says what it removed and returns the exit code: a folder it can't remove, or a
// root it can't restamp, refuses the job, which the walk before the tests would refuse anyway, saying less.
func (job *integrateJobRun) withdrawCohereCaches(absent []string) int {
	started := time.Now()
	removed := []string{}
	for _, folder := range absent {
		if _, statError := os.Lstat(folder); errors.Is(statError, fs.ErrNotExist) {
			continue
		}
		// os.RemoveAll removes a symbolic link inside it as the link, so the runner's kept cache it names stays whole.
		if removeError := os.RemoveAll(folder); removeError != nil {
			fmt.Fprintf(
				job.errorStream,
				"steward: removing the self-check's cohere cache folder %s before the tests: %v\n",
				folder,
				removeError,
			)
			return 1
		}
		if stampError := treestamp.StampRoot(filepath.Dir(folder), gitOutput); stampError != nil {
			fmt.Fprintf(
				job.errorStream,
				"steward: giving %s its stamp back once the self-check's cache left it: %v\n",
				filepath.Dir(folder),
				stampError,
			)
			return 1
		}
		removed = append(removed, folder)
	}
	if len(removed) == 0 {
		job.say("cohere cache withdrawn none: the self-check made no cache folder in the copied trees")
		return 0
	}
	job.say("cohere cache withdrawn before the tests: %s, each tree's root given its stamp back (%s)",
		strings.Join(removed, ", "), integrateJobSeconds(time.Since(started)))
	return 0
}
