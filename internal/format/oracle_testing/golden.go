// Package oracle_testing keeps what the Prettier fork answered for a test's fixtures in a checked-in golden
// file, so the test compares and runs no JavaScript (#nxgt2ca).
//
// The live oracle formatted every fixture under every option set on every run, and yaml, css and markdown
// spent minutes of the module's test time in it. Its answers were recorded once, through the fork's bundles
// run in-process, keyed by everything an answer depends on, and stamped with the bundles' digest. Those bundles
// have left cohere (#mjecaaw), so the goldens are read-only: they stand as the fork's word, and a golden
// stamped with any digest but pinnedBundlesDigest is refused rather than compared.
//
// A golden keeps each answer's text, the output or the error exactly as the test compares it (#fje72wc), so a
// failure shows the case, the fork's lines beside ours where they part, and both in full. Goldens kept only a
// fingerprint of each answer for a while (#1mcvp3r), and a red could then show only our side: nobody could see
// what changed or why. What is compared is the oracle's output, or, where a test derives a value from it (a
// tree as canonical JSON, offsets converted, a block cut out), the value the test derives, which the test's own
// comment names. A tree is kept as nested JSON on one line (Answer's Tree), and only a failure indents it.
//
// A golden is one plain JSON file, testdata/oracle/<name>.json, whatever its size, and never split into parts:
// a case is read where it is recorded, in one file, and the guard on test data (#ch4b1dj) names each golden past
// 50 KB with why it needs every answer. Compressed goldens are refused: cohere is public, and its landing gate
// turns away compressed fixtures on a public repository, since what they hold cannot be read in review.
//
// The checks themselves are untouched: every fixture is still compared under every option set, against
// the same bytes the oracle gave. A golden also holds the check to every answer it recorded: one that nothing
// asked for fails the test, as package recorded fails an answer no input has, so a fixture dropped or edited
// leaves no answer behind that compares against nothing.
package oracle_testing

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/format/format_options"
)

// pinnedBundlesDigest is the digest of the Prettier 3.9.6 fork bundles that recorded every golden here. The
// bundles are gone from cohere (#mjecaaw), so no golden can be recorded again; this digest is the stamp every
// golden must carry, and one stamped otherwise came from other bundles and is refused.
const pinnedBundlesDigest = "61573b94b6f4507420b448b348c232f988c86f60dc9b23d089ce3b179b2afc98"

// record is a golden file's contents: the digest of the bundles that recorded it, and its answers by key.
type record struct {
	Digest  string            `json:"digest"`
	Answers map[string]Answer `json:"answers"`
}

// Golden is one test's recorded answers. Its answers are only read, so tests running in parallel share it
// freely; what each asks for is kept under mutex, so the golden can say at the end what nothing asked for, and
// whether anything asked for an answer it does not hold.
type Golden struct {
	test       testing.TB
	path       string
	answers    map[string]Answer
	mutex      sync.Mutex
	asked      map[string]bool
	unrecorded bool
}

// Open reads the golden named name under testdata/oracle, which must be stamped with pinnedBundlesDigest. When
// the test ends clean, every answer the golden holds must have been asked for.
func Open(test testing.TB, name string) *Golden {
	test.Helper()
	return open(test, filepath.Join("testdata", "oracle", name))
}

// open is Open for the golden at base, its path without an extension.
func open(test testing.TB, base string) *Golden {
	test.Helper()
	golden, openError := openAt(test, base)
	if openError != nil {
		test.Fatal(openError)
	}
	test.Cleanup(golden.requireEveryAnswerAsked)
	return golden
}

// openAt is Open for the golden at base, its path without an extension.
func openAt(test testing.TB, base string) (*Golden, error) {
	answers, path, readError := read(base, pinnedBundlesDigest)
	if readError != nil {
		return nil, readError
	}
	return &Golden{test: test, path: path, answers: answers, asked: map[string]bool{}}, nil
}

