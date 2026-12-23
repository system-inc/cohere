package go_language

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_abbreviated_identifier"
	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_uppercase_initialism"
)

// commandImporting is the head of a one-file command that imports imports.
func commandImporting(imports string) string {
	text := "// Command p writes a record.\npackage main\n\nimport (\n"
	for _, imported := range strings.Fields(imports) {
		text += "\t\"" + imported + "\"\n"
	}
	return text + ")\n\n"
}

// unprovenProgram is a one-file command importing imports, with a record whose field the naming rule would rename and
// body, which writes the record out by one way a value reaches an encoder.
func unprovenProgram(imports string, body string) string {
	return commandImporting(imports) + "// Record is kept.\ntype Record struct {\n\tSrcName string\n}\n\n" + body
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
			requireUntouched(test, program, "\tSrcName string", consistency_no_abbreviated_identifier.Name)
		})
	}
}

// A fixing run never renames an unexported field or a type whose name something reads as the program runs, however the
// value reaches it. Each of these reads it by a road the guard that looks for a reader doesn't follow, and writes
// another word when the name changes. The two that embed UserID hold a type by the exported field it names.
func TestAFixingRunNeverChangesWhatReadsATypeOrAnUnexportedField(test *testing.T) {
	test.Parallel()
	abbreviated := consistency_no_abbreviated_identifier.Name
	heldType := "type srcRecord struct{}"
	heldField := "type record struct {\n\tsrcName string\n}"
	const field = "\tsrcName string"
	for name, row := range map[string]struct {
		imports string
		body    string
		// declaration is the text the finding stands on the line of, and rule whose finding it is.
		declaration string
		rule        string
	}{
		"a type %T prints": {imports: "fmt", declaration: heldType, rule: abbreviated, body: heldType +
			"\n\nvar show = fmt.Sprintf\n\nfunc main() { fmt.Println(show(\"%T\", srcRecord{})) }\n"},
		"a type %T prints of a function": {imports: "fmt", declaration: heldType, rule: abbreviated, body: heldType +
			"\n\nfunc find() srcRecord { return srcRecord{} }\n\nvar show = fmt.Sprintf\n\n" +
			"func main() { fmt.Println(show(\"%T\", find)) }\n"},
		"a type %#v prints": {imports: "fmt", declaration: heldType, rule: abbreviated, body: heldType +
			"\n\nvar show = fmt.Sprintf\n\nfunc main() { fmt.Println(show(\"%#v\", srcRecord{})) }\n"},
		"a field %#v prints": {imports: "fmt", declaration: field, rule: abbreviated, body: heldField +
			"\n\nfunc main() { fmt.Printf(\"%#v\\n\", record{srcName: \"x\"}) }\n"},
		"a field %+v prints": {imports: "fmt", declaration: field, rule: abbreviated, body: heldField +
			"\n\nfunc main() { fmt.Printf(\"%+v\\n\", record{srcName: \"x\"}) }\n"},
		"a field reflect reads": {imports: "fmt reflect", declaration: field, rule: abbreviated, body: heldField +
			"\n\nvar typeOf = reflect.TypeOf\n\n" +
			"func main() { fmt.Println(typeOf(record{srcName: \"x\"}).Field(0).Name) }\n"},
		"a type a template reads through a method": {
			imports: "os text/template", declaration: heldType, rule: abbreviated, body: heldType +
				"\n\ntype page struct{}\n\n// Owner is whose page it is.\n" +
				"func (page) Owner() srcRecord { return srcRecord{} }\n\nfunc main() {\n" +
				"\tshow := template.Must(template.New(\"\").Parse(`{{printf \"%T\" .Owner}}`)).Execute\n" +
				"\t_ = show(os.Stdout, page{})\n}\n",
		},
		"a type a template's function returns": {
			imports: "os text/template", declaration: heldType, rule: abbreviated, body: heldType +
				"\n\nfunc findOwner() srcRecord { return srcRecord{} }\n\nfunc main() {\n" +
				"\tnames := template.FuncMap{\"owner\": findOwner}\n" +
				"\tparsed := template.Must(template.New(\"\").Funcs(names).Parse(`{{printf \"%T\" owner}}`))\n" +
				"\t_ = parsed.Execute(os.Stdout, nil)\n}\n",
		},
		"an embedded alias json keys by its name": {
			imports: "encoding/json fmt", declaration: "type UserID = string",
			rule: consistency_no_uppercase_initialism.Name,
			body: "// UserID names a user.\ntype UserID = string\n\ntype record struct{ UserID }\n\n" +
				"var encode = json.Marshal\n\nfunc main() {\n\tencoded, _ := encode(record{UserID: \"x\"})\n" +
				"\tfmt.Println(string(encoded))\n}\n",
		},
		"an embedded type json keys by its name": {
			imports: "encoding/json fmt", declaration: "type UserID string",
			rule: consistency_no_uppercase_initialism.Name,
			body: "// UserID names a user.\ntype UserID string\n\ntype record struct{ UserID }\n\n" +
				"var encode = json.Marshal\n\nfunc main() {\n\tencoded, _ := encode(record{UserID: \"x\"})\n" +
				"\tfmt.Println(string(encoded))\n}\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			requireUntouched(test, commandImporting(row.imports)+row.body, row.declaration, row.rule)
		})
	}
}

