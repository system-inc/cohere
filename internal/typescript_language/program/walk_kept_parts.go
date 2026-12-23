package program

import (
	"crypto/sha256"
	"slices"
	"sort"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// walkKeptParts is one graph's kept parts, for every rule that keeps them, shared by a walk's workers.
type walkKeptParts struct {
	reuse *FindingsReuse
	graph *Graph

	// files are the project's, and keys each one's component fingerprint, by name (ComponentFingerprints).
	files []*ast.SourceFile
	keys  map[string][sha256.Size]byte

	// outside is the fingerprint of every file that isn't the project's (outsideKey), and every the hash of it with
	// each project file's path and key, so a file added, removed or moved moves it.
	outside [sha256.Size]byte
	every   [sha256.Size]byte

	// settings is the hash of every configuration's settings fingerprint, the run's and each nested repository's.
	settings [sha256.Size]byte

	mutex sync.Mutex
	// rules are each rule's parts by name, one for each value its options decoded to.
	rules map[string][]*keptRuleParts
}

// newWalkKeptParts is graph's kept parts with nothing asked of them.
func newWalkKeptParts(reuse *FindingsReuse, graph *Graph) *walkKeptParts {
	fingerprints := graph.ComponentFingerprints()
	parts := &walkKeptParts{
		reuse:    reuse,
		graph:    graph,
		files:    graph.ProjectFiles(),
		keys:     map[string][sha256.Size]byte{},
		settings: everySettings(graph),
		rules:    map[string][]*keptRuleParts{},
	}
	parts.outside = outsideKey(graph, fingerprints, parts.files, reuse.anchor)
	names := make([]string, 0, len(parts.files))
	for _, sourceFile := range parts.files {
		name := sourceFile.FileName().AsString()
		names = append(names, name)
		if fingerprint, isFound := fingerprints.ByFile[sourceFile.PathKey()]; isFound {
			parts.keys[name] = fingerprint
		}
	}
	sort.Strings(names)
	hash := sha256.New()
	hash.Write(parts.outside[:])
	for _, name := range names {
		key := parts.keys[name]
		hash.Write([]byte(reuse.anchor.Stable(name)))
		hash.Write([]byte{0})
		hash.Write(key[:])
	}
	copy(parts.every[:], hash.Sum(nil))
	return parts
}

// outsideKey is what the types of every file that isn't one of projectFiles can depend on. ComponentFingerprints'
// Outside leaves out a module whose types only its importers see, one installed as source say, which has a fingerprint
// of its own: such a module can import a project file, and then shows its types.
func outsideKey(
	graph *Graph,
	fingerprints ComponentFingerprints,
	projectFiles []*ast.SourceFile,
	anchor PathAnchor,
) [sha256.Size]byte {
	isProjects := make(map[tspath.PathKey]bool, len(projectFiles))
	for _, sourceFile := range projectFiles {
		isProjects[sourceFile.PathKey()] = true
	}
	var modules []string
	for _, sourceFile := range graph.SourceFiles() {
		fingerprint, isFound := fingerprints.ByFile[sourceFile.PathKey()]
		if isFound && !isProjects[sourceFile.PathKey()] {
			modules = append(modules, anchor.Stable(sourceFile.FileName().AsString())+"\x00"+string(fingerprint[:]))
		}
	}
	sort.Strings(modules)
	hash := sha256.New()
	hash.Write(fingerprints.Outside[:])
	for _, module := range modules {
		hash.Write([]byte(module))
	}
	return [sha256.Size]byte(hash.Sum(nil))
}

// everySettings is the hash of every settings fingerprint the run judges files by. A part rests on them as a file's
// findings do (cacheKeys.settings), and one part serves files under any of them.
func everySettings(graph *Graph) [sha256.Size]byte {
	hash := sha256.New()
	fingerprint := graph.LintConfiguration.SettingsFingerprint()
	hash.Write(fingerprint[:])
	for _, repository := range graph.LintConfiguration.Nested() {
		nested := repository.Configuration.SettingsFingerprint()
		hash.Write(nested[:])
	}
	return [sha256.Size]byte(hash.Sum(nil))
}

// of is bound's kept parts, made when it is first asked for, one for each value its options decode to, so no part read
// under one is handed to a file judged under another. programFingerprint is the rule's key for this run (derivedKeys).
//
// Nil for a rule that keeps none, for one with no fingerprint this run, whose findings never replay, and for options
// that can't be compared: those files read every file and keep nothing, which costs time and never an answer.
func (parts *walkKeptParts) of(bound rule.Bound, programFingerprint [sha256.Size]byte) *keptRuleParts {
	if parts == nil || !bound.KeepsParts || programFingerprint == [sha256.Size]byte{} || !bound.HasOptionsOf(bound) {
		return nil
	}
	parts.mutex.Lock()
	defer parts.mutex.Unlock()
	if kept := parts.under(bound); kept != nil {
		return kept
	}
	hash := sha256.New()
	hash.Write(parts.reuse.key[:])
	hash.Write(parts.settings[:])
	hash.Write(programFingerprint[:])
	hash.Write([]byte(bound.Name + "\x00" + parts.reuse.anchor.withoutRoot(bound.OptionsText())))
	kept := &keptRuleParts{
		walk:       parts,
		bound:      bound,
		read:       map[string][]byte{},
		unkeepable: map[string]bool{},
		asked:      map[string][]byte{},
		answered:   map[string][sha256.Size]byte{},
		questions:  map[string]func() ([]byte, [sha256.Size]byte){},
	}
	copy(kept.key[:], hash.Sum(nil))
	hash.Write(parts.every[:])
	copy(kept.every[:], hash.Sum(nil))
	kept.isEveryKeyHeld = parts.reuse.previous != nil &&
		slices.Contains(parts.reuse.previous.PartsKeys[bound.Name], kept.every)
	kept.previous = sync.OnceValue(func() KeptRuleParts { return parts.reuse.previousParts(bound.Name, kept.key) })
	kept.recorded = sync.OnceValue(kept.record)
	parts.rules[bound.Name] = append(parts.rules[bound.Name], kept)
	if !kept.isEveryKeyHeld {
		// Begun now, beside the walk's first files, since the files with questions go last (FindingsReuse.askedLast).
		go kept.previous()
	}
	return kept
}

// under is the parts of bound's rule under options equal to its own, nil when none were made. The caller holds the
// mutex.
func (parts *walkKeptParts) under(bound rule.Bound) *keptRuleParts {
	for _, kept := range parts.rules[bound.Name] {
		if kept.bound.HasOptionsOf(bound) {
			return kept
		}
	}
	return nil
}

// settle ends the walk's reading of what the last run kept: the read of was begun for a moved key, and one a changed
// rule will need as it is recorded. A run records holding the table's lock, where a first read would wait on itself.
func (parts *walkKeptParts) settle() {
	if parts == nil {
		return
	}
	for _, values := range parts.rules {
		for _, kept := range values {
			if !kept.isEveryKeyHeld || kept.isChanged() {
				kept.previous()
			}
		}
	}
}

// ofRules is the kept parts of each of subjects that keeps them, under the options selection bound it to, by name, and
// the name of each that does, whether or not it has any this walk. Both nil for subjects that keep none.
// programFingerprints are the subjects' keys, one for one.
func (parts *walkKeptParts) ofRules(
	selection *ruleSelection,
	subjects []rule.Entry,
	programFingerprints [][sha256.Size]byte,
) (kept map[string]*keptRuleParts, keeps map[string]bool) {
	for index, subject := range subjects {
		if !subject.KeepsParts {
			continue
		}
		if keeps == nil {
			kept, keeps = map[string]*keptRuleParts{}, map[string]bool{}
		}
		keeps[subject.Name] = true
		if parts == nil {
			continue
		}
		ruleParts := parts.of(boundIn(selection.options, subject), programFingerprints[index])
		if ruleParts != nil {
			kept[subject.Name] = ruleParts
		}
	}
	return kept, keeps
}

// handed is what bound's Context has of its kept parts, as an interface that is nil when it has none. The lookup made
// them, since a rule on a run that keeps parts is looked up before it is run.
func (parts *walkKeptParts) handed(bound rule.Bound) rule.KeptParts {
	if parts == nil || !bound.KeepsParts {
		return nil
	}
	parts.mutex.Lock()
	defer parts.mutex.Unlock()
	if kept := parts.under(bound); kept != nil {
		return kept
	}
	return nil
}
