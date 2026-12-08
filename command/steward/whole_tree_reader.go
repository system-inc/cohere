package main

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/cases"

	value_gate_tree_tests "github.com/system-inc/cohere/internal/format/estree/value_gate/tree_tests"
	"github.com/system-inc/cohere/internal/git_tree"
	check_tree_tests "github.com/system-inc/cohere/internal/go_language/check/tree_tests"
	"github.com/system-inc/cohere/internal/go_language/load/build"
	"github.com/system-inc/cohere/internal/go_language/load/tree_tests"
	rules_reach_tree_tests "github.com/system-inc/cohere/internal/go_language/rules_reach_repository/tree_tests"
	"github.com/system-inc/cohere/internal/testing/guard/environment_variables/source_extensions"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// wholeTreeReader is a test package that reads cohere's whole tree on purpose (#best3w6, #zwaj870): a census that
// judges every Go file of the repository, which go's test cache can only key on every directory it lists, each
// entry's size, mode and modification time among it (cmd/go's hashOpen), so an edit to a script or a document reruns
// it. A reader that is keyed runs in the integrate job only when what it judges moved: steward keys it by the
// names and modes of every path in the tree, which a walk's listings judge, and the contents of the files it judges
// (wholeTreeKey), and holds the reads its test makes to that key whenever it runs (wholeTreeReadsOutside), since a key
// that misses a read is a green that can lie. A reader that is not keyed stays in Tests under go's own key, and says
// why.
type wholeTreeReader struct {
	// directory is the test package's directory, slash separated from the repository's root.
	directory string
	// keyed is whether the integrate job keys it by what it judges; false keeps it in Tests under go's own key.
	keyed bool
	// judges are the paths whose contents its test reads as it runs, each a pattern of slash-separated segments
	// path.Match reads, `**` standing for any number of them, and each matching some path of the tree. What its build
	// reads, an embedded file among it, the key holds through the test binary's hash (wholeTreeKey). A pattern that
	// matches a submodule's gitlink judges the submodule whole, by the commit its gitlink pins.
	judges []string
	// judgesBuildLineKinds is whether it judges, by content, every file whose extension go/build reads a `//go:build`
	// line of (build.BuildLineExtensions), each kind only when the tree holds one, as judges' patterns judge theirs.
	// The kinds come from go/build's own switch, which a test of load/build holds the list to, so none can be
	// mistyped, and a kind the tree holds no file of names nothing a reader could read: unlike a judges pattern, one
	// matching no path is no error (wholeTreeKey).
	judgesBuildLineKinds bool
	// judgesExtensions are the kinds of file, each an extension with its leading dot, whose every file it judges by
	// content, `**/*` and the extension, each kind only when the tree holds one, as judgesBuildLineKinds judges
	// go/build's (#t46aak9). It is the list its walk reads by, imported from where the walk reads it, so the walk and
	// its key read one list and can't drift; and a kind the tree holds no file of names nothing its walk could read, so
	// unlike a judges pattern, one matching no path is no error (wholeTreeKey).
	judgesExtensions []string
	// judgesGoHeaders are the Go files, patterns as judges' are, that its test, and its go child, read only for their
	// go/build header (#11p0bcc), so its key holds each one's header span, less the comments and spaces skipped after
	// its last import but for the error the header's parse reports there (build.HeaderKeyed, #24pasb6), and
	// build.HeaderSpanVersion instead of its whole content, and an edit to a function's body, or to a comment below
	// the imports, leaves the key. For the go child this stands on go list reading a Go file through cmd/go's own copy
	// of readGoInfo, which load's truncation differential holds to ours. A Go file under a `testdata` segment is always
	// keyed whole, since tests read their fixtures whole, and so is one in the reader's own directory or below it,
	// since a comment-only edit there leaves its test binary byte-identical and a test of its own sources would read
	// it unkeyed (#7b9japd). Each pattern must match some Go file the key holds by its header.
	judgesGoHeaders []string
	// statedByName are the paths, patterns as judges' are, whose stat the names part covers: a test that asks only
	// whether one exists and of what kind, never its size or time, which the reader's reason says, since a test log
	// can't show which fields a stat's reader used. Never a default: a stat of any other file is judged by content.
	statedByName []string
	// environment is every variable its test reads, each keyed by its value: `PWD` by the package's directory, `TMPDIR`
	// and `GOTMPDIR` by the temporary root the wrapper makes, `PATH` by what the wrapper sets it to, and any other by
	// the value the build of the readers found in the environment the run will have (wholeTreeGo).
	environment []string
	// startsGo is why its test starts go, empty when it starts no child. Then the wrapper's `PATH` is the `bin` of the
	// toolchain that built its keyed binary and nothing else, its key holds that go's root, settings and `GO` and
	// `CGO_` variables, and its test may read under that go's root, its build cache, and the module versions a go.sum
	// it judges pins (wholeTreeOutside). What the go child reads in the tree, which no test log shows, its key holds by
	// construction (goChildReads): the one place a key stands on our reading of go rather than on what a log proves.
	startsGo string
	// startsCc is why its go child runs cc, empty when it runs none (#tbhxvrw): cgo fixtures that compile C. Only a
	// reader that starts go may say it, since cc runs as go's child under go's `CGO_` settings, which the go part keys.
	// Then the wrapper's `PATH` adds a directory of the job's own holding one script, named as `go env CC` answers,
	// that runs the cc the build of the readers found (wholeTreeCc), and its key holds that cc's real path, the sha256
	// of its bytes, the script, and on darwin the developer directory and the SDK's version. The headers cc reads are
	// its own and the SDK's, which no test log shows, so the key stands on cc, the SDK and the `CGO_` settings there,
	// and the reader's reason says so.
	startsCc string
	// startsGit is why its test starts git, empty when it starts none (#tbhxvrw). Then the wrapper's `PATH` adds a
	// directory of the job's own holding one script, git, that runs the git the build of the readers found
	// (wholeTreeGit) with its system and user configuration sealed, after go's `bin` when it starts go too, and only as
	// gitArguments allow; its key holds that git's real path, its `git --version`, its digest and the script; and its
	// test may stat that script, as finding it on `PATH` does. What git reads, the copied worktree's index and `.git`,
	// no test log shows, and the key stands on it only because project.ReadWorkspace reads each gitlink's path and mode
	// and never its pin (project.Gitlink.Pin, the commit), which TestNoKeyedWholeTreeReaderReadsAGitlinksPin holds, and
	// its script runs no git but `ls-files --stage -z` (gitArguments). A skip is decided only over a copied tree that
	// is its `HEAD` alone (integrateJobRun.wholeTree), so its index lists each gitlink at the path and mode `HEAD`'s
	// tree does, and the names part holds every path of that tree by its mode, a gitlink's 160000 among them
	// (wholeTreeKey). The names part holds no object. A gitlink's commit is in the contents part when the reader judges
	// that gitlink, and for a reader that starts go always, since its go child reads a submodule's modules through
	// go.work and the key holds every gitlink's commit for it (#a7n5308). So for a reader that starts git and also go,
	// a pin its test read would be keyed; for one that starts git without go and judges no gitlink, it would not, and
	// the Pin guard and the script's allowlist are what keep its key whole.
	startsGit string
	// readsRepository is why its test reads the copied tree's repository through internal/gitignore, empty when it
	// reads none (#tbhxvrw). Then its key holds the content of the repository's config and info/exclude, and its proof
	// vouches exactly the reads gitignore makes there and refuses every other (whole_tree_repository.go).
	readsRepository string
	// gitArguments are the git invocations a reader that starts git may make, each the exact arguments after git,
	// which project.gitOutput passes as it lists a worktree's gitlinks: `ls-files --stage -z`, run in the worktree,
	// with no -C and no pathspec. Its git script refuses every other (wholeTreeGit.script), since `rev-parse HEAD`,
	// `ls-tree` or `log` answer from objects and refs no part of the key holds, and a reader that starts git and
	// allows none gets no key.
	gitArguments [][]string
	// raceTree is why its -race run reads no file of the tree but raceJudges, empty when its -race run reads as its
	// plain one does (#8036dsv). Then that run is keyed by forRace's reader: its contents part holds raceJudges alone
	// and no Go file by its header, and its go child is held to read nothing of the tree, so a header edit anywhere
	// leaves the -race key, and the read proof refuses any other read of the tree that run makes. The reason says what
	// holds the test to it, since the go child's reads are the one part no log shows.
	raceTree string
	// raceJudges are the paths, patterns as judges' are, whose contents its -race run reads, for a reader with raceTree
	// set; none when that run reads no file of the tree at all.
	raceJudges []string
	// racedApart is set on forRace's reader alone, the one its -race run is keyed, run and proven as when raceTree is
	// set: its go child is then held out of the tree by a witness on its `PATH` (wholeTreeGoOutside), whose script its
	// key holds, and its key and proof read no go child's reads in the tree (raceChildReads).
	racedApart bool
	// verdictStore is why its test keeps per-file verdicts in the job's verdict store (internal/testing/verdict_store),
	// empty when it keeps none (#8036dsv). Then the wrapper hands it its own folder of the store, named by every input
	// of its key but the tree's files (readerVerdictStore), to read verdicts from, and a pending folder to write them
	// to, which the job keeps only once its proof has passed (keepWholeTreeVerdicts). Its key holds that it keeps
	// verdicts and never where or what the store holds, since a verdict replayed from it is one its test judged under
	// the same key's inputs and the same content, and a fresh store judges as no store does; and its read proof vouches
	// the two variables' reads and, in the store, only its own folder's files of its own binary (verdictsVouched).
	verdictStore string
	// skipsDotDirectories is whether every walk its test makes leaves out each directory below the root whose name
	// starts with a dot, at any depth, entering none, as each walk's own rule says (#wk51swm). Then its key holds no
	// path below one, in the names part or the contents part, so a change only there, as to `.github`, replays it; a
	// dot directory's own name and mode stay in the names part, since its parent's listing, which the walk reads,
	// shows them. The declaration is proven, never trusted: the read proof refuses any read of a dot directory or
	// below one (treeReadUnvouched), so a walk that comes to enter one refuses the job that runs it, and the reader's
	// package holds TestItsWalkEntersNoDotDirectory, which plants files in dot directories and shows its walk passes
	// them by (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy).
	skipsDotDirectories bool
	// skipsDirectories are directories, each a slash path from the repository's root, that every walk its test makes
	// leaves out by name, entering none, as each walk's own rule says (#sh1e777). Then its key holds no path below one,
	// in the names part or the contents part, so a change only there replays it; each one's own name and mode stay in
	// the names part as namesKeyed keeps any other, since its parent's listing, which the walk reads, shows them. The
	// declaration is proven, never trusted, as skipsDotDirectories' is: the read proof refuses any read of one or
	// below it (treeReadUnvouched), and the reader's package holds TestItsWalkEntersNoSkippedDirectory, which plants a
	// file in each and shows its walk passes them by (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy).
	skipsDirectories []string
	// namesJudged are the paths, patterns as judges' are, whose names its walks act on, for a reader whose walks list
	// every directory they enter and pass by each other name unread (#83fbr26). Then its names part holds only the
	// paths matching one, each symbolic link and gitlink, since a walk can reach judged files through either and its
	// name says nothing of what is behind it, the paths statedByName names, and every directory holding one of those at
	// any depth (namesKeyed), so a folder of Markdown alone moves nothing and a new folder holding a Go file moves it.
	// None declared keeps every path. A pattern matching no path is no error, unlike a judges pattern: a name the tree
	// doesn't hold yet is one whose arrival the key must still see. A file the reader judges by content is in the
	// contents part by its path whatever these say. The read proof can't show a listing narrow, since a walk lists
	// everything it enters, so the reader's package holds TestItsWalkPassesByUnjudgedNames, which plants a folder of
	// names these don't match and shows its answer is the same with and without it
	// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy); and the proof vouches for an absence only of a path its key
	// would hold were it to arrive (absenceKeyed).
	namesJudged []string
	// namesJudgedReason is why its walks act on no name but namesJudged, which a reader declaring them must say.
	namesJudgedReason string
	// gate is the variable a keyed reader's tests that read the tree skip without, empty for a reader that has none
	// (#unexpl1). A gated reader's package stays in Tests, run there with its gate unset under go's own key, so its
	// tests that read nothing of the tree replay as any package's do, and its Tests log must open no root
	// (wholeTreeWalkersUnlisted). Its keyed run sets the gate to 1 and runs gatedTests alone (wholeTreeWrapper), and
	// each must pass by name there (gatedTestsUnpassed). Its key holds both through its runner (wholeTreeRunnerOf), and
	// the gate's value through environment, which must name it. Its -race run runs with the gate unset, as its plain
	// one in Tests does. A gated reader that fails closed into Tests runs there with its gate at 1 for that job
	// (testsGatesOpened), so its tree tests still run, and is held as any listed reader is.
	gate string
	// gatedTests are the exact names of the top-level tests a gated reader's keyed run runs, anchored, and holds to
	// pass by name: every test of its package that reads the tree, and none that doesn't.
	gatedTests []string
	// reason is why it reads the whole tree, and for a reader that is not keyed, why it stays in Tests.
	reason string
}

