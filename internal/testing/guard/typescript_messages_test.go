package guard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
	"github.com/system-inc/cohere/modules/go_listing"
)

const (
	policyPackage            = "github.com/system-inc/cohere/policy"
	ruleNamespaceImportPath  = "github.com/system-inc/cohere/internal/typescript_language/rules/"
	typeScriptMessagesFolder = "policy/messages/typescript"
)

// messageReads is what one Go file does with policy's message catalog.
type messageReads struct {
	// wholeCatalog is the file asking for every message at once: the embedded files (policy.MessageFiles), the
	// catalog itself (policy.Messages), its lists (a call to MessagesFor or OptionsFor), or a catalog loaded from
	// files the file did not build in memory (policy.LoadMessages over anything but an fstest.MapFS literal or nil,
	// such as the messages folder on disk). Such a reader judges the catalog as a whole, so a catalog missing the
	// TypeScript messages is a wrong answer and not an error.
	wholeCatalog bool
	// takesHandle is the file taking a handle on one message (policy.MessageOf).
	takesHandle bool
	// namesTypeScriptFolder is a string in the file that names the folder holding the TypeScript-only files, which
	// is how a program that reads the messages from disk says it reads them.
	namesTypeScriptFolder bool
}

// readsOfMessages reads source's syntax for what it does with policy's messages. A file that does not import policy
// reads nothing of them; a call to MessagesFor or OptionsFor counts on any receiver, since the catalog is reached
// through a variable as often as through policy.Messages. A dot import of policy is refused, since its names would
// stand bare and no reading of the syntax could tell a use of them from a local name.
func readsOfMessages(name string, source []byte) (messageReads, error) {
	file, parseError := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
	if parseError != nil {
		return messageReads{}, parseError
	}
	alias := ""
	for _, imported := range file.Imports {
		importPath, unquoteError := strconv.Unquote(imported.Path.Value)
		if unquoteError != nil || importPath != policyPackage {
			continue
		}
		alias = "policy"
		if imported.Name != nil {
			alias = imported.Name.Name
		}
		if alias == "." {
			return messageReads{}, fmt.Errorf("%s imports %s with a dot, so which of its names the file uses can't "+
				"be read: import it by name", name, policyPackage)
		}
	}
	reads := messageReads{}
	if alias == "" {
		return reads, nil
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.CallExpr:
			selector, isSelector := typed.Fun.(*ast.SelectorExpr)
			if isSelector && selector.Sel.Name == "LoadMessages" {
				if identifier, isIdentifier := selector.X.(*ast.Ident); isIdentifier && identifier.Name == alias &&
					(len(typed.Args) != 1 || !builtInMemory(typed.Args[0])) {
					reads.wholeCatalog = true
				}
			}
		case *ast.SelectorExpr:
			if identifier, isIdentifier := typed.X.(*ast.Ident); isIdentifier && identifier.Name == alias {
				switch typed.Sel.Name {
				case "MessageFiles", "Messages":
					reads.wholeCatalog = true
				case "MessageOf":
					reads.takesHandle = true
				}
			}
			if typed.Sel.Name == "MessagesFor" || typed.Sel.Name == "OptionsFor" {
				reads.wholeCatalog = true
			}
		case *ast.BasicLit:
			if typed.Kind == token.STRING && strings.Contains(typed.Value, typeScriptMessagesFolder) {
				reads.namesTypeScriptFolder = true
			}
		}
		return true
	})
	return reads, nil
}

// builtInMemory is whether argument, given to policy.LoadMessages, is files the call's own file wrote: an fstest.MapFS
// literal, or nil. Anything else, a folder opened with os.DirFS or a variable, may hold the messages folder, and is
// counted as reading it.
func builtInMemory(argument ast.Expr) bool {
	if identifier, isIdentifier := argument.(*ast.Ident); isIdentifier {
		return identifier.Name == "nil"
	}
	literal, isLiteral := argument.(*ast.CompositeLit)
	if !isLiteral {
		return false
	}
	typeName, isSelector := literal.Type.(*ast.SelectorExpr)
	return isSelector && typeName.Sel.Name == "MapFS"
}

// readsOfMessagesInFile is readsOfMessages for the file at path.
func readsOfMessagesInFile(path string) (messageReads, error) {
	source, readFileError := os.ReadFile(path)
	if readFileError != nil {
		return messageReads{}, readFileError
	}
	return readsOfMessages(path, source)
}

