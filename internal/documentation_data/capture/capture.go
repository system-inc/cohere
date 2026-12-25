// Package capture is the record the lint test harness writes for the docs generator: one case a rule's
// test asserted, with the source it ran on and what the rule did there.
//
// It is a leaf, importing nothing of cohere's, because both ends need it and they cannot import each
// other: the harness (internal/typescript_language/rule_testing) is imported by every rule package's tests, and the
// generator (internal/documentation_data) imports every rule package through the registry.
//
// Nothing is written unless COHERE_DOCS_CAPTURE names a directory, or says ToOutput, so an ordinary test run pays
// one string comparison per assertion and touches no file.
package capture

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Variable is the environment variable naming the directory records are written to, or saying ToOutput.
const Variable = "COHERE_DOCS_CAPTURE"

// ToOutput is Variable's value that writes each record to the test's own output, a line opening OutputPrefix, rather
// than to a file. Go replays a cached test's output and never its files, and keys the result on the variable's value,
// which is the same every run, so a recapture reruns only the packages whose tests changed and replays the records of
// the rest (#27bc2tr). The generator runs the tests with -v, so a passing package's output is printed and read.
const ToOutput = "output"

// OutputPrefix opens each record's line under ToOutput, its JSON after it.
const OutputPrefix = "cohere-docs-capture: "

// Root is the tree, from the module's root, whose tests assert rule cases through the harness, and so the tests the
// generator reruns to recapture the examples: every package under it. Its one home, since the generator runs it and
// steward's replay key reads it, and a copy of it in either went stale when the tree moved (#0g9pbgt).
const Root = "internal/typescript_language"

// The outcomes a record can carry: the assertion that passed.
const (
	OutcomeFindings = "Findings"
	OutcomeClean    = "Clean"
	OutcomeFixed    = "Fixed"
)

// Record is one asserted case.
type Record struct {
	Rule string `json:"rule"`
	// File is the subject file's name as the test gave it, and Source its text.
	File   string `json:"file"`
	Source string `json:"source"`
	// OtherFiles counts the files the program held beside the subject, which the record does not carry.
	OtherFiles int `json:"otherFiles,omitempty"`
	// Unparsed is whether Source or FixedSource isn't code that parses under File's name, as a test of half-written
	// code records. The generator shows such a case only when the rule has no other.
	Unparsed bool `json:"unparsed,omitempty"`
	// Options is the options value the test handed the rule, as encoding/json renders it, and absent when
	// it handed none.
	Options json.RawMessage `json:"options,omitempty"`
	Outcome string          `json:"outcome"`
	// Findings is what the rule reported, in order. FixedSource is the text the test asserted the fixes
	// produce, present only for OutcomeFixed.
	Findings    []Finding `json:"findings,omitempty"`
	FixedSource string    `json:"fixedSource,omitempty"`
}

// Finding is one diagnostic, positioned as cohere prints it: one-based line and column.
type Finding struct {
	Line        int    `json:"line"`
	Column      int    `json:"column"`
	EndLine     int    `json:"endLine"`
	EndColumn   int    `json:"endColumn"`
	MessageId   string `json:"messageId"`
	Message     string `json:"message"`
	Fix         bool   `json:"fix,omitempty"`
	Suggestions int    `json:"suggestions,omitempty"`
}

// Directory is where records go, empty when capture is off. Read once per process.
var Directory = sync.OnceValue(func() string { return os.Getenv(Variable) })

var (
	writeMutex sync.Mutex
	output     *os.File
)

// Write appends a record to this process's file in Directory, one JSON object per line, or under ToOutput prints it
// on a line of its own opening OutputPrefix. A test binary is one process and packages run as separate binaries, so a
// file per process is never shared. A line is one write, and the file's own lock holds a write whole against the
// testing package's lines from tests beside it; JSON escapes every newline a record's texts hold.
func Write(record Record) error {
	directory := Directory()
	if directory == "" {
		return nil
	}
	encoded, encodeError := json.Marshal(record)
	if encodeError != nil {
		return encodeError
	}
	writeMutex.Lock()
	defer writeMutex.Unlock()
	if directory == ToOutput {
		_, writeError := os.Stdout.Write(append([]byte(OutputPrefix), append(encoded, '\n')...))
		return writeError
	}
	if output == nil {
		if createDirectoryError := os.MkdirAll(directory, 0o755); createDirectoryError != nil {
			return createDirectoryError
		}
		file, openError := os.OpenFile(
			filepath.Join(directory, fmt.Sprintf("capture-%d.jsonl", os.Getpid())),
			os.O_CREATE|os.O_APPEND|os.O_WRONLY,
			0o644,
		)
		if openError != nil {
			return openError
		}
		output = file
	}
	_, writeError := output.Write(append(encoded, '\n'))
	return writeError
}
