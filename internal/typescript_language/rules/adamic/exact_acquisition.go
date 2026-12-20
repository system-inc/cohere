package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
)

// exactPropertyFinding is one marked property a value acquires without showing it exact: the property's name, the
// finding's message id, the source and target types it names, and the type the target gives the property.
type exactPropertyFinding struct {
	name   string
	id     string
	source *checker.Type
	target *checker.Type
	slot   *checker.Type
}

// exactSlot is one marked property a type carries: its name and the type the carrying type gives it, which a value
// put there must fit, and whether it is a marked readonly record (record), whose every value is judged
// (exact_reading_marked_record_property.go) rather than the record as a whole.
type exactSlot struct {
	name   string
	slot   *checker.Type
	record bool
}

// exactAcquisition judges the values of one file that acquire a type carrying an ExactType property, reading each
// type's marked properties once (exactPropertyNames), with whether every class is nominal (exactNominalClasses).
type exactAcquisition struct {
	typeChecker    *checker.Checker
	walker         *flow.Walker
	nominalClasses func() bool
	slots          map[*checker.Type][]exactSlot
	holds          map[*checker.Type]bool
}

func newExactAcquisition(typeChecker *checker.Checker, walker *flow.Walker,
	nominalClasses func() bool) *exactAcquisition {
	return &exactAcquisition{
		typeChecker: typeChecker, walker: walker, nominalClasses: nominalClasses,
		slots: map[*checker.Type][]exactSlot{}, holds: map[*checker.Type]bool{},
	}
}

// carriedSlots are the marked properties a type that is no union carries (exactPropertyNames), and the marked readonly
// records it carries (exactMarkedRecordNames), read once per type.
func (acquisition *exactAcquisition) carriedSlots(subjectType *checker.Type) []exactSlot {
	if slots, read := acquisition.slots[subjectType]; read {
		return slots
	}
	var slots []exactSlot
	for _, name := range exactPropertyNames(acquisition.typeChecker, subjectType) {
		slots = append(slots, exactSlot{
			name: name, slot: exactPropertyType(acquisition.typeChecker, subjectType, name),
		})
	}
	for _, name := range exactMarkedRecordNames(acquisition.typeChecker, subjectType) {
		slots = append(slots, exactSlot{
			name: name, slot: exactPropertyType(acquisition.typeChecker, subjectType, name), record: true,
		})
	}
	acquisition.slots[subjectType] = slots
	return slots
}

// targetSlots are the marked properties a value of source acquires in target: for a union, those of each member source
// is assignable to, as Adamic rules a union's acquisition checks the member the value is, or of every member when
// source is nil. A name two members carry is two slots, and the value fits each.
func (acquisition *exactAcquisition) targetSlots(target *checker.Type, source *checker.Type) []exactSlot {
	if target.Flags()&checker.TypeFlagsUnion == 0 {
		return acquisition.carriedSlots(target)
	}
	var slots []exactSlot
	for _, member := range target.Types() {
		if member.Flags()&checker.TypeFlagsNullable != 0 ||
			source != nil && !acquisition.walker.IsAssignable(source, member) {
			continue
		}
		slots = append(slots, acquisition.carriedSlots(member)...)
	}
	return slots
}

// holdsMarked is whether a value of subjectType holds a marked property at any depth: its own, or one under a
// property, an element, or a union or intersection member, which an `any` put there can't show exact.
func (acquisition *exactAcquisition) holdsMarked(subjectType *checker.Type, depth int) bool {
	if subjectType == nil || depth > exactPropertyDepth {
		return false
	}
	if held, read := acquisition.holds[subjectType]; read {
		return held
	}
	// Marked before the walk, so a type that holds itself ends.
	acquisition.holds[subjectType] = false
	held := len(acquisition.carriedSlots(subjectType)) > 0
	typeChecker := acquisition.typeChecker
	switch {
	case held:
	case subjectType.Flags()&checker.TypeFlagsUnionOrIntersection != 0:
		held = slices.ContainsFunc(subjectType.Types(), func(member *checker.Type) bool {
			return acquisition.holdsMarked(member, depth+1)
		})
	case flow.IsArrayLike(typeChecker, subjectType):
		held = slices.ContainsFunc(checker.CheckerGetTypeArguments(typeChecker, subjectType),
			func(element *checker.Type) bool { return acquisition.holdsMarked(element, depth+1) })
	case subjectType.Flags()&checker.TypeFlagsObject != 0:
		for _, property := range checker.CheckerGetPropertiesOfType(typeChecker, subjectType) {
			if property.Flags()&ast.SymbolFlagsProperty != 0 &&
				acquisition.holdsMarked(checker.CheckerGetTypeOfSymbol(typeChecker, property), depth+1) {
				held = true
				break
			}
		}
	}
	acquisition.holds[subjectType] = held
	return held
}

