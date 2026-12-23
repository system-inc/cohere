// Package format is cohere-go's fix phase: gofmt over every file in scope, run before the load so the load
// reads the formatted tree. A run either rewrites what gofmt would change or, for `--no-fix`, writes nothing
// and says where each file would change, which cohere-go reports as one finding per file at that line. A run that
// rewrites may also wrap each file's long lines once the load has found the types sound, through RunWrap and
// Options.Wrap, keeping the wrap only when it is provably the same program and gofmt leaves it as it is. cohere-go's
// rename, which runs after the wrap, wraps the files it rewrote in memory through WrapSource and writes them through
// WriteAllAtomically, the same steps. Every write is of a file inside the run's root (write_root.WriteRoot): one
// reached through a link to somewhere outside it is checked and never written, and named in Result.Withheld. And every
// write is of a file that still holds the bytes it was made from (Rewrite): one somebody saved while the run was on
// keeps what they saved.
//
// A formatter that formatted nothing must never read like one that found everything already correct, so
// every file a run is handed comes back accounted for: already formatted, changed, not formatted with its
// reason, or skipped as generated.
package format

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"go/ast"
	goformat "go/format"
	"go/parser"
	"go/printer"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/system-inc/cohere/internal/edit/write_root"
	"github.com/system-inc/cohere/internal/go_language/bounded"
	"github.com/system-inc/cohere/internal/go_language/line_wrap"
)

// Options says what a run does with the files gofmt would change.
type Options struct {
	// Write rewrites each file gofmt would change. Unset, the run is the check `--no-fix` asks for: it reports
	// every file gofmt would change and writes nothing, so the zero value never touches a project.
	Write bool

	// KeepOutput formats in memory, for a run that does not write: each file Run or RunWrap would change comes back
	// with what a writing run would write in ChangedFile.Output, and nothing is written. The editor's save is that
	// run, whose file is the buffer it holds and not the disk's. Unset, a check keeps no output, since `--no-fix` over
	// a tree would hold every changed file's for nothing.
	KeepOutput bool

	// Root is where Write may write: a file whose real path is outside it is left as it was and named in
	// Result.Withheld. The zero WriteRoot refuses every write. A check never asks it, nor does the editor's save, which
	// writes nothing.
	Root write_root.WriteRoot

	// SingleThreaded formats one file at a time, for `--single-threaded`.
	SingleThreaded bool

	// Known is the verdicts of files gofmt had nothing to do to in an earlier run, read in place of formatting a
	// file whose bytes are the same, and given what this run learns. Nil formats every file.
	Known *KnownFiles

	// Held is the bytes the run holds of a file, as load.Held gives them, false when it holds none, read in place of
	// the disk by a run that does not write, so a check opens no file the run already read. A run that writes reads the
	// disk, so a rewrite never starts from bytes older than the file it replaces, and asks this only whether another
	// run formatted the file first (Result.FormattedFirst). Nil reads every file from disk.
	Held func(file string) ([]byte, bool)

	// Wrap is the long-line wrap RunWrap asks of each file, under Write only: a check leaves long lines to the lint
	// phase, which reports them as the rule's findings. It is handed a file's name and gofmt's output, and says what
	// it would write instead. WrapSource keeps that only when it is the same program as gofmt's output
	// (line_wrap.Equivalent) and gofmt leaves it as it is; otherwise the file keeps gofmt's output and is named in
	// Result.WrapDeclined, and the long lines stay findings. Run never asks it.
	Wrap func(file string, formatted []byte) Wrapping
}

// Source is one file RunWrap is handed: its path, and its bytes as gofmt left them.
type Source struct {
	File     string
	Contents []byte
}

// Wrapping is what Options.Wrap would make of one file's formatted text.
type Wrapping struct {
	// Output is the wrapped text, nil when the wrap leaves the file as gofmt has it.
	Output []byte

	// Lines is how many long lines Output brings within the limit, at least one whenever Output is set.
	Lines int

	// Declined is why the wrap gave up on a file it set out to change, a check of its own that failed. Empty when
	// it had nothing to do or Output is set.
	Declined string
}