// belowSkipped reports whether entryPath, a slash-separated path from the repository's root, lies below a directory
// reader's walks never enter: one of skipsDirectories, or for a reader that skips dot directories, a path with a
// segment before its last that starts with a dot.
func (reader wholeTreeReader) belowSkipped(entryPath string) bool {
	if slices.ContainsFunc(reader.skipsDirectories, func(directory string) bool {
		return strings.HasPrefix(entryPath, directory+"/")
	}) {
		return true
	}
	if !reader.skipsDotDirectories {
		return false
	}
	segments := strings.Split(entryPath, "/")
	return slices.ContainsFunc(segments[:len(segments)-1], func(segment string) bool {
		return strings.HasPrefix(segment, ".")
	})
}

// namesKeyed reports which paths of listing reader's names part holds, before belowSkipped leaves out its own: every
// path for a reader that declares no namesJudged, and for one that does, each path matching one of them or
// statedByName, its case folded (matchesTreePatternFolded), each symbolic link and gitlink, which a walk can reach
// judged files through and whose names say nothing of what is behind them, and every directory holding one of those at
// any depth, the listings a walk reads on its way to them.
func (reader wholeTreeReader) namesKeyed(listing *treeListing) func(entryPath string) bool {
	if len(reader.namesJudged) == 0 {
		return func(string) bool { return true }
	}
	keyed := map[string]bool{}
	for entryPath, mode := range listing.modes {
		matches := func(pattern string) bool { return matchesTreePatternFolded(pattern, entryPath) }
		if mode != git_tree.ModeSymbolicLink && mode != git_tree.ModeGitlink &&
			!slices.ContainsFunc(reader.namesJudged, matches) && !slices.ContainsFunc(reader.statedByName, matches) {
			continue
		}
		keyed[entryPath] = true
		for directory := path.Dir(entryPath); directory != "."; directory = path.Dir(directory) {
			keyed[directory] = true
		}
	}
	return func(entryPath string) bool { return keyed[entryPath] }
}

