package driver

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/tsoptions"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/registry"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// findingsCacheKey covers everything a cacheable rule's answer depends on that every file reads alike, beyond its own
// bytes and its own settings: the binary, the bytes of every file in the tsconfig's extends chain, the rule set in
// order, and where the program's linted files have each rule off. Any change to one makes every entry a miss at once.
// A file's own settings are its entry's (program.LintCacheEntry.Settings, settingsFingerprintOf), so an edit to one
// repository's Cohere.ts re-judges that repository's files alone (#r1wsj43).
//
// Where the project sits is not in it, so a copy of the project taken with its cache replays what the original
// recorded (program.RelocatableRunCacheKeyParts, #cqzwpnc): a commit gate's extract and a fresh lane are such copies.
// Every path the key and the entries hold is named from the root (program.PathAnchor), and each path outside the
// root by the whole path with its bytes, so a moved project whose tsconfig extends a file outside it that changed
// still misses. No finding holds where the tree sits but by its file's path, which the table stores from the root and
// a replay spells as this run does: a census of three projects, each checked cold at two paths, found every
// finding identical once the root was normalized.
//
// The tsconfig chain is in it because it decides how a file parses, and a cacheable rule walks the parse.
//
// A rule may ask whether another rule is on (rule.Context.RuleOnFor, RuleOnEverywhere and RuleOffSomewhere), and
// its verdict and its words then depend on that rule's settings, which no entry's own rule list holds. RuleOnFor
// asks of the file's own resolution, which its own settings fingerprint fixes. RuleOnEverywhere and RuleOffSomewhere
// ask of every linted file's, in every repository of the program, so their whole answer is in the key: each rule
// another may ask about that some linted file has off, the first file it is off for, and the override or nested
// settings file that turns it off there, which a withdrawn trust's finding names (Graph.RulesOffSomewhere, #pcdwwnr).
// A guard turned off in any repository, or a file added or removed that changes the first one it is off for, moves it,
// and every rule runs again on every file. A rule nobody asks about has no such answer to hold, so a file added ahead
// of every other moves nothing for it (#p607bhs).
//
// The directive catalog every file's directives are read against is the union of every configuration's rule keys,
// and it is not in the key: a file with a directive is dispatched on every run, replay or not, and its directives
// are read and tallied against this run's catalog (program.LintCacheEntry.Directives), so no cached answer holds it.
//
// graph's tsconfig is configurationFileName, and facts are what else tells this program's section from another's: none
// for the project's own program, whose key is the above alone, and a runtime's name, roots and repository for a
// runtime's (runtimeKeyFacts), whose own slot keeps its findings (#zbed9xx).
func findingsCacheKey(
	invocation *cohereInvocation,
	graph *program.Graph,
	root string,
	configurationFileName string,
	runtimeFacts ...string,
) (program.RunCacheKeyParts, error) {
	anchor := program.NewPathAnchor(root)
	facts, compilerOptionsFactsError := compilerOptionsFacts(graph, root, configurationFileName)
	if compilerOptionsFactsError != nil {
		return program.RunCacheKeyParts{}, compilerOptionsFactsError
	}
	facts = append(facts, "rules-off-somewhere="+strings.Join(graph.RulesOffSomewhere(), "\x00"))
	// The `tests` folders Next serves as routes, which the rules read through rule.TestsRoutesOf, the same function.
	facts = append(facts, rule.TestsRoutesOf(graph.Program).KeyFact())
	names := make([]string, 0, len(registry.All()))
	for _, registered := range registry.All() {
		names = append(names, registered.Name)
	}
	facts = append(facts, "rules="+strings.Join(names, "\x00"))
	facts = append(facts, runtimeFacts...)
	return program.RelocatableRunCacheKeyParts(invocation.executable, invocation.runningExecutable, anchor, facts...)
}

// keepSettingsFingerprints computes the settings fingerprint of the run's configuration and of each nested
// repository's, once each, and keeps it on that configuration, which a file's cached findings are keyed on
// (settings.Configuration.SettingsFingerprintFor).
//
// Mutates: graph its configuration and each nested one keep their fingerprints, which the walk keys entries on
func keepSettingsFingerprints(graph *program.Graph, location projectLocation) error {
	if graph.LintConfiguration == nil {
		return nil
	}
	anchor := program.NewPathAnchor(location.Root)
	fingerprint, settingsFingerprintOfError := settingsFingerprintOf(location, graph.LintConfiguration, anchor)
	if settingsFingerprintOfError != nil {
		return settingsFingerprintOfError
	}
	graph.LintConfiguration.KeepSettingsFingerprint(fingerprint)
	for _, repository := range graph.LintConfiguration.Nested() {
		nested, nestedFingerprintError := settingsFingerprintOf(
			nestedLocation(repository, location.Root),
			repository.Configuration,
			anchor,
		)
		if nestedFingerprintError != nil {
			return nestedFingerprintError
		}
		repository.Configuration.KeepSettingsFingerprint(nested)
	}
	return nil
}

