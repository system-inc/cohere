package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// randomDoorJudgment is one file's state: the random's door, read of the program on the first draw of a
// random-shaped name, since most files have none.
type randomDoorJudgment struct {
	door *doorJudgment
}

// checkCall reports `Math.random()`, `crypto.randomUUID()` and `crypto.getRandomValues(...)`.
func (judgment *randomDoorJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier {
		return
	}
	receiver := ast.SkipParentheses(callee.Expression())
	switch callee.Name().Text() {
	case "random":
		if judgment.door.isGlobal(receiver, "Math") {
			judgment.report(node, randomDoorMathRandom)
		}
	case "randomUUID":
		if judgment.door.isGlobal(receiver, "crypto") {
			judgment.report(node, randomDoorRandomUuid)
		}
	case "getRandomValues":
		if judgment.door.isGlobal(receiver, "crypto") {
			judgment.report(node, randomDoorGetRandomValues)
		}
	}
}

// report reports one draw from the machine's random on node, with its fix where it has one: the draw rewritten as
// the same draw from the random in effect, joined with the import the door needs. `randomUUID` and `getRandomValues`
// have none.
func (judgment *randomDoorJudgment) report(node *ast.Node, draw randomDoorDraw) {
	ruleContext := judgment.door.ruleContext
	message := rule.Message{
		Id:          draw.id,
		Description: randomDoorTexts[draw.id].Render(map[string]string{"module": randomDoorModule}),
	}
	if draw.replacement == "" {
		ruleContext.ReportNode(node, message)
		return
	}
	fix, fixable := judgment.door.fix(node, draw.replacement)
	if !fixable {
		ruleContext.ReportNode(node, message)
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, fix)
}
