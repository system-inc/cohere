package global_rename

import (
	"cmp"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/cgo_testing"
)

// uncheckedFixture is a package a, with files over it, and a package b other files can add to.
func uncheckedFixture(declares string, files map[string]string) map[string]string {
	whole := map[string]string{"internal/a/a.go": "package a\n\n" + declares, "internal/b/b.go": "package b\n"}
	for name, contents := range files {
		whole[name] = contents
	}
	return whole
}

// Nothing type-checks assembly, a directive, or a file behind a tag, so a rename one of them names, or whose new name
// one already holds, would leave a tree that builds here and nowhere else. Each is refused, naming the file.
func TestARenameWhatNothingTypeChecksNamesIsRefused(test *testing.T) {
	test.Parallel()
	const constant = "const srcName = 8\n\nfunc Size() int { return srcName }\n"
	const variable = "var srcName = 8\n\nfunc Size() int { return srcName }\n"
	const function = "func srcName() int { return 1 }\n\nvar _ = srcName\n"
	const field = "type record struct{ srcName int }\n\nvar _ = record{}.srcName\n"
	const method = "type record struct{}\n\nfunc (record) srcName() {}\n\nvar _ = record.srcName\n"
	const tagged = "//go:build extra\n\n"
	const unsafe = "import _ \"unsafe\" // for go:linkname\n\n"
	for name, row := range map[string]struct {
		declares string
		files    map[string]string
		kind     string
		// reasons are what the refusal says, or none where the name is renamed.
		reasons []string
	}{
		"assembly, a constant": {
			declares: constant, kind: KindConst,
			files:   map[string]string{"internal/a/a_s390x.s": "DATA table<>+0(SB)/8, $const_srcName\n"},
			reasons: []string{"internal/a/a_s390x.s names srcName", "assembly"},
		},
		"assembly, a field's offset": {
			declares: field, kind: KindField,
			files:   map[string]string{"internal/a/a_s390x.s": "DATA table<>+0(SB)/8, $record_srcName\n"},
			reasons: []string{"internal/a/a_s390x.s names srcName"},
		},
		"assembly, a type's size": {
			declares: "type srcName struct{ held int }\n\nvar _ srcName\n", kind: KindType,
			files:   map[string]string{"internal/a/a_s390x.s": "DATA table<>+0(SB)/8, $srcName__size\n"},
			reasons: []string{"internal/a/a_s390x.s names srcName"},
		},
		"assembly of another architecture, a variable": {
			declares: variable, kind: KindVariable,
			files:   map[string]string{"internal/a/a_s390x.s": "\tMOVD \u00b7srcName(SB), R1\n"},
			reasons: []string{"internal/a/a_s390x.s names srcName"},
		},
		"assembly, by a header it includes": {
			declares: constant, kind: KindConst,
			files: map[string]string{
				"internal/a/a_s390x.s":    "#include \"go_asm.h\"\n#include \"../shared/names.h\"\n",
				"internal/shared/names.h": "#define SIZE const_srcName\n",
			},
			reasons: []string{"internal/a/a_s390x.s names srcName"},
		},
		"another package's assembly, by the path": {
			declares: function, kind: KindFunction,
			files:   map[string]string{"internal/b/b_s390x.s": "\tJMP fixture\u2215internal\u2215a\u00b7srcName(SB)\n"},
			reasons: []string{"fixture/internal/a.srcName is named in internal/b/b_s390x.s"},
		},
		"another package's assembly, by a path with a dot": {
			declares: function, kind: KindFunction,
			files: map[string]string{
				"go.mod":               "module example.com/p\n\ngo 1.27\n",
				"internal/b/b_s390x.s": "\tMOVD example\u00b7com\u2215p\u2215internal\u2215a\u00b7srcName+8(SB), R1\n",
			},
			reasons: []string{"example.com/p/internal/a.srcName is named in internal/b/b_s390x.s"},
		},
		"assembly, the new name": {
			declares: function, kind: KindFunction,
			files:   map[string]string{"internal/a/a_s390x.s": "TEXT \u00b7sourceName(SB), 4, $0-0\n"},
			reasons: []string{"internal/a/a_s390x.s names sourceName"},
		},
		"assembly, a comment, and another package's own name": {
			declares: function, kind: KindFunction,
			files: map[string]string{
				"internal/a/a_s390x.s": "// srcName is in a.go.\nTEXT \u00b7other(SB), 4, $0-0 /* srcName */\n",
				"internal/b/b_s390x.s": "TEXT \u00b7srcName(SB), 4, $0-0\n",
			},
		},
		"a linkname behind a tag, its own declaration": {
			declares: "func Name() int { return srcName() }\n", kind: KindFunction,
			files: map[string]string{
				"internal/a/other.go": "//go:build !extra\n\npackage a\n\nfunc srcName() int { return 1 }\n",
				"internal/a/extra.go": tagged + "package a\n\n" + unsafe +
					"//go:linkname srcName runtime.nanotime\nfunc srcName() int\n",
			},
			reasons: []string{"//go:linkname", "internal/a/extra.go"},
		},
		"a linkname in a file only another platform builds": {
			declares: "func Name() int { return srcName() }\n", kind: KindFunction,
			files: map[string]string{
				"internal/a/other.go": "//go:build !plan9\n\npackage a\n\nfunc srcName() int { return 1 }\n",
				"internal/a/a_plan9.go": "package a\n\n" + unsafe +
					"//go:linkname srcName runtime.nanotime\nfunc srcName() int\n",
				"internal/a/empty.s": "",
			},
			reasons: []string{"//go:linkname", "internal/a/a_plan9.go"},
		},
		"another package's linkname behind a tag, its target": {
			declares: function, kind: KindFunction,
			files: map[string]string{"internal/b/extra.go": tagged + "package b\n\n" + unsafe +
				"//go:linkname now fixture/internal/a.srcName\nfunc now() int\n"},
			reasons: []string{"//go:linkname", "internal/b/extra.go"},
		},
		"a linkname to a method, here": {
			declares: method, kind: KindMethod,
			files: map[string]string{
				"internal/b/now.go": "package b\n\n" + unsafe +
					"//go:linkname now fixture/internal/a.record.srcName\nfunc now()\n",
				"internal/b/empty.s": "",
			},
			reasons: []string{"//go:linkname", "internal/b/now.go"},
		},
		"a linkname to the new name": {
			declares: function, kind: KindFunction,
			files: map[string]string{"internal/b/extra.go": tagged + "package b\n\n" + unsafe +
				"//go:linkname now fixture/internal/a.sourceName\nfunc now() int { return 2 }\n"},
			reasons: []string{"//go:linkname", "internal/b/extra.go"},
		},
		"a linkname to a function of a field's name": {
			declares: field, kind: KindField,
			files: map[string]string{"internal/b/extra.go": tagged + "package b\n\n" + unsafe +
				"//go:linkname now fixture/internal/a.srcName\nfunc now() int\n"},
		},
		"an export to C behind a tag": {
			declares: "func Name() int { return srcName() }\n", kind: KindFunction,
			files: map[string]string{
				"internal/a/other.go": "//go:build !extra\n\npackage a\n\nfunc srcName() int { return 1 }\n",
				"internal/a/extra.go": tagged + "package a\n\nimport \"C\"\n\n" +
					"//export srcName\nfunc srcName() int { return 1 }\n",
			},
			reasons: []string{"//export", "internal/a/extra.go"},
		},
		"a linkname to another package's own": {
			declares: function, kind: KindFunction,
			files: map[string]string{"internal/b/extra.go": tagged + "package b\n\n" + unsafe +
				"//go:linkname srcName example.com/other.srcName\nfunc srcName() int\n"},
		},
		"the new name behind a tag": {
			declares: variable, kind: KindVariable,
			files:   map[string]string{"internal/a/extra.go": tagged + "package a\n\nvar sourceName = 1\n"},
			reasons: []string{"the new name appears in internal/a/extra.go"},
		},
		"the new name behind a tag, in a package of its own": {
			declares: variable, kind: KindVariable,
			files: map[string]string{"internal/a/extra.go": tagged + "package main\n\nvar sourceName = 1\n"},
		},
		"the new name, a local's in a file only another platform builds": {
			declares: method, kind: KindMethod,
			files: map[string]string{
				"internal/a/a_plan9.go": "package a\n\nfunc other(sourceName int) int { return sourceName }\n",
			},
		},
		"the new name of a method in an interface behind a tag": {
			declares: method, kind: KindMethod,
			files: map[string]string{"internal/a/extra.go": tagged +
				"package a\n\nfunc use(given any) { _, _ = given.(interface{ sourceName() }) }\n"},
			reasons: []string{"internal/a/extra.go"},
		},
		"a method in an interface only another platform's file writes": {
			declares: method, kind: KindMethod,
			files: map[string]string{"internal/a/a_plan9.go": "package a\n\n" +
				"func use(given any) { _, _ = given.(interface{ srcName() }) }\n"},
			reasons: []string{"internal/a/a_plan9.go", "names srcName"},
		},
		"the new name of a method in an interface only another platform's file writes": {
			declares: method, kind: KindMethod,
			files: map[string]string{"internal/a/a_plan9.go": "package a\n\n" +
				"type wanted interface{ sourceName() }\n\nfunc use(given any) { _, _ = given.(wanted) }\n"},
			reasons: []string{"internal/a/a_plan9.go", "names sourceName"},
		},
		"another package's unexported method of the same name, in an interface": {
			declares: method, kind: KindMethod,
			files: map[string]string{"internal/b/b_plan9.go": "package b\n\n" +
				"func use(given any) { _, _ = given.(interface{ srcName() }) }\n"},
		},
	} {
		loaded := newFixture(test, uncheckedFixture(row.declares, row.files)).load(test)
		result := Plan(loaded, propose(test, loaded,
			target{PackageSuffix: "internal/a", Name: "srcName", Kind: row.kind, NewName: "sourceName"}), Options{})
		if len(row.reasons) == 0 {
			if len(result.Accepted) != 1 {
				test.Errorf("%s: refused %+v, want it renamed", name, result.Rejections)
			}
			continue
		}
		if len(result.Rejections) != 1 {
			test.Errorf("%s: renamed %+v, want it refused", name, result.Accepted)
			continue
		}
		for _, reason := range row.reasons {
			if !strings.Contains(result.Rejections[0].Reason, reason) {
				test.Errorf("%s: refused as %q, want %q", name, result.Rejections[0].Reason, reason)
			}
		}
	}
}

