package driver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
)

// stdinRequest is one editor save: `cohere --fix [--format] --stdin-filepath <path>` with the buffer on
// stdin.
type stdinRequest struct {
	Location         projectLocation
	WorkingDirectory string
	FilePath         string
	NoFormat         bool
	MaximumPasses    int
	SingleThreaded   bool
}

// runStdin answers what `cohere --fix <path>` (fixes and format, or fixes alone with --no-format) would
// write for one file, computed from the buffer on stdin instead of the file on disk, and writes it to
// stdout. Nothing is written to disk.
//
// It exists for the editor's save hook (editors/vscode), which formats the buffer before the save
// lands so the document never reloads and undo keeps working. The answer has to be the gate's answer,
// byte for byte, or the editor and the gate disagree and every save leaves work for the next run. So
// every decision is the gate's own, reached through the same functions: the type graph is built with
// the buffer in place of the file (program.Options.Overlay), rules and options come from
// configureLint, the fixpoint and the format transform from edit.FixAndTransformText, which is
// FixAndTransformFile without the write, and the format scope from the same ignore layers.
//
// The outcomes, for the hook to act on:
//
//   - The new text on stdout, exit 0, whether or not anything changed.
//   - The buffer unchanged on stdout, exit 0, for a file cohere declines: no printer for its type,
//     outside the format scope, or source that does not parse. A save is not the place to report a
//     typo; the gate reports it.
//   - An error on stderr and nothing on stdout, exit 1, for a formatter or fixer that broke. The hook
//     shows it and saves the buffer as typed.
func runStdin(
	invocation *cohereInvocation,
	callerContext context.Context,
	request stdinRequest,
	input io.Reader,
	output io.Writer,
) error {
	buffer, readError := io.ReadAll(input)
	if readError != nil {
		return fmt.Errorf("reading the buffer from stdin: %w", readError)
	}
	text := string(buffer)

	path := request.FilePath
	if !filepath.IsAbs(path) {
		path = filepath.Join(request.WorkingDirectory, path)
	}
	path = request.Location.placedUnderRoot(filepath.Clean(path))

	// The gate's own decision: formatting by default, left out by --no-format.
	formatter, configuredFormatterError := configuredFormatter(request.WorkingDirectory, !request.NoFormat)
	if configuredFormatterError != nil {
		return configuredFormatterError
	}

	propose, held, silenced, stdinProposalsError := stdinProposals(invocation, callerContext, request, path, text)
	if stdinProposalsError != nil {
		return stdinProposalsError
	}
	transform, stdinTransformError := stdinTransform(formatter, request.Location, path, held)
	if stdinTransformError != nil {
		return stdinTransformError
	}

	result, fixAndTransformTextError := edit.FixAndTransformText(path, text, propose, silenced.holding(transform),
		request.MaximumPasses)
	if fixAndTransformTextError != nil {
		// FixText refuses a buffer that does not parse before anything is applied, and that is a
		// decline rather than a failure: the gate leaves such a file alone too.
		if parses, _ := edit.Parses(path, text); !parses {
			_, writeError := io.WriteString(output, text)
			return writeError
		}
		return fixAndTransformTextError
	}
	for _, rejection := range result.Rejected {
		// A transform that errored is a broken formatter, which the gate reports and the save must not
		// hide. Every other refusal (overlaps, a pass that broke the parse) is the gate's normal
		// bookkeeping and leaves a result the gate would write.
		if strings.HasPrefix(rejection.Reason, edit.ReasonTransformFailed) {
			return fmt.Errorf("formatting %s: %s", path, rejection.Reason)
		}
	}
	for _, hold := range result.TransformHolds {
		fmt.Fprintf(invocation.streams.errors, "cohere: %s:%d:%d: %s\n", path, hold.Line, hold.Column, hold.Words)
		showWarning(invocation)
	}
	_, writeError := io.WriteString(output, result.Text)
	return writeError
}

// stdinTransform is the gate's format transform for one named file: the same formatter, the same ignore
// layers, the same scope a run naming this path would have. A file outside it comes back skipped, and so
// does an Adamic `.a` file the program does not hold (held is the program's `.a` files; see claimAdamic).
func stdinTransform(
	formatter fileFormatter,
	location projectLocation,
	path string,
	held map[string]struct{},
) (edit.Transform, error) {
	if formatter == nil {
		return nil, nil
	}
	scope := formatScope{
		FileNames:          []string{path},
		index:              map[string]struct{}{path: {}},
		Description:        "1 named path",
		RequestDescription: path,
	}
	enumeration, enumerateError := formatter.Enumerate(location.Root)
	if enumerateError != nil {
		// The gate withholds formatting when the walk fails; a save fails loudly instead, because a
		// hook that silently stopped formatting would read as files that need none.
		return nil, fmt.Errorf("enumerating what the formatter handles under %s: %w", location.Root, enumerateError)
	}
	scope, _ = scope.narrowToEnumeration(enumeration).claimAdamic(held)
	return scopedTransform(formatTransform(formatter), scope), nil
}

