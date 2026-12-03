package registry

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// eslintCorpusMatrix is a rule's rows written once per row with a verdict per mode, for a rule whose tests run
// every row under each of several modes (#1mcvp3r): consistent-type-imports runs its rows under three
// combinations of experimentalDecorators and emitDecoratorMetadata. Rows outside the matrix follow it.
type eslintCorpusMatrix struct {
	// Modes are the parser options each mode sets, in the order the matrix's blocks ran
	Modes  []json.RawMessage       `json:"modes"`
	Matrix []eslintCorpusMatrixRow `json:"matrix"`
	Rows   []eslintCorpusRow       `json:"rows"`
}

// eslintCorpusMatrixRow is one row of the matrix: the row without its mode's parser options, and its verdict
// under each mode
type eslintCorpusMatrixRow struct {
	eslintCorpusRow
	Verdicts []eslintCorpusVerdict `json:"verdicts"`
}

// eslintCorpusVerdict is the authority's verdict on a row under one mode
type eslintCorpusVerdict struct {
	Skipped     string               `json:"skipped"`
	EsLint      []eslintFinding      `json:"eslint"`
	Output      json.RawMessage      `json:"output"`
	Suggestions [][]eslintSuggestion `json:"suggestions"`
}

// decodeCorpusRows reads a rule's vendored rows: a list of rows, or a matrix expanded, mode by mode, into the
// rows it stands for, in the order the authority ran them. A row's parser options are its mode's followed by
// its own, as the extractor wrote them, so an expanded row keys as the row it was.
func decodeCorpusRows(text []byte) ([]eslintCorpusRow, error) {
	if !bytes.HasPrefix(bytes.TrimSpace(text), []byte("{")) {
		var rows []eslintCorpusRow
		if decodeError := json.Unmarshal(text, &rows); decodeError != nil {
			return nil, decodeError
		}
		return rows, nil
	}
	var matrix eslintCorpusMatrix
	if decodeError := json.Unmarshal(text, &matrix); decodeError != nil {
		return nil, decodeError
	}
	rows := make([]eslintCorpusRow, 0, len(matrix.Modes)*len(matrix.Matrix)+len(matrix.Rows))
	for modeIndex, mode := range matrix.Modes {
		for _, matrixRow := range matrix.Matrix {
			if len(matrixRow.Verdicts) != len(matrix.Modes) {
				return nil, fmt.Errorf("a matrix row has %d verdicts for %d modes: %q",
					len(matrixRow.Verdicts), len(matrix.Modes), matrixRow.Code)
			}
			row := matrixRow.eslintCorpusRow
			row.ParserOptions = joinedParserOptions(mode, matrixRow.ParserOptions)
			verdict := matrixRow.Verdicts[modeIndex]
			row.Skipped, row.EsLint, row.Output = verdict.Skipped, verdict.EsLint, verdict.Output
			row.Suggestions = verdict.Suggestions
			rows = append(rows, row)
		}
	}
	return append(rows, matrix.Rows...), nil
}

// joinedParserOptions is a mode's parser options followed by a row's own, as one JSON object, or nil for none
func joinedParserOptions(mode json.RawMessage, own json.RawMessage) json.RawMessage {
	modeEmpty := bytes.Equal(bytes.TrimSpace(mode), []byte("{}"))
	switch {
	case len(own) == 0 && modeEmpty:
		return nil
	case len(own) == 0:
		return mode
	case modeEmpty:
		return own
	}
	joined := append([]byte{}, bytes.TrimSuffix(bytes.TrimSpace(mode), []byte("}"))...)
	joined = append(joined, ',')
	return append(joined, bytes.TrimPrefix(bytes.TrimSpace(own), []byte("{"))...)
}

// TestCorpusMatrixExpandsToItsRows expands a small matrix and checks each row is the one the extractor wrote
// before the matrix form: mode by mode, the row's parser options after its mode's, its verdict under that mode,
// and the rows outside the matrix last.
func TestCorpusMatrixExpandsToItsRows(test *testing.T) {
	test.Parallel()

	matrix := `{"modes":[{"a":false},{"a":true}],
"matrix":[
{"code":"x","verdicts":[{"eslint":[]},{"eslint":[["id",0,1]],"output":"y"}]},
{"code":"z","parserOptions":{"b":"h"},"verdicts":[{"skipped":"no parse"},{"eslint":[]}]}
],
"rows":[
{"code":"w","parserOptions":{"a":true,"c":1},"eslint":[]}
]}`
	rows, decodeError := decodeCorpusRows([]byte(matrix))
	if decodeError != nil {
		test.Fatal(decodeError)
	}
	got := make([]string, 0, len(rows))
	for _, row := range rows {
		got = append(got, fmt.Sprintf("%s %s %q %d %q", row.Code, string(row.ParserOptions), row.Skipped,
			len(row.EsLint), string(row.Output)))
	}
	want := []string{
		`x {"a":false} "" 0 ""`,
		`z {"a":false,"b":"h"} "no parse" 0 ""`,
		`x {"a":true} "" 1 "\"y\""`,
		`z {"a":true,"b":"h"} "" 0 ""`,
		`w {"a":true,"c":1} "" 0 ""`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		test.Fatalf("the matrix expands to\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
