package global_rename

import (
	"errors"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/rename/workspace"
)

// requireReason requires the refusal of oldName to spell each part, so a reader can find what refused it.
func requireReason(test *testing.T, result *Result, oldName string, parts ...string) {
	test.Helper()
	for _, rejection := range result.Rejections {
		if rejection.OldName != oldName {
			continue
		}
		for _, part := range parts {
			if !strings.Contains(rejection.Reason, part) {
				test.Errorf("%s was refused as %q, want it to name %q", oldName, rejection.Reason, part)
			}
		}
		return
	}
	test.Fatalf("%s was not refused: %+v", oldName, result.Accepted)
}

// encodedElsewhere is a record, a package b that declares what encodes it, and a windows command that hands it over in
// call, naming neither the record's package nor an encoder's.
func encodedElsewhere(declared string, call string) map[string]string {
	imports := "\t\"encoding/json\"\n"
	if strings.Contains(declared, "slog.") {
		imports += "\t\"log/slog\"\n"
	}
	if strings.Contains(call, "b.Coder") {
		declared += "\ntype Coder = json.Encoder\n"
	}
	return map[string]string{
		"internal/a/a.go":     "package a\n\ntype Record struct{ OwnerID string }\n",
		"internal/get/get.go": "package get\n\nimport \"fixture/internal/a\"\n\nfunc Record() a.Record { return a.Record{} }\n",
		"internal/b/b.go":     "package b\n\nimport (\n" + imports + "\t\"os\"\n)\n\n" + declared,
		"cmd/service/main_windows.go": "package main\n\nimport (\n\t\"fixture/internal/b\"\n" +
			"\t\"fixture/internal/get\"\n)\n\nfunc main() { " + call + " }\n",
	}
}

