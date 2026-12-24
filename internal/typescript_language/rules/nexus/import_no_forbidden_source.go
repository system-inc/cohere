package nexus

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// forbiddenSource is one package we do not import, and what to import instead.
//
// A table rather than a branch per package: the original repeated the same report-and-rewrite four
// times for static imports and four more for call expressions, which is where the next entry gets
// added to one list and forgotten in the other.
type forbiddenSource struct {
	Specifier string
	// Replacement is the module the fix rewrites the specifier to, where it can stand there (forbiddenRewriteOf).
	Replacement string
	// Provider is what brings the replacement to a project that lacks it, as the message says it.
	Provider string
	// Message is the entry's message, whose wording lives in
	// `policy/messages/typescript/import-no-forbidden-source.json`.
	Message forbiddenSourceMessage

	// Owners are where the sanctioned wrapper lives, matched as path substrings. The wrapper imports
	// the forbidden source by design, so a file there is exempt, and reporting it would also have the
	// fix rewrite the wrapper into an import of itself. A package with no wrapper has no owner.
	Owners []string
}

// forbiddenSourceMessage is an entry's message, with how it ends: where the replacement can stand in the import, where
// it doesn't resolve, where it lacks a name the import takes, and where the names can't be read.
type forbiddenSourceMessage struct {
	policy.MessageHandle

	Found   policy.MessageOption
	Missing policy.MessageOption
	Lacking policy.MessageOption
	Unread  policy.MessageOption
}

func forbiddenSourceMessageOf(handle policy.MessageHandle) forbiddenSourceMessage {
	return forbiddenSourceMessage{
		MessageHandle: handle,
		Found:         handle.Option("reach", "found"),
		Missing:       handle.Option("reach", "missing"),
		Lacking:       handle.Option("reach", "lacking"),
		Unread:        handle.Option("reach", "unread"),
	}
}

// structureProvider is what brings each replacement of ours, a library a project holds and maps by its `paths`.
const structureProvider = "the Structure library, reached as `@structure`,"

var forbiddenSources = []forbiddenSource{
	{
		Specifier:   "next/navigation",
		Replacement: "@structure/source/router/Navigation",
		Provider:    structureProvider,
		// Navigation spans its router directory: its useRouter hook imports Next's own.
		Owners: []string{"/source/router/"},
		Message: forbiddenSourceMessageOf(
			policy.MessageOf("nexus/import-no-forbidden-source", "forbiddenNavigationImport"),
		),
	},
	{
		Specifier:   "next/link",
		Replacement: "@structure/source/components/navigation/Link",
		Provider:    structureProvider,
		// A single file, since the components beside it must still use the wrapper.
		Owners: []string{"/source/components/navigation/Link.tsx"},
		Message: forbiddenSourceMessageOf(
			policy.MessageOf("nexus/import-no-forbidden-source", "forbiddenLinkImport"),
		),
	},
	{
		Specifier:   "next/image",
		Replacement: "@structure/source/components/images/Image",
		Provider:    structureProvider,
		Owners:      []string{"/source/components/images/Image.tsx"},
		Message: forbiddenSourceMessageOf(
			policy.MessageOf("nexus/import-no-forbidden-source", "forbiddenImageImport"),
		),
	},
	{
		Specifier:   "framer-motion",
		Replacement: "motion/react",
		Provider:    "the `motion` package",
		Message: forbiddenSourceMessageOf(
			policy.MessageOf("nexus/import-no-forbidden-source", "forbiddenMotionImport"),
		),
	},
}

