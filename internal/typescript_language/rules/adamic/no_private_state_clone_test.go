package adamic

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

/*
 * no-private-state-clone, proven sink by sink. Each sink's program makes every value the rule reports, a direct
 * instance, one nested in an object, one in an array, a subclass and a union with undefined, and beside them every
 * value it must leave alone, so the spans asserted are the reported ones and nothing else. The platform's sinks
 * come from lib's dom, and the packages' from fakes laid out as @cloudflare/workers-types and @types/node are, each
 * loaded through the tsconfig's `types` as a Base project loads them.
 */

// privateStateValues is the module of classes the fixtures clone: one with a private field, its subclass, one with
// public fields alone, and one whose `#` members are a method and an accessor.
const privateStateValues = `export class Stamp {
	readonly #at: number;
	constructor(at: number) {
		this.#at = at;
	}
	toJSON(): string {
		return String(this.#at);
	}
}
export class LabeledStamp extends Stamp {
	readonly label: string = 'start';
}
export class PublicStamp {
	readonly at: number;
	constructor(at: number) {
		this.at = at;
	}
}
export class MethodsOnly {
	readonly at: number = 1;
	#describe(): string {
		return String(this.at);
	}
	get #doubled(): number {
		return this.at * 2;
	}
	describe(): string {
		return this.#describe() + String(this.#doubled);
	}
}
export class Accessed {
	accessor #at: number = 1;
	read(): number {
		return this.#at;
	}
}
`

// privateStateCompiled is a class as a declaration file writes one with a private member: `#private`, whichever kind
// the member was.
const privateStateCompiled = `export declare class Compiled {
	#private;
	readonly label: string;
}
`

// privateStatePrelude opens each sink's Case.ts: the classes, and one value of each kind the rows hand a sink.
const privateStatePrelude = `import { Accessed, LabeledStamp, MethodsOnly, PublicStamp, Stamp } from './Values.ts';
declare const stamp: Stamp;
declare const labeled: LabeledStamp;
declare const maybe: Stamp | undefined;
declare const open: PublicStamp;
declare const methodsOnly: MethodsOnly;
declare const anything: any;
declare const something: unknown;
`

// privateStateReported are the values every sink is handed and reports.
var privateStateReported = []string{"stamp", "{ at: stamp }", "[stamp]", "labeled", "maybe"}

// privateStateClean are the values every sink is handed and leaves alone: public fields, `#` methods alone, a plain
// object, lib's Date, Map and Error, the value written as text first, and values the rule can't judge.
var privateStateClean = []string{
	"open", "methodsOnly", "{ at: 1, label: 'start' }", "new Date()", "new Map<string, number>()", "new Error('late')",
	"stamp.toJSON()", "JSON.stringify({ at: stamp })", "anything", "something",
}

// privateStateSinkCase is one sink: what its program declares, and its call around a value, with the span the rule
// reports for that value.
type privateStateSinkCase struct {
	// installed is the package the sink's program loads: "workers", "node", or "" for lib's dom alone.
	installed string
	setup     string
	call      func(value string) string
	span      func(value string) string
	id        string
}

// asIs is a sink's span when it reports the value itself.
func asIs(value string) string { return value }

