package rules

import "maps"

// apiKeyClaimFiles is a project that has Nexus's Api, with files beside it. Each class of a function has a member of
// its own, as Nexus's have, so no two are the same type to the checker.
func apiKeyClaimFiles(files map[string]string) map[string]string {
	project := map[string]string{
		"tsconfig.json": nexusPathsTsconfig,
		"libraries/nexus/source/api/ApiReadFunction.ts": "// A request that only reads.\n" +
			"export class ApiReadFunction<const Output> {\n\treadonly isRead = true;\n" +
			"\tconstructor(readonly output: Output) {}\n}\n",
		"libraries/nexus/source/api/ApiWriteFunction.ts": "// A request that changes something.\n" +
			"export class ApiWriteFunction<const Output> {\n\treadonly isWrite = true;\n" +
			"\tconstructor(readonly output: Output) {}\n}\n",
		"libraries/nexus/source/api/Api.ts": "import { ApiReadFunction } from '@nexus/source/api/ApiReadFunction';\n" +
			"import { ApiWriteFunction } from '@nexus/source/api/ApiWriteFunction';\n// What an entity can do.\n" +
			"export function fromEntity<const Keys>(entity: string, keys: Keys): Keys {\n\tvoid entity;\n" +
			"\treturn keys;\n}\n" +
			"export function placed<const Keys>(entity: string, keys: Keys): Keys {\n\tvoid entity;\n" +
			"\treturn keys;\n}\n" +
			"export function read<const Output>(output: Output) {\n\treturn new ApiReadFunction(output);\n}\n" +
			"export function write<const Output>(output: Output) {\n\treturn new ApiWriteFunction(output);\n}\n",
	}
	maps.Copy(project, files)
	return project
}

// ownApi is a file of a shop's that makes an Api of its own, whose keys are its own to name.
const ownApi = "export const shop = 'corner';\n" +
	"export const Api = { fromEntity: <const Keys>(entity: string, keys: Keys): Keys => (void entity, keys) };\n"

// handedOnApi is a file of a shop's that hands Nexus's Api on.
const handedOnApi = "export const shop = 'corner';\n// The shop's way to Nexus.\n" +
	"export * as Api from '@nexus/source/api/Api';\n"

// nexusApiKeyShapesClaimRows are the rows of the two rules that judge an Api's keys. Whose call makes the Api, and what
// each key of it holds, can be said by any file on the way from the Api to Nexus.
var nexusApiKeyShapesClaimRows = []shapesClaimRow{
	// A const no type is written on holds a read or a write by the call that makes it, in the const's own file.
	{
		rule: "nexus/consistency-require-api-key-name",
		files: apiKeyClaimFiles(map[string]string{
			"Functions.ts": "import * as Api from '@nexus/source/api/Api';\n// The order placed last.\n" +
				"export const thing = Api.read('order');\n",
			"Caller.ts": "import * as Api from '@nexus/source/api/Api';\nimport { thing } from './Functions';\n" +
				"export const OrderApi = Api.fromEntity('order', { Thing: thing });\n",
		}),
		judged: "Caller.ts",
		edited: map[string]string{
			"Functions.ts": "import * as Api from '@nexus/source/api/Api';\n" +
				"export const thing = Api.write('order');\n",
		},
	},
	// A class of the project's own is a write by the class it extends, which may take its own from a third file.
	{
		rule: "nexus/consistency-require-api-key-name",
		files: apiKeyClaimFiles(map[string]string{
			"ShopFunction.ts": "import { ApiReadFunction } from '@nexus/source/api/ApiReadFunction';\n" +
				"// What every request of the shop's is.\n" +
				"export class ShopFunction extends ApiReadFunction<string> {}\n",
			"OrderFunction.ts": "import { ShopFunction } from './ShopFunction';\n// A request about an order.\n" +
				"export class OrderFunction extends ShopFunction {}\n",
			"Caller.ts": "import * as Api from '@nexus/source/api/Api';\n" +
				"import { OrderFunction } from './OrderFunction';\n" +
				"export const OrderApi = Api.fromEntity('order', { Thing: new OrderFunction('order') });\n",
		}),
		judged: "Caller.ts",
		edited: map[string]string{
			"ShopFunction.ts": "import { ApiWriteFunction } from '@nexus/source/api/ApiWriteFunction';\n" +
				"export class ShopFunction extends ApiWriteFunction<string> {}\n",
		},
	},
	// A file that hands Nexus's Api on makes one of its own instead.
	{
		rule: "nexus/consistency-require-api-key-name",
		files: apiKeyClaimFiles(map[string]string{
			"Shop.ts": handedOnApi,
			"Caller.ts": "import { Api } from './Shop';\n" +
				"export const OrderApi = Api.fromEntity('order', { cancel: 1 });\n",
		}),
		judged: "Caller.ts",
		edited: map[string]string{"Shop.ts": ownApi},
	},
	// A file with an Api of its own hands Nexus's on instead.
	{
		rule: "nexus/consistency-require-api-key-name",
		files: apiKeyClaimFiles(map[string]string{
			"Shop.ts": ownApi,
			"Caller.ts": "import { Api } from './Shop';\n" +
				"export const OrderApi = Api.fromEntity('order', { cancel: 1 });\n",
		}),
		judged: "Caller.ts",
		edited: map[string]string{"Shop.ts": handedOnApi},
	},
	// A function handed on under another name makes an Api by the name Nexus has for it, which the file between says.
	{
		rule: "nexus/consistency-require-api-key-name",
		files: apiKeyClaimFiles(map[string]string{
			"Shop.ts": "export const shop = 'corner';\n// What an order can do.\n" +
				"export { fromEntity as describe } from '@nexus/source/api/Api';\n",
			"Caller.ts": "import { describe } from './Shop';\n" +
				"export const OrderApi = describe('order', { cancel: 1 });\n",
		}),
		judged: "Caller.ts",
		edited: map[string]string{
			"Shop.ts": "export const shop = 'corner';\n" +
				"export { placed as describe } from '@nexus/source/api/Api';\n",
		},
	},
	// The initialism rule asks whose Api it is the same way.
	{
		rule: "nexus/consistency-no-uppercase-initialism",
		files: apiKeyClaimFiles(map[string]string{
			"Shop.ts": handedOnApi,
			"Caller.ts": "import { Api } from './Shop';\n" +
				"export const OrderApi = Api.fromEntity('order', { SendSMS: 1 });\n",
		}),
		judged: "Caller.ts",
		edited: map[string]string{"Shop.ts": ownApi},
	},
}
