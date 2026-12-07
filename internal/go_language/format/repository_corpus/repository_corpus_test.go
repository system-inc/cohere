// Package repository_corpus holds the one check of format that reads cohere's whole tree on purpose: gofmt as format
// runs it, held to go/format.Source over every Go file of the repository, which is the largest body of real Go there
// is to hand. It has no code of its own. Its walk opens every directory of the repository, and go's test cache keys a
// result on each directory's listing, so an edit anywhere in cohere, a document format never reads included, reruns
// it. It lives apart from format's own tests, which read only the fixtures they write, so that such an edit reruns
// this check alone and format's tests replay from the cache (#r439a26).
//
// It judges per file through the verdict store (#ng6e9wr): a file's verdict reads its own bytes and nothing else of
// the tree, since the run formats the bytes the test holds and go/format.Source reads the same, so each Go file is
// covered by the digest of its bytes, and only a file whose bytes moved is judged again.
package repository_corpus

import (
	"bytes"
	"fmt"
	goformat "go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/format"
	"github.com/system-inc/cohere/internal/testing/verdict_store"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// corpusReader names this reader's verdicts in the verdict store.
const corpusReader = "repository_corpus"

// corpusContext is what a verdict of this reader is judged under beyond its file's bytes. Both formatters are linked
// into the test binary, whose digest keys every verdict, and a verdict reads nothing else, so the context names the
// comparison alone.
var corpusContext = []string{"gofmt as format runs it, held to go/format.Source, one whole file at a time"}

// runFormat is how the judge has a batch formatted: format.Run, or in this package's tests a run with a difference
// planted, to show a judging can fail.
type runFormat func(files []string, options format.Options) format.Result

// gofmtVerdicts are what a judging of a batch found: the paths that passed, among them those the comparison never
// read, and a problem for each that failed, with the counts the reader's line says.
type gofmtVerdicts struct {
	passed   []string
	unread   []string
	problems []string
	// compared is how many files of the batch were formatted and held to go/format.Source, failedAlike how many of
	// those both refused alike, generated how many the run skipped as generated, and withoutClause how many were left
	// out since their package clause does not parse.
	compared, failedAlike, generated, withoutClause int
}

// A run's gofmt prints with go/format's settings copied, a private bit among them, so it is held to go/format.Source
// byte for byte over every Go file of this repository, its testdata included, that it formats: one whose package
// clause parses and that is not generated, which formatFile skips before gofmt is asked. The run reads each file's
// bytes as the test read them and keeps what it would write, so a file it would change reads go/format.Source's
// output, one it leaves as it is reads the same as go/format.Source's, and a file that does not parse fails alike in
// both, with the same error. The planted sources the repository holds none of are format's own test
// (TestGofmtSourceIsGoFormatsOutputWherePrintingDiffers). The walk covers every Go file on every run, and the verdict
// store replays each one this test binary passed at the same bytes (judgeGofmt).
func TestGofmtSourceIsGoFormatsOutputForEveryGoFile(test *testing.T) {
	test.Parallel()

	root := repositoryRoot(test)
	covered, contents, walkError := walkCorpus(os.DirFS(root))
	if walkError != nil {
		test.Fatal(walkError)
	}
	// Thousands of files are the repository's; a walk that found few started somewhere else.
	if len(covered) < 1000 {
		test.Fatalf("found %d Go files under %s, want the repository's thousands", len(covered), root)
	}
	verdict_store.Judge(test, corpusReader, corpusContext, covered,
		func(test *testing.T, fresh []verdict_store.Covered) verdict_store.Verdicts {
			verdicts := judgeGofmt(contents, fresh, format.Run)
			for _, problem := range verdicts.problems {
				test.Error(problem)
			}
			test.Logf("of %d judged, compared %d, %d of them failing alike, %d skipped as generated, %d left out "+
				"as their package clause does not parse", len(fresh), verdicts.compared, verdicts.failedAlike,
				verdicts.generated, verdicts.withoutClause)
			return verdict_store.Verdicts{Passed: verdicts.passed, Unread: verdicts.unread}
		})
}

// walkCorpus walks tree for every regular Go file outside `.git`, `node_modules` and the compiler submodule at
// typescript_submodule.Path, and returns each one's Covered, keyed by its slash path in tree and the digest of its
// bytes, and its bytes by that path. The compiler is the checkout of another project the repository links, not this
// repository's code; a worktree's is a link, which the walk does not follow, and the shared checkout's a directory.
func walkCorpus(tree fs.FS) ([]verdict_store.Covered, map[string][]byte, error) {
	var covered []verdict_store.Covered
	contents := map[string][]byte{}
	walkError := fs.WalkDir(tree, ".", func(slashPath string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if entry.IsDir() {
			if slashPath == typescript_submodule.Path || entry.Name() == ".git" || entry.Name() == "node_modules" {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || path.Ext(slashPath) != ".go" {
			return nil
		}
		original, readError := fs.ReadFile(tree, slashPath)
		if readError != nil {
			return readError
		}
		contents[slashPath] = original
		covered = append(covered, verdict_store.CoveredFrom(slashPath, original))
		return nil
	})
	return covered, contents, walkError
}

// judgeGofmt judges batch, files whose bytes contents holds by path, with run formatting them as a check that keeps
// its output: each file the run changes must read go/format.Source's output, each it leaves must read the same as
// go/format.Source's, and each it refuses must fail go/format.Source with the same error. A file whose package clause
// does not parse, which formatFile never hands gofmt, and a file the run skips as generated pass read by no
// comparison, and are said apart. A file's verdict reads its own bytes alone, so judging a batch together and each of
// its files alone give the same verdicts (TestGofmtVerdictsComposePerFile).
func judgeGofmt(contents map[string][]byte, batch []verdict_store.Covered, run runFormat) gofmtVerdicts {
	verdicts := gofmtVerdicts{}
	var compared []string
	for _, file := range batch {
		headerMode := parser.PackageClauseOnly | parser.ParseComments | parser.SkipObjectResolution
		_, headerError := parser.ParseFile(token.NewFileSet(), "", contents[file.Path], headerMode)
		if headerError != nil {
			verdicts.passed = append(verdicts.passed, file.Path)
			verdicts.unread = append(verdicts.unread, file.Path)
			verdicts.withoutClause++
			continue
		}
		compared = append(compared, file.Path)
	}
	result := run(compared, format.Options{
		KeepOutput: true,
		Held: func(file string) ([]byte, bool) {
			original, held := contents[file]
			return original, held
		},
	})

	answered, failed := map[string]bool{}, map[string]bool{}
	fail := func(file string, problem string, arguments ...any) {
		failed[file] = true
		verdicts.problems = append(verdicts.problems, file+": "+fmt.Sprintf(problem, arguments...))
	}
	for _, changed := range result.Changed {
		answered[changed.File] = true
		want, wantError := goformat.Source(contents[changed.File])
		if wantError != nil {
			fail(changed.File, "the run formatted it, and go/format.Source failed with %v", wantError)
			continue
		}
		if !bytes.Equal(changed.Output, want) {
			fail(changed.File, "the run's gofmt differs from go/format.Source:\n%s\nwant:\n%s", changed.Output, want)
		}
	}
	for _, notFormatted := range result.NotFormatted {
		answered[notFormatted.File] = true
		_, wantError := goformat.Source(contents[notFormatted.File])
		if wantError == nil {
			fail(notFormatted.File, "the run did not format it, %s, and go/format.Source formats it",
				notFormatted.Reason)
			continue
		}
		// formatFailureReason's two spellings, each ending in gofmt's own error.
		if notFormatted.Reason != "it does not parse: "+wantError.Error() &&
			notFormatted.Reason != "gofmt could not print it: "+wantError.Error() {
			fail(notFormatted.File, "the run did not format it, %s, and go/format.Source failed with %v",
				notFormatted.Reason, wantError)
			continue
		}
		verdicts.failedAlike++
	}
	generated := map[string]bool{}
	for _, file := range result.Generated {
		answered[file] = true
		generated[file] = true
	}
	for _, file := range compared {
		if answered[file] {
			continue
		}
		want, wantError := goformat.Source(contents[file])
		if wantError != nil {
			fail(file, "the run left it as it is, and go/format.Source failed with %v", wantError)
			continue
		}
		if !bytes.Equal(want, contents[file]) {
			fail(file, "the run left it as it is, and go/format.Source changes it:\n%s", want)
		}
	}
	for _, file := range compared {
		if failed[file] {
			continue
		}
		verdicts.passed = append(verdicts.passed, file)
		if generated[file] {
			verdicts.unread = append(verdicts.unread, file)
		}
	}
	verdicts.generated = len(generated)
	verdicts.compared = len(compared) - verdicts.generated
	return verdicts
}

// repositoryRoot is the directory holding the repository's go.work, found from the package's own directory, where a
// test runs, upward (rootAbove).
func repositoryRoot(test *testing.T) string {
	test.Helper()
	directory, directoryError := os.Getwd()
	if directoryError != nil {
		test.Fatal(directoryError)
	}
	root, found := rootAbove(directory, func(file string) bool {
		_, statError := os.Stat(file)
		return statError == nil
	})
	if !found {
		test.Fatal("no go.work above the package's directory")
	}
	return root
}

// rootAbove is the nearest of directory and the directories above it that holds a go.work, holds saying whether a
// file is there, and whether any does.
func rootAbove(directory string, holds func(file string) bool) (string, bool) {
	for searched := directory; ; searched = filepath.Dir(searched) {
		if holds(filepath.Join(searched, "go.work")) {
			return searched, true
		}
		if filepath.Dir(searched) == searched {
			return "", false
		}
	}
}
