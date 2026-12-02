package tailwind

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// classListOracles are the `getClassList()` records BuildClassList is held to: the public theme and a
// synthetic one, on every machine. Two themes rather than one is what shows the list is built from the
// run's theme rather than from one measurement: they declare different `@theme` and `@utility` content, so
// a list carried over from either fails the other. The synthetic theme holds the shapes the public one
// doesn't write; see its header.
//
// Each records Tailwind's list itself (#fje72wc), a root to a line, its classes written as the root and its
// values and a value list several roots share written once under a name, which keeps the public theme's
// 23,740 classes to 23 KB. The synthetic record is written beside the public one: only the 53 roots whose
// classes differ and the 16 it lists nothing under, 9 KB, with every other root read from the public
// record. Those roots are what makes the two lists differ, so they are what shows the theme is read, and
// the roots the themes share are still each held on both. How a class is assigned its root and how a record
// reads is class_list.mjs's header. Regenerate from the repository root with, R being any directory whose
// node_modules holds tailwindcss 4.3.3, the public record first, and `--check` after the record to write
// nothing and fail on a stale one:
//
//	T=internal/typescript_language/rules/tailwind/tools
//	D=internal/typescript_language/rules/tailwind/collapse/testdata
//	node $T/generate_suggestions/class_list.mjs $D/public_theme/theme.css $D/class_list_public.txt \
//	    --resolve-root $R
//	node $T/generate_suggestions/class_list.mjs $D/class_list_theme/theme.css $D/class_list_synthetic.txt \
//	    --resolve-root $R --beside $D/class_list_public.txt
var classListOracles = []struct {
	name string
	file string
}{
	{name: "public", file: "class_list_public.txt"},
	{name: "synthetic", file: "class_list_synthetic.txt"},
}

// classListRecord is one theme's record: the entry point it was captured from, and under each root the
// classes Tailwind lists, each with the modifiers it accepts, sorted and joined by spaces.
type classListRecord struct {
	entryPoint string
	classes    map[string]map[string]string
}

// TestClassListAgreesWithTailwind holds BuildClassList to Tailwind's own class list, class for class,
// with each class's modifiers compared as a set. A red names each root whose classes part and prints the
// classes only Tailwind lists, those only ours does, and those whose modifiers differ.
func TestClassListAgreesWithTailwind(test *testing.T) {
	test.Parallel()
	for _, oracle := range classListOracles {
		test.Run(oracle.name, func(test *testing.T) {
			test.Parallel()
			record := readClassListRecord(test, oracle.file)
			system := oracleSystem(test, record.entryPoint)

			list := BuildClassList(system)
			ours, unrooted := classListByRoot(list, record.classes)

			// Every root ours lists is a recorded one, since classListByRoot groups by the recorded roots.
			var roots []string
			for root := range record.classes {
				roots = append(roots, root)
			}
			sort.Strings(roots)
			var differences []string
			for _, root := range roots {
				if difference := classListRootDifference(root, record.classes[root], ours[root]); difference != "" {
					differences = append(differences, difference)
				}
			}
			if len(differences) > 0 {
				shown := differences
				if len(shown) > 5 {
					shown = shown[:5]
				}
				test.Errorf("%d roots whose classes or modifiers differ from Tailwind's, `-` before a class only "+
					"Tailwind lists, `+` before one only ours does, `~` before one whose modifiers differ:\n%s",
					len(differences), strings.Join(shown, ""))
			}
			if len(unrooted) > 0 {
				sort.Strings(unrooted)
				shown := unrooted
				if len(shown) > 20 {
					shown = shown[:20]
				}
				test.Errorf("%d classes listed here under no root Tailwind lists, starting with:\n  %s",
					len(unrooted), strings.Join(shown, "\n  "))
			}
			test.Logf("%d classes under %d roots, %d roots listed alike",
				len(list), len(record.classes), len(record.classes)-len(differences))
		})
	}
}

