package adamic

import (
	"crypto/sha256"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

/*
 * # Where a held exact property can be reached unchecked (#3b0v08n, Adamic's ruling (c) with (b)'s top types)
 *
 * The contract trusts a property a holder's type declares exact: a readonly property marked `ExactType<Shape>` or
 * tagged `@exact` (#thx4gr8, exact_property.go), and a readonly property holding a marked record (2b,
 * exact_reading_marked_record_property.go). Every rule that guards one reads it through a type that names it. The road
 * around them runs through reflection, which reads and writes keys no type names and hands values out as `any`:
 *
 *     for (const value of Object.values(holder)) Object.assign(value, { x: carrier });
 *     strict(holder.byKey['x']);
 *
 * Reflection hands out `any`, so `Object.values(schema)` hands back a schema's facts untyped, and the next reflection
 * on that `any` is invisible: the first reflection is the last place the rule can see. So the rule reads a set of
 * types (exactHolders.holds), every type from which a holder is reachable, as the holder itself, a type a holder is
 * assignable to, or through properties and element types at any depth, and reports on a value of the set:
 *
 *  1. reflection (exactReflectionTarget, reflectedHolder): `Object.keys`, `values` and `entries`,
 *     `getOwnPropertyDescriptor` and `getOwnPropertyDescriptors`, `Object.assign` onto it, `defineProperty` and
 *     `defineProperties`, `Reflect.ownKeys`, `get`, `set` and `defineProperty`, and a `for...in`. `Object.values` and
 *     `Object.entries` read through an index signature hand each value out typed, as an element read would, so a call
 *     whose values come back typed is no reflection the rule needs to stop at;
 *  2. a widening into a type that names nothing (exactNamesNothing, holderSeenAsUnmarked): `any`, `unknown`, `{}`,
 *     `object`, an index signature, or a type parameter whose constraint is one of those, after which no type shows
 *     the value is in the set; and a widening into a type whose index signature a write could replace a property on a
 *     path to a marker through (indexReplaces), whatever the signature's values name;
 *  3. an `in` test for a key its type doesn't name (holderKeyTested), which narrows to `T & Record<K, unknown>` and
 *     hands the property out with no reflection and no cast.
 *
 * A widening into a named type that merely lacks the property stays quiet: reading through it needs one of the three.
 *
 * The set is program-wide. A holder's property names are read once per program (exactHolderNameSets) from every file
 * that may declare one, and a type is in the set when a holder's names cover every required property it names and
 * share one (a holder assignable to it, by names, which reads more than assignability does and so fails closed), or
 * when such a type is reachable from it within exactPropertyDepth. Each checker keeps every type's answer it was asked,
 * the same whichever it was asked first, so a verdict never turns on the order files are walked in.
 */

// The ways a holder's value is reached unchecked, beside the contract's others in `policy/messages/single-spread.json`.
var (
	holderSeenAsUnmarkedText = policy.MessageOf(singleSpreadName, "holderSeenAsUnmarked")
	reflectedHolderText      = policy.MessageOf(singleSpreadName, "reflectedHolder")
	holderKeyTestedText      = policy.MessageOf(singleSpreadName, "holderKeyTested")
)

// exactHolderScans holds, for one program, the property names of every holder of a property declared exact, each
// holder's sorted. Every file's walk asks, and the scan reads every file that may declare one, so it is made once per
// program.
var exactHolderScans struct {
	sync.Mutex
	program rule.ProgramIdentity
	sets    [][]string
	made    bool
}

// exactHolderFileMayHold is whether a file's text may declare a property exact: it names the marker, or may hold an
// `@exact` tag (textMayHoldExactTag). A marker reached only through a renamed re-export is no text this finds.
func exactHolderFileMayHold(text string) bool {
	return strings.Contains(text, exactMarkerName) || textMayHoldExactTag(text)
}

// exactHolderNameSets are the property names of every holder in the program, read once per program: each interface or
// type literal, outside declaration files, holding a readonly property signature declared exact
// (exactPropertyDeclared) or declaring a marked record (exactMarkedRecordPropertyDeclared), with an interface's
// inherited properties among its names.
func exactHolderNameSets(program rule.Program, typeChecker *checker.Checker) [][]string {
	cache := &exactHolderScans
	cache.Lock()
	defer cache.Unlock()
	if cache.made && cache.program == program.Identity() {
		return cache.sets
	}
	var sets [][]string
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindPropertySignature && (exactPropertyDeclared(typeChecker, node) ||
			exactMarkedRecordPropertyDeclared(typeChecker, node)) {
			if names := exactHolderNames(typeChecker, node.Parent); len(names) > 0 &&
				!slices.ContainsFunc(sets, func(set []string) bool { return slices.Equal(set, names) }) {
				sets = append(sets, names)
			}
		}
		node.ForEachChild(visit)
		return false
	}
	for _, sourceFile := range program.SourceFiles() {
		if sourceFile.IsDeclarationFile || !exactHolderFileMayHold(sourceFile.Text()) {
			continue
		}
		for _, statement := range sourceFile.Statements.Nodes {
			visit(statement)
		}
	}
	cache.program, cache.sets, cache.made = program.Identity(), sets, true
	return sets
}

