// Package class_lists reads whole class lists out of a source tree, the one harvest tools/generate_variant
// sends to Tailwind and the corpus tests read back.
//
// One harvest rather than two, because the variant oracle records Tailwind's answers for a tree's lists
// without copying the lists themselves: a test pairs each answer with a list by its place in the harvest, so
// the test and the generator must cut the tree into the same lists in the same order, and Sha256 is what
// tells them they did.
package class_lists

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/text"
)

// classAttributePattern finds the static class strings this corpus is built from.
//
// Deliberately narrower than internal/rules/tailwind's ClassLiteralReader, and it must stay
// narrower rather than try to catch up. That reader resolves callees, template literals and
// variable-name patterns through a real TypeScript AST, and the classes it recovers from an
// interpolated template are fragments rather than lists a user wrote. What this fixture needs is
// whole class lists exactly as written, because a list is the unit Tailwind sorts. A quoted
// attribute value is the one form guaranteed to be a complete list, so that is the only form
// harvested. Missing a list costs corpus size, which is measurable; harvesting a fragment costs
// correctness of the comparison, which is not.
var classAttributePattern = regexp.MustCompile(`(?:class|className)\s*=\s*"([^"\n{}$]+)"`)

// Harvest reads whole class lists out of a repository's source tree, at most maximum of them, or every
// one when maximum is zero.
//
// Sorted and deduplicated before truncation so the fixture is reproducible: a filesystem walk is
// ordered, but "the first 1,200 lists found" would still change whenever a file was added, and a
// fixture that churns on unrelated edits stops being read. The same order is what makes the first
// lists of a tree a prefix of every longer harvest of it, so a test reading the whole tree finds the
// generator's lists at its start.
func Harvest(sourceRoot string, maximum int) ([][]string, error) {
	seen := map[string]bool{}
	var keys []string

	walkError := filepath.WalkDir(sourceRoot, func(path string, entry os.DirEntry, pathError error) error {
		if pathError != nil {
			// A tree this large has directories the walker cannot enter, and none of them hold
			// class literals. Failing the whole harvest on one of them would make the fixture
			// depend on the permissions of a directory it does not read.
			return nil
		}
		if entry.IsDir() {
			switch entry.Name() {
			case "node_modules", ".git", ".next", "dist", "build", "coverage", "data":
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(path) {
		case ".tsx", ".ts", ".jsx", ".js":
		default:
			return nil
		}

		contents, readError := os.ReadFile(path)
		if readError != nil {
			// A file that vanished or can't be read mid-walk costs the corpus one file's lists, as an
			// unreadable directory does, and failing the harvest on it would make the fixture depend on it.
			return nil
		}

		for _, match := range classAttributePattern.FindAllSubmatch(contents, -1) {
			classes := text.WhitespaceFields(string(match[1]))
			// A single class has no order to get wrong, and a list that repeats a class is
			// `no-duplicate-classes`'s finding rather than an ordering question. Both would pass
			// any comparator and inflate the agreement count without testing it.
			if len(classes) < 2 || hasRepeat(classes) {
				continue
			}
			key := strings.Join(classes, " ")
			if seen[key] {
				continue
			}
			seen[key] = true
			keys = append(keys, key)
		}
		return nil
	})
	if walkError != nil {
		return nil, walkError
	}

	sort.Strings(keys)
	if maximum > 0 && len(keys) > maximum {
		keys = keys[:maximum]
	}

	classLists := make([][]string, 0, len(keys))
	for _, key := range keys {
		classLists = append(classLists, text.WhitespaceFields(key))
	}
	return classLists, nil
}

// Sha256 is the digest an answer set records of the lists it answers: the SHA-256, in hex, of the lists a
// line each, classes joined by one space. A tree regenerated under an answer set recorded for another one
// fails on it, rather than pairing each answer with whatever list now holds its place.
func Sha256(classLists [][]string) string {
	var lines strings.Builder
	for _, classes := range classLists {
		lines.WriteString(strings.Join(classes, " "))
		lines.WriteString("\n")
	}
	sum := sha256.Sum256([]byte(lines.String()))
	return hex.EncodeToString(sum[:])
}

// Answered is the lists an answer set was recorded for: the first count lists of the tree at sourceRoot,
// whose Sha256 the set recorded as digest. A tree holding fewer, or other, lists than the ones answered
// is an error, so no answer is ever paired with a list it was not recorded for.
func Answered(sourceRoot string, count int, digest string) ([][]string, error) {
	if count < 1 {
		return nil, fmt.Errorf("the answers for %s answer no list", sourceRoot)
	}
	classLists, harvestError := Harvest(sourceRoot, count)
	if harvestError != nil {
		return nil, harvestError
	}
	if len(classLists) != count {
		return nil, fmt.Errorf("%s holds %d class lists and the answers are for %d", sourceRoot, len(classLists), count)
	}
	if harvested := Sha256(classLists); harvested != digest {
		return nil, fmt.Errorf(
			"the first %d class lists of %s digest to %s and the answers were recorded for %s: regenerate them",
			count, sourceRoot, harvested, digest,
		)
	}
	return classLists, nil
}

// hasRepeat reports whether a class list names the same class twice.
func hasRepeat(classes []string) bool {
	seen := make(map[string]bool, len(classes))
	for _, class := range classes {
		if seen[class] {
			return true
		}
		seen[class] = true
	}
	return false
}