// classListRootDifference is how one root's classes part, ours from Tailwind's, a line for each class that
// differs under a line naming the root, at most ten of them; or empty when they agree.
func classListRootDifference(root string, tailwind map[string]string, ours map[string]string) string {
	var lines []string
	for name, modifiers := range tailwind {
		ourModifiers, listed := ours[name]
		switch {
		case !listed:
			lines = append(lines, fmt.Sprintf("- %s%s", name, modifierSuffix(modifiers)))
		case ourModifiers != modifiers:
			lines = append(lines, fmt.Sprintf("~ %s: Tailwind %s, ours %s",
				name, modifierWords(modifiers), modifierWords(ourModifiers)))
		}
	}
	for name, modifiers := range ours {
		if _, listed := tailwind[name]; !listed {
			lines = append(lines, fmt.Sprintf("+ %s%s", name, modifierSuffix(modifiers)))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	// Sorted by class, so a class's `-`, `+` or `~` reads in the same place on every run.
	sort.Slice(lines, func(left, right int) bool { return lines[left][2:] < lines[right][2:] })
	shown := lines
	if len(shown) > 10 {
		shown = append(shown[:10:10], fmt.Sprintf("and %d more", len(lines)-10))
	}
	return fmt.Sprintf("  %s: Tailwind lists %d, ours %d\n    %s\n",
		root, len(tailwind), len(ours), strings.Join(shown, "\n    "))
}

// modifierSuffix is a class's modifiers as the record writes them, after a slash, or nothing for none.
func modifierSuffix(modifiers string) string {
	if modifiers == "" {
		return ""
	}
	return " / " + modifiers
}

// modifierWords is a class's modifiers after a slash, or a word saying it accepts none.
func modifierWords(modifiers string) string {
	if modifiers == "" {
		return "no modifiers"
	}
	return "/ " + modifiers
}

// readClassListRecord reads one theme's record, which class_list.mjs's header describes: a header line
// naming the entry point, each shared list, `{name} = values`, and then each root's line, `root: values`
// with `/ modifiers` after them when the classes accept any, or the root alone. A line beginning with spaces
// continues the one above. A record written `# beside` another is that record's roots with its own in their
// place, less each it writes `(unlisted)`.
func readClassListRecord(test *testing.T, name string) classListRecord {
	test.Helper()
	text, readError := os.ReadFile(filepath.Join("testdata", name))
	if readError != nil {
		test.Fatalf("read %s: %v", name, readError)
	}
	var lines []string
	for line := range strings.SplitSeq(string(text), "\n") {
		if strings.HasPrefix(line, " ") && len(lines) > 0 {
			lines[len(lines)-1] += " " + strings.TrimSpace(line)
			continue
		}
		lines = append(lines, line)
	}

	record := classListRecord{classes: map[string]map[string]string{}}
	var beside string
	var unlisted []string
	sharedLists := map[string][]string{}
	// expand is a line's tokens with each shared list's name replaced by its values.
	expand := func(tokens []string) []string {
		var values []string
		for _, token := range tokens {
			if !strings.HasPrefix(token, "{") {
				values = append(values, token)
				continue
			}
			shared, defined := sharedLists[token]
			if !defined {
				test.Fatalf("%s names %s before writing it", name, token)
			}
			values = append(values, shared...)
		}
		return values
	}
	for _, line := range lines {
		if header, isHeader := strings.CutPrefix(line, "# "); isHeader {
			if _, after, found := strings.Cut(header, " entry "); found {
				record.entryPoint = after
			}
			if besideName, isBeside := strings.CutPrefix(header, "beside "); isBeside {
				beside = besideName
			}
			continue
		}
		if line == "" {
			continue
		}
		if listName, values, isShared := strings.Cut(line, " = "); isShared && strings.HasPrefix(listName, "{") {
			sharedLists[listName] = strings.Fields(values)
			continue
		}
		root, written, hasValues := strings.Cut(line, ": ")
		if written == "(unlisted)" {
			unlisted = append(unlisted, root)
			continue
		}
		valueTokens, modifierTokens := []string{"(bare)"}, []string(nil)
		if hasValues {
			fields := strings.Fields(written)
			valueTokens = fields
			if slash := slices.Index(fields, "/"); slash != -1 {
				valueTokens, modifierTokens = fields[:slash], fields[slash+1:]
			}
		}
		modifiers := expand(modifierTokens)
		sort.Strings(modifiers)
		joined := strings.Join(modifiers, " ")
		if record.classes[root] == nil {
			record.classes[root] = map[string]string{}
		}
		for _, value := range expand(valueTokens) {
			class := root + "-" + value
			if value == "(bare)" {
				class = root
			}
			if _, repeated := record.classes[root][class]; repeated {
				test.Fatalf("%s lists %s twice", name, class)
			}
			record.classes[root][class] = joined
		}
	}
	if beside != "" {
		besideRecord := readClassListRecord(test, beside)
		for root, classes := range besideRecord.classes {
			if _, written := record.classes[root]; !written {
				record.classes[root] = classes
			}
		}
		for _, root := range unlisted {
			if _, listed := besideRecord.classes[root]; !listed {
				test.Fatalf("%s writes %s unlisted, which %s does not list either", name, root, beside)
			}
			delete(record.classes, root)
		}
	} else if len(unlisted) > 0 {
		test.Fatalf("%s writes %s unlisted beside no other record", name, unlisted[0])
	}
	if len(record.classes) == 0 {
		test.Fatalf("%s lists no classes", name)
	}
	return record
}

// classListByRoot is each entry under the longest recorded root its name equals or extends at a dash, with
// its modifiers sorted and joined by spaces, and the names of the entries under none. Grouping by the
// recorded roots rather than our own registrations is what makes it Tailwind's grouping: the generator puts
// a class under its longest functional root or under itself, and no root of the second kind extends one of
// the first, so the longest recorded root is the one it chose.
func classListByRoot(
	list []ClassListEntry,
	recorded map[string]map[string]string,
) (map[string]map[string]string, []string) {
	byRoot := map[string]map[string]string{}
	var unrooted []string
	for _, entry := range list {
		root := entry.Name
		for {
			if _, isRecorded := recorded[root]; isRecorded {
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
		modifiers := append([]string(nil), entry.Modifiers...)
		sort.Strings(modifiers)
		if byRoot[root] == nil {
			byRoot[root] = map[string]string{}
		}
		byRoot[root][entry.Name] = strings.Join(modifiers, " ")
	}
	return byRoot, unrooted
}
