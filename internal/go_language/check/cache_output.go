package check

import (
	"bytes"
	"cmp"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/objectpath"

	"github.com/system-inc/cohere/internal/go_language/cache"
)

// outputDigest is what an importer can read of a package, hashed by value: the digest of its API (exportDigest), then
// every fact it exported, slot by slot in order of slot name, the object facts sorted by objectpath, type and the
// digest of the fact's value (factValueDigest), the package facts by type and value digest. Two runs that give a
// package the same digest give every importer the same types and the same facts, so an importer whose own inputs did
// not move need not be analyzed again (see CacheSession.secondKey). It is never a digest of bytes, since the export
// data's bytes move with how the package's dependencies were loaded and a fact's with what gob encoded before it,
// while what an importer reads did not move (#z14ch7c).
//
// Positions are left out because a body edit that moves a line moves every later declaration's position, which is in
// the export data, while what an importer's rules conclude does not depend on it. That rests on a census of every
// registered analyzer and what each requires, at x/tools v0.50.0 and staticcheck v0.8.1 and over our own rules, read
// again at x/tools v0.53.0 through its diff, whose only new position reads are of a package's own files for its fixes
// (#0dqtgdd): of everything that reads a position (Position, PositionFor, DisplayPosition, a token.Pos formatted into a
// message), only vet's structtag puts another package's position into a finding, a duplicated tag's "also at" file and
// line, which can be a field of a struct embedded from another package, and it says so (rule.NamedPlace). The rest read
// positions of the package's own nodes (scannererr, sqlrowserr, hostport, lostcancel, SA5005), only to ask which of its
// own files a node is in (code.IsGenerated, code.IsInTest, our own rules' file maps), or as Related information
// (SA9008, SA4023 and others), which newFinding drops. And no fact type holds a position. The census sampled two kinds
// rather than reading every one: a diagnostic placed at an imported object, and a fix that edits another package's
// file. So the guard is positionDependent, which needs no list: a package with any such finding never takes the second
// key.
func outputDigest(export cache.Key, analyses map[string]analysisFacts) cache.Key {
	parts := [][]byte{[]byte("output"), export[:]}
	for _, slot := range slices.Sorted(maps.Keys(analyses)) {
		facts := analyses[slot]
		objectFacts := slices.Clone(facts.objectFacts)
		slices.SortFunc(objectFacts, func(left, right objectFactDigest) int {
			return cmp.Or(cmp.Compare(left.path, right.path), compareFactDigests(left.fact, right.fact))
		})
		packageFacts := slices.Clone(facts.packageFacts)
		slices.SortFunc(packageFacts, compareFactDigests)
		parts = append(parts, []byte(slot), []byte(strconv.Itoa(len(objectFacts))))
		for _, objectFact := range objectFacts {
			parts = append(parts, []byte(objectFact.path), []byte(objectFact.fact.typeName), objectFact.fact.value[:])
		}
		parts = append(parts, []byte(strconv.Itoa(len(packageFacts))))
		for _, packageFact := range packageFacts {
			parts = append(parts, []byte(packageFact.typeName), packageFact.value[:])
		}
	}
	return cache.DigestOf(parts...)
}

// analysisFacts are the facts one analyzer exported on one package, as outputDigest reads them: by value.
type analysisFacts struct {
	objectFacts  []objectFactDigest
	packageFacts []factDigest
}

// objectFactDigest is a fact about one object of the package, by the object's objectpath, as outputDigest reads it.
type objectFactDigest struct {
	path objectpath.Path
	fact factDigest
}

// factDigest is one fact as outputDigest reads it: its type's name, which factTypeName gives, and the digest of its
// value (factValueDigest).
type factDigest struct {
	typeName string
	value    cache.Key
}

// compareFactDigests orders two facts by their type's name, then by their value's digest.
func compareFactDigests(left factDigest, right factDigest) int {
	return cmp.Or(cmp.Compare(left.typeName, right.typeName), bytes.Compare(left.value[:], right.value[:]))
}

