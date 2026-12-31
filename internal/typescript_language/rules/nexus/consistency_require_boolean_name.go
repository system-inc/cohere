package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/text_rules/file_name_words"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/react"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The rule's messages, one per way a boolean's name misses its kind, and for a schema field and a member typed from
// one, one that says so, whose wording lives in `policy/messages/typescript/consistency-require-boolean-name.json`.
var (
	booleanStateQuestionText    = policy.MessageOf("nexus/consistency-require-boolean-name", "stateQuestion")
	booleanChangeHandlerText    = policy.MessageOf("nexus/consistency-require-boolean-name", "changeHandler")
	booleanFieldQuestionText    = policy.MessageOf("nexus/consistency-require-boolean-name", "fieldQuestion")
	booleanOptionPlainText      = policy.MessageOf("nexus/consistency-require-boolean-name", "optionPlain")
	booleanInstructionPlainText = policy.MessageOf("nexus/consistency-require-boolean-name", "instructionPlain")
	booleanRefusedWordText      = policy.MessageOf("nexus/consistency-require-boolean-name", "refusedWord")
)

// booleanPlainWays are how each message about an option says what its name leaves out, by whether the name opens with
// one of booleanStateVerbs, whose plain form is the verb without its s.
var booleanPlainWays = map[string]map[bool]policy.MessageOption{
	booleanOptionPlainText.Id: {
		false: booleanOptionPlainText.Option("optionInstead", "question"),
		true:  booleanOptionPlainText.Option("optionInstead", "verb"),
	},
	booleanInstructionPlainText.Id: {
		false: booleanInstructionPlainText.Option("instructionInstead", "question"),
		true:  booleanInstructionPlainText.Option("instructionInstead", "verb"),
	},
}

// booleanKind is which of the two kinds of boolean a declaration is, read off where it is declared, or the binding
// that may be either.
type booleanKind int

const (
	// booleanState is a value read off something: a member of any type but an option bag, a key of an untyped
	// literal. Its name is a question, though it may also be a command (isBooleanCommand), and a component's own
	// property may be plain where nothing says it is state (booleanComponentReader).
	booleanState booleanKind = iota + 1

	// booleanOption is a setting a caller hands in: a member of an option bag, or a schema field marked
	// `.instruction()`. Its name says the behavior plainly.
	booleanOption

	// booleanBinding is a lone parameter or a variable, a `const` or `let` binding, local or at a module's top, whose
	// name may be plain or a question. The rule can't tell a parameter handed in to choose a behavior (cloneNode's
	// deep) from a fact about the caller's world (canStartAgain), and phi decided the rule's questions for members,
	// properties and keys (#986p9jm), so either reading passes, and only should, did and was are refused.
	booleanBinding
)

// booleanQuestionWords open a state's name, and an option's name opens with none of them. booleanStateVerbs open one
// as well where another word follows, `allowsVotes`, since each says what is true of the thing the boolean is on, in
// plainer English than `isVotingAllowed` (#4216vf3). booleanRefusedWords are a word of no
// boolean's name, anywhere in it: should is what a setting said before settings were named plainly, and did
// and was say when, which is and has already say (`hasLoaded`, `isCancelled`). The words are what the rule judges, so
// they are its own.
var (
	booleanQuestionWords = map[string]bool{"is": true, "has": true, "can": true}
	booleanStateVerbs    = map[string]bool{"allows": true, "owns": true, "requires": true}
	booleanRefusedWords  = map[string]bool{"should": true, "did": true, "was": true}
)

// booleanValueName is a member that holds whatever its container does, as a JSON node's does, and says nothing of it.
const booleanValueName = "value"

// booleanOptionBagSuffixes end the name of an option bag's type, before the role suffix the house's type names carry,
// so `RpcCallOptionsInterface`, `ServingSettingsInterface`, `PoolOptionsType` and a class `PoolSettings` are bags.
var (
	booleanOptionBagSuffixes = []string{"Options", "Settings"}
	booleanRoleSuffixes      = []string{"Interface", "Type"}
)