// read is the answers of the golden at base, its path without an extension, and the path they were read from,
// base.json. It is refused when compressed, when split into a directory of parts, and when stamped with any
// digest but digest.
func read(base string, digest string) (map[string]Answer, string, error) {
	if _, statError := os.Stat(base + ".json.gz"); statError == nil {
		return nil, "", compressedError(base + ".json.gz")
	}
	if directory, statError := os.Stat(base); statError == nil && directory.IsDir() {
		return nil, "", fmt.Errorf(
			"%s/ is a golden split into parts, and a golden is one file: join its answers into %s.json",
			base,
			base,
		)
	}
	if caseError := storedExactly(base + ".json"); caseError != nil {
		return nil, "", caseError
	}
	contents, decodeError := decode(base+".json", digest)
	if decodeError != nil {
		return nil, "", decodeError
	}
	return contents.Answers, base + ".json", nil
}

// storedExactly refuses a path whose stored name differs from it only in case. A golden is named for its test,
// byte for byte. A case-insensitive disk (macOS's) opens TestFormatSCSSMatchesTheFork.json for
// TestFormatScssMatchesTheFork and a case-sensitive one (a Linux test box, a Loom unit) does not, so a name
// that differs only in case passes here and fails there. The directory's own listing holds the name as stored,
// so the check reads it rather than trusting the open.
func storedExactly(path string) error {
	entries, readDirectoryError := os.ReadDir(filepath.Dir(path))
	if readDirectoryError != nil {
		// Ignored: a directory that does not list holds no golden, and the open that follows says so.
		return nil
	}
	exact, storedName := false, ""
	for _, entry := range entries {
		exact = exact || entry.Name() == filepath.Base(path)
		if strings.EqualFold(entry.Name(), filepath.Base(path)) {
			storedName = entry.Name()
		}
	}
	if !exact && storedName != "" {
		return fmt.Errorf(
			"%s is stored as %s, which only a case-insensitive disk opens: rename it to %s",
			path,
			storedName,
			filepath.Base(path),
		)
	}
	return nil
}

// compressedError is the refusal of a compressed golden at path.
func compressedError(path string) error {
	return fmt.Errorf(
		"%s is compressed, and compressed fixtures never land on a public repository: keep it as one plain "+
			"JSON file",
		path,
	)
}

// decode is the golden file at path, refused when it is stamped with any digest but digest. A field it does not
// declare is refused too, so a misspelled field fails rather than reading as no answers, and so is an answer
// that is not exactly one of an output, a tree and an error, so a golden still holding fingerprints fails rather
// than matching nothing. A key the file answers twice is refused as a collision (see Key).
func decode(path string, digest string) (record, error) {
	var contents record
	text, readError := os.ReadFile(path)
	if readError != nil {
		return contents, fmt.Errorf("%s holds no recorded oracle answers (%w)", path, readError)
	}
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.DisallowUnknownFields()
	if decodeError := decoder.Decode(&contents); decodeError != nil {
		return contents, fmt.Errorf("%s is not a golden: %w", path, decodeError)
	}
	switch repeated, repeatedError := repeatedAnswer(text); {
	case repeatedError != nil:
		return contents, fmt.Errorf("%s is not a golden: %w", path, repeatedError)
	case repeated != "":
		return contents, fmt.Errorf(
			"%s answers %s twice, so two inputs share that key: a collision, which a longer key would part",
			path,
			repeated,
		)
	}
	if contents.Digest != digest {
		return contents, fmt.Errorf(
			"%s was recorded from Prettier bundles %s, and every golden is pinned to %s",
			path,
			contents.Digest,
			digest,
		)
	}
	for key, answer := range contents.Answers {
		if validateError := answer.validate(); validateError != nil {
			return contents, fmt.Errorf("%s answers %s, and %w", path, key, validateError)
		}
	}
	return contents, nil
}

