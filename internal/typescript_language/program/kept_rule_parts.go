package program

import (
	"crypto/sha256"
	"maps"
	"slices"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// LintCacheAnswer is the digest of what one rule that keeps parts was answered as it judged a file.
type LintCacheAnswer struct {
	Rule   string
	Digest [sha256.Size]byte
}

// askedNothing is the digest of a file that asked nothing. An entry with no digest at all is another thing, a file
// whose questions nobody knows, which is judged again.
var askedNothing = sha256.Sum256([]byte("asked nothing"))

// keptRuleParts is one rule's kept parts in one walk (rule.KeptParts).
type keptRuleParts struct {
	walk  *walkKeptParts
	bound rule.Bound
	key   [sha256.Size]byte

	// every is key with every project file's, and isEveryKeyHeld whether the findings on record were all decided under
	// it, so every answer they hold is today's.
	every          [sha256.Size]byte
	isEveryKeyHeld bool

	// previous is what the last run kept under key, read when first needed.
	previous func() KeptRuleParts

	mutex sync.Mutex

	// read is each part this run kept, unkeepable those of them the next may not have, since they name the root, and
	// isRefused whether it read one it couldn't keep.
	read                map[string][]byte
	unkeepable          map[string]bool
	isRefused           bool
	outside             []byte
	hasOutside          bool
	isOutsideUnkeepable bool

	// asked is each judged file's questions, and those of a file AnswerKept answered for. answered is the digest of
	// each file's answers, whether it was judged or replayed.
	asked    map[string][]byte
	answered map[string][sha256.Size]byte

	// questions is what each file being judged will say it asked (rule.KeptParts.WhenJudged).
	questions map[string]func() ([]byte, [sha256.Size]byte)

	// index is what the rule joined, and joinPanic what join panicked with, raised again for every file that asks, so
	// each is named beside the crash rather than judged by an index that isn't there.
	joinOnce  sync.Once
	index     rule.KeptIndex
	joinPanic any

	// recorded is record's answer, made once the walks are done, for the findings and the parts alike.
	recorded func() keptRecord
}

func (parts *keptRuleParts) Moved() []*ast.SourceFile {
	var moved []*ast.SourceFile
	for _, sourceFile := range parts.walk.files {
		if _, isKept := parts.Part(sourceFile); !isKept {
			moved = append(moved, sourceFile)
		}
	}
	return moved
}

func (parts *keptRuleParts) Part(file *ast.SourceFile) ([]byte, bool) {
	return parts.partOf(file.FileName().AsString())
}

// partOf is the part of the file called name, this run's or one kept under the key the file has now.
func (parts *keptRuleParts) partOf(name string) ([]byte, bool) {
	parts.mutex.Lock()
	part, isRead := parts.read[name]
	parts.mutex.Unlock()
	if isRead {
		return part, true
	}
	key, hasKey := parts.walk.keys[name]
	if kept, isKept := parts.previous().Files[name]; hasKey && isKept && kept.Key == key {
		return kept.bytes, true
	}
	return nil, false
}

func (parts *keptRuleParts) Keep(file *ast.SourceFile, part []byte) {
	name := file.FileName().AsString()
	_, hasKey := parts.walk.keys[name]
	// Asked once, here: a part read back was asked by the run that kept it.
	isUnkeepable := !hasKey || namesRoot(string(part), parts.walk.reuse.anchor)
	parts.mutex.Lock()
	defer parts.mutex.Unlock()
	// Kept for this run's index whatever it holds, and for the next only where nothing says it can't be.
	parts.read[name] = part
	if isUnkeepable {
		parts.unkeepable[name], parts.isRefused = true, true
	}
}

func (parts *keptRuleParts) Refuse(_ *ast.SourceFile) {
	parts.mutex.Lock()
	defer parts.mutex.Unlock()
	parts.isRefused = true
}

func (parts *keptRuleParts) Outside() ([]byte, bool) {
	parts.mutex.Lock()
	part, isRead := parts.outside, parts.hasOutside
	parts.mutex.Unlock()
	if isRead {
		return part, true
	}
	if kept := parts.previous().Outside; kept.Key == parts.walk.outside {
		return kept.bytes, true
	}
	return nil, false
}

func (parts *keptRuleParts) KeepOutside(part []byte) {
	parts.mutex.Lock()
	defer parts.mutex.Unlock()
	parts.outside, parts.hasOutside = part, true
	if namesRoot(string(part), parts.walk.reuse.anchor) {
		parts.isOutsideUnkeepable, parts.isRefused = true, true
	}
}

func (parts *keptRuleParts) WhenJudged(file *ast.SourceFile, questions func() ([]byte, [sha256.Size]byte)) {
	parts.mutex.Lock()
	defer parts.mutex.Unlock()
	parts.questions[file.FileName().AsString()] = questions
}

func (parts *keptRuleParts) Index(join func() rule.KeptIndex) rule.KeptIndex {
	parts.joinOnce.Do(func() {
		defer func() { parts.joinPanic = recover() }()
		parts.index = join()
	})
	if parts.joinPanic != nil {
		// Invariant: this is the rule's own panic, and every caller is a rule the walk contains (ruleContainment).
		panic(parts.joinPanic)
	}
	return parts.index
}

// judged takes the questions of the file called name, whose judging ended with nothing crashed. A rule that never said
// what it asked leaves the file with no answers, and it is judged again. So does a question that names the root, which
// would be answered no under another spelling of it, whatever the program does (namesRoot).
func (parts *keptRuleParts) judged(name string) {
	parts.mutex.Lock()
	questions, isGiven := parts.questions[name]
	delete(parts.questions, name)
	parts.mutex.Unlock()
	if !isGiven {
		return
	}
	asked, digest := questions()
	if namesRoot(string(asked), parts.walk.reuse.anchor) {
		return
	}
	parts.mutex.Lock()
	defer parts.mutex.Unlock()
	if len(asked) == 0 {
		parts.answered[name] = askedNothing
		return
	}
	parts.answered[name], parts.asked[name] = digest, asked
}

// holds is whether every answer the file called name was given when its findings were recorded, whose digest is
// recorded, is what it would be given now. ask hands the rule a context on the file and reports whether it panicked.
//
// A file whose answers hold keeps its questions for the next run, as one that is judged does.
func (parts *keptRuleParts) holds(
	name string,
	recorded [sha256.Size]byte,
	ask func(answer func(ruleContext rule.Context)) (panicked bool),
) bool {
	switch {
	case recorded == [sha256.Size]byte{}:
		return false
	case recorded == askedNothing, parts.isEveryKeyHeld:
		parts.mutex.Lock()
		defer parts.mutex.Unlock()
		parts.answered[name] = recorded
		return true
	}
	asked, isFound := parts.previous().Asked[name]
	if !isFound {
		return false
	}
	var digest [sha256.Size]byte
	isAnswered := false
	// A panic answers nothing: the file is judged then, and a rule that panics there is named with its file.
	if panicked := ask(func(ruleContext rule.Context) {
		ruleContext.KeptParts = parts
		digest, isAnswered = parts.bound.AnswerKept(ruleContext, asked)
	}); panicked || !isAnswered || digest != recorded {
		return false
	}
	parts.mutex.Lock()
	defer parts.mutex.Unlock()
	parts.answered[name], parts.asked[name] = recorded, asked
	return true
}

// takeQuestions has each rule of kept give the questions it asked of the file called name, which was judged just now,
// and is the crash of each that panicked there. Its verdict on the file is lost as if it had panicked judging it.
func takeQuestions(kept map[string]*keptRuleParts, name string) []RuleCrash {
	var crashes []RuleCrash
	for _, ruleName := range slices.Sorted(maps.Keys(kept)) {
		containment := ruleContainment{ruleName: ruleName, fileName: name}
		func() {
			defer containment.recoverPanic()
			kept[ruleName].judged(name)
		}()
		if containment.crash != nil {
			crashes = append(crashes, *containment.crash)
		}
	}
	return crashes
}

// answersOf is what the file called name was answered this walk by each rule of kept, for its findings entry.
func answersOf(kept map[string]*keptRuleParts, name string) []LintCacheAnswer {
	var answers []LintCacheAnswer
	for _, ruleName := range slices.Sorted(maps.Keys(kept)) {
		if digest := kept[ruleName].digestOf(name); digest != [sha256.Size]byte{} {
			answers = append(answers, LintCacheAnswer{Rule: ruleName, Digest: digest})
		}
	}
	return answers
}

// digestOf is the digest of what the file called name was answered this walk, zero when the rule never said.
func (parts *keptRuleParts) digestOf(name string) [sha256.Size]byte {
	parts.mutex.Lock()
	defer parts.mutex.Unlock()
	return parts.answered[name]
}

// isChanged is whether this walk has a part or questions to add to what is on disk.
func (parts *keptRuleParts) isChanged() bool {
	parts.mutex.Lock()
	defer parts.mutex.Unlock()
	return len(parts.read) != 0 || parts.hasOutside || len(parts.asked) != 0
}

// keptRecord is what the next run may use of a rule's parts.
type keptRecord struct {
	// parts are the parts and questions, and isChanged whether they differ from what is on disk. Empty when they don't.
	parts     KeptRuleParts
	isChanged bool

	// isWhole is whether this walk had every part, so that its findings were all decided under keptRuleParts.every.
	// After a refusal, a panic or a reader that never ran, it didn't, and the next run asks each file's questions
	// again.
	isWhole bool
}

// record gathers what the next run may use.
func (parts *keptRuleParts) record() keptRecord {
	parts.mutex.Lock()
	isRefused := parts.isRefused
	parts.mutex.Unlock()
	if !parts.isChanged() {
		return keptRecord{isWhole: parts.isEveryKeyHeld && !isRefused}
	}
	previous := parts.previous()
	section := KeptRuleParts{
		Rule:  parts.bound.Name,
		Key:   parts.key,
		Files: make(map[string]KeptPart, len(parts.walk.files)),
		Asked: map[string][]byte{},
	}
	isWhole := !isRefused
	for _, sourceFile := range parts.walk.files {
		name := sourceFile.FileName().AsString()
		part, isKept := parts.partOf(name)
		if key, hasKey := parts.walk.keys[name]; isKept && hasKey && !parts.unkeepable[name] {
			section.Files[name] = previous.Files[name].under(key, part)
		} else {
			isWhole = false
		}
	}
	if part, isKept := parts.Outside(); isKept && !parts.isOutsideUnkeepable {
		section.Outside = previous.Outside.under(parts.walk.outside, part)
	} else {
		isWhole = false
	}
	parts.mutex.Lock()
	defer parts.mutex.Unlock()
	for name, digest := range parts.answered {
		if asked, isAsked := parts.asked[name]; isAsked {
			section.Asked[name] = asked
		} else if asked, isFound := previous.Asked[name]; isFound && digest != askedNothing {
			section.Asked[name] = asked
		}
	}
	return keptRecord{parts: section, isChanged: true, isWhole: isWhole || parts.isEveryKeyHeld && !isRefused}
}