// booleanDeclaration is a name the rule judges: its kind, and for an option, the bag it is a member of, as a message
// names it, or that it is a schema field marked `.instruction()`, which no bag holds.
type booleanDeclaration struct {
	kind          booleanKind
	owner         string
	isInstruction bool
}

// booleanFinding is the message a name earns for its kind, and the word the message names.
type booleanFinding struct {
	text policy.MessageHandle
	word string
}

// booleanReference is how a member's declared type takes another member's: not at all, by reference under the same
// name, or by reference under a name of its own.
type booleanReference int

const (
	booleanReferenceNone booleanReference = iota
	booleanReferenceRepeats
	booleanReferenceRenames
)

// ConsistencyRequireBooleanName holds the two kinds of boolean (#986p9jm, #pwsp8vy): a boolean that describes
// state reads as a question, a boolean option names its behavior plainly, and nothing says should, did or was.
//
//	valid:   interface PanelStateInterface { hasItems: boolean; canEdit?: boolean }
//	valid:   interface PostInterface { allowsVotes: boolean; requiresMembership: boolean }
//	valid:   interface RouteInterface { changesCurrentIdentity: boolean }   (it says what it changes)
//	invalid: interface DraftInterface { changesPending: boolean }           (the changes are a thing here)
//	valid:   interface CopyOptionsInterface { recursive: boolean }
//	valid:   interface PanelProperties { showHeader?: boolean }   (what a component is told to do)
//	invalid: interface PanelProperties { open: boolean; onOpenChange(open: boolean): void }
//	valid:   interface ColumnInterface { enableSorting?: boolean }  (a command, and what it acts on)
//	invalid: interface ColumnInterface { enabled?: boolean }
//	valid:   function copy(source: string, options: { overwrite: boolean }): void
//	valid:   function cloneNode(deep: boolean): void       (a lone parameter may be plain)
//	valid:   function start(canStartAgain: boolean): void  (or a question)
//	valid:   button.disabled = true                        (a read, and the DOM's member)
//	valid:   const loading = true                          (a variable may be plain, as a parameter may)
//	invalid: interface PanelStateInterface { open: boolean }
//	invalid: export const page = { truncated: true }
//	invalid: class Batch { isolated = true }               (is opens a word, not this one)
//	invalid: interface CopyOptionsInterface { isRecursive: boolean }
//	invalid: interface CopyOptionsInterface { allowsLinks: boolean }   (an option is `allowLinks`)
//	invalid: function copy(options: { shouldOverwrite: boolean }): void
//	invalid: function retry(wasCancelled: boolean): void
//	invalid: const shouldRun = queue.length > 0
//	valid:   const BillingFields = { pause: Schema.boolean().instruction() }
//	invalid: const BillingFields = { isPaused: Schema.boolean().instruction() }
//	invalid: const JobFields = { done: Schema.boolean() }
//	valid:   interface JsonBooleanInterface { value: boolean }
//	valid:   interface ScalarTypesInterface { Boolean: boolean }
//
// What a name is judged by is where it is declared. A property, a private field, a getter, a member of a type, and a
// key of an object literal nothing types are state, and open with is, has or can as a whole word, read by the house's
// word split (file_name_words.WordsOf), so `isolated`, `hash` and `cancel` are no questions. State may open with
// allows, owns or requires too, with another word after it, `ownsFile`, and wherever this says a question, either will
// do. It may open with changes as well where what it changes follows, `changesCurrentIdentity` (saysWhatItChanges).
// An option's name is never read for that word, since `changesSummary` in a bag may mean the summary of the changes.
// A member of a type whose own declared name ends in Options or Settings, before its role suffix, is an option, and
// so is a member of a parameter's inline object type; either opens with none of the six. The type's own declaration is
// read, climbing only through type syntax as rule.IsInExternalContractType climbs, so a type literal nested in a bag's
// member is the bag's, and an alias naming a bag's type makes nothing a bag. A lone parameter may be plain or a
// question.
// should, did and was are refused in every position and anywhere in a name, as whole words: `shouldRun`,
// `isShouldRender` and `hasWasSent` are, `isWasmReady` is not. A function or method is a predicate, named by its verb,
// and is not judged. A `const` or `let` binding, local or at a module's top, and a renaming or array binding, is read
// as a lone parameter is: plain or a question, never should, did or was. The questions are for members,
// properties, private fields, getters and keys (#986p9jm), and the three words are refused everywhere.
//
// A member, a literal's key or a schema's field may also be a command: one of booleanCommandVerbs with at least one
// more word after it, `enableSorting`, `avoidCollisions`, in a type that holds content or facts beside it, so calling
// the type Options would be untrue. The verb is matched as a whole word in that form alone, so `enabled`,
// `showsWritten` and `show` by itself are still asked for a question. What follows the verb isn't read. After show a
// participle is usually an instruction, `showArchived`, so one there is no sign of state, but after a verb that names a
// thing that happens too, a last word that says how it went is, `loadFailed` and `pauseRequested` (booleanNounVerbs).
// The verbs are a few hundred ordinary ones (boolean_command_verbs.go). A name that opens with `even if` and at least
// one more word, `evenIfShipped`, is a command as well, since it says to go ahead although something stands in the way.
// A field's `.instruction()` is for a name whose words don't tell, `overnightDelivery`.
//
// A component's own properties hold both kinds side by side, state like `isOpen` and instructions like `showHeader` and
// `closeOnSelect`, and one thing in the type tells them apart: a boolean with a change handler of its own beside it,
// `open` with `onOpenChange`, is a state the component reports changes of, so it asks. Any other boolean property of a
// component may be plain or a question, as a lone parameter may, and only should, did and was are refused
// (boolean_component_reader.go). So a state with no handler that is named plainly, `loading`, passes, and people hold
// those by reading. A component's inline properties are no option bag either (react.IsComponentPropertiesParameter), so
// `isLoading` there is right.
//
// A schema's field that holds a boolean, `isDone: Schema.boolean()`, is state as a member is, read through whatever
// modifiers follow it (schema_field_reader.go). It stores or serves an instruction as well, and its type can't say
// which, so Nexus's `Schema.boolean().instruction()` marks the field that says what to do, an order's
// `overnightDelivery`, and the marked field is an option (boolean_instruction_reader.go). Its key is judged where the
// field is written, and one taken from another under the same name, `pause: BillingFields.pause`, at that one. A
// literal's key the field's type gives follows it, as any key follows its declaration. A member typed from the field,
// by `JobType['notifyUser']`, `SchemaOutputType<typeof JobFields.notifyUser>` or an alias of either, is an option too,
// and one typed `boolean` is state. A field with no mark, one whose chain can't be read, and every field of a Nexus
// without the method are state. Where an unmarked field, or a member typed from one, is asked for a question, the
// message names the mark as the remedy for one that says what to do.
//
// Whose a name is, it never decides itself: it asks the judgment the word rules ask (declared_name_ownership.go), so a
// member a library or lib's DOM declares, one an External type or schema declares, one implementing, overriding or
// intersected with such a member, and a key a declared member types are each left to their declaration. Beyond that, a
// name that only repeats one declared elsewhere is judged there, once: a member redeclaring one its class or interface
// inherits, a setter beside its getter, a destructured `{ force }`, and a key whose literal's contextual type, or any
// alternative of it, has a property of its name, declared or a mapped type's over a schema's columns, since the type
// chose the name. A contextual type that is a type parameter is read as its constraint, and a `NoInfer` as what it
// wraps, split into its alternatives (type_checking.ContextualAlternatives), so a key a constraint declares follows
// that member, a key of Assert.has's shape follows the member the asserted value's type declares, and one under
// `unknown`, a constraint without it, or a mapped type over unknown's keys is the literal's own. So is one that a
// generic call only infers, from the literal or from another beside it, as each key of `run(() => isLate ? { open:
// false } : { open: true })` is: a call gives a key somebody declared, through a constraint, an annotation, a class or
// a value handed to it, or what its own result goes into (declaredPlace). Alternatives that
// declare a key but disagree about its owner, an External type's and ours, leave it the literal's own and judged. A
// member typed by reference, `Source['key']`, keeps its source's verdict (booleanReferenceOf). A key only an index
// signature gives, `Record<string, boolean>`, GraphQL variables typed `Record<string, unknown>`, a table of topics or
// test cases, names an entry rather than the boolean's meaning, and is left alone (namesRecordEntry); the word rules
// still judge its spelling. A key whose contextual type the checker couldn't resolve stays quiet, since its
// declaration may give the name once it exists. A result's flag, `success` beside `error` or all that a function's
// return type or a `Schema.output` holds, is nexus/consistency-no-boolean-outcome's, whose repair is a named outcome
// rather than a better name, so it is left to that rule (isBooleanOutcomeFlag). One that rule leaves alone, a job's
// `failed`, is asked for a question here. That rule's allowedTypeNames option is its own: a type a consumer lists
// there is still met by this rule, which reads no other rule's options. Data under test is judged too, since a test's
// payload is typed from the shape it stands for and a case table's column is a name of ours, but for a key no type can
// name: one of a value test material, a test or any file in a `tests` folder, hands to a
// parameter typed `unknown` or `any`, or to a type parameter with no constraint, `extra` in
// `frame.isValid({ extra: true })` and `private` in the package.json a test writes by
// `JSON.stringify({ private: true })`, straight or by a const only ever handed over (isMadeUpTestKey). A key that is a
// boolean in one row of a list and something else in another, `[{ asks: 5000 }, { asks: false }]`, names no state, so
// it is left alone (holdsMoreThanBooleans).
//
// Two members' names are no words about their container. One named exactly `value` holds whatever the container holds,
// as a JSON node's does; `defaultValue` is judged. One that opens with a capital, `Boolean` in a map of scalars or a
// validation rule's `ArrayUnique`, is another vocabulary's word. A schema's field under either name is left alone too,
// and an exported const, which the house spells with a capital, is still judged.
//
// The type is the checker's, declared or inferred: boolean, true or false, alone or with undefined or null, and for a
// `let` with no annotation and no initializer, the type its assignments give it (isBooleanName). A name whose words
// already fit its kind is never asked for its type, so most declarations cost the checker nothing.
//
// No fix. A rename moves every use, across files the rule doesn't see, which a codemod does.
var ConsistencyRequireBooleanName = rule.Rule[rule.NoOptions]{
	Name:             "nexus/consistency-require-boolean-name",
	NeedsTypeChecker: true,
	ProgramReads:     rule.ReadsCompilerOptions | rule.ReadsDefaultLibrary | rule.ReadsModuleResolution,
	TypeReach:        rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
		// Whether a name is a boolean is the checker's to say, so a run without one judges nothing.
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
			return nil
		}
		ownership := newDeclaredNameOwnership(ruleContext, ruleContext.FilePathFromRoot())
		instructions := newBooleanInstructionReader(ruleContext.Program, ruleContext.TypeChecker)
		isComponentFile := react.IsComponentFileName(ruleContext.SourceFile.FileName().AsString())
		components := newBooleanComponentReader(ruleContext, isComponentFile)
		fields := newSchemaFieldReader(ruleContext.Program, ruleContext.TypeChecker)
		judge := func(node *ast.Node) {
			// Cheapest first: where the name is declared, then whether its words fit that kind. Nearly every name
			// stops at one of the two.
			declaration, judged := booleanDeclarationOf(node, isComponentFile)
			if !judged {
				return
			}
			name := declaredNameText(node)
			// A field marked `.instruction()` holds a schema, not a boolean, so it is judged by its mark.
			if isInstructionFieldKey(instructions, node, name) {
				declaration = booleanDeclaration{kind: booleanOption, isInstruction: true}
			}
			// A member typed by reference to another's, `Source['key']`, takes that member's verdict.
			switch source, reference := booleanReferenceOf(ruleContext, instructions, node, name); reference {
			case booleanReferenceRepeats:
				return
			case booleanReferenceRenames:
				declaration = source
			}
			// A quoted key no identifier could spell, `'aria-hidden'`, names something outside the language.
			if node.Kind == ast.KindStringLiteral && !scanner.IsIdentifierText(name, core.LanguageVariantStandard) {
				return
			}
			finding, found := booleanNameFinding(name, declaration.kind)
			if !found {
				return
			}
			isField := declaration.isInstruction && objectLiteralMember(node) != nil
			if !isField && fields.holds(node, isBooleanNameType) {
				// A marked field's plain name is right, and one taken from another of its name is judged there.
				if fieldInstruction(instructions, node, name) != booleanInstructionNone || fields.repeatsSource(node) {
					return
				}
				isField = true
			}
			if !isField && !isBooleanName(ruleContext, node) {
				return
			}
			// Whose the name is comes after its type, which costs less: most names hold no boolean and, for a literal's
			// key, asking whose it is resolves the call around the literal again each time.
			property, declared := ownership.declares(node, name)
			if !declared || (property && (name == booleanValueName || opensWithCapital(name))) {
				return
			}
			// The builders take a field's object as a record of schemas, whose index signature gives every key, so a
			// field's name is no record entry's.
			if isBooleanOutcomeFlag(ruleContext.Program, fields, node) ||
				repeatsJudgedDeclaration(ruleContext, ruleContext.Program, node) ||
				(!isField && namesRecordEntry(ruleContext, node)) || !ownership.confirms(node, property) ||
				isMadeUpTestKey(ruleContext, ruleContext.Program, node) || holdsMoreThanBooleans(ruleContext, node) {
				return
			}
			text := finding.text
			handler := ""
			if text.Id == booleanStateQuestionText.Id {
				isComponentProperty, changeHandler := components.propertyOf(node, name)
				if changeHandler == "" && (isComponentProperty || isBooleanCommand(name)) {
					return
				}
				if changeHandler != "" {
					text, handler = booleanChangeHandlerText, changeHandler
				}
			}
			switch {
			case text.Id == booleanOptionPlainText.Id && declaration.isInstruction:
				text = booleanInstructionPlainText
			case text.Id == booleanStateQuestionText.Id && isTypedMember(namedDeclaration(node)) &&
				instructions.fieldCanBeMarked(namedDeclaration(node).Type()),
				text.Id == booleanStateQuestionText.Id && isField &&
					instructions.takesInstruction(declaredNameType(ruleContext, node)):
				text = booleanFieldQuestionText
			}
			// Each message takes the values its text names and no others.
			values := map[string]string{"name": name}
			options := []policy.MessageOption{}
			switch text.Id {
			case booleanOptionPlainText.Id, booleanInstructionPlainText.Id:
				values["word"] = finding.word
				if text.Id == booleanOptionPlainText.Id {
					values["owner"] = declaration.owner
				}
				isVerb := booleanStateVerbs[finding.word]
				if isVerb {
					values["plainWord"] = strings.TrimSuffix(finding.word, "s")
				}
				options = append(options, booleanPlainWays[text.Id][isVerb])
			case booleanChangeHandlerText.Id:
				values["handler"] = handler
			case booleanRefusedWordText.Id:
				values["word"] = finding.word
			}
			ruleContext.ReportRange(rule.TokenRange(ruleContext.SourceFile, node), rule.Message{
				Id:          text.Id,
				Description: text.Render(values, options...),
			})
		}
		return declaredNameListeners(judge)
	},
}