// What reads a name while the program runs, or a directive that spells it, refuses the rename when only another
// platform's build holds it. No proof under that platform can: it compares identifiers, and none of these is one. Each
// case is a reader in a file only windows builds, and the refusal names that file and that platform.
func TestAReaderOnlyAnotherPlatformBuildsRefusesTheRename(test *testing.T) {
	test.Parallel()
	recordFile := "package a\n\ntype Record struct{ OwnerID string }\n\n" +
		"func (Record) ReadURL() string { return \"\" }\n"
	for _, row := range []struct {
		name   string
		files  map[string]string
		target target
		class  string
		reason []string
	}{
		{
			name: "json reads a field",
			files: map[string]string{
				"internal/a/a.go": recordFile,
				"internal/a/encode_windows.go": "package a\n\nimport \"encoding/json\"\n\n" +
					"func encode(given Record) ([]byte, error) { return json.Marshal(given) }\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"json", "internal/a/encode_windows.go:5"},
		},
		{
			name: "json reads a field in a package that never names its type",
			files: map[string]string{
				"internal/a/a.go": recordFile,
				"internal/c/encode_other.go": "//go:build !windows\n\npackage c\n\n" +
					"func Encode(given any) ([]byte, error) { return nil, nil }\n",
				"internal/c/encode_windows.go": "package c\n\nimport \"encoding/json\"\n\n" +
					"func Encode(given any) ([]byte, error) { return json.Marshal(given) }\n",
				"cmd/show/main.go": "package main\n\n" +
					"import (\n\t\"fixture/internal/a\"\n\t\"fixture/internal/c\"\n)\n\n" +
					"func main() { _, _ = c.Encode(a.Record{}) }\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"json", "internal/c/encode_windows.go:5"},
		},
		{
			name: "json reads a field through a wrapper only windows calls",
			files: map[string]string{
				"internal/a/a.go": recordFile +
					"\nfunc write(given any) ([]byte, error) { return json.Marshal(given) }\n\nvar _ = write\n",
				"internal/a/encode_windows.go": "package a\n\nvar encoded, _ = write(Record{})\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"json", "internal/a/a.go"},
		},
		{
			name: "json reads a field in a package the host builds no file of",
			files: map[string]string{
				"internal/a/a.go": recordFile,
				"cmd/service/main_windows.go": "package main\n\nimport (\n\t\"encoding/json\"\n\n" +
					"\t\"fixture/internal/a\"\n)\n\nfunc main() { _, _ = json.Marshal(a.Record{}) }\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"json", "cmd/service/main_windows.go:9"},
		},
		{
			name: "json reads a field in a package the host builds no file of, which never names its type",
			files: map[string]string{
				"internal/a/a.go": recordFile,
				"internal/log/log_windows.go": "package log\n\nimport \"encoding/json\"\n\n" +
					"func Write(given any) ([]byte, error) { return json.Marshal(given) }\n",
				"internal/b/b.go": "package b\n",
				"internal/b/b_windows.go": "package b\n\nimport (\n\t\"fixture/internal/a\"\n" +
					"\t\"fixture/internal/log\"\n)\n\nvar written, _ = log.Write(a.Record{})\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"json", "internal/log/log_windows.go:5"},
		},
		{
			name: "a windows test encodes what its package holds and it never names",
			files: map[string]string{
				"internal/a/a.go": recordFile,
				"internal/get/get.go": "package get\n\nimport \"fixture/internal/a\"\n\n" +
					"func Record() a.Record { return a.Record{} }\n",
				"internal/b/b.go": "package b\n\nimport \"fixture/internal/get\"\n\nvar held = get.Record()\n",
				"internal/b/b_windows_test.go": "package b\n\nimport \"encoding/json\"\n\n" +
					"var encoded, _ = json.Marshal(held)\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"json", "internal/b/b_windows_test.go:5"},
		},
		{
			name: "windows puts a record in what the host encodes",
			files: map[string]string{
				"internal/a/a.go": recordFile,
				"internal/b/b.go": "package b\n\nimport \"encoding/json\"\n\ntype Envelope struct{ Payload any }\n\n" +
					"var Held Envelope\n\nfunc Send() ([]byte, error) { return json.Marshal(Held) }\n",
				"internal/b/b_windows.go": "package b\n\nimport \"fixture/internal/a\"\n\n" +
					"func init() { Held.Payload = a.Record{} }\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"json", "internal/b/b.go:9"},
		},
		{
			name:   "windows encodes with an encoder the host declares",
			files:  encodedElsewhere("var Encoder = json.NewEncoder(os.Stdout)\n", "_ = b.Encoder.Encode(get.Record())"),
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"json", "cmd/service/main_windows.go:8"},
		},
		{
			name: "windows encodes with an encoder a function gives it",
			files: encodedElsewhere("func Encoder() *json.Encoder { return json.NewEncoder(os.Stdout) }\n",
				"_ = b.Encoder().Encode(get.Record())"),
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"json", "cmd/service/main_windows.go:8"},
		},
		{
			name: "windows encodes with an encoder a function hands its callback",
			files: encodedElsewhere("func With(use func(*json.Encoder)) { use(json.NewEncoder(os.Stdout)) }\n",
				"b.With(func(encoder *b.Coder) { _ = encoder.Encode(get.Record()) })"),
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"json", "cmd/service/main_windows.go:8"},
		},
		{
			name: "windows encodes with a struct that embeds an encoder",
			files: encodedElsewhere("type Writer struct{ *json.Encoder }\n\n"+
				"var Writers = []Writer{{json.NewEncoder(os.Stdout)}}\n", "_ = b.Writers[0].Encode(get.Record())"),
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"json", "cmd/service/main_windows.go:8"},
		},
		{
			name: "windows encodes through an interface the host writes json behind",
			files: encodedElsewhere("type Sink interface{ Send(given any) error }\n\ntype sink struct{}\n\n"+
				"func (sink) Send(given any) error { return json.NewEncoder(os.Stdout).Encode(given) }\n\n"+
				"var Default Sink = sink{}\n", "_ = b.Default.Send(get.Record())"),
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"json", "cmd/service/main_windows.go:8"},
		},
		{
			name: "windows logs with a logger the host declares",
			files: encodedElsewhere("type Coder = json.Encoder\n\nvar Logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))\n",
				"b.Logger.Info(\"record\", \"value\", get.Record())"),
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"slog", "cmd/service/main_windows.go:8"},
		},
		{
			name: "windows keys a record into what the host encodes",
			files: map[string]string{
				"internal/a/a.go": recordFile,
				"internal/b/b.go": "package b\n\nimport \"encoding/json\"\n\ntype Envelope struct{ Payload any }\n\n" +
					"var Held Envelope\n\nfunc Send() ([]byte, error) { return json.Marshal(Held) }\n",
				"internal/get/get.go": "package get\n\nimport \"fixture/internal/a\"\n\n" +
					"func Record() a.Record { return a.Record{} }\n",
				"cmd/service/main_windows.go": "package main\n\nimport (\n\t\"fixture/internal/b\"\n" +
					"\t\"fixture/internal/get\"\n)\n\nfunc main() { b.Held = b.Envelope{Payload: get.Record()} }\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"json", "internal/b/b.go:9"},
		},
		{
			name: "windows returns a record to what the host encodes",
			files: map[string]string{
				"internal/a/a.go": recordFile,
				"internal/b/b.go": "package b\n\nimport \"encoding/json\"\n\n" +
					"func Send() ([]byte, error) { return json.Marshal(payload()) }\n",
				"internal/b/other.go": "//go:build !windows\n\npackage b\n\nfunc payload() any { return nil }\n",
				"internal/b/payload_windows.go": "package b\n\nimport \"fixture/internal/a\"\n\n" +
					"func payload() any { return a.Record{} }\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "encoding guard",
			reason: []string{"json", "internal/b/b.go:5"},
		},
		{
			name: "a type's name is printed",
			files: map[string]string{
				"internal/a/a.go": "package a\n\ntype pageURL struct{}\n\nvar _ = pageURL{}\n",
				"internal/a/print_windows.go": "package a\n\nimport \"fmt\"\n\n" +
					"func describe(given pageURL) string { return fmt.Sprintf(\"%T\", given) }\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "pageURL", Kind: KindType, NewName: "pageUrl"},
			class:  "encoding guard",
			reason: []string{"%T", "internal/a/print_windows.go:5"},
		},
		{
			name: "reflect looks a field up by a literal",
			files: map[string]string{
				"internal/a/a.go": recordFile,
				"internal/a/look_windows.go": "package a\n\nimport \"reflect\"\n\n" +
					"func owner(given any) string {\n" +
					"\treturn reflect.ValueOf(given).FieldByName(\"OwnerID\").String()\n}\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			class:  "string literal",
			reason: []string{"internal/a/look_windows.go:6"},
		},
		{
			name: "reflect calls a method by a name it computes",
			files: map[string]string{
				"internal/a/a.go": recordFile,
				"internal/a/call_windows.go": "package a\n\nimport \"reflect\"\n\n" +
					"func call(name string) { reflect.ValueOf(Record{}).MethodByName(name).Call(nil) }\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "ReadURL", Kind: KindMethod, NewName: "ReadUrl"},
			class:  "encoding guard",
			reason: []string{"internal/a/call_windows.go:5"},
		},
		{
			name: "a template calls a method",
			files: map[string]string{
				"internal/a/a.go": recordFile,
				"internal/a/page_windows.go": "package a\n\nimport (\n\t\"io\"\n\t\"text/template\"\n)\n\n" +
					"func show(page *template.Template) error { return page.Execute(io.Discard, Record{}) }\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "ReadURL", Kind: KindMethod, NewName: "ReadUrl"},
			class:  "encoding guard",
			reason: []string{"template", "internal/a/page_windows.go:8"},
		},
		{
			name: "a type is asserted to have the method's new name, in a package that never names it",
			files: map[string]string{
				"internal/a/a.go": recordFile,
				"internal/b/ask_windows.go": "package b\n\nfunc Ask(given any) bool {\n" +
					"\t_, reads := given.(interface{ ReadUrl() string })\n\treturn reads\n}\n",
				"internal/b/b.go": "package b\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "ReadURL", Kind: KindMethod, NewName: "ReadUrl"},
			class:  "interface satisfaction",
			reason: []string{"start satisfying", "internal/b/ask_windows.go:4"},
		},
		{
			name: "a type is asserted to have a method",
			files: map[string]string{
				"internal/a/a.go": recordFile,
				"internal/b/ask_windows.go": "package b\n\nfunc Ask(given any) bool {\n" +
					"\t_, reads := given.(interface{ ReadURL() string })\n\treturn reads\n}\n",
				"internal/b/b.go": "package b\n\nimport \"fixture/internal/a\"\n\nvar Kept a.Record\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "ReadURL", Kind: KindMethod, NewName: "ReadUrl"},
			class:  "implements an interface",
			reason: []string{"internal/b/ask_windows.go:4"},
		},
		{
			name: "a type is asserted to have a method, in its own package",
			files: map[string]string{
				"internal/a/a.go": recordFile,
				"internal/a/ask_windows.go": "package a\n\ntype reader interface{ ReadURL() string }\n\n" +
					"func Ask(given any) bool {\n\t_, reads := given.(reader)\n\treturn reads\n}\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "ReadURL", Kind: KindMethod, NewName: "ReadUrl"},
			class:  "interface satisfaction",
			reason: []string{"stop satisfying", "internal/a/ask_windows.go:3"},
		},
		{
			name: "a linkname directive names the platform's own declaration",
			files: map[string]string{
				"internal/a/a.go":       "package a\n\nfunc Name() int64 { return srcTime() }\n",
				"internal/a/a_other.go": "//go:build !windows\n\npackage a\n\nfunc srcTime() int64 { return 1 }\n",
				"internal/a/a_windows.go": "package a\n\nimport _ \"unsafe\" // for go:linkname\n\n" +
					"//go:linkname srcTime runtime.nanotime\nfunc srcTime() int64\n",
				"internal/a/empty.s": "",
			},
			target: target{PackageSuffix: "internal/a", Name: "srcTime", Kind: KindFunction, NewName: "sourceTime"},
			class:  "directive",
			reason: []string{"//go:linkname", "internal/a/a_windows.go"},
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			if source := row.files["internal/a/a.go"]; strings.Contains(source, "json.") {
				row.files["internal/a/a.go"] = strings.Replace(source, "package a\n",
					"package a\n\nimport \"encoding/json\"\n", 1)
			}
			loaded := newFixture(test, row.files).load(test)
			result := Plan(loaded, propose(test, loaded, row.target), Options{RequireSoundPlatforms: true})
			requireRefused(test, result, row.target.Name, row.class)
			requireReason(test, result, row.target.Name, append(row.reason, "as windows/amd64 builds it")...)
		})
	}
}

// A platform whose build reads nothing by name refuses nothing: a field json reads there under a tag that names its
// key, and one that no encoder there is handed, are renamed. The platform that no use reaches is asked what reads the
// name and is not loaded again for a proof, since the rewrite edits no file only it builds.
func TestAPlatformThatReadsNoNameRefusesNothing(test *testing.T) {
	test.Parallel()
	loaded := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\ntype Tagged struct {\n\tOwnerID string `json:\"owner\"`\n}\n\n" +
			"type Unread struct{ GroupID string }\n",
		"internal/c/encode_other.go": "//go:build !windows\n\npackage c\n\n" +
			"func Encode(given any) []byte { return nil }\n",
		"internal/c/encode_windows.go": "package c\n\nimport \"encoding/json\"\n\n" +
			"func Encode(given any) []byte {\n\tencoded, _ := json.Marshal(given)\n\treturn encoded\n}\n",
		"cmd/show/main.go": "package main\n\nimport (\n\t\"fixture/internal/a\"\n\t\"fixture/internal/c\"\n)\n\n" +
			"func main() {\n\tprintln(string(c.Encode(a.Tagged{})), a.Unread{}.GroupID)\n}\n",
	}).load(test)
	loader, counts := countingLoader(loaded)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
		target{PackageSuffix: "internal/a", Name: "GroupID", Kind: KindField, NewName: "GroupId"},
	), Options{RequireSoundPlatforms: true, LoadPlatform: loader})
	requireAccepted(test, result, 2)
	if counts["windows/amd64"] != 1 || len(result.Platforms()) != 0 {
		test.Errorf("want windows loaded once and no platform left to prove under, got %v and %v", counts,
			result.Platforms())
	}
}

// A load of a platform is the whole tree again, so none is made to ask what reads a name when no file the host leaves
// out could: one that reads nothing by name, one whose json no value of the type can reach, and one that
// prints a type's name, which no field's rename changes, and one that calls a method a json encoder's shares its name
// with.
func TestAPlatformIsNotLoadedToAskWhatNoFileThereCouldRead(test *testing.T) {
	test.Parallel()
	loaded := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\ntype Record struct{ OwnerID string }\n",
		"internal/b/b.go": "package b\n\nimport (\n\t\"fixture/internal/a\"\n\t\"fixture/internal/lock\"\n)\n\n" +
			"func Run() a.Record {\n\tlock.Lock()\n\treturn a.Record{}\n}\n",
		"internal/lock/lock_other.go":   "//go:build !windows\n\npackage lock\n\nfunc Lock() {}\n",
		"internal/lock/lock_windows.go": "package lock\n\nfunc Lock() {}\n",
		"internal/code/code.go": "package code\n\nimport (\n\t\"encoding/json\"\n\t\"os\"\n\n\t\"fixture/internal/d\"\n)\n\n" +
			"var Encoder = json.NewEncoder(os.Stdout)\n\ntype Codec struct{}\n\n" +
			"func (Codec) Encode(text string) string { return text }\n\nvar Text Codec\n\nvar Kept = d.Held\n",
		"internal/code/code_netbsd.go":  "package code\n\nfunc encoded() string { return Text.Encode(\"\") }\n",
		"internal/watch/watch_plan9.go": "package watch\n\nfunc Watch(name string) string { return name }\n",
		"internal/d/d.go":               "package d\n\nimport \"fixture/internal/a\"\n\nvar Held a.Record\n",
		"internal/e/e.go":               "package e\n\nimport \"fixture/internal/d\"\n\nvar Kept = d.Held\n",
		"internal/e/print_solaris.go": "package e\n\nimport \"fmt\"\n\n" +
			"func describe() string { return fmt.Sprintf(\"%T\", Kept) }\n",
		"internal/c/c.go": "package c\n",
		"internal/c/encode_openbsd.go": "package c\n\nimport \"encoding/json\"\n\n" +
			"var encoded, _ = json.Marshal(\"c\")\n",
	}).load(test)
	loader, counts := countingLoader(loaded)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
	), Options{RequireSoundPlatforms: true, LoadPlatform: loader})
	requireAccepted(test, result, 1)
	if len(counts) != 0 {
		test.Errorf("no file could read the field by name, and %v were loaded to ask", counts)
	}
}

// A field only another platform's json reads gains the tag that keeps its key, as one the host's reads does.
func TestAFieldAnotherPlatformEncodesIsTagged(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\ntype Record struct {\n\tOwnerID string\n}\n",
		"internal/a/encode_windows.go": "package a\n\nimport \"encoding/json\"\n\n" +
			"func encode(given Record) ([]byte, error) { return json.Marshal(given) }\n",
	})
	loaded := fixture.load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
	), Options{TagEncodedFields: true})
	requireAccepted(test, result, 1)
	applyClean(test, fixture, loaded, result)
	if source := fixture.read(test, "internal/a/a.go"); !strings.Contains(source, "OwnerId string `json:\"OwnerID\"`") {
		test.Errorf("the field was renamed without the tag that keeps its key:\n%s", source)
	}
}

