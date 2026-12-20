package nexus

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// separatedFolderWordsAtProject is the rule's options as a run rooted at `/project` decodes them.
var separatedFolderWordsAtProject = ProjectRootOptions{ProjectRoot: "/project"}

// Each flagged file is reported once, at its start, naming its outermost folder that runs words together and the
// name it asks for: a hyphen where the folder separates no words yet, and the folder's own separator where it does.
func TestConsistencyRequireSeparatedFolderWordsFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		fileName    string
		folder      string
		replacement string
	}{
		{"/project/source/formatoptions/Thing.ts", "formatoptions", "format-options"},
		{"/project/goengine/Thing.ts", "goengine", "go-engine"},
		{"/project/source/profileimages-leaf/Thing.tsx", "profileimages-leaf", "profile-images-leaf"},
		{"/project/source/text_formatoptions/Thing.ts", "text_formatoptions", "text_format_options"},
		{"/project/source/imessagebridge/Thing.ts", "imessagebridge", "imessage-bridge"},
		// An added word splits whole where it runs together with another word.
		{"/project/source/protocols/datagramsocket/Thing.ts", "datagramsocket", "datagram-socket"},
		{
			"/project/source/serviceTypesprofileimages/Thing.ts",
			"serviceTypesprofileimages",
			"serviceTypesProfileImages",
		},
		{"/project/source/ProfileJsonlines/Thing.ts", "ProfileJsonlines", "ProfileJsonLines"},
		// A private folder's name after its underscore is the project's own.
		{"/project/app/_formatoptions/Thing.tsx", "_formatoptions", "_format-options"},
		// A folder inside an App Router folder is still the project's.
		{"/project/app/[id]/networth/page.tsx", "networth", "net-worth"},
		// Two folders that run together are one finding, for the outermost.
		{"/project/formatoptions/jsonlines/Thing.ts", "formatoptions", "format-options"},
	}
	for _, testCase := range cases {
		test.Run(testCase.fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyRequireSeparatedFolderWords,
				testCase.fileName,
				"export const Value = 1;\n",
				separatedFolderWordsAtProject,
			)
			rule_testing.ExpectFindings(test, result, "runTogetherProjectFolder")
			want := `Folder name "` + testCase.folder + `" runs its words together. Use "` + testCase.replacement +
				"\" instead. A mind reading cold reads `format-options` at a glance and has to stop and parse " +
				"`formatoptions`, and a folder's name is read on every import line and every path, so its words " +
				"are separated."
			if got := result.Diagnostics[0].Message.Description; got != want {
				test.Errorf("message = %q, want %q", got, want)
			}
			if position := result.Diagnostics[0].Range; position.Pos() != 0 || position.End() != 0 {
				test.Errorf("finding at %d to %d, want zero width at the file's start", position.Pos(), position.End())
			}
		})
	}
}

