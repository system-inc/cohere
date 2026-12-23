package adamic

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// severityHuntConfiguration is an ordinary application's compiler options.
const severityHuntConfiguration = `{ "compilerOptions": { "strict": true, "noEmit": true, "skipLibCheck": true,
	"module": "preserve", "moduleResolution": "bundler", "target": "es2024", "lib": ["es2024", "dom", "dom.iterable"],
	"types": [] }, "include": ["**/*.ts"] }`

// severityProgram is one small program. A control must report whatever nominal-class is set to. One with fails set ends
// by reading what its report says is hidden, and is run in Node.
type severityProgram struct {
	name    string
	control bool
	node    bool
	text    string
}

// severityGuards is every rule these ask about at an error, nominal-class as classes says.
func severityGuards(classes rule_testing.GuardSetting) rule_testing.Guards {
	guards := rule_testing.Guards{NoUnsafeReturnForHunt: rule_testing.GuardOnEverywhere}
	for _, name := range []string{
		NoOptionalWidening.Name, NoHiddenKeyWrite.Name, InvariantMutable.Name, NominalClass.Name, SingleSpread.Name,
		NoTypePredicate.Name, NoIndexedAccessWrite.Name,
	} {
		guards[name] = rule_testing.GuardOnEverywhere
	}
	guards[NominalClass.Name] = classes
	return guards
}

// NoUnsafeReturnForHunt is typescript-eslint's rule no-indexed-access-write leans on.
const NoUnsafeReturnForHunt = "@typescript-eslint/no-unsafe-return"

// logRule logs what one rule says of a program under one setting of nominal-class.
func logRule[Options any](
	test *testing.T, subject rule.Rule[Options], files map[string]string, settingName string,
	classes rule_testing.GuardSetting,
) int {
	test.Helper()
	result := rule_testing.RunTypedFilesGuarded(test, subject, files, "Case.ts", rule.Given[Options]{},
		severityGuards(classes))
	text := rule_testing.FixtureText(files["Case.ts"])
	for _, diagnostic := range result.Diagnostics {
		test.Logf("SAYS %s | %s | %s | `%s` | %.330s", settingName, strings.TrimPrefix(subject.Name, "adamic/"),
			diagnostic.Message.Id, text[diagnostic.Range.Pos():diagnostic.Range.End()], diagnostic.Message.Description)
	}
	return len(result.Diagnostics)
}

func runSeverity(test *testing.T, programs []severityProgram) {
	test.Helper()
	for _, each := range programs {
		test.Run(each.name, func(test *testing.T) {
			files := map[string]string{
				"Case.ts": each.text, "tsconfig.json": severityHuntConfiguration, "package.json": `{ "type": "module" }`,
			}
			test.Logf("PROGRAM %s", each.name)
			expectNoTypeErrors(test, files)
			for _, setting := range []struct {
				name    string
				classes rule_testing.GuardSetting
			}{
				{"error", rule_testing.GuardOnEverywhere},
				{"warn", rule_testing.GuardWarnsHere},
				{"off", rule_testing.GuardOffHere},
			} {
				count := logRule(test, NoOptionalWidening, files, setting.name, setting.classes)
				if each.control && count == 0 {
					test.Errorf("the control reported nothing with nominal-class at %s", setting.name)
				}
				logRule(test, InvariantMutable, files, setting.name, setting.classes)
				logRule(test, SingleSpread, files, setting.name, setting.classes)
				logRule(test, NoTypePredicate, files, setting.name, setting.classes)
				logRule(test, NoIndexedAccessWrite, files, setting.name, setting.classes)
			}
			logRule(test, NominalClass, files, "error", rule_testing.GuardOnEverywhere)
			if each.node {
				directory := test.TempDir()
				for name, contents := range files {
					if writeError := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o644); writeError != nil {
						test.Fatal(writeError)
					}
				}
				command := exec.Command("node", "Case.ts")
				command.Dir = directory
				output, runError := command.CombinedOutput()
				for line := range strings.Lines(string(output)) {
					if strings.Contains(line, "Error") || strings.HasPrefix(line, "->") {
						test.Logf("NODE %s", strings.TrimSpace(line))
					}
				}
				test.Logf("NODE ended %v", runError)
			}
		})
	}
}

var severityControl = severityProgram{name: "control", control: true, node: true, text: `
const hidden = { x: 1, y: 'text' };
const narrow: { x: number } = hidden;
const seen: { x: number; y?: number } = narrow;
console.log('->', (seen.y ?? 0).toFixed());
`}

