package driver

import (
	"fmt"
	"path/filepath"

	"github.com/system-inc/cohere/internal/cache_directory"
)

// A run keeps one cache folder, at its run root (#f2dnhaz): each project's run discovery starts is a process of its
// own, started in its project, so the run that discovered hands each its folder below the root's, For(root, project),
// in cache_directory.Variable, as it hands it the settings file (projectChildEnvironment). The project's run keeps
// its table, content pack and notes there, and cohere-go and cohere-swift, given the run's environment, keep theirs
// there too. A run handed none is its own run root, as a person's run inside a project is.
//
// The variable is trusted only from a parent, as swift_toolchain.go trusts the Swift values, but by the child's mark
// rather than by a pid: a parent sets it in each project's run's environment and in no other, writing over any value
// it was itself given, so a run that is one of discovery's children (projectKindVariable) holds its parent's value,
// and every other run, one from a shell above all, drops what it inherited before anything reads it or starts a
// process. The Swift values need the pid because a run publishes them into its whole tree, where only the pid tells
// whose they are; this one is never passed on from a run that discovered.

// takeHandedCacheDirectory keeps the cache directory this run's parent handed it, when the run is one of discovery's
// children, and drops the variable otherwise, before anything reads it or starts a process that would be given it. A
// handed value that is no absolute path is an error, which refuses the run: it is a parent's bug, and a cache read
// against the working directory would be neither the folder the parent chose nor the project's own.
//
// Mutates: invocation the handed directory is the run's, read by cacheDirectory
func takeHandedCacheDirectory(invocation *cohereInvocation) error {
	handed := invocation.environmentValue(cache_directory.Variable)
	outsideTree := invocation.environmentValue(cache_directory.OutsideTreeVariable) == "1"
	if handed == "" || invocation.environmentValue(projectKindVariable) == "" {
		invocation.unsetEnvironment(cache_directory.Variable)
		invocation.unsetEnvironment(cache_directory.OutsideTreeVariable)
		return nil
	}
	// The root is unknown until the run locates its project (locateHandedCacheRoot), and a handed value names its
	// directory whatever the root.
	directory, handedError := cache_directory.Handed("", handed)
	if handedError != nil {
		return handedError
	}
	invocation.handedCacheDirectory = directory
	invocation.cacheOutsideTree = outsideTree
	return nil
}

// takeGivenCacheDirectory makes given, `--cache-directory`'s value, the run root's cache folder in place of
// `<root>/.cache/cohere` (#hc8kmzc): every cache the run keeps lives under it, a nested repository's format record
// included, and each project's run discovery starts is handed its folder there, as For spells it below the root's,
// with the mark that its own nested repositories' records belong there too. A judge step then writes nothing into the
// tree it judges, so it can run beside other steps. A relative path is refused, since it would follow the working
// directory, which is how a cache lands where nobody meant it.
//
// Mutates: invocation the given folder is the run's, read by cacheDirectory and projectCacheDirectory
func takeGivenCacheDirectory(invocation *cohereInvocation, given string) error {
	if given == "" {
		return nil
	}
	if !filepath.IsAbs(given) {
		return fmt.Errorf("--cache-directory is %q, a relative path, and must be absolute, since a relative folder "+
			"would follow the directory each process runs in", given)
	}
	invocation.handedCacheDirectory = filepath.Clean(given)
	invocation.cacheOutsideTree = true
	// For the engines this run starts itself, which read the variable whatever their mark; discovery's project runs are
	// each handed a folder of their own below it (projectChildEnvironment).
	invocation.setEnvironment(cache_directory.Variable, invocation.handedCacheDirectory)
	invocation.setEnvironment(cache_directory.OutsideTreeVariable, "1")
	return nil
}

// locateHandedCacheRoot names the project the handed cache directory is for, the run's located root, so a cache asked
// for any other root, a nested repository's format record above all, is that root's own.
//
// Mutates: invocation the handed directory's project is the run's located root
func locateHandedCacheRoot(invocation *cohereInvocation, location projectLocation, locateError error) {
	if invocation.handedCacheDirectory != "" && locateError == nil {
		invocation.handedCacheRoot = filepath.Clean(location.Root)
	}
}

// cacheDirectory is the cache directory this run keeps for the project at root: the one its parent handed it when root
// is its located project's, and root's own, For(root, "."), for every other root and for a run handed none.
//
// A run whose folder came from `--cache-directory` keeps every root below its located project, a nested repository's,
// under that folder at the root's path from there (cache_directory.Under), so no cache lands in the tree.
func (invocation *cohereInvocation) cacheDirectory(root string) string {
	if invocation.handedCacheDirectory != "" && filepath.Clean(root) == invocation.handedCacheRoot {
		return invocation.handedCacheDirectory
	}
	if invocation.cacheOutsideTree && invocation.handedCacheRoot != "" {
		relative, relativeError := filepath.Rel(invocation.handedCacheRoot, filepath.Clean(root))
		if relativeError == nil && filepath.IsLocal(relative) {
			return cache_directory.Under(invocation.handedCacheDirectory, filepath.ToSlash(relative))
		}
	}
	return cache_directory.For(root, ".")
}

// projectCacheDirectory is the cache directory of project, a path below runRoot that discovery found, which the run
// hands that project's run: For(runRoot, project), or, under `--cache-directory`, the same path below the given folder.
func (invocation *cohereInvocation) projectCacheDirectory(runRoot string, project string) string {
	if invocation.cacheOutsideTree && invocation.handedCacheDirectory != "" {
		return cache_directory.Under(invocation.handedCacheDirectory, project)
	}
	return cache_directory.For(runRoot, project)
}
