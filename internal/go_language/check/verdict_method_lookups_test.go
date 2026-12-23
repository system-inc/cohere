package check

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/build_reads"
	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_abbreviated_identifier"
	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_any"
	"github.com/system-inc/cohere/internal/go_language/rules/consistency_no_uppercase_initialism"
)

// The method fixture's paths: foreign declares what a rule's Method or Interface lookup could match, some of it on
// windows alone, and user declares the method whose name the lookup asks about. one and two are packages foreign may
// import, both named shared, each declaring Value, so a signature can name a type of another package of one name.
const (
	methodForeignPath = "example.com/methods/foreign"
	methodUserPath    = "example.com/methods/user"
	methodOnePath     = "example.com/methods/one"
	methodTwoPath     = "example.com/methods/two"
)

// methodWorld is one build of a method fixture: foreign as goos's build context matches its files, and user over it,
// with user's type information and syntax, which a step that records user's type reads walks.
type methodWorld struct {
	foreign         *types.Package
	user            *types.Package
	userInformation *types.Info
	userSyntax      []*ast.File
}

// checkedMethodWorld type-checks foreign from foreignFiles, by file name, for goos, over one and two, and user from
// userSource over it.
func checkedMethodWorld(test *testing.T, goos string, foreignFiles map[string]string, userSource string) methodWorld {
	test.Helper()

	directory := test.TempDir()
	writeFiles(test, directory, foreignFiles)
	context := build.Default
	context.GOOS, context.GOARCH, context.CgoEnabled = goos, "amd64", false
	fileSet := token.NewFileSet()
	shared := map[string]*types.Package{}
	for _, path := range []string{methodOnePath, methodTwoPath} {
		parsed, parseError := parser.ParseFile(fileSet, path+"/shared.go", "package shared\n\ntype Value int\n",
			parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		checked, checkError := (&types.Config{}).Check(path, fileSet, []*ast.File{parsed}, nil)
		if checkError != nil {
			test.Fatalf("type-checking %s: %v", path, checkError)
		}
		shared[path] = checked
	}
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		test.Fatal(readError)
	}
	var foreignSyntax []*ast.File
	for _, entry := range entries {
		matched, matchError := context.MatchFile(directory, entry.Name())
		if matchError != nil {
			test.Fatal(matchError)
		}
		if !matched {
			continue
		}
		parsed, parseError := parser.ParseFile(fileSet, filepath.Join(directory, entry.Name()), nil,
			parser.SkipObjectResolution)
		if parseError != nil {
			test.Fatal(parseError)
		}
		foreignSyntax = append(foreignSyntax, parsed)
	}
	foreignConfiguration := types.Config{Importer: importerFunction(func(path string) (*types.Package, error) {
		if imported, isShared := shared[path]; isShared {
			return imported, nil
		}
		return nil, fmt.Errorf("no package %s", path)
	})}
	foreign, checkError := foreignConfiguration.Check(methodForeignPath, fileSet, foreignSyntax, nil)
	if checkError != nil {
		test.Fatalf("type-checking foreign for %s: %v", goos, checkError)
	}
	userSyntax, parseError := parser.ParseFile(fileSet, "user.go", userSource, parser.SkipObjectResolution)
	if parseError != nil {
		test.Fatal(parseError)
	}
	configuration := types.Config{Importer: importerFunction(func(path string) (*types.Package, error) {
		if path == methodForeignPath {
			return foreign, nil
		}
		return nil, fmt.Errorf("no package %s", path)
	})}
	typeInformation := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{}, Implicits: map[ast.Node]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{}, Instances: map[*ast.Ident]types.Instance{}}
	user, checkError := configuration.Check(methodUserPath, fileSet, []*ast.File{userSyntax}, typeInformation)
	if checkError != nil {
		test.Fatalf("type-checking user for %s: %v", goos, checkError)
	}
	return methodWorld{
		foreign:         foreign,
		user:            user,
		userInformation: typeInformation,
		userSyntax:      []*ast.File{userSyntax},
	}
}

// methodUser is the user package every method fixture shares but where a step says otherwise: Mine, whose Close and
// Errorf a lookup asks about, and a call into foreign, so foreign is in its import closure.
const methodUser = "package user\n\nimport \"example.com/methods/foreign\"\n\n" +
	"type Mine struct{}\n\nfunc (Mine) Close() error { return nil }\n\n" +
	"func (Mine) Errorf(format string, values ...any) {}\n\nfunc Use() int { return foreign.Count() }\n"

// methodForeign is foreign's file every method fixture holds, with Count, which user calls.
const methodForeign = "package foreign\n\nfunc Count() int { return 1 }\n"

// closerBase is a type of every build with Close declared, and promotedOnly a windows-only type with Close by
// promotion alone, through its embedded closerBase: the closure judgment counts it among the type names with Close,
// reading whole method sets (methodSetTypeNames), and no rule indexes it, nor the one-bit judgment (ruleTypeNames).
const (
	closerBase   = "package foreign\n\ntype inner struct{}\n\nfunc (inner) Close() error { return nil }\n"
	promotedOnly = "package foreign\n\ntype Handle struct{ inner }\n"
)

// closingMine is the user package with Mine an interface whose Close has the shape of closerBase's: abbreviated and
// no-any let any foreign method fix an interface method's name, a concrete type's included, so a step about what a
// concrete candidate does to the bit asks of it. Asked of a concrete Mine, no rule lets a concrete type's method fix
// the name, and the one-bit judgment counts none (countedCandidates, #njze5c0).
const closingMine = "package user\n\nimport \"example.com/methods/foreign\"\n\n" +
	"type Mine interface{ Close() error }\n\nfunc Use() int { return foreign.Count() }\n"

// constrainedPool is foreign's generic Pool, whose Close has the subject's shape, with its type parameter constrained
// by constraint.
func constrainedPool(constraint string) string {
	return "package foreign\n\ntype Pool[Item " + constraint + "] struct{ items []Item }\n\n" +
		"func (Pool[Item]) Close() error { return nil }\n"
}

