package driver

import (
	"fmt"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/comment_guard"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/internal/typescript_language/suppression"
)

// relinter asks the rules about text the fix pass has rewritten. It keeps the rules each settings result selects, with
// their options decoded, as the walk does for its files (program.Graph's rulesFor): decoding them anew for every pass
// over every file was half of what the fix phase cost on a project with 2,500 files to fix (#par687b).
//
// One goroutine's at a time, as a walk worker's selections are: a decoded option may keep state of its own.
type relinter struct {
	graph *program.Graph
	rules []rule.Entry
	// crashed is told of each rule that panics on a file, which costs that rule its proposals for the text and nothing
	// else: the other rules' stand, and the run goes on.
	crashed func(crash program.RuleCrash)
	// holdLater is told of each file in whose text a fix is held (heldByWalk). Nil where nobody asks.
	holdLater func(fileName string)
	// silenced is told what comments for one line silence in each text, and says what they silence of the rules that
	// need types. Nil where nobody asks.
	silenced *silencedCode
	// selections holds what each resolution selects, by its identity.
	selections map[*settings.ResolutionIdentity]relintSelection
}

// relintSelection is the rules a relint runs over a file, for every file that resolved the same way.
type relintSelection struct {
	// applicable is the rules the settings enable that need no type checker, bound to their options.
	applicable []rule.Bound
	// names is every enabled rule's name, the skipped type-aware ones included, since a directive naming one of them
	// may be live for it however the config keys the name (program.TurnedOffFor).
	names []string
	// complete is whether applicable leaves no enabled rule out.
	complete bool
}

func newRelinter(graph *program.Graph, rules []rule.Entry, crashed func(crash program.RuleCrash)) *relinter {
	return &relinter{
		graph:      graph,
		rules:      rules,
		crashed:    crashed,
		selections: map[*settings.ResolutionIdentity]relintSelection{},
	}
}

// typedRules is the name of each of rules that needs the type checker, which a relint can't ask, so its repairs have
// the first pass alone (edit.Proposal's AskedOnce).
func typedRules(rules []rule.Entry) map[string]bool {
	typed := map[string]bool{}
	for _, subject := range rules {
		if subject.NeedsTypeChecker {
			typed[subject.Name] = true
		}
	}
	return typed
}

// selectionFor is the rules to run over a file that resolved as resolution, made once for each distinct one and kept
// for later files that resolve the same way.
func (asked *relinter) selectionFor(fileName string, resolution settings.Resolved) (relintSelection, error) {
	// Nil for a resolution with no identity, which is made each time, and for a run with no configuration, whose one
	// selection is every rule's.
	identity := resolution.Identity()
	isShared := identity != nil || asked.graph.LintConfiguration == nil
	if isShared {
		if selection, made := asked.selections[identity]; made {
			return selection, nil
		}
	}
	/*
	 * Options are resolved here, not left nil, and the omission was a real defect rather than a
	 * simplification.
	 *
	 * A rule handed nil options falls back to whatever it does unconfigured, and for several rules
	 * that is to decline entirely: `import-require-path-alias` reads its alias map from options, so
	 * with nil it proposes nothing. That made every pass after the first blind to it. The visible
	 * symptom was a file needing two separate `--fix` invocations to settle, because the first pass
	 * applied one fix and the second pass could no longer see the other one to apply it.
	 *
	 * It hid because the first pass reuses the proposals the lint phase already collected, which do
	 * have options. Only passes two and later go through here, and only a file with two overlapping
	 * fixes ever needs a second pass at all.
	 */
	enabled := make([]rule.Bound, 0, len(asked.rules))
	for _, subject := range asked.rules {
		if asked.graph.LintConfiguration == nil {
			// No configuration decodes nothing, so every rule runs as a bare severity would.
			enabled = append(enabled, subject.Unconfigured)
			continue
		}
		if !resolution.Enabled(subject.Name) {
			continue
		}
		bound, bindError := asked.graph.Bind(subject, resolution, resolution.RawOptionsFor(subject.Name))
		if bindError != nil {
			return relintSelection{}, fmt.Errorf("decoding options for %s on %s: %w", subject.Name, fileName, bindError)
		}
		enabled = append(enabled, bound)
	}

	/*
	 * A rule that needs the type checker cannot run here, and running it anyway crashed the whole
	 * command.
	 *
	 * This pass re-lints text that has just been rewritten, which by definition is not the text the
	 * program was built from, so no checker in the graph describes it: `ctx.TypeChecker` is nil and
	 * a rule declaring `NeedsTypeChecker` dereferences it on its first question.
	 * `react/no-danger-with-children` is the one that found it, at `resolvedDeclaration`.
	 *
	 * It stayed hidden because reaching this code takes two things at once: a fix that lands, and a
	 * second pass to check it. Every fixable rule in the tree happened to be syntactic, so until a
	 * fixer landed on a file that also carries a checker-needing rule, the pass simply never ran
	 * with one in the list.
	 *
	 * Skipping is the honest answer rather than a workaround. A type-aware rule has nothing true to
	 * say about text no program contains, so its verdict here would be a guess whichever way it
	 * came out. The cost is bounded and worth naming: a fix that introduces a type-aware violation
	 * is not caught by the pass that applied it, and is caught by the run's next round (settleFixes).
	 */
	selection := relintSelection{names: make([]string, 0, len(enabled))}
	for _, subject := range enabled {
		selection.names = append(selection.names, subject.Name)
		if !subject.NeedsTypeChecker {
			selection.applicable = append(selection.applicable, subject)
		}
	}
	selection.complete = len(selection.applicable) == len(enabled)
	if isShared {
		asked.selections[identity] = selection
	}
	return selection, nil
}

