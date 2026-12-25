// Package test_log keeps a test binary's test log to the lines go reads back, so a replayed result costs what go's
// key needs and no more.
//
// go test hands a cacheable test binary `-test.testlogfile`, and the binary writes there every environment variable it
// reads and every file it opens or stats, a line each, never deduplicated. go keeps the log with the result, and before
// it replays the result it reads the whole log back: a line naming a path outside the package's module it skips, since
// it never rechecks those, but only after asking whether the path is in the module, which takes an
// `filepath.EvalSymlinks` of the path and one of the module's root for every such line (cmd/go's search.InDir, from
// computeTestInputsID). A test that loads the standard library opens its sources thousands of times: one of
// internal/go_language's 8 shards, 56 tests, logged 1,414,797 lines, 1,088,874 of them under `GOROOT` and nearly all
// the rest under temporary directories, and its replay took 21 to 33 s on one Mac and about 2 minutes on Shackler,
// where its tests' own run takes about as long (#pp8rm6e).
//
// Trim, called on the code tests.Run returned, rewrites the log once the run has closed it, dropping each line go
// would skip at the save, so the key go computes from the log then is the one it computed before, and the replay reads
// a few lines. A replay recomputes the key against the filesystem of its own moment, where a line kept or dropped
// reads as it did at the save for every path whose links didn't move. It
// keeps a line whenever it can't show go would skip it: every line but an open or a stat, every relative path, and
// every path that is in the module by go's own reading, lexically or through a symbolic link of the path or of the
// root.
//
// A log go didn't name is one go never reads back, as steward's, which holds a whole-tree reader's every read to its
// key: a read outside the module is what that proof most needs to see (#btmw4fe). There the first line of each open and
// each stat go would skip is kept and its repeats dropped, so nothing read is hidden and load's 209 MiB log shrinks to
// the paths it names.
//
// End, called last, ends such a log with a line of its own (EndLine), so that proof can tell a log that is all there
// from one a process left before its tests ended, or one a copy cut short: go writes no closing line.
package test_log

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// logFlag is the flag go test sets to the file the binary writes its test log to, unset when go won't cache the result.
const logFlag = "test.testlogfile"

// goLogName is the name go test gives the log it hands a binary, whatever directory it is in (cmd/go's test.go).
const goLogName = "testlog.txt"

// logHeader opens every test log; go reads a log without it as no log (testlogMagic in cmd/go).
const logHeader = "# test log\n"

// EndLine is the last line of a whole test log go didn't name (End). It is no line go writes, each of which is an
// operation, a space and a name, and it opens with no `#`, since gotest.TestReads drops each line that does.
const EndLine = "end"

// startingDirectory is the directory the binary started in, read before any test runs: go starts it in the package's
// directory, with `PWD` beside it, so os.Getwd says it as go does, and a test that changes directory and doesn't come
// back can't move it. Empty when it can't be read.
var startingDirectory = workingDirectory()

// workingDirectory is os.Getwd's answer, or empty when it has none.
func workingDirectory() string {
	directory, directoryError := os.Getwd()
	if directoryError != nil {
		return ""
	}
	return directory
}

// Trim keeps the test log of the run that returned code to the lines go reads back, and in a log go didn't name each
// other line once, and returns code, for TestMain's `code := test_log.Trim(tests.Run(), os.Stderr)`. A run that failed
// keeps its log, since go caches no failed result, and so does a binary go handed no log, one in no module, and one
// run with `GO111MODULE=off`, whose root is a `GOPATH` directory. A log Trim can't rewrite is kept whole, which costs
// a replay time and never its truth, and is written to said, the writer TestMain hands in.
func Trim(code int, said io.Writer) int {
	if code != 0 {
		return code
	}
	logFile := flag.Lookup(logFlag)
	if logFile == nil || logFile.Value.String() == "" || startingDirectory == "" ||
		os.Getenv("GO111MODULE") == "off" {
		return code
	}
	root, inModule := moduleRoot(startingDirectory)
	if !inModule {
		return code
	}
	if trimError := trimFile(logFile.Value.String(), root); trimError != nil {
		// Ignored: the caller's writer is the last place to say it, and the log kept whole is still true.
		_, _ = fmt.Fprintf(said, "test_log: kept the whole test log: %v\n", trimError)
	}
	return code
}

// End writes EndLine as the last line of the test log of the run that returned code, and returns code, for TestMain's
// `code := test_log.End(tests.Run(), os.Stderr)`, around Trim where a package calls both. The run has flushed and
// closed its log by the time it returns, so a log with the line holds every read the tests made. A run that failed
// gets none, since nothing is kept of it, nor does go's own log, which go refuses to key a result by when it holds a
// line go doesn't know. A line End can't write is said to said, the writer TestMain hands in, and leaves a log that
// proves nothing.
func End(code int, said io.Writer) int {
	logFile := flag.Lookup(logFlag)
	if code != 0 || logFile == nil || logFile.Value.String() == "" ||
		filepath.Base(logFile.Value.String()) == goLogName {
		return code
	}
	if endError := appendLine(logFile.Value.String(), EndLine); endError != nil {
		// Ignored: the caller's writer is the last place to say it, and the log without its end is refused as one.
		_, _ = fmt.Fprintf(said, "test_log: the test log has no end: %v\n", endError)
	}
	return code
}