// The linker spells a command's package main whatever its path, a method by its receiver, and a dot in a path's last
// element escaped.
func TestASymbolNamesADeclarationAsTheLinkerSpellsIt(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		symbol, path, name string
		want               bool
	}{
		{symbol: "example.com/a.Name", path: "example.com/a", name: "Name", want: true},
		{symbol: "example.com/a.(*Type).Name", path: "example.com/a", name: "Name", want: true},
		{symbol: "example.com/a.(*Type).Name", path: "example.com/a", name: "Type", want: true},
		{symbol: "example.com/a%2ev2.Name", path: "example.com/a.v2", name: "Name", want: true},
		{symbol: "example.com/a.v2.Name", path: "example.com/a.v2", name: "Name", want: true},
		{symbol: "example.com/a.Names", path: "example.com/a", name: "Name"},
		{symbol: "example.com/a/b.Name", path: "example.com/a", name: "Name"},
		{symbol: "", path: "example.com/a", name: "Name"},
	} {
		if named := symbolNames(row.symbol, row.path, row.name); named != row.want {
			test.Errorf("%q names %s of %s: %t, want %t", row.symbol, row.name, row.path, named, row.want)
		}
	}
	loaded := newFixture(test, map[string]string{
		"cmd/tool/main.go": "package main\n\nfunc main() { println(srcName) }\n\nvar srcName = 1\n",
		"internal/b/extra.go": "//go:build extra\n\npackage b\n\nimport _ \"unsafe\"\n\n" +
			"//go:linkname held main.srcName\nvar held int\n",
	}).load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "cmd/tool", Name: "srcName", Kind: KindVariable, NewName: "sourceName"}), Options{})
	requireRefused(test, result, "srcName", "outside the load")
}

