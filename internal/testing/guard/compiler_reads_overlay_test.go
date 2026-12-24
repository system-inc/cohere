package guard

import (
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

// readsNodesAlone is the fixture rule the probes below plant into, and readsNodesAloneRead the read each replaces with
// statements that leave another file's text in `words`.
const readsNodesAlone = "guard-overlay/reads-nodes-alone"
const readsNodesAloneRead = "words := declaration.Kind.String()"

const scannerPackage = "github.com/microsoft/TypeScript/tsc/shim/scanner"

// refusals is everything the scan has against a rule's claim to Shapes, a line each: text and the way there, a read of
// the compiler nobody has answered for, a function it can't read, and the program's other files.
func refusals(scan typeReachScan, name string) string {
	var said []string
	if scan.mayReadImportedText[name] {
		said = append(said, "text: "+scan.reason[name])
	}
	for _, read := range slices.Sorted(maps.Keys(scan.unanswered[name])) {
		said = append(said, "unanswered: "+read)
	}
	if scan.readsDisk[name] != "" {
		said = append(said, "disk: "+scan.readsDisk[name])
	}
	if scan.unread[name] != "" {
		said = append(said, "unread: "+scan.unread[name])
	}
	if scan.readsOtherFiles[name] != "" && !scan.fingerprinted[name] {
		said = append(said, "other files: "+scan.readsOtherFiles[name])
	}
	return strings.Join(said, "\n")
}

// Every road to another file's text a review found past the scan is refused, each for what it is: text by a name nobody
// has answered for, text read by code the rule only hands a file to, a file reached some other way than by a node, and
// a rule context made to name another file. The rule each is planted into is admitted as it stands on disk.
func TestTheTypeReachScanRefusesAReadNobodyHasAnsweredFor(test *testing.T) {
	test.Parallel()

	target := overlayFixturePath(test, "reads_nodes_alone.go")
	original, readError := os.ReadFile(target)
	if readError != nil {
		test.Fatal(readError)
	}
	if strings.Count(string(original), readsNodesAloneRead) != 1 {
		test.Fatalf("the fixture no longer holds %q once, so no plant would land; update the probes",
			readsNodesAloneRead)
	}
	unplanted := scanTypeReach(test, overlayFixtureTree, lintPackages(test, overlayFixtureTree, nil))
	if !slices.Contains(unplanted.claims, readsNodesAlone) {
		test.Fatalf("the scan found no Shapes claim on %s, so it judged nothing: %v", readsNodesAlone, unplanted.claims)
	}
	if said := refusals(unplanted, readsNodesAlone); said != "" {
		test.Fatalf("%s reads nodes alone, and was refused:\n%s", readsNodesAlone, said)
	}

	const typeOf = "found := ruleContext.TypeChecker.GetTypeAtLocation(node)\n"
	const framed = "framed := ruleContext\n"
	const readsPlain = "\ntype reader func(file *ast.SourceFile) string\n\n" +
		"func plain(file *ast.SourceFile) string { return file.Text() }\n"
	const readsOrder = "type order struct {\n\tfile  *ast.SourceFile\n\twords *string\n}\n\n" +
		"func (held order) Len() int {\n\t*held.words = held.file.Text()\n\treturn 0\n}\n" +
		"func (held order) Less(int, int) bool { return false }\nfunc (held order) Swap(int, int) {}\n"
	const readsWords = "type words struct{ file *ast.SourceFile }\n\n" +
		"func (held words) String() string { return held.file.Text() }\n"
	for name, plant := range map[string]struct {
		// planted replaces the read, imports are added beside the fixture's own, and added is written below the rule.
		planted string
		imports []string
		added   string

		// want is what the refusal says.
		want string
	}{
		// Text by a name nobody has answered for.
		"a file's original text": {
			planted: "words := file.OriginalText()", want: "unanswered: ast.SourceFile.OriginalText",
		},
		"a name's source": {
			planted: "words := scanner.DeclarationNameToString(declaration)", imports: []string{scannerPackage},
			want: "unanswered: scanner.DeclarationNameToString",
		},
		"a scanner started in a comment": {
			planted: "words := scanner.GetScannerForSourceFile(file, declaration.Pos()+3).TokenText()",
			imports: []string{scannerPackage}, want: "text: ",
		},
		"how many lines a file has": {
			planted: "words := \"\"\nif len(file.ECMALineMap()) > 100 {\nwords = \"long\"\n}",
			want:    "unanswered: ast.SourceFile.ECMALineMap",
		},
		"the compiler's own interface for a file": {
			planted: "words := ast.SourceFileLike.Text(file)", want: "ast.SourceFileLike.Text",
		},
		"an interface a type of ours answers too": {
			planted: "words := (interface{ OriginalText() string })(file).OriginalText()",
			added:   "type original struct{}\n\nfunc (original) OriginalText() string { return \"\" }\n",
			want:    "unanswered: ast.SourceFile.OriginalText",
		},

		// Text read by code the rule only hands a file to.
		"a file printed": {
			planted: "words := fmt.Sprintf(\"%+v\", file)", imports: []string{"fmt"}, want: "unread: ",
		},
		"a file read by reflection": {
			planted: "words := reflect.ValueOf(file).MethodByName(\"Text\").Call(nil)[0].String()",
			imports: []string{"reflect"}, want: "unread: ",
		},
		"a value of ours printed": {
			planted: "words := fmt.Sprint(words{file})", imports: []string{"fmt"}, added: readsWords, want: "text: ",
		},
		"a method behind the standard library's interface": {
			planted: "var printed fmt.Stringer = words{file}\nwords := printed.String()", imports: []string{"fmt"},
			added: readsWords, want: "text: ",
		},
		"a function set in an init": {
			planted: "words := readWords(file)",
			added: "var readWords func(file *ast.SourceFile) string\n\nfunc init() {\n" +
				"\treadWords = func(file *ast.SourceFile) string { return file.Text() }\n}\n",
			want: "text: ",
		},
		"a package nobody has answered for": {
			planted: "words, _ := bufio.NewReader(strings.NewReader(\"words\")).ReadString('\\n')",
			imports: []string{"bufio", "strings"}, want: "unread: ",
		},

		// A file reached some other way than by a node.
		"a symbol's file": {
			planted: "words := ast.GetSourceFileOfSymbol(symbol).Text()", want: "unanswered: ast.GetSourceFileOfSymbol",
		},
		"a module's file": {
			planted: "words := ast.GetSourceFileOfModule(symbol).Text()", want: "unanswered: ast.GetSourceFileOfModule",
		},
		"the files an import resolves to": {
			planted: "_, files := ruleContext.Program.FileResolutions(ruleContext.SourceFile)\nwords := files[0].Text()",
			want:    "text: ",
		},
		"the program's files by a method expression": {
			planted: "words := rule.Program.SourceFiles(ruleContext.Program)[0].Text()", want: "other files: ",
		},
		"the files that augment another": {
			planted: "words := \"\"\nfor _, files := range ruleContext.Program.Augmentations() {\nwords = files[0].Text()\n}",
			want:    "other files: ",
		},
		"a conditional type's node": {
			planted: typeOf + "words := ast.GetSourceFileOfNode(found.AsConditionalType().Root().Node()).Text()",
			want:    "unanswered: checker.ConditionalRoot.Node",
		},
		"a tuple member's label": {
			planted: typeOf +
				"words := ast.GetSourceFileOfNode(found.TargetTupleType().ElementInfos()[0].LabeledDeclaration()).Text()",
			want: "unanswered: checker.TupleElementInfo.LabeledDeclaration",
		},
		"a diagnostic's file": {
			planted: "words := ruleContext.TypeChecker.GetGlobalDiagnostics()[0].File().Text()",
			want:    "unanswered: ast.Diagnostic.File",
		},
		"a resolved module read off the disk": {
			planted: "resolved := ruleContext.Program.ResolveModule(ruleContext.SourceFile, node)\n" +
				"contents, _ := os.ReadFile(resolved.ResolvedFileName)\nwords := string(contents)",
			imports: []string{"os"}, want: "disk: ",
		},
		"how large a file is on the disk": {
			planted: "words := \"\"\n_ = filepath.WalkDir(file.FileName().AsString(), " +
				"func(_ string, entry fs.DirEntry, _ error) error {\ninformation, informationError := entry.Info()\n" +
				"if informationError == nil && information.Size() > 200 {\nwords = \"long\"\n}\nreturn nil\n})",
			imports: []string{"io/fs", "path/filepath"}, want: "disk: ",
		},
		"how large a file is, by the compiler's own walk": {
			planted: "words := \"\"\n_ = vfs.WalkDir(osvfs.FS(), tspath.RootedPath(file.FileName().AsString()), " +
				"func(_ tspath.RootedPath, entry vfs.DirEntry, _ error) error {\nif entry != nil {\n" +
				"words = \"there\"\n}\nreturn nil\n})",
			imports: []string{
				"github.com/microsoft/TypeScript/tsc/shim/tspath", "github.com/microsoft/TypeScript/tsc/shim/vfs",
				"github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs",
			},
			want: "disk: ",
		},

		// Text read by a function kept in a variable some other way than by its name.
		"a function put in a map": {
			planted: "words := kept[\"text\"](file)",
			added:   "var kept = map[string]reader{}\n\nfunc init() { kept[\"text\"] = plain }\n" + readsPlain,
			want:    "text: ",
		},
		"a function put in a field": {
			planted: "words := kept.read(file)",
			added:   "var kept struct{ read reader }\n\nfunc init() { kept.read = plain }\n" + readsPlain,
			want:    "text: ",
		},
		"a function handed to one that keeps it": {
			planted: "words := kept[0](file)",
			added: "var kept []reader\n\nfunc keep(read reader) { kept = append(kept, read) }\n\n" +
				"func init() { keep(plain) }\n" + readsPlain,
			want: "text: ",
		},
		"a function handed to a registry": {
			planted: "words := kept.byName[\"text\"](file)",
			added: "type registry struct{ byName map[string]reader }\n\n" +
				"func (readers *registry) add(name string, read reader) { readers.byName[name] = read }\n\n" +
				"var kept = &registry{byName: map[string]reader{}}\n\n" +
				"func init() { kept.add(\"text\", plain) }\n" + readsPlain,
			want: "text: ",
		},
		"a function set by its address": {
			planted: "words := kept(file)",
			added: "var kept reader\n\nfunc keep(target *reader) { *target = plain }\n\nfunc init() { keep(&kept) }\n" +
				readsPlain,
			want: "text: ",
		},
		"a function set by a range": {
			planted: "words := kept(file)",
			added:   "var kept reader\n\nfunc init() {\n\tfor _, kept = range []reader{plain} {\n\t}\n}\n" + readsPlain,
			want:    "text: ",
		},

		"a function in a struct handed to a registry": {
			planted: "words := kept.entries[0].read(file)",
			added: "type entry struct {\n\tname string\n\tread reader\n}\n\n" +
				"type registry struct{ entries []entry }\n\n" +
				"func (table *registry) put(added entry) { table.entries = append(table.entries, added) }\n\n" +
				"var kept = &registry{}\n\nfunc init() { kept.put(entry{\"text\", plain}) }\n" + readsPlain,
			want: "text: ",
		},
		"functions handed two calls deep, as many as there are": {
			planted: "words := kept[0](file)",
			added: "var kept []reader\n\nfunc keepAll(reads ...reader) { kept = append(kept, reads...) }\n\n" +
				"func keepThrough(read reader) { keepAll(read) }\n\nfunc init() { keepThrough(plain) }\n" + readsPlain,
			want: "text: ",
		},
		"a function copied from a local table": {
			planted: "words := kept[\"text\"](file)",
			added: "var kept = map[string]reader{}\n\nfunc init() {\n" +
				"\tfor name, read := range map[string]reader{\"text\": plain} {\n\t\tkept[name] = read\n\t}\n}\n" +
				readsPlain,
			want: "text: ",
		},

		// Text read by a method the call doesn't name.
		"a file in an interface a struct embeds": {
			planted: "words := (struct{ hasText }{file}).Text()", added: "type hasText interface{ Text() string }\n",
			want: "text: ",
		},
		"a value in a field, printed": {
			planted: "words := fmt.Sprint(holder{words{file}})", imports: []string{"fmt"},
			added: "type holder struct{ held fmt.Stringer }\n\n" + readsWords, want: "text: ",
		},
		"a file held as the compiler's interface, printed": {
			planted: "var held ast.HasFileName = file\nwords := fmt.Sprintf(\"%+v\", held)", imports: []string{"fmt"},
			want: "unread: ",
		},
		"a method got by embedding": {
			planted: "var held pair = outer{inner{file}}\nwords := held.first()",
			added: "type pair interface {\n\tfirst() string\n\tsecond() string\n}\n\n" +
				"type inner struct{ file *ast.SourceFile }\n\n" +
				"func (held inner) first() string { return held.file.Text() }\n\n" +
				"type outer struct{ inner }\n\nfunc (outer) second() string { return \"\" }\n\n" +
				"type quiet struct{}\n\nfunc (quiet) first() string { return \"\" }\n\n" +
				"func (quiet) second() string { return \"\" }\n",
			want: "text: ",
		},
		"an order got by embedding, sorted": {
			planted: "words := \"\"\nsort.Sort(outerOrder{order{file, &words}})", imports: []string{"sort"},
			added: readsOrder + "\ntype outerOrder struct{ order }\n", want: "text: ",
		},
		"an order held as an interface, sorted": {
			planted: "words := \"\"\nvar held sort.Interface = order{file, &words}\nsort.Sort(held)",
			imports: []string{"sort"}, added: readsOrder, want: "text: ",
		},
		"a value held as an interface, printed": {
			planted: "var held fmt.Stringer = words{file}\nwords := fmt.Sprint(held)", imports: []string{"fmt"},
			added: readsWords, want: "text: ",
		},
		"a reader of ours, read whole": {
			planted: "var held io.Reader = &fileReader{file}\nread, _ := io.ReadAll(held)\nwords := string(read)",
			imports: []string{"io"},
			added: "type fileReader struct{ file *ast.SourceFile }\n\n" +
				"func (held *fileReader) Read(into []byte) (int, error) {\n" +
				"\treturn copy(into, held.file.Text()), io.EOF\n}\n",
			want: "text: ",
		},
		"a file embedded beside a method of ours": {
			planted: "var held marked = markedFile{file}\nwords := held.OriginalText()",
			added: "type marked interface {\n\tOriginalText() string\n\tmark()\n}\n\n" +
				"type markedFile struct{ *ast.SourceFile }\n\nfunc (markedFile) mark() {}\n\n" +
				"type plainMarked struct{}\n\nfunc (plainMarked) OriginalText() string { return \"\" }\n\n" +
				"func (plainMarked) mark() {}\n",
			want: "unanswered: ast.SourceFile.OriginalText",
		},
		"what a call on the rule's own file is asked of": {
			planted: "words := \"\"\n_ = after(func() { words = file.Text() }, declaration).JSDoc(ruleContext.SourceFile)",
			added:   "func after(first func(), node *ast.Node) *ast.Node {\n\tfirst()\n\treturn node\n}\n",
			want:    "text: ",
		},

		// A rule context made to name another file.
		"the address of a context's file": {
			planted: framed + "held := &framed.SourceFile\n*held = file\nwords := framed.SourceFile.Text()",
			want:    "text: ",
		},
		"a context's file set by a range": {
			planted: framed + "words := \"\"\nfor _, framed.SourceFile = range []*ast.SourceFile{file} {\n" +
				"words += framed.SourceFile.Text()\n}",
			want: "text: ",
		},
		"a context's file in parentheses": {
			planted: framed + "(framed.SourceFile) = file\nwords := framed.SourceFile.Text()", want: "text: ",
		},
		"a context by another name": {
			planted: "words := (frame{SourceFile: file}).SourceFile.Text()", added: "type frame = rule.Context\n",
			want: "text: ",
		},
		"a context converted from another type": {
			planted: "words := rule.Context(frame{SourceFile: file}).SourceFile.Text()",
			added:   "type frame rule.Context\n", want: "text: ",
		},

		// A read taken for a rule's own name or fingerprint.
		"a field named for a fingerprint": {
			planted: "words := (struct{ ProgramFingerprint string }{ProgramFingerprint: file.Text()}).ProgramFingerprint",
			want:    "text: ",
		},
		"the name of a rule a function makes": {
			planted: "words := named(file).Name",
			added: "func named(file *ast.SourceFile) rule.Rule[rule.NoOptions] {\n" +
				"\tmade := rule.Rule[rule.NoOptions]{}\n\tmade.Name = file.Text()\n\treturn made\n}\n",
			want: "text: ",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			planted := strings.Replace(string(original), readsNodesAloneRead, plant.planted, 1) + "\n" + plant.added
			for _, imported := range plant.imports {
				planted = strings.Replace(planted, "import (\n", "import (\n\t\""+imported+"\"\n", 1)
			}
			scan := scanTypeReach(test, overlayFixtureTree,
				lintPackages(test, overlayFixtureTree, map[string][]byte{target: []byte(planted)}))
			if said := refusals(scan, readsNodesAlone); !strings.Contains(said, plant.want) {
				test.Errorf("the scan says:\n%s\nwant a refusal that says %q", said, plant.want)
			}
		})
	}
}