// ChangedFile is a file gofmt changed, or would change under a check, or whose long lines RunWrap wrapped.
type ChangedFile struct {
	File string

	// Formatted is whether gofmt changed the file, which Run sets, and RunWrap never does.
	Formatted bool

	// WrappedLines is how many long lines RunWrap's wrap brought within the limit, none from Run.
	WrappedLines int

	// Written is whether the run rewrote the file, which only a run with Options.Write does.
	Written bool

	// Output is what a writing run would have written, gofmt's or the wrap's, set only by a run with
	// Options.KeepOutput, which writes nothing.
	Output []byte

	// FirstDifferingLine is the 1-based line of the original file where the output first differs, the line a check's
	// finding points at.
	FirstDifferingLine int
}

// WrapDeclinedFile is a file whose wrap the run did not keep, and why. The file holds gofmt's output.
type WrapDeclinedFile struct {
	File   string
	Reason string
}

// WithheldFile is a file the run would have written and did not, since its real path, RealPath, is outside the run's
// root (write_root.OutsideRootError). It holds what it held before the run.
type WithheldFile struct {
	File     string
	RealPath string
}

// NotFormattedFile is a file the run could not format, and why: it could not be read, it does not parse, or
// the formatted result could not be written. The file is left as it was.
type NotFormattedFile struct {
	File   string
	Reason string
}

// Result is one run. Each list keeps the order the files were given in, so the same input always reads the same
// whatever order the files finished in.
type Result struct {
	// FilesConsidered is every file the run was handed. Each is in exactly one of Changed, NotFormatted, Generated
	// and WrapDeclined, or none of them when the run would leave it as it is, but a file Withheld: Run names it in
	// Changed too, not Written, as a check would, and RunWrap in Withheld alone.
	FilesConsidered int

	Changed      []ChangedFile
	NotFormatted []NotFormattedFile

	// WrapDeclined is the files whose wrap RunWrap did not keep, each holding gofmt's output.
	WrapDeclined []WrapDeclinedFile

	// Withheld is the files a run that writes would have written and did not, since each is outside Options.Root.
	Withheld []WithheldFile

	// Generated is the files skipped as generated, by the rule go/ast.IsGenerated reads: a comment line
	// `// Code generated ... DO NOT EDIT.` before the package clause. Their output is their generator's, so
	// they are neither formatted nor reported.
	Generated []string

	// FormattedFirst is the files another run formatted before this one that writes reached them: each holds on disk
	// what gofmt makes of the bytes Options.Held gives, so there was nothing left to write. A caller that goes on from
	// the bytes it holds reads these again first, as it does the ones in Changed. A file somebody saved with anything
	// else is not one: the caller read the tree before that save, and what it knows of the file is of what it read.
	FormattedFirst []string

	// Known counts the files answered from Options.Known rather than formatted, or for RunWrap rather than wrapped,
	// each one the run left as it was, or skipped as generated, when it last saw the same bytes.
	Known int
}

// outcome is what a run did with one file: at most one of changed, notFormatted, generated and wrapDeclined is set,
// and none for a file the run would leave as it is. withheld is set beside changed by Run, and alone by RunWrap.
type outcome struct {
	changed      *ChangedFile
	notFormatted *NotFormattedFile
	generated    bool
	wrapDeclined *WrapDeclinedFile
	withheld     *WithheldFile

	// known is a file answered from Options.Known.
	known bool

	// formattedFirst is a file another run formatted before this one reached it.
	formattedFirst bool
}

// Run formats files, which are absolute paths, as many at once as there are cores unless
// options.SingleThreaded, since each file is formatted on its own. It never wraps a long line: that is RunWrap's, once
// the load has found the types sound.
func Run(files []string, options Options) Result {
	outcomes := make([]outcome, len(files))
	bounded.ForEach(len(files), options.SingleThreaded, func(index int) {
		original, readError := readOriginal(files[index], options)
		if readError != nil {
			outcomes[index] = notFormatted(files[index], fmt.Sprintf("it cannot be read: %v", readError))
			return
		}
		outcomes[index] = formatFile(files[index], original, options)
		outcomes[index].formattedFirst = options.Write && formattedFirst(files[index], original, options.Held)
	})
	return collect(files, outcomes)
}