// appendLine writes line at the end of the file at path, which must be there.
func appendLine(path string, line string) error {
	file, openError := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if openError != nil {
		return openError
	}
	_, writeError := file.WriteString(line + "\n")
	return errors.Join(writeError, file.Close())
}

// moduleRoot is the directory of the nearest go.mod at or above directory, the root go reads a package's log
// against (its Package.Root), and whether there was one.
func moduleRoot(directory string) (string, bool) {
	candidate := directory
	for {
		if _, statError := os.Stat(filepath.Join(candidate, "go.mod")); statError == nil {
			return candidate, true
		}
		parent := filepath.Dir(candidate)
		if parent == candidate {
			return "", false
		}
		candidate = parent
	}
}

// trimFile rewrites the log at path to the lines kept against root, through a file beside it renamed over it, so the
// log is either whole or trimmed and never cut. A file that isn't a test log is left as it was.
func trimFile(path string, root string) error {
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return readError
	}
	if !bytes.HasPrefix(contents, []byte(logHeader)) {
		return nil
	}
	trimmed := keptLines(contents, root, filepath.Base(path) != goLogName)
	if len(trimmed) == len(contents) {
		return nil
	}
	written, createError := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".trimmed-*")
	if createError != nil {
		return createError
	}
	_, writeError := written.Write(trimmed)
	closeError := written.Close()
	if writeError == nil {
		writeError = closeError
	}
	if writeError == nil {
		writeError = os.Rename(written.Name(), path)
	}
	if writeError != nil {
		// Ignored: the file beside the log is the only thing left, and a stray one changes no result.
		_ = os.Remove(written.Name())
	}
	return writeError
}

// keptLines is the test log contents with every line dropped that go's reading skips against the module at root
// (lineReader), or with skippedOnce every repeat of one. Every other line, the header among them, is kept in its order,
// and a last line with no newline is kept as written, so go reads it as it would have.
func keptLines(contents []byte, root string, skippedOnce bool) []byte {
	goReads := lineReader(root)
	// Each names an absolute path, so one line says all that its repeats do, wherever the test then stood.
	seen := map[string]bool{}
	kept := make([]byte, 0, len(contents))
	rest := contents
	for len(rest) > 0 {
		end := bytes.IndexByte(rest, '\n')
		if end < 0 {
			kept = append(kept, rest...)
			break
		}
		line := rest[:end+1]
		rest = rest[end+1:]
		text := string(line[:end])
		if !goReads(text) {
			if !skippedOnce || seen[text] {
				continue
			}
			seen[text] = true
		}
		kept = append(kept, line...)
	}
	return kept
}

// KeptLines is lines, a test log's lines each without its newline, less those go would skip: what Trim leaves in go's
// own log, whatever this one is named, for a reader that judges a failed run, whose log Trim leaves whole. directory is
// the package's, where its binary started, whose module's root the lines are read against; in no module every line is
// kept, as Trim keeps them.
func KeptLines(lines []string, directory string) []string {
	root, inModule := moduleRoot(directory)
	if !inModule {
		return lines
	}
	goReads := lineReader(root)
	kept := []string{}
	for _, line := range lines {
		if goReads(line) {
			kept = append(kept, line)
		}
	}
	return kept
}

// lineReader is whether go's reading of a test log against the module at root reads a line, handed without its newline,
// rather than skips it: every line but an open or a stat of an absolute path outside the module, lexically and through
// any symbolic link of the path or of root.
func lineReader(root string) func(line string) bool {
	resolvedRoot := resolved(root)
	// A test opens the same files again and again, so each path is resolved once.
	resolvedPaths := map[string]string{}
	return func(line string) bool {
		operation, name, found := strings.Cut(line, " ")
		if !found || (operation != "open" && operation != "stat") || !filepath.IsAbs(name) {
			return true
		}
		resolvedPath, seen := resolvedPaths[name]
		if !seen {
			resolvedPath = resolved(name)
			resolvedPaths[name] = resolvedPath
		}
		return inDirectory(name, root) || inDirectory(resolvedPath, root) || inDirectory(name, resolvedRoot) ||
			inDirectory(resolvedPath, resolvedRoot)
	}
}

// resolved is path with its symbolic links followed, or path itself when it has none or can't be followed, as go's
// search.InDir reads a path it compares.
func resolved(path string) string {
	followed, followError := filepath.EvalSymlinks(path)
	if followError != nil {
		return path
	}
	return followed
}

// inDirectory is whether path is directory or under it, by its spelling. It says yes wherever go's
// str.HasFilePathPrefix does: on Windows it reads the whole path without case, where go reads only the volume so,
// which can only keep a line go would skip.
func inDirectory(path string, directory string) bool {
	spelledPath, spelledDirectory := path, directory
	if runtime.GOOS == "windows" {
		spelledPath, spelledDirectory = strings.ToLower(path), strings.ToLower(directory)
	}
	if spelledPath == spelledDirectory {
		return true
	}
	if !strings.HasSuffix(spelledDirectory, string(filepath.Separator)) {
		spelledDirectory += string(filepath.Separator)
	}
	return strings.HasPrefix(spelledPath, spelledDirectory)
}