// exactHolderNames are the sorted property names of a holder declaration: an interface's declared type's, inherited
// ones among them, or a type literal's. nil for any other node.
func exactHolderNames(typeChecker *checker.Checker, holder *ast.Node) []string {
	var holderType *checker.Type
	switch holder.Kind {
	case ast.KindInterfaceDeclaration:
		holderType = checker.CheckerGetDeclaredTypeOfSymbol(typeChecker, holder.Symbol())
	case ast.KindTypeLiteral:
		holderType = typeChecker.GetTypeAtLocation(holder)
	}
	if holderType == nil {
		return nil
	}
	var names []string
	for _, property := range checker.CheckerGetPropertiesOfType(typeChecker, holderType) {
		names = append(names, property.Name())
	}
	slices.Sort(names)
	return names
}

/*
 * exactHolderFingerprint is the part of adamic/single-spread's ProgramFingerprint the holder set reads beyond a file's
 * import closure: in every file that may declare a property exact (exactHolderFileMayHold), whose holders
 * exactHolderNameSets reads, in the program's order, the text of each declaration a holder can be or depend on, its
 * imports and exports, interfaces, type aliases and type literals, docs among them. A body's edit names no holder, so
 * it leaves the key, and with it every file's replay, where it was. A path names no holder either, so the key holds on
 * another machine and in another checkout. A supertype a holder extends from another file is read through the holder,
 * and an edit to it alone is no part of this key.
 */
func exactHolderFingerprint(program rule.Program) [sha256.Size]byte {
	hash := sha256.New()
	for _, sourceFile := range program.SourceFiles() {
		text := sourceFile.Text()
		if sourceFile.IsDeclarationFile || !exactHolderFileMayHold(text) {
			continue
		}
		var visit ast.Visitor
		visit = func(node *ast.Node) bool {
			switch node.Kind {
			case ast.KindImportDeclaration, ast.KindExportDeclaration, ast.KindInterfaceDeclaration,
				ast.KindTypeAliasDeclaration, ast.KindTypeLiteral:
				hash.Write([]byte(text[node.Pos():node.End()]))
				hash.Write([]byte{0})
				return false
			}
			node.ForEachChild(visit)
			return false
		}
		for _, statement := range sourceFile.Statements.Nodes {
			visit(statement)
		}
		hash.Write([]byte{1})
	}
	var sum [sha256.Size]byte
	copy(sum[:], hash.Sum(nil))
	return sum
}

// exactHolderAnswers keeps each checker's answers to holds for one program, so every file a checker walks reads a type
// once: a type is one checker's, and the answers are cleared when the program changes. A checker's answers are read
// and written under its own lock, held across a whole answer.
var exactHolderAnswers struct {
	sync.Mutex
	program   rule.ProgramIdentity
	byChecker map[*checker.Checker]*exactHolderAnswer
}