func TestReadsOfMessagesTellsTheWholeCatalogFromOneHandle(test *testing.T) {
	test.Parallel()
	const header = "package thing\n\nimport \"github.com/system-inc/cohere/policy\"\n\n"
	for _, row := range []struct {
		name   string
		source string
		want   messageReads
	}{
		{"a handle", header + "var h = policy.MessageOf(\"a/b\", \"c\")\n", messageReads{takesHandle: true}},
		{"the embedded files", header + "var f = policy.MessageFiles()\n", messageReads{wholeCatalog: true}},
		{"the catalog", header + "var c = policy.Messages\n", messageReads{wholeCatalog: true}},
		{"a list through a variable", header + "func f(c *policy.MessageCatalog) { c.MessagesFor(\"Go\") }\n",
			messageReads{wholeCatalog: true}},
		{"a list of options", header + "func f(c *policy.MessageCatalog) { c.OptionsFor(\"Go\") }\n",
			messageReads{wholeCatalog: true}},
		{"a name for the folder", header + "var d = \"policy/messages/typescript\"\n",
			messageReads{namesTypeScriptFolder: true}},
		{"an empty catalog a test built itself", header + "var c, e = policy.LoadMessages(nil)\n", messageReads{}},
		{"an edited copy a test built itself", header + "var c, e = policy.LoadMessages(fstest.MapFS{})\n",
			messageReads{}},
		{"the messages folder on disk", header + "var c, e = policy.LoadMessages(os.DirFS(\"policy/messages\"))\n",
			messageReads{wholeCatalog: true}},
		{"files from a variable", header + "func f(files fs.FS) { policy.LoadMessages(files) }\n",
			messageReads{wholeCatalog: true}},
		{"no import of policy", "package thing\n\nvar f = other.MessageFiles()\n", messageReads{}},
	} {
		got, readError := readsOfMessages("thing.go", []byte(row.source))
		if readError != nil {
			test.Fatalf("%s: %v", row.name, readError)
		}
		if got != row.want {
			test.Errorf("%s reads %+v, want %+v", row.name, got, row.want)
		}
	}
	dotted := "package thing\n\nimport . \"github.com/system-inc/cohere/policy\"\n\nvar c = Messages\n"
	if _, dotError := readsOfMessages("thing.go", []byte(dotted)); dotError == nil {
		test.Error("a dot import of policy was read, so its bare uses of the catalog went uncounted")
	}
}

// Every program or test that reads the whole message catalog links policy/messages/typescript, or says it reads that
// folder from disk (#m6wfcwn). The TypeScript-only message files are an embed of their own, which only the TypeScript
// rule packages link, so a reader of the whole catalog that did not would count, list or render a catalog missing
// those messages and report it whole: a generator would write files without them, and a test that every message is
// rendered would pass on the messages it saw.
//
// A reader is told by its syntax (readsOfMessages): a use of policy.MessageFiles or policy.Messages, a call to
// MessagesFor or OptionsFor, or policy.LoadMessages over files the reader did not build in memory. A reader in a
// package's own files needs the package's build to link the TypeScript messages; a reader in its test files, its test
// binary. Package policy is the one the check cannot reach, since the package that registers into it imports it: its
// own tests read the files it embeds, which hold every Go and Swift message and the shared ones.
func TestEveryReaderOfTheWholeCatalogLinksTheTypeScriptMessages(test *testing.T) {
	test.Parallel()
	root := filepath.Join("..", "..", "..")
	listed := build_inputs.Listing(
		test,
		root,
		[]string{
			"ImportPath", "ForTest", "Name", "DepOnly", "Directory", "Deps", "GoFiles", "TestGoFiles", "XTestGoFiles",
			"Imports", "TestImports", "XTestImports",
		},
		"-buildvcs=false",
		"-test",
		"./...",
	)
	byImportPath := map[string]go_listing.Package{}
	for _, each := range listed {
		byImportPath[each.ImportPath] = each
	}
	checked := []string{}
	for _, each := range listed {
		if each.DepOnly || each.ForTest != "" || strings.Contains(each.ImportPath, " ") || each.IsTestMain() ||
			strings.HasSuffix(each.ImportPath, "_test") {
			continue
		}
		if each.ImportPath == policyPackage {
			continue
		}
		own := readsInFiles(test, each.Directory, each.GoFiles)
		inTests := readsInFiles(test, each.Directory, slices.Concat(each.TestGoFiles, each.XTestGoFiles))
		if own.wholeCatalog {
			checked = append(checked, each.ImportPath)
			if !slices.Contains(each.Deps, typeScriptMessagesPackage) && !own.namesTypeScriptFolder {
				test.Errorf("%s reads the whole message catalog and its build links no %s, so what it reads "+
					"lacks every TypeScript-only message: import it for its side effect, or read that folder too",
					each.ImportPath, typeScriptMessagesPackage)
			}
		}
		if inTests.wholeCatalog {
			checked = append(checked, each.ImportPath+" tests")
			binary := byImportPath[each.ImportPath+".test"]
			if !slices.Contains(binary.Deps, typeScriptMessagesPackage) && !inTests.namesTypeScriptFolder {
				test.Errorf("%s's tests read the whole message catalog and their binary links no %s, so what they "+
					"read lacks every TypeScript-only message: import it for their side effect, or read that folder too",
					each.ImportPath, typeScriptMessagesPackage)
			}
		}
	}
	// The controls: a registry test lists every TypeScript message and a rules/base test reads the embedded files, so
	// a listing that lost them, or a reader test that matched nothing, fails here rather than passing with nothing
	// compared.
	for _, expected := range []string{
		"github.com/system-inc/cohere/internal/typescript_language/registry tests",
		"github.com/system-inc/cohere/internal/typescript_language/rules/base tests",
	} {
		if !slices.Contains(checked, expected) {
			test.Fatalf("%s was not among the readers of the whole catalog %v, so this test compared nothing it "+
				"knows", expected, checked)
		}
	}
}

