package guard

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// allowedRuleImports are the packages of ours a rule package may depend on.
//
// `internal/rule` is the interface a rule codes against, so depending on it is the entire point.
var allowedRuleImports = map[string]bool{
	"github.com/system-inc/cohere/internal/typescript_language/rule": true,

	// The generated Tailwind collapse table and its gate. Exact rather than a prefix, because a
	// prefix without a trailing slash would also admit `internal/tailwindanything`, and one with a
	// trailing slash matches no package at all when the package is the directory itself.
	"github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/collapse": true,
	// Our policy both languages read as data: rule names, message text. It imports only the
	// standard library and moves when a shared decision changes, which is the event a rebuild should
	// follow. Measured on 2026-10-03 when Base's bare-throw rule began rendering its message from it,
	// three warm rounds each under the same load: editing a rule that imports it rebuilds in 1.13 to
	// 1.25s, editing one that does not in 1.21 to 1.23s, and editing policy itself in about 0.2s.
	"github.com/system-inc/cohere/policy": true,
	// The TypeScript-only message files, which every rule package that renders a message imports for its side effect
	// (#m6wfcwn). It embeds JSON and imports only policy, on this list, so it is a leaf by its imports, and it changes
	// only when a TypeScript rule's wording does, which is an edit to the rule as well.
	"github.com/system-inc/cohere/policy/messages/typescript": true,
	// How a source file's name reads to a TypeScript decision: an Adamic `.a` name as `.ts` (#6mhafvb).
	// Every rule that decides on a name's `.ts` ending asks it (#kwt1htp), and a guard of its own holds
	// them to it. It imports only `strings`, so it is a leaf itself and costs a rule edit nothing.
	"github.com/system-inc/cohere/internal/typescript_language/source_name": true,
	// What a test is: a `.Test` file, a scenes file, a file in a `tests` folder, and the stems that pair a test with
	// its subject (#9hrmtjk). It imports only `strings` and source_name, on this list, so it is a leaf by its imports,
	// and it changes only when what a test is does. Only its readers import it, never rule or the settings readers,
	// so its edit reruns the test binaries that ask what a test is and no others. Measured on 2026-12-19 with `go
	// list -test -deps`: 19 of 495 test binaries link it, where the same notions in source_name were linked by 354 of
	// 494.
	"github.com/system-inc/cohere/internal/typescript_language/test_material": true,
	// The string measurements no language owns: JavaScript's whitespace, graphemes and edit distance. They sat under
	// the shelf's prefix, as ecmascript/text, until the 0.2.0 layout gave them a shelf of their own, and they move no
	// more often there: the package imports only the standard library.
	"github.com/system-inc/cohere/internal/text": true,
	// The ids, phis and single assignment the high-level IR and Adamic's flow graph share (#ejcnkja).
	// It imports only the standard library, and every rule package that names it reached it through
	// the high-level IR already, which is under the shelf's prefix, so naming it directly adds no
	// package to any rule edit's rebuild.
	"github.com/system-inc/cohere/modules/static_single_assignment": true,
	// The vocabularies both Go languages read: the abbreviation words' loader and finder, and the shouting
	// safe list and masks. Each moved out of package nexus so cohere-go's rules could read the same data
	// without linking the TypeScript checker (#ec8mvbg). internal/text_rules/abbreviation imports only the standard
	// library and policy, and internal/text_rules/shouting only the standard library and internal/text, on this list,
	// so both are leaves by their imports and change only when the vocabulary does. Measured on 2026-11-05, three
	// warm rounds each of `go build ./internal/typescript_language/registry` after a one-comment edit, under a load
	// average of about 44: editing internal/text_rules/shouting rebuilds in 0.27 to 0.39s and
	// internal/text_rules/abbreviation in 0.32 to 0.73s, with nothing past them rebuilt; editing a nexus rule, which
	// imports both, 6.92 to 8.27s, and a base rule, which imports neither, 4.61 to 6.19s. nexus holds 89 source files
	// to base's 33, so the load and the package's own size dominate that gap; it does not isolate the imports.
	"github.com/system-inc/cohere/internal/text_rules/abbreviation": true,
	"github.com/system-inc/cohere/internal/text_rules/shouting":     true,
	// The SQL reading nexus/security-no-interpolated-sql-string and its cohere-go twin share: which holes in SQL text
	// sit inside a quoted value or bare after a comparison. It moved out of package nexus so the Go rule reads SQL as
	// the TypeScript one does without linking the TypeScript checker, the move internal/text_rules/shouting made. It
	// imports only `strings`, and `go list -deps` names nothing past the standard library, so it is a leaf by its
	// imports, and it changes only when the shared reading does. Measured on 2026-11-05, three warm rounds each of `go
	// build ./internal/typescript_language/registry` after a one-comment edit, under a load average of about 19 to 20
	// (31 over fifteen minutes): editing internal/text_rules/sql_text rebuilds in 0.12 to 0.13s, and `go build -v`
	// shows it is the only package rebuilt, since a comment leaves its export data unchanged; editing the nexus rule
	// that imports it, 2.57 to 2.76s.
	"github.com/system-inc/cohere/internal/text_rules/sql_text": true,
	// The warning-comment judgment nexus/consistency-no-warning-comment and its cohere-go twin share: the words, the
	// whole-word test and the masks (#jmx59gd). It imports only the standard library and internal/text_rules/shouting,
	// a leaf on this list, so it is a leaf by its imports, and it changes only when the shared judgment does. Measured
	// on 2026-11-06, three rounds of `go build ./internal/typescript_language/registry` after a one-comment edit, under
	// a load average of about 30: 0.20 to 0.25s, and `go build -v` shows it is the only package rebuilt.
	"github.com/system-inc/cohere/internal/text_rules/warning_comment": true,
	// The separated-folder-words judgment nexus/consistency-require-separated-folder-words and its cohere-go twin
	// share: the parts, the pieces a split may use and the tie rule (#narw7aq). It imports only the standard library
	// and policy, on this list, so it is a leaf by its imports, and it changes only when the shared judgment does.
	// Measured on 2026-11-06, three rounds of `go build ./internal/typescript_language/registry` after a one-comment
	// edit, under a load average of about 24 to 34: 0.24 to 0.26s, and `go build -v` shows it is the only package
	// rebuilt.
	"github.com/system-inc/cohere/internal/text_rules/folder_words": true,
	// The file-name judgment nexus/consistency-no-utils-file-name and nexus/consistency-no-abbreviated-file-name share
	// with their cohere-go twins: a file name's words, and what the utils word and the abbreviation vocabulary make of
	// them (#2xt6v5r). It imports only the standard library, internal/text_rules/folder_words and
	// internal/text_rules/abbreviation, both on this list, so it is a leaf by its imports, and it changes only when the
	// shared judgment does. Measured on 2026-11-09, three rounds of `go build -v
	// ./internal/typescript_language/registry` after a one-comment edit, under a load average of about 39: `go build
	// -v` names it as the only package rebuilt each time, and the build itself took 0.49s to under a second once
	// steward's queue for a token was taken out.
	"github.com/system-inc/cohere/internal/text_rules/file_name_words": true,
	// The word-casing judgment nexus/consistency-no-uppercase-initialism and its cohere-go twin share: how a run of
	// capitals in a name is spelled as words, and whether that spelling is certain (#asg9zrq). It imports only the
	// standard library, policy and internal/text_rules/shouting, both on this list, so it is a leaf by its imports, and
	// it changes only when the shared judgment does.
	"github.com/system-inc/cohere/internal/text_rules/word_casing": true,
	// The replaced-words reading nexus/consistency-no-replaced-word asks of a declared name and of a file's name: which
	// word of it holds a word we have replaced (#rdj544w). It imports only the standard library, policy,
	// internal/text_rules/abbreviation and internal/text_rules/file_name_words, all on this list, so it is a leaf by
	// its imports, and it changes only when the reading does.
	"github.com/system-inc/cohere/internal/text_rules/replaced_words": true,
	// The product-names reading nexus/boundary-no-product-name asks of a library's names, comments and strings: which
	// word or domain names a product (#4de1x11). It imports only the standard library, policy and
	// internal/text_rules/file_name_words, both on this list, so it is a leaf by its imports, and it changes only when
	// the reading does.
	"github.com/system-inc/cohere/internal/text_rules/product_names": true,
	// What a directory below a Go module's own is to the module, and which files go reads as source, as go's walk of
	// ./... decides them: the Go side's census and nexus/consistency-require-separated-folder-words read one decision,
	// so the TypeScript rule leaves a Go package's folders to its cohere-go twin by the walk the census takes
	// (#4ppk9h8).
	// It imports only the standard library and reads no disk itself, each caller handing it what a directory holds, so
	// it is a leaf by its imports, and it changes only when go's walk does. Measured on 2026-12-04, three rounds of `go
	// build -v ./internal/typescript_language/registry` through steward after a one-comment edit, under a load average
	// of about 37 to 39: 0.58 to 0.82s wall, steward's own start included, and `go build -v` names it as the only
	// package rebuilt each time.
	"github.com/system-inc/cohere/internal/go_language/go_directories": true,
	// What a project says it is in its settings file's `project` key, which nexus's test-material rules read to judge a
	// file by who imports it. It moved out of package rule so the settings file's reader names the one type without
	// linking rule (#409q5yq). It imports nothing, so it is a leaf by its imports, and it changes only when the kinds a
	// project may declare do.
	"github.com/system-inc/cohere/internal/settings/project_kind": true,
	// What a Cloudflare Worker's wrangler config runs on workerd, which the settings file's reader finds and nexus's
	// worker rules read from their options (#4j38rwd). A package of its own so the reader and the rules name the one
	// type without a rule linking the reader. It imports nothing, so it is a leaf by its
	// imports, and it changes only when what a worker says does.
	"github.com/system-inc/cohere/internal/settings/workerd": true,
	// The names of the rules internal/driver addresses by name, as string constants, so the driver reads them without
	// linking the rule packages (#ed15d0h). It imports nothing, so it is a leaf by its imports, and it changes only
	// when one of those rules is renamed, which is an edit to the rule as well.
	"github.com/system-inc/cohere/internal/typescript_language/rule_names": true,
}