// exactHolderAnswer is one checker's answers under its lock: each type's distance (exactHolders.distance).
type exactHolderAnswer struct {
	sync.Mutex
	byType map[*checker.Type]int
}

// exactHolderAnswerFor is typeChecker's answers for program, made when first asked.
func exactHolderAnswerFor(program rule.Program, typeChecker *checker.Checker) *exactHolderAnswer {
	cache := &exactHolderAnswers
	cache.Lock()
	defer cache.Unlock()
	if cache.byChecker == nil || cache.program != program.Identity() {
		cache.program, cache.byChecker = program.Identity(), map[*checker.Checker]*exactHolderAnswer{}
	}
	answer := cache.byChecker[typeChecker]
	if answer == nil {
		answer = &exactHolderAnswer{byType: map[*checker.Type]int{}}
		cache.byChecker[typeChecker] = answer
	}
	return answer
}

// exactHolders reads, for one file's walk, whether a type is in the set (holds): the checker, the program whose
// holders it reads, their name sets and the checker's answers, read when first asked.
type exactHolders struct {
	typeChecker *checker.Checker
	program     rule.Program
	sets        [][]string
	read        bool
	answer      *exactHolderAnswer
}

// newExactHolders is a reading with nothing read yet.
func newExactHolders(typeChecker *checker.Checker, program rule.Program) *exactHolders {
	return &exactHolders{typeChecker: typeChecker, program: program}
}

// any is whether the program holds a holder at all, its names read when first asked: in one that doesn't, no type is
// in the set, and a walk asks no type of any expression.
func (holders *exactHolders) any() bool {
	if !holders.read {
		holders.read = true
		if holders.program != nil {
			holders.sets = exactHolderNameSets(holders.program, holders.typeChecker)
			holders.answer = exactHolderAnswerFor(holders.program, holders.typeChecker)
		}
	}
	return len(holders.sets) > 0
}

// holds is whether subjectType is in the set: a holder is reachable from a value of it within exactPropertyDepth
// (distance), read from the checker's answers under their lock.
func (holders *exactHolders) holds(subjectType *checker.Type) bool {
	if subjectType == nil || !holders.any() {
		return false
	}
	holders.answer.Lock()
	defer holders.answer.Unlock()
	return holders.distance(subjectType) <= exactPropertyDepth
}

// exactHolderUnreached is the distance of a type no holder is reachable from within exactPropertyDepth.
const exactHolderUnreached = exactPropertyDepth + 1

/*
 * distance is the fewest steps from subjectType to a holder (step), found breadth first, or
 * exactHolderUnreached when there is none within exactPropertyDepth. It is subjectType's own answer, whatever the
 * checker was asked first: a type the walk meets whose distance is already known is not walked again but counts as the
 * steps to it and its distance, and that sum is its fewest through it, since a breadth-first walk meets every type
 * first at its fewest steps. Only the asked type's distance is kept: a type met on the way was walked within what
 * depth was left, so its own fewest steps are unknown.
 */
func (holders *exactHolders) distance(subjectType *checker.Type) int {
	known := holders.answer.byType
	if answer, read := known[subjectType]; read {
		return answer
	}
	fewest := exactHolderUnreached
	met := map[*checker.Type]bool{subjectType: true}
	level := []*checker.Type{subjectType}
	for steps := 0; steps < fewest && len(level) > 0; steps++ {
		var next []*checker.Type
		for _, reached := range level {
			if answer, read := known[reached]; read && reached != subjectType {
				fewest = min(fewest, steps+answer)
				continue
			}
			held, parts := holders.step(reached)
			if held {
				fewest = steps
				break
			}
			for _, part := range parts {
				if part != nil && !met[part] {
					met[part] = true
					next = append(next, part)
				}
			}
		}
		level = next
	}
	known[subjectType] = fewest
	return fewest
}

