package rules

// coreShapesClaimRows are the core rules' rows. All but the first and the last ask whether a global is the
// environment's, which it is while every declaration of it sits in a declaration file.
var coreShapesClaimRows = []shapesClaimRow{
	// Only a variable something declares is judged, and a script in another file can declare it.
	{
		rule: "require-atomic-updates",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Counter.ts":    "declare const shop: string;\n// How many orders came in.\nlet orderCount = 0;\n",
			"Caller.ts": "export async function count(next: Promise<number>): Promise<void> {\n" +
				"\torderCount += await next;\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{"Counter.ts": "declare const shop: string;\n"},
	},
	{
		rule: "id-denylist",
		files: map[string]string{
			"Environment.d.ts": "// The shop's page defines this.\ndeclare var customer: string;\n",
			"Caller.ts":        "export const label = customer;\n",
		},
		judged: "Caller.ts",
		option: `["customer"]`,
		edited: map[string]string{
			"Session.ts": "export {};\ndeclare global {\n\tvar customer: string;\n}\n",
		},
	},
	{
		rule: "id-match",
		files: map[string]string{
			"Environment.d.ts": "// The shop's page defines this.\ndeclare var current_customer: string;\n",
			"Caller.ts":        "export const label = current_customer;\n",
		},
		judged: "Caller.ts",
		option: `["^[a-z]+$"]`,
		edited: map[string]string{
			"Session.ts": "export {};\ndeclare global {\n\tvar current_customer: string;\n}\n",
		},
	},
	// Only a shorthand's write reads the file of the first declaration.
	{
		rule: "no-global-assign",
		files: map[string]string{
			"Environment.d.ts": "// The shop's page defines this.\ndeclare var session: string;\n",
			"Caller.ts":        "export {};\n({ session } = { session: 'open' });\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Environment.d.ts": "declare var visitor: string;\n",
			"Session.ts":       "export {};\ndeclare global {\n\tvar session: string;\n}\n",
		},
	},
	// The finding is the same either way. What turns on the other file is whether its repair is a fix or a suggestion,
	// since `Boolean(name)` means what `!!name` does only while `Boolean` is the environment's.
	{
		rule: "no-implicit-coercion",
		files: map[string]string{
			"Session.ts": "// Who is shopping.\nexport const visitor: string = 'guest';\n",
			"Caller.ts":  "import { visitor } from './Session';\nexport const isNamed = !!visitor;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Session.ts": "export const visitor: string = 'guest';\n" +
				"declare global {\n\tvar Boolean: BooleanConstructor;\n}\n",
		},
	},
	{
		rule: "no-implied-eval",
		files: map[string]string{
			"Timers.d.ts": "declare const shop: string;\n// The page's clock.\n" +
				"declare function setTimeout(handler: string): number;\n",
			"Caller.ts": "export {};\nsetTimeout('refresh()');\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Session.ts": "export {};\ndeclare global {\n" +
				"\tfunction setTimeout(handler: string, delay: number): number;\n}\n",
		},
	},
	// A call in a short arrow function is made for what it changes where the function it's handed to wants nothing back.
	{
		rule: "no-unmodified-loop-condition",
		files: map[string]string{
			"Hotel.ts": "export const hotel = 'corner';\n// Runs once for each guest.\n" +
				"export declare function eachGuest(/* what to do */ run: () => void): void;\n",
			"Caller.ts": "import { eachGuest } from './Hotel';\ndeclare function advance(date: Date): number;\n" +
				"const day = new Date(0);\nconst end = new Date(9);\n" +
				"while(day < end) {\n\teachGuest(() => advance(day));\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Hotel.ts": "export const hotel = 'corner';\n" +
				"export declare function eachGuest(run: () => unknown): void;\n",
		},
	},
}
