// Command generate_verbs writes policy/Verbs.txt, policy/NotVerbs.txt and `policy/Verbs.NOTICE` from Princeton
// WordNet 3.1. Download its database, https://wordnetcode.princeton.edu/wn3.1.dict.tar.gz, and run this from the
// module root:
//
//	go run ./policy/tools/generate_verbs <path to wn3.1.dict.tar.gz>
//
// The archive is checked against its digest below, so another version is a reviewed change to this file and to the
// lists together, never a silent one.
//
// A word is kept when it is two or more lowercase ASCII letters and nothing else, so a phrase (`check_out`), a name,
// `x-ray` and a letter alone drop.
//
// A word is no verb when WordNet has it as a noun, an adjective or an adverb and never as a verb, Words.txt holds it,
// since a word no spelling list holds is one nobody writes, and Words.txt lacks its `-ing` form. The last is a second
// opinion on what people use as a verb: WordNet has snapshot only as a noun, and `snapshotting` says otherwise. The
// words are listed by what WordNet has each as: a thing, a noun; a quality, an adjective or an adverb; or both.
//
// A verb and a second word that WordNet has as one verb, `check_out`, is kept beside its verb where Words.txt holds the
// two written together, `checkout`, since only that spelling has to be told apart.
package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/system-inc/cohere/policy"
)

// archiveDigest is the SHA-256 of the archive the lists were generated from.
const archiveDigest = "3f7d8be8ef6ecc7167d39b10d66954ec734280b5bdcd57f7d9eafe429d11c22a"

// The archive's files this reads, by name: a part of speech's words, each sense's use count, and the irregular forms.
const (
	verbIndex      = "index.verb"
	nounIndex      = "index.noun"
	adjectiveIndex = "index.adj"
	adverbIndex    = "index.adv"
	senseIndex     = "index.sense"
	verbForms      = "verb.exc"
)

// verbSenseType is how a sense's key says it is a verb's: the digit after the word's `%`.
const verbSenseType = "2"

// licenseLinePrefix opens each line of the license an index file begins with: two spaces, then the line's number.
const licenseLinePrefix = "  "

func main() {
	if len(os.Args) != 2 {
		// Ignored: the exit code below says the run failed even when standard error cannot.
		fmt.Fprintln(os.Stderr, "usage: go run ./policy/tools/generate_verbs <path to wn3.1.dict.tar.gz>")
		os.Exit(2)
	}
	if runError := run(os.Args[1]); runError != nil {
		// Ignored: the exit code below says the run failed even when standard error cannot.
		fmt.Fprintln(os.Stderr, runError)
		os.Exit(1)
	}
}

// run writes the three files from the archive at archivePath.
func run(archivePath string) error {
	archive, readError := os.ReadFile(archivePath)
	if readError != nil {
		return readError
	}
	digest := sha256.Sum256(archive)
	if found := hex.EncodeToString(digest[:]); found != archiveDigest {
		return fmt.Errorf("%s has the digest %s, and the lists come from %s", archivePath, found, archiveDigest)
	}
	files, filesError := filesOf(archive)
	if filesError != nil {
		return filesError
	}
	verbLines, verbsError := verbLinesOf(files)
	if verbsError != nil {
		return verbsError
	}
	notVerbs := notVerbsOf(files)
	outputs := map[string]string{
		"policy/Verbs.txt": listOf([]string{
			"# The English verbs of one word, the most used first, each with how often WordNet's texts use it as a verb and",
			"# then its irregular forms. A plus opens a word WordNet joins to the verb to make another, `check +out`,",
			"# where Words.txt has the two written as one.",
		}, verbLines),
		"policy/NotVerbs.txt": listOf([]string{
			"# The words that are no verb: a noun, an adjective or an adverb in WordNet, held by policy/Words.txt, whose",
			"# `-ing` form Words.txt lacks. One a line, sorted, under what WordNet has it as: a thing is a noun, and a",
			"# quality an adjective or an adverb.",
		}, notVerbs),
		"policy/Verbs.NOTICE": noticeOf(files[verbIndex]),
	}
	for _, name := range slices.Sorted(maps.Keys(outputs)) {
		if writeError := os.WriteFile(name, []byte(outputs[name]), 0o644); writeError != nil {
			return writeError
		}
	}
	_, printError := fmt.Printf(
		"wrote %d lines of verbs and %d of words that are no verb\n", len(verbLines), len(notVerbs))
	return printError
}