// judge is the first marked property pair's source puts into pair's target without showing it exact. value is the
// expression the site's whole source is, which shows a property exact only at the site's top; nil where there is no
// such expression.
func (acquisition *exactAcquisition) judge(pair flow.Pair, value *ast.Node) (exactPropertyFinding, bool) {
	if pair.Target.Flags()&checker.TypeFlagsAnyOrUnknown != 0 || pair.Source.Flags()&checker.TypeFlagsNever != 0 {
		return exactPropertyFinding{}, false
	}
	if pair.Source.Flags()&checker.TypeFlagsAny != 0 {
		if acquisition.holdsMarked(pair.Target, 0) {
			return exactPropertyFinding{id: "anyIntoExactProperty", source: pair.Source, target: pair.Target}, true
		}
		return exactPropertyFinding{}, false
	}
	for _, carried := range acquisition.targetSlots(pair.Target, pair.Source) {
		found := exactPropertyFinding{name: carried.name, source: pair.Source, target: pair.Target, slot: carried.slot}
		if carried.record {
			// A marked record's value at the site's top is judged by its origin, and below it by its type alone.
			if len(pair.Path) == 0 && value != nil && acquisition.recordHeld(value, carried.name, carried.slot) ||
				acquisition.recordTypeHeld(pair.Source, carried.name, carried.slot) {
				continue
			}
			found.id = "inexactRecordProperty"
			return found, true
		}
		if len(pair.Path) == 0 && value != nil {
			held, hidden := acquisition.propertyHeld(value, carried.name, carried.slot, 0)
			if held {
				continue
			}
			if hidden != nil {
				found.id, found.source = "hiddenKeyProperty", hidden
				return found, true
			}
			found.id = "inexactProperty"
			return found, true
		}
		held, hidden := acquisition.typeHeld(pair.Source, carried.name, carried.slot)
		if held {
			continue
		}
		found.id = "inexactProperty"
		if hidden != nil {
			found.id, found.source = "hiddenKeyProperty", hidden
		}
		return found, true
	}
	return exactPropertyFinding{}, false
}

// typeHeld is whether a value of source holds an exact value under name that fits slot, by its type alone: a marked
// property it carries, or a field held exact. When it is exact and doesn't fit, hidden is the property's type.
func (acquisition *exactAcquisition) typeHeld(source *checker.Type, name string, slot *checker.Type) (
	bool,
	*checker.Type,
) {
	typeChecker := acquisition.typeChecker
	// A union's value is one member's, so each but `null` and `undefined` holds it.
	if source.Flags()&checker.TypeFlagsUnion != 0 {
		held := false
		for _, member := range source.Types() {
			if member.Flags()&checker.TypeFlagsNullable != 0 {
				continue
			}
			if memberHeld, hidden := acquisition.typeHeld(member, name, slot); !memberHeld {
				return false, hidden
			}
			held = true
		}
		return held, nil
	}
	property := checker.CheckerGetPropertyOfType(typeChecker, checker.CheckerGetApparentType(typeChecker, source),
		name)
	if property == nil {
		return false, nil
	}
	if !exactPropertyCarried(typeChecker, source, name) &&
		!newExactReading(typeChecker, true, acquisition.nominalClasses).heldField(property) {
		return false, nil
	}
	propertyType := checker.CheckerGetTypeOfSymbol(typeChecker, property)
	if !exactKeysFit(typeChecker, propertyType, slot) {
		return false, propertyType
	}
	return true, nil
}

