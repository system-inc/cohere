// Package whole_tree_readers is steward's list of the test packages that read cohere's whole tree (Readers), what each
// declares of its reads, and the guards that hold the code each keyed one links. It sits apart from steward's own
// package so the guards, which read every package a keyed reader links, the rules among them, run in a test binary of
// their own: in steward's, an edit to any rule reran every steward test (#409q5yq). A name its comments give that it
// doesn't declare, wholeTreeKey or wholeTreeStage.plan among them, is steward's own, in command/steward.
package whole_tree_readers

import (
	"path"
	"regexp"
	"slices"
	"strings"

	estree_tree_tests "github.com/system-inc/cohere/internal/format/estree/tree_tests"
	value_gate_tree_tests "github.com/system-inc/cohere/internal/format/estree/value_gate/tree_tests"
	native_tree_tests "github.com/system-inc/cohere/internal/format/native/tree_tests"
	recorded_reads_tree_tests "github.com/system-inc/cohere/internal/go_language/check/recorded_reads/tree_tests"
	check_tree_tests "github.com/system-inc/cohere/internal/go_language/check/tree_tests"
	"github.com/system-inc/cohere/internal/go_language/load/build"
	"github.com/system-inc/cohere/internal/go_language/load/tree_tests"
	rules_reach_tree_tests "github.com/system-inc/cohere/internal/go_language/rules_reach_repository/tree_tests"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/guard/environment_variables/source_extensions"
	"github.com/system-inc/cohere/internal/testing/package_closure"
	"github.com/system-inc/cohere/internal/typescript_submodule"
	"github.com/system-inc/steward-go/source/gotest"
)