// Assembly names a parameter or a result of the function it defines, beside its offset, which go vet holds to the Go
// declaration. It can name no other local.
func TestAssemblyNamesTheParametersItReads(test *testing.T) {
	test.Parallel()
	loaded := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\nfunc double(src int) int\n\nvar _ = double\n\n" +
			"func Other(source int) int {\n\tother := source\n\treturn other\n}\n",
		"internal/a/a_s390x.s": "TEXT \u00b7double(SB), 4, $0-16\n\tMOVD src+0(FP), R1\n\tMOVD other, R2\n",
		"internal/a/empty.s":   "",
	}).load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "src", Kind: KindVariable, NewName: "first"},
		target{PackageSuffix: "internal/a", Name: "other", Kind: KindVariable, NewName: "second"}), Options{})
	requireAccepted(test, result, 1)
	requireRefused(test, result, "src", "outside the load")
}

// What a file behind a tag makes of an exported name is its own. With the package's names among its own, by a dot
// import, a declaration there can already have the new one, and a type that embeds ours gives a method of the new name
// in place of one deeper in it, saying nothing.
func TestAFileOfAnotherPackageBehindATagKeepsTheNewName(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		file string
		// reason is what the refusal says, where it is not that the new name appears there.
		reason     string
		isMethod   bool
		isPlatform bool
		isAccepted bool
	}{
		"declared beside a dot import": {
			file: "import . \"fixture/internal/a\"\n\nfunc SourceName() int { return New() }\n",
		},
		"declared beside an import": {
			file:       "import \"fixture/internal/a\"\n\nfunc SourceName() int { return a.New() }\n",
			isAccepted: true,
		},
		"called of a type that has ours and a deeper one": {
			isMethod: true, file: "import \"fixture/internal/a\"\n\nfunc use(both a.Both) { both.SourceCall() }\n",
		},
		"given by a type deeper than ours, which the file never says": {
			file:     "import \"fixture/internal/a\"\n\ntype outer struct {\n\ta.Record\n\ta.Middle\n}\n",
			isMethod: true, reason: "a struct in internal/b/extra.go, which //go:build extra",
		},
		"the same, in a file another platform builds": {
			file:     "import \"fixture/internal/a\"\n\ntype outer struct {\n\ta.Record\n\ta.Middle\n}\n",
			isMethod: true, isPlatform: true,
			reason: "a struct in internal/b/extra_plan9.go, which this platform",
		},
		"embedding ours alone": {
			file:     "import \"fixture/internal/a\"\n\ntype outer struct {\n\ta.Record\n\tother a.Middle\n}\n",
			isMethod: true, isAccepted: true,
		},
	} {
		extra, tag := "internal/b/extra.go", "//go:build extra\n\n"
		if row.isPlatform {
			extra, tag = "internal/b/extra_plan9.go", ""
		}
		loaded := newFixture(test, map[string]string{
			"internal/a/a.go": "package a\n\nfunc SrcName() int { return 1 }\n\n" +
				"func New() int { return SrcName() }\n\n" +
				"type Record struct{}\n\nfunc (Record) SrcCall() {}\n\nvar _ = Record.SrcCall\n\n" +
				"type deep struct{}\n\nfunc (deep) SourceCall() {}\n\ntype Middle struct{ deep }\n\n" +
				"type Both struct {\n\tRecord\n\tMiddle\n}\n",
			"internal/b/b.go": "package b\n",
			extra:             tag + "package b\n\n" + row.file,
		}).load(test)
		wanted := target{PackageSuffix: "internal/a", Name: "SrcName", Kind: KindFunction, NewName: "SourceName"}
		if row.isMethod {
			wanted = target{PackageSuffix: "internal/a", Name: "SrcCall", Kind: KindMethod, NewName: "SourceCall"}
		}
		result := Plan(loaded, propose(test, loaded, wanted), Options{})
		if row.isAccepted {
			requireAccepted(test, result, 1)
			continue
		}
		want := cmp.Or(row.reason, "the new name appears in internal/b/extra.go")
		if len(result.Rejections) != 1 || !strings.Contains(result.Rejections[0].Reason, want) {
			test.Errorf("%s: %+v, want it refused as %q", name, result, want)
		}
	}
}