// allowedRuleImportPrefixes are subtrees a rule package may depend on wholesale.
//
// What makes an import expensive is not depth but movement: a rebuild is triggered by a dependency
// changing, and neither of these changes when someone edits a rule. So they cost a rule edit
// nothing, and refusing them would push legitimate dependencies into a worse shape for no measured
// gain.
//
// `internal/typescript_language/ecmascript/` and `internal/typescript_language/type_checking/` are the shared shelf,
// which is the thing rules are supposed to reach for. They also hold what vendoring leaves behind: a ported ECMAScript
// regex parser the regex rules read patterns with, and tsgolint's type-checker helper shelf. Neither is re-synced
// against anything, so both move when we change a shared decision rather than when an upstream releases.
//
// Measured twice, independently, when `no-invalid-regexp` first reached the parser: editing a
// rule that imports the parser and editing one that does not both rebuild in 0.30s warm, and a rule edit stays in the
// ~1.9s band it was in before the import existed. Editing the parser itself costs 3.24s, which is
// the real depth cost and is paid by whoever edits the parser rather than by rule authors.
//
// `internal/typescript_language/rules/tailwind/collapse/` is the generated collapse table and its gate. It is
// regenerated when Tailwind releases and at no other time, which is the movement property this list is about rather
// than an exception to it. Measured on 2026-08-23, three warm rounds each: editing a tailwind rule that imports it
// rebuilds in 0.06s against 0.07s for a rule that imports nothing, which is noise. Editing the table itself costs 1.34s
// for a full binary rebuild, and that is paid by whoever regenerates it rather than by rule authors, which is the same
// shape as the regex parser above.
//
// Widened from `ecmascript/` to `utils/` on 2026-08-23, when the first lift out of a rule package
// landed and this guard refused it. `jsx/` is our own code rather than vendored, which looked like
// the distinction that mattered and is not: the rationale above is movement rather than provenance,
// and a shared helper moves when someone changes a shared decision, which is exactly the event a
// rebuild should follow. Measured on the same tree, three warm rounds:
//
//	editing a rule that imports jsx/     1.24s
//	editing a rule that imports nothing  1.20s
//	editing jsx/ itself                  0.42s
//
// A 0.04s difference is noise, and there is no cliff to protect against. Refusing the import would
// have pushed every lifted helper back into one rule package, which is the drift the retrofit guard
// in this same file exists to prevent. Two guards of ours would have been pulling against each
// other, and the measurement is what says which one was wrong.
var allowedRuleImportPrefixes = []string{
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/",
	"github.com/system-inc/cohere/internal/typescript_language/type_checking",
}