// putter is foreign's generic interface Putter, with parameters as its type parameter list, whose Put takes the first
// parameter bare and gives a string: abbreviated reads Item off a subject's Put when Item is its only parameter, and
// instantiates nothing when another parameter appears nowhere bare, judging by shape alone.
func putter(parameters string) string {
	return "package foreign\n\ntype Putter[" + parameters + "] interface{ Put(Item) string }\n"
}

// box is foreign's generic concrete Box, with parameters as its type parameter list and receiver as its methods'
// receiver type, Box over them by value or by pointer, whose Put takes Item bare and gives a string: abbreviated
// matches an interface method of ours to it by instance when Item is its only parameter, and by shape alone when
// another appears nowhere bare.
func box(parameters string, receiver string) string {
	return "package foreign\n\ntype Box[" + parameters + "] struct{}\n\n" +
		"func (" + receiver + ") Put(value Item) string { return \"\" }\n"
}

// putUser is the user package of the Putter fixtures: Mine's Put takes an int and gives an error, the shape of
// Putter's Put, but no instance of it.
const putUser = "package user\n\nimport \"example.com/methods/foreign\"\n\ntype Mine struct{}\n\n" +
	"func (Mine) Put(value int) error { return nil }\n\nfunc Use() int { return foreign.Count() }\n"

// interfacesOfClose is a foreign file of every build declaring count interfaces named prefix and a number from one,
// each with a Close of signature, so a candidate a step is about sits among many others of one side's map: a verdict
// that judged a single one of them, whichever the map's iteration gave last, would see it once in count + 1 runs.
func interfacesOfClose(prefix string, count int, signature string) string {
	declarations := "package foreign\n"
	for number := 1; number <= count; number++ {
		declarations += fmt.Sprintf("\ntype %s%02d interface{ Close%s }\n", prefix, number, signature)
	}
	return declarations
}

// methodLookupOf is the lookup of query a rule records about the method named method of user's Mine on the host:
// found when answer names something of the host's foreign, as a type name, or as type name and method.
type methodLookupOf func(host methodWorld) build_reads.Lookup

// askedBy is lookup as the rule that asks its query records it: an Interface lookup initialism's, a Method lookup
// abbreviated's, which instantiates generic candidates.
func askedBy(lookup build_reads.Lookup) build_reads.Lookup {
	switch lookup.Query {
	case build_reads.QueryInterface:
		lookup.Rule = consistency_no_uppercase_initialism.Name
	case build_reads.QueryMethod:
		lookup.Rule, lookup.Instantiates = consistency_no_abbreviated_identifier.Name, true
	}
	return lookup
}

// askedByNoAny is a Method lookup as no_any records it, which matches a generic candidate by shape and instantiates
// nothing.
func askedByNoAny(lookup methodLookupOf) methodLookupOf {
	return func(host methodWorld) build_reads.Lookup {
		asked := lookup(host)
		asked.Rule, asked.Instantiates = consistency_no_any.Name, false
		return asked
	}
}