// filesOf is the contents of each file this reads, by name.
func filesOf(archive []byte) (map[string]string, error) {
	wanted := []string{verbIndex, nounIndex, adjectiveIndex, adverbIndex, senseIndex, verbForms}
	unzipped, gzipError := gzip.NewReader(bytes.NewReader(archive))
	if gzipError != nil {
		return nil, gzipError
	}
	files := map[string]string{}
	entries := tar.NewReader(unzipped)
	for {
		entry, nextError := entries.Next()
		if errors.Is(nextError, io.EOF) {
			break
		}
		if nextError != nil {
			return nil, nextError
		}
		name := path.Base(entry.Name)
		if !slices.Contains(wanted, name) {
			continue
		}
		contents, contentsError := io.ReadAll(entries)
		if contentsError != nil {
			return nil, contentsError
		}
		files[name] = string(contents)
	}
	for _, name := range wanted {
		if files[name] == "" {
			return nil, fmt.Errorf("the archive has no %s", name)
		}
	}
	return files, nil
}

// wordsOf is the plain words an index file lists, each the first field of its line, past the license.
func wordsOf(index string) map[string]bool {
	words := map[string]bool{}
	for line := range strings.Lines(index) {
		word, _, _ := strings.Cut(line, " ")
		if isPlainWord(word) {
			words[word] = true
		}
	}
	return words
}

// isPlainWord reports whether word is two or more lowercase ASCII letters and nothing else.
func isPlainWord(word string) bool {
	return len(word) > 1 && strings.Trim(word, "abcdefghijklmnopqrstuvwxyz") == ""
}

// verbLinesOf is Verbs.txt's lines: each verb, its uses, its irregular forms and the words that make another verb with
// it, the most used first and then by spelling. A verb's uses are how often WordNet's tagged texts use it as a verb,
// over all its senses.
func verbLinesOf(files map[string]string) ([]string, error) {
	verbs := wordsOf(files[verbIndex])
	uses, usesError := verbUsesOf(files[senseIndex])
	if usesError != nil {
		return nil, usesError
	}
	forms := map[string][]string{}
	for line := range strings.Lines(files[verbForms]) {
		form, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		for _, verb := range strings.Split(rest, " ") {
			if verbs[verb] && isPlainWord(form) && !verbs[form] {
				forms[verb] = append(forms[verb], form)
			}
		}
	}
	for _, joined := range joinedVerbsOf(files[verbIndex]) {
		forms[joined.verb] = append(forms[joined.verb], policy.JoinedWordMark+joined.second)
	}
	ordered := slices.SortedFunc(maps.Keys(verbs), func(left string, right string) int {
		return cmp.Or(cmp.Compare(uses[right], uses[left]), cmp.Compare(left, right))
	})
	lines := make([]string, 0, len(ordered))
	for _, verb := range ordered {
		lines = append(lines, strings.Join(append([]string{verb, strconv.Itoa(uses[verb])}, forms[verb]...), " "))
	}
	return lines, nil
}

// joinedVerb is a verb of two words, check and out.
type joinedVerb struct {
	verb   string
	second string
}

// joinedVerbsOf is the verbs of two words an index lists, in its order, that Words.txt also holds written as one.
func joinedVerbsOf(index string) []joinedVerb {
	var joined []joinedVerb
	for line := range strings.Lines(index) {
		phrase, _, _ := strings.Cut(line, " ")
		verb, second, _ := strings.Cut(phrase, "_")
		if isPlainWord(verb) && isPlainWord(second) && policy.KnownWords().Has(verb+second) {
			joined = append(joined, joinedVerb{verb: verb, second: second})
		}
	}
	return joined
}