// RunWrap wraps the long lines of sources, files gofmt formatted, through options.Wrap and WrapSource, and writes each
// wrap it keeps, as many at once as there are cores unless options.SingleThreaded. A file options.Known holds as one
// the wrap leaves as it is is not asked again. Changed is the files it wrote, each with Formatted unset, since gofmt's
// changes were Run's, and WrapDeclined the files whose wrap it did not keep, which hold gofmt's output still. Under
// options.KeepOutput it writes nothing and Changed carries each wrap it kept. Without options.Wrap, or without either
// options.Write or options.KeepOutput, it does nothing, since a check leaves long lines to the lint phase.
func RunWrap(sources []Source, options Options) Result {
	files := make([]string, len(sources))
	for index, source := range sources {
		files[index] = source.File
	}
	outcomes := make([]outcome, len(sources))
	if (options.Write || options.KeepOutput) && options.Wrap != nil {
		bounded.ForEach(len(sources), options.SingleThreaded, func(index int) {
			outcomes[index] = wrapFile(sources[index], options)
		})
	}
	return collect(files, outcomes)
}

// collect is the Result of a run over files, from each file's outcome, in the order the files were given.
func collect(files []string, outcomes []outcome) Result {
	result := Result{FilesConsidered: len(files)}
	for index, file := range files {
		if outcomes[index].known {
			result.Known++
		}
		if outcomes[index].formattedFirst {
			result.FormattedFirst = append(result.FormattedFirst, file)
		}
		if outcomes[index].wrapDeclined != nil {
			result.WrapDeclined = append(result.WrapDeclined, *outcomes[index].wrapDeclined)
		}
		if outcomes[index].withheld != nil {
			result.Withheld = append(result.Withheld, *outcomes[index].withheld)
		}
		switch {
		case outcomes[index].changed != nil:
			result.Changed = append(result.Changed, *outcomes[index].changed)
		case outcomes[index].notFormatted != nil:
			result.NotFormatted = append(result.NotFormatted, *outcomes[index].notFormatted)
		case outcomes[index].generated:
			result.Generated = append(result.Generated, file)
		}
	}
	return result
}

// gofmtBuffers are the buffers formatFile has gofmt print into, each one file's from its print until formatFile
// returns, so a run grows one buffer a worker to the size of the files it formats rather than one for every file.
// Each waits in the pool empty.
var gofmtBuffers = sync.Pool{New: func() any { return new(bytes.Buffer) }}

// gofmtBufferKeptBytes is the largest buffer gofmtBuffers takes back: one an unusually large file grew is let go, so
// the pool never holds that much for every worker while the run formats ordinary files.
const gofmtBufferKeptBytes = 256 << 10

// formatFile formats one file, whose bytes original is (readOriginal), writing the result under options.Write and
// keeping it under options.KeepOutput, unless options.Known says what the run made of the same bytes before. A write
// options.Root refuses leaves the file changed and not written, as a check reports it, and withheld; it is never
// known, since gofmt would change it.
func formatFile(file string, original []byte, options Options) outcome {
	var digest [sha256.Size]byte
	if options.Known != nil {
		digest = sha256.Sum256(original)
		if verdict, held := options.Known.verdict(digest, false); held {
			return outcome{generated: verdict == VerdictGenerated, known: true}
		}
	}

	// The package clause and the comments above it are all the generated rule reads. A parse that stops there
	// also refuses what gofmt refuses and format.Source does not: a file with no package clause, which
	// format.Source would format as a fragment of declarations. Its one reader is ast.IsGenerated, which reads the
	// comments and the clause's place and never the objects or scope a resolution would build.
	headerMode := parser.PackageClauseOnly | parser.ParseComments | parser.SkipObjectResolution
	header, headerError := parser.ParseFile(token.NewFileSet(), "", original, headerMode)
	if headerError != nil {
		return notFormatted(file, fmt.Sprintf("it does not parse: %v", headerError))
	}
	if ast.IsGenerated(header) {
		if options.Known != nil {
			options.Known.learn(digest, VerdictGenerated)
		}
		return outcome{generated: true}
	}

	buffer, isBuffer := gofmtBuffers.Get().(*bytes.Buffer)
	if !isBuffer {
		// Only formatFile puts into gofmtBuffers, and only buffers; its New makes one when it holds none.
		buffer = new(bytes.Buffer)
	}
	// formatted is buffer's bytes, so every reader of it below is done by the time this runs: the comparisons, the
	// write, which copies it into the file, and Output, which is a copy of its own.
	defer func() {
		if buffer.Cap() <= gofmtBufferKeptBytes {
			buffer.Reset()
			gofmtBuffers.Put(buffer)
		}
	}()
	formatted, formatError := gofmtSettled(original, buffer)
	if formatError != nil {
		return notFormatted(file, formatFailureReason(formatError))
	}
	if bytes.Equal(formatted, original) {
		if options.Known != nil {
			options.Known.learn(digest, VerdictUnchanged)
		}
		return outcome{}
	}
	changed := &ChangedFile{File: file, Formatted: true, FirstDifferingLine: firstDifferingLine(original, formatted)}
	if options.KeepOutput && !options.Write {
		// A copy, since formatted is the pooled buffer's and the next file formatted prints over it.
		changed.Output = bytes.Clone(formatted)
	}
	if options.Write {
		writeError := WriteAtomically(options.Root, file, Rewrite{From: original, To: formatted})
		var outside *write_root.OutsideRootError
		if errors.As(writeError, &outside) {
			return outcome{changed: changed, withheld: &WithheldFile{File: file, RealPath: outside.RealPath}}
		}
		if writeError != nil {
			return notFormatted(file, fmt.Sprintf("it cannot be written: %v", writeError))
		}
		changed.Written = true
	}
	return outcome{changed: changed}
}

