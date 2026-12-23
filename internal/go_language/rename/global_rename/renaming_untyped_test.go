package global_rename

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// taggedRecord is a package with a record a file could read by name, and the names the untyped rows rename.
const taggedRecord = "package a\n\ntype Record struct{ OwnerID string }\n\n" +
	"func (Record) ReadURL() string { return \"\" }\n"

// A file no load type-checks refuses a rename it could name or could read by name, whichever kind of file it is, and
// the reason says which: assembly, a file behind a tag of its own, one in a package that fails on its platform, or one
// in a module the workspace does not use. Each case is a rename that would leave the tree broken or change what it
// writes, with nothing said by the proof, which holds none of these files.
func TestAFileNoLoadTypeChecksRefusesTheRename(test *testing.T) {
	test.Parallel()
	ownerId := target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"}
	readUrl := target{PackageSuffix: "internal/a", Name: "ReadURL", Kind: KindMethod, NewName: "ReadUrl"}
	tagged := "//go:build integration\n\n"
	for _, row := range []struct {
		name   string
		files  map[string]string
		target target
		class  string
		reason []string
	}{
		{
			name: "assembly reads a constant",
			files: map[string]string{
				"internal/a/a.go": "package a\n\nconst srcName = 8\n\nfunc Size() int { return srcName }\n",
				"internal/a/a.s": "#include \"go_asm.h\"\n#include \"textflag.h\"\n" +
					"DATA table<>+0(SB)/8, $const_srcName\nGLOBL table<>(SB), RODATA, $8\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "srcName", Kind: KindConst, NewName: "sourceName"},
			class:  "outside the load",
			reason: []string{"internal/a/a.s", "assembly"},
		},
		{
			name: "assembly reads a field's offset",
			files: map[string]string{
				"internal/a/a.go": "package a\n\ntype record struct{ src int }\n\nvar _ = record{}.src\n",
				"internal/a/a.s": "#include \"go_asm.h\"\n" +
					"DATA table<>+0(SB)/8, $record_src\nGLOBL table<>(SB), 8, $8\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "src", Kind: KindField, NewName: "source"},
			class:  "outside the load",
			reason: []string{"internal/a/a.s", "assembly"},
		},
		{
			name: "assembly of an architecture the host is not reads a variable",
			files: map[string]string{
				"internal/a/a.go": "package a\n\nvar srcName = 8\n\nfunc Size() int { return srcName }\n",
				"internal/a/a_s390x.s": "#include \"textflag.h\"\nTEXT \u00b7read(SB), NOSPLIT, $0-8\n" +
					"\tMOVD \u00b7srcName(SB), R1\n\tRET\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "srcName", Kind: KindVariable, NewName: "sourceName"},
			class:  "outside the load",
			reason: []string{"internal/a/a_s390x.s", "assembly"},
		},
		{
			name: "another package's assembly names a function by its path",
			files: map[string]string{
				"internal/a/a.go": "package a\n\nfunc srcSum() int { return 1 }\n\nvar _ = srcSum\n",
				"internal/b/b.go": "package b\n",
				"internal/b/b.s":  "TEXT \u00b7call(SB), 4, $0-0\n\tJMP fixture\u2215internal\u2215a\u00b7srcSum(SB)\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "srcSum", Kind: KindFunction, NewName: "sourceSum"},
			class:  "outside the load",
			reason: []string{"internal/b/b.s", "assembly"},
		},
		{
			name: "assembly names a parameter of the function it defines",
			files: map[string]string{
				"internal/a/a.go": "package a\n\nfunc double(src int) int\n\nvar _ = double\n",
				// An architecture the host is not, so its instructions are read here and assembled by nothing.
				"internal/a/a_s390x.s": "TEXT \u00b7double(SB), 4, $0-16\n\tMOVD src+0(FP), R1\n\tRET\n",
				"internal/a/empty.s":   "",
			},
			target: target{PackageSuffix: "internal/a", Name: "src", Kind: KindVariable, NewName: "source"},
			class:  "outside the load",
			reason: []string{"internal/a/a_s390x.s", "assembly"},
		},
		{
			name: "json behind a tag reads a field",
			files: map[string]string{
				"internal/a/a.go": taggedRecord,
				"internal/a/encode.go": tagged + "package a\n\nimport \"encoding/json\"\n\n" +
					"func encode(given Record) ([]byte, error) { return json.Marshal(given) }\n",
			},
			target: ownerId,
			class:  "encoding guard",
			reason: []string{"json", "internal/a/encode.go", "without a tag of its own"},
		},
		{
			name: "json behind a tag reads a field in a package that never names its type",
			files: map[string]string{
				"internal/a/a.go":     taggedRecord,
				"internal/c/other.go": "//go:build !integration\n\npackage c\n\nfunc Encode(given any) {}\n",
				"internal/c/encode.go": tagged + "package c\n\nimport \"encoding/json\"\n\n" +
					"func Encode(given any) { _, _ = json.Marshal(given) }\n",
				"cmd/show/main.go": "package main\n\n" +
					"import (\n\t\"fixture/internal/a\"\n\t\"fixture/internal/c\"\n)\n\n" +
					"func main() { c.Encode(a.Record{}) }\n",
			},
			target: ownerId,
			class:  "encoding guard",
			reason: []string{"json", "internal/c/encode.go", "without a tag of its own"},
		},
		{
			name: "a test behind a tag spells the key json writes",
			files: map[string]string{
				"internal/a/a.go": taggedRecord,
				"internal/a/encode_test.go": tagged + "package a\n\nimport \"encoding/json\"\n\nfunc same() bool {\n" +
					"\tencoded, _ := json.Marshal(Record{})\n\treturn string(encoded) == `{\"OwnerID\":\"\"}`\n}\n",
			},
			target: ownerId,
			class:  "encoding guard",
			reason: []string{"json", "internal/a/encode_test.go"},
		},
		{
			name: "a file behind a tag calls a wrapper of json",
			files: map[string]string{
				"internal/a/a.go": taggedRecord,
				"internal/log/log.go": "package log\n\nimport \"encoding/json\"\n\n" +
					"func Write(given any) { _, _ = json.Marshal(given) }\n",
				"internal/a/write.go": tagged + "package a\n\nimport \"fixture/internal/log\"\n\n" +
					"func write() { log.Write(Record{}) }\n",
			},
			target: ownerId,
			class:  "encoding guard",
			reason: []string{"json", "internal/a/write.go through log's Write", "without a tag of its own"},
		},
		{
			name: "a file behind a tag encodes with an encoder another package declares",
			files: map[string]string{
				"internal/a/a.go": taggedRecord,
				"internal/out/out.go": "package out\n\nimport (\n\t\"encoding/json\"\n\t\"os\"\n)\n\n" +
					"var Encoder = json.NewEncoder(os.Stdout)\n",
				"internal/a/write.go": tagged + "package a\n\nimport \"fixture/internal/out\"\n\n" +
					"func write() error { return out.Encoder.Encode(Record{}) }\n",
			},
			target: ownerId,
			class:  "encoding guard",
			reason: []string{"json", "internal/a/write.go through json's Encode", "without a tag of its own"},
		},
		{
			name: "a file behind a tag prints a type's name",
			files: map[string]string{
				"internal/a/a.go": "package a\n\ntype pageURL struct{}\n\nvar _ = pageURL{}\n",
				"internal/a/print.go": tagged + "package a\n\nimport \"fmt\"\n\n" +
					"func describe(given any) string { return fmt.Sprintf(\"%T\", given) }\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "pageURL", Kind: KindType, NewName: "pageUrl"},
			class:  "encoding guard",
			reason: []string{"%T", "internal/a/print.go"},
		},
		{
			name: "a file behind a tag looks a tagged field up by a literal",
			files: map[string]string{
				"internal/a/a.go": "package a\n\ntype Record struct {\n\tOwnerID string `json:\"owner\"`\n}\n",
				"internal/a/look.go": tagged + "package a\n\nimport \"reflect\"\n\nfunc owner(given any) string {\n" +
					"\treturn reflect.ValueOf(given).FieldByName(\"OwnerID\").String()\n}\n",
			},
			target: ownerId,
			class:  "string literal",
			reason: []string{"internal/a/look.go"},
		},
		{
			name: "a file behind a tag calls a method by a name it computes",
			files: map[string]string{
				"internal/a/a.go": taggedRecord,
				"internal/a/call.go": tagged + "package a\n\nimport \"reflect\"\n\n" +
					"func call(given any, name string) { reflect.ValueOf(given).MethodByName(name).Call(nil) }\n",
			},
			target: readUrl,
			class:  "encoding guard",
			reason: []string{"MethodByName", "internal/a/call.go"},
		},
		{
			name: "a linkname directive behind a tag names its own declaration",
			files: map[string]string{
				"internal/a/a.go":     "package a\n\nfunc Name() int64 { return srcTime() }\n",
				"internal/a/other.go": "//go:build !integration\n\npackage a\n\nfunc srcTime() int64 { return 1 }\n",
				"internal/a/time.go": tagged + "package a\n\nimport _ \"unsafe\" // for go:linkname\n\n" +
					"//go:linkname srcTime runtime.nanotime\nfunc srcTime() int64\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "srcTime", Kind: KindFunction, NewName: "sourceTime"},
			class:  "directive",
			reason: []string{"internal/a/time.go"},
		},
		{
			name: "a linkname directive behind a tag names another package's function",
			files: map[string]string{
				"internal/a/a.go": "package a\n\nfunc srcTime() int64 { return 1 }\n\nvar _ = srcTime\n",
				"internal/b/b.go": "package b\n",
				"internal/b/time.go": tagged + "package b\n\nimport _ \"unsafe\" // for go:linkname\n\n" +
					"//go:linkname now fixture/internal/a.srcTime\nfunc now() int64\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "srcTime", Kind: KindFunction, NewName: "sourceTime"},
			class:  "directive",
			reason: []string{"internal/b/time.go"},
		},
		{
			name: "a file behind a tag declares the new name",
			files: map[string]string{
				"internal/a/a.go": "package a\n\nvar srcName = \"x\"\n\nfunc Name() string { return srcName }\n",
				"internal/a/b.go": tagged + "package a\n\nvar sourceName = \"y\"\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "srcName", Kind: KindVariable, NewName: "sourceName"},
			class:  "outside the load",
			reason: []string{"new name", "internal/a/b.go", "without a tag of its own"},
		},
		{
			name: "a file behind a tag gives a field's type a method of the new name",
			files: map[string]string{
				"internal/a/a.go": "package a\n\ntype answer struct{ src string }\n\nvar _ = answer{}.src\n",
				"internal/a/b.go": tagged + "package a\n\nfunc (answer) source() string { return \"\" }\n",
			},
			target: target{PackageSuffix: "internal/a", Name: "src", Kind: KindField, NewName: "source"},
			class:  "outside the load",
			reason: []string{"new name", "internal/a/b.go"},
		},
		{
			name: "a file behind a tag asserts a value to have the method's new name",
			files: map[string]string{
				"internal/a/a.go":     taggedRecord,
				"internal/c/other.go": "//go:build !integration\n\npackage c\n\nfunc Ask(given any) {}\n",
				"internal/c/ask.go": tagged + "package c\n\nfunc Ask(given any) {\n" +
					"\tif _, reads := given.(interface{ ReadUrl() string }); reads {\n\t\tpanic(\"read\")\n\t}\n}\n",
				"cmd/show/main.go": "package main\n\n" +
					"import (\n\t\"fixture/internal/a\"\n\t\"fixture/internal/c\"\n)\n\n" +
					"func main() { c.Ask(a.Record{}) }\n",
			},
			target: readUrl,
			class:  "outside the load",
			reason: []string{"new name", "internal/c/ask.go", "without a tag of its own"},
		},
		{
			name: "json reads a field in a package that fails on its platform",
			files: map[string]string{
				"internal/a/a.go":     taggedRecord,
				"internal/c/other.go": "//go:build !windows\n\npackage c\n\nfunc Encode(given any) {}\n",
				"internal/c/encode_windows.go": "package c\n\nimport \"encoding/json\"\n\n" +
					"func Encode(given any) { _, _ = json.Marshal(given) }\n\nvar broken int = \"\"\n",
				"cmd/show/main.go": "package main\n\n" +
					"import (\n\t\"fixture/internal/a\"\n\t\"fixture/internal/c\"\n)\n\n" +
					"func main() { c.Encode(a.Record{}) }\n",
			},
			target: ownerId,
			class:  "encoding guard",
			reason: []string{"json", "internal/c/encode_windows.go", "does not type-check as windows/amd64"},
		},
		{
			name: "a module the workspace does not use reads a field through a package of its own",
			files: map[string]string{
				"internal/a/a.go": taggedRecord,
				"tools/go.mod":    "module fixture/tools\n\ngo 1.27\n",
				"tools/get/get.go": "package get\n\nimport \"fixture/internal/a\"\n\n" +
					"func Record() a.Record { return a.Record{} }\n",
				"tools/show/show.go": "package show\n\nimport \"fixture/tools/get\"\n\n" +
					"func Owner() string { return get.Record().OwnerID }\n",
			},
			target: ownerId,
			class:  "outside the load",
			reason: []string{"tools/show/show.go", "in tools, a module the workspace does not use"},
		},
		{
			name: "a module the workspace does not use encodes a record",
			files: map[string]string{
				"internal/a/a.go": taggedRecord,
				"tools/go.mod":    "module fixture/tools\n\ngo 1.27\n",
				"tools/get/get.go": "package get\n\nimport (\n\t\"encoding/json\"\n\n\t\"fixture/internal/a\"\n)\n\n" +
					"func Encoded() ([]byte, error) { return json.Marshal(a.Record{}) }\n",
			},
			target: ownerId,
			class:  "encoding guard",
			reason: []string{"tools/get/get.go", "in tools, a module the workspace does not use"},
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			loaded := newFixture(test, row.files).load(test)
			result := Plan(loaded, propose(test, loaded, row.target), Options{
				RequireSoundPlatforms: true, PinnedLibraries: map[string]string{"fixture/internal/a": "the fixture"},
			})
			requireRefused(test, result, row.target.Name, row.class)
			requireReason(test, result, row.target.Name, row.reason...)
		})
	}
}

// A file no load type-checks that neither names a declaration nor could be handed what it holds leaves its rename
// alone: assembly that spells the name in a comment, a tagged file that only compares with reflect, a tagged command
// whose json never sees the type, a tagged test whose json reads what it wrote itself, and one whose json reads a field
// its own tag names.
func TestAFileNoLoadTypeChecksThatCannotReadANameRefusesNothing(test *testing.T) {
	test.Parallel()
	loaded := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\nconst srcName = 8\n\ntype Record struct{ OwnerID string }\n\n" +
			"func Size() int { return srcName }\n",
		"internal/a/a.s": "// srcName is read in a.go.\n" +
			"TEXT \u00b7unused(SB), 4, $0-0 /* srcName */\n\tRET\n",
		"internal/a/encode_test.go": "//go:build integration\n\npackage a\n\nimport \"encoding/json\"\n\n" +
			"func encode() ([]byte, error) { return json.Marshal(Record{}) }\n",
		"internal/a/same.go": "//go:build integration\n\npackage a\n\nimport \"reflect\"\n\n" +
			"func same(left, right Record) bool { return reflect.DeepEqual(left, right) }\n",
		// words.go spells each kind of name that leads to json in package log and means none of them: a function it
		// does not import, a field it neither selects nor keys, an unexported method, a method's name as a literal's
		// key, and another as a function of a package it imports.
		"internal/log/log.go": "package log\n\nimport \"encoding/json\"\n\ntype Line struct{ Value any }\n\n" +
			"var held Line\n\nfunc Write(given any) { _, _ = json.Marshal(given) }\n\n" +
			"func (Line) send(given any) { _, _ = json.Marshal(given) }\n\n" +
			"func Send() { _, _ = json.Marshal(held) }\n\n" +
			"func (Line) Encode(given any) { _, _ = json.Marshal(given) }\n\n" +
			"func (Line) Clone(given any) { _, _ = json.Marshal(given) }\n",
		"internal/a/record.go": "package a\n\nimport \"fixture/internal/use\"\n\nvar _ = use.Used\n",
		"internal/use/use.go":  "package use\n\nimport \"fixture/internal/log\"\n\nvar Used = log.Send\n",
		"internal/a/words.go": "//go:build integration\n\npackage a\n\nimport \"strings\"\n\ntype sender struct{}\n\n" +
			"func (sender) send(Value Record) Record { return Value }\n\n" +
			"func Write() Record { return sender{}.send(Record{}) }\n\n" +
			"var cloned = strings.Clone(\"\")\n\nvar keyed = struct{ Encode func(Record) }{Encode: func(Record) {}}\n",
		"cmd/other/main.go": "package main\n\nfunc main() {}\n",
		"cmd/other/encode.go": "//go:build integration\n\npackage main\n\nimport \"encoding/json\"\n\n" +
			"var encoded, _ = json.Marshal(struct{ Other string }{})\n",
		"internal/b/b.go": "package b\n\ntype Tagged struct {\n\tGroupID string `json:\"group\"`\n}\n",
		"internal/b/encode_test.go": "//go:build integration\n\npackage b\n\nimport \"encoding/json\"\n\n" +
			"func encode() ([]byte, error) { return json.Marshal(Tagged{}) }\n",
	}).load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "srcName", Kind: KindConst, NewName: "sourceName"},
		target{PackageSuffix: "internal/a", Name: "OwnerID", Kind: KindField, NewName: "OwnerId"},
		target{PackageSuffix: "internal/b", Name: "GroupID", Kind: KindField, NewName: "GroupId"},
	), Options{RequireSoundPlatforms: true})
	requireAccepted(test, result, 3)
}

// A Go file reached by two names is two files to every load and one on disk, so a rename proved for one package would
// be made in the other unproved: refused under both, naming both.
func TestARenameInOneFileUnderTwoNamesIsRefused(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, map[string]string{
		"internal/a/x.go": "package a\n\nvar srcName = \"x\"\n\nfunc Name() string { return srcName }\n",
		"internal/a/y.go": "package a\n\nvar sourceName = \"y\"\n\nfunc Other() string { return sourceName }\n",
		"internal/b/b.go": "package a\n",
	})
	if linkError := os.Symlink("../a/x.go", filepath.Join(fixture.root, "internal/b/x.go")); linkError != nil {
		test.Fatal(linkError)
	}
	loaded := fixture.load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/b", Name: "srcName", Kind: KindVariable, NewName: "sourceName"},
	), Options{RequireSoundPlatforms: true})
	requireRefused(test, result, "srcName", "file")
	requireReason(test, result, "srcName", "one file under two names", "internal/a/x.go", "internal/b/x.go")
}

// What a folder the plan can't read holds could name anything, so a rename code outside a function can see is refused,
// naming the folder.
func TestAFolderThePlanCannotReadRefusesTheRename(test *testing.T) {
	test.Parallel()
	if os.Getuid() == 0 {
		test.Skip("root reads a folder whatever its mode, so run this as another user")
	}
	fixture := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\nvar srcName = \"x\"\n\nfunc Name() string { return srcName }\n",
		"locked/b.go":     "package locked\n",
	})
	loaded := fixture.load(test)
	locked := filepath.Join(fixture.root, "locked")
	if modeError := os.Chmod(locked, 0); modeError != nil {
		test.Fatal(modeError)
	}
	test.Cleanup(func() {
		if modeError := os.Chmod(locked, 0o755); modeError != nil {
			test.Error(modeError)
		}
	})
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "srcName", Kind: KindVariable, NewName: "sourceName"},
	), Options{RequireSoundPlatforms: true})
	requireRefused(test, result, "srcName", "outside the load")
	requireReason(test, result, "srcName", "locked could not be read")
	if strings.Contains(result.Rejections[0].Reason, fixture.root+"/internal") {
		test.Errorf("the reason names another folder: %q", result.Rejections[0].Reason)
	}
}
