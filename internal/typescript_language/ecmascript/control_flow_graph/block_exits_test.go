package control_flow_graph

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
)

// firstCatchBlock is the block of the first catch clause in code, in source order.
func firstCatchBlock(test *testing.T, code string) (*ast.Node, string) {
	test.Helper()
	source := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: "/test.ts",
		PathKey:  "/test.ts",
	}, code, core.ScriptKindTS)
	var found *ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if found != nil {
			return true
		}
		if node.Kind == ast.KindCatchClause {
			found = node.AsCatchClause().Block
			return true
		}
		node.ForEachChild(visit)
		return found != nil
	}
	source.AsNode().ForEachChild(visit)
	if found == nil {
		test.Fatalf("no catch clause in %q", code)
	}
	return found, source.Text()
}

func TestExitsOfReadsHowControlLeavesACatchBlock(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name         string
		code         string
		endReachable bool
		escapes      bool
		throws       []string
	}{
		{
			name:   "a rethrow on its own",
			code:   "function f() { try { g(); } catch (e) { throw e; } }",
			throws: []string{"throw e;"},
		},
		{
			name:   "a call, then a rethrow",
			code:   "function f() { try { g(); } catch (e) { cleanup(); throw e; } }",
			throws: []string{"throw e;"},
		},
		{
			name:         "a swallowing catch",
			code:         "function f() { try { g(); } catch (e) { log(e); } }",
			endReachable: true,
		},
		{
			name:         "an empty catch",
			code:         "function f() { try { g(); } catch { } }",
			endReachable: true,
		},
		{
			name:         "a rethrow on one branch",
			code:         "function f(x) { try { g(); } catch (e) { if (x) { throw e; } } }",
			endReachable: true,
			throws:       []string{"throw e;"},
		},
		{
			name:   "a throw on each branch",
			code:   "function f(x) { try { g(); } catch (e) { if (x) { throw e; } else { throw new Error('wrapped'); } } }",
			throws: []string{"throw e;", "throw new Error('wrapped');"},
		},
		{
			name:    "a return",
			code:    "function f() { try { g(); } catch (e) { return 1; } }",
			escapes: true,
		},
		{
			name:    "a break out to the loop around it",
			code:    "function f() { for (;;) { try { g(); } catch (e) { break; } } }",
			escapes: true,
		},
		{
			name:    "a continue out to the loop around it",
			code:    "function f() { for (;;) { try { g(); } catch (e) { if (h()) continue; throw e; } } }",
			escapes: true,
			throws:  []string{"throw e;"},
		},
		{
			name:    "a labelled continue out of a loop inside it",
			code:    "function f() { outer: for (;;) { try { g(); } catch (e) { for (;;) { continue outer; } } } }",
			escapes: true,
		},
		{
			name:   "a break to a loop inside it",
			code:   "function f() { try { g(); } catch (e) { for (;;) { break; } throw e; } }",
			throws: []string{"throw e;"},
		},
		{
			name:   "a throw caught by a try inside it",
			code:   "function f() { try { g(); } catch (e) { try { throw new Error('inner'); } catch { } throw e; } }",
			throws: []string{"throw e;"},
		},
		{
			name:   "a throw that passes through a finally inside it",
			code:   "function f() { try { g(); } catch (e) { try { throw new Error('inner'); } finally { k(); } } }",
			throws: []string{"throw new Error('inner');"},
		},
		{
			name:   "a throw inside a nested function",
			code:   "function f() { try { g(); } catch (e) { const later = () => { throw new Error('later'); }; throw e; } }",
			throws: []string{"throw e;"},
		},
		{
			name:    "a throw after a return, where nothing reaches it",
			code:    "function f() { try { g(); } catch (e) { return; throw e; } }",
			escapes: true,
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			block, text := firstCatchBlock(test, testCase.code)
			exits := ExitsOf(block)
			if exits.EndReachable != testCase.endReachable {
				test.Errorf("EndReachable = %v, want %v", exits.EndReachable, testCase.endReachable)
			}
			if exits.Escapes != testCase.escapes {
				test.Errorf("Escapes = %v, want %v", exits.Escapes, testCase.escapes)
			}
			throws := []string{}
			for _, throw := range exits.Throws {
				throws = append(throws, strings.TrimSpace(text[throw.Pos():throw.End()]))
			}
			if strings.Join(throws, " | ") != strings.Join(testCase.throws, " | ") {
				test.Errorf("Throws = %q, want %q", throws, testCase.throws)
			}
		})
	}
}