// proposals re-runs the rules against rewritten text.
//
// The file is re-parsed rather than re-read, because the text in hand is the candidate that has not
// been written yet. This pass has no type information: a re-parse produces a standalone file rather
// than a member of the program, and building a whole new program per pass would cost seconds. A
// type-aware rule that proposes a fix will therefore contribute on the first pass, where the real
// checker was present, and not on later ones. The run asks it again in its next round, over one program
// that holds what every file's passes made (settleFixes), where a program per pass per file would be
// precisely the cost this tool exists to remove.
//
// contents is all the file would hold. The rules are handed it as the walk hands them a file, the text without its byte
// order mark and the mark beside it, so what they propose is measured as the walk's proposals are.
func (asked *relinter) proposals(fileName string, contents string) ([]edit.Proposal, error) {
	// No rules propose nothing, and need no graph to say so: `--format-only` has neither.
	if len(asked.rules) == 0 {
		return nil, nil
	}
	text, isMarked := rule.CutByteOrderMark(contents)
	byteOrderMark := rule.ByteOrderMarkNone
	if isMarked {
		byteOrderMark = rule.ByteOrderMarkUtf8
	}
	sensitivity := tspath.CaseSensitive
	if asked.graph.Program != nil && !asked.graph.Program.UseCaseSensitiveFileNames() {
		sensitivity = tspath.CaseInsensitive
	}
	sourceFile := parsedUnderKey(fileName, contents, sensitivity)
	if sourceFile == nil {
		return nil, fmt.Errorf("re-parsing %s produced nothing", fileName)
	}

	// resolution stays empty with no configuration, where no rule is turned off.
	resolution := settings.Resolved{}
	if asked.graph.LintConfiguration != nil {
		resolution = asked.graph.LintConfiguration.Resolve(fileName)
		if resolution.Ignored {
			return nil, nil
		}
	}
	selection, selectError := asked.selectionFor(fileName, resolution)
	if selectError != nil {
		return nil, selectError
	}

	/*
	 * The same suppression index the lint path builds, for the same reason.
	 *
	 * `internal/typescript_language/program/walk.go:500` filters a diagnostic through `directives.Suppresses`
	 * before reporting it. This path did not, so a rule's finding was correctly withheld and its
	 * fix was applied anyway: both linters reported nothing on a disabled line and both fixers
	 * rewrote it. That is worse than either half alone, because the file changes with no diagnostic
	 * explaining why and the only evidence is in `git diff`.
	 *
	 * Demonstrated rather than theorised. A file with a deliberate
	 * `eslint-disable-next-line nexus/import-no-forbidden-source` had its import rewritten by a fixer run,
	 * which brought back a circular import and findings across five rules.
	 */
	directives := suppression.Build(sourceFile)
	spelling := program.RuleSpelling(asked.graph.RuleAliases, resolution)
	directives.SetSpelling(spelling)

	/*
	 * One file cache for every rule re-linting this text, as the lint walk keeps one per file.
	 *
	 * Without it rule.Cached recomputes on every ask, and a derivation meant to be paid once per file is
	 * paid wherever a rule asks: no-invalid-this asks for the file's comments at each function, so the
	 * whole-file comment scan ran once per function. On a 2.8 MB esbuild bundle in angular/angular, which
	 * the format pass printed and this path then re-linted, `--no-fix` took 26 minutes and 19 GB on one
	 * core while each half of it finished in seconds (#xn1k1gz).
	 */
	fileCache := rule.NewFileCache()
	commentGuard := comment_guard.For(sourceFile, fileCache)

	// What a rule may ask about other rules, answered from this file's resolution as the walk answers it, so a rule
	// whose trust hangs on a guard judges the rewritten text as it judged the text before.
	ruleSettings := asked.graph.RuleSettingsFor(resolution)

	var diagnostics []rule.Diagnostic
	var withheld []program.LintCacheWithheld
	ran := make([]string, 0, len(selection.applicable))
	for _, subject := range selection.applicable {
		currentRule := subject
		context := rule.Context{
			SourceFile:    sourceFile,
			ByteOrderMark: byteOrderMark,
			Program:       rule.ViewProgram(asked.graph.Program, sourceFile, currentRule.Traits),
			FileCache:     fileCache,
			RuleSettings:  ruleSettings,
			Asking:        &currentRule.Traits,
			Report: func(diagnostic rule.Diagnostic) {
				diagnostic.RuleName = currentRule.Name
				if diagnostic.SourceFile == nil {
					diagnostic.SourceFile = sourceFile
				}
				if directive := directives.SuppressedBy(diagnostic.RuleName, diagnostic.Range); directive >= 0 {
					withheld = append(withheld, program.LintCacheWithheld{
						RuleName:  diagnostic.RuleName,
						Directive: int32(directive),
						Position:  int32(diagnostic.Range.Pos()),
					})
					return
				}
				diagnostics = append(diagnostics, commentGuard.Judge(diagnostic))
			},
		}

		before := len(diagnostics)
		crash := program.ContainRule(currentRule.Name, fileName, func() {
			if listeners := currentRule.Run(context); len(listeners) > 0 {
				walkNode(sourceFile.AsNode(), listeners)
			}
		})
		if crash != nil {
			// What it reported before it crashed goes too: a repair is applied on its rule's word, and this rule never
			// finished the file.
			diagnostics = diagnostics[:before]
			asked.crashed(*crash)
			continue
		}
		ran = append(ran, currentRule.Name)
	}

	silencedHere := program.SilencedOnOneLine(directives, withheld)
	asked.silenced.keep(fileName, text, silencedHere)

	// Formatting may have moved code off the line a comment covers since the walk, and then neither is fixed.
	parted := program.FindPartedCode(sourceFile, directives, diagnostics)
	parted.Hold(diagnostics)
	program.HoldFixesThatMoveSilencedCode(sourceFile, directives,
		asked.silenced.covered(fileName, sourceFile, silencedHere), diagnostics)

	if asked.holdLater != nil && slices.ContainsFunc(diagnostics, func(diagnostic rule.Diagnostic) bool {
		return heldByWalk(diagnostic) != (fixHeld{})
	}) {
		asked.holdLater(fileName)
	}

	if len(directives.Directives()) > 0 &&
		unusedDisableSeverity(asked.graph.LintConfiguration, fileName) != settings.SeverityOff {
		// A rule that crashed judged nothing, so no directive that names it is called dead for its silence.
		isComplete := selection.complete && len(ran) == len(selection.applicable)
		turnedOff := program.TurnedOffFor(resolution, selection.names, spelling)
		report := func(diagnostic rule.Diagnostic) {
			diagnostics = append(diagnostics, diagnostic)
		}
		program.ReportDeadDirectives(sourceFile, directives, ran, isComplete, turnedOff, parted, report)
	}
	return edit.ProposalsFrom(diagnostics), nil
}

