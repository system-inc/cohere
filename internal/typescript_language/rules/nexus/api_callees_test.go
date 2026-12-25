package nexus

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// apiCalleeSubject is the file each way of reaching a maker is written in, unless it says another.
const apiCalleeSubject = "source/orders/OrderApi.ts"

// apiCalleeDeclarationFile is Nexus's Api as a package built from it has it, which a way gives in place of Api.ts.
const apiCalleeDeclarationFile = "libraries/nexus/source/api/Api.d.ts"

// apiCalleeWay is a way a file reaches Nexus's fromEntity: the subject's text, and the files beside it.
type apiCalleeWay struct {
	source string
	files  map[string]string
	// subject is the subject's name where it isn't apiCalleeSubject.
	subject string
}

// subjectName is the file the way is written in.
func (way apiCalleeWay) subjectName() string {
	if way.subject != "" {
		return way.subject
	}
	return apiCalleeSubject
}

// apiCalleeWays are ways of reaching the maker, each making an Api with one key in the wrong case.
func apiCalleeWays() map[string]apiCalleeWay {
	const order = "const Order = { table: 'order' };\n"
	const api = "import * as Api from '@nexus/source/api/Api';\n"
	const shop = "source/framework/Shop.ts"
	renamed := map[string]string{shop: "export { fromEntity as describe } from '@nexus/source/api/Api';\n"}
	return map[string]apiCalleeWay{
		"by the namespace": {source: api + order + "export const OrderApi = Api.fromEntity(Order, { cancel: 1 });\n"},
		"by its own name": {source: "import { fromEntity } from '@nexus/source/api/Api';\n" + order +
			"export const OrderApi = fromEntity(Order, { cancel: 1 });\n"},
		"by a name the import gives it": {source: "import { fromEntity as make } from '@nexus/source/api/Api';\n" +
			order + "export const OrderApi = make(Order, { cancel: 1 });\n"},
		"in parentheses, by a name the import gives it": {source: "import { fromEntity as make } from " +
			"'@nexus/source/api/Api';\n" + order + "export const OrderApi = (make)(Order, { cancel: 1 });\n"},
		"inside a function, by a name the import gives it": {source: "import { fromEntity as make } from " +
			"'@nexus/source/api/Api';\n" + order +
			"export function orderApi() {\n    return () => make(Order, { cancel: 1 });\n}\n"},
		"by a name another file gives it": {files: renamed, source: "import { describe } from '../framework/Shop';\n" +
			order + "export const OrderApi = describe(Order, { cancel: 1 });\n"},
		"by a name another file gives it, through its namespace": {files: renamed,
			source: "import * as Shop from '../framework/Shop';\n" + order +
				"export const OrderApi = Shop.describe(Order, { cancel: 1 });\n"},
		"by names two files give it": {
			files: map[string]string{
				shop:                        renamed[shop],
				"source/framework/Store.ts": "export { describe as place } from './Shop';\n",
			},
			source: "import { place as make } from '../framework/Store';\n" + order +
				"export const OrderApi = make(Order, { cancel: 1 });\n",
		},
		"by a file that hands on all of Nexus's": {
			files: map[string]string{shop: "export * from '@nexus/source/api/Api';\n"},
			source: "import { fromEntity as make } from '../framework/Shop';\n" + order +
				"export const OrderApi = make(Order, { cancel: 1 });\n",
		},
		"as another file's default": {
			files: map[string]string{shop: "export { fromEntity as default } from '@nexus/source/api/Api';\n"},
			source: "import make from '../framework/Shop';\n" + order +
				"export const OrderApi = make(Order, { cancel: 1 });\n",
		},
		"by a namespace another file hands on": {
			files: map[string]string{shop: "export * as Tools from '@nexus/source/api/Api';\n"},
			source: "import { Tools } from '../framework/Shop';\n" + order +
				"export const OrderApi = Tools.fromEntity(Order, { cancel: 1 });\n",
		},
		"by an object of another file that holds the namespace": {
			files: map[string]string{shop: api + "export const tools = { Api };\n"},
			source: "import { tools } from '../framework/Shop';\n" + order +
				"export const OrderApi = tools.Api.fromEntity(Order, { cancel: 1 });\n",
		},
		"by a const that holds the namespace": {source: api + order + "const Tools = Api;\n" +
			"export const OrderApi = Tools.fromEntity(Order, { cancel: 1 });\n"},
		"by a parameter that takes the namespace": {source: "import type * as Api from '@nexus/source/api/Api';\n" +
			order + "export const orderApi = (api: typeof Api) => api.fromEntity(Order, { cancel: 1 });\n"},
		"by an import at the call": {source: order +
			"export const orderApi = async () => (await import('@nexus/source/api/Api')).fromEntity(Order, " +
			"{ cancel: 1 });\n"},
		"by an alias of the namespace's member": {source: api + "import make = Api.fromEntity;\n" + order +
			"export const OrderApi = make(Order, { cancel: 1 });\n"},
		"by an alias the file exports": {source: api + "export import make = Api.fromEntity;\n" + order +
			"export const OrderApi = make(Order, { cancel: 1 });\n"},
		"by an alias a namespace of the file's holds": {source: api + order + "export namespace Shop {\n" +
			"    import make = Api.fromEntity;\n    export const OrderApi = make(Order, { cancel: 1 });\n}\n"},
		"by an alias a namespace holds over the file's own name": {source: api + order +
			"export function make(entity: object, keys: object) {\n    return [entity, keys];\n}\n" +
			"export namespace Shop {\n    import make = Api.fromEntity;\n" +
			"    export const OrderApi = make(Order, { cancel: 1 });\n}\n"},
		"by a require inside a function of a JavaScript file": {
			subject: "source/orders/OrderApi.js",
			files: map[string]string{
				"tsconfig.json": strings.NewReplacer(`"strict": true`, `"strict": true, "allowJs": true`,
					`["**/*.ts"]`, `["**/*.ts", "**/*.js"]`).Replace(apiFunctionExportNameTsconfig),
				"source/Require.d.ts": "declare function require(name: string): any;\n",
			},
			source: order + "export function orderApi() {\n" +
				"    const { fromEntity: make } = require('@nexus/source/api/Api');\n" +
				"    return make(Order, { cancel: 1 });\n}\n",
		},
		"by a name a script gives every file": {
			files: map[string]string{
				"tsconfig.json": strings.Replace(apiFunctionExportNameTsconfig, `"force"`, `"legacy"`, 1),
				apiCalleeDeclarationFile: "export function fromEntity<const Keys>(entity: object, " +
					"keys: Keys): Keys;\nexport as namespace NexusApi;\n",
				"source/Names.ts": "import make = NexusApi.fromEntity;\n",
			},
			source: order + "export const OrderApi = make(Order, { cancel: 1 });\n",
		},
	}
}

