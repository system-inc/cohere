package nexus

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// PathAlias maps a repository-relative directory to the alias that names it.
type PathAlias struct {
	Directory string `json:"directory"`
	Alias     string `json:"alias"`
}

// ImportRequirePathAliasOptions configures which directories map to which alias.
type ImportRequirePathAliasOptions struct {
	// Aliases are matched longest directory first, so a nested root is not shadowed by its parent.
	Aliases []PathAlias `json:"aliases"`

	// AliasesFromTsconfigPaths adds an alias for every directory the tsconfig's `paths` maps a
	// wildcard onto, beside any written in Aliases.
	//
	// A hand-written list is a second copy of what the tsconfig already says, and the copy is the
	// one that drifts: a project that renames a directory or adds an alias updates the tsconfig
	// because the compiler makes it, and nothing makes it update this list. It is also why the rule
	// stayed in one project alone. Every Structure project spells the same three aliases in the same
	// tsconfig it extends, so a library can turn the rule on for all of them only by reading that.
	//
	// Off unless asked for, so a config that names no aliases means what it meant before, which is
	// nothing to suggest. An entry written in Aliases is kept beside the derived ones and wins a tie
	// on the same directory.
	AliasesFromTsconfigPaths bool `json:"aliasesFromTsconfigPaths"`

	// StrictRoots are directories where every relative import is reported, not only the deep ones.
	StrictRoots []string `json:"strictRoots"`

	// RepositoryRoot is the directory the aliases are relative to, absolute by the time the rule runs.
	//
	// The TypeScript original reads process.cwd() here. That makes the rule's verdict depend on
	// where the linter was invoked from, which is the same latent defect boundary-no-internal-import
	// carried: correct from the repository root, silently inert anywhere else. Passing the root
	// explicitly makes the dependency visible and testable.
	//
	// In a config it may be relative, resolving against the config file's directory, or absent,
	// defaulting to the project root cohere discovered. See decodeImportRequirePathAliasOptions.
	RepositoryRoot string `json:"repositoryRoot"`
}

// decodeImportRequirePathAliasOptions decodes the options and settles the root before any file runs.
//
// The root used to be taken as written, and a committed absolute path is right on one machine in
// one checkout. In every worktree and on every other machine no file sits under it, so the rule
// declined every file and reported nothing, which is indistinguishable from a tree with no deep
// imports. A configuration that pins `/Users/someone/shop` leaves the rule dark in each of its
// worktrees.
//
// So the root is anchored the way a tsconfig anchors its paths: a relative one resolves against the
// directory of the config that wrote it, and an absent one is the project root. Whatever comes out
// must be a directory that exists. A root that names nothing, or that this decoder has no base to
// resolve, is refused by name, because refusing here is the only alternative to the silence.
func decodeImportRequirePathAliasOptions(raw []byte, base rule.OptionsBase) (ImportRequirePathAliasOptions, error) {
	settings, decodeOptionsError := rule.DecodeOptionsInto[ImportRequirePathAliasOptions]()(raw)
	if decodeOptionsError != nil {
		return ImportRequirePathAliasOptions{}, decodeOptionsError
	}

	root := settings.RepositoryRoot
	switch {
	case root == "":
		if base.ProjectRoot == "" {
			return ImportRequirePathAliasOptions{}, fmt.Errorf(
				"repositoryRoot is absent and no project root is known to default it to, " +
					"so the rule could not tell which files its aliases describe. Write repositoryRoot, relative " +
					"to the config file, such as \".\"",
			)
		}
		root = base.ProjectRoot

	case !filepath.IsAbs(root):
		if base.ConfigurationDirectory == "" {
			return ImportRequirePathAliasOptions{}, fmt.Errorf(
				"repositoryRoot %q is relative and the config's directory is not known, "+
					"so there is nothing to resolve it against",
				root,
			)
		}
		root = filepath.Join(base.ConfigurationDirectory, root)
	}
	root = filepath.Clean(root)

	information, statError := os.Stat(root)
	if statError != nil {
		return ImportRequirePathAliasOptions{}, fmt.Errorf(
			"repositoryRoot %q resolves to %s, which cannot be read (%w), so no file "+
				"would be inside it and the rule would report nothing",
			settings.RepositoryRoot,
			root,
			statError,
		)
	}
	if !information.IsDir() {
		return ImportRequirePathAliasOptions{}, fmt.Errorf(
			"repositoryRoot %q resolves to %s, which is a file rather than a directory, "+
				"so no file would be inside it and the rule would report nothing",
			settings.RepositoryRoot,
			root,
		)
	}

	// Existing is not enough, and the worktree is why. In a project's worktree the pinned
	// `/Users/someone/Projects/ahra` exists, it is just another checkout, so not one file this run
	// checks is under it. A root is useful only if it holds the project or sits inside it; a root
	// beside the project makes the rule inert for every file it is handed.
	if base.ProjectRoot != "" && !pathsNest(root, base.ProjectRoot) {
		return ImportRequirePathAliasOptions{}, fmt.Errorf(
			"repositoryRoot %q resolves to %s, which neither holds nor sits inside the "+
				"project at %s, so no file checked here would be inside it and the rule would report nothing. "+
				"A path pinned on one machine is another checkout in a worktree; write it relative to the "+
				"config file, such as \".\"",
			settings.RepositoryRoot,
			root,
			base.ProjectRoot,
		)
	}

	// A run with the root gone is refused above, so one recorded while it was here can't stand in for it.
	if base.NoteDirectory != nil {
		base.NoteDirectory(root)
	}
	settings.RepositoryRoot = root
	return settings, nil
}