// ImportNoForbiddenSource replaces framework-coupled packages with the framework-independent
// equivalents shipped from @structure/source.
//
//	valid:   import Link from '@structure/source/components/navigation/Link'
//	invalid: import Link from 'next/link'
//	invalid: const { motion } = require('framer-motion')
//	invalid: const module = await import('next/image')
//
// An import whose replacement is Structure's is reported in a program that can import it (mapped_module.CanImport), and
// one of `framer-motion`, which anybody can replace, in every project. The fix rewrites only the specifier string,
// never the import clause, so it is offered only where code that worked still does (forbiddenRewriteOf): the
// replacement resolves, with types, from the file it would be written in, and exports every name the import takes, a
// default among them. A project without the package would stop building after it, one install can stand in a monorepo's
// folder and not in the next, and a default import of a module with none is an error. Everywhere else the message says
// what to do first, and a note says why there is no fix.
//
// A `require` in a TypeScript file never gets the fix. TypeScript types what it gives as any and resolves nothing for
// it, so a rewrite that broke it would be caught by no type error. In a JavaScript file it is an import like the rest.
//
// What the fix doesn't ask is whether each export means what the forbidden source's does: a name the replacement
// exports as a type alone, or with another signature, is still that name.
//
// Node's built-ins are nexus/import-no-node-builtin's, which reads them in every program whose nexus
// wraps Node.
var ImportNoForbiddenSource = rule.Rule[rule.NoOptions]{
	Name: "nexus/import-no-forbidden-source",
	// An owner is matched against the file's path from the project root, which reads where the tsconfig sits. Where a
	// replacement resolves and what it exports ask the disk about a module no file may import, which only the program
	// fingerprint can hold.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: forbiddenSourceFingerprint,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		// The finding is anchored on the specifier, which is both the thing that gets rewritten and
		// the thing a reader has to change.
		//
		// Anchoring on the enclosing declaration instead is what this rule did first, and it is a
		// defect that hides in plain sight: a node's Pos() includes its leading trivia, so an import
		// preceded by comments reports at the first comment rather than at the import. In the Next
		// wrapper files that put the finding on line 1 while the author's
		// `eslint-disable-next-line` sat on line 3 covering line 4. A `-next-line` directive can
		// only match the line after itself, so the finding was unreachable by any suppression that
		// could be written, and it reads as a real finding in every count. Report the node the
		// original reports.
		if ruleContext.SourceFile == nil {
			return nil
		}
		// From the project root, never the absolute name: an owner's folder above the root names only where the
		// checkout sits, and a project checked out under one read every file as the wrapper's own (#cqzwpnc).
		fromRoot := ruleContext.FilePathFromRoot()
		report := func(node *ast.Node) {
			specifier, forbidden := forbiddenSourceOf(node)
			if specifier == nil || slices.ContainsFunc(forbidden.Owners, func(owner string) bool {
				return strings.Contains(fromRoot, owner)
			}) {
				return
			}
			if forbidden.Provider == structureProvider &&
				!mapped_module.CanImport(ruleContext.Program, forbidden.Replacement) {
				return
			}
			rewrite := forbiddenRewriteOf(ruleContext.Program, ruleContext.SourceFile, node, specifier, forbidden)
			message := rule.Message{
				Id:          forbidden.Message.Id,
				Description: forbidden.Message.Render(rewrite.values, rewrite.ending),
			}
			if rewrite.withheld != "" {
				ruleContext.Note("no fix: " + rewrite.withheld)
				ruleContext.ReportNode(specifier, message)
				return
			}
			ruleContext.ReportNodeWithFixes(specifier, message,
				ruleContext.ReplaceNode(specifier, "'"+forbidden.Replacement+"'"))
		}
		return rule.Listeners{ast.KindImportDeclaration: report, ast.KindCallExpression: report}
	},
}

// forbiddenSourceOf is the specifier an import declaration, a `require` or an `import()` names a forbidden source by,
// with its entry, and nil where the node names none.
func forbiddenSourceOf(node *ast.Node) (*ast.Node, forbiddenSource) {
	var specifier *ast.Node
	switch node.Kind {
	case ast.KindImportDeclaration:
		specifier = node.AsImportDeclaration().ModuleSpecifier
	case ast.KindCallExpression:
		if _, isImport := imports.CallExpressionSource(node); isImport {
			specifier = node.AsCallExpression().Arguments.Nodes[0]
		}
	}
	if specifier == nil || !ast.IsStringLiteralLike(specifier) {
		return nil, forbiddenSource{}
	}
	for _, forbidden := range forbiddenSources {
		if specifier.Text() == forbidden.Specifier {
			return specifier, forbidden
		}
	}
	return nil, forbiddenSource{}
}

// forbiddenRewrite is what becomes of one import of a forbidden source.
type forbiddenRewrite struct {
	// withheld is why the import gets no fix, and empty where it gets one.
	withheld string
	// ending is how the entry's message ends, and values what that ending is given.
	ending policy.MessageOption
	values map[string]string
}