// gofmtPrinterMode and gofmtTabWidth are go/format's printer settings, which are cmd/gofmt's, copied since go/format
// keeps them to itself. gofmtNormalizeNumbers is go/format's printerNormalizeNumbers, a mode go/printer reserves for
// go/format and cmd/gofmt and exports no name for: it prints number literals' prefixes and exponents in their one
// canonical spelling. TestGofmtSourceIsGoFormatsOutputWherePrintingDiffers holds these to go/format's output, and
// repository_corpus's TestGofmtSourceIsGoFormatsOutputForEveryGoFile holds a run to it over every Go file of cohere.
const (
	gofmtNormalizeNumbers = 1 << 30
	gofmtPrinterMode      = printer.UseSpaces | printer.TabIndent | gofmtNormalizeNumbers
	gofmtTabWidth         = 8
)

// gofmtSource is go/format.Source's output for original, a file whose package clause parses, printed into output,
// which must be empty, and returned as output's bytes, good until output is written again. It is Source's path for a
// whole file, the same parse, import sort and print, with the print into a buffer the caller keeps rather than one of
// its own. A file that does not parse fails with the parse's error, which is Source's too: Source tries a file as a
// fragment only when the error is that it lacks a package clause, and this one has one.
func gofmtSource(original []byte, output *bytes.Buffer) ([]byte, error) {
	fileSet := token.NewFileSet()
	syntax, parseError := parser.ParseFile(fileSet, "", original, parser.ParseComments|parser.SkipObjectResolution)
	if parseError != nil {
		return nil, parseError
	}
	ast.SortImports(fileSet, syntax)
	// gofmt's output is about as long as its input, so one growth up front spares the print growing as it goes.
	output.Grow(len(original) + 1024)
	configuration := printer.Config{Mode: gofmtPrinterMode, Tabwidth: gofmtTabWidth}
	if printError := configuration.Fprint(output, fileSet, syntax); printError != nil {
		return nil, printError
	}
	return output.Bytes(), nil
}

// gofmtMaximumPasses bounds gofmtSettled. The layout known to need a second pass settles on it; the bound stops one
// gofmt would change on every pass, which no file is known to hold.
const gofmtMaximumPasses = 4

// gofmtSettled is gofmtSource's output for original, printed again until gofmt leaves it as it is, into output, which
// must be empty, and good until output is written again. One pass is not always enough, since go/printer is not
// idempotent everywhere: a function literal whose signature it breaks across lines, an inline struct parameter it
// expands, has its body joined onto the signature's closing line, as in `}) int { return f(` with the call's
// arguments below it, because the printer measures the signature from the column it started at, from a line it has
// since left, and reads a negative width that fits any body. The next pass reads that signature as several lines and
// gives the body its own lines again (#45rk79x). A fix that wrote the first pass would leave a file the check, one pass
// over what was written, still reports, so a fix writes the layout gofmt keeps, and a second fix changes nothing.
func gofmtSettled(original []byte, output *bytes.Buffer) ([]byte, error) {
	formatted, formatError := gofmtSource(original, output)
	previous := original
	for passes := 1; formatError == nil && !bytes.Equal(formatted, previous); passes++ {
		if passes == gofmtMaximumPasses {
			return nil, fmt.Errorf("gofmt changes its own output on each of %d passes", gofmtMaximumPasses)
		}
		// A copy, since formatted is output's bytes, which the next pass prints over.
		previous = bytes.Clone(formatted)
		output.Reset()
		formatted, formatError = gofmtSource(previous, output)
	}
	return formatted, formatError
}

