package main

// wholeTreeReader is a test package that reads cohere's whole tree on purpose (#best3w6, #zwaj870): a census that
// judges every Go file of the repository, which go's test cache can only key on every directory it lists, each
// entry's size, mode and modification time among it (cmd/go's hashOpen), so an edit to a script or a document reruns
// it. A reader that is keyed runs in the integrate job only when what it judges moved: cohere-dev keys it by the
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
	// reason is why it reads the whole tree, and for a reader that is not keyed, why it stays in Tests.
	reason string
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
		environment: []string{"PWD"},
		reason: "the repository is gofmt's corpus: every Go file is formatted and held to go/format.Source, and the " +
			"workspace's go.work, with each directory's own go.work probed, decides how a file is read",
	},
	{
		directory:   "internal/go_language/generated_markers_repository",
		keyed:       true,
		judges:      []string{"**/*.go"},
		environment: []string{"PWD"},
		reason:      "every Go file's generated marker is read as staticcheck reads it, the repository being the corpus",
	},
	{
		directory:   "internal/go_language/fact_resolver/hold_answers_callers",
		keyed:       true,
		judges:      []string{"**/*.go"},
		environment: []string{"PWD"},
		reason:      "it holds that no Go file but a test calls the fact resolver's answer holder, which only every file shows",
	},
	{
		directory:   "internal/go_language/copied/every_copy",
		keyed:       true,
		judges:      []string{"**/*.go", "internal/go_language/copied/upstream_text/testdata/upstream/**"},
		environment: []string{"PWD"},
		reason: "every Go file is read for the copy marker, and each marked copy is held to upstream's recorded text " +
			"outside its marked changes",
	},
	{
		directory: "internal/go_language/project/own_census",
		reason: "cohere's own census, which starts git for a go.work root's gitlinks and go for the ports, and " +
			"looks cc up on PATH for cgo, so its test log can't show what decides its verdict and no key could be " +
			"proven to cover it; it stays in Tests under go's own key (#zwaj870)",
	},
	{
		directory: "internal/go_language/load",
		reason: "the in-process lister and the census over cohere's own workspace, which judge embedded files and " +
			"directories by name and type; it stays in Tests until its own unit keys it (#tbhxvrw)",
	},
	{
		directory: "internal/testing/guard",
		keyed:     true,
		judges: []string{"**/*.go", "**/go.mod", "**/go.sum", "**/go.work", "**/go.work.sum",
			"TypeScript"},
		statedByName: []string{"TypeScript"},
		environment: []string{"PWD", "TMPDIR", "GOTMPDIR", "PATH", "GOFLAGS", "GOOS", "GOARCH", "GOAMD64",
			"GOARM64", "GOEXPERIMENT", "GOTOOLCHAIN", "GOWORK", "CGO_ENABLED", "COHERE_LISTED_DIRECTORIES_CHILD"},
		startsGo: "its guards run go list and go build to read what the module's packages and binaries link",
		reason: "source guards over the whole module, each reading the Go files and module files it guards, and the " +
			"packages it loads in its own process through go.work, the TypeScript submodule's among them, which its " +
			"gitlink keys (#a7n5308)",
	},
	{
		directory:   "internal/testing/guard/environment_variables",
		keyed:       true,
		judges:      []string{"**/*.go", "**/*.swift", "**/*.sh", "**/*.zsh", "**/*.js", "**/*.mjs", "go.mod"},
		environment: []string{"PWD"},
		reason: "every `COHERE_` variable a test sets must be read by a source of ours, so every Go file and every " +
			"script, Swift file and editor extension its walk reads is the corpus; an extension its walk comes to " +
			"read that no pattern judges is refused by the proof (#a7n5308)",
	},
	{
		directory: "internal/release/cross_compile/windows_tests",
		reason: "every package's tests type-checked for Windows, which lists ./... from the root; it stays in Tests " +
			"until its own unit keys it (#grd6pka)",
	},
	{
		directory: "internal/bench_results",
		reason: "the nightly guard's test lists the repository's root to lay a copy of the checkout for the " +
			"script it runs (nightly_test.go); it stays in Tests under go's own key until a unit names what it reads",
	},
}

// judgedBy is the first of reader's judges that matches entryPath, a slash-separated path from the repository's root,
// and whether one does: a path whose content its test reads as it runs.
func (reader wholeTreeReader) judgedBy(entryPath string) (string, bool) {
	for _, pattern := range reader.judges {
		if matchesTreePattern(pattern, entryPath) {
			return pattern, true
		}
	}
	return "", false
}