// booleanDeclarationOf is the kind of the declaration node names, a binding's or a member's, and false for a name the
// rule doesn't judge: a read, a function, a method, a type, or a destructured `{ force }`, whose name is the member's.
// isComponentFile says whether the file can hold a component (react.IsComponentFileName).
func booleanDeclarationOf(node *ast.Node, isComponentFile bool) (booleanDeclaration, bool) {
	key := node
	parent := node.Parent
	if parent != nil && parent.Kind == ast.KindComputedPropertyName && node.Kind == ast.KindStringLiteral {
		key = parent
		parent = parent.Parent
	}
	if parent == nil || parent.Name() != key {
		return booleanDeclaration{}, false
	}
	switch parent.Kind {
	case ast.KindVariableDeclaration:
		return booleanDeclaration{kind: booleanBinding}, true
	case ast.KindParameter:
		// A constructor's `private readonly open: boolean` declares a member of its class.
		if ast.IsParameterPropertyDeclaration(parent, parent.Parent) {
			return booleanMemberDeclaration(parent.Parent.Parent, isComponentFile), true
		}
		return booleanDeclaration{kind: booleanBinding}, true
	case ast.KindBindingElement:
		// `{ force }` takes the member's name, judged where the member is declared. `{ force: isForced }` and an
		// array's element choose a name of their own, a parameter's or a variable's, which is a binding either way.
		if parent.AsBindingElement().PropertyName == nil && parent.Parent.Kind == ast.KindObjectBindingPattern {
			return booleanDeclaration{}, false
		}
		return booleanDeclaration{kind: booleanBinding}, true
	case ast.KindPropertySignature, ast.KindPropertyDeclaration, ast.KindGetAccessor, ast.KindSetAccessor:
		return booleanMemberDeclaration(parent.Parent, isComponentFile), true
	case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		if parent.Parent.Kind == ast.KindObjectLiteralExpression {
			return booleanDeclaration{kind: booleanState}, true
		}
	}
	return booleanDeclaration{}, false
}