const severityModel = `
class Model { x: number; y?: number; constructor(init: ModelInit) { this.x = init.x; if (init.y !== undefined) this.y = init.y; } }
interface ModelInit { x: number; y?: number }
`

// TestZzSeverityAtError is every rule at an error, where main and this change should say the same.
func TestZzSeverityAtError(test *testing.T) {
	runSeverity(test, []severityProgram{severityControl,
		{name: "a class or its own init, from a narrower parameter", node: true, text: severityModel + `
export function toModel(value: Model | ModelInit): Model { return value instanceof Model ? value : new Model(value); }
export function make(point: { x: number }): Model { return toModel(point); }
const labelled = { x: 1, y: 'text' };
console.log('->', (make(labelled).y ?? 0).toFixed());
`},
		{name: "a class or its own init, from a const literal", node: true, text: severityModel + `
export function toModel(value: Model | ModelInit): Model { return value instanceof Model ? value : new Model(value); }
const point = { x: 1 };
console.log('->', (toModel(point).y ?? 0).toFixed());
`},
		{name: "a log's error class or record, from a const literal", node: true, text: `
class Failure { message = ''; code?: number; }
export function capture(detail: Failure | Record<string, unknown>): string { return JSON.stringify(detail); }
const context = { message: 'slow', user: 'ada' };
console.log('->', capture(context), context.user);
`},
		{name: "a log's error class or record, from an interface", text: `
class Failure { message = ''; code?: number; }
export function capture(detail: Failure | { [key: string]: unknown }): string { return JSON.stringify(detail); }
type Context = { message: string; user: string };
export function report(context: Context): string { return capture(context); }
`},
		{name: "a class or nothing", text: severityModel + `
export function shown(value: Model | null | undefined): number { return value?.x ?? 0; }
export function all(model: Model | null): number { return shown(model) + shown(null); }
`},
		{name: "a subclass seen as its base or a plain type", text: severityModel + `
class Named extends Model { name = 'a'; }
export function shown(value: Model | { x: number }): number { return value.x; }
const named = new Named({ x: 1 });
export const seen = shown(named);
`},
		{name: "a base seen as a subclass that adds an optional member", text: severityModel + `
class Tagged extends Model { tag?: string; }
const model = new Model({ x: 1 });
export const seen: Tagged | { x: number; z?: string } = model;
`},
		{name: "a result class of a narrower value", text: `
class Ok<Value> { readonly value: Value; constructor(value: Value) { this.value = value; } }
class Err { readonly error: string; constructor(error: string) { this.error = error; } }
type Result<Value> = Ok<Value> | Err;
export function load(user: { id: string }): Result<{ id: string; name?: string }> { return new Ok(user); }
export function carried(result: Result<{ id: string }>): Result<{ id: string; name?: string }> { return result; }
`},
		{name: "one class into a union of two that fit it", text: `
class Circle { readonly radius: number = 1; label?: string; }
class Disc { readonly radius: number = 1; label?: string; shade?: string; }
const circle = new Circle();
export const shape: Circle | Disc = circle;
export const shapes: (Circle | Disc)[] = [circle];
`},
		{name: "a third class that fits one of two", text: `
class Circle { readonly radius: number = 1; label?: string; }
class Disc { readonly radius: number = 1; }
const disc = new Disc();
export const shape: Circle | Disc = disc;
export const other: Circle | { radius: number } = disc;
export const wider: Circle | { radius: number; label?: string } = disc;
`},
		{name: "a type parameter bound by the class", text: severityModel + `
export function keep<Kind extends Model>(value: Kind): Model | ModelInit { return value; }
export function same<Kind extends { x: number }>(value: Kind): Model | ModelInit { return value; }
`},
		{name: "a class inside an interface, an array, a map and a promise", text: severityModel + `
class Box<Held> { held: Held; constructor(held: Held) { this.held = held; } }
interface Holder<Held> { box: Box<Held>; name?: string }
export function hold(holder: Holder<{ x: number }>): Holder<{ x: number }> | null { return holder; }
export function boxes(all: Box<{ x: number }>[]): readonly (Box<{ x: number }> | string)[] { return all; }
export async function first(all: Map<string, Model>): Promise<Model | undefined> { return all.get('a'); }
`},
		{name: "a readonly init, from a const literal", text: `
class Options { readonly x: number = 1; readonly y?: number; }
interface OptionsInit { readonly x: number; readonly y?: number }
export function start(options: Options | OptionsInit): number { return options.y ?? options.x; }
const options = { x: 1 };
export const started = start(options);
`},
	})
}