// apiCalleeFiles is a project that has Nexus's Api and files beside it.
func apiCalleeFiles(way apiCalleeWay) map[string]string {
	project := apiKeyFiles("")
	project[apiKeyApiFile] = "export function fromEntity<const Keys>(entity: { readonly table: string }, " +
		"keys: Keys) {\n    void entity;\n    return keys;\n}\n"
	delete(project, "source/orders/OrderFunctions.ts")
	delete(project, apiKeyLookAlikeFile)
	delete(project, apiCalleeSubject)
	if way.files[apiCalleeDeclarationFile] != "" {
		delete(project, apiKeyApiFile)
	}
	maps.Copy(project, way.files)
	project[way.subjectName()] = way.source
	return project
}

// Whatever way a file reaches Nexus's fromEntity, the keys it hands over are judged.
func TestAnApiKeyNameIsJudgedByAnyWayToTheMaker(test *testing.T) {
	test.Parallel()
	for name, way := range apiCalleeWays() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := apiCalleeFiles(way)
			expectFixedProgramTypeChecks(test, files, way.subjectName(), way.source)
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireApiKeyName, files, way.subjectName())
			// Asserted by hand, so the documentation shows none of these, short and hard to read alone as they are.
			if ids := result.MessageIds(); !slices.Equal(ids, []string{"requireUpperCamelCase"}) {
				test.Errorf("the rule reported %v, want the key's casing alone", ids)
			}
		})
	}
}

// A function of the project's own is no maker by its name, or by the name an import at the file's top has.
func TestAnApiKeyNameIsLeftWhereTheMakerIsAnothers(test *testing.T) {
	test.Parallel()
	const make = "(entity: object, keys: object) => [entity, keys]"
	for name, source := range map[string]string{
		"a function under a maker's name": "const fromEntity = " + make + ";\n" +
			"export const OrderApi = fromEntity({}, { cancel: 1 });\n",
		"a function that hides the import's name": "import { fromEntity as make } from '@nexus/source/api/Api';\n" +
			"export const OrderApi = make({ table: 'order' }, { Cancel: 1 });\n" +
			"export const placed = (make = " + make + ") => make({}, { cancel: 1 });\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := apiCalleeFiles(apiCalleeWay{source: source})
			expectFixedProgramTypeChecks(test, files, apiCalleeSubject, source)
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireApiKeyName, files, apiCalleeSubject)
			if len(result.Diagnostics) != 0 {
				test.Errorf("the rule reported %v", result.MessageIds())
			}
		})
	}
}