// objectLiteralMember is the member of an object literal a key, node, names, written out or a shorthand, and nil for
// any other name.
func objectLiteralMember(node *ast.Node) *ast.Node {
	member := namedDeclaration(node)
	if member.Kind == ast.KindPropertyAssignment || member.Kind == ast.KindShorthandPropertyAssignment {
		return member
	}
	return nil
}

// isInstructionFieldKey reports a key, node, whose value is a schema field marked `.instruction()`, under a name
// chosen here. Only a name an option can't have is followed to its field, since a plain one is right either way.
func isInstructionFieldKey(instructions *booleanInstructionReader, node *ast.Node, name string) bool {
	member := objectLiteralMember(node)
	if member == nil {
		return false
	}
	if _, found := booleanNameFinding(name, booleanOption); !found {
		return false
	}
	// Most literals' values are booleans, so the value's type is asked before its chain is followed.
	return (member.Kind == ast.KindShorthandPropertyAssignment || instructions.isMarkable(member.Initializer())) &&
		fieldInstruction(instructions, node, name) == booleanInstructionMarked
}

// fieldInstruction is what the value of a literal's key, node, written out or a shorthand, says of the key.
func fieldInstruction(instructions *booleanInstructionReader, node *ast.Node, name string) booleanInstruction {
	member := objectLiteralMember(node)
	if member.Kind == ast.KindShorthandPropertyAssignment {
		return instructions.ofConst(instructions.typeChecker.GetShorthandAssignmentValueSymbol(member), name)
	}
	return instructions.ofValue(member.Initializer(), name)
}