// pathsNest reports whether one directory holds the other, either way round, or they are the same.
//
// Compared as written first and then with symlinks resolved, because one side can arrive through a
// link the other did not take (macOS spells its temporary directories both /var and /private/var),
// and refusing a root over a spelling would be a false alarm on a correct config.
func pathsNest(first string, second string) bool {
	nests := func(outer string, inner string) bool {
		relative, relativePathError := filepath.Rel(outer, inner)
		return relativePathError == nil &&
			relative != ".." &&
			!strings.HasPrefix(relative, ".."+string(filepath.Separator))
	}
	if nests(first, second) || nests(second, first) {
		return true
	}
	resolvedFirst, firstError := filepath.EvalSymlinks(first)
	resolvedSecond, secondError := filepath.EvalSymlinks(second)
	if firstError != nil || secondError != nil {
		return false
	}
	return nests(resolvedFirst, resolvedSecond) || nests(resolvedSecond, resolvedFirst)
}

// importRequirePathAliasUseAliasText is the rule's `useAlias` message,
// whose wording lives in `policy/messages/typescript/import-require-path-alias.json`.
var importRequirePathAliasUseAliasText = pathAliasMessageOf("useAlias")

func messageUseAlias(importPath string, levels int, suggestion string, reach pathAliasReach) rule.Message {
	return rule.Message{
		Id: "useAlias",
		Description: importRequirePathAliasUseAliasText.Render(map[string]string{
			"importPath": importPath,
			"levels":     strconv.Itoa(levels),
			"suggestion": suggestion,
		}, importRequirePathAliasUseAliasText.endings[reach]),
	}
}

// importRequirePathAliasUseAliasInStrictRootText is the rule's `useAliasInStrictRoot` message,
// whose wording lives in `policy/messages/typescript/import-require-path-alias.json`.
var importRequirePathAliasUseAliasInStrictRootText = pathAliasMessageOf("useAliasInStrictRoot")

