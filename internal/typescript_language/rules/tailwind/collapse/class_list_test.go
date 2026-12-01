package tailwind

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// classListOracles are the `getClassList()` records BuildClassList is held to: the public theme and a
// synthetic one, on every machine. Two themes rather than one is what shows the list is built from the
// run's theme rather than from one measurement: they declare different `@theme` and `@utility` content, so
// a list carried over from either fails the other. The synthetic theme holds the shapes the public one
// doesn't write; see its header.
//
// Each records a digest per root rather than the list (#1mcvp3r): the test compares for equality, and the
// lists were about 1.5 MB a theme where the digests are 17 KB. How a class is assigned its root and how a
// root is digested is class_list.mjs's header. Regenerate from the repository root with, R being any
// directory whose node_modules holds tailwindcss 4.3.3, and `--check` after the digest file to write
// nothing and fail on a stale one:
//
//	T=internal/typescript_language/rules/tailwind/tools
//	D=internal/typescript_language/rules/tailwind/collapse/testdata
//	node $T/generate_suggestions/class_list.mjs $D/public_theme/theme.css $D/class_list_public_digests.txt \
//	    --resolve-root $R
//	node $T/generate_suggestions/class_list.mjs $D/class_list_theme/theme.css $D/class_list_synthetic_digests.txt \
//	    --resolve-root $R
//
// A red digest is read against Tailwind's lines for that root. The test prints ours for the first root that
// differs; save them to a file and add `--root <root> --ours <file>` to the theme's line above, which prints
// `-` before each line only Tailwind lists and `+` before each only ours does.
var classListOracles = []struct {
	name string
	file string
}{
	{name: "public", file: "class_list_public_digests.txt"},
	{name: "synthetic", file: "class_list_synthetic_digests.txt"},
}

// classListRecord is one theme's record: the entry point it was captured from, how many classes Tailwind
// listed, and each root's digest.
type classListRecord struct {
	entryPoint string
	classCount int
	digests    map[string]string
}

// TestClassListAgreesWithTailwind holds BuildClassList to Tailwind's own class list, class for class,
// with each class's modifiers compared as a set, by way of a digest per root.
func TestClassListAgreesWithTailwind(test *testing.T) {
	test.Parallel()
	for _, oracle := range classListOracles {
		test.Run(oracle.name, func(test *testing.T) {
			test.Parallel()
			record := readClassListRecord(test, oracle.file)
			system := oracleSystem(test, record.entryPoint)

			list := BuildClassList(system)
			linesByRoot, unrooted := classListLinesByRoot(list, record.digests)

			var moved []string
			var missing []string
			for root, digest := range record.digests {
				lines, listed := linesByRoot[root]
				switch {
				case !listed:
					missing = append(missing, root)
				case answerDigest(lines) != digest:
					moved = append(moved, root)
				}
			}
			reportClassListDifference(test, "roots whose classes or modifiers differ from Tailwind's", moved)
			reportClassListDifference(test, "roots Tailwind lists and nothing here does", missing)
			reportClassListDifference(test, "classes listed here under no root Tailwind lists", unrooted)
			if len(list) != record.classCount {
				test.Errorf("%d classes listed here, %d by Tailwind", len(list), record.classCount)
			}
			if len(moved) > 0 {
				sort.Strings(moved)
				test.Errorf("our lines for %s:\n\t%s", moved[0], strings.Join(linesByRoot[moved[0]], "\n\t"))
			}
			test.Logf("%d classes under %d roots, %d roots listed alike",
				len(list), len(record.digests), len(record.digests)-len(moved)-len(missing))
		})
	}
}

// readClassListRecord reads one theme's record: two header lines, the entry point and the class count, then
// a root, a tab and its digest on each line.
func readClassListRecord(test *testing.T, name string) classListRecord {
	test.Helper()
	text, readError := os.ReadFile(filepath.Join("testdata", name))
	if readError != nil {
		test.Fatalf("read %s: %v", name, readError)
	}
	record := classListRecord{classCount: -1, digests: map[string]string{}}
	for line := range strings.SplitSeq(string(text), "\n") {
		if header, isHeader := strings.CutPrefix(line, "# "); isHeader {
			if _, after, found := strings.Cut(header, " entry "); found {
				record.entryPoint = after
			}
			if count, isCount := strings.CutPrefix(header, "classes "); isCount {
				parsed, parseError := strconv.Atoi(count)
				if parseError != nil {
					test.Fatalf("%s counts its classes as %q: %v", name, count, parseError)
				}
				record.classCount = parsed
			}
			continue
		}
		if root, digest, found := strings.Cut(line, "\t"); found {
			record.digests[root] = digest
		}
	}
	if len(record.digests) == 0 || record.classCount < 0 {
		test.Fatalf("%s holds no digests or no class count", name)
	}
	return record
}

// classListLinesByRoot is each entry's line, `name<TAB>modifiers` as class_list.mjs writes it, under the
// longest recorded root the name equals or extends at a dash, each root's lines sorted, and the names of
// the entries under none. Grouping by the recorded roots rather than our own registrations is what makes it
// Tailwind's grouping: the generator puts a class under its longest functional root or under itself, and no
// root of the second kind extends one of the first, so the longest recorded root is the one it chose.
func classListLinesByRoot(list []ClassListEntry, digests map[string]string) (map[string][]string, []string) {
	linesByRoot := map[string][]string{}
	var unrooted []string
	for _, entry := range list {
		root := entry.Name
		for {
			if _, recorded := digests[root]; recorded {
				break
			}
			dash := strings.LastIndexByte(root, '-')
			if dash <= 0 {
				root = ""
				break
			}
			root = root[:dash]
		}
		if root == "" {
			unrooted = append(unrooted, entry.Name)
			continue
		}
		linesByRoot[root] = append(linesByRoot[root], entry.Name+"\t"+sortedModifiers(entry.Modifiers))
	}
	for _, lines := range linesByRoot {
		slices.Sort(lines)
	}
	return linesByRoot, unrooted
}

func sortedModifiers(modifiers []string) string {
	sorted := append([]string(nil), modifiers...)
	sort.Strings(sorted)
	return strings.Join(sorted, " ")
}

// reportClassListDifference fails with the first few of one kind of difference and how many there are.
func reportClassListDifference(test *testing.T, kind string, names []string) {
	test.Helper()
	if len(names) == 0 {
		return
	}
	sort.Strings(names)
	shown := names
	if len(shown) > 20 {
		shown = shown[:20]
	}
	test.Errorf("%d %s, starting with:\n  %s", len(names), kind, strings.Join(shown, "\n  "))
}