// privateStateSinks are every sink the rule recognizes.
var privateStateSinks = map[string]privateStateSinkCase{
	"lib's structuredClone": {
		call: func(value string) string { return "structuredClone(" + value + ");" },
	},
	"lib's structuredClone through globalThis": {
		call: func(value string) string { return "globalThis.structuredClone(" + value + ");" },
	},
	"lib's WindowOrWorkerGlobalScope.structuredClone": {
		setup: "declare const scope: WindowOrWorkerGlobalScope;\n",
		call:  func(value string) string { return "scope.structuredClone(" + value + ");" },
	},
	"lib's Worker.postMessage": {
		setup: "declare const worker: Worker;\n",
		call:  func(value string) string { return "worker.postMessage(" + value + ");" },
	},
	"lib's MessagePort.postMessage": {
		setup: "const channel = new MessageChannel();\n",
		call:  func(value string) string { return "channel.port1.postMessage(" + value + ");" },
	},
	"lib's BroadcastChannel.postMessage": {
		setup: "const broadcast = new BroadcastChannel('stamps');\n",
		call:  func(value string) string { return "broadcast.postMessage(" + value + ");" },
	},
	"lib's Window.postMessage": {
		setup: "declare const frame: Window;\n",
		call:  func(value string) string { return "frame.postMessage(" + value + ", '*');" },
	},
	"lib's global postMessage": {
		call: func(value string) string { return "postMessage(" + value + ", '*');" },
	},
	"lib's IDBObjectStore.put": {
		setup: "declare const store: IDBObjectStore;\n",
		call:  func(value string) string { return "store.put(" + value + ");" },
	},
	"lib's IDBObjectStore.add": {
		setup: "declare const store: IDBObjectStore;\n",
		call:  func(value string) string { return "store.add(" + value + ", 'key');" },
	},
	"workers-types' structuredClone": {
		installed: "workers",
		call:      func(value string) string { return "structuredClone(" + value + ");" },
	},
	"workers-types' MessagePort.postMessage": {
		installed: "workers",
		setup:     "declare const port: MessagePort;\n",
		call:      func(value string) string { return "port.postMessage(" + value + ");" },
	},
	"DurableObjectStorage.put by key": {
		installed: "workers",
		setup:     "declare const storage: DurableObjectStorage;\n",
		call:      func(value string) string { return "void storage.put('key', " + value + ");" },
	},
	"DurableObjectStorage.put by entries": {
		installed: "workers",
		setup:     "declare const storage: DurableObjectStorage;\n",
		call:      func(value string) string { return "void storage.put({ entry: " + value + " });" },
		span:      func(value string) string { return "{ entry: " + value + " }" },
	},
	"DurableObjectTransaction.put": {
		installed: "workers",
		setup:     "declare const transaction: DurableObjectTransaction;\n",
		call:      func(value string) string { return "void transaction.put('key', " + value + ");" },
	},
	"Queue.send": {
		installed: "workers",
		setup:     "declare const queue: Queue;\n",
		call:      func(value string) string { return "void queue.send(" + value + ");" },
		id:        "privateStateQueue",
	},
	"Queue.sendBatch": {
		installed: "workers",
		setup:     "declare const queue: Queue;\n",
		call:      func(value string) string { return "void queue.sendBatch([{ body: " + value + " }]);" },
		span:      func(value string) string { return "[{ body: " + value + " }]" },
		id:        "privateStateQueue",
	},
	"node's global structuredClone": {
		installed: "node",
		call:      func(value string) string { return "structuredClone(" + value + ");" },
	},
	"node's worker_threads Worker.postMessage": {
		installed: "node",
		setup:     "import { Worker } from 'node:worker_threads';\nconst worker = new Worker('./Work.js');\n",
		call:      func(value string) string { return "worker.postMessage(" + value + ");" },
	},
	"node's worker_threads MessagePort.postMessage": {
		installed: "node",
		setup:     "import { MessageChannel } from 'worker_threads';\nconst channel = new MessageChannel();\n",
		call:      func(value string) string { return "channel.port1.postMessage(" + value + ");" },
	},
	"node's worker_threads BroadcastChannel.postMessage": {
		installed: "node",
		setup: "import { BroadcastChannel } from 'node:worker_threads';\n" +
			"const broadcast = new BroadcastChannel('stamps');\n",
		call: func(value string) string { return "broadcast.postMessage(" + value + ");" },
	},
}

