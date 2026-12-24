package core

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// calledBackAmbient declares objects that take a function and may call it from another of their methods.
const calledBackAmbient = `interface Deck { size: number; onFull(run: () => void): void; load(card: number): boolean }
declare const deck: Deck;
declare const spare: Deck;
declare const process: { on(event: string, handler: () => void): void };
declare function onFull(run: () => void): void;
declare function work(...values: unknown[]): void;
declare const cards: number[];
`

// A flag cleared in a function an object was handed is changed by a loop that calls that object (#d9pafdf). ESLint
// reports each of these. The rows that fire are the ones where nothing in the loop can run the function.
func TestNoUnmodifiedLoopConditionSeesAWriterTheLoopsObjectCallsBack(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name   string
		source string
		fires  bool
	}{
		{"an arrow function handed to a method", `
let isFull = false;
deck.onFull(() => { isFull = true; });
while(!isFull) { deck.load(1); }`, false},
		{"a function handed by its name", `
let isFull = false;
function stop(): void { isFull = true; }
deck.onFull(stop);
while(!isFull) { deck.load(1); }`, false},
		{"an arrow function handed by its name", `
let isFull = false;
const stop = () => { isFull = true; };
deck.onFull(stop);
while(!isFull) { deck.load(1); }`, false},
		{"a write one function further in", `
let isFull = false;
deck.onFull(() => { cards.forEach(() => { isFull = true; }); });
while(!isFull) { deck.load(1); }`, false},
		{"handed over around the loop's function", `
let isFull = false;
deck.onFull(() => { isFull = true; });
function fill(): void { while(!isFull) { deck.load(1); } }`, false},
		{"a field of this", `
class Dealer {
    deck = deck;
    fill(): void {
        let isFull = false;
        this.deck.onFull(() => { isFull = true; });
        while(!isFull) { this.deck.load(1); }
    }
}`, false},
		{"called in a callback in the loop", `
let isFull = false;
deck.onFull(() => { isFull = true; });
while(!isFull) { cards.forEach((card) => deck.load(card)); }`, false},
		{"called in the condition", `
let isFull = false;
deck.onFull(() => { isFull = true; });
while(!isFull && deck.load(1)) { work(); }`, false},

		{"a signal beside a loop that never waits", `
let isRunning = true;
process.on('SIGINT', () => { isRunning = false; });
while(isRunning) { work(); }`, true},
		{"another object's method called", `
let isFull = false;
deck.onFull(() => { isFull = true; });
while(!isFull) { spare.load(1); }`, true},
		{"another object of the same name", `
let isFull = false;
deck.onFull(() => { isFull = true; });
{
    const deck = spare;
    while(!isFull) { deck.load(1); }
}`, true},
		{"the object's field read", `
let isFull = false;
deck.onFull(() => { isFull = true; });
while(!isFull) { work(deck.size); }`, true},
		{"the method called in a for initializer", `
let isFull = false;
deck.onFull(() => { isFull = true; });
for(deck.load(1); !isFull;) { work(); }`, true},
		{"handed over after the loop", `
let isFull = false;
while(!isFull) { deck.load(1); }
deck.onFull(() => { isFull = true; });`, true},
		{"handed over in a function that may never run", `
let isFull = false;
function listen(): void { deck.onFull(() => { isFull = true; }); }
while(!isFull) { deck.load(1); }`, true},
		{"handed to a function and not to the object", `
let isFull = false;
onFull(() => { isFull = true; });
while(!isFull) { deck.load(1); }`, true},
		{"never handed over", `
let isFull = false;
const stop = () => { isFull = true; };
while(!isFull) { deck.load(1); }`, true},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			const fileName = "source/Dealer.ts"
			result := rule_testing.RunTypedFiles(test, NoUnmodifiedLoopCondition, map[string]string{
				fileName:              testCase.source,
				"source/ambient.d.ts": calledBackAmbient,
			}, fileName)
			if testCase.fires {
				rule_testing.ExpectFindings(test, result, "loopConditionNotModified")
			} else {
				rule_testing.ExpectClean(test, result)
			}
		})
	}
}
