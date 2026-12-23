package adamic

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// huntLosses is ordinary programs in which a copy really has lost a member. Each ends by using the copy the way its
// author would, and prints what that gave.
var huntLosses = []huntProgram{
	{name: "01 request headers merged from fetch options", text: `
=== Case.ts
export function withTrace(init: RequestInit): RequestInit {
	return { ...init, headers: { ...init.headers, 'x-trace': 'abc' } };
}
const headers = new Headers({ authorization: 'Bearer token' });
const sent = new Request('https://example.com/', withTrace({ headers }));
console.log('authorization sent:', sent.headers.get('authorization'));
`},
	{name: "02 a request sent on with one header more", text: `
=== Case.ts
export function authorized(request: Request, token: string): Request {
	return new Request(request.url, { ...request, headers: { authorization: token } });
}
const original = new Request('https://example.com/orders', { method: 'POST', body: 'one' });
console.log('method sent:', authorized(original, 'Bearer token').method, 'of', original.method);
`},
	{name: "03 a response returned with its parsed body", text: `
=== Case.ts
export async function getJson(response: Response) {
	return { ...response, data: (await response.json()) as unknown };
}
const result = await getJson(new Response('{"error":"missing"}', { status: 404 }));
console.log('status:', result.status, 'ok:', result.ok);
if (result.status !== 404) console.log('the 404 is taken for a success');
`},
	{name: "04 an uploaded file given a preview", text: `
=== Case.ts
export function withPreviews(files: File[]) {
	return files.map((file) => ({ ...file, preview: 'blob:' + file.name }));
}
const [shown] = withPreviews([new File(['abc'], 'photo.png', { type: 'image/png' })]);
console.log('name:', shown?.name, 'size:', shown?.size, 'type:', shown?.type);
`},
	{name: "05 a URL spread into connection options", text: `
=== Case.ts
export interface ConnectOptions { hostname?: string; port?: string; pathname?: string; method?: string }
export function connect(options: ConnectOptions): string {
	return (options.method ?? 'GET') + ' ' + (options.hostname ?? 'localhost') + (options.pathname ?? '/');
}
const url = new URL('https://api.example.com/orders');
console.log('connects to:', connect({ ...url, method: 'POST' }));
`},
	{name: "06 a performance mark logged with a label", text: `
=== Case.ts
const mark = performance.mark('loaded');
const line = { ...mark, app: 'shop' };
console.log('logged:', JSON.stringify(line), 'name:', line.name);
`},
	{name: "07 a client wrapped to log one call", text: `
=== Case.ts
export interface Client { get(path: string): string; post(path: string, body: string): string }
export class HttpClient implements Client {
	get(path: string): string { return 'got ' + path; }
	post(path: string, body: string): string { return 'posted ' + body + ' to ' + path; }
}
export function logged(client: Client): Client {
	return { ...client, get: (path) => { console.log('GET', path); return client.get(path); } };
}
const client = logged(new HttpClient());
client.get('/orders');
console.log(client.post('/orders', 'one'));
`},
	{name: "08 settings read from the environment, one overridden for a test", text: `
=== Case.ts
export interface Settings { readonly port: number; readonly databaseUrl: string }
export class EnvironmentSettings implements Settings {
	readonly #values: Record<string, string>;
	constructor(values: Record<string, string>) { this.#values = values; }
	get port(): number { return Number(this.#values['PORT'] ?? 3000); }
	get databaseUrl(): string { return this.#values['DATABASE_URL'] ?? ''; }
}
export function forTests(settings: Settings): Settings { return { ...settings, databaseUrl: 'memory' }; }
const settings = forTests(new EnvironmentSettings({ PORT: '8080', DATABASE_URL: 'live' }));
console.log('port:', settings.port);
`},
	{name: "09 an entity presented through its view type", text: `
=== Case.ts
export interface UserView { id: string; fullName: string }
export class User {
	id = '1'; first = 'Ada'; last = 'Lovelace';
	get fullName(): string { return this.first + ' ' + this.last; }
}
export function present(user: UserView): UserView & { url: string } { return { ...user, url: '/users/' + user.id }; }
console.log('sent:', JSON.stringify(present(new User())));
`},
	{name: "10 an entity spread straight into a JSON response", text: `
=== Case.ts
export class User {
	id = '1'; first = 'Ada'; last = 'Lovelace';
	get fullName(): string { return this.first + ' ' + this.last; }
}
export function json(body: object): string { return JSON.stringify(body); }
export function signIn(user: User): string { return json({ ...user, token: 'abc' }); }
console.log('sent:', signIn(new User()));
`},
	{name: "11 a deep merge of configuration that holds a Date", text: `
=== Case.ts
type Plain = Record<string, unknown>;
export function merge(base: Plain, changes: Plain): Plain {
	const result = { ...base };
	for (const [key, value] of Object.entries(changes)) {
		const current = result[key];
		result[key] = typeof current === 'object' && current !== null && typeof value === 'object' && value !== null
			? { ...current, ...value } : value;
	}
	return result;
}
interface Config { name: string; expires: Date }
const config = merge({ name: 'a', expires: new Date(0) }, { expires: new Date(1000) }) as unknown as Config;
console.log('expires:', config.expires.getTime());
`},
	{name: "12 an error spread into a JSON response", text: `
=== Case.ts
export function failure(error: Error): string { return JSON.stringify({ ...error, status: 500 }); }
console.log('sent:', failure(new TypeError('the card was declined')));
`},
}

// TestZzHuntLosses says what the rule reports of each real loss.
func TestZzHuntLosses(test *testing.T) {
	runHunt(test, append([]huntProgram{huntControl}, huntLosses...))
}

// TestZzHuntLossesInNode runs each of them in Node, and logs what it printed and how it ended.
func TestZzHuntLossesInNode(test *testing.T) {
	for _, each := range huntLosses {
		test.Run(each.name, func(test *testing.T) {
			directory := test.TempDir()
			files := huntFiles(each.text)
			files["package.json"] = `{ "type": "module" }`
			for name, contents := range files {
				if writeError := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
			command := exec.Command("node", "Case.ts")
			command.Dir = directory
			output, runError := command.CombinedOutput()
			for line := range strings.Lines(string(output)) {
				if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "at ") {
					test.Logf("NODE %s", line)
				}
			}
			test.Logf("ENDED %v", runError)
		})
	}
}
