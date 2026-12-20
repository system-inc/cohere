package nexus

import (
	"crypto/sha256"
	"path"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/text_rules/folder_words"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/next_js"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// consistencyRequireKebabCaseFolderNameText are the rule's two messages, whose wording lives in
// `policy/messages/typescript/consistency-require-kebab-case-folder-name.json`: one for a folder whose name is not
// kebab-case, and one for a dynamic segment whose parameter is not camelCase.
var consistencyRequireKebabCaseFolderNameText = struct {
	folder    policy.MessageHandle
	parameter policy.MessageHandle
}{
	folder:    policy.MessageOf("nexus/consistency-require-kebab-case-folder-name", "folderNotKebabCase"),
	parameter: policy.MessageOf("nexus/consistency-require-kebab-case-folder-name", "parameterNotCamelCase"),
}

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
// The folders judged are the ones nexus/consistency-require-separated-folder-words judges, between the project root
// and the file, and nothing below node_modules, which holds packages, not the project's source. The root's own name is
// the checkout's, which nobody inside can rename. Each exception is told by structure, never by a list of paths, and
// the App Router's are the ones the folder and file casing census of 2026-12-06 found in the house's trees (#c3rekvk):
//
//   - A private folder, `_components`, is judged by the name after its underscore, which opts it out of routing and
//     is Next's, so `_form-fields` passes and `_formFields` asks for `_form-fields`. The census found 262, every one
//     kebab-case after its underscore.
//   - A route group, `(main-layout)`, is judged by the name inside its parentheses (next_js.RouteGroup), which never
//     reaches the URL. The census found 12, every one kebab-case inside.
//   - A dynamic segment, `[accountId]`, `[...slug]` or `[[...path]]`, passes when the parameter inside its brackets
//     is camelCase (next_js.DynamicSegment), since the code reads it as `params.accountId`, an identifier, and an
//     identifier is camelCase. Any other spelling is reported with the camelCase parameter it asks for, `[entity_key]`
//     asking for `[entityKey]`. The census found 107.
//   - A folder below an `app` folder that directly holds a route handler, `route.ts` or `route.tsx`, answers at a URL
//     named for its folder, so a kebab-case name and one dotted extension pass: `products.csv`, `me.json` and
//     `web-socket-shared-worker.js` serve a file of that name. The census found 6. A dotted folder that holds no
//     route handler, or sits outside an App Router tree, is no URL, and its dot is reported.
//   - Any other App Router folder, a parallel route's slot, `@modal`, or an intercepting route, `(..)photo`, is told
//     by its punctuation (next_js.IsRoutingFolder) and not judged. The census found none.
//   - A dot folder, `.storybook` or `.github`, whose name a tool reads by its exact spelling, is not judged. The
//     folders below one are still the project's, and judged.
//   - A Go package's folder, and any folder inside one, is Go's build's to name, as the separated-folder-words rule
//     leaves them to its cohere-go twin (goPackageFolders): a folder holding a file go reads as source, in the module
//     of the nearest go.mod above it.
//
// The finding is one per file, at the file's start, for the outermost folder that fails, as the separated-folder-words
// rule's is: a per-file cache keeps one file's findings, so a finding that sat once per folder would move to another
// file whenever the first was renamed. Renaming the folder clears every file's finding in it at once.
//
// The rule decides before any node is visited and declines the file there. It reads the path, and through the
// program's file system, which is ReadsOtherFiles, whether a dotted App Router folder holds a route handler and, for a
// path with a folder that fails, whether the directories down to it are Go packages. Both are its program fingerprint
// (kebabCaseFolderNameFingerprint), so the findings cache replays a file's verdict while they hold. Naming them
// relative to the run's directory is ReadsCompilerOptions.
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

		holdsRouteHandler := routeHandlerReader(ruleContext.Program)
		folders, index, found := outermostNonKebabFolder(
			settings.ProjectRoot,
			ruleContext.SourceFile.FileName().AsString(),
			holdsRouteHandler,
		)
		if !found {
			// Declining costs one walk of the path. Listening would cost a walk of the whole file to learn the
			// same thing.
			return nil
		}
		if inGoPackage(ruleContext.Program, settings.ProjectRoot, folders[:index+1]) {
			return nil
		}

		message, replacement := requestedFolderName(settings.ProjectRoot, folders, index, holdsRouteHandler)
		return rule.Listeners{
			ast.KindSourceFile: func(node *ast.Node) {
				ruleContext.ReportRange(node.Loc.WithEnd(node.Loc.Pos()), rule.Message{
					Id: message.Id,
					Description: message.Render(map[string]string{
						"folder":      folders[index],
						"replacement": replacement,
					}),
				})
			},
		}
	},
}

// kebabCaseFolderNameFingerprint is the rule's program fingerprint: the Go packages among the folders down to each
// file's outermost folder that fails (goPackageFingerprint), and the dotted App Router folders that hold a route
// handler (routeHandlerFolderFingerprint), the two things a verdict reads past the file's own path.
func kebabCaseFolderNameFingerprint(program rule.Program, options rule.Given[ProjectRootOptions]) [sha256.Size]byte {
	holdsRouteHandler := routeHandlerReader(program)
	outermost := func(projectRoot string, fileName string) ([]string, int, bool) {
		return outermostNonKebabFolder(projectRoot, fileName, holdsRouteHandler)
	}
	goPackages := goPackageFingerprint(program, options, outermost)
	routeHandlers := routeHandlerFolderFingerprint(program, options)
	hash := sha256.New()
	hash.Write(goPackages[:])
	hash.Write(routeHandlers[:])
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}

