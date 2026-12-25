package driver

import (
	"errors"
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/format/format_files"
	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/format/printing"
)

// fileFormatter formats one file's text, or says it could not.
//
// This is the narrowest possible surface onto whichever formatter the pipeline runs, and it is an
// interface rather than a direct call for a reason that is about this tree rather than about
// abstraction taste: the child that will implement it does not exist in-tree yet. Naming the shape
// lets the seam, the outcome mapping, and every fixture around it be written and tested now, and
// lets the real formatter drop in as one line when it lands. The alternative was inferring the
// concrete package's signature from a message, which is exactly what produced `internal/differential`.
//
// Three outcomes, which is what @system_cohere_format reports and fewer than the four the native
// formatter reports:
//
//   - formatted text, no error   the transform's result
//   - an error                   the formatter could not produce output, whether because the source
//     did not parse or because the formatter itself failed
//   - Handles returning false    the child does not format that file type at all
//
// The child never signals "nothing to do" by returning its input unchanged. That is
// indistinguishable from "already correctly formatted", so a formatter that silently handled
// nothing would report a whole tree as clean. Same class as the `\p{...}` bug that returned false
// for every character without throwing: the dangerous failures do not announce themselves.
type fileFormatter interface {
	// Format returns the formatted text, or an error.
	Format(fileName string, text string) (string, error)

	// Handles reports whether the child formats a file's type at all.
	//
	// Separate from Format rather than folded into it as an error, because the caller needs the
	// answer before deciding whether a file belongs in the candidate set, and asking by attempting a
	// format would mean running the formatter to learn it should not have.
	Handles(fileName string) bool

	// Enumerate walks a project root and returns every file the child would format, with an account
	// of what the walk removed at each step.
	//
	// It belongs on the child rather than in the pipeline because it is extension and ignore-file
	// knowledge, the same knowledge Handles already encodes. The pipeline decides which of those
	// files are in scope; the child decides which files are formattable at all.
	Enumerate(root string) (format_files.Enumeration, error)

	// EnumerateGovernedBy walks root, a repository below governing, as a directory of governing's walk is walked:
	// root's own git rules, and the ignore layers of the settings governing governing
	// (format_files.EnumerateGovernedBy). The nested pass walks a submodule this way, so it gets what a plain folder
	// gets (#s1jv8bs).
	EnumerateGovernedBy(root string, governing string) (format_files.Enumeration, error)

	// OptionsFingerprint names the options a file formats with, so the format record can tell bytes
	// formatted under one config from the same bytes under another. A config edit changes the
	// fingerprint of every file it reaches, and each of those files is formatted again.
	OptionsFingerprint(fileName string) (string, error)
}

// treeFormatter is a formatter that can take a tree of the text the fix pass's guard already parsed,
// rather than parsing the same bytes again (edit.Transform). The native formatter is one; a child that is
// not is handed text alone, as before.
type treeFormatter interface {
	FormatParsed(fileName string, text string, parsed *ast.SourceFile) (string, error)
}

// unparseableSkipReason is the skip a file that does not parse gets. Every run that formats counts it as a file it
// could not check (see formatOnlyUnchecked and reportUnparsed), where every other skip is a file the formatter was
// never asked about.
const unparseableSkipReason = "the file does not parse, so there is nothing to format"

// freedDirectiveSkipReason is the skip a file gets when formatting it would bring a `@ts-ignore` or a
// `@ts-expect-error` to code it doesn't reach (native.FreedDirectiveError). It's reported as a file that does not parse
// is, since the run knows nothing of its formatting.
const freedDirectiveSkipReason = "formatting it could hide a type error, so it is left as it is"

// isUnreadSkip is whether a skip is about the file, which somebody has to mend before it can be formatted.
func isUnreadSkip(reason string) bool {
	return reason == unparseableSkipReason || reason == freedDirectiveSkipReason
}

// formatPassLimit bounds how many times one file is formatted while its text keeps changing. Every
// non-idempotent input measured on a large project settled on the second pass, so a third that still changes
// something is a printer defect to report, not a file to keep formatting.
const formatPassLimit = 3