// privateStateConfiguration is the fixture's tsconfig: lib and the global types each sink's program loads, as
// Nexus's Cloudflare configuration names them.
func privateStateConfiguration(library string, types string) string {
	return `{
	"compilerOptions": {
		"strict": true,
		"target": "es2024",
		"module": "nodenext",
		"moduleDetection": "force",
		"allowImportingTsExtensions": true,
		"noEmit": true,
		"lib": [` + library + `],
		"types": [` + types + `]
	},
	"include": ["**/*.ts"]
}`
}

// privateStateWorkersTypes is a fake @cloudflare/workers-types, a global script as the package's index.d.ts is, with
// its sinks declared as 5.20261214.1 declares them.
const privateStateWorkersTypes = `interface StructuredSerializeOptions {
	transfer?: any[];
}
declare function structuredClone<T>(value: T, options?: StructuredSerializeOptions): T;
declare abstract class MessagePort {
	postMessage(data?: any, options?: any[]): void;
}
interface DurableObjectPutOptions {
	allowConcurrency?: boolean;
}
interface DurableObjectTransaction {
	put<T>(key: string, value: T, options?: DurableObjectPutOptions): Promise<void>;
	put<T>(entries: Record<string, T>, options?: DurableObjectPutOptions): Promise<void>;
}
interface DurableObjectStorage {
	put<T>(key: string, value: T, options?: DurableObjectPutOptions): Promise<void>;
	put<T>(entries: Record<string, T>, options?: DurableObjectPutOptions): Promise<void>;
	transaction<T>(closure: (txn: DurableObjectTransaction) => Promise<T>): Promise<T>;
}
type QueueContentType = "text" | "bytes" | "json" | "v8";
interface QueueSendOptions {
	contentType?: QueueContentType;
	delaySeconds?: number;
}
interface QueueSendBatchOptions {
	delaySeconds?: number;
}
interface MessageSendRequest<Body = unknown> {
	body: Body;
	contentType?: QueueContentType;
	delaySeconds?: number;
}
interface Queue<Body = unknown> {
	send(message: Body, options?: QueueSendOptions): Promise<void>;
	sendBatch(messages: Iterable<MessageSendRequest<Body>>, options?: QueueSendBatchOptions): Promise<void>;
}
`

// privateStateOtherQueues is another package declaring workers-types' names, a Queue whose `send` and a storage whose
// `put` are its own.
const privateStateOtherQueues = `export interface Queue {
	send(message: unknown): void;
}
export interface DurableObjectStorage {
	put(key: string, value: unknown): void;
}
`

// privateStateNodeTypes is a fake @types/node: worker_threads under both its module names, and the global
// structuredClone a module's `declare global` adds, as 26.6.12 declares them.
var privateStateNodeTypes = map[string]string{
	"node_modules/@types/node/package.json": `{ "name": "@types/node", "version": "26.6.12", "types": "index.d.ts" }`,
	"node_modules/@types/node/index.d.ts": `/// <reference path="worker_threads.d.ts" />
/// <reference path="web-globals/messaging.d.ts" />
`,
	"node_modules/@types/node/worker_threads.d.ts": `declare module "node:worker_threads" {
	interface StructuredSerializeOptions {
		transfer?: unknown[];
	}
	class Worker {
		constructor(filename: string);
		postMessage(value: any, transferList?: readonly unknown[]): void;
	}
	interface MessagePort {
		postMessage(message: any, transfer: unknown[]): void;
		postMessage(message: any, options?: StructuredSerializeOptions): void;
	}
	var MessagePort: { prototype: MessagePort; new (): MessagePort };
	interface MessageChannel {
		readonly port1: MessagePort;
		readonly port2: MessagePort;
	}
	var MessageChannel: { prototype: MessageChannel; new (): MessageChannel };
	interface BroadcastChannel {
		readonly name: string;
		postMessage(message: any): void;
	}
	var BroadcastChannel: { prototype: BroadcastChannel; new (name: string): BroadcastChannel };
}
declare module "worker_threads" {
	export * from "node:worker_threads";
}
`,
	"node_modules/@types/node/web-globals/messaging.d.ts": `export {};
import * as worker_threads from "node:worker_threads";
declare global {
	function structuredClone<T = any>(value: T, options?: worker_threads.StructuredSerializeOptions): T;
}
`,
}