// formattedFirst is whether onDisk, file's bytes on disk, are what gofmt makes of the bytes held gives for it, and not
// those bytes themselves: another run read the same file and wrote it first. It formats only a file whose bytes differ.
func formattedFirst(file string, onDisk []byte, held func(file string) ([]byte, bool)) bool {
	if held == nil {
		return false
	}
	contents, isHeld := held(file)
	if !isHeld || bytes.Equal(contents, onDisk) {
		return false
	}
	formatted, formatError := gofmtSettled(contents, new(bytes.Buffer))
	return formatError == nil && bytes.Equal(formatted, onDisk)
}

// readOriginal is the bytes Run formats: the run's held bytes of file under a check, when it holds them, and
// the disk's otherwise. A run that writes always reads the disk, the bytes its rewrite replaces.
func readOriginal(file string, options Options) ([]byte, error) {
	if !options.Write && options.Held != nil {
		if contents, held := options.Held(file); held {
			return contents, nil
		}
	}
	return os.ReadFile(file)
}

// wrapFile wraps one file gofmt formatted and writes the wrap WrapSource keeps, or under options.KeepOutput without
// options.Write keeps it unwritten, unless options.Known holds the same bytes as a file the wrap leaves as it is. A
// file whose wrap is declined, or cannot be written, keeps gofmt's output and is named with why; it is never known, so
// the next run tries it again and says again why it was not kept. A write options.Root refuses is withheld, neither
// changed nor declined: the wrap was kept, and the file is not this run's to write.
func wrapFile(source Source, options Options) outcome {
	var digest [sha256.Size]byte
	if options.Known != nil {
		digest = sha256.Sum256(source.Contents)
		if _, held := options.Known.verdict(digest, true); held {
			return outcome{known: true}
		}
	}
	output, lines, declined := WrapSource(source.File, source.Contents, options.Wrap)
	if declined != "" {
		return outcome{wrapDeclined: &WrapDeclinedFile{File: source.File, Reason: declined}}
	}
	if bytes.Equal(output, source.Contents) {
		if options.Known != nil {
			options.Known.learn(digest, VerdictWrapUnchanged)
		}
		return outcome{}
	}
	if !options.Write {
		return outcome{changed: &ChangedFile{File: source.File, WrappedLines: lines, Output: output,
			FirstDifferingLine: firstDifferingLine(source.Contents, output)}}
	}
	writeError := WriteAtomically(options.Root, source.File, Rewrite{From: source.Contents, To: output})
	var outside *write_root.OutsideRootError
	if errors.As(writeError, &outside) {
		return outcome{withheld: &WithheldFile{File: source.File, RealPath: outside.RealPath}}
	}
	if writeError != nil {
		return outcome{wrapDeclined: &WrapDeclinedFile{File: source.File,
			Reason: fmt.Sprintf("the wrap could not be written: %v", writeError)}}
	}
	return outcome{changed: &ChangedFile{File: source.File, WrappedLines: lines, Written: true,
		FirstDifferingLine: firstDifferingLine(source.Contents, output)}}
}

// WrapSource is what a run writes of a wrap of formatted, gofmt's output of file, as wrap makes it: the wrap's text and
// the lines it brought within the limit when it is the same program and gofmt leaves it as it is, and otherwise
// formatted, with why the wrap was not kept unless it had nothing to do. It reads and writes nothing, so a step that
// holds a file's bytes in memory wraps them through the same checks RunWrap makes.
func WrapSource(file string, formatted []byte, wrap func(file string, formatted []byte) Wrapping) (
	output []byte, lines int, declined string,
) {
	return keptWrap(formatted, wrap(file, formatted))
}

// keptWrap is WrapSource of a wrapping already made.
func keptWrap(formatted []byte, wrapping Wrapping) (output []byte, lines int, declined string) {
	if wrapping.Declined != "" {
		return formatted, 0, wrapping.Declined
	}
	if wrapping.Output == nil || bytes.Equal(wrapping.Output, formatted) {
		return formatted, 0, ""
	}
	if wrapping.Lines < 1 {
		return formatted, 0, "the wrap changed the file and brought no long line within the limit"
	}
	if equivalentError := line_wrap.Equivalent(formatted, wrapping.Output); equivalentError != nil {
		return formatted, 0, fmt.Sprintf("the wrap is not the same program: %v", equivalentError)
	}
	reformatted, reformatError := goformat.Source(wrapping.Output)
	if reformatError != nil {
		return formatted, 0, fmt.Sprintf("gofmt cannot format the wrap: %v", reformatError)
	}
	if !bytes.Equal(reformatted, wrapping.Output) {
		return formatted, 0, fmt.Sprintf("gofmt would change the wrap from line %d",
			firstDifferingLine(wrapping.Output, reformatted))
	}
	return wrapping.Output, wrapping.Lines, ""
}