// Reader is a test package that reads cohere's whole tree on purpose (#best3w6, #zwaj870): a census that
// judges every Go file of the repository, which go's test cache can only key on every directory it lists, each
// entry's size, mode and modification time among it (cmd/go's hashOpen), so an edit to a script or a document reruns
// it. A reader that is keyed runs in the integrate job only when what it judges moved: steward keys it by the
// names and modes of every path in the tree, which a walk's listings judge, and the contents of the files it judges
// (wholeTreeKey), and holds the reads its test makes to that key whenever it runs (wholeTreeReadsOutside), since a key
// that misses a read is a green that can lie. A reader that is not keyed stays in Tests under go's own key, and says
// why.
type Reader struct {
	// Directory is the test package's directory, slash separated from the repository's root.
	Directory string
	// Keyed is whether the integrate job keys it by what it judges; false keeps it in Tests under go's own key.
	Keyed bool
	// Judges are the paths whose contents its test reads as it runs, each a pattern of slash-separated segments
	// path.Match reads, `**` standing for any number of them, and each matching some path of the tree. What its build
	// reads, an embedded file among it, the key holds through the test binary's hash (wholeTreeKey). A pattern that
	// matches a submodule's gitlink judges the submodule whole, by the commit its gitlink pins.
	Judges []string
	// JudgesBuildLineKinds is whether it judges, by content, every file whose extension go/build reads a `//go:build`
	// line of (build.BuildLineExtensions), each kind only when the tree holds one, as judges' patterns judge theirs.
	// The kinds come from go/build's own switch, which a test of load/build holds the list to, so none can be
	// mistyped, and a kind the tree holds no file of names nothing a reader could read: unlike a judges pattern, one
	// matching no path is no error (wholeTreeKey).
	JudgesBuildLineKinds bool
	// JudgesExtensions are the kinds of file, each an extension with its leading dot, whose every file it judges by
	// content, `**/*` and the extension, each kind only when the tree holds one, as JudgesBuildLineKinds judges
	// go/build's (#t46aak9). It is the list its walk reads by, imported from where the walk reads it, so the walk and
	// its key read one list and can't drift; and a kind the tree holds no file of names nothing its walk could read, so
	// unlike a judges pattern, one matching no path is no error (wholeTreeKey).
	JudgesExtensions []string
	// JudgesGoHeaders are the Go files, patterns as judges' are, that its test, and its go child, read only for their
	// go/build header (#11p0bcc), so its key holds each one's header span, less the comments and spaces skipped after
	// its last import but for the error the header's parse reports there (build.HeaderKeyed, #24pasb6), and
	// build.HeaderSpanVersion instead of its whole content, and an edit to a function's body, or to a comment below
	// the imports, leaves the key. For the go child this stands on go list reading a Go file through cmd/go's own copy
	// of readGoInfo, which load's truncation differential holds to ours. A Go file under a `testdata` segment is always
	// keyed whole, since tests read their fixtures whole, and so is one in the reader's own directory or below it,
	// since a comment-only edit there leaves its test binary byte-identical and a test of its own sources would read
	// it unkeyed (#7b9japd). Each pattern must match some Go file the key holds by its header.
	JudgesGoHeaders []string
	// StatedByName are the paths, patterns as judges' are, whose stat the names part covers: a test that asks only
	// whether one exists and of what kind, never its size or time, which the reader's reason says, since a test log
	// can't show which fields a stat's reader used. Never a default: a stat of any other file is judged by content.
	StatedByName []string
	// Environment is every variable its test reads, each keyed by its value: `PWD` by the package's directory, `TMPDIR`
	// and `GOTMPDIR` by the temporary root the wrapper makes, `PATH` by what the wrapper sets it to, and any other by
	// the value the build of the readers found in the environment the run will have (wholeTreeGo).
	Environment []string
	// StartsGo is why its test starts go, empty when it starts no child. Then the wrapper's `PATH` is the `bin` of the
	// toolchain that built its keyed binary and nothing else, its key holds that go's root, settings and `GO` and
	// `CGO_` variables, and its test may read under that go's root, its build cache, and the module versions a go.sum
	// it judges pins (wholeTreeOutside). What the go child reads in the tree, which no test log shows, its key holds by
	// construction (goChildReads): the one place a key stands on our reading of go rather than on what a log proves.
	StartsGo string
	// GoChildPackages are the packages the go child of a reader that starts go starts from, each as go takes it,
	// `./internal/text` or `./internal/text/...` (#xc18hvv), none for one whose go child may read any package. Then its
	// key holds, of what go reads in the tree, those packages' files, tests included, those of every package of ours
	// they import, to the end (package_closure), and every module file, so an edit to any other package replays it. The
	// closure is read afresh from each tree, so an import added inside it, or a package that arrives under a `/...`,
	// moves the key by itself. A tree holding a symbolic link gives such a reader no key, since the key would hold a
	// linked file by its name alone. No test log shows what a go child reads, so what the declaration leaves out must
	// be shown: the reader's package holds a gated test that holds the closure of these to go list's own answer for
	// what its go child compiles, and what else its go child or any child of its test reads in the tree, its test opens
	// too, for the read proof to refuse what the key doesn't hold.
	GoChildPackages []string
	// StartsCc is why its go child runs cc, empty when it runs none (#tbhxvrw): cgo fixtures that compile C. Only a
	// reader that starts go may say it, since cc runs as go's child under go's `CGO_` settings, which the go part keys.
	// Then the wrapper's `PATH` adds a directory of the job's own holding one script, named as `go env CC` answers,
	// that runs the cc the build of the readers found (wholeTreeCc), and its key holds that cc's real path, the sha256
	// of its bytes, the script, and on darwin the developer directory and the SDK's version. The headers cc reads are
	// its own and the SDK's, which no test log shows, so the key stands on cc, the SDK and the `CGO_` settings there,
	// and the reader's reason says so.
	StartsCc string
	// StartsGit is why its test starts git, empty when it starts none (#tbhxvrw). Then the wrapper's `PATH` adds a
	// directory of the job's own holding one script, git, that runs the git the build of the readers found
	// (wholeTreeGit) with its system and user configuration sealed, after go's `bin` when it starts go too, and only as
	// GitArguments allow; its key holds that git's real path, its `git --version`, its digest and the script; and its
	// test may stat that script, as finding it on `PATH` does. What git reads, the copied worktree's index and `.git`,
	// no test log shows, and the key stands on it only because project.ReadWorkspace reads each gitlink's path and mode
	// and never its pin (project.Gitlink.Pin, the commit), which TestNoKeyedWholeTreeReaderReadsAGitlinksPin holds, and
	// its script runs no git but `ls-files --stage -z` (GitArguments). A skip is decided only over a copied tree that
	// is its `HEAD` alone (wholeTreeStage.plan), so its index lists each gitlink at the path and mode `HEAD`'s
	// tree does, and the names part holds every path of that tree by its mode, a gitlink's 160000 among them
	// (wholeTreeKey). The names part holds no object. A gitlink's commit is in the contents part when the reader judges
	// that gitlink, and for a reader that starts go always, since its go child reads a submodule's modules through
	// go.work and the key holds every gitlink's commit for it (#a7n5308). So for a reader that starts git and also go,
	// a pin its test read would be keyed; for one that starts git without go and judges no gitlink, it would not, and
	// the Pin guard and the script's allowlist are what keep its key whole.
	StartsGit string
	// ReadsRepository is why its test reads the copied tree's repository through internal/gitignore, empty when it
	// reads none (#tbhxvrw). Then its key holds the content of the repository's config and info/exclude, and its proof
	// vouches exactly the reads gitignore makes there and refuses every other (whole_tree_repository.go).
	ReadsRepository string
	// GitArguments are the git invocations a reader that starts git may make, each the exact arguments after git,
	// which project.gitOutput passes as it lists a worktree's gitlinks: `ls-files --stage -z`, run in the worktree,
	// with no -C and no pathspec. Its git script refuses every other (wholeTreeGit.script), since `rev-parse HEAD`,
	// `ls-tree` or `log` answer from objects and refs no part of the key holds, and a reader that starts git and
	// allows none gets no key.
	GitArguments [][]string
	// RaceTree is why its -race run reads no file of the tree but RaceJudges, empty when its -race run reads as its
	// plain one does (#8036dsv). Then that run is keyed by ForRace's reader: its contents part holds RaceJudges alone
	// and no Go file by its header, and its go child is held to read nothing of the tree, so a header edit anywhere
	// leaves the -race key, and the read proof refuses any other read of the tree that run makes. The reason says what
	// holds the test to it, since the go child's reads are the one part no log shows.
	RaceTree string
	// RaceJudges are the paths, patterns as judges' are, whose contents its -race run reads, for a reader with RaceTree
	// set; none when that run reads no file of the tree at all.
	RaceJudges []string
	// RacedApart is set on ForRace's reader alone, the one its -race run is keyed, run and proven as when RaceTree is
	// set: its go child is then held out of the tree by a witness on its `PATH` (wholeTreeGoOutside), whose script its
	// key holds, and its git by its own script (gitHeldOutOfTree), and its key and proof read no go child's reads in
	// the tree (raceChildReads). Its names part holds the
	// paths RaceJudges match and no other (NameUnkeyed), so a file added elsewhere leaves its key (#5ym5e6a), and what
	// makes that safe is its proof, which refuses it every read of the tree those paths don't answer, a directory's
	// listing and a path that isn't there among them (ApartReadKeyed).
	RacedApart bool
	// VerdictStore is why its test keeps per-file verdicts in the job's verdict store (internal/testing/verdict_store),
	// empty when it keeps none (#8036dsv). Then the wrapper hands it its own folder of the store, named by every input
	// of its key but the tree's files (readerVerdictStore), to read verdicts from, and a pending folder to write them
	// to, which the job keeps only once its proof has passed (keepWholeTreeVerdicts). Its key holds that it keeps
	// verdicts and never where or what the store holds, since a verdict replayed from it is one its test judged under
	// the same key's inputs and the same content, and a fresh store judges as no store does; and its read proof vouches
	// the two variables' reads and, in the store, only its own folder's files of its own binary (verdictsVouched).
	VerdictStore string
	// SkipsDotDirectories is whether every walk its test makes leaves out each directory below the root whose name
	// starts with a dot, at any depth, entering none, as each walk's own rule says (#wk51swm). Then its key holds no
	// path below one, in the names part or the contents part, so a change only there, as to `.github`, replays it; a
	// dot directory's own name and mode stay in the names part, since its parent's listing, which the walk reads,
	// shows them. The declaration is proven, never trusted: the read proof refuses any read of a dot directory or
	// below one (treeReadUnvouched), so a walk that comes to enter one refuses the job that runs it, and the reader's
	// package holds TestItsWalkEntersNoDotDirectory, which plants files in dot directories and shows its walk passes
	// them by (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy).
	SkipsDotDirectories bool
	// SkipsDirectories are directories, each a slash path from the repository's root, that every walk its test makes
	// leaves out by name, entering none, as each walk's own rule says (#sh1e777). Then its key holds no path below one,
	// in the names part or the contents part, so a change only there replays it; each one's own name and mode stay in
	// the names part as JudgedNames keeps any other, since its parent's listing, which the walk reads, shows them. The
	// declaration is proven, never trusted, as SkipsDotDirectories' is: the read proof refuses any read of one or
	// below it (treeReadUnvouched), and the reader's package holds TestItsWalkEntersNoSkippedDirectory, which plants a
	// file in each and shows its walk passes them by (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy).
	SkipsDirectories []string
	// NamesJudged are the paths, patterns as judges' are, whose names its walks act on, for a reader whose walks list
	// every directory they enter and pass by each other name unread (#83fbr26). Then its names part holds only the
	// paths matching one, each symbolic link and gitlink, since a walk can reach judged files through either and its
	// name says nothing of what is behind it, the paths StatedByName names, and every directory holding one of those at
	// any depth (JudgedNames, gotest.NamesJudged.Keyed), so a folder of Markdown alone moves nothing and a new folder
	// holding a Go file moves it. None declared keeps every path. A pattern matching no path is no error, unlike a
	// judges pattern: a name the tree doesn't hold yet is one whose arrival the key must still see. A file the reader
	// judges by content is in the contents part by its path whatever these say. The read proof can't show a listing
	// narrow, since a walk lists everything it enters, so the reader's package holds TestItsWalkPassesByUnjudgedNames,
	// which plants a folder of names these don't match and shows its answer is the same with and without it, and that
	// each of its judgedControls moves it, and steward holds the declaration to that test
	// (gotest.NamesJudged.Unproven, TestEveryWholeTreeReaderIsATestPackageThatSaysWhy); and the proof vouches for an
	// absence only of a path its key would hold were it to arrive (absenceKeyed).
	NamesJudged []string
	// NamesJudgedReason is why its walks act on no name but NamesJudged, which a reader declaring them must say.
	NamesJudgedReason string
	// Gate is the variable a keyed reader's tests that read the tree skip without, empty for a reader that has none
	// (#unexpl1). A gated reader's package stays in Tests, run there with its gate unset under go's own key, so its
	// tests that read nothing of the tree replay as any package's do, and its Tests log must read no root, by a stat
	// or an open (wholeTreeWalkersUnlisted). Its keyed run sets the gate to 1 and runs GatedTests alone
	// (wholeTreeWrapper), and each must pass by name there (gatedTestsUnpassed). Its key holds both through its runner
	// (wholeTreeRunnerOf), and the gate's value through environment, which must name it. Its -race run runs with the
	// gate unset, as its plain one in Tests does. A gated reader that fails closed into Tests runs there with its gate
	// at 1 for that job (testsGatesOpened), so its tree tests still run, and is held as any listed reader is.
	Gate string
	// GatedTests are the exact names of the top-level tests a gated reader's keyed run runs, anchored, and holds to
	// pass by name: every test of its package that reads the tree, and none that doesn't.
	GatedTests []string
	// Reason is why it reads the whole tree, and for a reader that is not keyed, why it stays in Tests.
	Reason string
}