// writePrivateStateSupport writes the tsconfig, and the package a sink of packageName comes from.
func writePrivateStateSupport(test *testing.T, packageName string) func(directory string) {
	files := map[string]string{"package.json": `{ "type": "module" }`}
	switch packageName {
	case "workers":
		files["tsconfig.json"] = privateStateConfiguration(`"es2024"`, `"@cloudflare/workers-types"`)
		files["node_modules/@cloudflare/workers-types/package.json"] =
			`{ "name": "@cloudflare/workers-types", "version": "5.20261214.1", "types": "index.d.ts" }`
		files["node_modules/@cloudflare/workers-types/index.d.ts"] = privateStateWorkersTypes
		files["node_modules/other-queues/package.json"] =
			`{ "name": "other-queues", "version": "1.0.0", "type": "module", "types": "index.d.ts" }`
		files["node_modules/other-queues/index.d.ts"] = privateStateOtherQueues
	case "node":
		files["tsconfig.json"] = privateStateConfiguration(`"es2024"`, `"node"`)
		for name, contents := range privateStateNodeTypes {
			files[name] = contents
		}
	default:
		files["tsconfig.json"] = privateStateConfiguration(`"es2024", "dom"`, ``)
	}
	return func(directory string) {
		for name, contents := range files {
			path := filepath.Join(directory, name)
			if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
				test.Fatal(createDirectoryError)
			}
			if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
				test.Fatal(writeError)
			}
		}
	}
}

// runPrivateStateClone runs the rule over Case.ts beside Values.ts, with the sink's package installed.
func runPrivateStateClone(test *testing.T, packageName string, source string) rule_testing.Result {
	test.Helper()
	return rule_testing.RunTypedFilesWithSetup(test, NoPrivateStateClone,
		map[string]string{"Case.ts": source, "Values.ts": privateStateValues, "Compiled.d.ts": privateStateCompiled},
		"Case.ts",
		writePrivateStateSupport(test, packageName))
}

// TestPrivateStateCloneReportsEverySinkAndNothingElse: each sink, handed each value the rule reports and each it
// leaves alone, reports exactly the five.
func TestPrivateStateCloneReportsEverySinkAndNothingElse(test *testing.T) {
	test.Parallel()
	for name, sink := range privateStateSinks {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			span := sink.span
			if span == nil {
				span = asIs
			}
			id := sink.id
			if id == "" {
				id = "privateStateClone"
			}
			var source strings.Builder
			source.WriteString(privateStatePrelude + sink.setup)
			want := make([]string, 0, len(privateStateReported))
			for _, value := range privateStateReported {
				source.WriteString(sink.call(value) + "\n")
				want = append(want, span(value))
			}
			for _, value := range privateStateClean {
				source.WriteString(sink.call(value) + "\n")
			}
			result := runPrivateStateClone(test, sink.installed, source.String())
			expectSpans(test, source.String(), result, want...)
			rule_testing.ExpectFindings(test, result, repeated(id, len(want))...)
		})
	}
}

