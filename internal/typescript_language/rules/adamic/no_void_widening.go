package adamic

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
	"github.com/system-inc/cohere/policy"
)

var voidWideningText = policy.MessageOf("adamic/no-void-widening", "voidWidening")

// NoVoidWideningOptions are the dependency functions whose result the rule proves by their first argument.
type NoVoidWideningOptions struct {
	// CallbackOrigins names each function, by its package, version and declaration, that returns a function its first
	// argument's expression made, the reason for it written beside the option where it is set: React's useCallback.
	// A call of one is proven as its first argument is (voidBodyProof.originEmpty). No type says so, which is why each
	// is named at one version of its package.
	CallbackOrigins []PackageAllowance `json:"callbackOrigins"`
}

// DecodeNoVoidWideningOptions reads the rule's one option element, refusing an unknown key and an entry missing its
// package, version or declaration (checkPackageAllowances).
func DecodeNoVoidWideningOptions(raw []byte) (NoVoidWideningOptions, error) {
	var options NoVoidWideningOptions
	if len(raw) == 0 {
		return options, nil
	}
	if unmarshalOptionsError := rule.UnmarshalOptions(raw, &options); unmarshalOptionsError != nil {
		return options, unmarshalOptionsError
	}
	return options, checkPackageAllowances("callbackOrigins", options.CallbackOrigins)
}

// noVoidWideningFingerprint is the installed versions of the packages callbackOrigins names
// (packageAllowancesFingerprint), which the verdict reads beyond the file's import closure.
func noVoidWideningFingerprint(program rule.Program, options rule.Given[NoVoidWideningOptions]) [sha256.Size]byte {
	settings, _ := options.Read()
	return packageAllowancesFingerprint(program, settings.CallbackOrigins)
}

// NoVoidWidening refuses reading a hidden return value through a type that promises
// something about it (#cs0p22v). A void-typed function may return any value: assigning
// () => 'x' to () => void is legal. Relating that function to () => number | void
// lets a truthiness check expose the string as a number. The fixtures compile under
// strict tsc and throw in Node. The same hole survives containers and Promise.resolve.
// A return in an async function is judged as the sync form is, by the returned value's
// awaited type against the awaited type of the annotation (flow.ListenOptions.AwaitedReturns,
// #12qds7t): `Promise<() => number | void>` hands the caller the void function as the sync
// return would.
//
// unknown exposes no unchecked value and is deliberately left to Adamic's compiler.
// Direct void-to-{} is already rejected by tsc. Value-to-void remains legal.
var NoVoidWidening = rule.Rule[NoVoidWideningOptions]{
	Name: "adamic/no-void-widening",
	// A callback origin's declaration is named from a file the compiler found by searching node_modules, and its
	// package's version is read from that package's package.json, which no import closure holds, so the findings
	// are keyed on the versions (packageAllowancesFingerprint).
	NeedsTypeChecker:   true,
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: noVoidWideningFingerprint,
	TypeReach:          rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, options rule.Given[NoVoidWideningOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.SourceFile == nil {
			return nil
		}
		tc := ruleContext.TypeChecker
		walker := flow.WalkerFor(ruleContext)
		settings, _ := options.Read()
		proof := voidBodyProof{
			checker:         tc,
			program:         ruleContext.Program,
			callbackOrigins: settings.CallbackOrigins,
			empty:           make(map[*ast.Node]bool),
		}
		var sourceNode *ast.Node
		var sourceRoot *checker.Type
		judge := func(pair flow.Pair) (bool, bool) {
			// Judge the whole callable union before the walker chooses a safe member.
			// Its call result includes the value-returning member even when the value
			// itself entered through the void-returning member. A `new` hands back what
			// the constructor returned as a call does, so construct signatures are judged
			// the same way.
			// The site's own value is proven by the expression it comes from, since its
			// type alone does not remember the function behind it (voidBodyProof.originEmpty).
			// A value further in is proven by the signature its path reaches, as a Promise's is.
			var origin *ast.Node
			if len(pair.Path) == 0 {
				origin = sourceNode
			}
			if voidSignatureWidened(tc, &proof, pair, origin, checker.SignatureKindCall) ||
				voidSignatureWidened(tc, &proof, pair, origin, checker.SignatureKindConstruct) {
				return true, false
			}
			// Pair the promise's value directly, rather than descending into then's
			// generic callback signatures. Promise<void> may resolve to the hidden value.
			if isVoidPromise(pair.Source) &&
				isVoidPromise(pair.Target) &&
				pair.Source.Target() == pair.Target.Target() {
				from := checker.CheckerGetTypeArguments(tc, pair.Source)
				to := checker.CheckerGetTypeArguments(tc, pair.Target)
				return len(from) == 1 &&
					len(to) == 1 &&
					from[0].Flags()&checker.TypeFlagsVoid != 0 &&
					readsVoidValue(tc, to[0]) &&
					!proof.promiseOriginEmpty(sourceNode, sourceRoot, pair.Path), false
			}
			return false, true
		}
		return walker.ListenersWith(flow.ListenOptions{AwaitedReturns: true}, func(site flow.Site) {
			sourceNode, sourceRoot = site.Node, site.Source
			found, wrong := walker.Walk(site, judge)
			if !wrong {
				return
			}
			ruleContext.ReportNode(
				site.Node,
				rule.Message{Id: "voidWidening", Description: voidWideningText.Render(map[string]string{
					"slot":   slotText(ruleContext, site.Node, found.Path),
					"source": type_checking.StableTypeText(tc, found.Source),
					"target": type_checking.StableTypeText(tc, found.Target),
				})},
			)
		})
	},
}

