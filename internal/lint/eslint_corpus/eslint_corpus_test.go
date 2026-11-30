package eslint_corpus

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeFiles writes each file under directory, making the directories its path names.
func writeFiles(test *testing.T, directory string, files map[string]string) {
	test.Helper()
	for name, contents := range files {
		path := filepath.Join(directory, name)
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// codes is each row's code, in order.
func codes(rows []Row) []string {
	read := make([]string, len(rows))
	for index, row := range rows {
		read[index] = row.Code
	}
	return read
}

// A rule's rows read the same from one file and from parts, in the parts' order, with every field kept.
func TestReadRowsReadsOneFileOrItsParts(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	writeFiles(test, directory, map[string]string{
		"whole.json": "[\n{\"code\":\"a\",\"options\":[\"always\"],\"usesGlobals\":true,\"eslint\":[[\"id\",0,1]]},\n" +
			"{\"code\":\"b\",\"skipped\":\"a custom parser\"}\n]\n",
		"split/rows_1.json": "{\"part\": 1, \"parts\": 2, \"rows\": [\n{\"code\":\"a\"},\n{\"code\":\"b\"}\n]}\n",
		"split/rows_2.json": "{\"part\": 2, \"parts\": 2, \"rows\": [\n{\"code\":\"c\",\"eslint\":[[null,2,5]]},\n" +
			"{\"codePieces\":[\"\\\"\",{\"repeat\":\"\\\\\",\"count\":4},\"\\\" + test\"],\"eslint\":[[\"id\",0,13]]}\n]}\n",
	})

	whole, wholeError := ReadRows(directory, "whole")
	if wholeError != nil {
		test.Fatal(wholeError)
	}
	if got := codes(whole); !slices.Equal(got, []string{"a", "b"}) {
		test.Errorf("the file reads as %q", got)
	}
	if string(whole[0].Options[0]) != `"always"` || !whole[0].UsesGlobals || whole[0].EsLint[0] != (Finding{0, 1}) ||
		whole[1].Skipped != "a custom parser" {
		test.Errorf("the file's fields read as %+v", whole)
	}

	split, splitError := ReadRows(directory, "split")
	if splitError != nil {
		test.Fatal(splitError)
	}
	if got := codes(split); !slices.Equal(got, []string{"a", "b", "c", `"\\\\" + test`}) {
		test.Errorf("the parts read as %q", got)
	}
	if split[2].EsLint[0] != (Finding{2, 5}) {
		test.Errorf("the last part's finding reads as %+v", split[2].EsLint)
	}

	rules, rulesError := Rules(directory)
	if rulesError != nil {
		test.Fatal(rulesError)
	}
	if !slices.Equal(rules, []string{"split", "whole"}) {
		test.Errorf("the rules are %q", rules)
	}
}

// Every shape that would read fewer rows than were vendored, or read rows twice, fails rather than reading.
func TestReadRowsRefusesWhatWouldLoseRows(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			"both a file and parts",
			map[string]string{
				"rule.json":        "[{\"code\":\"a\"}]",
				"rule/rows_1.json": "{\"part\": 1, \"parts\": 1, \"rows\": [{\"code\":\"a\"}]}",
			},
			"one file or parts",
		},
		{"a file with no rows", map[string]string{"rule.json": "[]"}, "holds no rows"},
		{
			"a part with no rows",
			map[string]string{"rule/rows_1.json": "{\"part\": 1, \"parts\": 1, \"rows\": []}"},
			"holds no rows",
		},
		{
			"a directory with no parts",
			map[string]string{"rule/notes.txt": "x"},
			"holds no rows_*.json",
		},
		{
			"a part missing",
			map[string]string{
				"rule/rows_1.json": "{\"part\": 1, \"parts\": 3, \"rows\": [{\"code\":\"a\"}]}",
				"rule/rows_3.json": "{\"part\": 3, \"parts\": 3, \"rows\": [{\"code\":\"c\"}]}",
			},
			"rows_2.json is not one",
		},
		{
			"the last part missing",
			map[string]string{"rule/rows_1.json": "{\"part\": 1, \"parts\": 2, \"rows\": [{\"code\":\"a\"}]}"},
			"says it is part 1 of 2",
		},
		{"a field no row declares", map[string]string{"rule.json": "[{\"code\":\"a\",\"cdoe\":\"b\"}]"}, "cdoe"},
		{
			"both code and its pieces",
			map[string]string{"rule.json": "[{\"code\":\"a\",\"codePieces\":[\"a\"]}]"},
			"both code and codePieces",
		},
		{
			"empty code and its pieces",
			map[string]string{"rule.json": "[{\"code\":\"\",\"codePieces\":[\"a\"]}]"},
			"both code and codePieces",
		},
		{"neither code nor its pieces", map[string]string{"rule.json": "[{\"skipped\":\"x\"}]"}, "neither code"},
		{
			"a piece that repeats once",
			map[string]string{"rule.json": "[{\"codePieces\":[{\"repeat\":\"x\",\"count\":1}]}]"},
			"repeats nothing",
		},
		{
			"a piece that repeats no times",
			map[string]string{"rule.json": "[{\"codePieces\":[{\"repeat\":\"x\",\"count\":0}]}]"},
			"repeats nothing",
		},
		{
			"a piece that repeats fewer than no times",
			map[string]string{"rule.json": "[{\"codePieces\":[{\"repeat\":\"x\",\"count\":-3}]}]"},
			"repeats nothing",
		},
		{
			"a piece that repeats no text",
			map[string]string{"rule.json": "[{\"codePieces\":[{\"repeat\":\"\",\"count\":9}]}]"},
			"repeats nothing",
		},
		{
			"a piece of another shape",
			map[string]string{"rule.json": "[{\"codePieces\":[{\"repeat\":\"x\",\"times\":9}]}]"},
			"times",
		},
		{
			"a finding of another shape",
			map[string]string{"rule.json": "[{\"code\":\"a\",\"eslint\":[[\"id\",0]]}]"},
			"the end offset",
		},
	}
	for _, testCase := range cases {
		directory := test.TempDir()
		writeFiles(test, directory, testCase.files)
		rows, readError := ReadRows(directory, "rule")
		if readError == nil || !strings.Contains(readError.Error(), testCase.want) {
			test.Errorf("%s: read %d rows, with %v, want an error saying %q", testCase.name, len(rows), readError,
				testCase.want)
		}
	}

	if _, readError := ReadRows(test.TempDir(), "rule"); !errors.Is(readError, ErrNoRows) {
		test.Errorf("a rule with nothing vendored reads with %v, want ErrNoRows", readError)
	}
}