// positionDependent reports whether a finding of saved can change with a line of another package, by naming a file of
// it (see namesForeignFile). Such a package is analyzed again whenever anything below it changes, as without the early
// cutoff, since its importers' outputs say nothing about where their declarations are.
func positionDependent(saved *packages.Package, analyses map[string]storedAnalysis, known *knownFiles) bool {
	own := ownFiles(saved)
	for _, stored := range analyses {
		for _, finding := range stored.Findings {
			if namesForeignFile(finding, own, known) {
				return true
			}
		}
	}
	return false
}

// restoredPositionDependent is positionDependent of a restored package's entry, read from its analyses as decoded.
func restoredPositionDependent(saved *packages.Package, restored *restoredPackage, known *knownFiles) bool {
	own := ownFiles(saved)
	for _, analysis := range restored.analyses {
		for _, finding := range analysis.findings {
			if namesForeignFile(finding, own, known) {
				return true
			}
		}
	}
	return false
}

// ownFiles is every file of owner's, of each kind the load lists.
func ownFiles(owner *packages.Package) map[string]bool {
	own := map[string]bool{}
	for _, files := range [][]string{owner.GoFiles, owner.CompiledGoFiles, owner.OtherFiles, owner.EmbedFiles,
		owner.IgnoredFiles} {
		for _, file := range files {
			own[file] = true
		}
	}
	return own
}

// namesForeignFile reports whether finding names a file that is not one of own, its package's: its rule says its
// message does (Finding.NamedFiles), one of its fixes edits one, or its message names a file of known, those the load
// holds, by its absolute path or by its path relative to the finding's own directory, a trailing `:line` or
// `:line:column` aside. The words are read for a rule that says nothing, and no further than that: a path relative to
// some other directory reads as no file, or as another, which only the rule knows.
func namesForeignFile(finding Finding, own map[string]bool, known *knownFiles) bool {
	return reachesForeignFile(finding, own) || messageNamesForeignFile(finding, own, known)
}

// reachesForeignFile reports whether finding holds a file not of own, one its rule says its message names or one a fix
// of it edits.
func reachesForeignFile(finding Finding, own map[string]bool) bool {
	return slices.ContainsFunc(finding.NamedFiles, func(named string) bool { return !own[named] }) ||
		editsForeignFile(finding, own)
}

// messageNamesForeignFile reports whether finding's message names a file of known that is not one of own (namedFiles),
// which reads only its message and the file it is in.
func messageNamesForeignFile(finding Finding, own map[string]bool, known *knownFiles) bool {
	for _, named := range namedFiles(finding, known.baseNames) {
		if known.paths[named] && !own[named] {
			return true
		}
	}
	return false
}

// editsForeignFile reports whether one of finding's fixes edits a file not of own.
func editsForeignFile(finding Finding, own map[string]bool) bool {
	for _, suggestion := range finding.Suggestions {
		for _, edit := range suggestion.Edits {
			if !own[edit.File] {
				return true
			}
		}
	}
	return false
}

// namedFiles are the paths a finding's message may name of files whose base names are among baseNames, each word of it
// with a trailing `:line` or `:line:column` taken off, made absolute against the directory of the finding's file when
// it is relative. A word whose base name no file has is passed over unjoined: cleaning a path keeps its last element,
// so its path could name no file, except when that element is `.` or `..`, which cleaning folds into the elements
// before it, and such a word is always made a path.
func namedFiles(finding Finding, baseNames map[string]bool) []string {
	// The words are read in place, never gathered into a slice, since most findings name no file and every finding
	// of a package whose reads are recorded is read here (#b2t9xmf).
	var named []string
	for word := range strings.FieldsFuncSeq(finding.Message, func(character rune) bool {
		return unicode.IsSpace(character) || strings.ContainsRune("\"'`()[]{},;", character)
	}) {
		word = strings.TrimSuffix(word, ".")
		for range 2 {
			index := strings.LastIndexByte(word, ':')
			if index < 0 {
				break
			}
			if _, numberError := strconv.Atoi(word[index+1:]); numberError != nil {
				break
			}
			word = word[:index]
		}
		if word == "" {
			continue
		}
		if base := filepath.Base(word); base != "." && base != ".." && !baseNames[base] {
			continue
		}
		if !filepath.IsAbs(word) {
			word = filepath.Join(filepath.Dir(finding.File), word)
		}
		named = append(named, filepath.Clean(word))
	}
	return named
}
