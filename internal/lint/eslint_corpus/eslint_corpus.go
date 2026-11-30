// Package eslint_corpus reads ESLint's own test rows for the core rules cohere registers, vendored one rule at a
// time under internal/lint/registry/testdata/eslint-corpus by internal/lint/tools/eslint_corpus/extract.mjs, which
// nothing runs (#jjfa7qb). The registry replays the rows through each rule, and option_schema checks every row's
// options against the rule's schema; both read them here, so a rule's rows are read one way (#1mcvp3r).
//
// A rule's rows are <rule>.json, a JSON array of rows, or, once they outgrow the 51,200 bytes cohere's gate allows
// a file under testdata, <rule>/rows_<n>.json, numbered parts under 50 KB that internal/testing/recorded's Parts
// finds, each an object saying which part it is of how many and holding a run of the rows. A rule holding both, a
// part missing, a part or a rule with no rows, and a field no row declares all fail, so nothing reads as a rule
// with fewer rows than were vendored.
//
// A row too long for a part is written with its code as codePieces: text, and each run of one character past a
// thousand as {"repeat": <the character>, "count": <how many>}. The one there is is prefer-template's performance
// row, which upstream writes as `"${"\\".repeat(1_000_000)}" + test`: a million backslashes, two megabytes as JSON.
// The reader joins the pieces back into the code before anything sees the row, so a row reads the same either way.
package eslint_corpus

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/system-inc/cohere/internal/testing/recorded"
)

// partPrefix names a rule's parts in its directory: rows_1.json and on.
const partPrefix = "rows_"

// Row is one vendored row: the code, its options, whether it configures ESLint globals, why it was skipped if it
// was, and ESLint's verdict as its findings.
type Row struct {
	Code        string            `json:"code"`
	Options     []json.RawMessage `json:"options"`
	UsesGlobals bool              `json:"usesGlobals"`
	Skipped     string            `json:"skipped"`
	EsLint      []Finding         `json:"eslint"`
}

// readRows makes each row path holds, as it was written, a Row, and refuses a path that holds none.
func readRows(path string, vendored []vendoredRow) ([]Row, error) {
	if len(vendored) == 0 {
		return nil, fmt.Errorf("%s holds no rows", path)
	}
	rows := make([]Row, len(vendored))
	for index, written := range vendored {
		row, rowError := written.row()
		if rowError != nil {
			return nil, fmt.Errorf("%s: %w", path, rowError)
		}
		rows[index] = row
	}
	return rows, nil
}

// rowsPart is one of a rule's parts: its numbering, which Parts checks, and its run of the rows.
type rowsPart struct {
	Part  int           `json:"part"`
	Parts int           `json:"parts"`
	Rows  []vendoredRow `json:"rows"`
}

// ErrNoRows is what ReadRows returns, wrapped, for a rule with neither a file nor parts in the directory.
var ErrNoRows = errors.New("no vendored rows")

// ReadRows reads rule's rows from directory, from <rule>.json or from the parts in <rule>/, in order.
func ReadRows(directory string, rule string) ([]Row, error) {
	file := filepath.Join(directory, rule+".json")
	partsDirectory := filepath.Join(directory, rule)
	_, fileError := os.Stat(file)
	_, partsDirectoryError := os.Stat(partsDirectory)
	for _, statError := range []error{fileError, partsDirectoryError} {
		if statError != nil && !errors.Is(statError, os.ErrNotExist) {
			return nil, statError
		}
	}
	switch {
	case fileError == nil && partsDirectoryError == nil:
		return nil, fmt.Errorf("%s has both %s and %s: a rule's rows are one file or parts", rule, file, partsDirectory)
	case fileError == nil:
		vendored, readJsonError := recorded.ReadJson[[]vendoredRow](file)
		if readJsonError != nil {
			return nil, readJsonError
		}
		return readRows(file, vendored)
	case partsDirectoryError == nil:
		paths, partsError := recorded.Parts(partsDirectory, partPrefix)
		if partsError != nil {
			return nil, partsError
		}
		var rows []Row
		for _, path := range paths {
			part, readJsonError := recorded.ReadJson[rowsPart](path)
			if readJsonError != nil {
				return nil, readJsonError
			}
			partRows, readRowsError := readRows(path, part.Rows)
			if readRowsError != nil {
				return nil, readRowsError
			}
			rows = append(rows, partRows...)
		}
		return rows, nil
	}
	return nil, fmt.Errorf("%s in %s: %w", rule, directory, ErrNoRows)
}

// Rules are the rules directory holds rows for, sorted: each <rule>.json and each <rule>/ of parts. Anything else
// in the directory is refused, so a stray file is never read as a rule nor passed over in silence.
func Rules(directory string) ([]string, error) {
	entries, readDirectoryError := os.ReadDir(directory)
	if readDirectoryError != nil {
		return nil, readDirectoryError
	}
	seen := map[string]bool{}
	var rules []string
	for _, entry := range entries {
		rule := entry.Name()
		if !entry.IsDir() {
			var isRows bool
			rule, isRows = strings.CutSuffix(rule, ".json")
			if !isRows || !entry.Type().IsRegular() {
				return nil, fmt.Errorf("%s is neither a rule's rows nor a directory of its parts", entry.Name())
			}
		}
		if seen[rule] {
			return nil, fmt.Errorf("%s has both %s.json and %s: a rule's rows are one file or parts", rule, rule, rule)
		}
		seen[rule] = true
		rules = append(rules, rule)
	}
	sort.Strings(rules)
	return rules, nil
}