// uncheckedKind is a package with one of each thing the rows below rename: a function, an unexported field, a method
// with its type and an interface's method.
const uncheckedKind = "package a\n\nfunc SrcName() int { return 1 }\n\nvar _ = SrcName\n\n" +
	"type Client struct{ srcField int }\n\nvar _ = Client{}.srcField\n\n" +
	"func (*Client) SrcCall() {}\n\nvar _ = (*Client).SrcCall\n\n" +
	"type asked interface{ srcAsk() string }\n\nfunc Ask(given any) {\n\tif held, isHeld := given.(asked); isHeld {\n" +
	"\t\theld.srcAsk()\n\t}\n}\n"

// A file the load doesn't hold reaches the workspace's names by roads the load doesn't have either: through another
// unread package, from a folder `./...` leaves out, or as a type of another platform's that a workspace interface asks
// for. Each row's file is the only thing that keeps the name.
func TestAnUnreadFileKeepsWhatItReaches(test *testing.T) {
	test.Parallel()
	function := target{Name: "SrcName", Kind: KindFunction, NewName: "SourceName"}
	call := target{Name: "SrcCall", Kind: KindMethod, NewName: "SourceCall"}
	ask := target{Name: "srcAsk", Kind: KindMethod, NewName: "sourceAsk"}
	const tagged = "//go:build extra\n\n"
	const harness = tagged + "package harness\n\nimport \"fixture/internal/a\"\n\nfunc New() *a.Client { return nil }\n"
	const suite = tagged + "package suite\n\nimport \"fixture/e2e/harness\"\n\nfunc Run() { harness.New().SrcCall() }\n"
	const script = "package main\n\nimport \"fixture/internal/a\"\n\nfunc main() { a.SrcName() }\n"
	for name, row := range map[string]struct {
		files  map[string]string
		wanted target
		// file is the one the refusal names, or "" where the name is renamed.
		file string
	}{
		"nothing": {wanted: function},
		"a script that imports the package": {
			files:  map[string]string{"script.go": "//go:build ignore\n\n" + script},
			wanted: function,
			file:   "script.go",
		},
		"a suite over an unread harness": {
			files:  map[string]string{"e2e/harness/harness.go": harness, "e2e/suite/suite.go": suite},
			wanted: call, file: "e2e/suite/suite.go",
		},
		"a suite read before the harness it is over": {
			files:  map[string]string{"e2e/harness/harness.go": harness, "e2e/first/suite.go": suite},
			wanted: call, file: "e2e/first/suite.go",
		},
		"a file beside the unread harness": {
			files: map[string]string{
				"e2e/harness/harness.go": harness,
				"e2e/harness/use.go":     tagged + "package harness\n\nfunc use() { New().SrcCall() }\n",
			},
			wanted: call, file: "e2e/harness/use.go",
		},
		"a module the workspace doesn't use, over another package of its own": {
			files: map[string]string{
				"examples/go.mod":         "module example.com/examples\n\ngo 1.27\n",
				"examples/library/use.go": "package library\n\nimport \"fixture/internal/a\"\n\nfunc New() *a.Client { return nil }\n",
				"examples/show/main.go": "package main\n\nimport \"example.com/examples/library\"\n\n" +
					"func main() { library.New().SrcCall() }\n",
			},
			wanted: call, file: "examples/show/main.go",
		},
		"a suite that reaches nothing": {
			files: map[string]string{
				"e2e/suite/suite.go": tagged + "package suite\n\ntype other struct{}\n\nfunc (other) SrcCall() {}\n",
			},
			wanted: call,
		},
		"a script in a dot folder": {
			files: map[string]string{".github/scripts/release.go": script}, wanted: function,
			file: ".github/scripts/release.go",
		},
		"a script in a dot folder git ignores": {
			files:  map[string]string{".git/HEAD": "", ".gitignore": ".cache/\n", ".cache/copy/release.go": script},
			wanted: function,
		},
		"a script in a dot folder that is another checkout": {
			files:  map[string]string{".trees/other/.git": "gitdir: elsewhere\n", ".trees/other/release.go": script},
			wanted: function,
		},
		"a script in a dot folder with a repository of its own": {
			files:  map[string]string{".other/.git": "gitdir: elsewhere\n", ".other/release.go": script},
			wanted: function,
		},
		"another platform's type that an interface asks for": {
			files: map[string]string{
				"internal/a/a_plan9.go": "package a\n\ntype service struct{}\n\nfunc (service) srcAsk() string { return \"\" }\n",
			},
			wanted: ask, file: "internal/a/a_plan9.go",
		},
		"another platform's type that it would start to ask for": {
			files: map[string]string{
				"internal/a/a_plan9.go": "package a\n\ntype service struct{}\n\nfunc (service) sourceAsk() string { return \"\" }\n",
			},
			wanted: ask, file: "internal/a/a_plan9.go",
		},
		"another platform's method that no interface of ours has": {
			files: map[string]string{
				"internal/b/b_plan9.go": "package b\n\ntype service struct{}\n\nfunc (service) srcAsk() string { return \"\" }\n",
			},
			wanted: ask,
		},
		"another platform's method of the name, where ours is no interface's": {
			files: map[string]string{
				"internal/a/a_plan9.go": "package a\n\ntype service struct{}\n\nfunc (service) SrcCall() {}\n",
			},
			wanted: call,
		},
		"a struct with a method of its own and one it embeds": {
			files: map[string]string{
				"internal/b/b_plan9.go": "package b\n\nimport \"fixture/internal/a\"\n\ntype both struct{ *a.Client }\n",
				"internal/b/c_plan9.go": "package b\n\nfunc (both) Other() {}\n",
			},
			wanted: call, file: "internal/b/b_plan9.go",
		},
		"a struct that embeds two types of nobody's here": {
			files: map[string]string{
				"internal/b/b.go":       "package b\n\nimport _ \"sync\"\n",
				"internal/a/a_plan9.go": "package a\n\nimport \"sync\"\n\ntype both struct {\n\tsync.Mutex\n\tsync.WaitGroup\n}\n",
			},
			wanted: ask,
		},
		"a selection from its own variable, under an import's guessed name": {
			files: map[string]string{
				"internal/b/b.go":  "package b\n\nimport _ \"math/rand/v2\"\n",
				"internal/a/v2.go": "package a\n\nvar v2 asked\n",
				"internal/a/extra.go": tagged +
					"package a\n\nimport \"math/rand/v2\"\n\nfunc use() { v2.srcAsk(); rand.Int() }\n",
			},
			wanted: ask, file: "internal/a/extra.go",
		},
	} {
		files := map[string]string{"internal/a/a.go": uncheckedKind, "internal/b/b.go": "package b\n"}
		maps.Copy(files, row.files)
		loaded := newFixture(test, files).load(test)
		row.wanted.PackageSuffix = "internal/a"
		result := Plan(loaded, propose(test, loaded, row.wanted), Options{})
		if row.file == "" {
			if len(result.Accepted) != 1 {
				test.Errorf("%s: refused %+v, want it renamed", name, result.Rejections)
			}
			continue
		}
		if len(result.Rejections) != 1 || !strings.Contains(result.Rejections[0].Reason, row.file) {
			test.Errorf("%s: %+v, want it refused naming %s", name, result, row.file)
		}
	}
}