func messageUseAliasInStrictRoot(
	importPath string,
	root string,
	suggestion string,
	reach pathAliasReach,
) rule.Message {
	return rule.Message{
		Id: "useAliasInStrictRoot",
		Description: importRequirePathAliasUseAliasInStrictRootText.Render(map[string]string{
			"importPath": importPath,
			"root":       root,
			"suggestion": suggestion,
		}, importRequirePathAliasUseAliasInStrictRootText.endings[reach]),
	}
}

// importRequirePathAliasFingerprint is the rule's program fingerprint: its repositoryRoot, named as FingerprintPath
// names a path from the program's directory. The rule measures every path from that root, and the findings key holds
// no project root (#cqzwpnc), so a root above the project, written absolute or as `..`, would measure a copy of the
// project at another path through folders the original never had, while every byte the key holds stays the same.
// Named this way, a root at or under the project reads the same wherever the tree sits, and one above it names its
// whole path and the project's, so a copy walks the rule again.
//
// Beside it stands each module declared by a name the tsconfig's `paths` match, since a suggestion of that name gets no
// fix. A project declares few or none, and any other name can't move a verdict: a suggestion `paths` don't match gets
// no fix either way. And beside those, which files may reach raw JSON's home by a path (nativeJsonReachFingerprint).
func importRequirePathAliasFingerprint(
	program rule.Program,
	options rule.Given[ImportRequirePathAliasOptions],
) [sha256.Size]byte {
	settings, hasSettings := options.Read()
	if !hasSettings {
		return sha256.Sum256(nil)
	}
	declared := []string{}
	for name := range ambientModuleNames(program) {
		if mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), name) != nil {
			declared = append(declared, name)
		}
	}
	sort.Strings(declared)
	reaching := nativeJsonReachFingerprint(program)
	return sha256.Sum256([]byte("root\x00" + rule.FingerprintPath(program, settings.RepositoryRoot) +
		"\x00declared\x00" + strings.Join(declared, "\x00") + "\x00reaching\x00" + string(reaching[:])))
}

