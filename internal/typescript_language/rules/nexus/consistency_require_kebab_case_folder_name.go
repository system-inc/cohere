package nexus

import (
	"crypto/sha256"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text_rules/folder_words"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// consistencyRequireKebabCaseFolderNameText is the rule's message, whose wording lives in
// `policy/messages/consistency-require-kebab-case-folder-name.json`.
var consistencyRequireKebabCaseFolderNameText = policy.MessageOf(
	"nexus/consistency-require-kebab-case-folder-name",
	"folderNotKebabCase",
)

// nextPrivateFolderPrefix opens an App Router private folder, `_components`, which Next.js leaves out of routing. The
// underscore is Next's, and the name after it is the project's.
const nextPrivateFolderPrefix = "_"

// appRouterFolder is the folder Next.js's App Router reads its routes from, whose folders below it are a URL's
// segments.
const appRouterFolder = "app"

// routeSegmentExtensionSeparator separates a route segment's name from the extension its URL carries, `products.csv`.
const routeSegmentExtensionSeparator = "."

// ConsistencyRequireKebabCaseFolderName reports a folder inside the project whose name is not kebab-case: lowercase
// letters and digits, words joined by single hyphens, as `net-worth`, `sign-in` and `v2` are (#c3rekvk).
// `markdown_blocks` asks for `markdown-blocks`, `serviceTypes` for `service-types` and `ProfileImages` for
// `profile-images`. A folder's name is read on every import line and every path, and one spelling for every folder
// means nobody guesses which of `markdown_blocks`, `markdownBlocks` and `markdown-blocks` a folder uses.
//
// It judges casing and separators only. Whether a lowercase name runs its words together is
// nexus/consistency-require-separated-folder-words' question, and whether a word is abbreviated is the folder check's
// in discovery, so each shape has one rule that owns it: `formatoptions` is kebab-case, and passes here.
//
// The folders judged are the ones nexus/consistency-require-separated-folder-words judges, told the same way, by
// structure and never by a list:
//
//   - Folders between the project root and the file. The root's own name is the checkout's, which nobody inside can
//     rename.
//   - Nothing below node_modules, which holds packages, not the project's source.
//   - No App Router folder, which Next.js reads by its punctuation (next_js.IsRoutingFolder): `[entityKey]` is a key
//     the code reads as `params.entityKey`, an identifier whose spelling is the identifier rules' to judge, and a
//     group, an interception or a slot is told by its opening character. A private folder's underscore is Next's,
//     and the name after it is the project's, so `_components` passes and `_formFields` asks for `_form-fields`.
//   - A folder below an `app` folder is a URL's segment, and a URL may carry an extension after a dot, so each part
//     between its dots is judged on its own: `products.csv`, `me.json` and `web-socket-shared-worker.js` are route
//     handlers serving a file of that name, six of them in the house's trees by the census of 2026-12-06 (#c3rekvk).
//     Outside an App Router tree a dot is no separator a folder's name may use.
//   - No dot folder, `.storybook` or `.github`, whose name a tool reads by its exact spelling. The folders below one
//     are still the project's, and judged.
//   - No Go package's folder, nor any folder inside one, which Go's build owns, as the separated-folder-words rule
//     leaves them to its cohere-go twin (goPackageFolders): a folder holding a file go reads as source, in the module
//     of the nearest go.mod above it.
//
// The finding is one per file, at the file's start, for the outermost folder that is not kebab-case, as the
// separated-folder-words rule's is: a per-file cache keeps one file's findings, so a finding that sat once per folder
// would move to another file whenever the first was renamed. Renaming the folder clears every file's finding in it at
// once.
//
// The rule decides before any node is visited and declines the file there. It reads the path, and for a path with a
// folder that is not kebab-case, the directories above that folder through the program's file system, which is
// ReadsOtherFiles, and those directories' Go packages are its program fingerprint (goPackageFingerprint), as the
// separated-folder-words rule's are. Naming them relative to the run's directory is ReadsCompilerOptions.
var ConsistencyRequireKebabCaseFolderName = rule.Rule[ProjectRootOptions]{
	Name:               "nexus/consistency-require-kebab-case-folder-name",
	NoListener:         rule.NoListenerDeclinesIrrelevantFiles,
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsOtherFiles,
	ProgramFingerprint: kebabCaseFolderNameFingerprint,
	Run: func(
		ruleContext rule.Context,
		options rule.Given[ProjectRootOptions],
	) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}
		settings, configured := options.Read()
		if !configured {
			// No root was handed in, so the checkout's own folders cannot be told from the project's, and
			// judging the whole path would report names nobody inside the project can change.
			return nil
		}

		folders, index, found := outermostNonKebabFolder(
			settings.ProjectRoot,
			ruleContext.SourceFile.FileName().AsString(),
		)
		if !found {
			// Declining costs one walk of the path. Listening would cost a walk of the whole file to learn the
			// same thing.
			return nil
		}
		if inGoPackage(ruleContext.Program, settings.ProjectRoot, folders[:index+1]) {
			return nil
		}

		return rule.Listeners{
			ast.KindSourceFile: func(node *ast.Node) {
				ruleContext.ReportRange(node.Loc.WithEnd(node.Loc.Pos()), rule.Message{
					Id: consistencyRequireKebabCaseFolderNameText.Id,
					Description: consistencyRequireKebabCaseFolderNameText.Render(map[string]string{
						"folder":      folders[index],
						"replacement": kebabCaseFolderName(folders[index], isRouteSegment(folders, index)),
					}),
				})
			},
		}
	},
}