// matchesTreePatternFolded is matchesTreePattern with pattern and entryPath each case folded first, as Unicode folds
// them in full, so `Go.mod`, `GO.MOD` and `Vendor` match `**/go.mod` and `**/vendor`. A tree is copied onto a
// case-insensitive volume, APFS's default, where a stat of `go.mod` finds `Go.mod` and go's own walk acts on it as
// on go.mod, and the volume folds in full (a ligature as the letters it joins), so a name that only differs in case
// from a judged one is a judged name there. Keying one that is not costs a rerun.
func matchesTreePatternFolded(pattern string, entryPath string) bool {
	return matchesTreePattern(cases.Fold().String(pattern), cases.Fold().String(entryPath))
}

// gatedRun is the -test.run pattern a gated reader's keyed run runs gatedTests by: each name exactly, anchored.
func (reader wholeTreeReader) gatedRun() string {
	quoted := []string{}
	for _, name := range reader.gatedTests {
		quoted = append(quoted, regexp.QuoteMeta(name))
	}
	return "^(" + strings.Join(quoted, "|") + ")$"
}

// gatesShared is each gate two or more readers of readers name, sorted, empty when each names its own: the Tests run
// opens a gate for a gated reader that failed closed (testsGatesOpened), which would open it for a keyed reader that
// shares it too, whose Tests run would then read the tree.
func gatesShared(readers []wholeTreeReader) []string {
	named := map[string]int{}
	for _, reader := range readers {
		if reader.gate != "" {
			named[reader.gate]++
		}
	}
	shared := []string{}
	for gate, count := range named {
		if count > 1 {
			shared = append(shared, gate)
		}
	}
	slices.Sort(shared)
	return shared
}

