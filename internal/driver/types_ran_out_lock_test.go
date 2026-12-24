//go:build !windows

package driver

import (
	"context"
	"crypto/sha256"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A run in which the checker gave up on a type keeps none of its findings, so beside a run that holds the cache's lock
// it waits for nobody and leaves no note of something unwritten. With the type worked out it has findings to save, and
// waits.
func TestARunWhoseTypesRanOutWaitsForNobodyToSaveNothing(test *testing.T) {
	test.Parallel()
	for depth, isKept := range map[string]bool{"5000": false, "50": true} {
		graph, root := buildNarrowFixtureGraph(test, map[string]string{
			"Deep.ts": "type Deep<Size extends number, Held extends unknown[] = []> =\n" +
				"    Held['length'] extends Size ? Held : Deep<Size, [...Held, 0]>;\n" +
				"export type Depth = Deep<" + depth + ">;\n",
		})
		anchor := program.NewPathAnchor(root)
		graph.FindingsReuse = program.NewFindingsReuse([sha256.Size]byte{}, nil, anchor)
		if _, walkError := graph.Walk(context.Background(), graph.ProjectFiles(), rule_testing.EntriesOf(test,
			rule.Rule[rule.NoOptions]{
				Name:             "test/asks-how-deep",
				NeedsTypeChecker: true,
				Run: func(ruleContext rule.Context, _ rule.Given[rule.NoOptions]) rule.Listeners {
					return rule.Listeners{ast.KindTypeAliasDeclaration: func(node *ast.Node) {
						if alias := node.AsTypeAliasDeclaration(); node.Name().Text() == "Depth" {
							checker.CheckerGetTypeFromTypeNode(ruleContext.TypeChecker, alias.Type)
						}
					}}
				},
			})); walkError != nil {
			test.Fatal(walkError)
		}
		invocation := newCohereInvocation(ownRunStreams(), nil, nil, processStart)
		prepareCacheDirectory(invocation, root)
		directory := invocation.cacheDirectory(root)
		invocation.pendingTypes = &programCaches{directory: directory, anchor: anchor, findings: graph.FindingsReuse}
		release := heldTableLock(test, directory)
		finishRunCache(invocation, 0)
		_, isLeft := treeOf(test, directory)["notes-after-return.txt"]
		release()
		if hasWaited := invocation.tableWaits.spent > 0; hasWaited != isKept || isLeft != isKept {
			test.Errorf("at a depth of %s the run waited %s and left a note %t, want either only with findings to save",
				depth, invocation.tableWaits.spent, isLeft)
		}
	}
}