// ImportRequirePathAlias requires an alias for imports that leave their own neighbourhood.
//
//	valid:   import { Sibling } from './Sibling'
//	valid:   import { Parent } from '../Parent'
//	valid:   import { Thing } from '@base/source/foundation/Thing'
//	invalid: import { Thing } from '../../../foundation/Thing'
//
// A relative import that climbs two or more levels says how far up to walk rather than where it
// lands, so it stops carrying its own provenance. One level stays relative on purpose: `./Sibling`
// and `../Parent` are facts a reader already has from the file's own location, and spelling them as
// a full alias makes them longer without making them clearer.
//
// A strict root is a directory where even a sibling import must be aliased. A shared library read by
// several projects benefits from one spelling everywhere, so a path copied out of it lands correctly
// wherever it is pasted.
//
// Raw JSON's home, nexus's `NativeJson`, may be imported by a relative path of any depth, strict roots included, by a
// file that imports no value through an alias (importsValueThroughAlias). Node loads such a file before the loader that
// resolves aliases, so the alias this rule would write can't be found there. The home is the file the program's `paths`
// map its name to, never a name in the import. In a file that does import through an alias the loader is there, so the
// import is reported as any other is, and nexus/correctness-no-raw-json then judges the alias it became.
//
// A path holding an `internal` segment is exempt, and the reason is worth keeping: boundary-no-
// internal-import rejects an aliased path into an internal directory outright, because it wants a
// relative path to prove the importer is a neighbour. Reporting here would ask for the thing that
// rule rejects, and two rules that demand opposite edits are worse than either alone.
//
// The fix rewrites the specifier to the suggestion, only where the tsconfig's `paths` lead the
// suggestion to the very file the import does (pathAliasReachOf): an alias written in Aliases may be
// one no tsconfig has, `@app/*` doesn't match `@app` itself, and a longer pattern can claim the new name
// and send it to another file. Anywhere else the import is reported all the same, its message says what
// to do first, and a note says why there is no fix.
var ImportRequirePathAlias = rule.Rule[ImportRequirePathAliasOptions]{
	Name: "nexus/import-require-path-alias",
	// The tsconfig's `paths` and the directory they resolve against, for the aliases, for where each suggestion leads
	// and for where raw JSON's home is; the modules the program's files declare by name; and whether the program has
	// that home, and where a file importing it reaches by alias.
	ProgramReads: rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	// A file's verdict measures paths from repositoryRoot and reads what other files declare and whether they are
	// there, which no other part of the key holds.
	ProgramFingerprint: importRequirePathAliasFingerprint,
	Run: func(ruleContext rule.Context, options rule.Given[ImportRequirePathAliasOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}

		settings, hasSettings := options.Read()
		if !hasSettings || settings.RepositoryRoot == "" {
			// Without a root nothing can be made repository-relative. Declining is the honest
			// answer, and it keeps a misconfigured rule from guessing.
			return nil
		}
		repositoryRoot := strings.TrimSuffix(normalizedPathText(settings.RepositoryRoot), "/")

		// Written first, so a written alias wins a tie with a derived one on the same directory: the
		// sort below is stable.
		configured := append([]PathAlias{}, settings.Aliases...)
		if settings.AliasesFromTsconfigPaths && ruleContext.Program != nil {
			configured = append(configured,
				aliasesFromCompilerPaths(
					ruleContext.Program.Options(),
					ruleContext.Program.GetCurrentDirectory(),
					repositoryRoot,
				)...)
		}
		if len(configured) == 0 {
			// Nothing to suggest, so nothing to report.
			return nil
		}

		// Longest directory first, so a nested root is not shadowed by its parent.
		aliases := make([]PathAlias, 0, len(configured))
		for _, alias := range configured {
			aliases = append(aliases, PathAlias{
				Directory: normalizeConfiguredDirectory(alias.Directory),
				Alias:     alias.Alias,
			})
		}
		sort.SliceStable(aliases, func(first int, second int) bool {
			return len(aliases[first].Directory) > len(aliases[second].Directory)
		})

		strictRoots := make([]string, 0, len(settings.StrictRoots))
		for _, root := range settings.StrictRoots {
			strictRoots = append(strictRoots, normalizeConfiguredDirectory(root))
		}

		importingFile := imports.NormalizedFileName(ruleContext.SourceFile)
		importingRelative, isInsideRepository := repositoryRelative(repositoryRoot, importingFile)
		if !isInsideRepository {
			return nil
		}

		check := func(node *ast.Node, specifierNode *ast.Node, importPath string) {
			if !strings.HasPrefix(importPath, ".") {
				return
			}

			resolved := tspath.NormalizePath(
				tspath.ResolvePath(tspath.GetDirectoryPath(importingFile), importPath))
			repositoryPath, isInside := repositoryRelative(repositoryRoot, resolved)
			// A path climbing out of the repository is not ours to name.
			if !isInside {
				return
			}
			// An internal import must stay relative; see the rule comment above.
			if imports.HasPathSegment(repositoryPath, "internal") {
				return
			}

			suggestion, hasAlias := aliasForPath(aliases, repositoryPath)
			if !hasAlias {
				return
			}

			specifierRange := rule.TokenRange(ruleContext.SourceFile, specifierNode)
			specifierText := ruleContext.SourceFile.Text()[specifierRange.Pos():specifierRange.End()]
			report := func(messageOf func(reach pathAliasReach) rule.Message) {
				// Our loader may not be there yet to find raw JSON's home by its alias; see the rule comment above.
				if ruleContext.Program != nil &&
					reachesNativeJsonByPath(ruleContext.Program, ruleContext.SourceFile, specifierNode) {
					return
				}
				reach := pathAliasReachOf(ruleContext.Program, suggestion, resolved)
				if withheld, isWithheld := pathAliasWithheld[reach]; isWithheld {
					ruleContext.Note("no fix: " + withheld)
					ruleContext.ReportNode(specifierNode, messageOf(reach))
					return
				}
				ruleContext.ReportNodeWithFixes(specifierNode, messageOf(reach),
					ruleContext.ReplaceNode(specifierNode, quotedLike(specifierText, suggestion)))
			}

			for _, root := range strictRoots {
				if directoryContains(root, importingRelative) {
					report(func(reach pathAliasReach) rule.Message {
						return messageUseAliasInStrictRoot(importPath, root, suggestion, reach)
					})
					return
				}
			}

			levels := strings.Count(importPath, "../")
			if levels >= 2 {
				report(func(reach pathAliasReach) rule.Message {
					return messageUseAlias(importPath, levels, suggestion, reach)
				})
			}
		}

		return rule.Listeners{
			ast.KindImportDeclaration: func(node *ast.Node) {
				declaration := node.AsImportDeclaration()
				if declaration == nil || declaration.ModuleSpecifier == nil {
					return
				}
				if !ast.IsStringLiteralLike(declaration.ModuleSpecifier) {
					return
				}
				check(node, declaration.ModuleSpecifier, declaration.ModuleSpecifier.Text())
			},

			ast.KindCallExpression: func(node *ast.Node) {
				source, isImport := imports.CallExpressionSource(node)
				if !isImport {
					return
				}
				call := node.AsCallExpression()
				if call == nil || call.Arguments == nil || len(call.Arguments.Nodes) == 0 {
					return
				}
				check(node, call.Arguments.Nodes[0], source)
			},
		}
	},
}