// notFormatted is the outcome for a file left as it was, and why.
func notFormatted(file, reason string) outcome {
	return outcome{notFormatted: &NotFormattedFile{File: file, Reason: reason}}
}

// formatFailureReason says why format.Source refused a file whose package clause parsed: almost always a parse
// error, in gofmt's own words, and otherwise whatever the printer said.
func formatFailureReason(formatError error) string {
	var parseErrors scanner.ErrorList
	if errors.As(formatError, &parseErrors) {
		return fmt.Sprintf("it does not parse: %v", formatError)
	}
	return fmt.Sprintf("gofmt could not print it: %v", formatError)
}

// firstDifferingLine is the 1-based line of original where formatted first differs. Lines are compared with their
// newlines, so a last line missing its newline differs on that line, and a blank line gofmt drops is reported
// where it stands. The answer is never past original's last line, since a finding must point into the file.
func firstDifferingLine(original, formatted []byte) int {
	originalLines := slices.Collect(bytes.Lines(original))
	formattedLines := slices.Collect(bytes.Lines(formatted))
	for index, line := range originalLines {
		if index >= len(formattedLines) || !bytes.Equal(line, formattedLines[index]) {
			return index + 1
		}
	}
	// Every original line survived and gofmt only added after them, which it does not do to a file that parses.
	return max(1, len(originalLines))
}

// WriteAtomically puts rewrite's bytes in file through a temporary file beside it and a rename, so an interrupted
// run leaves the old file or the new one, never half of either. The temporary file takes the file's permissions
// before the rename makes it the file. A symbolic link is written through to its target, and stays a link, but only
// to a target inside root: one outside it is refused with a *write_root.OutsideRootError, and nothing is written. A
// file that no longer holds the bytes rewrite was made from is refused with a *ChangedFileError, and keeps what it
// holds, unless it holds rewrite's own bytes already, which another run wrote first and which leaves nothing to do.
//
// Nothing is synced to disk: the rename already guards against the run being stopped, and a sync per file
// would cost every run to guard against the machine losing power mid-write.
func WriteAtomically(root write_root.WriteRoot, file string, rewrite Rewrite) error {
	staged, stageError := stage(root, file, rewrite)
	if stageError != nil {
		return stageError
	}
	_, placeError := putInPlace(staged)
	return placeError
}

// writesRefused is set once this process answers an editor's save (RefuseWrites), after which every write of a file
// through this package is refused.
var writesRefused atomic.Bool

// RefuseWrites refuses, for the rest of the process, every write of a file through this package, which is every write
// of a source file cohere-go makes: gofmt's, the long-line wrap's and the rename's all stage the new contents first
// (stage). The editor's save is such a process: the file it formats is a buffer the editor holds unsaved, and the disk
// is the user's, so a phase that wrote there, one added later included, would overwrite the file under the editor.
// Process-wide, since cohere-go runs one project per process, so a test running a writing run in process never
// calls it.
func RefuseWrites() {
	writesRefused.Store(true)
}

// WritesRefused reports whether RefuseWrites was called in this process.
func WritesRefused() bool {
	return writesRefused.Load()
}

// stagedFile is a file's new contents written to a temporary file beside it, not yet renamed into place.
type stagedFile struct {
	// file is the file as the run names it, target the same file through any symbolic link, and temporary the file
	// beside target holding the new contents.
	file      string
	target    string
	temporary string

	// rewrite is the bytes the new contents were made from, which target must still hold when temporary takes its
	// place, and the new contents.
	rewrite Rewrite
}