// stdinProposals is the gate's fix proposals for one file, computed from the buffer: the first pass
// from a walk of a type graph that holds the buffer, later passes by re-linting the rewritten text,
// exactly as applyProposedFixes does. A file outside the program has no rules, so nothing is proposed
// and only the format transform applies, which is what the gate does with a .md or a .css. held is the
// program's Adamic `.a` files, for the format transform to know whether this one is source, and silenced is the code
// formatting may not part from its comment.
func stdinProposals(
	invocation *cohereInvocation,
	callerContext context.Context,
	request stdinRequest,
	path string,
	text string,
) (edit.Propose, map[string]struct{}, *silencedCode, error) {
	none := func(string, string) ([]edit.Proposal, error) { return nil, nil }
	if !edit.TypeScriptParsable(path) {
		return none, nil, nil, nil
	}

	batchFiles, batchParses := invocation.stdinShared.buildOptions()
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: request.Location.ConfigurationFileName,
		FallbackModules:       cohereFallbackModules(),
		CurrentDirectory:      request.Location.Root,
		SingleThreaded:        request.SingleThreaded,
		Checkers:              invocation.stdinCheckers,
		Batch:                 batchFiles,
		BatchParses:           batchParses,
		Overlay:               map[string]string{path: text},
		LibraryParses:         invocation.libraryParses,
	})
	if buildError != nil {
		return nil, nil, nil, fmt.Errorf("building the type graph: %w", buildError)
	}
	held := adamicHeld(graph)

	var sourceFile *ast.SourceFile
	normalized := tspath.NormalizePath(path)
	for _, projectFile := range graph.ProjectFiles() {
		if projectFile.FileName().AsString() == normalized {
			sourceFile = projectFile
			break
		}
	}
	if sourceFile == nil {
		return none, held, nil, nil
	}

	if _, configureLintError := configureLint(invocation, graph, request.Location, nil); configureLintError != nil {
		return nil, nil, nil, configureLintError
	}
	rules := registry.All()
	// A save can't wait for the whole project to be checked again, so it goes without the fixes that rest on types.
	graph.JudgesOnce = true
	walk, walkError := graph.Walk(callerContext, []*ast.SourceFile{sourceFile}, rules)
	if walkError != nil {
		return nil, nil, nil, fmt.Errorf("collecting proposals: %w", walkError)
	}
	for _, crash := range crashesFrom(walk.Coverage) {
		if crash.InChecker {
			fmt.Fprintf(invocation.streams.errors, "cohere: %s: %s\n", crash.Path, crash.message())
			showWarning(invocation)
		}
	}
	madeUp := repairsOnMadeUpTypes(callerContext, graph)
	typed := typedRules(rules)
	isHeld := func(ruleName string) bool { return madeUp != (fixHeld{}) && restsOnTypes(ruleName, typed) }
	heldCount := 0
	var firstPass []edit.Proposal
	for _, diagnostic := range walk.Diagnostics {
		if diagnostic.SourceFile == nil ||
			len(diagnostic.Fixes) == 0 ||
			diagnostic.SourceFile.FileName().AsString() != normalized {
			continue
		}
		if isHeld(diagnostic.RuleName) {
			heldCount++
			continue
		}
		firstPass = append(firstPass, edit.Proposal{
			RuleName:  diagnostic.RuleName,
			Fixes:     diagnostic.Fixes,
			AskedOnce: typed[diagnostic.RuleName],
		})
	}

	if heldCount > 0 {
		fmt.Fprintf(invocation.streams.errors, "cohere: %s: %s not made: %s\n", path,
			counted(heldCount, "fix was", "fixes were"), madeUp.Reason)
		showWarning(invocation)
	}

	crashes := &fixCrashes{}
	silenced := newSilencedCode(walk.Silenced, typed)
	asked := newRelinter(graph, rules, func(crash program.RuleCrash) {
		// The save is answered with the other rules' fixes, since a crash of cohere's is no reason to refuse it.
		if made, isNew := crashes.keep(crash); isNew {
			fmt.Fprintf(invocation.streams.errors, "cohere: %s: %s\n", made.Path, made.message())
			showWarning(invocation)
		}
	})
	asked.silenced = silenced
	used := false
	return func(fileName string, current string) ([]edit.Proposal, error) {
		if !used {
			used = true
			return firstPass, nil
		}
		proposals, relintError := asked.proposals(fileName, current)
		return slices.DeleteFunc(proposals, func(proposal edit.Proposal) bool {
			return isHeld(proposal.RuleName)
		}), relintError
	}, held, silenced, nil
}

// errorStdinNeedsFix is the refusal for --stdin-filepath without --fix: the mode answers what --fix
// writes, and any other phase reports rather than writes, so there is nothing for it to answer.
var errorStdinNeedsFix = errors.New(
	"--stdin-filepath answers what --fix writes for one file: pass --fix, and --format to format",
)