// repeatedAnswer is the first key that text, a golden file, answers twice, or "". encoding/json keeps the last
// of two equal keys, so a decode alone would read a collision as one answer.
func repeatedAnswer(text []byte) (string, error) {
	decoder := json.NewDecoder(bytes.NewReader(text))
	if _, openError := decoder.Token(); openError != nil {
		return "", openError
	}
	for decoder.More() {
		field, fieldError := decoder.Token()
		if fieldError != nil {
			return "", fieldError
		}
		if field != "answers" {
			var skipped json.RawMessage
			if skipError := decoder.Decode(&skipped); skipError != nil {
				return "", skipError
			}
			continue
		}
		if _, braceError := decoder.Token(); braceError != nil {
			return "", braceError
		}
		answered := map[string]bool{}
		for decoder.More() {
			keyToken, keyError := decoder.Token()
			if keyError != nil {
				return "", keyError
			}
			// Ignored: inside an object the decoder hands back each name as a string, so the assertion holds.
			key, _ := keyToken.(string)
			if answered[key] {
				return key, nil
			}
			answered[key] = true
			var skipped json.RawMessage
			if skipError := decoder.Decode(&skipped); skipError != nil {
				return "", skipError
			}
		}
		return "", nil
	}
	return "", nil
}

// Key is an answer's key: every input it depends on, each prefixed with its length so no two inputs can
// run together into the same key, hashed with SHA-256 and kept to its first 16 hex digits. A key is a digest of
// the inputs, never of the answer, which the golden keeps whole. 64 bits leave a golden of a few thousand answers
// a chance of a collision near one in 10^12; a collision is two answers under one key, which reading a golden
// refuses.
func Key(parts ...string) string {
	hash := sha256.New()
	for _, part := range parts {
		fmt.Fprintf(hash, "%d\x00%s\x00", len(part), part)
	}
	return hex.EncodeToString(hash.Sum(nil)[:8])
}

// Answer is the recorded answer for key, which carries key so a failure can name it. An answer the golden never
// recorded fails the test and holds neither an output, a tree nor an error, so it agrees with nothing: the fixture
// asking for it is new or changed, and with the bundles gone its answer can only come from upstream some other
// way, such as a recording made outside cohere.
func (golden *Golden) Answer(key string) Answer {
	answer, held := golden.answers[key]
	if !held {
		golden.test.Errorf(
			"%s holds no answer for %s, a fixture asked for here, so the fixture is new or changed since it was "+
				"recorded, and the bundles that recorded it are gone",
			golden.path,
			key,
		)
		golden.mutex.Lock()
		golden.unrecorded = true
		golden.mutex.Unlock()
		return Answer{key: key}
	}
	golden.mutex.Lock()
	golden.asked[key] = true
	golden.mutex.Unlock()
	answer.key = key
	return answer
}

// requireEveryAnswerAsked fails the test for each answer the golden holds that nothing asked for: the fixture
// it was recorded for is gone or changed, so the answer compares against nothing. Only a whole run judges it. A
// test that failed or skipped may have stopped before asking, and a run filtered to some subtests (a pattern for
// test.run or test.skip naming one, with a slash) leaves the others' answers unasked. A test this golden failed
// itself, by an ask it holds no answer for, is judged anyway: a fixture changed since it was recorded asks under
// a key the golden lacks and leaves its old answer unasked, and the two failures together name both keys.
func (golden *Golden) requireEveryAnswerAsked() {
	golden.mutex.Lock()
	defer golden.mutex.Unlock()
	if golden.test.Failed() && !golden.unrecorded || golden.test.Skipped() || filteredToSubtests() {
		return
	}
	var unasked []string
	for key := range golden.answers {
		if !golden.asked[key] {
			unasked = append(unasked, key)
		}
	}
	slices.Sort(unasked)
	for _, key := range unasked {
		golden.test.Errorf(
			"%s holds an answer for %s that nothing here asked for, so its fixture is gone or changed: "+
				"remove the answer",
			golden.path,
			key,
		)
	}
}

// filteredToSubtests says the run names subtests in test.run or test.skip, so a test runs only some of its
// subtests and the rest leave their answers unasked.
func filteredToSubtests() bool {
	for _, name := range []string{"test.run", "test.skip"} {
		if pattern := flag.Lookup(name); pattern != nil && strings.Contains(pattern.Value.String(), "/") {
			return true
		}
	}
	return false
}

// Formatter answers as the fork's formatter did under options, from the golden.
func (golden *Golden) Formatter(options format_options.Options) *Formatter {
	return &Formatter{golden: golden, options: options}
}