// stage writes rewrite's bytes to a temporary file beside file, through any symbolic link, with the file's permissions,
// and removes it again when it cannot be filled. It is the one step every write of a project file passes through, so
// it is where a file outside root is refused, once its link is resolved and before anything is created beside it, and
// a file the run left out of what is its own (write_root.WriteRoot.Excluding). A
// process that answers an editor's save (RefuseWrites) refuses first, before the root is asked, since a save writes
// no file by design, inside the root or out.
func stage(root write_root.WriteRoot, file string, rewrite Rewrite) (stagedFile, error) {
	if writesRefused.Load() {
		return stagedFile{}, fmt.Errorf("%s was not written, since this process answers an editor's save, which "+
			"writes no file", file)
	}
	target, resolveError := filepath.EvalSymlinks(file)
	if resolveError != nil {
		return stagedFile{}, fmt.Errorf("resolving %s: %w", file, resolveError)
	}
	if !root.Holds(target) {
		return stagedFile{}, &write_root.OutsideRootError{File: file, RealPath: target}
	}
	if reason, excluded := root.Excluded(file, target); excluded {
		return stagedFile{}, &write_root.ExcludedFileError{File: file, Reason: reason}
	}
	information, statError := os.Stat(target)
	if statError != nil {
		return stagedFile{}, fmt.Errorf("reading the mode of %s: %w", target, statError)
	}
	temporary, createError := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".cohere-format-*")
	if createError != nil {
		// The cause alone: the temporary file's name is random, and the file it would sit beside is named already.
		var pathError *os.PathError
		if errors.As(createError, &pathError) {
			createError = pathError.Err
		}
		return stagedFile{}, fmt.Errorf("creating a temporary file beside %s: %w", target, createError)
	}
	if fillError := fillTemporary(temporary, rewrite.To, information.Mode().Perm()); fillError != nil {
		// Ignored: the temporary file is ours and half written, and the error worth returning is the fill's.
		_ = os.Remove(temporary.Name())
		return stagedFile{}, fillError
	}
	return stagedFile{file: file, target: target, temporary: temporary.Name(), rewrite: rewrite}, nil
}

// awaits is whether a staged file's target still holds the bytes its new contents were made from, so it waits to be
// written. It is false with no error for one that holds the new contents already: another run over the same tree wrote
// them first. Any other target changed, and the error is the *ChangedFileError naming it, or why it could not be read.
// A target removed since is one that changed: putting the new contents there would bring back a file somebody deleted.
func awaits(staged stagedFile) (bool, error) {
	held, readError := os.ReadFile(staged.target)
	switch {
	case errors.Is(readError, fs.ErrNotExist):
		return false, &ChangedFileError{File: staged.file}
	case readError != nil:
		return false, fmt.Errorf("reading %s before writing it: %w", staged.target, readError)
	case bytes.Equal(held, staged.rewrite.From):
		return true, nil
	case bytes.Equal(held, staged.rewrite.To):
		return false, nil
	}
	return false, &ChangedFileError{File: staged.file}
}

// putInPlace renames a staged file's temporary over its target, and removes the temporary when it does not. It is the
// one step that replaces a project file, so it is where a file that changed since its new contents were made is refused
// (awaits), read here, right before the rename, and never only when the write was staged. A save that lands between
// that read and the rename is still lost, since no rename asks what it replaces. It reports whether it placed the file,
// false with no error for one that held the new contents already.
func putInPlace(staged stagedFile) (bool, error) {
	if waiting, changedError := awaits(staged); !waiting {
		// Ignored: the temporary file is ours, and the error worth returning is why its target was left alone.
		_ = os.Remove(staged.temporary)
		return false, changedError
	}
	if renameError := os.Rename(staged.temporary, staged.target); renameError != nil {
		// Ignored: the temporary file is ours, and the error worth returning is the rename's.
		_ = os.Remove(staged.temporary)
		return false, fmt.Errorf("renaming %s over %s: %w", staged.temporary, staged.target, renameError)
	}
	return true, nil
}

// fillTemporary writes contents to temporary, gives it permissions, and closes it, which it does whatever else
// failed.
func fillTemporary(temporary *os.File, contents []byte, permissions os.FileMode) error {
	_, writeError := temporary.Write(contents)
	chmodError := temporary.Chmod(permissions)
	closeError := temporary.Close()
	switch {
	case writeError != nil:
		return fmt.Errorf("writing %s: %w", temporary.Name(), writeError)
	case chmodError != nil:
		return fmt.Errorf("setting the mode of %s: %w", temporary.Name(), chmodError)
	case closeError != nil:
		return fmt.Errorf("closing %s: %w", temporary.Name(), closeError)
	}
	return nil
}