// settingsFingerprintOf is the digest of everything configuration, loaded for location, judges all its files by alike,
// to which SettingsFingerprintFor adds the per-file sets each file gets:
//
//   - every source of its chain, each by its path from the project root and the hash of the bytes the loader read, an
//     embedded set's text among them (settings.Configuration.SourceDigests). The disk isn't read again: a file saved
//     since the load would leave the old settings' findings under the new ones' key (#fnxg0d6). Under zero config they
//     are the detected sets and the project's own file when it has one. A base edited alone changes which rules run and
//     with what options, and a settings file's `settings` and `reasons` are among its bytes. The file's name is in it
//     even when it is absent, since a Cohere.ts created where a repository kept none changes what judges its files. A
//     project with no settings file whose tsconfig reaches a library of ours has that missing file at the head of its
//     chain, the layer the library's sets are read into, so a source that is not there is keyed as absent, never
//     refused: refusing it left such a project with no findings cache on any run;
//   - under zero config, whether each per-file set applies to any file and which stylesheet makes the project
//     Tailwind's (DetectionFingerprint), decided by the files the configuration governs;
//   - which library of ours gave the sets, and the module that recognized it: the outcome, never the module's
//     bytes.
func settingsFingerprintOf(
	location projectLocation,
	configuration *settings.Configuration,
	anchor program.PathAnchor,
) ([sha256.Size]byte, error) {
	digest := sha256.New()
	fmt.Fprintf(digest, "settings-file %s\n", anchor.Stable(location.LintConfigurationFileName))
	for _, source := range configuration.SourceDigests {
		switch {
		case source.IsAbsent:
			fmt.Fprintf(digest, "source %s absent\n", anchor.Stable(source.Path))
		case source.Digest == [sha256.Size]byte{}:
			return [sha256.Size]byte{}, fmt.Errorf("%s was read for the settings and changed meanwhile", source.Path)
		default:
			fmt.Fprintf(digest, "source %s=%x\n", anchor.Stable(source.Path), source.Digest)
		}
	}
	fmt.Fprintf(digest, "detected-sets=%s\n", configuration.DetectionFingerprint())
	fmt.Fprintf(digest, "library=%s\n", configuration.Detection.Outcome(anchor.Stable))
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], digest.Sum(nil))
	return fingerprint, nil
}

// typesCacheKey covers what a file's semantic diagnostics depend on that no shape fingerprint sees: the binary and the
// compiler options, as the bytes of graph's tsconfig, configurationFileName, and every file it extends, each named from
// the root or, outside it, by its whole path. The lint config and the rules are left out, since the compiler reads
// neither. facts are what else tells this program's section from another's, none for the project's own program, whose
// key is these alone, and a runtime's name and roots for a runtime's (runtimeTypesCacheKey).
//
// Where the project sits is not in it, so a copy of the project taken with its cache replays its type checks, as its
// findings do (#8c76y6j): each file's entry is keyed on its shape fingerprint, which names every file it reaches from
// the root, or by its whole path and bytes outside it, so a copy whose files outside the root differ, or that its
// tsconfig's paths or typeRoots reach somewhere else from, misses. A diagnostic whose words name the root is never
// recorded (program.TypeDiagnosticsReuse).
func typesCacheKey(
	invocation *cohereInvocation,
	graph *program.Graph,
	root string,
	configurationFileName string,
	facts ...string,
) ([sha256.Size]byte, error) {
	keyFacts, compilerOptionsFactsError := compilerOptionsFacts(graph, root, configurationFileName)
	if compilerOptionsFactsError != nil {
		return [sha256.Size]byte{}, compilerOptionsFactsError
	}
	parts, runCacheKeyError := program.RelocatableRunCacheKeyParts(
		invocation.executable,
		invocation.runningExecutable,
		program.NewPathAnchor(root),
		append(keyFacts, facts...)...,
	)
	if runCacheKeyError != nil {
		return [sha256.Size]byte{}, runCacheKeyError
	}
	return sha256.Sum256([]byte(parts.Key())), nil
}