// A rule edit must not trigger a deep rebuild, and this is a build-time check rather than a review
// convention because the cost of losing it is measured and large.
//
// Measured on this tree: editing a rule package rebuilds in about 1.8s, while editing something
// deep in the import graph costs 8.52s, a 4.2x cliff on the loop a rule author sits in all day.
// The depth that causes it is invisible in review, because the import that does it looks completely
// reasonable in the file that adds it. So it is asserted here, where it fails loudly the moment it
// stops being true.
//
// The constraint is deliberately "do not depend on things that move" rather than the simpler "do
// not depend on anything." Those came apart the first time a rule package legitimately needed
// vendored upstream: the simpler rule would have rejected an import that costs nothing, which is
// how a guard stops being trusted and starts being worked around.
func TestRulePackagesStayLeaves(test *testing.T) {
	test.Parallel()

	/*
	 * A rule package is one that registers rules, not merely one that lives under `rules/`.
	 *
	 * The two were the same thing while every directory under `rules/` held rules and nothing else.
	 * They came apart when each namespace's own machinery moved in beside its rules: the Tailwind
	 * collapse language, React's vendored conformance corpus and the score computed against it. Those
	 * are not on the loop a rule author sits in, and the guard reported all three as violations for
	 * importing exactly what they exist to import.
	 *
	 * Registration is the honest test because it is what makes a package cost a rule edit anything:
	 * `registry` imports every registering package, so a deep import inside one is on the rebuild
	 * path for all of them. A package that registers nothing is not.
	 */
	listed, imports := listImports(test, "./internal/typescript_language/rules/...")
	rulePackages := registeringPackages(test, listed)
	if len(rulePackages) == 0 {
		// A check that found nothing to check passes for the wrong reason, which is the same shape
		// as the defect it guards against.
		test.Fatal("found no rule packages, so this test proved nothing")
	}

	for _, rulePackage := range rulePackages {
		for _, imported := range imports[rulePackage] {
			if !strings.HasPrefix(imported, "github.com/system-inc/cohere/") {
				// Third-party and standard-library imports are not what this guards: the compiler
				// shim is most of what a rule touches, and it is not ours to be deep in.
				continue
			}
			if allowedRuleImports[imported] || hasAllowedPrefix(imported) {
				continue
			}

			// The message's em-dash is spelled as its escape, so the text it prints stays byte for byte.
			test.Errorf(
				"rule package %s imports %s, which pushes rules off the leaf \u2014 a leaf edit rebuilds in about 1.8s, a deep one in about 8.5s",
				rulePackage, imported,
			)
		}
	}
}