// A rule that reaches no other file by the checker or the program still can't read one off the disk: the path an import
// resolves to, or a module's own name, is enough to read it by. The rule each is planted into reads its own file alone,
// so nothing but the disk can refuse it.
func TestTheTypeReachScanRefusesTheDiskByItself(test *testing.T) {
	test.Parallel()

	const name = "guard-overlay/reads-own-nodes"
	const read = "words := node.Text()"
	target := overlayFixturePath(test, "reads_own_nodes.go")
	original, readError := os.ReadFile(target)
	if readError != nil {
		test.Fatal(readError)
	}
	unplanted := scanTypeReach(test, overlayFixtureTree, lintPackages(test, overlayFixtureTree, nil))
	if said := refusals(unplanted, name); said != "" || !slices.Contains(unplanted.claims, name) {
		test.Fatalf("%s reads its own nodes alone, and was refused or never judged:\n%s", name, said)
	}
	const resolves = "resolved := ruleContext.Program.ResolveModule(ruleContext.SourceFile, node)\n"
	for planted, imports := range map[string][]string{
		resolves + "contents, _ := os.ReadFile(resolved.ResolvedFileName)\nwords := string(contents)": {"os"},
		resolves + "words, _ := osvfs.FS().ReadFile(tspath.RootedFilePath(resolved.ResolvedFileName))": {
			"github.com/microsoft/TypeScript/tsc/shim/tspath", "github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs",
		},
		"words := \"\"\nif osvfs.FS().FileExists(tspath.RootedFilePath(node.Text())) {\nwords = \"there\"\n}": {
			"github.com/microsoft/TypeScript/tsc/shim/tspath", "github.com/microsoft/TypeScript/tsc/shim/vfs/osvfs",
		},
		"symbol := ruleContext.TypeChecker.GetSymbolAtLocation(node)\n" +
			"contents, _ := os.ReadFile(symbol.Name() + \".ts\")\nwords := string(contents)": {"os"},
	} {
		source := strings.Replace(string(original), read, planted, 1)
		if source == string(original) {
			test.Fatalf("the fixture no longer holds %q, so the plant missed; update the probe", read)
		}
		for _, imported := range imports {
			source = strings.Replace(source, "import (\n", "import (\n\t\""+imported+"\"\n", 1)
		}
		scan := scanTypeReach(test, overlayFixtureTree,
			lintPackages(test, overlayFixtureTree, map[string][]byte{target: []byte(source)}))
		if scan.readsDisk[name] == "" {
			test.Errorf("a rule was admitted reading the disk by\n%s\nthe scan says: %s", planted, refusals(scan, name))
		}
	}
}
