package front_door

import (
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
	if handed == "" {
		return nil
	}
	if invocation.environmentValue(projectKindVariable) == "" {
		invocation.unsetEnvironment(cache_directory.Variable)
		return nil
	}
	// The root is unknown until the run locates its project (locateHandedCacheRoot), and a handed value names its
	// directory whatever the root.
	directory, handedError := cache_directory.Handed("", handed)
	if handedError != nil {
		return handedError
	}
	invocation.handedCacheDirectory = directory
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
func (invocation *cohereInvocation) cacheDirectory(root string) string {
	if invocation.handedCacheDirectory != "" && filepath.Clean(root) == invocation.handedCacheRoot {
		return invocation.handedCacheDirectory
	}
	return cache_directory.For(root, ".")
}