// booleanMemberDeclaration is the kind of a member whose owner, an interface, a class, or a type literal, is given.
// The climb goes through type syntax only, to the first declaration with a name or the first parameter: a bag's type by
// its own name, or a parameter's inline type, which is a bag unless it is a component's properties.
func booleanMemberDeclaration(owner *ast.Node, isComponentFile bool) booleanDeclaration {
	for current := owner; current != nil; current = current.Parent {
		switch {
		case current.Kind == ast.KindInterfaceDeclaration || current.Kind == ast.KindTypeAliasDeclaration ||
			current.Kind == ast.KindClassDeclaration || current.Kind == ast.KindClassExpression:
			name := current.Name()
			if name != nil && isOptionBagName(name.Text()) {
				return booleanDeclaration{kind: booleanOption, owner: "`" + name.Text() + "`"}
			}
			return booleanDeclaration{kind: booleanState}
		case current.Kind == ast.KindParameter:
			if isComponentFile && react.IsComponentPropertiesParameter(current) {
				return booleanDeclaration{kind: booleanState}
			}
			if name := current.Name(); name != nil && name.Kind == ast.KindIdentifier {
				return booleanDeclaration{
					kind:  booleanOption,
					owner: "the inline type of parameter `" + name.Text() + "`",
				}
			}
			return booleanDeclaration{kind: booleanOption, owner: "a parameter's inline type"}
		case ast.IsTypeNode(current) || ast.IsTypeElement(current):
		default:
			return booleanDeclaration{kind: booleanState}
		}
	}
	return booleanDeclaration{kind: booleanState}
}