// formatTransform adapts a formatter to the fix pass's whole-text transform.
//
// The fix pass owns what lands on disk, so formatting arrives as a transform rather than writing
// on its own. Two components writing the same file in one run is precisely the failure the fix
// pass exists to prevent, and building that into the pipeline that contains it would be a poor
// joke.
//
// It runs after fixes have converged, which is not arbitrary: fixes are semantic and change what the
// correct formatting is, so formatting first would leave every later fix mis-formatted and want a
// re-format. Formatting is total and idempotent, so running it last converges in one shot regardless
// of what the fixes did.
//
// The whole job here is keeping outcomes distinct that a careless adapter would collapse. A skip and
// a failure mean opposite things to a reader: one says the formatter chose not to look, the other
// says it looked and broke. Collapsing either into "returned the text unchanged" makes a formatter
// that never ran indistinguishable from a tree that was already correct, which is the ambiguity the
// coverage line exists to destroy.
func formatTransform(formatter fileFormatter) edit.Transform {
	return func(fileName string, text string, parsed *ast.SourceFile) (string, error) {
		if formatter == nil {
			// Said as what happened. A nil formatter is a run that did not ask to format, and every repository
			// cohere gates has a format block, so "no formatter is configured" was false on every plain
			// --no-fix run: `11 not formatted (11 no formatter is configured)` on a project that has one.
			return "", fmt.Errorf("%w: not requested", edit.ErrorSkipped)
		}

		if !formatter.Handles(fileName) {
			return "", fmt.Errorf(
				"%w: %s is not a file type the formatter handles",
				edit.ErrorSkipped,
				extensionOf(fileName),
			)
		}

		// Formatted until the text stops changing, not once. Prettier is not idempotent on every input,
		// and the native printers match it pass for pass, so one pass can leave a file a second pass
		// still rewrites. A writing run that formats once then fails its own `--no-fix` check on the
		// file it just wrote. An already formatted file is the common case
		// and still costs one pass, because its first pass changes nothing.
		//
		// The guard's tree is of the text as given, so only the first pass is offered it.
		current := text
		withTree, takesTree := formatter.(treeFormatter)
		for pass := 1; pass <= formatPassLimit; pass++ {
			var formatted string
			var formatError error
			if takesTree && pass == 1 && parsed != nil {
				formatted, formatError = withTree.FormatParsed(fileName, current, parsed)
			} else {
				formatted, formatError = formatter.Format(fileName, current)
			}
			if formatError != nil {
				if isFreedDirective(formatError) {
					return "", fmt.Errorf("%w: %s", edit.ErrorSkipped, freedDirectiveSkipReason)
				}
				// A failure is reported as a failure rather than downgraded to a skip. The fix pass
				// keeps the fixes that already converged, so a formatter falling over on one file does
				// not cost the tree its correctness fixes, and the refusal is counted rather than
				// swallowed.
				//
				// The exception is a file that does not parse, which the child may report as an error
				// and which is genuinely a skip: nothing of the formatter's broke. The run says such a
				// file once the types phase has said which it reports (reportUnparsed), since a second
				// complaint about one adds noise rather than information. Only on the first pass,
				// though: the formatter's own output failing to parse is the formatter breaking.
				if pass == 1 && isUnparseable(formatError) {
					return "", fmt.Errorf("%w: %s", edit.ErrorSkipped, unparseableSkipReason)
				}
				return "", formatError
			}
			if formatted == current {
				return current, nil
			}
			current = formatted
		}

		// Still changing at the bound. Writing the last pass would call a file formatted that the next
		// run rewrites again, so it is a failure naming the file, and the fix pass keeps the fixes
		// and leaves the formatting undone.
		return "", fmt.Errorf(
			"%s is not idempotent under the formatter: pass %d still changed it",
			fileName,
			formatPassLimit,
		)
	}
}

// isFreedDirective reports whether a file was refused since formatting would have brought a directive to code.
func isFreedDirective(formatError error) bool {
	var freed native.FreedDirectiveError
	return errors.As(formatError, &freed)
}

// isUnparseable reports whether a format error was caused by source that does not parse.
//
// Matched on the message because the child is behind an interface and its error types are its own.
// A false negative here costs a refusal where a skip was meant, which is the safe direction: it is
// reported and counted rather than hidden.
func isUnparseable(candidateError error) bool {
	// The native printers mark their parse failures, so their wording never has to be guessed.
	if printing.IsSyntax(candidateError) {
		return true
	}
	message := strings.ToLower(candidateError.Error())
	for _, marker := range []string{"does not parse", "parse error", "syntaxerror", "unexpected token"} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

// extensionOf names a file's type for a skip reason, so the summary groups skips by what was
// skipped rather than listing one line per file.
func extensionOf(fileName string) string {
	lastDot := strings.LastIndex(fileName, ".")
	lastSlash := strings.LastIndexAny(fileName, "/\\")
	if lastDot <= lastSlash || lastDot < 0 {
		return "a file with no extension"
	}
	return fileName[lastDot:]
}

// configuredFormatter returns the formatter the pipeline runs, or nil when formatting was not asked
// for.
//
// A nil formatter skips with "not requested" and that reaches the coverage line, so a run that did not
// format reports as one that did not format rather than as a perfectly formatted tree.
//
// The formatter is cohere's native printers. They replaced the goja Prettier fork when they matched it
// on every file of three large projects, and when a whole-tree run of each language over the same snapshot of one wrote
// the same bytes. The fork has since left the repository (#mjecaaw);
// the tests hold the printers to its recorded answers.
//
// workingDirectory is the run's, where the format options resolve from.
func configuredFormatter(workingDirectory string, enabled bool) (fileFormatter, error) {
	if !enabled {
		return nil, nil
	}

	// Resolving, not one formatter built from format_options.Default: each file formats with the config
	// its own directory resolves to. Default is one project's block, and running it over a
	// project that sets bracketSameLine rewrites every multi-line JSX opening tag.
	formatter, newResolvingError := native.NewResolving(workingDirectory)
	if newResolvingError != nil {
		// Not a nil formatter. Nil already means "nobody asked for a formatter", and the coverage line
		// reports that as a deliberate absence. A formatter that was asked for and could not resolve its
		// options is a different fact, and collapsing the two would print a failure as a choice.
		return nil, fmt.Errorf("loading the formatter: %w", newResolvingError)
	}
	return formatter, nil
}