// Words, separated names, names the lists cannot read, App Router folders and a file's own name all pass.
func TestConsistencyRequireSeparatedFolderWordsStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []string{
		"/project/source/workspace/Thing.ts",
		"/project/source/changelog/Thing.ts",
		// An added word, RFC 768's datagram, which the lists lack.
		"/project/source/protocols/datagram/DatagramNativeAdapter.ts",
		"/project/source/format-options/Thing.ts",
		"/project/source/format_options/Thing.ts",
		"/project/source/net-worth/by-payee/Thing.ts",
		"/project/source/cachedvfs/Thing.ts",
		"/project/source/automations/Thing.ts",
		// Case separates words, as a hyphen does.
		"/project/source/serviceTypes/Thing.ts",
		"/project/source/ProfileImages/Thing.ts",
		"/project/source/marketing-webhooks/Thing.ts",
		"/project/source/social-media-v2/Thing.ts",
		"/project/app/_components/Thing.tsx",
		// App Router folders, told by their punctuation. Each holds a part that runs together between two
		// separators, where no punctuation stops the split, so only the routing test keeps it clean.
		"/project/app/(main-profileimages-layout)/page.tsx",
		"/project/app/[...slug-profileimages-path]/page.tsx",
		"/project/app/@modal-profileimages-slot/page.tsx",
		"/project/app/(..)photo-profileimages-view/page.tsx",
		"/project/app/(oslayout)/page.tsx",
		"/project/app/[entityKey]/page.tsx",
		"/project/app/[...notfound]/page.tsx",
		"/project/app/[[...slugpath]]/page.tsx",
		"/project/app/@modalslot/page.tsx",
		"/project/app/(..)photoview/page.tsx",
		// A file's own name is not a folder.
		"/project/source/FormatOptions.ts",
		"/project/formatoptions.ts",
		// The go tool's fixture folder, whose name is the go tool's, in a tree with a Go module or without one.
		"/project/pkg/testdata/x.ts",
		"/project/testdata/Thing.ts",
	}
	for _, fileName := range cases {
		test.Run(fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyRequireSeparatedFolderWords,
				fileName,
				"export const Value = 1;\n",
				separatedFolderWordsAtProject,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// Only the project's own folders are judged: not the checkout's name, not a file outside the root, and nothing
// below node_modules, even under a folder of the project's that runs together.
func TestConsistencyRequireSeparatedFolderWordsJudgesOnlyTheProjectsFolders(test *testing.T) {
	test.Parallel()

	cases := []struct {
		projectRoot string
		fileName    string
	}{
		{"/checkouts/goengine", "/checkouts/goengine/source/Thing.ts"},
		{"/checkouts/goengine/", "/checkouts/goengine/Thing.ts"},
		{"/project", "/elsewhere/formatoptions/Thing.ts"},
		// A sibling whose name starts with the root's is not inside it.
		{"/project", "/projectformatoptions/source/Thing.ts"},
		{"/project", "/project/node_modules/somepackage/formatoptions/index.ts"},
		{"/project", "/project/formatoptions/node_modules/somepackage/index.ts"},
	}
	for _, testCase := range cases {
		test.Run(testCase.fileName, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				ConsistencyRequireSeparatedFolderWords,
				testCase.fileName,
				"export const Value = 1;\n",
				ProjectRootOptions{ProjectRoot: testCase.projectRoot},
			)
			rule_testing.ExpectClean(test, result)
		})
	}

	inside := rule_testing.RunWithOptions(
		test,
		ConsistencyRequireSeparatedFolderWords,
		"/checkouts/goengine/source/formatoptions/Thing.ts",
		"export const Value = 1;\n",
		ProjectRootOptions{ProjectRoot: "/checkouts/goengine"},
	)
	rule_testing.ExpectFindings(test, inside, "runTogetherProjectFolder")
}

// separatedFolderWordsGoModule is a go.mod the Go-package fixtures stand their module on.
const separatedFolderWordsGoModule = "module example.com/fixture\n\ngo 1.24\n"

// separatedFolderWordsAtFixture is the rule's options as a run rooted at a fixture's own directory decodes them.
func separatedFolderWordsAtFixture(directory string) ProjectRootOptions {
	return ProjectRootOptions{ProjectRoot: directory}
}