// aliasesFromCompilerPaths reads the aliases a tsconfig's `paths` declares, as repository-relative
// directories.
//
// Only the shape that names a directory becomes an alias: a wildcard key mapped to exactly one
// wildcard target, `"@structure/*": ["../../libraries/structure/*"]`. The rest are left out, each
// for a reason:
//
//   - An exact key such as `"@project/Project": ["../../Project.tsx"]` names one
//     file, so there is no directory for other imports to be suggested under.
//   - A key or target with its wildcard anywhere but the end, such as `"*-legacy": ["old/*"]`, does
//     not map a directory onto a prefix, so no suggestion could be built by appending the rest.
//   - More than one target is a fallback list: the compiler takes the first that has the file. A file
//     under the second target is reached through the alias only while the first lacks a file of the
//     same name, so suggesting the alias there would be right until someone adds that file, and then
//     silently resolve somewhere else.
//   - A target outside the repository is not one of this repository's directories.
//
// Targets resolve against the directory of the tsconfig that wrote `paths`, which is how the compiler
// reads them. Structure writes its aliases in a config two directories down that every project
// extends, so resolving against the project's own tsconfig instead would put every alias two levels
// above the repository.
func aliasesFromCompilerPaths(
	options *core.CompilerOptions,
	currentDirectory string,
	repositoryRoot string,
) []PathAlias {
	if options == nil || options.Paths.Size() == 0 {
		return nil
	}
	basePath := options.GetPathsBasePath(tspath.RootedDirectoryPath(currentDirectory))

	var aliases []PathAlias
	for pattern, targets := range options.Paths.Entries() {
		prefix, isWildcard := strings.CutSuffix(pattern, "/*")
		if !isWildcard || prefix == "" || strings.Contains(prefix, "*") || len(targets) != 1 {
			continue
		}
		targetDirectory, targetIsWildcard := strings.CutSuffix(targets[0], "/*")
		if !targetIsWildcard || strings.Contains(targetDirectory, "*") {
			continue
		}

		directory := tspath.NormalizePath(tspath.ResolvePath(normalizedPathText(basePath.AsString()), targetDirectory))
		relative, isInside := repositoryRelative(repositoryRoot, strings.TrimSuffix(directory, "/"))
		if !isInside {
			continue
		}
		if relative == "" {
			relative = "."
		}
		aliases = append(aliases, PathAlias{Directory: relative, Alias: prefix})
	}
	return aliases
}