// parsedAsProgram parses what a file would hold as the program would, without its byte order mark. Its key is its name
// as it's written, so it's no file to ask the program about (parsedUnderKey).
func parsedAsProgram(fileName string, contents string) *ast.SourceFile {
	return parsedUnderKey(fileName, contents, tspath.CaseSensitive)
}

// parsedUnderKey is parsedAsProgram with the key a program holds the file by, which is in lowercase where the disk
// takes two spellings of a name for one, as sensitivity says. The program answers where a file's imports lead, and
// what module format it has, by that key.
func parsedUnderKey(fileName string, contents string, sensitivity tspath.CaseSensitivity) *ast.SourceFile {
	text, _ := rule.CutByteOrderMark(contents)
	rooted := fileName
	if !tspath.IsRootedDiskPath(rooted) {
		rooted = "/" + rooted
	}
	rooted = tspath.NormalizePath(rooted)

	// The kind the program parsed the file as: an Adamic `.a` name is read as `.ts`, as the program reads it
	// (#6mhafvb). Unknown, which the bare name gives, is a parser panic.
	return parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(rooted),
		PathKey:  sensitivity.PathKey(tspath.RootedPath(rooted)),
	}, text, core.GetScriptKindFromFileName(tspath.RootedFilePath(source_name.TreatedAs(rooted))))
}

// walkNode visits every node, calling any listener registered for its kind.
func walkNode(node *ast.Node, listeners rule.Listeners) {
	if node == nil {
		return
	}
	if listener, isListening := listeners[node.Kind]; isListening {
		listener(node)
	}
	node.ForEachChild(func(child *ast.Node) bool {
		walkNode(child, listeners)
		return false
	})
}