// An Example's name is held to the declaration it is for by go vet, which go test runs, whichever
// platform builds it.
func TestAnExampleKeepsTheName(test *testing.T) {
	test.Parallel()
	for _, filename := range []string{"example_test.go", "example_plan9_test.go"} {
		loaded := newFixture(test, map[string]string{
			"internal/a/a.go": "package a\n\nfunc SrcName() int { return 1 }\n\n" +
				"func SrcOther() int { return SrcName() }\n",
			"internal/a/" + filename: "package a_test\n\nimport \"fixture/internal/a\"\n\n" +
				"func ExampleSrcName() { a.SrcName() }\n\nfunc Example_srcOther() {}\n",
		}).load(test)
		result := Plan(loaded, propose(test, loaded,
			target{PackageSuffix: "internal/a", Name: "SrcName", Kind: KindFunction, NewName: "SourceName"},
			target{PackageSuffix: "internal/a", Name: "SrcOther", Kind: KindFunction, NewName: "SourceOther"}),
			Options{})
		requireAccepted(test, result, 1)
		requireRefused(test, result, "SrcName", "directive")
	}
}

// cgo translates a file into the build cache's folder, and a directive in it is still of the package it is written in.
func TestALinknameInACgoFileKeepsTheName(test *testing.T) {
	test.Parallel()
	cgo_testing.RequireTranslation(test)
	loaded := newFixture(test, map[string]string{
		"internal/a/a.go": "package a\n\nfunc srcName() int { return 1 }\n\nfunc Name() int { return srcName() }\n",
		"internal/a/c.go": "package a\n\n/*\nstatic int one(void) { return 1; }\n*/\nimport \"C\"\n\n" +
			"import _ \"unsafe\"\n\n//go:linkname srcName example.com/other.name\n\n" +
			"func One() int { return int(C.one()) }\n",
	}).load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "srcName", Kind: KindFunction, NewName: "sourceName"}), Options{})
	requireRefused(test, result, "srcName", "outside the load")
}