// propertyHeld is whether the value expression holds under name is exact and fits slot (exactKeysFit): for an object
// literal, its last write of the property, a spread's by what the spread holds there and none at all when nothing
// writes it; both branches of a conditional; `null` and `undefined`, which hold nothing; and for any other value, its
// type (typeHeld) or a member path the reading trusts (exactReading.member). When the value is exact and doesn't fit,
// hidden is its type.
func (acquisition *exactAcquisition) propertyHeld(expression *ast.Node, name string, slot *checker.Type, depth int) (
	bool,
	*checker.Type,
) {
	typeChecker := acquisition.typeChecker
	node := ast.SkipParentheses(expression)
	if depth > exactPropertyDepth {
		return false, nil
	}
	if literal := objectLiteralPastWrappers(node); literal != nil {
		return acquisition.literalHeld(literal, name, slot, depth)
	}
	switch {
	case node.Kind == ast.KindConditionalExpression:
		conditional := node.AsConditionalExpression()
		if held, hidden := acquisition.propertyHeld(conditional.WhenTrue, name, slot, depth+1); !held {
			return false, hidden
		}
		return acquisition.propertyHeld(conditional.WhenFalse, name, slot, depth+1)
	case node.Kind == ast.KindNullKeyword, node.Kind == ast.KindIdentifier && node.Text() == "undefined":
		return true, nil
	}
	source := typeChecker.GetTypeAtLocation(node)
	if held, hidden := acquisition.typeHeld(source, name, slot); held || hidden != nil {
		return held, hidden
	}
	property := checker.CheckerGetPropertyOfType(typeChecker, checker.CheckerGetApparentType(typeChecker, source),
		name)
	if property == nil || !newExactReading(typeChecker, true, acquisition.nominalClasses).member(node, property) {
		return false, nil
	}
	propertyType := checker.CheckerGetTypeOfSymbol(typeChecker, property)
	if !exactKeysFit(typeChecker, propertyType, slot) {
		return false, propertyType
	}
	return true, nil
}

// literalHeld is propertyHeld for an object literal: its last write of name. A field's or a shorthand's value is held
// to exactHeld, as is a field whose computed key names name alone (singleKeyName), a spread whose type names the
// property to what it holds there, and a getter, a method, any other computed key that may be name and a setter are
// none the contract can read.
func (acquisition *exactAcquisition) literalHeld(literal *ast.Node, name string, slot *checker.Type, depth int) (
	bool,
	*checker.Type,
) {
	typeChecker := acquisition.typeChecker
	written := exactLastWrite(typeChecker, literal, name)
	if written == nil {
		return true, nil
	}
	var value *ast.Node
	switch written.Kind {
	case ast.KindSpreadAssignment:
		return acquisition.propertyHeld(written.Expression(), name, slot, depth+1)
	case ast.KindPropertyAssignment:
		// A computed key that names name is the same write as the key written out; any other is none the contract
		// can read.
		if written.Name().Kind == ast.KindComputedPropertyName &&
			!namesOneKey(typeChecker, written.Name()) {
			return false, nil
		}
		value = written.AsPropertyAssignment().Initializer
	case ast.KindShorthandPropertyAssignment:
		// The name reads the binding of its name, which the reading follows by its value symbol, not the property's.
		symbol := typeChecker.GetShorthandAssignmentValueSymbol(written)
		if !exactParameterHeld(typeChecker, symbol) &&
			!newExactReading(typeChecker, true, acquisition.nominalClasses).binding(symbol) {
			return false, nil
		}
		value = written.Name()
	default:
		return false, nil
	}
	if written.Kind != ast.KindShorthandPropertyAssignment &&
		!exactHeld(typeChecker, acquisition.nominalClasses, value) {
		return false, nil
	}
	valueType := typeChecker.GetTypeAtLocation(value)
	if !exactKeysFit(typeChecker, valueType, slot) {
		return false, valueType
	}
	return true, nil
}

// exactLastWrite is an object literal's last member that writes name, or may: a field, a shorthand, an accessor or a
// method of that name, one whose computed key names name alone (singleKeyName), a `unique symbol` of that name, or any
// other computed key, and a spread whose type names the property. nil when none does.
func exactLastWrite(typeChecker *checker.Checker, literal *ast.Node, name string) *ast.Node {
	var written *ast.Node
	for _, member := range literal.AsObjectLiteralExpression().Properties.Nodes {
		if member.Kind == ast.KindSpreadAssignment {
			if exactPropertySupplied(typeChecker, typeChecker.GetTypeAtLocation(member.Expression()), name) {
				written = member
			}
			continue
		}
		key := member.Name()
		if key == nil {
			continue
		}
		if key.Kind != ast.KindComputedPropertyName {
			if ast.GetPropertyNameForPropertyNameNode(key) == name {
				written = member
			}
			continue
		}
		// A computed key writes name when it names that one key (singleKeyName), or a `unique symbol` of that name,
		// and may when it is no literal at all.
		keyType := typeChecker.GetTypeAtLocation(key.Expression())
		if keyName, named := singleKeyName(keyType); named {
			if keyName == name {
				written = member
			}
			continue
		}
		if keyType == nil || keyType.Flags()&checker.TypeFlagsUniqueESSymbol == 0 ||
			checker.GetPropertyNameFromType(keyType) == name {
			written = member
		}
	}
	return written
}