// BelowSkipped reports whether entryPath, a slash-separated path from the repository's root, lies below a directory
// reader's walks never enter: one of SkipsDirectories, or for a reader that skips dot directories, a path with a
// segment before its last that starts with a dot.
func (reader Reader) BelowSkipped(entryPath string) bool {
	if slices.ContainsFunc(reader.SkipsDirectories, func(directory string) bool {
		return strings.HasPrefix(entryPath, directory+"/")
	}) {
		return true
	}
	if !reader.SkipsDotDirectories {
		return false
	}
	segments := strings.Split(entryPath, "/")
	return slices.ContainsFunc(segments[:len(segments)-1], func(segment string) bool {
		return strings.HasPrefix(segment, ".")
	})
}

// JudgedNames is reader's declaration of the names its walks act on as steward-go reads one: NamesJudged, the paths
// StatedByName names, which its names part keeps beside them, and NamesJudgedReason. Its names part (wholeTreeKey),
// the absences its proof vouches for (absenceKeyed) and the tests that prove it
// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy) each read it there. A tree is copied onto a case-insensitive
// volume, the default on Apple's file system, where a stat of `go.mod` finds `Go.mod` and go's own walk acts on it
// as on go.mod, so a name is matched with its ASCII letters folded, and one holding any other character, which
// steward-go doesn't fold as the volume does, is kept whatever NamesJudged says: keeping it costs a rerun, never a
// stale pass.
func (reader Reader) JudgedNames() gotest.NamesJudged {
	return gotest.NamesJudged{
		Patterns:     reader.NamesJudged,
		StatedByName: reader.StatedByName,
		Reason:       reader.NamesJudgedReason,
	}
}

// GatedRun is the -test.run pattern a gated reader's keyed run runs GatedTests by: each name exactly, anchored.
func (reader Reader) GatedRun() string {
	quoted := []string{}
	for _, name := range reader.GatedTests {
		quoted = append(quoted, regexp.QuoteMeta(name))
	}
	return "^(" + strings.Join(quoted, "|") + ")$"
}