// A command is linked as main and tested as its import path, so a linkname by either is one to it.
func TestALinknameNamesACommandByEitherPath(test *testing.T) {
	test.Parallel()
	for _, path := range []string{"main", "fixture/cmd/tool"} {
		loaded := newFixture(test, map[string]string{
			"cmd/tool/main.go": "package main\n\nfunc main() { println(srcName) }\n\nvar srcName = 1\n",
			"cmd/tool/main_test.go": "package main_test\n\nimport (\n\t_ \"fixture/cmd/tool\"\n\t_ \"unsafe\"\n)\n\n" +
				"//go:linkname held " + path + ".srcName\nvar held int\n",
		}).load(test)
		result := Plan(loaded, propose(test, loaded,
			target{PackageSuffix: "cmd/tool", Name: "srcName", Kind: KindVariable, NewName: "sourceName"}), Options{})
		requireRefused(test, result, "srcName", "outside the load")
	}
}

// A platform's file the rename would edit is asked about links as the host's are.
func TestAPlatformsFileUnderTwoNamesKeepsTheName(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, map[string]string{
		"internal/a/a.go":       "package a\n\nvar srcName = 1\n\nfunc Name() int { return srcName }\n",
		"internal/a/a_plan9.go": "package a\n\nfunc Wait() int { return srcName }\n",
		"internal/b/b.go":       "// Code generated by x. DO NOT EDIT.\n\npackage a\n\nvar srcName = 1\n\nvar _ = srcName\n",
	})
	if linkError := os.Symlink(
		"../a/a_plan9.go",
		filepath.Join(fixture.root, "internal/b/a_plan9.go"),
	); linkError != nil {
		test.Fatal(linkError)
	}
	loaded := fixture.load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "srcName", Kind: KindVariable, NewName: "sourceName"}), Options{})
	requireRefused(test, result, "srcName", "file")
}

// The assembler takes a quoted string whole, so what opens a comment in one opens none, and it looks for a header from
// the folder of the file it assembles, whichever header asks. What follows a comment that never closes isn't known.
func TestAssemblyIsReadAsTheAssemblerReadsIt(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		text       string
		isUnclosed bool
		isUnnamed  bool
	}{
		"a comment opened in a string": {
			text: "DATA a<>+0(SB)/8, $\"*/*\\\"\"\nDATA b<>+0(SB)/8, $const_srcName\n",
		},
		"one opened in a raw string":          {text: "#define A `/*`\nMOVQ $const_srcName, AX\n"},
		"one opened by a quoted character":    {text: "MOVB $'\"', AX // \"\nMOVQ $const_srcName, AX\n"},
		"a quote that nothing closes":         {text: "# don't\nMOVQ $const_srcName, AX\n"},
		"a division":                          {text: "MOVQ $(8/const_srcName), AX\n"},
		"a name between underscores":          {text: "MOVQ held_srcName_len+8(FP), AX\n"},
		"a header's own header":               {text: "#include \"../shared/table.h\"\n"},
		"a header beside the header":          {text: "#include \"../shared/beside.h\"\n"},
		"a comment after a quote in a string": {text: "DATA a<>+0(SB)/8, $\"\\\"/*\"\nMOVQ $const_srcName, AX\n"},
		"a comment between two lone quotes":   {text: "# don't\n/* srcName */\n# isn't\n", isUnnamed: true},
		"a comment after a raw backslash":     {text: "#define A `\\` /* srcName */ `b`\n", isUnnamed: true},
		"a name in a comment":                 {text: "/* srcName */ MOVQ AX, BX\n", isUnnamed: true},
		"a comment that never closes":         {text: "MOVQ AX, BX /* the rest\n", isUnclosed: true},
	} {
		root := newFixture(test, map[string]string{
			"internal/a/a.s": row.text, "internal/a/sizes.h": "#define SIZE const_srcName\n",
			"internal/shared/table.h": "#include \"sizes.h\"\n", "internal/shared/beside.h": "#include \"more.h\"\n",
			"internal/shared/more.h": "#define SIZE const_srcName\n",
		}).root
		file, readError := readAssembly(filepath.Join(root, "internal/a/a.s"), "internal/a/a.s")
		if readError != nil {
			test.Fatal(readError)
		}
		if isNamed := !row.isUnnamed &&
			!row.isUnclosed; file.names["srcName"] != isNamed || file.isUnclosed != row.isUnclosed {
			test.Errorf("%s: srcName named %t, unclosed %t", name, file.names["srcName"], file.isUnclosed)
		}
	}
	// What was read before the comment, and a header after it that reads whole, settle nothing.
	loaded := newFixture(test, uncheckedFixture("var srcName = 1\n\nvar _ = srcName\n", map[string]string{
		"internal/a/a_s390x.s": "#include \"whole.h\"\nMOVD other, R1\n/* never closed\n",
		"internal/a/whole.h":   "#define SIZE 8\n",
	})).load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "srcName", Kind: KindVariable, NewName: "sourceName"}), Options{})
	requireRefused(test, result, "srcName", "outside the load")
}