// hasAllowedPrefix reports whether an import sits in a subtree rules may depend on wholesale.
func hasAllowedPrefix(imported string) bool {
	for _, prefix := range allowedRuleImportPrefixes {
		if strings.HasPrefix(imported, prefix) {
			return true
		}
	}
	return false
}

// listImports returns the import paths matching a pattern, in go list's order, and what each imports directly,
// from the module root.
func listImports(test *testing.T, pattern string) ([]string, map[string][]string) {
	test.Helper()
	// Tests run in their own package directory, and the pattern is written relative to the module root.
	root := filepath.Join("..", "..", "..")
	// go list reads the packages' sources in a process of its own, so Go's test cache keys on them only through
	// the listing build_inputs records them from (#4p82x8d). It names their dependencies too, which DepOnly marks.
	listed := []string{}
	imports := map[string][]string{}
	for _, each := range build_inputs.Listing(test, root, []string{"ImportPath", "Imports", "DepOnly"}, pattern) {
		if each.DepOnly {
			continue
		}
		listed = append(listed, each.ImportPath)
		imports[each.ImportPath] = each.Imports
	}
	return listed, imports
}

// registeringPackages narrows a package list to those that actually register rules.
//
// Measured by the presence of a `*_register.go` file, which is the convention every rule in this
// tree follows and which `TestEveryRuleIsRegistered` independently holds to.
func registeringPackages(test *testing.T, packages []string) []string {
	test.Helper()

	const modulePrefix = "github.com/system-inc/cohere/"
	registering := make([]string, 0, len(packages))
	for _, importPath := range packages {
		directory := strings.TrimPrefix(importPath, modulePrefix)
		matches, globError := filepath.Glob(filepath.Join("..", "..", "..", directory, "*_register.go"))
		if globError != nil {
			test.Fatalf("looking for registrations in %s: %v", importPath, globError)
		}
		if len(matches) > 0 {
			registering = append(registering, importPath)
		}
	}
	return registering
}
