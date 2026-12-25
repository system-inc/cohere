package caught_promise_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/caught_promise"
)

// nothingToTellProbe reports whether what is handed to judge has nothing to tell.
var nothingToTellProbe = rule.Rule[rule.NoOptions]{
	Name:             "test-nothing-to-tell",
	NeedsTypeChecker: true,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{ast.KindCallExpression: func(node *ast.Node) {
			if !ast.IsIdentifier(node.Expression()) || node.Expression().Text() != "judge" {
				return
			}
			messageId := "Tells"
			if caught_promise.HasNothingToTell(ruleContext, node.Arguments()[0]) {
				messageId = "Nothing"
			}
			ruleContext.ReportNode(node, rule.Message{Id: messageId, Description: messageId})
		}}
	},
}

// replyLibrary is a package's types. A server's reply hands itself back for more to be said to it, as Node's does.
const replyLibrary = `export interface Reply {
	end(text: string): this;
	status(code: number): this;
	copy(text: string): { text: string };
	write(text: string): boolean;
	json(): Promise<any>;
}
export declare const reply: Reply;
export declare const both: Reply & { asked: { path: string } };
export declare function make(): Reply;
`

// replyDeclared is what the rows of what a library hands back read.
const replyDeclared = `import { both, make, Reply, reply } from './library';
declare const ready: boolean;
declare const text: string;
declare const names: string[];
declare const table: Record<string, string>;
`