// A //go:generate line hands its generator names as text, a type's most often, and the next `go generate` fails, or
// generates nothing, where one is gone. The line keeps what it names in its own package, and an exported name of any.
func TestAGenerateLineKeepsTheNamesItSpells(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		line       string
		where      string
		wanted     target
		isAccepted bool
	}{
		"its own package's type": {
			line: "stringer -type=other,srcKind", where: "internal/a/generate.go",
			wanted: target{Name: "srcKind", Kind: KindType, NewName: "sourceKind"},
		},
		"another package's exported type": {
			line: "mockgen fixture/internal/a SrcStore", where: "internal/b/generate.go",
			wanted: target{Name: "SrcStore", Kind: KindType, NewName: "SourceStore"},
		},
		"another package's own word": {
			line: "stringer -type=srcKind", where: "internal/b/generate.go", isAccepted: true,
			wanted: target{Name: "srcKind", Kind: KindType, NewName: "sourceKind"},
		},
		"part of a longer word": {
			line: "stringer -type=other -output=srcKind_string.go", where: "internal/a/generate.go", isAccepted: true,
			wanted: target{Name: "srcKind", Kind: KindType, NewName: "sourceKind"},
		},
		"a field, which no generator is given": {
			line: "stringer -type=srcHeld", where: "internal/a/generate.go", isAccepted: true,
			wanted: target{Name: "srcHeld", Kind: KindField, NewName: "sourceHeld"},
		},
	} {
		packageName := filepath.Base(filepath.Dir(row.where))
		loaded := newFixture(test, map[string]string{
			"internal/a/a.go": "package a\n\ntype srcKind int\n\ntype other struct{ srcHeld srcKind }\n\n" +
				"var _ = other{}.srcHeld\n\ntype SrcStore interface{ Close() }\n",
			"internal/b/b.go": "package b\n",
			row.where:         "package " + packageName + "\n\n//go:generate " + row.line + "\n",
		}).load(test)
		row.wanted.PackageSuffix = "internal/a"
		result := Plan(loaded, propose(test, loaded, row.wanted), Options{})
		if row.isAccepted {
			if len(result.Accepted) != 1 {
				test.Errorf("%s: refused %+v, want it renamed", name, result.Rejections)
			}
			continue
		}
		want := "named by a //go:generate directive at " + row.where
		if len(result.Rejections) != 1 || !strings.Contains(result.Rejections[0].Reason, want) {
			test.Errorf("%s: %+v, want it refused as %q", name, result, want)
		}
	}
}

// A folder reached by a link is a package of its own to what imports it by that path, and its files are the same ones.
// One that is a link to nothing of ours refuses nothing.
func TestARenameInOneFolderUnderTwoNamesIsRefused(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, map[string]string{
		"internal/a/a.go":       "package a\n\nfunc SrcName() int { return 1 }\n\nvar _ = SrcName\n",
		"internal/a/below/b.go": "package below\n\nvar srcBelow = 1\n\nfunc Below() int { return srcBelow }\n",
		"internal/c/c.go":       "package c\n\nvar srcAlone = 1\n\nfunc Alone() int { return srcAlone }\n",
		"notes/n.txt":           "",
	})
	for link, to := range map[string]string{"linked": "internal/a", "internal/c/notes": "../../notes"} {
		if linkError := os.Symlink(to, filepath.Join(fixture.root, link)); linkError != nil {
			test.Fatal(linkError)
		}
	}
	loaded := fixture.load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/a", Name: "SrcName", Kind: KindFunction, NewName: "SourceName"},
		target{PackageSuffix: "internal/a/below", Name: "srcBelow", Kind: KindVariable, NewName: "sourceBelow"},
		target{PackageSuffix: "internal/c", Name: "srcAlone", Kind: KindVariable, NewName: "sourceAlone"}), Options{})
	requireAccepted(test, result, 1)
	requireRefused(test, result, "SrcName", "file")
	requireRefused(test, result, "srcBelow", "file")
	for _, rejection := range result.Rejections {
		if !strings.Contains(rejection.Reason, "internal/a and linked are one folder") {
			test.Errorf("%s refused as %q", rejection.OldName, rejection.Reason)
		}
	}
}

