package program

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"slices"
)

// KeptPartsSection is what the rules that keep parts (rule.Rule.AnswerKept) kept of each project file, in a file of the
// cache table of its own. Only a run where such a rule needs a part or a question reads it: on a run where no key moved
// the findings cache alone says every answer holds (LintCache.PartsKeys).
//
// It and the findings are two files, so a run stopped between them leaves one a run newer than the other. Each part
// carries its own key, and a file's questions replay it only when the digest of their answers is the one its findings
// entry holds, which covers the questions too, so neither order makes a stale entry match.
//
// It holds each part's key and place, and the packs hold the parts' bytes (KeptPack). An edit moves many keys, since
// each covers all its file's types can depend on, and few of the parts under them.
type KeptPartsSection struct {
	Packs []KeptPack
	Rules []KeptRuleParts
}

// KeptPack is a file of parts' bytes, one after another. It is written once, under a name made of its contents, and
// never changed, so an edit writes the parts whose bytes moved and no others, and two runs at once can't write into
// each other's. Size is how long it was written, and Checksum its CRC-32C, which a read holds it to: a power cut can
// leave a file of the right name and length with other bytes in it.
type KeptPack struct {
	Name     string
	Size     int
	Checksum uint32
}

// maximumKeptPacks is how many packs a run may leave. One more, or more dead bytes than live ones, and every part is
// written into one pack again, so the packs never outgrow twice what they hold and a read opens few files.
const maximumKeptPacks = 16

// keptPacksPattern is every pack in a cache table's folder.
const keptPacksPattern = "parts-*.pack"

// KeptRuleParts is one rule's parts and questions.
type KeptRuleParts struct {
	Rule string

	// Key is everything a part rests on beside its file: the findings key, which holds the running cohere and the
	// compiler's options, and the rule's own options. Parts under another key are dropped whole.
	Key [sha256.Size]byte

	// Outside is the part for the files that aren't the project's, its Key zero when none was kept.
	Outside KeptPart

	// Files is each project file's part, by path.
	Files map[string]KeptPart

	// Asked is what each file asked when it was last judged, by path, a file that asked nothing left out: its entry
	// says so (askedNothing).
	Asked map[string][]byte
}

// mapPaths is a copy of the section with path applied to every file it names, nil for none.
func (section *KeptPartsSection) mapPaths(path func(string) string) *KeptPartsSection {
	if section == nil {
		return nil
	}
	mapped := &KeptPartsSection{Packs: section.Packs, Rules: make([]KeptRuleParts, len(section.Rules))}
	for index, kept := range section.Rules {
		files := make(map[string]KeptPart, len(kept.Files))
		for name, part := range kept.Files {
			files[path(name)] = part
		}
		asked := make(map[string][]byte, len(kept.Asked))
		for name, questions := range kept.Asked {
			asked[path(name)] = questions
		}
		kept.Files, kept.Asked = files, asked
		mapped.Rules[index] = kept
	}
	return mapped
}

// eachPart is every part of the section, the outside ones too, in one order whatever a map gives, each replaced by what
// visit makes of it.
func (section *KeptPartsSection) eachPart(visit func(part KeptPart) (KeptPart, error)) error {
	for index := range section.Rules {
		kept := &section.Rules[index]
		outside, outsideError := visit(kept.Outside)
		if outsideError != nil {
			return outsideError
		}
		kept.Outside = outside
		names := make([]string, 0, len(kept.Files))
		for name := range kept.Files {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			part, partError := visit(kept.Files[name])
			if partError != nil {
				return partError
			}
			kept.Files[name] = part
		}
	}
	return nil
}

// writePacks writes into directory the bytes of every part that is in no pack yet, and says in each part where it is.
// The section names its packs after it, and each part its place in one.
func (section *KeptPartsSection) writePacks(directory string) error {
	written, live := 0, 0
	for _, pack := range section.Packs {
		written += pack.Size
	}
	// Ignored: a visit that only counts never fails.
	_ = section.eachPart(func(part KeptPart) (KeptPart, error) {
		live += part.End - part.Start
		return part, nil
	})
	if len(section.Packs) >= maximumKeptPacks || written > 2*live {
		section.Packs = nil
		// Ignored: as above.
		_ = section.eachPart(func(part KeptPart) (KeptPart, error) {
			return KeptPart{Key: part.Key, bytes: part.bytes}, nil
		})
	}

	var contents []byte
	pack := len(section.Packs) + 1
	// Ignored: as above.
	_ = section.eachPart(func(part KeptPart) (KeptPart, error) {
		if part.Pack == 0 && len(part.bytes) != 0 {
			start := len(contents)
			contents = append(contents, part.bytes...)
			return KeptPart{Key: part.Key, Pack: pack, Start: start, End: len(contents), bytes: part.bytes}, nil
		}
		return part, nil
	})
	if len(contents) == 0 {
		return nil
	}
	sum := sha256.Sum256(contents)
	name := fmt.Sprintf("parts-%x.pack", sum[:12])
	section.Packs = append(slices.Clone(section.Packs), KeptPack{
		Name:     name,
		Size:     len(contents),
		Checksum: crc32.Checksum(contents, castagnoli),
	})
	return writeCacheTableFile(filepath.Join(directory, name), contents)
}

// readPacks gives each part its bytes from the packs in directory. A pack that is gone, of another length or of other
// bytes fails the whole section, since nothing then says which parts it held.
func (section *KeptPartsSection) readPacks(directory string) error {
	packs := make([][]byte, len(section.Packs))
	for index, pack := range section.Packs {
		contents, readError := os.ReadFile(filepath.Join(directory, filepath.Base(pack.Name)))
		if readError != nil {
			return readError
		}
		if len(contents) != pack.Size {
			return fmt.Errorf("%s is %d bytes, written as %d", pack.Name, len(contents), pack.Size)
		}
		if crc32.Checksum(contents, castagnoli) != pack.Checksum {
			return fmt.Errorf("%s holds other bytes than were written", pack.Name)
		}
		packs[index] = contents
	}
	return section.eachPart(func(part KeptPart) (KeptPart, error) {
		if part.Pack == 0 {
			return part, nil
		}
		if part.Pack < 0 || part.Pack > len(packs) || part.Start < 0 || part.End < part.Start ||
			part.End > len(packs[part.Pack-1]) {
			return part, errors.New("a part is past the end of its pack")
		}
		located := part
		located.bytes = packs[part.Pack-1][part.Start:part.End:part.End]
		return located, nil
	})
}

// removeOtherPacks removes from directory every pack section doesn't name, once its table is in place. A run still
// reading the table before it finds one gone and reads the files again.
func (section *KeptPartsSection) removeOtherPacks(directory string) {
	// Ignored: Glob fails only on a malformed pattern, which only a directory holding an unclosed [ makes, and then the
	// packs stay.
	names, _ := filepath.Glob(filepath.Join(directory, keptPacksPattern))
	for _, name := range names {
		if !slices.ContainsFunc(section.Packs, func(pack KeptPack) bool { return pack.Name == filepath.Base(name) }) {
			// Ignored: a pack that won't go is named by no table, and the next write tries again.
			os.Remove(name)
		}
	}
}