// step reads one type of a walk to a holder: whether it is a holder's, an object type a holder is assignable to by
// names (namesFit), and the parts a holder may be reached through from it: a union's or an intersection's members, a
// type parameter's constraint, and an object type's property types and index signatures' value types. `any`, `unknown`
// and a primitive are none: a value widened into a top type is reported where it is widened.
func (holders *exactHolders) step(subjectType *checker.Type) (bool, []*checker.Type) {
	typeChecker := holders.typeChecker
	flags := subjectType.Flags()
	switch {
	case flags&checker.TypeFlagsUnionOrIntersection != 0:
		return false, subjectType.Types()
	case flags&checker.TypeFlagsTypeParameter != 0:
		if constraint := checker.CheckerGetBaseConstraintOfType(typeChecker, subjectType); constraint != nil &&
			constraint != subjectType {
			return false, []*checker.Type{constraint}
		}
	case flags&checker.TypeFlagsObject != 0:
		properties := checker.CheckerGetPropertiesOfType(typeChecker, subjectType)
		if holders.namesFit(properties) {
			return true, nil
		}
		var parts []*checker.Type
		for _, property := range properties {
			if property.Flags()&ast.SymbolFlagsProperty != 0 {
				parts = append(parts, checker.CheckerGetTypeOfSymbol(typeChecker, property))
			}
		}
		for _, index := range typeChecker.GetIndexInfosOfType(subjectType) {
			parts = append(parts, index.ValueType())
		}
		return false, parts
	}
	return false, nil
}

// namesFit is whether some holder's names cover every required property of properties and share one with them: a
// holder is assignable to their type by names.
func (holders *exactHolders) namesFit(properties []*ast.Symbol) bool {
	if len(properties) == 0 {
		return false
	}
	return slices.ContainsFunc(holders.sets, func(names []string) bool {
		shared := false
		for _, property := range properties {
			_, named := slices.BinarySearch(names, property.Name())
			if named {
				shared = true
				continue
			}
			if property.Flags()&ast.SymbolFlagsOptional == 0 {
				return false
			}
		}
		return shared
	})
}

// exactNamesNothing is whether a type names none of a value's properties, so a value widened into it shows no type at
// all: `any`, `unknown`, `object`, `{}`, a type of index signatures alone, a type parameter with no constraint or one
// that names nothing, or a union with such a member past `null` and `undefined`. A function type names its call.
func exactNamesNothing(typeChecker *checker.Checker, subjectType *checker.Type) bool {
	return exactNamesNothingAt(typeChecker, subjectType, 0)
}

// exactNamesNothingAt is exactNamesNothing within depth, so a type whose index signature holds itself ends, read as
// naming something past exactPropertyDepth.
func exactNamesNothingAt(typeChecker *checker.Checker, subjectType *checker.Type, depth int) bool {
	if subjectType == nil || depth > exactPropertyDepth {
		return false
	}
	flags := subjectType.Flags()
	switch {
	case flags&(checker.TypeFlagsAnyOrUnknown|checker.TypeFlagsNonPrimitive) != 0:
		return true
	case flags&checker.TypeFlagsUnion != 0:
		return slices.ContainsFunc(subjectType.Types(), func(member *checker.Type) bool {
			return member.Flags()&checker.TypeFlagsNullable == 0 && exactNamesNothingAt(typeChecker, member, depth+1)
		})
	case flags&checker.TypeFlagsTypeParameter != 0:
		constraint := checker.CheckerGetBaseConstraintOfType(typeChecker, subjectType)
		return constraint == nil || constraint == subjectType || exactNamesNothingAt(typeChecker, constraint, depth+1)
	case flags&checker.TypeFlagsObject != 0:
		if len(checker.CheckerGetPropertiesOfType(typeChecker, subjectType)) != 0 ||
			len(checker.CheckerGetSignaturesOfType(typeChecker, subjectType, checker.SignatureKindCall)) != 0 ||
			len(checker.CheckerGetSignaturesOfType(typeChecker, subjectType, checker.SignatureKindConstruct)) != 0 {
			return false
		}
		// An index signature whose values are typed, `Record<string, SchemaInterface>`, keeps each value it holds in
		// a type an element read hands back; only one whose values name nothing, `Record<string, unknown>`, is a top.
		// A write through one is indexReplaces's.
		return !slices.ContainsFunc(typeChecker.GetIndexInfosOfType(subjectType), func(index *checker.IndexInfo) bool {
			return !exactNamesNothingAt(typeChecker, index.ValueType(), depth+1)
		})
	}
	return false
}