// A platform that does not load, or where no package type-checks, cannot say what reads a name there, so a rename
// something could read by name is refused, wherever the file only it builds is, and one nothing can is not.
func TestAPlatformThatSaysNothingRefusesWhatCouldBeReadThere(test *testing.T) {
	test.Parallel()
	loaded := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\ntype Record struct{ OwnerID string }\n\nfunc ParseURL() {}\n",
		"internal/c/c.go": "package c\n",
		"internal/c/encode_windows.go": "package c\n\nimport \"encoding/json\"\n\n" +
			"func Encode(given any) ([]byte, error) { return json.Marshal(given) }\n",
		"cmd/show/main.go": "package main\n\n" +
			"import (\n\t\"fixture/internal/a\"\n\t_ \"fixture/internal/c\"\n)\n\nfunc main() { _ = a.Record{} }\n",
	}).load(test)
	doesNotLoad := func(workspace.Platform, map[string][]byte) (*workspace.PlatformLoad, error) {
		return nil, errors.New("planted")
	}
	typeChecksNothing := func(platform workspace.Platform, _ map[string][]byte) (*workspace.PlatformLoad, error) {
		return loaded.PlatformLoadOf(platform, nil), nil
	}
	for _, row := range []struct {
		name   string
		load   func(workspace.Platform, map[string][]byte) (*workspace.PlatformLoad, error)
		reason string
	}{
		{"it does not load", doesNotLoad, "planted"},
		{"nothing type-checks", typeChecksNothing, "nothing type-checks"},
	} {
		result := Plan(loaded, propose(test, loaded,
			target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
			target{PackageSuffix: "internal/a", Name: "ParseURL", Kind: KindFunction, NewName: "ParseUrl"},
		), Options{RequireSoundPlatforms: true, LoadPlatform: row.load})
		test.Log(row.name)
		requireAccepted(test, result, 1)
		requireRefused(test, result, "OwnerID", "platform")
		requireReason(test, result, "OwnerID", "windows/amd64", row.reason)
	}
}