// routeHandlerFolderFingerprint is the dotted App Router folders in the program's paths that hold a route handler,
// each named relative to the run's directory (rule.FingerprintPath), sorted. A route handler coming or going in one
// moves it, and an edit anywhere else leaves it.
func routeHandlerFolderFingerprint(program rule.Program, options rule.Given[ProjectRootOptions]) [sha256.Size]byte {
	hash := sha256.New()
	if settings, configured := options.Read(); configured {
		holdsRouteHandler := routeHandlerReader(program)
		judged := map[string]bool{}
		var holders []string
		for _, sourceFile := range program.SourceFiles() {
			fileName := sourceFile.FileName().AsString()
			if judged[path.Dir(fileName)] {
				continue
			}
			judged[path.Dir(fileName)] = true
			folders, under := foldersInProject(settings.ProjectRoot, fileName)
			if !under {
				continue
			}
			directories := enclosingDirectories(settings.ProjectRoot, folders)
			for index := range folders {
				if isDottedRouteSegment(folders, index) && holdsRouteHandler(directories[index]) {
					holders = append(holders, rule.FingerprintPath(program, directories[index]))
				}
			}
		}
		slices.Sort(holders)
		for _, directory := range slices.Compact(holders) {
			hash.Write([]byte(directory))
			hash.Write([]byte{0})
		}
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}

// outermostNonKebabFolder is the folders between the project root and the file, outermost first, and the index of the
// first whose name fails (folderNamePasses), and false when there is none, when the file is not under the root, or
// when the file sits below node_modules. Whether that folder or one above it is a Go package is the caller's to ask,
// since only a file that would be reported needs the tree read.
func outermostNonKebabFolder(
	projectRoot string,
	fileName string,
	holdsRouteHandler func(directory string) bool,
) ([]string, int, bool) {
	folders, under := foldersInProject(projectRoot, fileName)
	if !under || slices.Contains(folders, nodeModulesFolder) {
		return nil, 0, false
	}
	for index := range folders {
		if !folderNamePasses(projectRoot, folders, index, holdsRouteHandler) {
			return folders, index, true
		}
	}
	return nil, 0, false
}

// folderNamePasses reports whether folders[index] passes, by the rule's doc comment: a dynamic segment's parameter
// camelCase, a route group's name kebab-case, any other App Router folder and any dot folder passing unjudged, and
// any other folder kebab-case after a private folder's underscore, or a kebab-case name with one extension where it is
// a route handler's URL.
func folderNamePasses(projectRoot string, folders []string, index int, holdsRouteHandler func(string) bool) bool {
	folder := folders[index]
	if _, parameter, _, dynamic := next_js.DynamicSegment(folder); dynamic {
		return isCamelCase(parameter)
	}
	if group, isGroup := next_js.RouteGroup(folder); isGroup {
		return isKebabCase(group)
	}
	if strings.HasPrefix(folder, ".") || next_js.IsRoutingFolder(folder) {
		return true
	}
	if isKebabCase(strings.TrimPrefix(folder, nextPrivateFolderPrefix)) {
		return true
	}
	segment, extension, dotted := strings.Cut(strings.TrimPrefix(folder, nextPrivateFolderPrefix),
		routeSegmentExtensionSeparator)
	return dotted && isKebabCase(segment) && isKebabCase(extension) &&
		isRouteHandlerFolder(projectRoot, folders, index, holdsRouteHandler)
}

// isDottedRouteSegment reports whether folders[index] sits below an App Router folder and holds a dot, so whether it
// holds a route handler is what decides it.
func isDottedRouteSegment(folders []string, index int) bool {
	return slices.Contains(folders[:index], appRouterFolder) &&
		strings.Contains(folders[index], routeSegmentExtensionSeparator)
}

// isRouteHandlerFolder reports whether folders[index] is a dotted App Router folder that directly holds a route
// handler, so its name is the URL the handler answers at.
func isRouteHandlerFolder(projectRoot string, folders []string, index int, holdsRouteHandler func(string) bool) bool {
	return isDottedRouteSegment(folders, index) &&
		holdsRouteHandler(enclosingDirectories(projectRoot, folders[:index+1])[index])
}

// requestedFolderName is the message a failing folders[index] is reported with and the name it asks for: a dynamic
// segment's brackets around its parameter in camelCase, a route group's parentheses around its name in kebab-case, and
// any other folder in kebab-case (kebabCaseName), keeping a private folder's underscore and, where the folder is a
// route handler's URL, the dot before its extension.
func requestedFolderName(
	projectRoot string,
	folders []string,
	index int,
	holdsRouteHandler func(string) bool,
) (policy.MessageHandle, string) {
	folder := folders[index]
	if opening, parameter, closing, dynamic := next_js.DynamicSegment(folder); dynamic {
		// The suggestion folds underscores into word boundaries, so a hyphen is folded into one first.
		camel := constantNameToCamelCase(strings.ReplaceAll(parameter, "-", "_"))
		return consistencyRequireKebabCaseFolderNameText.parameter, opening + camel + closing
	}
	if group, isGroup := next_js.RouteGroup(folder); isGroup {
		return consistencyRequireKebabCaseFolderNameText.folder, "(" + kebabCaseName(group) + ")"
	}
	name, private := strings.CutPrefix(folder, nextPrivateFolderPrefix)
	kebab := kebabCaseName(name)
	segment, extension, dotted := strings.Cut(name, routeSegmentExtensionSeparator)
	if dotted && !strings.Contains(extension, routeSegmentExtensionSeparator) &&
		isRouteHandlerFolder(projectRoot, folders, index, holdsRouteHandler) {
		kebab = kebabCaseName(segment) + routeSegmentExtensionSeparator + kebabCaseName(extension)
	}
	if private {
		kebab = nextPrivateFolderPrefix + kebab
	}
	return consistencyRequireKebabCaseFolderNameText.folder, kebab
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
