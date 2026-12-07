package nexus

import (
	"crypto/sha256"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// forbiddenSource is one package we do not import, and what to import instead.
//
// A table rather than a branch per package: the original repeated the same report-and-rewrite four
// times for static imports and four more for call expressions, which is where the next entry gets
// added to one list and forgotten in the other.
type forbiddenSource struct {
	Specifier string
	// Replacement is the module the fix rewrites the specifier to, and empty for an entry whose
	// replacement has another API, where rewriting the string would break every binding: such an entry
	// reports with no fix, and its message names what to use.
	Replacement string
	// Message is the entry's message, whose wording lives in
	// `policy/messages/import-no-forbidden-source.json`.
	Message policy.MessageHandle

	// Owners are where the sanctioned wrapper lives, matched as path substrings. The wrapper imports
	// the forbidden source by design, so a file there is exempt, and reporting it would also have the
	// fix rewrite the wrapper into an import of itself. A package with no wrapper has no owner.
	Owners []string

	// RequiredModule, when set, is the module the entry sends a file to, and the entry applies only in a
	// program that has it: one whose `paths` map the name to a file in the program. A program without it
	// has nothing to use instead, so the entry is skipped there and the others still apply.
	RequiredModule string
}

// fileSystemModule is where nexus wraps Node's file system, the module the file system entries require.
const fileSystemModule = "@nexus/source/file-system/File"

// fileSystemSource is the entry for one name Node's file system is imported by.
//
// It has no fix. File and Directory return a failure as a value where Node's functions throw it, so
// their API is not Node's, and a specifier rewritten to theirs would leave every binding naming a
// function that isn't there. Nexus's own file system folder is where they wrap Node's, so it is the
// owner.
func fileSystemSource(specifier string) forbiddenSource {
	return forbiddenSource{
		Specifier:      specifier,
		Owners:         []string{"/source/file-system/"},
		Message:        policy.MessageOf("nexus/import-no-forbidden-source", "forbiddenFileSystemImport"),
		RequiredModule: fileSystemModule,
	}
}

var forbiddenSources = []forbiddenSource{
	{
		Specifier:   "next/navigation",
		Replacement: "@structure/source/router/Navigation",
		// Navigation spans its router directory: its useRouter hook imports Next's own.
		Owners:  []string{"/source/router/"},
		Message: policy.MessageOf("nexus/import-no-forbidden-source", "forbiddenNavigationImport"),
	},
	{
		Specifier:   "next/link",
		Replacement: "@structure/source/components/navigation/Link",
		// A single file, since the components beside it must still use the wrapper.
		Owners:  []string{"/source/components/navigation/Link.tsx"},
		Message: policy.MessageOf("nexus/import-no-forbidden-source", "forbiddenLinkImport"),
	},
	{
		Specifier:   "next/image",
		Replacement: "@structure/source/components/images/Image",
		Owners:      []string{"/source/components/images/Image.tsx"},
		Message:     policy.MessageOf("nexus/import-no-forbidden-source", "forbiddenImageImport"),
	},
	{
		Specifier:   "framer-motion",
		Replacement: "motion/react",
		Message:     policy.MessageOf("nexus/import-no-forbidden-source", "forbiddenMotionImport"),
	},
	fileSystemSource("node:fs"),
	fileSystemSource("fs"),
	fileSystemSource("node:fs/promises"),
	fileSystemSource("fs/promises"),
}

// forbiddenSourceRequiredModules are the modules the table's entries require, each once, in the table's order.
var forbiddenSourceRequiredModules = func() []string {
	modules := []string{}
	for _, forbidden := range forbiddenSources {
		if forbidden.RequiredModule != "" && !slices.Contains(modules, forbidden.RequiredModule) {
			modules = append(modules, forbidden.RequiredModule)
		}
	}
	return modules
}()

// ImportNoForbiddenSource replaces framework-coupled packages with the framework-independent
// equivalents shipped from @structure/source, and refuses Node's file system where nexus's File and
// Directory are there to use instead.
//
//	valid:   import Link from '@structure/source/components/navigation/Link'
//	invalid: import Link from 'next/link'
//	invalid: const { motion } = require('framer-motion')
//	invalid: const module = await import('next/image')
//	invalid: import { readFileSync } from 'node:fs'
//
// The fix rewrites only the specifier string, never the import clause, and that restraint is the
// interesting decision. The TypeScript original rebuilds the whole declaration for the next/image
// case so a default import becomes a named one, which means the fix is guessing at the replacement
// module's export shape from inside a rule that cannot see it. Rewriting the string is the part
// that is always correct; if the bindings also need to change, the compiler says so immediately and
// a human makes that call with the module in front of them. Node's file system is the case where
// even the string can't be rewritten, since File and Directory are not Node's API under another name,
// so its entries report with no fix.
//
// # Which programs
//
// The Next and motion entries apply everywhere. The file system entries apply only in a program that
// has nexus's file system module: one whose `paths` map `@nexus/source/file-system/File` to a file in
// the program, read through mappedModulePaths and mappedModuleFiles. A project whose nexus predates
// the module, or that has no nexus, has nothing to use instead, so a file there that imports `node:fs`
// is not reported. That read is of the program, so the files the module's name maps to are the rule's
// program fingerprint: the run after a project gains the module judges every file again.
var ImportNoForbiddenSource = rule.Rule[rule.NoOptions]{
	Name: "nexus/import-no-forbidden-source",

	// Whether the program has a required module is where its `paths` map the name, a compiler option,
	// and whether a file sits there, a read of the program's other files.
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
		fileName := strings.ReplaceAll(ruleContext.SourceFile.FileName().AsString(), `\`, "/")
		report := func(specifierNode *ast.Node, source string) {
			for _, forbidden := range forbiddenSources {
				if source != forbidden.Specifier {
					continue
				}
				for _, owner := range forbidden.Owners {
					if strings.Contains(fileName, owner) {
						return
					}
				}
				// Read only for a file that imports the source, since most import none of them.
				if forbidden.RequiredModule != "" && !programHasModule(ruleContext.Program, forbidden.RequiredModule) {
					return
				}
				message := rule.Message{Id: forbidden.Message.Id, Description: forbidden.Message.Render(nil)}
				if forbidden.Replacement == "" {
					ruleContext.ReportNode(specifierNode, message)
					return
				}
				ruleContext.ReportNodeWithFixes(
					specifierNode,
					message,
					ruleContext.ReplaceNode(specifierNode, "'"+forbidden.Replacement+"'"),
				)
				return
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
				report(declaration.ModuleSpecifier, declaration.ModuleSpecifier.Text())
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
				report(call.Arguments.Nodes[0], source)
			},
		}
	},
}

// programHasModule says whether the program's `paths` map a module's name to a file in the program. A nil
// program, one that could not be built, has no module to read.
func programHasModule(program rule.Program, moduleName string) bool {
	if program == nil {
		return false
	}
	modulePaths := mappedModulePaths(program.Options(), program.GetCurrentDirectory(), moduleName)
	return len(mappedModuleFiles(program, modulePaths)) > 0
}

// forbiddenSourceFingerprint is the rule's program fingerprint: for each module an entry requires, the path of
// each file its name maps to. Whether a file sits there is all the rule reads of it, so its text is left out,
// and an edit to the module doesn't walk every file again. The paths that map it are compiler options, which
// the findings key already holds.
func forbiddenSourceFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	hash := sha256.New()
	for _, moduleName := range forbiddenSourceRequiredModules {
		hash.Write([]byte(moduleName))
		hash.Write([]byte{0})
		modulePaths := mappedModulePaths(program.Options(), program.GetCurrentDirectory(), moduleName)
		for _, moduleFile := range mappedModuleFiles(program, modulePaths) {
			hash.Write([]byte(rule.FingerprintPath(program, moduleFile.FileName().AsString())))
			hash.Write([]byte{0})
		}
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}