// A file in the directory that is neither a rule's rows nor its parts is refused, as is a rule held both ways.
func TestRulesRefusesWhatIsNotARule(test *testing.T) {
	test.Parallel()

	for name, files := range map[string]map[string]string{
		"a stray file": {"rule.json": "[]", "notes.txt": "x"},
		"a rule held both ways": {
			"rule.json":        "[]",
			"rule/rows_1.json": "{}",
		},
	} {
		directory := test.TempDir()
		writeFiles(test, directory, files)
		if rules, rulesError := Rules(directory); rulesError == nil {
			test.Errorf("%s: the rules read as %q", name, rules)
		}
	}
}

// preferTemplateCorpus is the vendored corpus the registry replays, which holds the one row written as pieces.
const preferTemplateCorpus = "../registry/testdata/eslint-corpus/eslint-10.8.1"

// prefer-template's row at index 78 is upstream's performance case, `"${"\\".repeat(1_000_000)}" + test`, a quote, a
// million backslashes and `" + test`. It is vendored as codePieces since its code alone is two megabytes of JSON, and
// it reads as the very code vendored before: the length, the first and last bytes, and the SHA-256 below were taken
// of the row's code in the corpus as it was vendored whole (origin/main 2ba5a4d7c), before it was written as pieces.
func TestThePiecedRowReadsAsTheCodeVendoredWhole(test *testing.T) {
	test.Parallel()

	rows, readRowsError := ReadRows(preferTemplateCorpus, "prefer-template")
	if readRowsError != nil {
		test.Fatal(readRowsError)
	}
	if len(rows) != 79 {
		test.Fatalf("prefer-template has %d rows, and 79 were vendored", len(rows))
	}
	code := rows[78].Code
	if len(code) != 1_000_009 {
		test.Fatalf("the row's code is %d bytes, and 1,000,009 were vendored", len(code))
	}
	if code[0] != '"' || code[1] != '\\' || code[len(code)-1] != 't' || !strings.HasSuffix(code, `\" + test`) {
		test.Errorf("the row's code begins %q and ends %q", code[:3], code[len(code)-10:])
	}
	sum := sha256.Sum256([]byte(code))
	const vendoredWhole = "d6a8df5251470f448900a25f21577b677cd7f2b778619beeca71b32b0e5ffa73"
	if digest := hex.EncodeToString(sum[:]); digest != vendoredWhole {
		test.Errorf("the row's code has SHA-256 %s, not the code vendored whole, %s", digest, vendoredWhole)
	}
}