// TestWhatAFunctionHasToTell: a function that catches everything itself may still answer how it went, and that answer
// is lost where nothing waits for it.
func TestWhatAFunctionHasToTell(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source string
		want   string
	}{
		"nothing":              {`declare function save(): Promise<void>; judge(save);`, "Nothing"},
		"undefined":            {`declare function save(): Promise<undefined>; judge(save);`, "Nothing"},
		"nothing, or no wait":  {`declare function save(): void | Promise<void>; judge(save);`, "Nothing"},
		"an async arrow's":     {`declare function show(): void; judge(async () => { show(); });`, "Nothing"},
		"whether it went well": {`declare function save(): Promise<boolean>; judge(save);`, "Tells"},
		"an answer or nothing": {`declare function save(): Promise<string | void>; judge(save);`, "Tells"},
		"null":                 {`declare function save(): Promise<null>; judge(save);`, "Tells"},
		"any":                  {`declare function save(): Promise<any>; judge(save);`, "Tells"},
		"unknown":              {`declare function save(): Promise<unknown>; judge(save);`, "Tells"},
		"one of two ways": {
			`declare function save(): Promise<void>; declare function save(name: string): Promise<boolean>; judge(save);`,
			"Tells",
		},
		"no function": {`judge('save');`, "Tells"},

		"the null of its catch": {
			`declare function save(): Promise<void>; judge(() => save().catch(() => null));`, "Nothing",
		},
		"the null of its catch, and why": {
			`declare function save(): Promise<void>; judge(() => save().catch(() => null /* tried again */));`,
			"Nothing",
		},
		"the null of a catch in what it calls": {
			`declare function save(): Promise<void>;
const tick = () => save().catch(() => null); judge(() => tick().finally(() => {}));`, "Nothing",
		},
		"a null beside its catch": {
			`declare function find(): Promise<null>; judge(() => find().catch(() => null));`, "Tells",
		},
		"an answer beside its catch": {
			`declare function load(): Promise<string>; judge(() => load().catch(() => null));`, "Tells",
		},
		"the null of a catch that does something": {
			`declare function save(): Promise<void>; declare function show(text: unknown): void;
judge(() => save().catch((error) => { show(error); return null; }));`, "Tells",
		},
		"a null out of a try": {
			`declare function save(): Promise<void>; judge(async () => { try { await save(); } catch { return null; } });`,
			"Tells",
		},

		// What a library's method hands back, where the library is a declaration file.
		"the response of an end": {
			replyDeclared + `judge(async () => { return reply.end('done'); });`, "Nothing",
		},
		"the response, short": {
			replyDeclared + `judge(async () => reply.end('done'));`, "Nothing",
		},
		"the response, in brackets": {
			replyDeclared + `judge(async () => { return (reply.end('done')); });`, "Nothing",
		},
		"the response of a chain": {
			replyDeclared + `judge(async () => { return reply.status(404).end('none'); });`, "Nothing",
		},
		"the response of two put together": {
			replyDeclared + `judge(async () => { return both.end('done'); });`, "Nothing",
		},
		"the response, or nothing": {
			replyDeclared + `judge(async () => {
	if (ready) return;
	if (names[0]) return void 0;
	return reply.end('done');
});`,
			"Nothing",
		},
		"the response, by name": {
			replyDeclared + `async function answer() { return reply.end('done'); } judge(answer);`, "Nothing",
		},
		"the response, by a constant": {
			replyDeclared + `const answer = async () => { return reply.end('done'); }; judge(answer);`, "Nothing",
		},
		"the response, and an answer in a function there": {
			replyDeclared + `judge(async () => {
	const all = names.map((name) => { return name.trim(); });
	return reply.end(all[0]);
});`,
			"Nothing",
		},
		"the response, or an answer": {
			replyDeclared + `judge(async () => { if (ready) return false; return reply.end('done'); });`, "Tells",
		},
		"the response, or null": {
			replyDeclared + `judge(async () => { if (ready) return null; return reply.end('done'); });`, "Tells",
		},
		"the response, promised": {
			replyDeclared + `judge(async (): Promise<Reply> => { return reply.end('done'); });`, "Tells",
		},
		"the response, promised by a constant": {
			replyDeclared + `const answer: () => Promise<Reply> = async () => { return reply.end('done'); };
judge(answer);`,
			"Tells",
		},
		"the response itself": {
			replyDeclared + `judge(async () => { return reply; });`, "Tells",
		},
		"another object of a library's": {
			replyDeclared + `judge(async () => { return reply.copy('done'); });`, "Tells",
		},
		"whether it was sent": {
			replyDeclared + `judge(async () => { return reply.write('done'); });`, "Tells",
		},
		"a library's promise": {
			replyDeclared + `judge(async () => { return reply.json(); });`, "Tells",
		},
		"a library's promise of what it holds": {
			replyDeclared + `declare const sending: Promise<string>;
judge(async () => { return sending.finally(() => {}); });`,
			"Tells",
		},
		"any of a library's": {
			replyDeclared + `declare const anyReply: any;
judge(async () => { return anyReply.end('done'); });`, "Tells",
		},
		"a library's function by itself": {
			replyDeclared + `judge(async () => { return make(); });`, "Tells",
		},
		"the object of ours": {
			replyDeclared + `class Order { pay(): this { return this; } } const order = new Order();
judge(async () => { return order.pay(); });`, "Tells",
		},
		"a text made of a text": {
			replyDeclared + `judge(async () => { return text.trim(); });`, "Tells",
		},
		"a list made of a list": {
			replyDeclared + `judge(async () => { return names.concat('a'); });`, "Tells",
		},
		"a table's values": {
			replyDeclared + `judge(async () => { return Object.values(table); });`, "Tells",
		},
		"a table's entries": {
			replyDeclared + `judge(async () => { return Object.entries(table); });`, "Tells",
		},
		"a function with no body": {
			`declare function answer(): Promise<string>; judge(answer);`, "Tells",
		},
		"a null out of a try with such a catch in it": {
			`declare function save(): Promise<void>;
judge(async () => { try { void save().catch(() => null /* tried again */); } catch { return null; } });`, "Tells",
		},
		"the null of its catch, and something gets out": {
			`declare function save(): Promise<void>; declare function fail(): never;
judge(() => save().catch(() => null).finally(() => fail()));`, "Tells",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, nothingToTellProbe, map[string]string{
				"file.ts":      row.source + "\ndeclare function judge(given: unknown): void;\n",
				"library.d.ts": replyLibrary,
			}, "file.ts")
			rule_testing.ExpectFindings(test, result, row.want)
		})
	}
}
