package program

import (
	"crypto/sha256"
	"sort"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// walkKeptParts is one graph's kept parts, for every rule that keeps them, shared by a walk's workers.
type walkKeptParts struct {
	reuse *FindingsReuse
	graph *Graph

	// files are the project's, and keys each one's component fingerprint, by name (ComponentFingerprints).
	files []*ast.SourceFile
	keys  map[string][sha256.Size]byte

	// outside is the fingerprint of every file that isn't the project's, and every the hash of each project file's path
	// and key, so a file added, removed or moved moves it. Each key holds what outside does (ComponentFingerprints).
	outside [sha256.Size]byte
	every   [sha256.Size]byte

	mutex sync.Mutex
	rules map[string]*keptRuleParts
}

// newWalkKeptParts is graph's kept parts with nothing asked of them.
func newWalkKeptParts(reuse *FindingsReuse, graph *Graph) *walkKeptParts {
	fingerprints := graph.ComponentFingerprints()
	parts := &walkKeptParts{
		reuse:   reuse,
		graph:   graph,
		files:   graph.ProjectFiles(),
		keys:    map[string][sha256.Size]byte{},
		outside: fingerprints.Outside,
		rules:   map[string]*keptRuleParts{},
	}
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
	for _, name := range names {
		key := parts.keys[name]
		hash.Write([]byte(reuse.anchor.Stable(name)))
		hash.Write([]byte{0})
		hash.Write(key[:])
	}
	copy(parts.every[:], hash.Sum(nil))
	return parts
}

// of is bound's kept parts, made when it is first asked for. optionsKey names its options wherever the tree sits. Nil
// for a rule that keeps none, and for one that arrives under a second value of its options: a file's part is kept under
// one, so files under the other read every file and keep nothing, which costs time and never an answer.
func (parts *walkKeptParts) of(bound rule.Bound, optionsKey string) *keptRuleParts {
	if parts == nil || !bound.KeepsParts {
		return nil
	}
	parts.mutex.Lock()
	defer parts.mutex.Unlock()
	if kept, isFound := parts.rules[bound.Name]; isFound {
		if !kept.bound.HasOptionsOf(bound) {
			return nil
		}
		return kept
	}
	hash := sha256.New()
	hash.Write(parts.reuse.key[:])
	hash.Write([]byte(bound.Name + "\x00" + optionsKey))
	kept := &keptRuleParts{
		walk:      parts,
		bound:     bound,
		read:      map[string][]byte{},
		asked:     map[string][]byte{},
		answered:  map[string][sha256.Size]byte{},
		questions: map[string]func() ([]byte, [sha256.Size]byte){},
	}
	copy(kept.key[:], hash.Sum(nil))
	hash.Write(parts.every[:])
	copy(kept.every[:], hash.Sum(nil))
	kept.isEveryKeyHeld = parts.reuse.previous != nil && parts.reuse.previous.PartsKeys[bound.Name] == kept.every
	kept.previous = sync.OnceValue(func() KeptRuleParts { return parts.reuse.previousParts(bound.Name, kept.key) })
	kept.recorded = sync.OnceValue(kept.record)
	parts.rules[bound.Name] = kept
	if !kept.isEveryKeyHeld {
		// Begun now, beside the walk's first files, since the files with questions go last (FindingsReuse.askedLast).
		go kept.previous()
	}
	return kept
}

// settle ends the walk's reading of what the last run kept: the read of was begun for a moved key, and one a changed
// rule will need as it is recorded. A run records holding the table's lock, where a first read would wait on itself.
func (parts *walkKeptParts) settle() {
	if parts == nil {
		return
	}
	for _, kept := range parts.rules {
		if !kept.isEveryKeyHeld || kept.isChanged() {
			kept.previous()
		}
	}
}

// ofRules is the kept parts of each of subjects that keeps them, under the options selection bound it to, by name, and
// the name of each that does, whether or not it has any this walk. Both nil for subjects that keep none.
func (parts *walkKeptParts) ofRules(
	selection *ruleSelection,
	subjects []rule.Entry,
) (kept map[string]*keptRuleParts, keeps map[string]bool) {
	for _, subject := range subjects {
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
		optionsKey := optionsKeyOf(selection, subject.Name, parts.reuse.anchor)
		if ruleParts := parts.of(boundIn(selection.options, subject), optionsKey); ruleParts != nil {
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
	if kept, isFound := parts.rules[bound.Name]; isFound && kept.bound.HasOptionsOf(bound) {
		return kept
	}
	return nil
}

// optionsKeyOf names the options selection bound a rule to: its option elements as written, and the settings file whose
// registry decoded them, which a relative option is resolved against, spelled from the root.
func optionsKeyOf(selection *ruleSelection, name string, anchor PathAnchor) string {
	return strings.Join([]string{selection.optionsKeys[name], anchor.Stable(selection.optionsRegistry)}, "\x00")
}