// aliasForPath returns the aliased spelling of a repository-relative path.
func aliasForPath(aliases []PathAlias, repositoryPath string) (string, bool) {
	for _, alias := range aliases {
		if !directoryContains(alias.Directory, repositoryPath) {
			continue
		}
		rest := repositoryPath
		if alias.Directory != "" {
			rest = strings.TrimPrefix(strings.TrimPrefix(repositoryPath, alias.Directory), "/")
		}
		if rest == "" {
			return alias.Alias, true
		}
		return alias.Alias + "/" + rest, true
	}
	return "", false
}

// quotedLike wraps a replacement specifier in the quote character the original used.
//
// `ReplaceNode` takes the literal's whole token range, quotes included, so the replacement has to
// supply its own. Reading the quote off the source rather than hardcoding one keeps the fix from
// rewriting a file's quote style as a side effect: this codebase writes single quotes and Prettier
// would put them back either way, but a fixer that silently changed a byte nobody asked about is a
// fixer people stop trusting.
//
// Falls back to a single quote when the source text is too short to have quotes at all, which
// cannot happen for a parsed string literal and is handled rather than assumed away.
func quotedLike(originalText string, replacement string) string {
	quote := byte('\'')
	if len(originalText) > 0 && (originalText[0] == '"' || originalText[0] == '\'' || originalText[0] == '`') {
		quote = originalText[0]
	}
	return string(quote) + replacement + string(quote)
}

// normalizeConfiguredDirectory is a configured directory as the matcher wants it: no leading `./`,
// no trailing slash, and the repository root as the empty string.
//
// The root is the case this exists for, and it was a silent defect in both implementations. A
// tsconfig spells the root `"@project/*": ["../../*"]`, so a reader configuring this rule writes
// `{ directory: ".", alias: "@project" }` -- the only spelling that reads like what it means. The
// matcher compares against repository-relative paths like `app/Foo.tsx`, which equal neither `.` nor
// anything starting with `./`, so that entry matched nothing at all. Every deep relative import
// under the root went unreported and the tree read clean.
//
// Measured on one of our own repositories: nearly three times as many findings after as before, and the ones
// that appeared are exactly the `app/` and `modules/` imports a hand count had already found. Normalising here
// rather than at each comparison also means the alias matcher and the strict-root matcher cannot drift, and it
// accepts `./app` and `app/` for the same directory, which a reader has no reason to expect to differ.
func normalizeConfiguredDirectory(directory string) string {
	trimmed := directory
	for strings.HasPrefix(trimmed, "./") {
		trimmed = trimmed[len("./"):]
	}
	trimmed = strings.TrimRight(trimmed, "/")
	if trimmed == "." {
		return ""
	}
	return trimmed
}

// directoryContains reports whether a repository-relative path sits inside a normalised directory.
//
// The empty string is the repository root and contains everything, which is what makes a root alias
// work. Every other directory matches on a `/` boundary rather than as a bare prefix, so
// `libraries/structure` does not swallow `libraries/structure-tools`.
func directoryContains(directory string, repositoryPath string) bool {
	if directory == "" {
		return true
	}
	return repositoryPath == directory || strings.HasPrefix(repositoryPath, directory+"/")
}

// repositoryRelative expresses an absolute path relative to the repository root, reporting whether
// it is inside it at all.
func repositoryRelative(repositoryRoot string, path string) (string, bool) {
	if path == repositoryRoot {
		return "", true
	}
	if !strings.HasPrefix(path, repositoryRoot+"/") {
		return "", false
	}
	return strings.TrimPrefix(path, repositoryRoot+"/"), true
}

// normalizedPathText rewrites Windows separators in a plain string.
func normalizedPathText(path string) string {
	return strings.ReplaceAll(path, "\\", "/")
}