// runtimeTypesCacheKey is typesCacheKey for runtime's program, graph: its own tsconfig chain, and the runtime's name,
// its roots as written and, for a nested repository's, that repository.
//
// In its own directory a slot is kept right by the tsconfig chain and by each file's fingerprint, whose edges and
// global component already follow what the roots bring into the program. The name, roots and repository are for a
// directory another program shares (cache_directory.Runtime): there a section written under the same tsconfig chain,
// as a discovered project's whose tsconfig is the runtime's, is still read as missing.
func runtimeTypesCacheKey(
	invocation *cohereInvocation,
	graph *program.Graph,
	location projectLocation,
	runtime projectRuntime,
) ([sha256.Size]byte, error) {
	return typesCacheKey(invocation, graph, location.Root, runtime.runtime.Configuration, runtimeKeyFacts(runtime)...)
}

// runtimeKeyFacts is what a runtime's types and findings keys hold beyond its own tsconfig chain: its name, its roots
// as written and, for a nested repository's, that repository.
func runtimeKeyFacts(runtime projectRuntime) []string {
	roots := make([]string, 0, len(runtime.runtime.Roots))
	for _, root := range runtime.runtime.Roots {
		if root.Glob != "" {
			roots = append(roots, "glob:"+root.Glob)
		} else {
			roots = append(roots, "directive:"+root.Directive)
		}
	}
	facts := []string{"runtime=" + runtime.runtime.Name, "roots=" + strings.Join(roots, "\x00")}
	if runtime.repository != "" {
		facts = append(facts, "repository="+runtime.repository)
	}
	return facts
}

// compilerOptionsFacts is graph's tsconfig, configurationFileName, every file in its extends chain, and the same of
// each project it references, at any depth, by path from root and bytes, with the files that project holds. The bytes
// are those the program read (program.Graph.ConfigurationDigest), never the disk's as they are by now, and a config
// whose bytes the program can't answer for gives no facts, so no key. Its own options are how the compiler reads those
// files (Program.GetRedirectForResolution). It decides how each file parses, which a cacheable rule walks, and how each
// checks, which the types section replays.
//
// The first fact is how many checkers the program asked for, since a few types read otherwise on another number of them
// (program.Graph.CheckersAsked): without it an ordinary run would replay what one under --single-threaded found clean.
func compilerOptionsFacts(graph *program.Graph, root string, configurationFileName string) ([]string, error) {
	facts := []string{fmt.Sprintf("checkers=%d", graph.CheckersAsked())}
	anchor := program.NewPathAnchor(root)
	fileFact := func(label string, path string) error {
		digest, digestError := graph.ConfigurationDigest(path)
		if digestError != nil {
			return digestError
		}
		facts = append(facts, fmt.Sprintf("%s %s=%x", label, anchor.Stable(path), digest))
		return nil
	}
	if fileFactError := fileFact("tsconfig", configurationFileName); fileFactError != nil {
		return nil, fileFactError
	}
	if graph.Configuration != nil {
		for _, extended := range graph.Configuration.ExtendedSourceFiles() {
			if fileFactError := fileFact("extends", extended.AsString()); fileFactError != nil {
				return nil, fileFactError
			}
		}
	}
	var referenceError error
	graph.Program.RangeResolvedProjectReference(func(
		path tspath.PathKey,
		referenced *tsoptions.ParsedCommandLine,
		_ *tsoptions.ParsedCommandLine,
		_ int,
	) bool {
		// One the compiler couldn't read has no bytes to hash. Its path marks it, so the key moves once it can.
		if referenced == nil {
			facts = append(facts, "unread reference "+anchor.Stable(string(path)))
			return true
		}
		referenceError = fileFact("references", referenced.ConfigName().AsString())
		for _, extended := range referenced.ExtendedSourceFiles() {
			if referenceError == nil {
				referenceError = fileFact("references extends", extended.AsString())
			}
		}
		// Which files it holds, since the compiler reads an output of the project by the source it came from, and
		// `include` can match a new file with the tsconfig's bytes unmoved.
		for _, fileName := range referenced.FileNames() {
			facts = append(facts, "references file "+anchor.Stable(fileName.AsString()))
		}
		return referenceError == nil
	})
	if referenceError != nil {
		return nil, referenceError
	}
	return facts, nil
}