// TestZzSeverityTwins is a found shape beside its twin: an interface in the class's place, or one part of it alone.
func TestZzSeverityTwins(test *testing.T) {
	runSeverity(test, []severityProgram{severityControl,
		{name: "twin, the log's union with an interface for the class", text: `
interface Failure { message: string; code?: number }
export function capture(detail: Failure | Record<string, unknown>): string { return JSON.stringify(detail); }
const context = { message: 'slow', user: 'ada' };
export const captured = capture(context);
`},
		{name: "twin, the log's record alone", text: `
export function capture(detail: Record<string, unknown>): string { return JSON.stringify(detail); }
const context = { message: 'slow', user: 'ada' };
export const captured = capture(context);
`},
		{name: "twin, the init alone for the class or its init", text: severityModel + `
export function toModel(value: ModelInit): Model { return new Model(value); }
const point = { x: 1 };
export const made = toModel(point);
`},
		{name: "twin, the token as an interface", text: `
interface Token<Value> { readonly type?: Value; readonly key: string }
interface Settings { url: string; retries?: number }
export function provide(token: Token<Settings>): string { return token.key; }
export function given(token: Token<{ url: string }>): string { return provide(token); }
`},
		{name: "a token subclass, and a token in a list", node: true, text: `
class Token<Value> { declare readonly type?: Value; readonly key: string; constructor(key: string) { this.key = key; } }
interface Settings { url: string; retries?: number }
class UrlToken extends Token<{ url: string }> {}
export function provide(...tokens: Token<Settings>[]): string { return tokens.map((token) => token.key).join(); }
const settings = new UrlToken('settings');
console.log('->', provide(settings), 'type' in settings);
`},
		{name: "twin, a mapped box as an interface", text: `
interface Box<Held> { readonly held: Held; map<Next>(change: (held: Held) => Next): Box<Next> }
export function widened(box: Box<{ x: number }>): Box<{ x: number; y?: number }> { const made = box.map((held) => ({ x: held.x })); return made; }
`},
		{name: "one given a disc, with a plain type that fits", text: `
class Circle { readonly radius: number = 1; label?: string; }
class Disc { readonly radius: number = 1; }
const disc = new Disc();
export const other: Circle | { radius: number } = disc;
`},
		{name: "one given a disc, with both adding a label", node: true, text: `
class Circle { readonly radius: number = 1; label?: string; }
class Disc { readonly radius: number = 1; }
const disc = new Disc();
export const wider: Circle | { radius: number; label?: string } = disc;
console.log('->', (wider.label ?? 'none').toUpperCase());
`},
		{name: "twin, a disc into the plain type alone", text: `
class Disc { readonly radius: number = 1; }
const disc = new Disc();
export const wider: { radius: number; label?: string } = disc;
`},
		{name: "a value class's amount, its init or a number", node: true, text: `
class Money { readonly amount: number; readonly currency?: string; constructor(amount: number, currency?: string) { this.amount = amount; if (currency !== undefined) this.currency = currency; } }
interface MoneyInit { amount: number; currency?: string }
export function money(value: Money | MoneyInit | number): Money { return typeof value === 'number' ? new Money(value) : new Money(value.amount, value.currency); }
export function price(row: { amount: number }): string { return money(row).currency?.toUpperCase() ?? 'none'; }
const row = { amount: 1, currency: 840 };
console.log('->', price(row));
`},
		{name: "a list of either", text: severityModel + `
export function all(points: { x: number }[]): readonly (Model | ModelInit)[] { return points; }
`},
	})
}