// exactReflectors are lib's reflection a holder's value must not reach (Adamic's list), by the global they hang off.
var exactReflectors = map[string][]string{
	"Object": {"keys", "values", "entries", "getOwnPropertyDescriptor", "getOwnPropertyDescriptors", "assign",
		"defineProperty", "defineProperties"},
	"Reflect": {"ownKeys", "get", "set", "defineProperty"},
}

// exactReflectionTarget is the argument a call reflects on, its first, not spread, when the callee is one of lib's
// reflectors (exactReflectors) off the global `Object` or `Reflect`, never a module's binding of that name; nil for any
// other call. `Object.values` and `Object.entries` whose values come back typed, read through an index signature as an
// element read would be, reflect on nothing the rule stops at.
func exactReflectionTarget(typeChecker *checker.Checker, call *ast.Node) *ast.Node {
	argument := exactReflectorArgument(typeChecker, call)
	if argument == nil {
		return nil
	}
	if name := ast.SkipParentheses(
		call.Expression(),
	).AsPropertyAccessExpression().Name().Text(); (name == yieldValues ||
		name == yieldEntries) && exactYieldsTyped(typeChecker, call) {
		return nil
	}
	return argument
}

// exactReflectorArgument is the argument a call of one of lib's reflectors (exactReflectors) off the global `Object`
// or `Reflect`, never a module's binding of that name, reflects on, its first, not spread; nil for any other call.
func exactReflectorArgument(typeChecker *checker.Checker, call *ast.Node) *ast.Node {
	if call == nil || call.Kind != ast.KindCallExpression || len(call.Arguments()) == 0 ||
		call.Arguments()[0].Kind == ast.KindSpreadElement {
		return nil
	}
	callee := ast.SkipParentheses(call.Expression())
	if callee.Kind != ast.KindPropertyAccessExpression {
		return nil
	}
	access := callee.AsPropertyAccessExpression()
	owner := ast.SkipParentheses(access.Expression)
	if owner.Kind != ast.KindIdentifier || !slices.Contains(exactReflectors[owner.Text()], access.Name().Text()) {
		return nil
	}
	global := checker.GlobalsOfChecker(typeChecker).Get(owner.Text())
	symbol := typeChecker.GetSymbolAtLocation(owner)
	if global == nil || symbol == nil || checker.SkipAlias(symbol, typeChecker) != global {
		return nil
	}
	return call.Arguments()[0]
}

// exactYieldsTyped is whether `Object.values` or `Object.entries` hands its values out typed: the element of its
// result, or an entry's second, is no `any`.
func exactYieldsTyped(typeChecker *checker.Checker, call *ast.Node) bool {
	// An array's one index signature, its number index, holds its element.
	indexes := typeChecker.GetIndexInfosOfType(typeChecker.GetTypeAtLocation(call))
	if len(indexes) == 0 || indexes[0].ValueType() == nil {
		return false
	}
	element := indexes[0].ValueType()
	if element.Flags()&checker.TypeFlagsObject != 0 {
		// An entry, `[string, T]`: its second.
		if second := checker.CheckerGetPropertyOfType(typeChecker, element, "1"); second != nil {
			element = checker.CheckerGetTypeOfSymbol(typeChecker, second)
		}
	}
	return element.Flags()&checker.TypeFlagsAny == 0
}

