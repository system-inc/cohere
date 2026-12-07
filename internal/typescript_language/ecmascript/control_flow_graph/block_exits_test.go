package control_flow_graph

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	ecmascripttext "github.com/system-inc/cohere/internal/text"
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
			exits := ExitsOf(block, nil)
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

// guardNarrowing closes the true edge of a test written `narrow(...)` and of every `case` clause, the false edge of
// one written `widen(...)`, and nothing else, so each case below reads which exits the paths past them reach.
func guardNarrowing(text string) Guard {
	return func(test *ast.Node, truth bool) bool {
		if test.Kind == ast.KindCaseClause {
			return truth
		}
		written := ecmascripttext.TrimWhitespace(text[test.Pos():test.End()])
		return truth && strings.HasPrefix(written, "narrow(") || !truth && strings.HasPrefix(written, "widen(")
	}
}

func TestExitsOfReadsOnlyThePathsAGuardLeavesOpen(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name         string
		code         string
		endReachable bool
		escapes      bool
		throws       []string
	}{
		{
			name:   "a guarded return, then a rethrow",
			code:   "function f() { try { g(); } catch (e) { if (narrow(e)) return; throw e; } }",
			throws: []string{"throw e;"},
		},
		{
			name:   "a test negated, whose truth is the else",
			code:   "function f() { try { g(); } catch (e) { if (!narrow(e)) throw e; return; } }",
			throws: []string{"throw e;"},
		},
		{
			name:   "a test whose falsity is the guarded edge",
			code:   "function f() { try { g(); } catch (e) { if (widen(e)) throw e; return; } }",
			throws: []string{"throw e;"},
		},
		{
			name:    "an unguarded test, so its return is an exit",
			code:    "function f() { try { g(); } catch (e) { if (other(e)) return; throw e; } }",
			escapes: true,
			throws:  []string{"throw e;"},
		},
		{
			name:   "a guarded test after another in an and",
			code:   "function f(a) { try { g(); } catch (e) { if (a && narrow(e)) return; throw e; } }",
			throws: []string{"throw e;"},
		},
		{
			name:   "a guarded test before another in an and",
			code:   "function f(a) { try { g(); } catch (e) { if (narrow(e) && a) return; throw e; } }",
			throws: []string{"throw e;"},
		},
		{
			name:    "a guarded test in an or, whose other operand leads past it",
			code:    "function f(a) { try { g(); } catch (e) { if (a || narrow(e)) return; throw e; } }",
			escapes: true,
			throws:  []string{"throw e;"},
		},
		{
			name:   "a guarded test that runs after other statements",
			code:   "function f() { try { g(); } catch (e) { log(e); if (narrow(e)) { log(e); return; } throw e; } }",
			throws: []string{"throw e;"},
		},
		{
			name:         "a guarded test with no rethrow after it",
			code:         "function f() { try { g(); } catch (e) { if (narrow(e)) return; } }",
			endReachable: true,
		},
		{
			name:   "a switch whose cases are guarded and whose default rethrows",
			code:   "function f() { try { g(); } catch (e) { switch (e.code) { case 'A': return; default: throw e; } } }",
			throws: []string{"throw e;"},
		},
		{
			name:   "a case that falls through into the default",
			code:   "function f() { try { g(); } catch (e) { switch (e.code) { case 'A': log(e); default: throw e; } } }",
			throws: []string{"throw e;"},
		},
		{
			name:         "a switch with no default, so no case matching runs off its end",
			code:         "function f() { try { g(); } catch (e) { switch (e.code) { case 'A': return; } } }",
			endReachable: true,
		},
		{
			name:   "a break out of a guarded case stays inside the block",
			code:   "function f() { try { g(); } catch (e) { switch (e.code) { case 'A': break; default: throw e; } } }",
			throws: []string{"throw e;"},
			// The break reaches the end of the switch, which is the end of the block, through the guarded case.
			endReachable: false,
		},
		{
			name:   "a throw of something else past a guarded test",
			code:   "function f() { try { g(); } catch (e) { if (narrow(e)) throw new Error('kept'); throw e; } }",
			throws: []string{"throw e;"},
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			block, text := firstCatchBlock(test, testCase.code)
			exits := ExitsOf(block, guardNarrowing(text))
			if exits.EndReachable != testCase.endReachable {
				test.Errorf("EndReachable = %v, want %v", exits.EndReachable, testCase.endReachable)
			}
			if exits.Escapes != testCase.escapes {
				test.Errorf("Escapes = %v, want %v", exits.Escapes, testCase.escapes)
			}
			throws := []string{}
			for _, throw := range exits.Throws {
				throws = append(throws, ecmascripttext.TrimWhitespace(text[throw.Pos():throw.End()]))
			}
			if strings.Join(throws, " | ") != strings.Join(testCase.throws, " | ") {
				test.Errorf("Throws = %q, want %q", throws, testCase.throws)
			}
		})
	}
}