// A Method or Interface lookup holds in another build when its rule's one bit cannot have flipped there, and is
// declined when it can. Each step's build is windows unless it names another, its host darwin. The closure judgment,
// which compares every type name with a method of the name, would decline every step whose build adds or changes one;
// the steps marked so hold under the one-bit judgment, and the two kept on the closure judgment, a generic candidate
// of the subject's shape beside the rule that instantiates it and a receiver embedding a foreign type, decline as it
// does. Each lookup is abbreviated's for Method and initialism's for Interface unless the step names no_any's, and a
// step's earlier lookup is another rule's of the same subject.
func TestAMethodLookupHoldsUnlessItsRulesBitCouldFlip(test *testing.T) {
	test.Parallel()

	closerAnswer := func(host methodWorld) types.Object { return host.foreign.Scope().Lookup("Closer") }
	unanswered := func(query string, method string) methodLookupOf {
		return func(host methodWorld) build_reads.Lookup {
			return askedBy(build_reads.Lookup{Query: query, Name: method,
				Subject: methodSetMember(host.user, "Mine", method)})
		}
	}
	interfaceAnswered := func(host methodWorld) build_reads.Lookup {
		return askedBy(build_reads.Lookup{Query: build_reads.QueryInterface, Name: "Close",
			Subject: methodOf(host.user, "Mine", "Close"), Found: true, Answer: closerAnswer(host)})
	}
	methodAnswered := func(typeName string, method string) methodLookupOf {
		return func(host methodWorld) build_reads.Lookup {
			return askedBy(build_reads.Lookup{Query: build_reads.QueryMethod, Name: method,
				Subject: methodSetMember(host.user, "Mine", method), Found: true,
				Answer: methodSetMember(host.foreign, typeName, method)})
		}
	}
	closer := "package foreign\n\ntype Closer interface{ Close() error }\n"
	// Closer gains Flush on windows, which Mine, closing alone, lacks: its Close still answers the Method lookup, but
	// Mine implements Closer on the host alone, which abbreviated's concrete subject needs of the answer's interface.
	closerGainsFlush := map[string]string{"foreign.go": methodForeign, "closer_darwin.go": closer,
		"closer_windows.go": "package foreign\n\ntype Closer interface {\n\tClose() error\n\tFlush()\n}\n"}
	pool := "package foreign\n\ntype Pool[Item any] struct{ items []Item }\n\n" +
		"func (Pool[Item]) Close() error { return nil }\n"
	// pool is a windows-only concrete type whose add, or Add, has the shape of Mine's own, which each step declares.
	poolAdds := func(method string) map[string]string {
		return map[string]string{"foreign.go": methodForeign + "\ntype Base struct{}\n",
			"pool_windows.go": "package foreign\n\ntype pool struct{}\n\nfunc (pool) " + method + "(value int) {}\n"}
	}
	adding := func(mine string) string {
		return "package user\n\nimport \"example.com/methods/foreign\"\n\n" + mine +
			"\n\nfunc Use() int { return foreign.Count() }\n"
	}
	// addOf is abbreviated's unanswered Method lookup of Mine's method named method, an interface's or a concrete
	// type's.
	addOf := func(method string) methodLookupOf {
		return func(host methodWorld) build_reads.Lookup {
			return askedBy(build_reads.Lookup{Query: build_reads.QueryMethod, Name: method,
				Subject: methodSetMember(host.user, "Mine", method)})
		}
	}
	for _, step := range []struct {
		name   string
		files  map[string]string
		user   string
		build  string
		before methodLookupOf
		lookup methodLookupOf
		// typeReads records user's type reads, as a run does, where every other step records none, so its lookup is
		// all it is judged by.
		typeReads bool
		want      string
	}{
		{
			name: "a windows-only interface of the subject's shape",
			files: map[string]string{"foreign.go": methodForeign,
				"foreign_windows.go": "package foreign\n\ntype Closer interface{ Close() error }\n"},
			lookup: unanswered(build_reads.QueryInterface, "Close"),
			want: "L lookup Interface Close: " + methodForeignPath + ".Closer.Close is new in the build, of the " +
				"subject's shape",
		},
		{
			// Every Forcing interface is in both builds alike and sorts before Shutter, so the build's candidates are
			// read past each unchanged one, and every one of them, not one the map gives.
			name: "a windows-only interface of the subject's shape after many unchanged ones of another",
			files: map[string]string{"foreign.go": methodForeign,
				"forcing.go":         interfacesOfClose("Forcing", 63, "(force bool) error"),
				"shutter_windows.go": "package foreign\n\ntype Shutter interface{ Close() error }\n"},
			lookup: unanswered(build_reads.QueryInterface, "Close"),
			want: "L lookup Interface Close: " + methodForeignPath + ".Shutter.Close is new in the build, of the " +
				"subject's shape",
		},
		{
			// ReadCloser has Close by embedding alone, and Closer, which declares it, is in both builds alike: its
			// Close gives a bool, of the subject's shape and no match for it, so the lookup missed on the host.
			name: "a windows-only interface with the method of the subject's shape by embedding alone",
			files: map[string]string{"foreign.go": methodForeign,
				"closer.go":              "package foreign\n\ntype Closer interface{ Close() bool }\n",
				"read_closer_windows.go": "package foreign\n\ntype ReadCloser interface {\n\tCloser\n\tRead()\n}\n"},
			lookup: unanswered(build_reads.QueryInterface, "Close"),
			want: "L lookup Interface Close: " + methodForeignPath + ".ReadCloser.Close is new in the build, of the " +
				"subject's shape",
		},
		{
			name: "a windows-only concrete method beside an Interface lookup of an interface's method, held, since " +
				"initialism indexes interfaces alone",
			files: map[string]string{
				"foreign.go":        methodForeign,
				"handle_windows.go": "package foreign\n\ntype Handle struct{}\n\nfunc (Handle) Close() error { return nil }\n",
			},
			user:   closingMine,
			lookup: unanswered(build_reads.QueryInterface, "Close"),
		},
		{
			name: "a windows-only interface of another shape, held where the closure declines",
			files: map[string]string{"foreign.go": methodForeign,
				"foreign_windows.go": "package foreign\n\ntype Closer interface{ Close(force bool) error }\n"},
			lookup: unanswered(build_reads.QueryInterface, "Close"),
		},
		{
			name: "a windows-only method of another shape, held where the closure declines",
			files: map[string]string{"foreign.go": methodForeign,
				"handle_windows.go": "package foreign\n\ntype Handle struct{}\n\n" +
					"func (Handle) Close(force bool) error { return nil }\n"},
			user:   closingMine,
			lookup: unanswered(build_reads.QueryMethod, "Close"),
		},
		{
			name: "a windows-only method promoted alone, held where the closure declines",
			files: map[string]string{"foreign.go": methodForeign, "inner.go": closerBase,
				"promoted_windows.go": promotedOnly},
			user:   closingMine,
			lookup: unanswered(build_reads.QueryMethod, "Close"),
		},
		{
			name: "a windows-only method of a type of every build, promoted into another, declined by its own entry",
			files: map[string]string{"foreign.go": methodForeign,
				"inner.go":         "package foreign\n\ntype inner struct{}\n\ntype Handle struct{ inner }\n",
				"inner_windows.go": "package foreign\n\nfunc (inner) Close() error { return nil }\n"},
			user:   closingMine,
			lookup: unanswered(build_reads.QueryMethod, "Close"),
			want: "L lookup Method Close: " + methodForeignPath + ".inner.Close is new in the build, of the " +
				"subject's shape",
		},
		{
			name: "a windows-only alias of a concrete type of every build, which no rule indexes, held",
			files: map[string]string{"foreign.go": methodForeign, "inner.go": closerBase,
				"alias_windows.go": "package foreign\n\ntype Handle = inner\n"},
			user:   closingMine,
			lookup: unanswered(build_reads.QueryMethod, "Close"),
		},
		{
			name: "a windows-only alias of an interface Mine implements, which initialism indexes",
			files: map[string]string{"foreign.go": methodForeign,
				"alias_windows.go": "package foreign\n\ntype Closer = interface{ Close() error }\n"},
			lookup: unanswered(build_reads.QueryInterface, "Close"),
			want: "L lookup Interface Close: " + methodForeignPath + ".Closer.Close is new in the build, of the " +
				"subject's shape",
		},
		{
			name:   "a windows-only concrete method of an unexported name, held for a concrete subject",
			files:  poolAdds("add"),
			user:   adding("type Mine struct{}\n\nfunc (Mine) add(value int) {}"),
			lookup: addOf("add"),
		},
		{
			name:   "the same for an interface's method, which abbreviated lets any foreign method fix",
			files:  poolAdds("add"),
			user:   adding("type Mine interface{ add(value int) }"),
			lookup: addOf("add"),
			want: "L lookup Method add: " + methodForeignPath + ".pool.add is new in the build, of the subject's " +
				"shape",
		},
		{
			name: "the same of an exported name, held too, since no rule lets a concrete method fix a concrete one's " +
				"name (#njze5c0)",
			files:  poolAdds("Add"),
			user:   adding("type Mine struct{}\n\nfunc (Mine) Add(value int) {}"),
			lookup: askedByNoAny(addOf("Add")),
		},
		{
			name: "the same unexported name for a receiver embedding a foreign type, declined by the closure " +
				"judgment, which counts every type name with the method",
			files:  poolAdds("add"),
			user:   adding("type Mine struct{ foreign.Base }\n\nfunc (Mine) add(value int) {}"),
			lookup: addOf("add"),
			want:   "L lookup Method add: 0 type names have the method on the host, 1 in the build",
		},
		{
			// The fallback keeps the closure judgment for a receiver embedding a foreign type, and the build's only new
			// type name with Close has it by promotion alone, which satisfies a constraint's Close as a declared one
			// does: the closure reads whole method sets, so it declines, red when it reads the rules' index (#swv3jbw).
			name: "a type with the method by promotion alone, new in the build, declines where the fallback " +
				"keeps the closure",
			files: map[string]string{"foreign.go": methodForeign + "\ntype Base struct{}\n", "closer.go": closer,
				"inner.go": closerBase, "promoted_windows.go": promotedOnly},
			user: "package user\n\nimport \"example.com/methods/foreign\"\n\ntype Mine struct{ foreign.Base }\n\n" +
				"func (Mine) Close() error { return nil }\n\nfunc Use() int { return foreign.Count() }\n",
			lookup: methodAnswered("Closer", "Close"),
			want:   "L lookup Method Close: 2 type names have the method on the host, 3 in the build",
		},
		{
			name: "an answer still found alike, held where the closure declines",
			files: map[string]string{"foreign.go": methodForeign, "closer.go": closer, "inner.go": closerBase,
				"promoted_windows.go": promotedOnly},
			lookup: interfaceAnswered,
		},
		{
			name: "an answer whose type differs by its fields alone, held where the closure declines",
			files: map[string]string{"foreign.go": methodForeign,
				"common.go": "package foreign\n\ntype Common struct{ started stamp }\n\n" +
					"func (*Common) Errorf(format string, values ...any) {}\n",
				"stamp_darwin.go":  "package foreign\n\ntype stamp struct{ wall, monotonic uint64; location *int }\n",
				"stamp_windows.go": "package foreign\n\ntype stamp struct{ wall uint64 }\n"},
			lookup: methodAnswered("Common", "Errorf"),
		},
		{
			name: "an answer with another method in the build",
			files: map[string]string{"foreign.go": methodForeign,
				"closer_darwin.go":  closer,
				"closer_windows.go": "package foreign\n\ntype Closer interface {\n\tClose() error\n\tFlush()\n}\n"},
			lookup: interfaceAnswered,
			want: "L lookup Interface Close: its answer " + methodForeignPath + ".Closer has other methods in " +
				"the build",
		},
		{
			name: "an answer whose embedded interface has another method in the build",
			files: map[string]string{"foreign.go": methodForeign,
				"closer.go":          "package foreign\n\ntype Closer interface {\n\tFlusher\n\tClose() error\n}\n",
				"flusher_darwin.go":  "package foreign\n\ntype Flusher interface{ Flush() }\n",
				"flusher_windows.go": "package foreign\n\ntype Flusher interface{ Flush(force bool) }\n"},
			lookup: interfaceAnswered,
			want: "L lookup Interface Close: its answer " + methodForeignPath + ".Closer has other methods in " +
				"the build",
		},
		{
			// Item and sList on the host, Items and List in the build: each method's line ends where the next begins,
			// so the lines run together would read alike.
			name: "an answer whose methods change where their lines, run together, would read alike",
			files: map[string]string{"foreign.go": methodForeign,
				"items.go": "package foreign\n\ntype Item int\n\ntype Items int\n",
				"closer_darwin.go": "package foreign\n\ntype Closer interface {\n\tClose() error\n\tGet() Item\n" +
					"\tsList()\n}\n",
				"closer_windows.go": "package foreign\n\ntype Closer interface {\n\tClose() error\n\tGet() Items\n" +
					"\tList()\n}\n"},
			lookup: interfaceAnswered,
			want: "L lookup Interface Close: its answer " + methodForeignPath + ".Closer has other methods in " +
				"the build",
		},
		{
			name: "a method answer whose signature alone changes",
			files: map[string]string{"foreign.go": methodForeign,
				"handle_darwin.go": "package foreign\n\ntype Handle struct{}\n\nfunc (Handle) Close() error { return nil }\n",
				"handle_windows.go": "package foreign\n\ntype Handle struct{}\n\n" +
					"func (Handle) Close() bool { return false }\n"},
			user:   closingMine,
			lookup: methodAnswered("Handle", "Close"),
			want: "L lookup Method Close: its answer " + methodForeignPath + ".Close has another signature in the " +
				"build",
		},
		{
			// one and two are both named shared, so the signature reads alike unless each type is named by its
			// package's path.
			name: "the same answer whose parameter is a type of another package of one name in the build",
			files: map[string]string{"foreign.go": methodForeign,
				"handle_darwin.go": "package foreign\n\nimport \"" + methodOnePath + "\"\n\ntype Handle struct{}\n\n" +
					"func (Handle) Close(value shared.Value) error { return nil }\n",
				"handle_windows.go": "package foreign\n\nimport \"" + methodTwoPath + "\"\n\ntype Handle struct{}\n\n" +
					"func (Handle) Close(value shared.Value) error { return nil }\n"},
			user:   closingMine,
			lookup: methodAnswered("Handle", "Close"),
			want: "L lookup Method Close: its answer " + methodForeignPath + ".Close has another signature in the " +
				"build",
		},
		{
			name: "a generic candidate of the subject's shape under constraints of all types, held where the closure " +
				"declines",
			files: map[string]string{"foreign.go": methodForeign, "closer.go": closer, "pool.go": pool,
				"inner.go": closerBase, "promoted_windows.go": promotedOnly},
			user:   closingMine,
			lookup: methodAnswered("Closer", "Close"),
		},
		{
			name: "a generic candidate whose constraint has a method keeps the closure judgment",
			files: map[string]string{"foreign.go": methodForeign, "closer.go": closer,
				"pool.go": constrainedPool("interface{ Close() error }"), "inner.go": closerBase,
				"promoted_windows.go": promotedOnly},
			user:   closingMine,
			lookup: methodAnswered("Closer", "Close"),
			want:   "L lookup Method Close: 3 type names have the method on the host, 4 in the build",
		},
		{
			// A constrained generic of the subject's shape keeps the closure judgment only where a rule could let it
			// fix the name. Beside a concrete Mine none can, abbreviated taking a concrete candidate for an interface
			// method alone, so the one-bit judgment counts no concrete candidate and holds (#njze5c0).
			name: "the same constrained generic beside a concrete subject, held, since no rule lets a concrete " +
				"method fix a concrete one's name",
			files: map[string]string{"foreign.go": methodForeign, "closer.go": closer,
				"pool.go": constrainedPool("interface{ Close() error }"), "inner.go": closerBase,
				"promoted_windows.go": promotedOnly},
			lookup: methodAnswered("Closer", "Close"),
		},
		{
			name: "a generic candidate constrained by comparable keeps the closure judgment",
			files: map[string]string{"foreign.go": methodForeign, "closer.go": closer,
				"pool.go": constrainedPool("comparable"), "inner.go": closerBase, "promoted_windows.go": promotedOnly},
			user:   closingMine,
			lookup: methodAnswered("Closer", "Close"),
			want:   "L lookup Method Close: 3 type names have the method on the host, 4 in the build",
		},
		{
			name: "a generic candidate constrained by a union keeps the closure judgment",
			files: map[string]string{"foreign.go": methodForeign, "closer.go": closer,
				"pool.go": constrainedPool("~int | ~string"), "inner.go": closerBase,
				"promoted_windows.go": promotedOnly},
			user:   closingMine,
			lookup: methodAnswered("Closer", "Close"),
			want:   "L lookup Method Close: 3 type names have the method on the host, 4 in the build",
		},
		{
			name: "a constraint of all types on the host that gains a method in the build keeps the closure judgment",
			files: map[string]string{"foreign.go": methodForeign, "closer.go": closer,
				"pool.go":             constrainedPool("Flushing"),
				"flushing_darwin.go":  "package foreign\n\ntype Flushing interface{}\n",
				"flushing_windows.go": "package foreign\n\ntype Flushing interface{ Flush() }\n",
				"inner.go":            closerBase},
			user:   closingMine,
			lookup: methodAnswered("Closer", "Close"),
			want:   "L lookup Method Close: " + methodForeignPath + ".Pool differs in the build",
		},
		{
			name: "a constraint with a method on the host that is of all types in the build keeps the closure judgment",
			files: map[string]string{"foreign.go": methodForeign, "closer.go": closer,
				"pool.go":             constrainedPool("Flushing"),
				"flushing_darwin.go":  "package foreign\n\ntype Flushing interface{ Flush() }\n",
				"flushing_windows.go": "package foreign\n\ntype Flushing interface{}\n",
				"inner.go":            closerBase},
			user:   closingMine,
			lookup: methodAnswered("Closer", "Close"),
			want:   "L lookup Method Close: " + methodForeignPath + ".Pool differs in the build",
		},
		{
			// abbreviated reads Item off the subject's first parameter, foreign.ID, so the instance Pair[ID] has
			// Put(ID, ID): Mine's Put(ID, First) matches it where ID stands for First and not where it stands for
			// Second, both structs, so of one kind. Every line the lookup is judged by renders ID by name, so it is
			// the user package's own read of ID, by the type it stands for, that declines it.
			name: "an unconstrained generic whose type argument the subject names by an alias that differs by " +
				"build, declined by the subject's type reads",
			files: map[string]string{"foreign.go": methodForeign,
				"pair.go":       "package foreign\n\ntype Pair[Item any] interface{ Put(a Item, b Item) string }\n",
				"pair_types.go": "package foreign\n\ntype First struct{}\n\ntype Second struct{}\n",
				"id_darwin.go":  "package foreign\n\ntype ID = First\n",
				"id_windows.go": "package foreign\n\ntype ID = Second\n"},
			user: "package user\n\nimport \"example.com/methods/foreign\"\n\ntype Mine struct{}\n\n" +
				"func (Mine) Put(a foreign.ID, b foreign.First) string { return \"\" }\n\n" +
				"func Use() int { return foreign.Count() }\n",
			lookup:    methodAnswered("Pair", "Put"),
			typeReads: true,
			want:      "T object " + methodForeignPath + ".ID: its name or kind differs",
		},
		{
			// Pool's constraint names Flush, not the lookup's Close. abbreviated reads Item off Mine's Close as
			// foreign.Thing and instantiates Pool[Thing], which the constraint refuses on darwin, where Thing has no
			// Flush, and admits on windows, where it does, and there Close(Thing) error is Mine's: the rule finds no
			// match on the host and one in the build. Nothing with a Close changes, so no list of the lookup's
			// candidates sees it: the user package's own read of Thing, named by value in its signature, declines
			// it, since that read renders Thing's methods.
			name: "a constrained generic whose constraint names another method than the lookup's, which the type " +
				"argument gains in the build",
			files: map[string]string{"foreign.go": methodForeign,
				"pool.go": "package foreign\n\ntype Pool[Item interface{ Flush() }] struct{}\n\n" +
					"func (Pool[Item]) Close(item Item) error { return nil }\n",
				"thing_darwin.go":  "package foreign\n\ntype Thing struct{}\n",
				"thing_windows.go": "package foreign\n\ntype Thing struct{}\n\nfunc (Thing) Flush() {}\n"},
			user: "package user\n\nimport \"example.com/methods/foreign\"\n\n" +
				"type Mine interface{ Close(item foreign.Thing) error }\n\nfunc Use() int { return foreign.Count() }\n",
			lookup: func(host methodWorld) build_reads.Lookup {
				return askedBy(build_reads.Lookup{Query: build_reads.QueryMethod, Name: "Close",
					Subject: methodSetMember(host.user, "Mine", "Close")})
			},
			typeReads: true,
			want:      "T object " + methodForeignPath + ".Thing: what it declares differs",
		},
		{
			name: "an unanswered generic interface whose type parameters change under the same signature",
			files: map[string]string{"foreign.go": methodForeign,
				"putter_darwin.go":  putter("Item any"),
				"putter_windows.go": putter("Item, Extra any")},
			user:   putUser,
			lookup: unanswered(build_reads.QueryMethod, "Put"),
			want: "L lookup Method Put: " + methodForeignPath + ".Putter.Put is changed in the build, of the " +
				"subject's shape",
		},
		{
			name: "an unanswered generic concrete type whose type parameters change under the same signature, beside " +
				"an interface method of ours",
			files: map[string]string{"foreign.go": methodForeign,
				"box_darwin.go":  box("Item any", "Box[Item]"),
				"box_windows.go": box("Item, Extra any", "Box[Item, Extra]")},
			user: "package user\n\nimport \"example.com/methods/foreign\"\n\n" +
				"type Mine interface{ Put(value int) error }\n\nfunc Use() int { return foreign.Count() }\n",
			lookup: func(host methodWorld) build_reads.Lookup {
				return askedBy(build_reads.Lookup{Query: build_reads.QueryMethod, Name: "Put",
					Subject: methodSetMember(host.user, "Mine", "Put")})
			},
			want: "L lookup Method Put: " + methodForeignPath + ".Box.Put is changed in the build, of the subject's " +
				"shape",
		},
		{
			// Box[Item, Extra any] holds Extra nowhere bare, so abbreviated matches Mine's interface method to its Put
			// by shape alone; Box[Item any] reads Item off it, and Put(int) string is not Put(int) error.
			name: "a generic concrete type's method as the answer, whose type parameters change under the same " +
				"signature",
			files: map[string]string{"foreign.go": methodForeign,
				"box_darwin.go":  box("Item, Extra any", "Box[Item, Extra]"),
				"box_windows.go": box("Item any", "Box[Item]")},
			user: "package user\n\nimport \"example.com/methods/foreign\"\n\n" +
				"type Mine interface{ Put(value int) error }\n\nfunc Use() int { return foreign.Count() }\n",
			lookup: func(host methodWorld) build_reads.Lookup {
				return askedBy(build_reads.Lookup{Query: build_reads.QueryMethod, Name: "Put",
					Subject: methodSetMember(host.user, "Mine", "Put"), Found: true,
					Answer: methodSetMember(host.foreign, "Box", "Put")})
			},
			want: "L lookup Method Put: its answer " + methodForeignPath + ".Put has another signature in the " +
				"build",
		},
		{
			// A pointer receiver's type is no named type itself, so the answer's lines read Box's type parameters
			// through the pointer, or they render alike in both builds and the answer holds.
			name: "the same answer of a pointer receiver",
			files: map[string]string{"foreign.go": methodForeign,
				"box_darwin.go":  box("Item, Extra any", "*Box[Item, Extra]"),
				"box_windows.go": box("Item any", "*Box[Item]")},
			user: "package user\n\nimport \"example.com/methods/foreign\"\n\n" +
				"type Mine interface{ Put(value int) error }\n\nfunc Use() int { return foreign.Count() }\n",
			lookup: func(host methodWorld) build_reads.Lookup {
				return askedBy(build_reads.Lookup{Query: build_reads.QueryMethod, Name: "Put",
					Subject: methodSetMember(host.user, "Mine", "Put"), Found: true,
					Answer: methodSetMember(host.foreign, "Box", "Put")})
			},
			want: "L lookup Method Put: its answer " + methodForeignPath + ".Put has another signature in the " +
				"build",
		},
		{
			name: "a generic answer whose type parameters change under the same signature",
			files: map[string]string{"foreign.go": methodForeign,
				"putter_darwin.go":  putter("Item, Extra any"),
				"putter_windows.go": putter("Item any")},
			user:   putUser,
			lookup: methodAnswered("Putter", "Put"),
			want: "L lookup Method Put: its answer " + methodForeignPath + ".Put has another signature in the " +
				"build",
		},
		{
			// initialism matches a generic interface by shape and any other by types.Implements, which Mine's Put,
			// giving an error, fails: Putter fixes the name on the host alone, under the same method lines, so its type
			// parameters are its lines too.
			name: "a generic interface answer that is no generic in the build, under the same method lines",
			files: map[string]string{"foreign.go": methodForeign,
				"putter_darwin.go":  "package foreign\n\ntype Putter[Item any] interface{ Put(int) string }\n",
				"putter_windows.go": "package foreign\n\ntype Putter interface{ Put(int) string }\n"},
			user: putUser,
			lookup: func(host methodWorld) build_reads.Lookup {
				return askedBy(build_reads.Lookup{Query: build_reads.QueryInterface, Name: "Put",
					Subject: methodOf(host.user, "Mine", "Put"), Found: true,
					Answer: host.foreign.Scope().Lookup("Putter")})
			},
			want: "L lookup Interface Put: its answer " + methodForeignPath + ".Putter has other methods in the " +
				"build",
		},
		{
			// initialism reads an alias by the type it stands for, so an instance of Putter is generic to it as Putter
			// is, and the interface literal of the build is not.
			name: "the same answer by an alias of a generic instance on the host and of an interface in the build",
			files: map[string]string{"foreign.go": methodForeign,
				"putter_darwin.go": "package foreign\n\ntype Putter[Item any] interface{ Put(Item) string }\n\n" +
					"type IntPutter = Putter[int]\n",
				"putter_windows.go": "package foreign\n\ntype IntPutter = interface{ Put(int) string }\n"},
			user: putUser,
			lookup: func(host methodWorld) build_reads.Lookup {
				return askedBy(build_reads.Lookup{Query: build_reads.QueryInterface, Name: "Put",
					Subject: methodOf(host.user, "Mine", "Put"), Found: true,
					Answer: host.foreign.Scope().Lookup("IntPutter")})
			},
			want: "L lookup Interface Put: its answer " + methodForeignPath + ".IntPutter has other methods in the " +
				"build",
		},
		{
			name: "the same generic candidate beside no_any's lookup, which instantiates nothing, held where the " +
				"closure declines",
			files: map[string]string{"foreign.go": methodForeign, "closer.go": closer, "pool.go": pool,
				"inner.go": closerBase, "promoted_windows.go": promotedOnly},
			user:   closingMine,
			lookup: askedByNoAny(methodAnswered("Closer", "Close")),
		},
		{
			name:   "a windows-only generic of the subject's shape beside no_any's miss",
			files:  map[string]string{"foreign.go": methodForeign, "pool_windows.go": pool},
			user:   closingMine,
			lookup: askedByNoAny(unanswered(build_reads.QueryMethod, "Close")),
			want: "L lookup Method Close: " + methodForeignPath + ".Pool.Close is new in the build, of the subject's " +
				"shape",
		},
		{
			name: "abbreviated's miss beside no_any's answer of one subject, judged as its own",
			files: map[string]string{"foreign.go": methodForeign,
				"base.go":           "package foreign\n\ntype Base struct{}\n\nfunc (Base) Close() error { return nil }\n",
				"closer_windows.go": closer},
			before: askedByNoAny(methodAnswered("Base", "Close")),
			lookup: unanswered(build_reads.QueryMethod, "Close"),
			want: "L lookup Method Close: " + methodForeignPath + ".Closer.Close is new in the build, of the " +
				"subject's shape",
		},
		{
			name: "a receiver embedding a foreign type keeps the closure judgment",
			files: map[string]string{"foreign.go": methodForeign + "\ntype Base struct{}\n", "closer.go": closer,
				"inner.go": closerBase, "promoted_windows.go": promotedOnly},
			user: "package user\n\nimport \"example.com/methods/foreign\"\n\ntype Mine struct{ foreign.Base }\n\n" +
				"func (Mine) Close() error { return nil }\n\nfunc Use() int { return foreign.Count() }\n",
			lookup: interfaceAnswered,
			want:   "L lookup Interface Close: 2 type names have the method on the host, 3 in the build",
		},
		{
			name: "a receiver embedding a foreign type through a type of its own keeps the closure judgment",
			files: map[string]string{"foreign.go": methodForeign + "\ntype Base struct{}\n", "closer.go": closer,
				"inner.go": closerBase, "promoted_windows.go": promotedOnly},
			user: "package user\n\nimport \"example.com/methods/foreign\"\n\ntype inner struct{ *foreign.Base }\n\n" +
				"type Mine struct{ inner }\n\nfunc (Mine) Close() error { return nil }\n\n" +
				"func Use() int { return foreign.Count() }\n",
			lookup: interfaceAnswered,
			want:   "L lookup Interface Close: 2 type names have the method on the host, 3 in the build",
		},
		{
			name: "a receiver embedding a foreign interface through an interface of its own keeps the closure judgment",
			files: map[string]string{"foreign.go": methodForeign + "\ntype Flusher interface{ Flush() }\n",
				"closer.go": closer, "inner.go": closerBase, "promoted_windows.go": promotedOnly},
			user: "package user\n\nimport \"example.com/methods/foreign\"\n\n" +
				"type flushing interface{ foreign.Flusher }\n\ntype Mine struct{ flushing }\n\n" +
				"func (Mine) Close() error { return nil }\n\nfunc Use() int { return foreign.Count() }\n",
			lookup: interfaceAnswered,
			want:   "L lookup Interface Close: 2 type names have the method on the host, 3 in the build",
		},
		{
			name: "a receiver embedding a foreign type by an alias of its own keeps the closure judgment",
			files: map[string]string{"foreign.go": methodForeign + "\ntype Base struct{}\n", "closer.go": closer,
				"inner.go": closerBase, "promoted_windows.go": promotedOnly},
			user: "package user\n\nimport \"example.com/methods/foreign\"\n\ntype Base = foreign.Base\n\n" +
				"type Mine struct{ Base }\n\nfunc (Mine) Close() error { return nil }\n\n" +
				"func Use() int { return foreign.Count() }\n",
			lookup: interfaceAnswered,
			want:   "L lookup Interface Close: 2 type names have the method on the host, 3 in the build",
		},
		{
			name: "the same through a pointer to the alias",
			files: map[string]string{"foreign.go": methodForeign + "\ntype Base struct{}\n", "closer.go": closer,
				"inner.go": closerBase, "promoted_windows.go": promotedOnly},
			user: "package user\n\nimport \"example.com/methods/foreign\"\n\ntype Base = foreign.Base\n\n" +
				"type Mine struct{ *Base }\n\nfunc (Mine) Close() error { return nil }\n\n" +
				"func Use() int { return foreign.Count() }\n",
			lookup: interfaceAnswered,
			want:   "L lookup Interface Close: 2 type names have the method on the host, 3 in the build",
		},
		{
			name: "a receiver with a field of a foreign type it does not embed, held where the closure declines",
			files: map[string]string{"foreign.go": methodForeign + "\ntype Base struct{}\n", "closer.go": closer,
				"inner.go": closerBase, "promoted_windows.go": promotedOnly},
			user: "package user\n\nimport \"example.com/methods/foreign\"\n\n" +
				"type Mine struct{ base foreign.Base }\n\nfunc (Mine) Close() error { return nil }\n\n" +
				"func Use() int { return foreign.Count() }\n",
			lookup: interfaceAnswered,
		},
		{
			// Mine reaches itself again through the pointer, which ends the walk there, and nothing else it embeds is
			// another package's.
			name: "a receiver embedding a pointer to itself, held where the closure declines",
			files: map[string]string{"foreign.go": methodForeign, "closer.go": closer, "inner.go": closerBase,
				"promoted_windows.go": promotedOnly},
			user: "package user\n\nimport \"example.com/methods/foreign\"\n\ntype Mine struct{ *Mine }\n\n" +
				"func (Mine) Close() error { return nil }\n\nfunc Use() int { return foreign.Count() }\n",
			lookup: interfaceAnswered,
		},
		{
			name: "an answer that is the predeclared error, the same in every build",
			files: map[string]string{"foreign.go": methodForeign, "inner.go": closerBase,
				"promoted_windows.go": promotedOnly},
			user: "package user\n\nimport \"example.com/methods/foreign\"\n\ntype Mine struct{}\n\n" +
				"func (Mine) Error() string { return \"\" }\n\nfunc Use() int { return foreign.Count() }\n",
			lookup: func(host methodWorld) build_reads.Lookup {
				return askedBy(build_reads.Lookup{Query: build_reads.QueryInterface, Name: "Error",
					Subject: methodOf(host.user, "Mine", "Error"), Found: true,
					Answer: types.Universe.Lookup("error")})
			},
		},
		{
			name:   "a concrete subject's answer whose interface gains a method it lacks",
			files:  closerGainsFlush,
			lookup: methodAnswered("Closer", "Close"),
			want: "L lookup Method Close: " + methodForeignPath + ".Closer, whose method is its answer, has other " +
				"methods in the build",
		},
		{
			// Every Aborting interface has a Close of its own, never the answer, and sorts before Closer, so the host's
			// interfaces are read past each that does not hold it, and every one of them, not one the map gives.
			name: "the same answer after many interfaces of the name that do not hold it",
			files: map[string]string{"foreign.go": methodForeign, "closer_darwin.go": closer,
				"closer_windows.go": closerGainsFlush["closer_windows.go"],
				"aborting.go":       interfacesOfClose("Aborting", 63, "() error")},
			lookup: methodAnswered("Closer", "Close"),
			want: "L lookup Method Close: " + methodForeignPath + ".Closer, whose method is its answer, has other " +
				"methods in the build",
		},
		{
			// ReadCloser embeds Closer, so its method set holds the answer itself, and the build has no ReadCloser:
			// every interface of the host's that holds it is asked of the build, the ones the build lacks among them.
			name: "a concrete subject's answer held on the host by an interface the build lacks",
			files: map[string]string{"foreign.go": methodForeign, "closer.go": closer,
				"read_closer_darwin.go": "package foreign\n\ntype ReadCloser interface {\n\tCloser\n\tRead()\n}\n"},
			lookup: methodAnswered("Closer", "Close"),
			want: "L lookup Method Close: " + methodForeignPath + ".ReadCloser, whose method is its answer, has " +
				"other methods in the build",
		},
		{
			name:   "the same answer on a darwin build, where the interface is the host's",
			files:  closerGainsFlush,
			build:  "darwin",
			lookup: methodAnswered("Closer", "Close"),
		},
	} {
		test.Run(step.name, func(test *testing.T) {
			test.Parallel()

			user := methodUser
			if step.user != "" {
				user = step.user
			}
			host := checkedMethodWorld(test, "darwin", step.files, user)
			buildGoos := "windows"
			if step.build != "" {
				buildGoos = step.build
			}
			built := checkedMethodWorld(test, buildGoos, step.files, user)
			reads := &build_reads.Reads{}
			// No syntax and no type information: Mine's reads are none, and the lookup is what each step is about,
			// unless the step is about what the type reads catch.
			if step.typeReads {
				reads.RecordTypes(host.user, host.userInformation, host.userSyntax)
			} else {
				reads.RecordTypes(host.user, &types.Info{}, nil)
			}
			if step.before != nil {
				reads.AddLookup(step.before(host))
			}
			reads.AddLookup(step.lookup(host))
			restoring := Restoring{Path: methodUserPath, Imports: []string{methodForeignPath}, Reads: reads}
			closure := map[string]*types.Package{methodForeignPath: built.foreign}
			holds, why := TypesHold(restoring, closure, nil, measuredReadsBuild(), measuredReadsBuild())
			if holds != (step.want == "") || why != step.want {
				test.Errorf("want %t, %q, got %t, %q", step.want == "", step.want, holds, why)
			}
		})
	}
}

// methodSetMember is the method named method in the method set of the type named typeName in declaring, an interface's
// own or embedded methods as well as a named type's declared ones, which methodOf does not reach.
func methodSetMember(declaring *types.Package, typeName string, method string) types.Object {
	declared := declaring.Scope().Lookup(typeName).Type()
	if !types.IsInterface(declared) {
		declared = types.NewPointer(declared)
	}
	methods := types.NewMethodSet(declared)
	for index := range methods.Len() {
		if member := methods.At(index).Obj(); member.Name() == method {
			return member
		}
	}
	return nil
}