// GatesShared is each gate two or more readers of readers name, sorted, empty when each names its own: the Tests run
// opens a gate for a gated reader that failed closed (testsGatesOpened), which would open it for a keyed reader that
// shares it too, whose Tests run would then read the tree.
func GatesShared(readers []Reader) []string {
	named := map[string]int{}
	for _, reader := range readers {
		if reader.Gate != "" {
			named[reader.Gate]++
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

// GateMisdeclared is why reader's gate can't be kept, empty when it can or it has none: a gate with no GatedTests
// runs nothing apart, GatedTests with no gate are run by nothing, a gate that isn't a `COHERE_` variable's name could
// be one the shell, go or steward sets (gateName), a `COHERE_` variable steward sets itself (gateSetElsewhere) is never
// the gate's own, and a gate its environment doesn't name is a variable its key doesn't hold. A keyed reader that says
// one stays in Tests (wholeTreeStage.plan), and cohere's own test refuses it in the list
// (TestEveryGatedWholeTreeReaderDeclaresItsGateWhole).
func (reader Reader) GateMisdeclared() string {
	switch {
	case reader.Gate != "" && len(reader.GatedTests) == 0:
		return "its gate " + reader.Gate + " names no gatedTests, so its keyed run would run nothing"
	case reader.Gate == "" && len(reader.GatedTests) > 0:
		return "it names gatedTests and no gate, so nothing opens them"
	case reader.Gate != "" && !gateName.MatchString(reader.Gate):
		return "its gate " + reader.Gate + " is no COHERE_ variable (COHERE_[A-Z0-9_]+): a gate is a COHERE_ " +
			"variable, so no shell, go or steward variable can be one"
	case reader.Gate != "" && gateSetElsewhere(reader.Gate):
		return "its gate " + reader.Gate + " is a COHERE_VERDICT_ variable, which the wrapper sets and unsets for " +
			"its run, so its value would never be the gate's alone"
	case reader.Gate != "" && !slices.Contains(reader.Environment, reader.Gate):
		return "its gate " + reader.Gate + " isn't in its environment, so its key wouldn't hold the gate's value"
	}
	return ""
}

// NameUnkeyed reports whether reader's names part leaves out entryPath, a slash-separated path from the repository's
// root, whatever NamesJudged says: a path below a directory its walks never enter (BelowSkipped), or for a reader
// raced apart, a path RaceJudges don't match, since its proof refuses it any read whose answer that path could change
// (ApartReadKeyed). A path is matched as gotest.NamesJudged matches one, its ASCII letters folded and one holding any
// other character kept: on a case-insensitive volume, macOS's default, a file at `Testdata/new` lands in `testdata`,
// whose listing the race reads.
func (reader Reader) NameUnkeyed(entryPath string) bool {
	if reader.BelowSkipped(entryPath) {
		return true
	}
	if !reader.RacedApart {
		return false
	}
	// No RaceJudges vouch for no read, so no name could change one; NamesJudged reads no patterns as every name.
	if len(reader.Judges) == 0 {
		return true
	}
	return !gotest.NamesJudged{Patterns: reader.Judges}.AbsenceKeyed(entryPath)
}

// anyName is a name no pattern spells, which of the wildcards RaceJudges may hold, a whole `*` or `**` segment
// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), each matches as it matches every name (ApartReadKeyed).
const anyName = "a name no pattern spells"

// ApartReadKeyed reports whether the key of reader, raced apart, answers for a read of entryPath, a slash-separated
// path from the repository's root: a file, or a path that isn't there, that RaceJudges match, or, with directory set,
// a directory in which RaceJudges match any name at all, so whatever arrives in its listing moves the key. Its names
// part holds no other path, so a listing or an absence anywhere else could change and leave the key as it was.
func (reader Reader) ApartReadKeyed(entryPath string, directory bool) bool {
	asked := entryPath
	if directory {
		asked = path.Join(entryPath, anyName)
	}
	_, isJudged := reader.JudgedBy(asked)
	return isJudged
}

// ForRace is the reader its -race run is keyed and proven as: itself, or for a reader with RaceTree set, itself judging
// RaceJudges alone and no Go file by its header, so neither its key nor its proof stands on the tree's Go files, nor on
// the names of any path RaceJudges don't match (NameUnkeyed). It reads no repository there either, since the index
// lists every name of the tree.
func (reader Reader) ForRace() Reader {
	if reader.RaceTree == "" {
		return reader
	}
	raced := reader
	raced.Judges = reader.RaceJudges
	raced.JudgesBuildLineKinds = false
	raced.JudgesExtensions = nil
	raced.JudgesGoHeaders = nil
	raced.StatedByName = nil
	raced.NamesJudged = nil
	raced.NamesJudgedReason = ""
	raced.ReadsRepository = ""
	raced.RacedApart = true
	return raced
}

// Readers is every test package that walks cohere's tree from its root, which the integrate job holds to the
// tests' logs (wholeTreeWalkersUnlisted) and cohere's own test to the tree
// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy). Each keyed one reads `PWD` because filepath.Abs does, its
// walk's root being a path relative to the package's directory.
var Readers = []Reader{
	{
		Directory:   "internal/go_language/format/repository_corpus",
		Keyed:       true,
		Judges:      []string{"**/*.go", "**/go.work"},
		NamesJudged: []string{"**/*.go", "**/go.work"},
		NamesJudgedReason: "its walk reads every regular file whose name ends in .go, and the test stats go.work in " +
			"its own directory and each above it to find the root; every other name the walk lists and passes by. " +
			"A directory it skips by name, `.git`, node_modules or the compiler submodule, decides only which Go " +
			"files below it are read, which their names key; the submodule's files are none of its walk's",
		Environment: []string{"PWD", "COHERE_TESTS_GO_CACHE", "TMPDIR"},
		VerdictStore: "it keeps a verdict per Go file, keyed by its bytes alone, since gofmt and go/format.Source " +
			"read nothing else, so a run after an edit formats only the files that moved and replays the rest " +
			"(#ng6e9wr)",
		Reason: "the repository is gofmt's corpus: every Go file is formatted and held to go/format.Source, and the " +
			"workspace's go.work, with each directory's own go.work probed, decides how a file is read",
	},
	{
		Directory:           "internal/go_language/generated_markers_repository",
		Keyed:               true,
		SkipsDotDirectories: true,
		Judges:              []string{"**/*.go"},
		NamesJudged:         []string{"**/*.go"},
		NamesJudgedReason: "its walk acts on a file's name only by its extension, reading each .go file and passing " +
			"every other name by unread; the directories it leaves unentered, node_modules and the TypeScript " +
			"submodule, decide only whether the Go files below them are read, which their paths key; the " +
			"submodule's files are none of its walk's",
		Environment: []string{"GOTMPDIR", "PWD", "TMPDIR", "COHERE_TESTS_GO_CACHE"},
		VerdictStore: "it keeps a verdict per Go file, keyed by the file's bytes, all either scanner reads of it, so " +
			"a run after an edit judges the files that moved and replays the rest (#mzcpwa1)",
		Reason: "every Go file's generated marker is read as staticcheck reads it, the repository being the corpus",
	},
	{
		Directory:           "internal/go_language/fact_resolver/hold_answers_callers",
		Keyed:               true,
		SkipsDotDirectories: true,
		Judges:              []string{"**/*.go"},
		NamesJudged:         []string{"**/*.go"},
		NamesJudgedReason: "its walk reads every file whose name ends in .go and is no test's, and every other name " +
			"it lists and passes by. A directory it skips by name, testdata, node_modules or the compiler " +
			"submodule, decides only which Go files below it are read, which their names key; the submodule's " +
			"files are none of its walk's",
		// t.TempDir reads `GOTMPDIR`, and `TMPDIR` through os.TempDir when that is empty, so both are declared for any
		// test of its that makes a temporary directory
		// (TestAKeyedReaderWhoseTestsMakeATemporaryDirectoryDeclaresItsVariables).
		Environment: []string{"GOTMPDIR", "PWD", "TMPDIR", "COHERE_TESTS_GO_CACHE"},
		Reason:      "it holds that no Go file but a test calls the fact resolver's answer holder, which only every file shows",
	},
	{
		Directory:           "internal/go_language/copied/every_copy",
		Keyed:               true,
		SkipsDotDirectories: true,
		Judges:              []string{"**/*.go", "internal/go_language/copied/upstream_text/testdata/upstream/**"},
		NamesJudged:         []string{"**/*.go", "internal/go_language/copied/upstream_text/testdata/upstream/**"},
		NamesJudgedReason: "its walk acts on a file's name only by its extension, reading each .go file and passing " +
			"every other name by unread, and it reads the recorded tree only at the paths SHA256SUMS and the " +
			"copies' headers name; the directories it leaves unentered, node_modules, testdata and the TypeScript " +
			"submodule, decide only whether the Go files below them are read, which their paths key; the " +
			"submodule's files are none of its walk's",
		Environment: []string{"GOTMPDIR", "PWD", "TMPDIR", "COHERE_TESTS_GO_CACHE"},
		VerdictStore: "it keeps a verdict per Go file, a copy keyed by its bytes and the recorded text it names, so " +
			"a run after an edit holds only the copies that moved to their text and replays the rest (#hzckpge)",
		Reason: "every Go file is read for the copy marker, and each marked copy is held to upstream's recorded text " +
			"outside its marked changes",
	},
	{
		Directory: "internal/go_language/project/own_census",
		Keyed:     true,
		Judges: []string{"**/*.go", "**/go.mod", "**/go.work", "**/go.work.sum", "**/.gitignore",
			typescript_submodule.Path},
		NamesJudged: []string{"**/*.go", "**/go.mod", "**/go.work", "**/.gitignore", "**/.git"},
		NamesJudgedReason: "its walks, the census's of each module and go's start in the root for its targets, act " +
			"on a name only as go and git match it: a Go file it counts, a go.mod or `.git` it probes in every " +
			"directory, which make one a module of its own or a repository of its own, the go.work it and go read at " +
			"the root, and the ignore file it reads in every directory it enters; " +
			"every other name each lists and passes by. A directory's name, testdata, vendor or a leading dot or " +
			"underscore, decides only whether the Go files below it are counted, which their paths key, and the " +
			"TypeScript submodule its gitlink, which the names part keeps",
		Environment: []string{"CC", "CGO_ENABLED", "GOFLAGS", "GOTMPDIR", "PATH", "PWD", "COHERE_TESTS_GO_CACHE",
			"TMPDIR"},
		StartsGo: "project.ReadPorts lists the toolchain's targets with go tool dist list -json, and the host's " +
			"cgo is decided from the toolchain's own default C compiler, read under its root",
		StartsCc: "go_root.CgoEnabled looks the toolchain's default C compiler up on PATH, as go does, so the host " +
			"build is a cgo one only where a cc is found; it runs none, and the key holds the one it would find",
		StartsGit: "project.ReadWorkspace at a go.work root lists the gitlinks with git ls-files --stage -z, reading " +
			"each one's path and mode and never its pin, which TestNoKeyedWholeTreeReaderReadsAGitlinksPin holds",
		GitArguments: [][]string{{"ls-files", "--stage", "-z"}},
		ReadsRepository: "project's census reads the tree as a run does, through internal/gitignore, which reads the " +
			"`.git` marker, the index's tracked paths, the config's object format and info/exclude",
		Reason: "cohere's own census and the builds it needs: the census walks every directory, the TypeScript " +
			"submodule's copied tree among them, whose go.mod and `.git` markers it probes, so that gitlink is " +
			"judged by its commit; it reads each go.mod and go.work and every ignore file, and every Go file of " +
			"ours whole to choose the builds and show some build compiles it, under the host the toolchain and " +
			"`GOFLAGS` decide (#8epv594)",
	},
	{
		Directory: "internal/go_language/load",
		Keyed:     true,
		Judges: []string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum", "Cohere.*",
			"**/.gitignore", typescript_submodule.Path},
		JudgesBuildLineKinds: true,
		JudgesGoHeaders:      []string{"**/*.go"},
		NamesJudged: slices.Concat([]string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum",
			"**/vendor", "**/vendor/modules.txt", "Cohere.*", "**/.gitignore"},
			everyFileEndingIn(package_closure.BuildSourceSuffixes)),
		NamesJudgedReason: "its walks, the lister's, go/build's reads of each directory, the census's and go's walk " +
			"of ./..., act on a name only as go/build and go match it: a Go file, a kind go/build reads a build line " +
			"of or lists by name, a .syso among them (buildSourceSuffixes), a module file, a `vendor` directory, " +
			"whose presence beside a go.mod puts go in vendor mode and which its lister stats at each module's root, " +
			"a vendored build's modules.txt, and the ignore files and the root's settings file it reads, `Cohere.*`, " +
			"whichever of Cohere.jsonc and Cohere.ts it holds, the kinds its header differential copies by content " +
			"(copiedContents); every other name each lists and passes by, as go/build " +
			"does. A directory's name, testdata or a leading dot or underscore, decides only whether the Go files " +
			"below it are read, which their names key. A file of any name below a package that embeds is keyed by " +
			"content and so by its path through its go child's reads (goChildReads), and a submodule's through its " +
			"gitlink, which the names part keeps",
		Environment: []string{"COHERE_TEST_POOL_NESTED", tree_tests.Gate, "GOTMPDIR", "PATH", "PWD",
			"TMPDIR", "COHERE_TESTS_GO_CACHE"},
		// Its tree tests are the ones that reach cohere's root through coheresRoot, which skips each unless the gate is
		// 1, and its guard holds that set to the list (#unexpl1): its other tests, a 75 s fixture among them, run in
		// Tests under go's own key and replay as any package's do.
		Gate:       tree_tests.Gate,
		GatedTests: tree_tests.Names,
		StartsGo: "its tree tests run go list and go env over cohere's workspace, and its -race run's tests " +
			"over their fixtures, and hold the in-process lister to go's answer",
		StartsCc: "its cgo fixtures compile C through go, and its -race doubt turns on cgo; the key stands on cc, " +
			"the SDK and the CGO_ settings, since the headers cc reads are the child's and no test log shows them",
		StartsGit: "project.ReadWorkspace at a go.work root lists the gitlinks with git ls-files --stage -z, reading " +
			"each one's path and mode and never its pin, which TestNoKeyedWholeTreeReaderReadsAGitlinksPin holds",
		GitArguments: [][]string{{"ls-files", "--stage", "-z"}},
		ReadsRepository: "project's census reads the tree as a run does, through internal/gitignore, which reads the " +
			"`.git` marker, the index's tracked paths, the config's object format and info/exclude",
		RaceTree: "under -race its tests reach no file of cohere's tree: coheresRoot, the one way load's " +
			"tests reach it (TestEveryLoadTestReachesCoheresTreeOnlyThroughHeaderReaders), fails the test under " +
			"the race build tag, and the two lister tests that read the tree in its plain run read the " +
			"toolchain's src and cmd there, so each go child it starts runs outside the tree too, which the go " +
			"witness holds, and its one git lists a repository the test makes, which the git script holds. So it " +
			"lists no folder of the tree and asks after no name there, and its key holds none (NameUnkeyed). Its " +
			"gate is unset there, which changes nothing: coheresRoot fails a test under -race before it reads the " +
			"gate, and the two lister tests return before coheresRoot",
		VerdictStore: "its header differential keeps a verdict per Go file, and its two lister tests one per " +
			"directory, so a run after an edit judges the files and directories that moved and replays the rest",
		Reason: "its tree tests (tree_tests.Names) hold the in-process lister and the census over cohere's own " +
			"workspace, as a run reads them: every directory's entries by name and type, the header of every file " +
			"go/build reads one of, every file of a " +
			"kind go/build reads a build line of, cgo's sources and assembly among them, the module files, " +
			"the root's settings file and every ignore file, the census's walk, and the TypeScript submodule " +
			"go.work uses, by its gitlink's commit. The embedded files in_process_embed.go stats by name and type " +
			"are each below a package that embeds, so its go child's reads key them by content (goChildReads) " +
			"(#tbhxvrw). Its tests and its go child read a Go file only for its go/build header, which the " +
			"truncation differential holds, so a body edit leaves it skipped (#11p0bcc)",
	},
	{
		Directory: "internal/go_language/check",
		Keyed:     true,
		Judges: []string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum",
			typescript_submodule.Path},
		JudgesBuildLineKinds: true,
		Environment: []string{"COHERE_TEST_POOL_NESTED", check_tree_tests.Gate, "GOTMPDIR", "PATH", "PWD", "TMPDIR",
			"COHERE_TESTS_GO_CACHE"},
		// Its one tree test reaches cohere's root through coheresRoot, which skips it unless the gate is 1, and its
		// guard holds that set to the list (#y9x94tc): check's other tests, minutes of them, run in Tests under go's
		// own key, which then holds no file at the root, and replay as any package's do.
		Gate:       check_tree_tests.Gate,
		GatedTests: check_tree_tests.Names,
		StartsGo: "its tree test loads ecmascript/reference through cohere's workspace with load.Packages, which " +
			"runs go env and go list there, and its -race run's tests load their fixtures' copies through go list",
		RaceTree: "under -race its tests read their fixtures alone, each folder copied outside the tree " +
			"(copiedFixture) and loaded there, so the go child starts in the copy, which the go witness holds, and " +
			"the test's own reads of the tree are the copying's, of the folders RaceJudges name. Its gate is unset " +
			"there, so its tree test, the one that reaches cohere's root, is skipped",
		RaceJudges: []string{"internal/go_language/check/testdata/**",
			"internal/go_language/build_dependence/testdata/**"},
		Reason: "its tree test (check's tree_tests.Names) loads a package of cohere's own workspace with types, a " +
			"shim's caller of the TypeScript fork, as the sampled pass's gate builds it (#d047gwa). It judges Go " +
			"source by content, every Go file of the tree, since the load parses whole the package and every " +
			"dependency of ours it reaches and lists every directory go.work uses; the module files, each go.mod, " +
			"go.sum, go.work and go.work.sum; every file of a kind go/build reads a build line of; and the " +
			"TypeScript submodule the workspace uses, by its gitlink's commit. It reads no ignore file, no " +
			"settings file and no repository, and starts no git or cc. The embedded files the load stats by name are " +
			"each below a package that embeds, so its go child's reads key them (goChildReads)",
	},
	{
		Directory: "internal/go_language/check/recorded_reads",
		Keyed:     true,
		// The module files are judged so its proof reads the versions they pin, the rules' directory since it holds the
		// fixtures the child loads, and each staticcheck.conf since the child looks for one in every directory above a
		// package, ahead of the rules' since a path counts for the first pattern it matches. What its go child compiles
		// is held by GoChildPackages, with what each of those packages embeds.
		Judges: []string{"**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum", "**/staticcheck.conf",
			"internal/go_language/rules/**", typescript_submodule.Path},
		GoChildPackages: recorded_reads_tree_tests.EnginePatterns,
		NamesJudged:     []string{"**/staticcheck.conf", "**/vendor"},
		NamesJudgedReason: "beside the files its key holds by content, each by its path, so a go.mod or a package's " +
			"Go file that arrives among them moves it, its child looks for a staticcheck.conf above each package " +
			"and for a vendor directory at a module's root; every other name in a directory it lists it passes " +
			"by, and its test opens what the child looked for, so the proof refuses an absence of any name its " +
			"key doesn't hold",
		Environment: []string{"COHERE_TEST_POOL_NESTED", recorded_reads_tree_tests.Gate, "GOTMPDIR", "PATH", "PWD",
			"TMPDIR", "COHERE_TESTS_GO_CACHE", "COHERE_RECORDED_READS_CHILD", "CGO_ENABLED", "GOAMD64", "GOARCH",
			"GOARM64", "GOEXPERIMENT", "GOFLAGS", "GOOS", "GOTOOLCHAIN", "GOWORK"},
		// Its tree tests reach cohere's root through coheresRoot, which skips each unless the gate is 1, and its guard
		// holds that set to the list: its other tests read the package's own files and run in Tests under go's own key.
		Gate:       recorded_reads_tree_tests.Gate,
		GatedTests: recorded_reads_tree_tests.Names,
		StartsGo: "it builds itself again with an overlay over go/types and runs that build, which loads the rules' " +
			"fixtures through go list and go env",
		StartsCc: "the fixtures that import \"C\" are translated by go, which runs cc; the key stands on cc, the " +
			"SDK and the CGO_ settings, since the headers cc reads are the child's and no test log shows them",
		Reason: "its tree tests (recorded_reads' tree_tests.Names) hear every rule's reads of other packages' types " +
			"over each rule's fixtures, which lie all over the rules' directories, and over the engine's own " +
			"packages (tree_tests.EnginePatterns), and hold each, with those of every package they load, to " +
			"what the engine's verdict compares. It judges Go source by content, since the child it builds " +
			"compiles the engine, the rules and every package of ours they import with what each embeds, and a " +
			"body changed in any may change what a rule reads or what a verdict compares, and no other package's: " +
			"TestItsGoReadsNoPackageItsKeyLeavesOut holds the packages it is keyed by to what go lists. What the " +
			"child it builds reads as it runs, its test opens too, so the proof judges it. The module files are " +
			"judged as go's own reads are, and the TypeScript submodule the workspace uses by its gitlink's " +
			"commit. It reads no " +
			"ignore file, no settings file and no repository, and starts no git",
	},
	{
		Directory: "internal/format/estree/value_gate",
		Keyed:     true,
		Judges: []string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum",
			typescript_submodule.Path},
		JudgesBuildLineKinds: true,
		Environment: []string{"COHERE_TEST_POOL_NESTED", value_gate_tree_tests.Gate, "GOTMPDIR", "PATH", "PWD",
			"TMPDIR", "COHERE_TESTS_GO_CACHE"},
		// Its one tree test reaches internal/format through formatDirectory, which skips it unless the gate is 1, and
		// its guard holds that set to the list (#y9x94tc): its planted fixture's test runs in Tests from a copy.
		Gate:       value_gate_tree_tests.Gate,
		GatedTests: value_gate_tree_tests.Names,
		StartsGo: "its tree test loads internal/format's ./... with load.Packages, which runs go env and go list " +
			"through cohere's workspace",
		Reason: "its tree test (value_gate's tree_tests.Names) loads every package of internal/format with its tests " +
			"and types, to hold that no estree Value is converted to an empty interface, and the load lists every " +
			"directory of cohere's workspace to name what ./... could reach (#0zdyk51). It judges Go source by " +
			"content, every Go file of the tree, since the load parses whole each package it reaches; the module " +
			"files, each go.mod, go.sum, go.work and go.work.sum; every file of a kind go/build reads a build line " +
			"of; and the TypeScript submodule the workspace uses, by its gitlink's commit. It reads no ignore file, " +
			"no settings file and no repository, and starts no git or cc. The embedded files the load stats by name " +
			"are each below a package that embeds, so its go child's reads key them (goChildReads)",
	},
	{
		Directory:        "internal/format/estree",
		Keyed:            true,
		JudgesExtensions: estree_tree_tests.Extensions,
		NamesJudged:      everyFileEndingIn(estree_tree_tests.Extensions),
		NamesJudgedReason: "its walk, typescript_fixtures.Under from cohere's root, reads every file whose " +
			"extension is exactly one estree_tree_tests.Extensions lists, as written, the list its key judges by " +
			"content; every other name it lists and passes by, one whose extension differs only in case, such as " +
			"Upper.TS, among them, whose name its names part keeps with the case folded. A directory it skips by " +
			"name, `.git`, node_modules, dist or the compiler submodule, decides only which TypeScript files below " +
			"it are read, which their names key; the submodule's files are none of its walk's",
		// t.TempDir reads `GOTMPDIR`, and `TMPDIR` through os.TempDir when that is empty, so both are declared for any
		// test of its that makes a temporary directory
		// (TestAKeyedReaderWhoseTestsMakeATemporaryDirectoryDeclaresItsVariables).
		Environment: []string{estree_tree_tests.Gate, "GOTMPDIR", "PWD", "TMPDIR"},
		// Its one tree test reaches cohere's root through coheresRoot, which skips it unless the gate is 1, and its
		// guard holds that set to the list (#01vve6z): its other tests read their own testdata and run in Tests under
		// go's own key, which then holds no file of adamic/ or the root, and replay as any package's do.
		Gate:       estree_tree_tests.Gate,
		GatedTests: estree_tree_tests.Names,
		Reason: "its tree test (estree's tree_tests.Names) proves the fix pass's guard's tree is the tree the " +
			"formatter would parse on every TypeScript file of the repository, adamic/'s port among them, so it " +
			"walks from cohere's root and reads each file of estree_tree_tests.Extensions whole. Go's own key would " +
			"hold every directory that walk lists, so a Markdown file beside a fixture reran it (#01vve6z). It reads " +
			"no other file of the tree, no settings file and no repository, and starts no go, git or cc",
	},
	{
		Directory:        "internal/format/native",
		Keyed:            true,
		JudgesExtensions: native_tree_tests.Extensions,
		NamesJudged:      everyFileEndingIn(native_tree_tests.Extensions),
		NamesJudgedReason: "its walk, typescript_fixtures.Under from cohere's root, reads every file whose " +
			"extension is exactly one native_tree_tests.Extensions lists, as written, the list its key judges by " +
			"content; every other name it lists and passes by, one whose extension differs only in case, such as " +
			"Upper.TS, among them, whose name its names part keeps with the case folded. A directory it skips by " +
			"name, `.git`, node_modules, dist or the compiler submodule, decides only which TypeScript files below " +
			"it are read, which their names key; the submodule's files are none of its walk's",
		// t.TempDir reads `GOTMPDIR`, and `TMPDIR` through os.TempDir when that is empty, so both are declared for any
		// test of its that makes a temporary directory
		// (TestAKeyedReaderWhoseTestsMakeATemporaryDirectoryDeclaresItsVariables).
		Environment: []string{native_tree_tests.Gate, "GOTMPDIR", "PWD", "TMPDIR"},
		// Its one tree test reaches cohere's root through coheresRoot, which skips it unless the gate is 1, and its
		// guard holds that set to the list (#01vve6z): its other tests read their own testdata, the Markdown and
		// CSS packages' and temporary folders, and run in Tests under go's own key, which then holds no file of
		// adamic/ or the root, and replay as any package's do.
		Gate:       native_tree_tests.Gate,
		GatedTests: native_tree_tests.Names,
		Reason: "its tree test (native's tree_tests.Names) proves formatting from the fix pass's guard's tree " +
			"prints what parsing again prints on every TypeScript file of the repository whose kind has a printer " +
			"that takes a tree, adamic/'s port among them, so it walks from cohere's root and reads each file of " +
			"native_tree_tests.Extensions whole. Go's own key would hold every directory that walk lists, so a " +
			"Markdown file beside a fixture reran it (#01vve6z). It reads no other file of the tree, no settings " +
			"file and no repository, and starts no go, git or cc",
	},
	{
		Directory:            "internal/go_language/rules_reach_repository",
		Keyed:                true,
		Judges:               []string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum"},
		JudgesBuildLineKinds: true,
		Environment: []string{"COHERE_TEST_POOL_NESTED", rules_reach_tree_tests.Gate, "GOTMPDIR", "PATH", "PWD",
			"TMPDIR", "COHERE_TESTS_GO_CACHE"},
		// Its one tree test reaches cohere's root through coheresRoot, which skips it unless the gate is 1, and its
		// guard holds that set to the list (#y9x94tc): its other tests, the fact resolver's askers among them, read
		// only files inside the module, the go_language directory's and their own fixtures from a copy, and replay.
		Gate:       rules_reach_tree_tests.Gate,
		GatedTests: rules_reach_tree_tests.Names,
		StartsGo: "its tree test loads the rules' reach with types from the module root with load.PackagesCached, " +
			"which runs go env and go list there with GOWORK=off",
		Reason: "its tree test (rules_reach_repository's tree_tests.Names) guards which packages a rule's run " +
			"reaches write package state from a function, so it parses every non-test Go file of the go_language " +
			"directory and loads the rules' reach with types from the module root, whose load walks each directory " +
			"of the repository (#zychpb8). It judges Go source by content, every Go file of the tree; the module " +
			"files, each go.mod, go.sum, go.work and go.work.sum, since the load reads the root's go.mod and go.sum " +
			"and finds no go.work with GOWORK=off; and every file of a kind go/build reads a build line of. It reads " +
			"no submodule, no ignore file, no settings file and no repository, and starts no git or cc",
	},
	{
		Directory: "internal/testing/guard",
		Keyed:     true,
		Judges: []string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum",
			typescript_submodule.Path},
		StatedByName: []string{typescript_submodule.Path},
		NamesJudged: slices.Concat([]string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum",
			"**/vendor", "**/vendor/modules.txt", "modules/*", "libraries/typescript_shim",
			"**/" + settings_file.FileName}, everyFileEndingIn(package_closure.BuildSourceSuffixes)),
		NamesJudgedReason: "its walks, its own of the module's Go files, the shelf's, the settings files' and " +
			"go list's of the module's packages, through build_inputs and go_types, act on a name only as one of " +
			"these: a Go file, a module file, a kind go/build lists by name, a .syso among them " +
			"(buildSourceSuffixes), a `vendor` directory and its modules.txt, each entry of the modules shelf, " +
			"which the shelf guard lists to hold that each holds a go.mod, the TypeScript shims it stats by name, " +
			"and a settings file, Cohere.ts, which TestEveryCohereTypeScriptIsNamedInRoots holds named in " +
			"typescript_fixtures.Roots; every other name each lists and passes by, any other TypeScript file among " +
			"them. A directory's name, testdata, node_modules, dist, a leading dot or " +
			"underscore, decides only whether the judged files below it are read, which their names key. A file " +
			"of any name below a package that embeds is keyed by content and so by its path through its go " +
			"child's reads (goChildReads), and the submodule through its gitlink, which the names part keeps",
		Environment: []string{"PWD", "TMPDIR", "GOTMPDIR", "PATH", "GOFLAGS", "GOOS", "GOARCH", "GOAMD64", "GOARM64",
			"GOEXPERIMENT", "GOTOOLCHAIN", "GOWORK", "CGO_ENABLED", "COHERE_LISTED_DIRECTORIES_CHILD",
			"COHERE_TESTS_GO_CACHE", "COHERE_GUARD_OVERLAY"},
		StartsGo: "its guards run go list and go build to read what the module's packages and binaries link",
		Reason: "source guards over the whole module, each reading the Go files and module files it guards, and the " +
			"packages it loads in its own process through go.work, the TypeScript submodule's among them, which its " +
			"gitlink keys (#a7n5308)",
	},
	{
		Directory: "internal/testing/guard/file_size",
		Reason: "the size guard (#ch4b1dj) reads the size of every file the repository holds, since any data file " +
			"past 50 KB must be listed with its ceiling, and reads the contents of every test file past 2,000 lines " +
			"and of every file past 50 KB to tell a hand-written one. That is the whole tree's sizes, which a key " +
			"by what it judges would hold only by holding every file, so it stays in Tests under go's own key, " +
			"which holds every file it stats, and a walk of the tree takes it seconds",
	},
	{
		Directory: "internal/testing/library_entry",
		Reason: "it stats the repository's root, and never opens it, because its test builds its host, the " +
			"program that embeds the root package `cohere`, and build_inputs.Record stats the directory of every " +
			"non-standard package that build reads so go's test cache keys the test on them, the root's among " +
			"them. The root's stat is a true input: a file added at the root can join the root package, so it " +
			"reruns. It stays in Tests under go's own key, which holds that stat and every file Record opens",
	},
	{
		Directory: "internal/release/cross_compile/windows_tests",
		Keyed:     true,
		Judges:    []string{"**"},
		// `TMPDIR` is read by its tests' t.TempDir when `GOTMPDIR` is empty, as on a run with no runner setting it.
		Environment: []string{"PWD", "GOTMPDIR", "TMPDIR", "PATH", "GOFLAGS", "GOOS", "GOARCH", "GOAMD64", "GOARM64",
			"GOEXPERIMENT", "GOTOOLCHAIN", "GOWORK", "CGO_ENABLED", "COHERE_TESTS_GO_CACHE"},
		StartsGo: "its test runs go list over the module to hold its walk to go's packages for windows, go env for " +
			"the toolchain its verdicts turn on, and the module's type-check for windows, which loads through go list",
		VerdictStore: "it keeps a verdict per package directory, keyed by everything in it and in each directory it " +
			"imports, so a run after an edit type-checks only the packages the edit reaches (#hrk1t4h)",
		Reason: "every package of the module is type-checked for windows with its tests, each keyed by every file of " +
			"its package directory and of the directories it imports, so every path of the tree is judged by content",
	},
	{
		Directory:           "internal/testing/guard/environment_variables",
		Keyed:               true,
		SkipsDotDirectories: true,
		SkipsDirectories:    source_extensions.LeftOut,
		Judges:              []string{"go.mod"},
		JudgesExtensions:    source_extensions.Extensions,
		NamesJudged:         append(everyFileEndingIn(source_extensions.Extensions), "**/go.mod"),
		NamesJudgedReason: "its walks act on a name only by its kind, source_extensions.Extensions, the list its " +
			"key judges by content: the walk for mentions reads every file of those kinds, the walk for test files " +
			"reads each _test.go and the Go files beside it, and repository.Root opens the go.mod of each " +
			"directory from the package's up to the root, so a go.mod's arrival on that line is keyed, and one " +
			"elsewhere costs a rerun; every other name each lists and passes by. A directory's name, testdata, " +
			"node_modules or a leading dot, decides only whether the judged files below it are read, which their " +
			"names key, and the TypeScript submodule's through its gitlink, which the names part keeps",
		// t.TempDir reads `GOTMPDIR`, and `TMPDIR` through os.TempDir when that is empty, so both are declared for any
		// test of its that makes a temporary directory
		// (TestAKeyedReaderWhoseTestsMakeATemporaryDirectoryDeclaresItsVariables).
		Environment: []string{"GOTMPDIR", "PWD", "TMPDIR", "COHERE_TESTS_GO_CACHE"},
		Reason: "every `COHERE_` variable a test sets must be read by a source of ours, so every Go file and every " +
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

// JudgedBy is the first of reader's judges that matches entryPath, a slash-separated path from the repository's root,
// or for a reader that judges the build line kinds or extensions the pattern of entryPath's kind among them, `**/*`
// and its extension, and whether one does: a path whose content its test reads as it runs. A path below a directory
// its walks never enter (BelowSkipped) is judged by none, since its test never reads it.
func (reader Reader) JudgedBy(entryPath string) (string, bool) {
	if reader.BelowSkipped(entryPath) {
		return "", false
	}
	for _, pattern := range reader.Judges {
		if gotest.TreePatternMatches(pattern, entryPath) {
			return pattern, true
		}
	}
	// go/build takes a file's kind from its name's last dot on, as path.Ext does, and tells `.S` from `.s`, and so does
	// a walk that reads a kind by filepath.Ext.
	extension := path.Ext(entryPath)
	if (reader.JudgesBuildLineKinds && slices.Contains(build.BuildLineExtensions, extension)) ||
		slices.Contains(reader.JudgesExtensions, extension) {
		return "**/*" + extension, true
	}
	return "", false
}

// GoHeaderJudgedBy is the first of reader's JudgesGoHeaders that matches entryPath, a slash-separated path from the
// repository's root, and whether one does: a Go file its test and its go child read only for its go/build header. A
// path with a `testdata` segment is never one, since tests read their fixtures whole, nor is one in the reader's own
// directory or below it (#7b9japd).
func (reader Reader) GoHeaderJudgedBy(entryPath string) (string, bool) {
	if !strings.HasSuffix(entryPath, ".go") || slices.Contains(strings.Split(entryPath, "/"), "testdata") {
		return "", false
	}
	// The reader's own sources are its test binary's, but cmd/go keys a link by each dependency's content ID, which an
	// edit to a comment, or within a line, doesn't move: keyed whole, such an edit still reruns a test that reads them.
	if entryPath == reader.Directory || strings.HasPrefix(entryPath, reader.Directory+"/") {
		return "", false
	}
	for _, pattern := range reader.JudgesGoHeaders {
		if gotest.TreePatternMatches(pattern, entryPath) {
			return pattern, true
		}
	}
	return "", false
}