// TestPrivateStateCloneReachesEveryDepth: a private-field class held through each step of the walk, a property of a
// property, a tuple, a union member, an intersection, a record's value, a type parameter's constraint, a Map's key
// and value, a Set's member and a promise's value, and the message naming the class and the sink.
func TestPrivateStateCloneReachesEveryDepth(test *testing.T) {
	test.Parallel()
	source := privateStatePrelude + `declare const deep: { outer: { inner: { at: Stamp } } };
declare const pair: [string, Stamp];
declare const either: string | { at: LabeledStamp };
declare const both: Stamp & { label: string };
declare const record: Record<string, Stamp>;
declare const byStamp: Map<Stamp, string>;
declare const toStamp: ReadonlyMap<string, Stamp>;
declare const stamps: Set<Stamp>;
declare const later: Promise<Stamp>;
declare const settled: PromiseFulfilledResult<Stamp>;
declare const partial: Partial<{ at: Stamp }>;
declare const compiled: import('./Compiled.js').Compiled;
export function cloned<Value extends Stamp>(value: Value): Value {
	return structuredClone(value);
}
structuredClone(settled);
structuredClone(partial);
structuredClone(new Accessed());
structuredClone(compiled);
structuredClone(deep);
structuredClone(pair);
structuredClone(either);
structuredClone(both);
structuredClone(record);
structuredClone(byStamp);
structuredClone(toStamp);
structuredClone(stamps);
structuredClone(later);
`
	result := runPrivateStateClone(test, "", source)
	expectSpans(test, source, result, "value", "deep", "pair", "either", "both", "record", "byStamp", "toStamp",
		"stamps", "later", "settled", "partial", "new Accessed()", "compiled")
	rule_testing.ExpectFindings(test, result, repeated("privateStateClone", 14)...)
	for _, diagnostic := range result.Diagnostics {
		if !strings.Contains(diagnostic.Message.Description, "structuredClone copies it") {
			test.Errorf("message %q names no sink", diagnostic.Message.Description)
		}
	}
}

// TestPrivateStateCloneLeavesWhatAClonePassesOver: a class's getter and method returning a private-field class, a
// function, a class constructor, and a property the program merges into lib's Date, which a Date's clone leaves
// behind, hold nothing a clone copies.
func TestPrivateStateCloneLeavesWhatAClonePassesOver(test *testing.T) {
	test.Parallel()
	source := privateStatePrelude + `declare global {
	interface Date {
		readonly stamp?: Stamp;
	}
}
structuredClone(new Date());
class Lazy {
	readonly label: string = 'lazy';
	get stamp(): Stamp {
		return new Stamp(1);
	}
	make(): Stamp {
		return new Stamp(2);
	}
}
declare const lazy: Lazy;
declare const make: () => Stamp;
structuredClone(lazy);
structuredClone(make);
structuredClone(Stamp);
`
	rule_testing.ExpectClean(test, runPrivateStateClone(test, "", source))
}

// TestPrivateStateCloneNamesTheClassAndTheSink: the message says which class, and through which sink.
func TestPrivateStateCloneNamesTheClassAndTheSink(test *testing.T) {
	test.Parallel()
	source := privateStatePrelude + "structuredClone({ at: labeled });\n"
	result := runPrivateStateClone(test, "", source)
	rule_testing.ExpectFindings(test, result, "privateStateClone")
	if len(result.Diagnostics) == 1 {
		description := result.Diagnostics[0].Message.Description
		if !strings.Contains(description, "'LabeledStamp'") ||
			!strings.Contains(description, "structuredClone copies") {
			test.Errorf("message %q", description)
		}
	}
}

// TestPrivateStateCloneReadsAQueueContentTypeOnlyAsALiteral: a send naming `'json'` or `'text'` as a literal, or a
// batch whose every message does, is a text body and clean. Any other content type, options the rule can't read, and
// a batch with one v8 message are reported.
func TestPrivateStateCloneReadsAQueueContentTypeOnlyAsALiteral(test *testing.T) {
	test.Parallel()
	source := privateStatePrelude + `declare const queue: Queue<unknown>;
declare const options: QueueSendOptions;
declare const contentType: QueueContentType;
const widened = { contentType: 'json' };
void queue.send(stamp, { contentType: 'json' });
void queue.send(stamp, { contentType: 'text', delaySeconds: 5 });
void queue.send({ at: stamp }, { contentType: 'json' } as const);
void queue.sendBatch([{ body: stamp, contentType: 'json' }, { body: labeled, contentType: 'text' }]);
void queue.sendBatch([stamp].map((body) => ({ body, contentType: 'json' as const })));
void queue.send(open);
void queue.send(stamp, { contentType: 'v8' });
void queue.send(maybe, { contentType: 'bytes' });
void queue.send(labeled, options);
void queue.send([stamp], { contentType });
void queue.send({ at: stamp }, { delaySeconds: 5 });
void queue.send(stamp, widened as QueueSendOptions);
void queue.sendBatch([{ body: stamp, contentType: 'json' }, { body: labeled }]);
void queue.sendBatch(new Set([{ body: stamp, contentType: 'json' as const }]));
`
	result := runPrivateStateClone(test, "workers", source)
	expectSpans(test, source, result, "stamp", "maybe", "labeled", "[stamp]", "{ at: stamp }", "stamp",
		"[{ body: stamp, contentType: 'json' }, { body: labeled }]",
		"new Set([{ body: stamp, contentType: 'json' as const }])")
	rule_testing.ExpectFindings(test, result, repeated("privateStateQueue", 8)...)
}