// gateName is what a gate's name must be: a `COHERE_` variable, of steward's own naming, which the scripts export as
// one word (`<gate>=1`) and the wrapper sets as it is. No variable the shell, go or the wrapper sets for a run, `PATH`,
// `SHLVL` or `GOFLAGS` among them, has that prefix, so none can be a gate, whose value its own setting alone decides.
var gateName = regexp.MustCompile(`^COHERE_[A-Z0-9_]+$`)

// gateSetElsewhere reports whether name, a `COHERE_` variable, is one steward sets for a reader's run whatever the
// reader declares: a `COHERE_VERDICT_` variable, which the wrapper unsets, and sets for a reader that keeps verdicts. A
// gate named so would be opened or closed by the wrapper, never by its own setting alone.
func gateSetElsewhere(name string) bool {
	return strings.HasPrefix(name, "COHERE_VERDICT_")
}

// gateMisdeclared is why reader's gate can't be kept, empty when it can or it has none: a gate with no gatedTests
// runs nothing apart, gatedTests with no gate are run by nothing, a gate that isn't a `COHERE_` variable's name could
// be one the shell, go or steward sets (gateName), a `COHERE_` variable steward sets itself (gateSetElsewhere) is never
// the gate's own, and a gate its environment doesn't name is a variable its key doesn't hold. A keyed reader that says
// one stays in Tests (integrateJobRun.wholeTree), and cohere's own test refuses it in the list
// (TestEveryGatedWholeTreeReaderDeclaresItsGateWhole).
func (reader wholeTreeReader) gateMisdeclared() string {
	switch {
	case reader.gate != "" && len(reader.gatedTests) == 0:
		return "its gate " + reader.gate + " names no gatedTests, so its keyed run would run nothing"
	case reader.gate == "" && len(reader.gatedTests) > 0:
		return "it names gatedTests and no gate, so nothing opens them"
	case reader.gate != "" && !gateName.MatchString(reader.gate):
		return "its gate " + reader.gate + " is no COHERE_ variable (COHERE_[A-Z0-9_]+): a gate is a COHERE_ " +
			"variable, so no shell, go or steward variable can be one"
	case reader.gate != "" && gateSetElsewhere(reader.gate):
		return "its gate " + reader.gate + " is a COHERE_VERDICT_ variable, which the wrapper sets and unsets for " +
			"its run, so its value would never be the gate's alone"
	case reader.gate != "" && !slices.Contains(reader.environment, reader.gate):
		return "its gate " + reader.gate + " isn't in its environment, so its key wouldn't hold the gate's value"
	}
	return ""
}

// forRace is the reader its -race run is keyed and proven as: itself, or for a reader with raceTree set, itself judging
// raceJudges alone and no Go file by its header, so neither its key nor its proof stands on the tree's Go files.
func (reader wholeTreeReader) forRace() wholeTreeReader {
	if reader.raceTree == "" {
		return reader
	}
	raced := reader
	raced.judges = reader.raceJudges
	raced.judgesBuildLineKinds = false
	raced.judgesExtensions = nil
	raced.judgesGoHeaders = nil
	raced.statedByName = nil
	raced.racedApart = true
	return raced
}

