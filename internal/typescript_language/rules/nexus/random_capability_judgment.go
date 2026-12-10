package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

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
	ruleContext := judgment.capability.ruleContext
	message := rule.Message{
		Id:          draw.id,
		Description: randomTexts[draw.id].Render(map[string]string{"module": randomCapabilityModule}),
	}
	if draw.replacement == "" {
		ruleContext.ReportNode(node, message)
		return
	}
	fix, fixable := judgment.capability.fix(node, draw.replacement)
	if !fixable {
		ruleContext.ReportNode(node, message)
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, fix)
}