// TestPrivateStateCloneKnowsASinkByItsDeclaration: a program's own function named structuredClone, its class with a
// put, a send and a postMessage, an interface of its own named Queue, and another package's Queue and storage, are no
// sinks.
func TestPrivateStateCloneKnowsASinkByItsDeclaration(test *testing.T) {
	test.Parallel()
	source := privateStatePrelude + `import type { DurableObjectStorage as OtherStorage } from 'other-queues';
import type { Queue as OtherQueue } from 'other-queues';
declare const otherQueue: OtherQueue;
declare const otherStorage: OtherStorage;
otherQueue.send(stamp);
otherStorage.put('key', stamp);
function structuredClone<Value>(value: Value): Value {
	return value;
}
class Shelf {
	readonly held: unknown[] = [];
	put(value: unknown): void {
		this.held.push(value);
	}
	add(value: unknown, key: string): void {
		this.held.push(value, key);
	}
	send(value: unknown): void {
		this.held.push(value);
	}
	postMessage(value: unknown): void {
		this.held.push(value);
	}
}
interface Queue {
	send(message: unknown): void;
}
declare const queue: Queue;
const shelf = new Shelf();
structuredClone(stamp);
shelf.put(stamp);
shelf.add(stamp, 'key');
shelf.send(stamp);
shelf.postMessage(stamp);
queue.send(stamp);
`
	rule_testing.ExpectClean(test, runPrivateStateClone(test, "workers", source))
}

// TestPrivateStateCloneWalksAChainAndStopsAtItsDepth: a type holding itself is walked once around, a class held
// through it is found, and one held past privateStateWalkDepth is left alone, a gap the rule's doc names. The buried
// class is cloned in a program of its own, since an answer the walk already holds for a type is kept at any depth.
func TestPrivateStateCloneWalksAChainAndStopsAtItsDepth(test *testing.T) {
	test.Parallel()
	source := privateStatePrelude + `interface Chain {
	readonly next?: Chain;
	readonly stamp: Stamp;
}
interface Loop {
	readonly next?: Loop;
	readonly at: number;
}
declare const chain: Chain;
declare const loop: Loop;
structuredClone(chain);
structuredClone(loop);
`
	result := runPrivateStateClone(test, "", source)
	expectSpans(test, source, result, "chain")
	rule_testing.ExpectFindings(test, result, "privateStateClone")

	buried := privateStatePrelude + "declare const buried: " + strings.Repeat("{ inner: ", privateStateWalkDepth+1) +
		"Stamp" + strings.Repeat(" }", privateStateWalkDepth+1) + ";\nstructuredClone(buried);\n"
	rule_testing.ExpectClean(test, runPrivateStateClone(test, "", buried))
}

// TestPrivateStateCloneStaysCleanOnAdamicsPrograms: Adamic 0.1 compiles all ten.
func TestPrivateStateCloneStaysCleanOnAdamicsPrograms(test *testing.T) {
	test.Parallel()
	expectProgramsClean(test, NoPrivateStateClone)
}
