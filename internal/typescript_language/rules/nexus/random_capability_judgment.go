package nexus

import "github.com/microsoft/TypeScript/tsc/shim/ast"

// randomCapabilityJudgment is one file's state: nexus's Random, read of the program on the first draw of a
// random-shaped name, since most files have none.
type randomCapabilityJudgment struct {
	capability *capabilityJudgment
}

// checkCall reports `Math.random()`, `crypto.randomUUID()` and `crypto.getRandomValues(...)`.
func (judgment *randomCapabilityJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier {
		return
	}
	receiver := ast.SkipParentheses(callee.Expression())
	switch callee.Name().Text() {
	case "random":
		if judgment.capability.isGlobal(receiver, "Math") {
			judgment.report(node, randomMathRandom)
		}
	case "randomUUID":
		if judgment.capability.isGlobal(receiver, "crypto") {
			judgment.report(node, randomCryptoRandomUuid)
		}
	case "getRandomValues":
		if judgment.capability.isGlobal(receiver, "crypto") {
			judgment.report(node, randomGetRandomValues)
		}
	}
}

// report reports one draw from the machine's random on node, with its fix where it has one: the draw rewritten as the
// same draw from the random in effect, joined with the import `Random` needs. `getRandomValues` has none.
func (judgment *randomCapabilityJudgment) report(node *ast.Node, draw randomDraw) {
	finding := capabilityFinding{message: draw.message, called: draw.called, texts: randomReplacementTexts}
	if draw.called != "" {
		finding.replaced = node
		finding.replacement = randomCapabilityName + "." + draw.called + "()"
	}
	judgment.capability.report(node, finding)
}