// readsInFiles joins what each of names, in directory, reads of the messages.
func readsInFiles(test *testing.T, directory string, names []string) messageReads {
	test.Helper()
	joined := messageReads{}
	for _, name := range names {
		path := filepath.Join(directory, name)
		reads, readError := readsOfMessagesInFile(path)
		if readError != nil {
			test.Fatalf("reading %s: %v", path, readError)
		}
		joined.wholeCatalog = joined.wholeCatalog || reads.wholeCatalog
		joined.takesHandle = joined.takesHandle || reads.takesHandle
		joined.namesTypeScriptFolder = joined.namesTypeScriptFolder || reads.namesTypeScriptFolder
	}
	return joined
}

// Every TypeScript rule package that takes a message handle imports policy/messages/typescript (#m6wfcwn): its
// package-level policy.MessageOf calls run when the package initializes, and Go has initialized only the packages
// it imports by then, so a package without the import would panic when a binary linking it starts, or run on a
// catalog another package happened to fill first. The panic names the missing message, so the failure is loud
// either way; this refuses the import's absence before any binary starts.
func TestEveryTypeScriptRulePackageThatTakesAMessageImportsTheTypeScriptMessages(test *testing.T) {
	test.Parallel()
	root := filepath.Join("..", "..", "..")
	taking := []string{}
	for _, each := range build_inputs.Listing(
		test,
		root,
		[]string{"ImportPath", "DepOnly", "Directory", "GoFiles", "Imports"},
		"-buildvcs=false",
		"./internal/typescript_language/rules/...",
	) {
		if each.DepOnly || !strings.HasPrefix(each.ImportPath, ruleNamespaceImportPath) {
			continue
		}
		if !readsInFiles(test, each.Directory, each.GoFiles).takesHandle {
			continue
		}
		taking = append(taking, each.ImportPath)
		if !slices.Contains(each.Imports, typeScriptMessagesPackage) {
			test.Errorf("%s takes a message handle and does not import %s: add the blank import, with the comment "+
				"that says why, as the other rule packages have", each.ImportPath, typeScriptMessagesPackage)
		}
	}
	// The control: the rule namespaces that take handles, so a listing that lost them fails here rather than passing
	// with nothing compared.
	for _, namespace := range []string{"adamic", "base", "nexus", "structure", "tailwind", "typescript"} {
		if !slices.Contains(taking, ruleNamespaceImportPath+namespace) {
			test.Fatalf("%s was not among the rule packages that take a handle %v, so this test compared nothing it "+
				"knows", namespace, taking)
		}
	}
}