// verbUsesOf is how often each verb is used, summed over its senses. A line of the sense index is a sense's key,
// `send%2:35:00::`, its place in the database, its number and its count.
func verbUsesOf(senses string) (map[string]int, error) {
	uses := map[string]int{}
	lines := bufio.NewScanner(strings.NewReader(senses))
	for lines.Scan() {
		fields := strings.Split(lines.Text(), " ")
		if len(fields) != 4 {
			return nil, fmt.Errorf("the sense index's line %q has %d fields, not 4", lines.Text(), len(fields))
		}
		word, sense, _ := strings.Cut(fields[0], "%")
		if !strings.HasPrefix(sense, verbSenseType+":") {
			continue
		}
		count, countError := strconv.Atoi(fields[3])
		if countError != nil {
			return nil, fmt.Errorf("the sense index's line %q: %w", lines.Text(), countError)
		}
		uses[word] += count
	}
	return uses, lines.Err()
}

// notVerbsOf is NotVerbs.txt's lines: its words under the heading of what WordNet has them as, sorted under each.
func notVerbsOf(files map[string]string) []string {
	verbs := wordsOf(files[verbIndex])
	known := policy.KnownWords()
	things, qualities := wordsOf(files[nounIndex]), wordsOf(files[adjectiveIndex])
	maps.Copy(qualities, wordsOf(files[adverbIndex]))
	under := map[string][]string{}
	words := maps.Clone(things)
	maps.Copy(words, qualities)
	for word := range words {
		if verbs[word] || !known.Has(word) || slices.ContainsFunc(continuousFormsOf(word), known.Has) {
			continue
		}
		heading := policy.ThingsHeading
		switch {
		case things[word] && qualities[word]:
			heading = policy.ThingsAndQualitiesHeading
		case qualities[word]:
			heading = policy.QualitiesHeading
		}
		under[heading] = append(under[heading], word)
	}
	var lines []string
	for _, heading := range []string{policy.ThingsHeading, policy.ThingsAndQualitiesHeading, policy.QualitiesHeading} {
		lines = append(lines, heading)
		lines = append(lines, slices.Sorted(slices.Values(under[heading]))...)
	}
	return lines
}

// continuousFormsOf is how word's `-ing` form may be spelled if word is a verb: benchmarking, caching, dying,
// mimicking and snapshotting, the last beside `snapshoting`, since which one doubles its letter turns on its stress.
func continuousFormsOf(word string) []string {
	const vowels = "aeiou"
	last := word[len(word)-1:]
	switch {
	case strings.HasSuffix(word, "ie"):
		return []string{strings.TrimSuffix(word, "ie") + "ying"}
	case last == "e" && !strings.HasSuffix(word, "ee") && !strings.HasSuffix(word, "oe") &&
		!strings.HasSuffix(word, "ye"):
		return []string{strings.TrimSuffix(word, "e") + "ing"}
	case strings.HasSuffix(word, "ic"):
		return []string{word + "ing", word + "king"}
	case len(word) > 2 && !strings.Contains(vowels+"hwxy", last) &&
		strings.Contains(vowels, word[len(word)-2:len(word)-1]) &&
		!strings.Contains(vowels, word[len(word)-3:len(word)-2]):
		return []string{word + "ing", word + last + "ing"}
	}
	return []string{word + "ing"}
}

// listOf is a list file: what it holds, where it comes from, then its lines.
func listOf(opening []string, lines []string) string {
	header := append(slices.Clone(opening),
		"# Generated by policy/tools/generate_verbs: edit nothing here.",
		"# From Princeton WordNet 3.1, https://wordnet.princeton.edu:",
		"#     WordNet 3.1 Copyright 2011 by Princeton University.  All rights reserved.",
		"# The license's text is in policy/Verbs.NOTICE.",
	)
	return strings.Join(append(header, lines...), "\n") + "\n"
}

// noticeOf is `Verbs.NOTICE`: the license an index file opens with, each line without its number.
func noticeOf(index string) string {
	notice := []string{
		"policy/Verbs.txt and policy/NotVerbs.txt are generated from Princeton WordNet 3.1, under the license below.",
		"",
	}
	for line := range strings.Lines(index) {
		numbered, isLicense := strings.CutPrefix(line, licenseLinePrefix)
		if !isLicense {
			break
		}
		_, text, _ := strings.Cut(numbered, " ")
		notice = append(notice, strings.TrimSpace(text))
	}
	return strings.TrimSpace(strings.Join(notice, "\n")) + "\n"
}