// TestZzSeverityClassesOff is a project that has nominal-class at a warning or off, where no-optional-widening now goes
// into the classes itself.
func TestZzSeverityClassesOff(test *testing.T) {
	runSeverity(test, []severityProgram{severityControl,
		{name: "an ORM's column, its configuration in a member no value has", node: true, text: `
interface ColumnConfig { name: string; notNull: boolean; enumValues?: string[] }
class Column<Config extends ColumnConfig = ColumnConfig> {
	declare readonly _: Config;
	readonly name: Config['name'];
	constructor(name: Config['name']) { this.name = name; }
}
export function index(column: Column): string { return column.name; }
const id = new Column<{ name: 'id'; notNull: true }>('id');
console.log('->', index(id), Object.keys(id).join(), (id as Column)._?.enumValues);
`},
		{name: "an injection token, its type in a member no value has", node: true, text: `
class Token<Value> { declare readonly type?: Value; readonly key: string; constructor(key: string) { this.key = key; } }
interface Settings { url: string; retries?: number }
export function provide(token: Token<Settings>): string { return token.key; }
const settings = new Token<{ url: string }>('settings');
console.log('->', provide(settings), Object.keys(settings).join());
`},
		{name: "a queue that never hands out what it takes in", text: `
class Log<Entry> { readonly #entries: Entry[] = []; add(entry: Entry): void { this.#entries.push(entry); } get size(): number { return this.#entries.length; } }
export function record(log: Log<{ id: string; note?: string }>): void { log.add({ id: 'a', note: 'b' }); }
const log = new Log<{ id: string }>();
record(log);
`},
		{name: "a test's stub given for a class", text: `
class Clock { now(): number { return Date.now(); } zone?: string; }
export function stamp(clock: Clock): string { return String(clock.now()) + (clock.zone ?? ''); }
const stub = { now: () => 1 };
export const stamped = stamp(stub);
export const inline = stamp({ now: () => 1 });
`},
		{name: "the same stub given for an interface, as main has it", text: `
interface Clock { now(): number; zone?: string }
export function stamp(clock: Clock): string { return String(clock.now()) + (clock.zone ?? ''); }
const stub = { now: () => 1 };
export const stamped = stamp(stub);
`},
		{name: "a schema seen as its output's wider type", text: `
abstract class Schema<Output> { declare readonly _output: Output; abstract parse(data: unknown): Output; }
class ObjectSchema<Output> extends Schema<Output> { parse(data: unknown): Output { return data as Output; } }
interface User { id: string; nickname?: string }
export function read(schema: Schema<User>, data: unknown): User { return schema.parse(data); }
const schema = new ObjectSchema<{ id: string }>();
export const user = read(schema, { id: 'a' });
`},
		{name: "a repository whose type shows only in its methods", text: `
class Repository<Entity> { readonly table: string; constructor(table: string) { this.table = table; } find(_id: string): Entity | undefined { return undefined; } }
export function first(users: Repository<{ id: string; name?: string }>): string { return users.table; }
const users = new Repository<{ id: string }>('users');
export const table = first(users);
`},
		{name: "a caught error given for an application's own", text: `
class ApplicationError extends Error { code?: number; }
export function describe(error: ApplicationError): string { return error.message + (error.code ?? 0).toFixed(); }
export function attempt(run: () => void): string { try { run(); return ''; } catch (error) { return error instanceof Error ? describe(error) : ''; } }
`},
		{name: "a class component and its props", text: `
interface Lifecycle { componentDidMount?(): void; componentWillUnmount?(): void }
interface Component<Props, State> extends Lifecycle { readonly refs: object }
class Component<Props, State> { readonly props: Readonly<Props>; state!: Readonly<State>; constructor(props: Props) { this.props = props; } render(): unknown { return null; } }
class Panel extends Component<{ title: string }, {}> {}
export function mount(component: Component<any, any>): unknown { return component.render(); }
export function titled(component: Component<{ title: string }, any>): unknown { return component.render(); }
const panel = new Panel({ title: 'a' });
export const mounted = [mount(panel), titled(panel)];
`},
		{name: "an instance and its class through ordinary steps", text: severityModel + `
class Store { readonly #models: Model[] = []; add(model: Model): this { this.#models.push(model); return this; } first(): Model | undefined { return this.#models[0]; } }
class Named extends Model { name = 'a'; }
export const store = new Store().add(new Named({ x: 1 })).add(new Model({ x: 2 }));
export const chosen: Model | undefined = store.first();
export const assigned: Model = Object.assign(new Model({ x: 1 }), { z: 1 });
export function partial(model: Partial<Model>): Partial<ModelInit> { return model; }
`},
		{name: "two generic classes, one built from the other's argument", text: `
class Box<Held> { readonly held: Held; constructor(held: Held) { this.held = held; } map<Next>(change: (held: Held) => Next): Box<Next> { return new Box(change(this.held)); } }
class Crate extends Box<{ x: number }> {}
const crate = new Crate({ x: 1 });
export const box: Box<{ x: number }> = crate;
export const widened: Box<{ x: number; y?: number }> = crate;
export const mapped: Box<{ x: number; y?: number }> = crate.map((held) => ({ x: held.x }));
`},
		{name: "a class kept apart by a private member", text: `
class Session { private readonly secret = 'a'; name = 'b'; expires?: number; reveal(): string { return this.secret; } }
class Guest extends Session { guest = true; }
const guest = new Guest();
export const session: Session = guest;
export const sessions: Session[] = [guest, new Session()];
export function current(all: Map<string, Guest>): Session | undefined { return all.get('a'); }
`},
	})
}