// kebabCaseFolderNameFingerprint is the rule's program fingerprint, the Go packages among the folders down to each
// file's outermost folder that is not kebab-case (goPackageFingerprint).
func kebabCaseFolderNameFingerprint(program rule.Program, options rule.Given[ProjectRootOptions]) [sha256.Size]byte {
	return goPackageFingerprint(program, options, outermostNonKebabFolder)
}

// outermostNonKebabFolder is the folders between the project root and the file, outermost first, and the index of the
// first the rule judges whose name is not kebab-case, and false when there is none, when the file is not under the
// root, or when the file sits below node_modules. Whether that folder or one above it is a Go package is the caller's
// to ask, since only a file that would be reported needs the tree read.
func outermostNonKebabFolder(projectRoot string, fileName string) ([]string, int, bool) {
	folders, under := foldersInProject(projectRoot, fileName)
	if !under || slices.Contains(folders, nodeModulesFolder) {
		return nil, 0, false
	}
	for index, folder := range folders {
		if strings.HasPrefix(folder, ".") || next_js.IsRoutingFolder(folder) {
			continue
		}
		name := strings.TrimPrefix(folder, nextPrivateFolderPrefix)
		if !isRouteSegment(folders, index) {
			if !isKebabCase(name) {
				return folders, index, true
			}
			continue
		}
		for part := range strings.SplitSeq(name, routeSegmentExtensionSeparator) {
			if !isKebabCase(part) {
				return folders, index, true
			}
		}
	}
	return nil, 0, false
}

// isRouteSegment reports whether folders[index] sits below an App Router folder, so its name is a URL's segment.
func isRouteSegment(folders []string, index int) bool {
	return slices.Contains(folders[:index], appRouterFolder)
}

// isKebabCase reports whether name is lowercase ASCII letters and digits in words joined by single hyphens: no
// capital, no underscore, no hyphen at either end or beside another.
func isKebabCase(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") || strings.HasSuffix(name, "-") || strings.Contains(name, "--") {
		return false
	}
	for index := 0; index < len(name); index++ {
		character := name[index]
		if !isLowercaseLetter(character) && !isDigit(character) && character != '-' {
			return false
		}
	}
	return true
}

// kebabCaseFolderName is the kebab-case spelling the finding asks for. A private folder keeps Next's underscore, and
// the name after it is respelled, and a route segment keeps its dots, each part between them respelled on its own
// (kebabCaseName).
func kebabCaseFolderName(folder string, routeSegment bool) string {
	name, private := strings.CutPrefix(folder, nextPrivateFolderPrefix)
	kebab := kebabCaseName(name)
	if routeSegment {
		parts := strings.Split(name, routeSegmentExtensionSeparator)
		for index, part := range parts {
			parts[index] = kebabCaseName(part)
		}
		kebab = strings.Join(parts, routeSegmentExtensionSeparator)
	}
	if private {
		return nextPrivateFolderPrefix + kebab
	}
	return kebab
}

// kebabCaseName is name cut into words at each character that is no letter or digit and at each case boundary,
// lowercased and joined by hyphens. A case boundary is where folder_words.IsCaseBoundary ends a word, so `serviceTypes`
// is service and types and `URLSession` is url and session, or a capital after a digit, so `oauth2Client` is oauth2
// and client.
func kebabCaseName(name string) string {
	var words []string
	start := -1
	for index := 0; index <= len(name); index++ {
		if index == len(name) || !isLetterOrDigit(name[index]) {
			if start >= 0 {
				words = append(words, strings.ToLower(name[start:index]))
			}
			start = -1
			continue
		}
		if start < 0 {
			start = index
			continue
		}
		if folder_words.IsCaseBoundary(name, index) || (isUppercaseLetter(name[index]) && isDigit(name[index-1])) {
			words = append(words, strings.ToLower(name[start:index]))
			start = index
		}
	}
	return strings.Join(words, "-")
}

func isLowercaseLetter(character byte) bool {
	return 'a' <= character && character <= 'z'
}

func isUppercaseLetter(character byte) bool {
	return 'A' <= character && character <= 'Z'
}

func isDigit(character byte) bool {
	return '0' <= character && character <= '9'
}

func isLetterOrDigit(character byte) bool {
	return isLowercaseLetter(character) || isUppercaseLetter(character) || isDigit(character)
}