// booleanReferenceOf reads a member, node naming it, whose declared type takes another member's by reference,
// `Source['key']` alone, beside undefined or null, or in TypeScript's NonNullable: a property signature, a parameter's
// inline member among them, a class's property, a parameter property, or a getter by its return type. Spelled again by
// hand, the same member is a new declaration, an option in a parameter's inline type as an inline `isGift?:
// boolean` is (#986p9jm); taken by reference, it keeps its source's verdict, which is the remedy rather than a rename.
// A member named as its source is that name again, judged at the source, or left to it when the source is a library's
// or an External type's, so it repeats it (booleanReferenceRepeats). A member renaming its source chooses a name here,
// judged with the kind the source's declaration has (booleanReferenceRenames): state for a stored column's, an option
// for an Options bag's. A source the checker couldn't resolve gives the member no boolean type, so the rule never
// reaches it. A Pick or a Partial declares no member here, so its keys are their source's already. A member typed from
// a schema field marked `.instruction()` is an option, also where an alias or Nexus's SchemaOutputType names the field.
func booleanReferenceOf(
	ruleContext rule.Context,
	instructions *booleanInstructionReader,
	node *ast.Node,
	name string,
) (booleanDeclaration, booleanReference) {
	member := namedDeclaration(node)
	if !isTypedMember(member) {
		return booleanDeclaration{}, booleanReferenceNone
	}
	referenced := typeAlone(ruleContext.Program, ruleContext.TypeChecker, member.Type())
	key, isIndexed := indexedAccessName(referenced)
	if isIndexed && key == name {
		return booleanDeclaration{}, booleanReferenceRepeats
	}
	switch instructions.ofAnnotation(referenced, name) {
	case booleanInstructionMarked:
		return booleanDeclaration{kind: booleanOption, isInstruction: true}, booleanReferenceRenames
	case booleanInstructionRepeats:
		return booleanDeclaration{}, booleanReferenceRepeats
	}
	if !isIndexed {
		return booleanDeclaration{}, booleanReferenceNone
	}
	sourceType := checker.CheckerGetTypeFromTypeNode(
		ruleContext.TypeChecker,
		referenced.AsIndexedAccessTypeNode().ObjectType,
	)
	property := ruleContext.TypeChecker.GetPropertyOfType(sourceType, key)
	if property == nil {
		return booleanDeclaration{}, booleanReferenceNone
	}
	for _, sourceDeclaration := range property.Declarations() {
		sourceName := sourceDeclaration.Name()
		sourceFile := ast.GetSourceFileOfNode(sourceDeclaration)
		if sourceName == nil || sourceFile == nil {
			continue
		}
		kind, judged := booleanDeclarationOf(sourceName, react.IsComponentFileName(sourceFile.FileName().AsString()))
		if judged {
			return kind, booleanReferenceRenames
		}
	}
	return booleanDeclaration{}, booleanReferenceNone
}