// exactKeyNamed is whether every key a key expression can be is a property subjectType names, read through its
// apparent type: each of its string or number literal types. A key of a wider type can be any.
func exactKeyNamed(typeChecker *checker.Checker, key *ast.Node, subjectType *checker.Type) bool {
	keyType := typeChecker.GetTypeAtLocation(key)
	if keyType == nil {
		return false
	}
	apparent := checker.CheckerGetApparentType(typeChecker, subjectType)
	parts := []*checker.Type{keyType}
	if keyType.Flags()&checker.TypeFlagsUnion != 0 {
		parts = keyType.Types()
	}
	for _, part := range parts {
		name, named := singleKeyName(part)
		if !named || checker.CheckerGetPropertyOfType(typeChecker, apparent, name) == nil {
			return false
		}
	}
	return true
}

// widened is where a value of the set at node, of valueType, goes when its contextual type names nothing
// (exactNamesNothing), names a marked record valueType holds without carrying it marked (exactRecordUnmarked), or has
// an index signature a write could replace one of valueType's properties on a path to a marker through
// (indexReplaces), as the report says it, or "" when it goes nowhere such: a comparison or a test (exactInspectedOnly),
// an assignment's target, a reflector's argument and a `for...in`'s object, which judgeReflection reads.
func (holders *exactHolders) widened(node *ast.Node, valueType *checker.Type) string {
	typeChecker := holders.typeChecker
	outer := node
	for outer.Parent != nil && (outer.Parent.Kind == ast.KindParenthesizedExpression ||
		outer.Parent.Kind == ast.KindNonNullExpression) {
		outer = outer.Parent
	}
	parent := outer.Parent
	if parent == nil || exactInspectedOnly(outer) || exactReflectorArgument(typeChecker, parent) == outer {
		return ""
	}
	// A pattern taking it apart reads its members by name, each judged where it lands, a rest's in a type that still
	// names what it holds.
	switch parent.Kind {
	case ast.KindBinaryExpression:
		if binary := parent.AsBinaryExpression(); binary.OperatorToken.Kind == ast.KindEqualsToken &&
			(binary.Left == outer || ast.SkipParentheses(binary.Left).Kind == ast.KindObjectLiteralExpression) {
			return ""
		}
	case ast.KindVariableDeclaration:
		if parent.Initializer() == outer && parent.Name().Kind == ast.KindObjectBindingPattern {
			return ""
		}
	case ast.KindForInStatement:
		if parent.Expression() == outer {
			return ""
		}
	}
	// A shorthand's name is its value, and the checker gives it the type its literal's property wants.
	contextual := checker.CheckerGetContextualType(typeChecker, outer, checker.ContextFlagsNone)
	if exactNamesNothing(typeChecker, contextual) || exactRecordUnmarked(typeChecker, valueType, contextual) ||
		holders.indexReplaces(valueType, contextual) {
		return "where `" + typeChecker.TypeToString(contextual) + "` is wanted"
	}
	if declared := exactDeclaredParameterType(typeChecker, outer); exactNamesNothing(typeChecker, declared) ||
		holders.indexReplaces(valueType, declared) {
		return "where `" + typeChecker.TypeToString(declared) + "` is wanted"
	}
	return ""
}

// exactRecordUnmarked is whether target names a marked record source holds (exactMarkedRecordNames) without carrying
// it marked: a write into the record through target, `Object.assign(view.byKey, ...)`, meets no rule, since the
// record's index signature declares any key. An `@exact` property seen so is no such road: a key its type hides is
// adamic/no-hidden-key-write's wherever it is written.
func exactRecordUnmarked(typeChecker *checker.Checker, source *checker.Type, target *checker.Type) bool {
	if target == nil {
		return false
	}
	for _, name := range exactMarkedRecordNames(typeChecker, source) {
		if exactPropertySupplied(typeChecker, target, name) && !exactMarkedRecordCarried(typeChecker, target, name) {
			return true
		}
	}
	return false
}