// A folder that is a Go package, or sits inside one, is cohere-go's rule's alone to judge, in Go's spelling (#4ppk9h8):
// a go.mod at or above it and a Go file in it make it a package, told from the tree on disk, so these run with a
// program. The same folder name where either is missing, or where go's walk never enters, is TypeScript's, and still
// reported with its fix.
func TestConsistencyRequireSeparatedFolderWordsLeavesAGoPackagesFoldersToGo(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name  string
		files map[string]string
		// subject is the file the rule is run on, and replacement the name it asks for, empty for none.
		subject     string
		replacement string
	}{
		{
			name: "a Go package's own folder",
			files: map[string]string{
				"go.mod":                   separatedFolderWordsGoModule,
				"formatoptions/options.go": "package formatoptions\n",
				"formatoptions/Options.ts": "export const Value = 1;\n",
			},
			subject: "formatoptions/Options.ts",
		},
		{
			name: "a folder inside a Go package",
			files: map[string]string{
				"go.mod":                          separatedFolderWordsGoModule,
				"parser/parser.go":                "package parser\n",
				"parser/cases/formatoptions/x.ts": "export const Value = 1;\n",
			},
			subject: "parser/cases/formatoptions/x.ts",
		},
		{
			name: "a Go package whose folder runs together, holding a testdata of fixtures",
			files: map[string]string{
				"go.mod":                             separatedFolderWordsGoModule,
				"markdownblocks/blocks_test.go":      "package markdownblocks\n",
				"markdownblocks/testdata/Heading.ts": "export const Value = 1;\n",
			},
			subject: "markdownblocks/testdata/Heading.ts",
		},
		{
			name: "a nested module's package",
			files: map[string]string{
				"tools/go.mod":              "module example.com/tools\n\ngo 1.24\n",
				"tools/typeaware/aware.go":  "package typeaware\n",
				"tools/typeaware/Checks.ts": "export const Value = 1;\n",
			},
			subject: "tools/typeaware/Checks.ts",
		},
		{
			name: "a plain TypeScript tree",
			files: map[string]string{
				"formatoptions/Options.ts": "export const Value = 1;\n",
			},
			subject:     "formatoptions/Options.ts",
			replacement: "format-options",
		},
		{
			name: "Go files in no module",
			files: map[string]string{
				"formatoptions/options.go": "package formatoptions\n",
				"formatoptions/Options.ts": "export const Value = 1;\n",
			},
			subject:     "formatoptions/Options.ts",
			replacement: "format-options",
		},
		{
			name: "a module's folder that holds no Go",
			files: map[string]string{
				"go.mod":                   separatedFolderWordsGoModule,
				"formatoptions/Options.ts": "export const Value = 1;\n",
			},
			subject:     "formatoptions/Options.ts",
			replacement: "format-options",
		},
		{
			name: "a Go file go never reads",
			files: map[string]string{
				"go.mod":                    separatedFolderWordsGoModule,
				"formatoptions/_options.go": "package formatoptions\n",
				"formatoptions/Options.ts":  "export const Value = 1;\n",
			},
			subject:     "formatoptions/Options.ts",
			replacement: "format-options",
		},
		{
			name: "a folder the module's go.mod ignores",
			files: map[string]string{
				"go.mod":                   separatedFolderWordsGoModule + "\nignore ./formatoptions\n",
				"formatoptions/options.go": "package formatoptions\n",
				"formatoptions/Options.ts": "export const Value = 1;\n",
			},
			subject:     "formatoptions/Options.ts",
			replacement: "format-options",
		},
		{
			name: "a folder below a directory go's walk never enters",
			files: map[string]string{
				"go.mod":                          separatedFolderWordsGoModule,
				"_scratch/formatoptions/x.go":     "package formatoptions\n",
				"_scratch/formatoptions/Thing.ts": "export const Value = 1;\n",
			},
			subject:     "_scratch/formatoptions/Thing.ts",
			replacement: "format-options",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFilesWithOptionsFor(
				test,
				ConsistencyRequireSeparatedFolderWords,
				testCase.files,
				testCase.subject,
				separatedFolderWordsAtFixture,
			)
			if testCase.replacement == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "runTogetherProjectFolder")
			want := `Use "` + testCase.replacement + `" instead.`
			if got := result.Diagnostics[0].Message.Description; !strings.Contains(got, want) {
				test.Errorf("message = %q, want it to ask %s", got, want)
			}
		})
	}
}

