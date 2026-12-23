package adamic

import "testing"

// callersSignature is a value class, its init, whose optional members people leave out, and a function that takes
// either. METHOD is where the class's own method goes, or nothing.
func callersSignature(method string) string {
	return `
interface MoneyInit { amount: number; currency?: string; note?: string }
class Money {
	amount: number; currency?: string; note?: string;
	constructor(init: MoneyInit) {
		this.amount = init.amount;
		if (init.currency !== undefined) this.currency = init.currency;
		if (init.note !== undefined) this.note = init.note;
	}
` + method + `}
function toMoney(value: Money | MoneyInit): Money { return value instanceof Money ? value : new Money(value); }
function label(money: Money): string {
	return (money.currency ?? 'usd').toUpperCase() + ' ' + money.amount.toFixed(2) + (money.note === undefined ? '' : ' ' + money.note.trim());
}
`
}

// ordinaryCallers were written before any of them was run.
var ordinaryCallers = []struct{ name, text string }{
	{"01 a form's values", `
const form = new URLSearchParams('amount=12&currency=eur');
const values = { amount: Number(form.get('amount')), currency: form.get('currency') ?? 'usd' };
console.log('->', label(toMoney(values)));
`},
	{"02 a row parsed from a query", `
interface OrderRow { id: string; amount: number; created: string }
const rows = JSON.parse('[{"id":"a","amount":12,"created":"2026-01-01"}]') as OrderRow[];
for (const row of rows) console.log('->', label(toMoney(row)));
`},
	{"03 a part of a config object", `
const config = { shipping: { amount: 5 }, retries: 3 };
console.log('->', label(toMoney(config.shipping)));
`},
	{"04 another function's result", `
function total(items: { price: number }[]): { amount: number } { return { amount: items.reduce((sum, item) => sum + item.price, 0) }; }
console.log('->', label(toMoney(total([{ price: 1 }, { price: 2 }]))));
`},
	{"05 a literal", `
console.log('->', label(toMoney({ amount: 5 })));
`},
	{"06 a spread of defaults", `
const defaults = { currency: 'gbp' };
const amount = 7;
console.log('->', label(toMoney({ ...defaults, amount })));
`},
	{"07 a class of their own", `
class LineItem { name = 'tea'; amount = 3; quantity = 2; }
const item = new LineItem();
console.log('->', label(toMoney(item)));
`},
	{"08 the class itself", `
const price = new Money({ amount: 9, currency: 'usd' });
console.log('->', label(toMoney(price)));
`},
	{"09 a list mapped twice", `
const amounts = [1, 2].map((amount) => ({ amount }));
console.log('->', amounts.map((each) => label(toMoney(each))).join());
`},
	{"10 a response with the same optional member", `
interface PriceResponse { amount: number; currency?: string }
const response = JSON.parse('{"amount":4,"currency":"eur"}') as PriceResponse;
console.log('->', label(toMoney(response)));
`},
}

func ordinaryCallersOf(method string) []severityProgram {
	programs := []severityProgram{severityControl}
	for _, caller := range ordinaryCallers {
		programs = append(programs, severityProgram{name: caller.name, node: true,
			text: callersSignature(method) + caller.text})
	}
	return programs
}

// TestZzCallersFields is the callers of a class of fields alone.
func TestZzCallersFields(test *testing.T) { runSeverity(test, ordinaryCallersOf("")) }

// TestZzCallersMethod is the same callers of the class with one method.
func TestZzCallersMethod(test *testing.T) {
	runSeverity(test, ordinaryCallersOf("\tplus(other: Money): Money { return new Money({ ...this, amount: this.amount + other.amount }); }\n"))
}