// voidSignatureWidened says whether a pair hands a signature of kind returning void, not proven empty, where the
// target's one signature of that kind returns a type that reads the value void may hide. Every type that carries the
// signature is read alike: a function type, an interface or type literal with a call signature, an intersection
// holding one. A source with one signature is judged as tsc relates it. An overloaded one is judged by each overload
// that returns void and that tsc could relate the target's signature through, its parameters and its return both
// assignable. An overload whose void the target refuses, `(): void` beside `(): undefined` handed where the return
// must be undefined, is never the one a call through the target reaches: tsc relates the set by the other.
//
// A void signature is proven empty by origin, the expression the value comes from, where the pair is the site's own
// value, and otherwise by the signature's own declaration.
func voidSignatureWidened(
	tc *checker.Checker,
	proof *voidBodyProof,
	pair flow.Pair,
	origin *ast.Node,
	kind checker.SignatureKind,
) bool {
	target := checker.CheckerGetSignaturesOfType(tc, pair.Target, kind)
	if len(target) != 1 || !readsVoidValue(tc, checker.CheckerGetReturnTypeOfSignature(tc, target[0])) {
		return false
	}
	source := checker.CheckerGetSignaturesOfType(tc, pair.Source, kind)
	for _, signature := range source {
		if checker.CheckerGetReturnTypeOfSignature(tc, signature).Flags()&checker.TypeFlagsVoid == 0 {
			continue
		}
		if len(source) > 1 && !checker.CheckerIsSignatureAssignableTo(tc, signature, target[0], false) {
			continue
		}
		if origin != nil && !proof.originEmpty(origin, 0) {
			return true
		}
		if origin == nil && !proof.signatureEmpty(signature) {
			return true
		}
	}
	return false
}

// Only any or a union exposing a readable value is this hole. In particular,
// unknown requires a check, and {} | void promises nothing about a truthy value.
func readsVoidValue(tc *checker.Checker, target *checker.Type) bool {
	if target.Flags()&checker.TypeFlagsAny != 0 {
		return true
	}
	if target.Flags()&checker.TypeFlagsUnion == 0 {
		return false
	}
	for _, member := range target.Types() {
		if member.Flags()&(checker.TypeFlagsStringLike|checker.TypeFlagsNumberLike|checker.TypeFlagsBooleanLike|
			checker.TypeFlagsBigIntLike|checker.TypeFlagsESSymbolLike|checker.TypeFlagsNonPrimitive) != 0 {
			return true
		}
		if member.Flags()&checker.TypeFlagsObject != 0 &&
			(len(checker.CheckerGetPropertiesOfType(tc, member)) != 0 ||
				len(checker.CheckerGetSignaturesOfType(tc, member, checker.SignatureKindCall)) != 0) {
			return true
		}
	}
	return false
}

// Like flow's library containers, Promise is recognized in declaration files;
// a local class with an unused type argument merely wearing the name is not one.
func isVoidPromise(valueType *checker.Type) bool {
	if valueType.ObjectFlags()&checker.ObjectFlagsReference == 0 || valueType.Target() == nil ||
		valueType.Target().Symbol() == nil || valueType.Target().Symbol().Name() != "Promise" {
		return false
	}
	for _, declaration := range valueType.Target().Symbol().Declarations() {
		if sourceFile := ast.GetSourceFileOfNode(declaration); sourceFile != nil && sourceFile.IsDeclarationFile {
			return true
		}
	}
	return false
}
