package react

// Dynamic Hooks: a Hook reached through a value that can change between renders.
//
// This half of `react-hooks/rules-of-hooks` is React Compiler's `validateHooksUsage`, read in
// `babel-plugin-react-compiler` 1.0.0 (`dist/index.js`, the version our projects install) and in the
// copy inside `eslint-plugin-react-hooks` 7.1.1, which is the same logic. ESLint's own
// `rules-of-hooks` never asks the question: it decides a Hook from the callee's spelling, so
// `form.useIsValid()` on a local is invisible to it, while the compiler refuses to compile the
// component and reports "Hooks must be the same function on every render".
//
// Upstream gives every value in the compiled function one of five kinds and reads the callee's kind
// at each call. The lattice, joined by taking the stronger, is Error > KnownHook > PotentialHook >
// Global > Local, and these are the moves, each one measured against 1.0.0 on a probe input:
//
//	a binding declared outside the function       Global, or KnownHook when its name is a Hook's
//	a local, a parameter                          what was stored into it, joined with PotentialHook
//	                                              when its own name is a Hook's
//	object.name                                   Global.useX is KnownHook, Local.useX is PotentialHook,
//	                                              anything on a PotentialHook is PotentialHook,
//	                                              KnownHook.useX stays KnownHook and KnownHook.other is Local
//	const { name } = object                       the same table, keyed by the local binding's name,
//	                                              except that every binding out of a KnownHook is one
//	a ? b : c, a || b, a && b, a ?? b             the join of the values it can produce
//	(a, b)                                        b
//	x!                                            x, since the compiler lowers the inner expression
//	x[key]                                        x's kind for a computed key; a string or number key
//	                                              is the property load a dot is
//	x as T, x satisfies T, a call, anything else  Local
//
// A call whose callee is KnownHook or PotentialHook is a Hook call. Off the render path it is the
// conditional finding; on it, a PotentialHook callee is the dynamic finding. So `Hooks.useThing()` on
// a namespace import is KnownHook and quiet, `React.useState()` the same, `props.useValue()` and
// `form.useIsValid()` on a local are PotentialHook and report, and `props.user()` is not a Hook call
// at all.
//
// # Where it applies
//
// Only in the body of a function React Compiler compiles, because that is the only place upstream
// runs this validation: a nested function's calls go through `visitFunctionExpression`, which reports
// a different message and is this rule's callback arm, and a function the compiler skips is never
// judged. `compilationRoots` holds which functions those are.
//
// # What it gives up, stated rather than discovered
//
// Each is silence where upstream reports, the safe direction for a rule on at error, except the
// assignment used as a value, where upstream has no verdict:
//
//   - The shared gate does not accept a `memo(...)` or `forwardRef(...)` callback as a root, and
//     upstream compiles both. `memo((props) => { props.store.useValue(); ... })` reports upstream and is
//     quiet here.
//   - Kinds are joined over every value a binding is ever given, where upstream follows each read to
//     the value that reaches it. `let h = Hooks; h = props; h.useX()` reports upstream, since the read
//     sees only `props`; here `h` holds both, and the namespace makes it Global.
//   - A destructuring default, and a destructuring assignment to an existing binding, contribute
//     nothing to the binding's kind.
//   - An assignment used as a value, `(source = Hooks).useX()`, is Local here. Upstream stops on an
//     internal invariant for that input, so there is no verdict to match.
//   - An import renamed away from a Hook's name, `import { useState as state } from 'react'`, is a
//     KnownHook upstream through React's own module types. Here it is Global, so a conditional
//     `state()` stays quiet as it did before.
//
// The binding questions are answered by the checker, as `react-hooks/globals` answers its own: only
// resolution tells a parameter from an import of the same spelling. `hookValueKinds` asks them.

// hookValueKind is upstream's `Kind` for a value, without Error, which upstream assigns only after it
// has already reported the call. Ordered so the stronger kind is the larger number, which makes the
// join a maximum.
type hookValueKind int

const (
	hookValueLocal hookValueKind = iota
	hookValueGlobal
	hookValuePotentialHook
	hookValueKnownHook
)

func joinHookValueKinds(first hookValueKind, second hookValueKind) hookValueKind {
	return max(first, second)
}

// isHookCall reports whether a callee of this kind is called as a Hook.
func (kind hookValueKind) isHookCall() bool {
	return kind == hookValuePotentialHook || kind == hookValueKnownHook
}

// propertyLoadKind is upstream's `PropertyLoad` table: the kind of `object.name`.
func propertyLoadKind(object hookValueKind, hookNamed bool) hookValueKind {
	switch object {
	case hookValueKnownHook:
		if hookNamed {
			return hookValueKnownHook
		}
		return hookValueLocal
	case hookValuePotentialHook:
		return hookValuePotentialHook
	case hookValueGlobal:
		if hookNamed {
			return hookValueKnownHook
		}
		return hookValueGlobal
	}
	if hookNamed {
		return hookValuePotentialHook
	}
	return hookValueLocal
}

// destructureKind is upstream's `Destructure` table: the kind of one binding a pattern takes from an
// object of the given kind. It differs from propertyLoadKind in one row, KnownHook, whose every
// binding stays KnownHook.
func destructureKind(object hookValueKind, hookNamed bool) hookValueKind {
	if object == hookValueKnownHook {
		return hookValueKnownHook
	}
	return propertyLoadKind(object, hookNamed)
}
