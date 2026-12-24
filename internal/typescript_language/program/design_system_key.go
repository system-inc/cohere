package program

import (
	"crypto/sha256"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// DesignSystemKey is what the design-system rules' findings depend on beyond a file's own bytes: every path
// the design system read, present or absent, with what was there. A Tailwind rule's answer on an unchanged
// file can move when a stylesheet does, when a new `@utility` or theme token lands, or when a candidate entry
// point that was missing appears, and each of those is a path in this set (#35nqkwc).
//
// It is checked rather than rebuilt: the next run re-hashes these paths, which costs a few stat calls and a
// few small reads, and replays the design-system rules only if every one still holds. Building the design
// system to compare it would cost the run the replay exists to skip.
type DesignSystemKey struct {
	// Reads are the paths, each once, in path order, so what was read decides the key and never the order.
	Reads []DesignSystemKeyRead

	// Fingerprint covers every read, so entries can say which design system their findings were produced
	// under. Never zero for a real key: zero is how an entry says its findings were produced under none.
	Fingerprint [sha256.Size]byte
}

// DesignSystemKeyRead is one path and what was there: nothing, a directory, or a file, with the hash of its text as a
// reader is given it (rule.HashReadText), zero for one that can't be read. Path is anchored (PathAnchor), so the
// fingerprint over it is one for every spelling of the project root (#547dhjz).
type DesignSystemKeyRead struct {
	Path      string
	Present   bool
	Directory bool
	Hash      [sha256.Size]byte
}

// designSystemKeyFromReads keys the reads a load made. It declines, returning false, when any path moved between the
// load asking about it and this hashing it: when what is there now isn't what every answer said, by its kind or by the
// text its reader was given. A key over anything else replays a finding against a stylesheet nobody read (#nc01k2q).
func designSystemKeyFromReads(reads []rule.FileRead, anchor PathAnchor) (*DesignSystemKey, bool) {
	hashed := make([]DesignSystemKeyRead, 0, len(reads))
	for _, read := range reads {
		current, kind := readDesignSystemPath(read.Path)
		if read.Kinds&kind == 0 || read.IsRead && read.Text != current.Hash {
			return nil, false
		}
		current.Path = anchor.Stable(read.Path)
		hashed = append(hashed, current)
	}
	return designSystemKeyOver(hashed)
}

// joinedWith is the key of both keys' reads, false when they disagree on what is at a path. Findings made under either
// are true while the joined key holds, since it holds only while both do.
func (key *DesignSystemKey) joinedWith(other *DesignSystemKey) (*DesignSystemKey, bool) {
	return designSystemKeyOver(slices.Concat(key.Reads, other.Reads))
}

// designSystemKeyOver is the key over reads, each path once and in path order, false when two of them disagree on what
// is at one path.
func designSystemKeyOver(reads []DesignSystemKeyRead) (*DesignSystemKey, bool) {
	ordered := slices.Compact(slices.SortedStableFunc(
		slices.Values(reads),
		func(left DesignSystemKeyRead, right DesignSystemKeyRead) int {
			return strings.Compare(left.Path, right.Path)
		},
	))
	for index := 1; index < len(ordered); index++ {
		if ordered[index].Path == ordered[index-1].Path {
			return nil, false
		}
	}
	return &DesignSystemKey{Reads: ordered, Fingerprint: designSystemFingerprint(ordered)}, true
}

// emptyDesignSystemKey is the key of a run whose rules never loaded the design system. Its findings depend on
// no stylesheet, so any later state of the stylesheets leaves them true.
func emptyDesignSystemKey() *DesignSystemKey {
	return &DesignSystemKey{Fingerprint: designSystemFingerprint(nil)}
}

// stillHolds reports whether every path is as recorded, each read where anchor spells it.
func (key *DesignSystemKey) stillHolds(anchor PathAnchor) bool {
	if key == nil || key.Fingerprint == ([sha256.Size]byte{}) || key.Fingerprint != designSystemFingerprint(key.Reads) {
		return false
	}
	for _, recorded := range key.Reads {
		current, _ := readDesignSystemPath(anchor.Spelled(recorded.Path))
		current.Path = recorded.Path
		if current != recorded {
			return false
		}
	}
	return true
}

// readDesignSystemPath is what is at path now, and its kind, asked of the file system the design system's loader asks,
// so what the loader can't tell from a missing file is missing here too: a link to nothing, or a path that runs through
// a file. What the loader is never told is left out, so none of it is noticed: what a directory holds and where a link
// leads. The loader asks about each file by its own path, and that path has a read of its own.
func readDesignSystemPath(path string) (DesignSystemKeyRead, rule.PathKinds) {
	disk := osvfs.FS()
	kind := rule.PathKindOf(disk.Stat(tspath.RootedPath(path)))
	read := DesignSystemKeyRead{
		Path:      path,
		Present:   kind != rule.NothingThere,
		Directory: kind == rule.DirectoryThere,
	}
	if kind == rule.FileThere {
		if contents, isRead := disk.ReadFile(tspath.RootedFilePath(path)); isRead {
			read.Hash = rule.HashReadText(contents)
		}
	}
	return read, kind
}

func designSystemFingerprint(reads []DesignSystemKeyRead) [sha256.Size]byte {
	hash := sha256.New()
	hash.Write([]byte("design system key 3\x00"))
	for _, read := range reads {
		hash.Write([]byte(read.Path + "\x00"))
		flags := byte(0)
		if read.Present {
			flags |= 1
		}
		if read.Directory {
			flags |= 2
		}
		hash.Write([]byte{flags})
		hash.Write(read.Hash[:])
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