// isOptionBagName reports a type's name that ends in Options or Settings, alone or before a role suffix.
func isOptionBagName(name string) bool {
	for _, bagSuffix := range booleanOptionBagSuffixes {
		if strings.HasSuffix(name, bagSuffix) {
			return true
		}
		for _, roleSuffix := range booleanRoleSuffixes {
			if strings.HasSuffix(name, bagSuffix+roleSuffix) {
				return true
			}
		}
	}
	return false
}

// booleanNameFinding is what name earns as a boolean of kind, read by its words: a refused word anywhere in it, then by
// its first word, a state with no question word or an option with one.
func booleanNameFinding(name string, kind booleanKind) (booleanFinding, bool) {
	words := file_name_words.WordsOf(name)
	if len(words) == 0 {
		return booleanFinding{}, false
	}
	// A refused word is refused wherever the name says it, as a whole word, so `isShouldRender` and `hasWasSent` are
	// refused as `shouldRender` is, and `isWasmReady` is not.
	for _, word := range words {
		if lowered := strings.ToLower(word); booleanRefusedWords[lowered] {
			return booleanFinding{text: booleanRefusedWordText, word: lowered}, true
		}
	}
	first := strings.ToLower(words[0])
	opensAsState := booleanQuestionWords[first] || (len(words) > 1 && booleanStateVerbs[first])
	switch {
	case kind == booleanState && !opensAsState && !saysWhatItChanges(words):
		return booleanFinding{text: booleanStateQuestionText}, true
	case kind == booleanOption && opensAsState:
		return booleanFinding{text: booleanOptionPlainText, word: first}, true
	}
	return booleanFinding{}, false
}