// wholeTreeReaders is every test package that walks cohere's tree from its root, which the integrate job holds to the
// tests' logs (wholeTreeWalkersUnlisted) and cohere's own test to the tree
// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy). Each keyed one reads `PWD` because filepath.Abs does, its
// walk's root being a path relative to the package's directory.
var wholeTreeReaders = []wholeTreeReader{
	{
		directory:   "internal/go_language/format/repository_corpus",
		keyed:       true,
		judges:      []string{"**/*.go", "**/go.work"},
		namesJudged: []string{"**/*.go", "**/go.work"},
		namesJudgedReason: "its walk reads every regular file whose name ends in .go, and the test stats go.work in " +
			"its own directory and each above it to find the root; every other name the walk lists and passes by. " +
			"A directory it skips by name, `.git`, node_modules or the compiler submodule, decides only which Go " +
			"files below it are read, which their names key; the submodule's files are none of its walk's",
		environment: []string{"PWD", "COHERE_TESTS_GO_CACHE", "TMPDIR"},
		verdictStore: "it keeps a verdict per Go file, keyed by its bytes alone, since gofmt and go/format.Source " +
			"read nothing else, so a run after an edit formats only the files that moved and replays the rest " +
			"(#ng6e9wr)",
		reason: "the repository is gofmt's corpus: every Go file is formatted and held to go/format.Source, and the " +
			"workspace's go.work, with each directory's own go.work probed, decides how a file is read",
	},
	{
		directory:           "internal/go_language/generated_markers_repository",
		keyed:               true,
		skipsDotDirectories: true,
		judges:              []string{"**/*.go"},
		namesJudged:         []string{"**/*.go"},
		namesJudgedReason: "its walk acts on a file's name only by its extension, reading each .go file and passing " +
			"every other name by unread; the directories it leaves unentered, node_modules and the TypeScript " +
			"submodule, decide only whether the Go files below them are read, which their paths key; the " +
			"submodule's files are none of its walk's",
		environment: []string{"GOTMPDIR", "PWD", "TMPDIR", "COHERE_TESTS_GO_CACHE"},
		verdictStore: "it keeps a verdict per Go file, keyed by the file's bytes, all either scanner reads of it, so " +
			"a run after an edit judges the files that moved and replays the rest (#mzcpwa1)",
		reason: "every Go file's generated marker is read as staticcheck reads it, the repository being the corpus",
	},
	{
		directory:           "internal/go_language/fact_resolver/hold_answers_callers",
		keyed:               true,
		skipsDotDirectories: true,
		judges:              []string{"**/*.go"},
		namesJudged:         []string{"**/*.go"},
		namesJudgedReason: "its walk reads every file whose name ends in .go and is no test's, and every other name " +
			"it lists and passes by. A directory it skips by name, testdata, node_modules or the compiler " +
			"submodule, decides only which Go files below it are read, which their names key; the submodule's " +
			"files are none of its walk's",
		// t.TempDir reads `GOTMPDIR`, and `TMPDIR` through os.TempDir when that is empty, so both are declared for any
		// test of its that makes a temporary directory
		// (TestAKeyedReaderWhoseTestsMakeATemporaryDirectoryDeclaresItsVariables).
		environment: []string{"GOTMPDIR", "PWD", "TMPDIR", "COHERE_TESTS_GO_CACHE"},
		reason:      "it holds that no Go file but a test calls the fact resolver's answer holder, which only every file shows",
	},
	{
		directory:           "internal/go_language/copied/every_copy",
		keyed:               true,
		skipsDotDirectories: true,
		judges:              []string{"**/*.go", "internal/go_language/copied/upstream_text/testdata/upstream/**"},
		namesJudged:         []string{"**/*.go", "internal/go_language/copied/upstream_text/testdata/upstream/**"},
		namesJudgedReason: "its walk acts on a file's name only by its extension, reading each .go file and passing " +
			"every other name by unread, and it reads the recorded tree only at the paths SHA256SUMS and the " +
			"copies' headers name; the directories it leaves unentered, node_modules, testdata and the TypeScript " +
			"submodule, decide only whether the Go files below them are read, which their paths key; the " +
			"submodule's files are none of its walk's",
		environment: []string{"GOTMPDIR", "PWD", "TMPDIR", "COHERE_TESTS_GO_CACHE"},
		verdictStore: "it keeps a verdict per Go file, a copy keyed by its bytes and the recorded text it names, so " +
			"a run after an edit holds only the copies that moved to their text and replays the rest (#hzckpge)",
		reason: "every Go file is read for the copy marker, and each marked copy is held to upstream's recorded text " +
			"outside its marked changes",
	},
	{
		directory: "internal/go_language/project/own_census",
		keyed:     true,
		judges: []string{"**/*.go", "**/go.mod", "**/go.work", "**/go.work.sum", "**/.gitignore",
			typescript_submodule.Path},
		namesJudged: []string{"**/*.go", "**/go.mod", "**/go.work", "**/go.work.sum", "**/.gitignore", "**/.git"},
		namesJudgedReason: "its walks, the census's of each module and go's start in the root for its targets, act " +
			"on a name only as go and git match it: a Go file it counts, a go.mod or `.git` it probes in every " +
			"directory, which make one a module of its own or a repository of its own, the go.work it and go read at " +
			"the root and the go.work.sum it judges, and the ignore file it reads in every directory it enters; " +
			"every other name each lists and passes by. A directory's name, testdata, vendor or a leading dot or " +
			"underscore, decides only whether the Go files below it are counted, which their paths key, and the " +
			"TypeScript submodule its gitlink, which the names part keeps",
		environment: []string{"CC", "CGO_ENABLED", "GOFLAGS", "GOTMPDIR", "PATH", "PWD", "COHERE_TESTS_GO_CACHE",
			"TMPDIR"},
		startsGo: "project.ReadPorts lists the toolchain's targets with go tool dist list -json, and the host's " +
			"cgo is decided from the toolchain's own default C compiler, read under its root",
		startsCc: "go_root.CgoEnabled looks the toolchain's default C compiler up on PATH, as go does, so the host " +
			"build is a cgo one only where a cc is found; it runs none, and the key holds the one it would find",
		startsGit: "project.ReadWorkspace at a go.work root lists the gitlinks with git ls-files --stage -z, reading " +
			"each one's path and mode and never its pin, which TestNoKeyedWholeTreeReaderReadsAGitlinksPin holds",
		gitArguments: [][]string{{"ls-files", "--stage", "-z"}},
		readsRepository: "project's census reads the tree as a run does, through internal/gitignore, which reads the " +
			"`.git` marker, the index's tracked paths, the config's object format and info/exclude",
		reason: "cohere's own census and the builds it needs: the census walks every directory, the TypeScript " +
			"submodule's copied tree among them, whose go.mod and `.git` markers it probes, so that gitlink is " +
			"judged by its commit; it reads each go.mod and go.work and every ignore file, and every Go file of " +
			"ours whole to choose the builds and show some build compiles it, under the host the toolchain and " +
			"`GOFLAGS` decide (#8epv594)",
	},
	{
		directory: "internal/go_language/load",
		keyed:     true,
		judges: []string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum", "Cohere.jsonc",
			"**/.gitignore", typescript_submodule.Path},
		judgesBuildLineKinds: true,
		judgesGoHeaders:      []string{"**/*.go"},
		namesJudged: slices.Concat([]string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum",
			"**/vendor", "**/vendor/modules.txt", "Cohere.jsonc", "**/.gitignore"},
			everyFileEndingIn(buildSourceSuffixes)),
		namesJudgedReason: "its walks, the lister's, go/build's reads of each directory, the census's and go's walk " +
			"of ./..., act on a name only as go/build and go match it: a Go file, a kind go/build reads a build line " +
			"of or lists by name, a .syso among them (buildSourceSuffixes), a module file, a `vendor` directory, " +
			"whose presence beside a go.mod puts go in vendor mode and which its lister stats at each module's root, " +
			"a vendored build's modules.txt, and the ignore files and Cohere.jsonc it reads, the kinds its header " +
			"differential copies by content (copiedContents); every other name each lists and passes by, as go/build " +
			"does. A directory's name, testdata or a leading dot or underscore, decides only whether the Go files " +
			"below it are read, which their names key. A file of any name below a package that embeds is keyed by " +
			"content and so by its path through its go child's reads (goChildReads), and a submodule's through its " +
			"gitlink, which the names part keeps",
		environment: []string{"COHERE_TEST_POOL_NESTED", tree_tests.Gate, "GOTMPDIR", "PATH", "PWD",
			"TMPDIR", "COHERE_TESTS_GO_CACHE"},
		// Its tree tests are the ones that reach cohere's root through coheresRoot, which skips each unless the gate is
		// 1, and its guard holds that set to the list (#unexpl1): its other tests, a 75 s fixture among them, run in
		// Tests under go's own key and replay as any package's do.
		gate:       tree_tests.Gate,
		gatedTests: tree_tests.Names,
		startsGo: "its tree tests run go list and go env over cohere's workspace, and its -race run's tests " +
			"over their fixtures, and hold the in-process lister to go's answer",
		startsCc: "its cgo fixtures compile C through go, and its -race doubt turns on cgo; the key stands on cc, " +
			"the SDK and the CGO_ settings, since the headers cc reads are the child's and no test log shows them",
		startsGit: "project.ReadWorkspace at a go.work root lists the gitlinks with git ls-files --stage -z, reading " +
			"each one's path and mode and never its pin, which TestNoKeyedWholeTreeReaderReadsAGitlinksPin holds",
		gitArguments: [][]string{{"ls-files", "--stage", "-z"}},
		readsRepository: "project's census reads the tree as a run does, through internal/gitignore, which reads the " +
			"`.git` marker, the index's tracked paths, the config's object format and info/exclude",
		raceTree: "under -race its tests reach no file of cohere's tree: coheresRoot, the one way load's tests reach " +
			"it (TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders), fails the test under the race build " +
			"tag, and the two lister tests that read the tree in its plain run read the toolchain's src and cmd " +
			"there, so each go child it starts runs outside the tree too, which the go witness holds. Its gate is " +
			"unset there, which changes nothing: coheresRoot fails a test under -race before it reads the gate, and " +
			"the two lister tests return before coheresRoot",
		verdictStore: "its header differential keeps a verdict per Go file, and its two lister tests one per " +
			"directory, so a run after an edit judges the files and directories that moved and replays the rest",
		reason: "its tree tests (tree_tests.Names) hold the in-process lister and the census over cohere's own " +
			"workspace, as a run reads them: every directory's entries by name and type, the header of every file " +
			"go/build reads one of, every file of a " +
			"kind go/build reads a build line of, cgo's sources and assembly among them, the module files, " +
			"Cohere.jsonc and every ignore file, the census's walk, and the TypeScript submodule go.work uses, by " +
			"its gitlink's commit. The embedded files in_process_embed.go stats by name and type " +
			"are each below a package that embeds, so its go child's reads key them by content (goChildReads) " +
			"(#tbhxvrw). Its tests and its go child read a Go file only for its go/build header, which the " +
			"truncation differential holds, so a body edit leaves it skipped (#11p0bcc)",
	},
	{
		directory: "internal/go_language/check",
		keyed:     true,
		judges: []string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum",
			typescript_submodule.Path},
		judgesBuildLineKinds: true,
		environment: []string{"COHERE_TEST_POOL_NESTED", check_tree_tests.Gate, "GOTMPDIR", "PATH", "PWD", "TMPDIR",
			"COHERE_TESTS_GO_CACHE"},
		// Its one tree test reaches cohere's root through coheresRoot, which skips it unless the gate is 1, and its
		// guard holds that set to the list (#y9x94tc): check's other tests, minutes of them, run in Tests under go's
		// own key, which then holds no file at the root, and replay as any package's do.
		gate:       check_tree_tests.Gate,
		gatedTests: check_tree_tests.Names,
		startsGo: "its tree test loads ecmascript/reference through cohere's workspace with load.Packages, which " +
			"runs go env and go list there, and its -race run's tests load fixtures, some in place, through go list",
		reason: "its tree test (check's tree_tests.Names) loads a package of cohere's own workspace with types, a " +
			"shim's caller of the TypeScript fork, as the sampled pass's gate builds it (#d047gwa). It judges Go " +
			"source by content, every Go file of the tree, since the load parses whole the package and every " +
			"dependency of ours it reaches and lists every directory go.work uses; the module files, each go.mod, " +
			"go.sum, go.work and go.work.sum; every file of a kind go/build reads a build line of; and the " +
			"TypeScript submodule the workspace uses, by its gitlink's commit. It reads no ignore file, no " +
			"Cohere.jsonc and no repository, and starts no git or cc. The embedded files the load stats by name are " +
			"each below a package that embeds, so its go child's reads key them (goChildReads). Its -race run, with " +
			"the gate unset, reads no root and judges less: its fixtures, Go files of check's testdata and " +
			"build_dependence's, and the module files of those fixtures, all within the plain run's judges. It is " +
			"no raceTree, since some of those tests start go in a fixture inside the tree, which the go witness " +
			"refuses",
	},
	{
		directory: "internal/format/estree/value_gate",
		keyed:     true,
		judges: []string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum",
			typescript_submodule.Path},
		judgesBuildLineKinds: true,
		environment: []string{"COHERE_TEST_POOL_NESTED", value_gate_tree_tests.Gate, "GOTMPDIR", "PATH", "PWD",
			"TMPDIR", "COHERE_TESTS_GO_CACHE"},
		// Its one tree test reaches internal/format through formatDirectory, which skips it unless the gate is 1, and
		// its guard holds that set to the list (#y9x94tc): its planted fixture's test runs in Tests from a copy.
		gate:       value_gate_tree_tests.Gate,
		gatedTests: value_gate_tree_tests.Names,
		startsGo: "its tree test loads internal/format's ./... with load.Packages, which runs go env and go list " +
			"through cohere's workspace",
		reason: "its tree test (value_gate's tree_tests.Names) loads every package of internal/format with its tests " +
			"and types, to hold that no estree Value is converted to an empty interface, and the load lists every " +
			"directory of cohere's workspace to name what ./... could reach (#0zdyk51). It judges Go source by " +
			"content, every Go file of the tree, since the load parses whole each package it reaches; the module " +
			"files, each go.mod, go.sum, go.work and go.work.sum; every file of a kind go/build reads a build line " +
			"of; and the TypeScript submodule the workspace uses, by its gitlink's commit. It reads no ignore file, " +
			"no Cohere.jsonc and no repository, and starts no git or cc. The embedded files the load stats by name " +
			"are each below a package that embeds, so its go child's reads key them (goChildReads)",
	},
	{
		directory:            "internal/go_language/rules_reach_repository",
		keyed:                true,
		judges:               []string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum"},
		judgesBuildLineKinds: true,
		environment: []string{"COHERE_TEST_POOL_NESTED", rules_reach_tree_tests.Gate, "GOTMPDIR", "PATH", "PWD",
			"TMPDIR", "COHERE_TESTS_GO_CACHE"},
		// Its one tree test reaches cohere's root through coheresRoot, which skips it unless the gate is 1, and its
		// guard holds that set to the list (#y9x94tc): its other tests, the fact resolver's askers among them, read
		// only files inside the module, the go_language directory's and their own fixtures from a copy, and replay.
		gate:       rules_reach_tree_tests.Gate,
		gatedTests: rules_reach_tree_tests.Names,
		startsGo: "its tree test loads the rules' reach with types from the module root with load.PackagesCached, " +
			"which runs go env and go list there with GOWORK=off",
		reason: "its tree test (rules_reach_repository's tree_tests.Names) guards which packages a rule's run " +
			"reaches write package state from a function, so it parses every non-test Go file of the go_language " +
			"directory and loads the rules' reach with types from the module root, whose load walks each directory " +
			"of the repository (#zychpb8). It judges Go source by content, every Go file of the tree; the module " +
			"files, each go.mod, go.sum, go.work and go.work.sum, since the load reads the root's go.mod and go.sum " +
			"and finds no go.work with GOWORK=off; and every file of a kind go/build reads a build line of. It reads " +
			"no submodule, no ignore file, no Cohere.jsonc and no repository, and starts no git or cc",
	},
	{
		directory: "internal/testing/guard",
		keyed:     true,
		judges: []string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum",
			typescript_submodule.Path},
		statedByName: []string{typescript_submodule.Path},
		namesJudged: slices.Concat([]string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum",
			"**/vendor", "**/vendor/modules.txt", "modules/*", "libraries/typescript_shim", "**/*.ts", "**/*.tsx",
			"**/*.mts", "**/*.cts"}, everyFileEndingIn(buildSourceSuffixes)),
		namesJudgedReason: "its walks, its own of the module's Go files, the shelf's, the TypeScript fixtures' and " +
			"go list's of the module's packages, through build_inputs and go_types, act on a name only as one of " +
			"these: a Go file, a module file, a kind go/build lists by name, a .syso among them " +
			"(buildSourceSuffixes), a `vendor` directory and its modules.txt, each entry of the modules shelf, " +
			"which the shelf guard lists to hold that each holds a go.mod, the TypeScript shims it stats by name, " +
			"and a TypeScript file, whose path TestEveryTypeScriptFixtureIsUnderANamedRoot holds under a named " +
			"root, by the extensions it passes typescript_fixtures.Under, which folds their case; every other name " +
			"each lists and passes by. A directory's name, testdata, node_modules, dist, a leading dot or " +
			"underscore, decides only whether the judged files below it are read, which their names key. A file " +
			"of any name below a package that embeds is keyed by content and so by its path through its go " +
			"child's reads (goChildReads), and the submodule through its gitlink, which the names part keeps",
		environment: []string{"PWD", "TMPDIR", "GOTMPDIR", "PATH", "GOFLAGS", "GOOS", "GOARCH", "GOAMD64", "GOARM64",
			"GOEXPERIMENT", "GOTOOLCHAIN", "GOWORK", "CGO_ENABLED", "COHERE_LISTED_DIRECTORIES_CHILD",
			"COHERE_TESTS_GO_CACHE", "COHERE_GUARD_OVERLAY"},
		startsGo: "its guards run go list and go build to read what the module's packages and binaries link",
		reason: "source guards over the whole module, each reading the Go files and module files it guards, and the " +
			"packages it loads in its own process through go.work, the TypeScript submodule's among them, which its " +
			"gitlink keys (#a7n5308)",
	},
	{
		directory: "internal/testing/guard/file_size",
		reason: "the size guard (#ch4b1dj) reads the size of every file the repository holds, since any data file " +
			"past 50 KB must be listed with its ceiling, and reads the contents of every test file past 2,000 lines " +
			"and of every file past 50 KB to tell a hand-written one. That is the whole tree's sizes, which a key " +
			"by what it judges would hold only by holding every file, so it stays in Tests under go's own key, " +
			"which holds every file it stats, and a walk of the tree takes it seconds",
	},
	{
		directory: "internal/release/cross_compile/windows_tests",
		keyed:     true,
		judges:    []string{"**"},
		// `TMPDIR` is read by its tests' t.TempDir when `GOTMPDIR` is empty, as on a run with no runner setting it.
		environment: []string{"PWD", "GOTMPDIR", "TMPDIR", "PATH", "GOFLAGS", "GOOS", "GOARCH", "GOAMD64", "GOARM64",
			"GOEXPERIMENT", "GOTOOLCHAIN", "GOWORK", "CGO_ENABLED", "COHERE_TESTS_GO_CACHE"},
		startsGo: "its test runs go list over the module to hold its walk to go's packages for windows, go env for " +
			"the toolchain its verdicts turn on, and the module's type-check for windows, which loads through go list",
		verdictStore: "it keeps a verdict per package directory, keyed by everything in it and in each directory it " +
			"imports, so a run after an edit type-checks only the packages the edit reaches (#hrk1t4h)",
		reason: "every package of the module is type-checked for windows with its tests, each keyed by every file of " +
			"its package directory and of the directories it imports, so every path of the tree is judged by content",
	},
	{
		directory:           "internal/testing/guard/environment_variables",
		keyed:               true,
		skipsDotDirectories: true,
		skipsDirectories:    source_extensions.LeftOut,
		judges:              []string{"go.mod"},
		judgesExtensions:    source_extensions.Extensions,
		namesJudged:         append(everyFileEndingIn(source_extensions.Extensions), "**/go.mod"),
		namesJudgedReason: "its walks act on a name only by its kind, source_extensions.Extensions, the list its " +
			"key judges by content: the walk for mentions reads every file of those kinds, the walk for test files " +
			"reads each _test.go and the Go files beside it, and repository.Root opens the go.mod of each " +
			"directory from the package's up to the root, so a go.mod's arrival on that line is keyed, and one " +
			"elsewhere costs a rerun; every other name each lists and passes by. A directory's name, testdata, " +
			"node_modules or a leading dot, decides only whether the judged files below it are read, which their " +
			"names key, and the TypeScript submodule's through its gitlink, which the names part keeps",
		// t.TempDir reads `GOTMPDIR`, and `TMPDIR` through os.TempDir when that is empty, so both are declared for any
		// test of its that makes a temporary directory
		// (TestAKeyedReaderWhoseTestsMakeATemporaryDirectoryDeclaresItsVariables).
		environment: []string{"GOTMPDIR", "PWD", "TMPDIR", "COHERE_TESTS_GO_CACHE"},
		reason: "every `COHERE_` variable a test sets must be read by a source of ours, so every Go file and every " +
			"script, Swift file and editor extension its walk reads is the corpus: its walk reads the kinds " +
			"source_extensions.Extensions lists and its key judges that list, so a kind the walk comes to read is " +
			"one its key holds, and a read no part judges is refused by the proof (#a7n5308, #t46aak9)",
	},
}