/*
 * indexReplaces is whether target has an index signature through which a write could replace a property on a path to
 * a marker in a value of source, as Adamic ruled on #3b0v08n. Such a property is one source holds exact or holds a
 * marked record under (exactPropertyNames, exactMarkedRecordNames), or one whose type a holder is reachable from
 * (holds): after `seen.inner = v`, a read through the value meets a record nobody checked. The signature applies to the
 * property's name, as the checker decides it (getApplicableIndexInfo), is writable, and takes the property's own type
 * as its values. `seen[key] = v` then replaces the property with no reflection, whatever the signature's values name,
 * and a marker on a writable index's values is misplaced, so `Record<string, ExactType<Shape>>` is reported too.
 * `Record<string, SchemaInterface>` takes no write of a property that is no SchemaInterface. A readonly signature
 * writes nothing: seen through a writable one, it is the readonly-to-writable widening it always was. A union's
 * members and a type parameter's constraint are each a place the value can be seen.
 */
func (holders *exactHolders) indexReplaces(source *checker.Type, target *checker.Type) bool {
	if source == nil || target == nil {
		return false
	}
	typeChecker := holders.typeChecker
	marked := slices.Concat(exactPropertyNames(typeChecker, source), exactMarkedRecordNames(typeChecker, source))
	names := slices.Clone(marked)
	for _, property := range checker.CheckerGetPropertiesOfType(typeChecker,
		checker.CheckerGetApparentType(typeChecker, source)) {
		if property.Flags()&ast.SymbolFlagsProperty != 0 && !slices.Contains(names, property.Name()) {
			names = append(names, property.Name())
		}
	}
	if len(names) == 0 {
		return false
	}
	return holders.indexReplacesAt(source, target, marked, names, 0)
}

// indexReplacesAt is indexReplaces for source's property names, its marked ones among them, within depth, so a type
// parameter constrained to itself through a union ends. A name is read in the order its index, its type's fit and its
// path to a marker cost, cheapest first.
func (holders *exactHolders) indexReplacesAt(source *checker.Type, target *checker.Type, marked []string,
	names []string, depth int) bool {
	if target == nil || depth > exactPropertyDepth {
		return false
	}
	typeChecker := holders.typeChecker
	flags := target.Flags()
	switch {
	case flags&checker.TypeFlagsUnion != 0:
		return slices.ContainsFunc(target.Types(), func(member *checker.Type) bool {
			return holders.indexReplacesAt(source, member, marked, names, depth+1)
		})
	case flags&checker.TypeFlagsTypeParameter != 0:
		constraint := checker.CheckerGetBaseConstraintOfType(typeChecker, target)
		return constraint != nil && constraint != target &&
			holders.indexReplacesAt(source, constraint, marked, names, depth+1)
	}
	apparent := checker.CheckerGetApparentType(typeChecker, target)
	if len(typeChecker.GetIndexInfosOfType(apparent)) == 0 {
		return false
	}
	return slices.ContainsFunc(names, func(name string) bool {
		index := checker.CheckerGetApplicableIndexInfo(typeChecker, apparent, typeChecker.GetStringLiteralType(name))
		if index == nil || index.IsReadonly() {
			return false
		}
		propertyType := exactPropertyType(typeChecker, source, name)
		return propertyType != nil && typeChecker.IsTypeAssignableTo(propertyType, index.ValueType()) &&
			(slices.Contains(marked, name) || holders.holds(propertyType))
	})
}

// exactDeclaredParameterType is the type a call's declaration gives the parameter an argument is passed as, before the
// call binds its type parameters: a call instantiates `value: T` with the argument's own type, while the body reads
// `value` as a T no constraint names anything of. nil for an argument a rest parameter takes, a spread and anything
// that is no argument.
func exactDeclaredParameterType(typeChecker *checker.Checker, argument *ast.Node) *checker.Type {
	call := argument.Parent
	if call == nil || call.Kind != ast.KindCallExpression && call.Kind != ast.KindNewExpression {
		return nil
	}
	position := slices.Index(call.Arguments(), argument)
	signature := typeChecker.GetResolvedSignature(call)
	if position < 0 || signature == nil {
		return nil
	}
	if target := signature.Target(); target != nil {
		signature = target
	}
	parameters := signature.Parameters()
	if position >= len(parameters) || isRestParameterSymbol(parameters[position]) {
		return nil
	}
	return checker.CheckerGetTypeOfSymbol(typeChecker, parameters[position])
}