// saysWhatItChanges reports a name that opens with the verb changes and goes on to what it acts on,
// `changesCurrentIdentity`. The word names a thing too, and there the name is a state like any other: where its last
// word says how the changes went or stand, `changesPending` and `changesNotSaved`, or its second is one of
// booleanAfterThings, `changesOnly`. Any last word in -ed is taken for the first, so `changesFeed` is asked for a
// question.
func saysWhatItChanges(words []string) bool {
	if len(words) < 2 || !strings.EqualFold(words[0], "changes") {
		return false
	}
	last := strings.ToLower(words[len(words)-1])
	saysHowTheyWent := booleanOutcomeWords[last] || strings.HasSuffix(last, "ed")
	return !saysHowTheyWent && !booleanAfterThings[strings.ToLower(words[1])]
}

// isBooleanNameType reports a type the rule judges a name of: boolean, true or false, alone or in a union with
// undefined or null, as an optional member's is.
func isBooleanNameType(valueType *checker.Type) bool {
	if valueType == nil {
		return false
	}
	if valueType.Flags()&checker.TypeFlagsBooleanLike != 0 {
		return true
	}
	if valueType.Flags()&checker.TypeFlagsUnion == 0 {
		return false
	}
	holdsBoolean := false
	for _, part := range valueType.Types() {
		switch {
		case part.Flags()&checker.TypeFlagsBooleanLike != 0:
			holdsBoolean = true
		case part.Flags()&(checker.TypeFlagsUndefined|checker.TypeFlagsNull) != 0:
		default:
			return false
		}
	}
	return holdsBoolean
}

// isBooleanName reports whether node names a boolean, by the checker's type for its declaration. A `let found;` with no
// annotation and no initializer has no type of its own there, the checker reading its type off each assignment as the
// flow reaches it, so its type is the assignments' it holds: a boolean when every `found = ...` in its scope assigns a
// boolean, undefined or null, and one of them a boolean.
func isBooleanName(ruleContext rule.Context, node *ast.Node) bool {
	if isBooleanNameType(declaredNameType(ruleContext, node)) {
		return true
	}
	declaration := node.Parent
	if declaration.Kind != ast.KindVariableDeclaration || declaration.Type() != nil ||
		declaration.Initializer() != nil || declaration.Symbol() == nil {
		return false
	}
	scope := declaration.Parent
	for scope != nil && scope.Kind != ast.KindSourceFile && !ast.IsFunctionLikeDeclaration(scope) {
		scope = scope.Parent
	}
	if scope == nil {
		return false
	}
	holdsBoolean := false
	holdsOther := false
	var walk func(current *ast.Node) bool
	walk = func(current *ast.Node) bool {
		if current.Kind == ast.KindBinaryExpression {
			assignment := current.AsBinaryExpression()
			if assignment.OperatorToken.Kind == ast.KindEqualsToken && assignment.Left.Kind == ast.KindIdentifier &&
				ruleContext.TypeChecker.GetSymbolAtLocation(assignment.Left) == declaration.Symbol() {
				assigned := ruleContext.TypeChecker.GetTypeAtLocation(assignment.Right)
				switch {
				case isBooleanNameType(assigned):
					holdsBoolean = true
				case assigned != nil && assigned.Flags()&(checker.TypeFlagsUndefined|checker.TypeFlagsNull) != 0:
				default:
					holdsOther = true
				}
			}
		}
		// Stops the walk at the first assignment of anything else, which settles the answer.
		return holdsOther || current.ForEachChild(walk)
	}
	scope.ForEachChild(walk)
	return holdsBoolean && !holdsOther
}
