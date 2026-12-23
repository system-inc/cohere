package go_language

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_abbreviated_identifier"
)

// unprovenProgram is a one-file command importing imports, with a record whose field the naming rule would rename and
// body, which writes the record out by one way a value reaches an encoder.
func unprovenProgram(imports string, body string) string {
	text := "// Command p writes a record.\npackage main\n\nimport (\n"
	for _, imported := range strings.Fields(imports) {
		text += "\t\"" + imported + "\"\n"
	}
	return text + ")\n\n// Record is kept.\ntype Record struct {\n\tSrcName string\n}\n\n" + body
}

// A fixing run never renames an exported field, however its value reaches what reads its name: five of these programs
// wrote another key after a plain run, with nothing said, since the guard that looks for a reader did not see that way
// (#sr3b87f). The file is byte for byte as it was, so the program writes what it wrote; the finding stands; and the run
// says how to rename it by hand.
func TestAFixingRunNeverChangesWhatAProgramWrites(test *testing.T) {
	test.Parallel()
	json := "encoding/json fmt"
	for name, program := range map[string]string{
		"json called directly": unprovenProgram(json, "func main() {\n"+
			"\tencoded, _ := json.Marshal(Record{SrcName: \"x\"})\n\tfmt.Println(string(encoded))\n}\n"),
		"json held in a variable": unprovenProgram(json, "var encode = json.Marshal\n\nfunc main() {\n"+
			"\tencoded, _ := encode(Record{SrcName: \"x\"})\n\tfmt.Println(string(encoded))\n}\n"),
		"json held in a map": unprovenProgram(json, "func main() {\n"+
			"\tencoders := map[string]func(any) ([]byte, error){\"json\": json.Marshal}\n"+
			"\tencoded, _ := encoders[\"json\"](Record{SrcName: \"x\"})\n\tfmt.Println(string(encoded))\n}\n"),
		"json passed as a parameter": unprovenProgram(json, "func write(encode func(any) ([]byte, error)) {\n"+
			"\tencoded, _ := encode(Record{SrcName: \"x\"})\n\tfmt.Println(string(encoded))\n}\n\n"+
			"func main() { write(json.Marshal) }\n"),
		"a value sent through a channel": unprovenProgram(json, "func main() {\n\tevents := make(chan any, 1)\n"+
			"\tevents <- Record{SrcName: \"x\"}\n\tencoded, _ := json.Marshal(<-events)\n"+
			"\tfmt.Println(string(encoded))\n}\n"),
		"a value an interface's method returns": unprovenProgram(json, "// Source gives a value.\n"+
			"type Source interface{ Value() any }\n\ntype held struct{}\n\n// Value is the record.\n"+
			"func (held) Value() any { return Record{SrcName: \"x\"} }\n\nfunc dump(source Source) {\n"+
			"\tencoded, _ := json.Marshal(source.Value())\n\tfmt.Println(string(encoded))\n}\n\n"+
			"func main() { dump(held{}) }\n"),
		"a value in a slice": unprovenProgram(json, "func main() {\n\tkept := []any{}\n"+
			"\tkept = append(kept, Record{SrcName: \"x\"})\n\tencoded, _ := json.Marshal(kept)\n"+
			"\tfmt.Println(string(encoded))\n}\n"),
		"a value a closure returns": unprovenProgram(json, "func main() {\n"+
			"\tvalue := func() any { return Record{SrcName: \"x\"} }\n\tencoded, _ := json.Marshal(value())\n"+
			"\tfmt.Println(string(encoded))\n}\n"),
		"gob, which no tag tells a key": unprovenProgram("encoding/gob os",
			"var encode = gob.NewEncoder(os.Stdout).Encode\n\n"+
				"func main() { _ = encode(Record{SrcName: \"x\"}) }\n"),
		"xml": unprovenProgram("encoding/xml fmt", "var encode = xml.Marshal\n\nfunc main() {\n"+
			"\tencoded, _ := encode(Record{SrcName: \"x\"})\n\tfmt.Println(string(encoded))\n}\n"),
		"a template": unprovenProgram("os text/template", "func main() {\n"+
			"\tshow := template.Must(template.New(\"\").Parse(\"{{.SrcName}}\")).Execute\n\t_ = show(os.Stdout, Record{SrcName: \"x\"})\n}\n"),
		"nothing that reads it": unprovenProgram("fmt",
			"func main() { fmt.Println(Record{SrcName: \"x\"}.SrcName) }\n"),
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root, main := layProgram(test, program)
			fixed := runLinked(test, root)
			after, readError := os.ReadFile(main)
			if readError != nil || string(after) != program {
				test.Fatalf("the run changed the program (%v):\n%s", readError, after)
			}
			line := strings.Count(program[:strings.Index(program, "\tSrcName string")], "\n") + 1
			if !hasFinding(fixed.findings, consistency_no_abbreviated_identifier.Name, main, line) {
				test.Errorf("SrcName's finding does not stand: %+v", fixed.findings)
			}
		})
	}
}

// What no encoder reads is still renamed: a function, an unexported field, and, where nothing in the workspace reads a
// type's or a method's name, a type, under a directive that names it and comes out as written, and an interface's
// method with its implementation.
func TestAFixingRunStillRenamesWhatNoEncoderReads(test *testing.T) {
	test.Parallel()
	root, main := layProgram(test, "// Command p prints a name.\npackage main\n\nimport \"fmt\"\n\n"+
		"//go:generate stringer -type=srcRecord\ntype srcRecord struct {\n\tsrcName string\n}\n\n"+
		"// FetchURL is what a fetcher does.\nfunc (record srcRecord) FetchURL() string { return record.srcName }\n\n"+
		"type fetcher interface{ FetchURL() string }\n\nfunc srcCount() int { return 1 }\n\n"+
		"func main() { fmt.Println(fetcher(srcRecord{srcName: \"x\"}).FetchURL(), srcCount()) }\n")
	runLinked(test, root)
	after, readError := os.ReadFile(main)
	if readError != nil {
		test.Fatal(readError)
	}
	for _, want := range []string{
		"//go:generate stringer -type=srcRecord\ntype sourceRecord struct", "sourceName string", "func sourceCount()",
		"interface{ FetchUrl() string }", "(record sourceRecord) FetchUrl() string",
		"fetcher(sourceRecord{sourceName: \"x\"}).FetchUrl()",
	} {
		if !strings.Contains(string(after), want) {
			test.Errorf("want %q after the run:\n%s", want, after)
		}
	}
}

// layProgram writes a one-file module and returns its root and its file.
func layProgram(test *testing.T, program string) (string, string) {
	test.Helper()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	main := filepath.Join(root, "main.go")
	writeTo(test, filepath.Join(root, "go.mod"), "module example.com/p\n\ngo 1.24\n")
	writeTo(test, main, program)
	return root, main
}