// A Go file reached by two names is two files to every load and one on disk, so a rename proved for one package would
// be made in the other unproved. It is refused under both names, a local's too.
func TestARenameInOneFileUnderTwoNamesIsRefused(test *testing.T) {
	test.Parallel()
	fixture := newFixture(test, map[string]string{
		"internal/a/x.go": "package a\n\nvar srcName = \"x\"\n\n" +
			"func Name() string {\n\theld := srcName\n\treturn held\n}\n",
		"internal/a/y.go": "package a\n\nvar sourceName = \"y\"\n\nfunc Other() string { return sourceName }\n",
		"internal/a/z.go": "package a\n\nvar srcAlone = 1\n\nfunc Alone() int { return srcAlone }\n",
		"internal/b/b.go": "package a\n",
	})
	if linkError := os.Symlink("../a/x.go", filepath.Join(fixture.root, "internal/b/x.go")); linkError != nil {
		test.Fatal(linkError)
	}
	loaded := fixture.load(test)
	result := Plan(loaded, propose(test, loaded,
		target{PackageSuffix: "internal/b", Name: "srcName", Kind: KindVariable, NewName: "sourceName"},
		target{PackageSuffix: "internal/a", Name: "held", Kind: KindVariable, NewName: "kept"},
		target{PackageSuffix: "internal/a", Name: "srcAlone", Kind: KindVariable, NewName: "sourceAlone"}), Options{})
	requireAccepted(test, result, 1)
	for _, name := range []string{"srcName", "held"} {
		requireRefused(test, result, name, "file")
	}
	for _, rejection := range result.Rejections {
		const both = "internal/a/x.go and internal/b/x.go are one file"
		if !strings.Contains(rejection.Reason, both) {
			test.Errorf("%s refused as %q, want %q", rejection.OldName, rejection.Reason, both)
		}
	}
}

// What a folder or a file the plan can't read holds could name anything a function's own names are not, so a rename of
// one is refused, naming it. A link to nothing, as an editor leaves for a lock, holds nothing.
func TestWhatThePlanCannotReadRefusesTheRename(test *testing.T) {
	test.Parallel()
	if os.Getuid() == 0 {
		test.Skip("root reads a folder whatever its mode, so run this as another user")
	}
	for name, row := range map[string]struct {
		locked string
		reason string
	}{
		"a folder":         {locked: "locked", reason: "locked could not be read"},
		"a Go file":        {locked: "locked/b.go", reason: "locked/b.go could not be read"},
		"an assembly file": {locked: "locked/b.s", reason: "locked/b.s could not be read"},
		"a file a build may stamp it from": {
			locked: "locked/Makefile", reason: "locked/Makefile could not be read, so whether a build stamps it",
		},
		"a link to nothing": {},
	} {
		fixture := newFixture(test, map[string]string{
			"internal/a/a.go": "package a\n\nvar srcName = \"x\"\n\nfunc Name() string { return srcName }\n",
			"locked/b.go":     "//go:build ignore\n\npackage locked\n", "locked/b.s": "", "locked/Makefile": "",
		})
		if linkError := os.Symlink("nowhere", filepath.Join(fixture.root, "internal/a/.#a.go")); linkError != nil {
			test.Fatal(linkError)
		}
		loaded := fixture.load(test)
		if row.locked != "" {
			locked := filepath.Join(fixture.root, row.locked)
			if modeError := os.Chmod(locked, 0); modeError != nil {
				test.Fatal(modeError)
			}
			test.Cleanup(func() {
				if modeError := os.Chmod(locked, 0o755); modeError != nil {
					test.Error(modeError)
				}
			})
		}
		result := Plan(loaded, propose(test, loaded,
			target{PackageSuffix: "internal/a", Name: "srcName", Kind: KindVariable, NewName: "sourceName"}), Options{})
		if row.reason == "" {
			requireAccepted(test, result, 1)
			continue
		}
		if len(result.Rejections) != 1 || !strings.Contains(result.Rejections[0].Reason, row.reason) {
			test.Errorf("%s: %+v, want it refused as %q", name, result, row.reason)
		}
	}
}