// A fixing run never renames a method net/rpc serves, whose clients call it by a name they send: this program calls its
// own, and answers "can't find method" once the method has another name.
func TestAFixingRunNeverRenamesAMethodCalledByNameOverRpc(test *testing.T) {
	test.Parallel()
	requireUntouched(test, commandImporting("fmt net net/rpc")+"// Pages serves pages.\ntype Pages struct{}\n\n"+
		"// FetchURL answers with the page's address.\n"+
		"func (Pages) FetchURL(name string, address *string) error {\n\t*address = \"/\" + name\n\treturn nil\n}\n\n"+
		"var register = rpc.Register\n\nfunc main() {\n\t_ = register(Pages{})\n"+
		"\tserved, called := net.Pipe()\n\tgo rpc.ServeConn(served)\n\tvar address string\n"+
		"\tfmt.Println(rpc.NewClient(called).Call(\"Pages.FetchURL\", \"x\", &address), address)\n}\n",
		"func (Pages) FetchURL", consistency_no_uppercase_initialism.Name)
}

// A run reads what the modules it requires do with a method's name: one that looks a method up keeps the name, and one
// that only has a Method of its own doesn't.
func TestAFixingRunAsksADependencyWhatItLooksUp(test *testing.T) {
	test.Parallel()
	const written = "// Command p serves pages.\npackage main\n\nimport \"example.com/caller\"\n\n" +
		"type pages struct{}\n\n// FetchURL answers with the page's address.\n" +
		"func (pages) FetchURL() string { return \"/\" }\n\nfunc main() { caller.Call(pages{}, \"Fetch\"+\"URL\") }\n"
	for name, row := range map[string]struct {
		body string
		want string
	}{
		"one that looks a method up": {
			body: "func Call(given any, name string) { reflect.ValueOf(given).MethodByName(name).Call(nil) }\n",
			want: "func (pages) FetchURL()",
		},
		"one that asserts to an interface it spells": {
			body: "func Call(given any, name string) {\n\t_ = reflect.TypeOf(name)\n" +
				"\tif found, is := given.(interface{ FetchURL() string }); is {\n\t\tfound.FetchURL()\n\t}\n}\n",
			want: "func (pages) FetchURL()",
		},
		"one with a Method of its own": {
			body: "type route struct{}\n\nfunc (route) Method(reflect.Kind) string { return \"\" }\n\n" +
				"// Call is kept.\nfunc Call(given any, name string) { _ = route{}.Method(reflect.TypeOf(given).Kind()) }\n",
			want: "func (pages) FetchUrl()",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			root, main := layProgram(test, written)
			dependency := filepath.Join(filepath.Dir(root), "caller-"+filepath.Base(root))
			if makeError := os.Mkdir(dependency, 0o755); makeError != nil {
				test.Fatal(makeError)
			}
			writeTo(test, filepath.Join(dependency, "go.mod"), "module example.com/caller\n\ngo 1.24\n")
			writeTo(test, filepath.Join(dependency, "caller.go"),
				"// Package caller calls.\npackage caller\n\nimport \"reflect\"\n\n// Call is kept.\n"+row.body)
			writeTo(test, filepath.Join(root, "go.mod"), "module example.com/p\n\ngo 1.24\n\n"+
				"require example.com/caller v0.0.0\n\nreplace example.com/caller => "+dependency+"\n")
			runLinked(test, root)
			after, readError := os.ReadFile(main)
			if readError != nil {
				test.Fatal(readError)
			}
			if !strings.Contains(string(after), row.want) {
				test.Errorf("want %q after the run:\n%s", row.want, after)
			}
		})
	}
}

