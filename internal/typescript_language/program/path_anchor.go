package program

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
)

// PathAnchor names paths relative to a project root, so that what the caches store and hash does not depend
// on how the root was spelled (#547dhjz).
//
// One directory can have several absolute spellings: on macOS /tmp is a symbolic link to /private/tmp, and a
// project under a linked directory is reached through the link from one shell and through its target from
// another. Every cache entry and fingerprint used to hold the spelled path, and the cache directory, inside the
// project, is the same directory under every spelling. So a run from the other spelling missed everything
// and then rewrote the files the first spelling's next run would read: alternating, every run checked every
// file, and nothing said why.
//
// A path under the root, reached through either the spelling this run was given or the root's resolved
// target, is stored as "root:" and its path below the root, slash separated. Any other path is stored as it
// is. The compiler names files by a key that is lowercased on a case-insensitive file system, so both roots
// are matched in that form too, there and nowhere else: on a disk that tells names apart by case, the lowercase
// form is another folder's path. Reading back, a stored path is joined to the root as this run spells it, so
// everything in memory, and everything printed, stays in the caller's spelling.
type PathAnchor struct {
	spelled  string
	resolved string

	// prefixes are the roots a path below one starts with, each ending in its separator: both roots, as
	// spelled and, where the compiler lowercases its keys, in that slash form. Computed once, since
	// fingerprints ask per file.
	prefixes []string
}

// stablePrefix marks a path stored relative to the root.
const stablePrefix = "root:"

// NewPathAnchor anchors paths at root, as this run spells it, on this machine's disk. A root whose target cannot be
// resolved is anchored at its spelling alone.
func NewPathAnchor(root string) PathAnchor {
	return NewPathAnchorOn(root, osvfs.FS().CaseSensitivity())
}

// NewPathAnchorOn is NewPathAnchor on a file system of caseSensitivity, as the compiler asks it of the one it reads.
func NewPathAnchorOn(root string, caseSensitivity tspath.CaseSensitivity) PathAnchor {
	anchor := PathAnchor{spelled: filepath.Clean(root)}
	if resolved, resolveSymlinksError := filepath.EvalSymlinks(root); resolveSymlinksError == nil {
		anchor.resolved = filepath.Clean(resolved)
	}
	seen := map[string]bool{}
	for _, candidate := range []string{anchor.spelled, anchor.resolved} {
		if candidate == "" {
			continue
		}
		forms := []string{candidate, filepath.ToSlash(candidate)}
		if caseSensitivity == tspath.CaseInsensitive {
			forms = append(forms, strings.ToLower(filepath.ToSlash(candidate)))
		}
		for _, form := range forms {
			for _, separator := range []string{string(filepath.Separator), "/"} {
				prefix := strings.TrimSuffix(form, separator) + separator
				if !seen[prefix] {
					seen[prefix] = true
					anchor.prefixes = append(anchor.prefixes, prefix)
				}
			}
		}
	}
	return anchor
}

// Root is the root as this run spells it.
func (anchor PathAnchor) Root() string { return anchor.spelled }

// Resolved is the root's target with every symbolic link resolved, or its spelling when that failed. A key
// that must be the same for every spelling of one directory is built from this.
func (anchor PathAnchor) Resolved() string {
	if anchor.resolved == "" {
		return anchor.spelled
	}
	return anchor.resolved
}

// Stable is path as the caches store and hash it: below the root, "root:" and its slash path from there, by
// either spelling of the root, or its lowercase form where the compiler names files by one; anywhere else, unchanged.
// The zero anchor changes nothing.
func (anchor PathAnchor) Stable(path string) string {
	for _, prefix := range anchor.prefixes {
		if below, found := strings.CutPrefix(path, prefix); found {
			return stablePrefix + filepath.ToSlash(below)
		}
		if path == prefix[:len(prefix)-1] {
			return stablePrefix
		}
	}
	return path
}

// withoutRoot is text with the root taken out of each path in it, for text that quotes paths among other things
// (rule.Bound.OptionsText), so it reads alike wherever the tree sits. Each spelling of the root leaves a mark of its
// own, unlike Stable's one, so two texts that name one folder by a link and by its target stay two.
func (anchor PathAnchor) withoutRoot(text string) string {
	marks := map[string]string{}
	var roots []string
	for _, spelling := range []struct{ root, mark string }{
		{filepath.ToSlash(anchor.spelled), stablePrefix},
		{filepath.ToSlash(anchor.resolved), "resolved " + stablePrefix},
		{strings.ToLower(filepath.ToSlash(anchor.spelled)), "lowercase " + stablePrefix},
		{strings.ToLower(filepath.ToSlash(anchor.resolved)), "lowercase resolved " + stablePrefix},
	} {
		// A root of one character is in every path, and so names none.
		if root := strings.TrimSuffix(spelling.root, "/"); len(root) > 1 && marks[root] == "" {
			marks[root] = spelling.mark
			roots = append(roots, root)
		}
	}
	// The longest first: a target can hold its link's path, as /private/tmp does /tmp.
	slices.SortStableFunc(roots, func(first, second string) int { return len(second) - len(first) })
	anchored := text
	for _, root := range roots {
		anchored = strings.ReplaceAll(anchored, root+"/", marks[root])
		anchored = strings.ReplaceAll(anchored, `"`+root+`"`, `"`+marks[root]+`"`)
	}
	return anchored
}

// Spelled is a stored path as this run spells it: one below the root joined to the root as given, and any
// other as it was stored.
func (anchor PathAnchor) Spelled(stored string) string {
	below, found := strings.CutPrefix(stored, stablePrefix)
	if !found {
		return stored
	}
	return filepath.Join(anchor.spelled, filepath.FromSlash(below))
}