// separatedFolderWordsFingerprintOf is the rule's program fingerprint over a fixture rooted at its own directory, read
// through the Program the walk hands the rule, viewed under its own reads.
func separatedFolderWordsFingerprintOf(test *testing.T, files map[string]string, subject string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := ConsistencyRequireSeparatedFolderWords
	probe.Run = func(ruleContext rule.Context, options rule.Given[ProjectRootOptions]) rule.Listeners {
		fingerprint = ConsistencyRequireSeparatedFolderWords.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, subject, separatedFolderWordsAtFixture)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// The fingerprint is the Go packages among the folders a verdict reads, proven both ways: a folder above a run-together
// one becoming a package or ceasing to be one moves it, and an edit that changes no such folder leaves it, so the
// findings cache replays across it.
func TestConsistencyRequireSeparatedFolderWordsFingerprintsTheGoPackagesItReads(test *testing.T) {
	test.Parallel()
	const subject = "formatoptions/Options.ts"
	base := map[string]string{
		"go.mod":                   separatedFolderWordsGoModule,
		"formatoptions/Options.ts": "export const Value = 1;\n",
		"source/Other.ts":          "export const Other = 1;\n",
	}
	edited := func(changes map[string]string) map[string]string {
		files := map[string]string{}
		for name, contents := range base {
			files[name] = contents
		}
		for name, contents := range changes {
			files[name] = contents
		}
		return files
	}
	original := separatedFolderWordsFingerprintOf(test, base, subject)

	moves := map[string]map[string]string{
		"the run-together folder holding a Go file": edited(map[string]string{
			"formatoptions/options.go": "package formatoptions\n",
		}),
	}
	for name, files := range moves {
		if separatedFolderWordsFingerprintOf(test, files, subject) == original {
			test.Errorf("%s left the fingerprint unchanged, so a stale finding would replay", name)
		}
	}

	holds := map[string]map[string]string{
		"a Go file in a folder no verdict reads": edited(map[string]string{
			"source/source.go": "package source\n",
		}),
		"an edit to the subject": edited(map[string]string{
			subject: "export const Value = 2;\n",
		}),
	}
	for name, files := range holds {
		if separatedFolderWordsFingerprintOf(test, files, subject) != original {
			test.Errorf("%s moved the fingerprint, so the findings cache walks a file whose verdict cannot change",
				name)
		}
	}
}

// Reading the tree with a fingerprint keeps the rule in the findings cache's derived class, replayed while the
// fingerprint holds, rather than walked on every file of every run.
func TestConsistencyRequireSeparatedFolderWordsStaysCached(test *testing.T) {
	test.Parallel()
	entry := rule_testing.EntryOf(test, ConsistencyRequireSeparatedFolderWords)
	_, _, _, derived, uncacheable := program.CacheClasses([]rule.Entry{entry})
	if len(derived) != 1 || len(uncacheable) != 0 {
		test.Errorf("the rule is in %d derived and %d uncacheable, want the derived class alone", len(derived),
			len(uncacheable))
	}
}

// With no project root, nothing is judged, rather than the whole path judged against a guess. Run bound, so the
// docs capture never shows a file in a run-together folder as a clean example.
func TestConsistencyRequireSeparatedFolderWordsJudgesNothingWithoutARoot(test *testing.T) {
	test.Parallel()

	unconfigured := rule.Bind(ConsistencyRequireSeparatedFolderWords, rule.Given[ProjectRootOptions]{})
	result := rule_testing.RunBound(test, unconfigured, "/project/formatoptions/Thing.ts", "export const Value = 1;\n")
	rule_testing.ExpectClean(test, result)
}

// The registration's decoder takes the root a run discovered for a bare severity, and refuses any option element
// and a base that knows no root.
func TestConsistencyRequireSeparatedFolderWordsDecodesTheRunsRoot(test *testing.T) {
	test.Parallel()

	var entry rule.Entry
	for _, registered := range rule.Registered() {
		if registered.Name == ConsistencyRequireSeparatedFolderWords.Name {
			entry = registered
		}
	}
	if entry.Bind == nil {
		test.Fatalf("%s is not registered with a decoder", ConsistencyRequireSeparatedFolderWords.Name)
	}
	bound, bindError := entry.Bind(nil, rule.OptionsBase{ProjectRoot: "/checkouts/goengine"})
	if bindError != nil {
		test.Fatalf("binding at a root: %v", bindError)
	}
	inside := rule_testing.RunBound(test, bound, "/checkouts/goengine/jsonlines/Thing.ts", "export const Value = 1;\n")
	rule_testing.ExpectFindings(test, inside, "runTogetherProjectFolder")
	atRoot := rule_testing.RunBound(test, bound, "/checkouts/goengine/source/Thing.ts", "export const Value = 1;\n")
	rule_testing.ExpectClean(test, atRoot)

	if _, elementError := entry.Bind([]byte(`{}`), rule.OptionsBase{ProjectRoot: "/project"}); elementError == nil {
		test.Error("an option element decoded, and the rule takes none")
	}
	if _, rootError := entry.Bind(nil, rule.OptionsBase{}); rootError == nil {
		test.Error("a base with no project root decoded, and the rule would judge against a guess")
	}
}