// everyFileEndingIn is a pattern for each of suffixes, matching a file that ends in it at any depth.
func everyFileEndingIn(suffixes []string) []string {
	patterns := make([]string, 0, len(suffixes))
	for _, suffix := range suffixes {
		patterns = append(patterns, "**/*"+suffix)
	}
	return patterns
}

// judgedBy is the first of reader's judges that matches entryPath, a slash-separated path from the repository's root,
// or for a reader that judges the build line kinds or extensions the pattern of entryPath's kind among them, `**/*`
// and its extension, and whether one does: a path whose content its test reads as it runs. A path below a directory
// its walks never enter (belowSkipped) is judged by none, since its test never reads it.
func (reader wholeTreeReader) judgedBy(entryPath string) (string, bool) {
	if reader.belowSkipped(entryPath) {
		return "", false
	}
	for _, pattern := range reader.judges {
		if matchesTreePattern(pattern, entryPath) {
			return pattern, true
		}
	}
	// go/build takes a file's kind from its name's last dot on, as path.Ext does, and tells `.S` from `.s`, and so does
	// a walk that reads a kind by filepath.Ext.
	extension := path.Ext(entryPath)
	if (reader.judgesBuildLineKinds && slices.Contains(build.BuildLineExtensions, extension)) ||
		slices.Contains(reader.judgesExtensions, extension) {
		return "**/*" + extension, true
	}
	return "", false
}

// goHeaderJudgedBy is the first of reader's judgesGoHeaders that matches entryPath, a slash-separated path from the
// repository's root, and whether one does: a Go file its test and its go child read only for its go/build header. A
// path with a `testdata` segment is never one, since tests read their fixtures whole, nor is one in the reader's own
// directory or below it (#7b9japd).
func (reader wholeTreeReader) goHeaderJudgedBy(entryPath string) (string, bool) {
	if !strings.HasSuffix(entryPath, ".go") || slices.Contains(strings.Split(entryPath, "/"), "testdata") {
		return "", false
	}
	// The reader's own sources are its test binary's, but cmd/go keys a link by each dependency's content ID, which an
	// edit to a comment, or within a line, doesn't move: keyed whole, such an edit still reruns a test that reads them.
	if entryPath == reader.directory || strings.HasPrefix(entryPath, reader.directory+"/") {
		return "", false
	}
	for _, pattern := range reader.judgesGoHeaders {
		if matchesTreePattern(pattern, entryPath) {
			return pattern, true
		}
	}
	return "", false
}