// requireUntouched runs with fixes over program and requires it byte for byte as it was, so it writes what it wrote,
// with rule's finding still standing on the line that holds declaration.
func requireUntouched(test *testing.T, program string, declaration string, rule string) {
	test.Helper()
	root, main := layProgram(test, program)
	fixed := runLinked(test, root)
	after, readError := os.ReadFile(main)
	if readError != nil || string(after) != program {
		test.Fatalf("the run changed the program (%v):\n%s", readError, after)
	}
	line := strings.Count(program[:strings.Index(program, declaration)], "\n") + 1
	if !hasFinding(fixed.findings, rule, main, line) {
		test.Errorf("no finding of %s stands at line %d: %+v", rule, line, fixed.findings)
	}
}

// A build that stamps a variable by a name that isn't there builds all the same, with no stamp, so a rename leaves the
// variable alone. The run names the file that stamps it among its inputs, so an edit to that file is not answered from
// this run.
func TestAFixingRunNeverRenamesWhatABuildStamps(test *testing.T) {
	test.Parallel()
	program := commandImporting("fmt") + "var srcVersion = \"unset\"\n\nfunc main() { fmt.Println(srcVersion) }\n"
	root, main := layProgram(test, program)
	makefile := filepath.Join(root, "Makefile")
	writeTo(test, makefile, "build:\n\tgo build -ldflags \"-X main.srcVersion=1.2.3\"\n")
	fixed := runLinked(test, root)
	after, readError := os.ReadFile(main)
	if readError != nil || string(after) != program {
		test.Fatalf("the run changed the program (%v):\n%s", readError, after)
	}
	if !strings.Contains(fixed.standardError, "a build flag in Makefile stamps srcVersion") {
		test.Errorf("the run doesn't say why: %s", fixed.standardError)
	}
	if !slices.Contains(fixed.inputs.Files, makefile) {
		test.Errorf("the run's inputs don't name %s: %q", makefile, fixed.inputs.Files)
	}
}

// What no encoder reads is still renamed: a function, a type no value of which becomes an interface, under a directive
// that names it and comes out as written, with its field, and, where nothing looks a method up by its name, an
// interface's method with its implementation, whatever becomes an interface.
func TestAFixingRunStillRenamesWhatNoEncoderReads(test *testing.T) {
	test.Parallel()
	root, main := layProgram(test, "// Command p prints a name.\npackage main\n\nimport \"fmt\"\n\n"+
		"//go:generate stringer -type=srcRecord\ntype srcRecord struct {\n\tsrcName string\n}\n\n"+
		"type kept struct{ record srcRecord }\n\ntype held struct{}\n\n"+
		"// FetchURL is what a fetcher does.\nfunc (held) FetchURL() string { return \"x\" }\n\n"+
		"type fetcher interface{ FetchURL() string }\n\nfunc fetch(from fetcher) string { return from.FetchURL() }\n\n"+
		"func srcCount() int { return 1 }\n\n"+
		"func main() { fmt.Println(srcRecord{srcName: \"x\"}.srcName, srcCount(), fetch(held{})) }\n")
	runLinked(test, root)
	after, readError := os.ReadFile(main)
	if readError != nil {
		test.Fatal(readError)
	}
	for _, want := range []string{
		"//go:generate stringer -type=srcRecord\ntype sourceRecord struct", "sourceName string", "func sourceCount()",
		"interface{ FetchUrl() string }", "func (held) FetchUrl() string", "from.FetchUrl()",
		"sourceRecord{sourceName: \"x\"}.sourceName",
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