// forbiddenRewriteOf asks whether an entry's replacement, written in place of the specifier of node, leaves the import
// working: it has to resolve to a file TypeScript reads types from, and to export every name the import takes. A
// package's plain JavaScript resolves too, and importing it is an error of its own (TS7016), so it counts as missing.
func forbiddenRewriteOf(
	program rule.Program,
	file *ast.SourceFile,
	node *ast.Node,
	specifier *ast.Node,
	forbidden forbiddenSource,
) forbiddenRewrite {
	if program == nil {
		return forbiddenRewrite{withheld: "no program to find the replacement in", ending: forbidden.Message.Unread}
	}
	// Asked before anything outside the file, since the fingerprint never sees this import (importsForbiddenSource).
	if ast.IsRequireCall(node, true) && !ast.IsInJSFile(file.AsNode()) {
		return forbiddenRewrite{
			withheld: "TypeScript types what a require gives a TypeScript file as any",
			ending:   forbidden.Message.Unread,
		}
	}
	resolved := program.ResolveModuleNameInPlaceOf(file, specifier, forbidden.Replacement)
	if !resolved.IsResolved() || !tspath.HasTSFileExtension(resolved.ResolvedFileName) {
		return forbiddenRewrite{
			withheld: forbidden.Replacement + " doesn't resolve from the file",
			ending:   forbidden.Message.Missing,
			values:   map[string]string{"provider": forbidden.Provider},
		}
	}
	taken, isSeen := namesTakenByImport(node)
	if !isSeen {
		return forbiddenRewrite{withheld: "the names the import takes can't be seen", ending: forbidden.Message.Unread}
	}
	exports := moduleExportNamesOf(program, resolved.ResolvedFileName)
	lacking := []string{}
	for _, name := range taken {
		if exports.names[name] {
			continue
		}
		if !exports.isWhole {
			return forbiddenRewrite{
				withheld: "what " + forbidden.Replacement + " exports can't all be read",
				ending:   forbidden.Message.Unread,
			}
		}
		if name == "default" {
			lacking = append(lacking, "a default")
		} else {
			lacking = append(lacking, "`"+name+"`")
		}
	}
	if len(lacking) > 0 {
		names := strings.Join(lacking, " or ")
		return forbiddenRewrite{
			withheld: forbidden.Replacement + " doesn't export " + names,
			ending:   forbidden.Message.Lacking,
			values:   map[string]string{"names": names},
		}
	}
	return forbiddenRewrite{ending: forbidden.Message.Found}
}

// forbiddenSourceFingerprint is the rule's program fingerprint: each import of a forbidden source that gets no fix and
// why, by its file and its place among the file's, since a `require` and an `import()` of one name can resolve apart,
// and which of Structure's replacements the program can import. That is all a verdict reads outside its file. An
// install or an upgrade that lets the replacement stand takes the import out and a removal puts it in, so each verdict
// is judged again, while a project whose every import can be rewritten holds one hash whatever it imports.
func forbiddenSourceFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	withheld := []string{}
	for _, file := range program.SourceFiles() {
		if !importsForbiddenSource(file) {
			continue
		}
		place := 0
		var visit ast.Visitor
		visit = func(node *ast.Node) bool {
			if specifier, forbidden := forbiddenSourceOf(node); specifier != nil {
				place++
				rewrite := forbiddenRewriteOf(program, file, node, specifier, forbidden)
				if rewrite.withheld != "" {
					withheld = append(withheld, fmt.Sprintf("%s\x00%d\x00%s",
						rule.FingerprintPath(program, file.FileName().AsString()), place, rewrite.withheld))
				}
			}
			return node.ForEachChild(visit)
		}
		file.AsNode().ForEachChild(visit)
	}
	slices.Sort(withheld)
	var ours []string
	for _, forbidden := range forbiddenSources {
		if forbidden.Provider == structureProvider {
			ours = append(ours, forbidden.Replacement)
		}
	}
	importable := mapped_module.CanImportFingerprint(program, ours)
	return sha256.Sum256(append(importable[:], strings.Join(withheld, "\n")...))
}

// importsForbiddenSource says whether one of the imports the compiler listed for a file names a forbidden source, so
// only such a file's tree is walked. It lists a `require` in a JavaScript file alone. One in a TypeScript file gets no
// fix whatever is installed, and whether it is reported is held by which replacements can be imported, so the
// fingerprint has nothing to hold of it here, and no file's text is searched for one:
// searching every file's on every run would add about 3% to a run after a small edit.
func importsForbiddenSource(file *ast.SourceFile) bool {
	return slices.ContainsFunc(file.Imports(), func(specifier *ast.Node) bool {
		return slices.ContainsFunc(forbiddenSources, func(forbidden forbiddenSource) bool {
			return specifier.Text() == forbidden.Specifier
		})
	})
}
