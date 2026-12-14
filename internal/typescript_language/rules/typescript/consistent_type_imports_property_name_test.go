package typescript

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A property spelled like an imported name is not a use of the import. One project's Shopify worker
// imported `CommerceOrder` only to annotate parameters and also read `ShopifyMappingKind.CommerceOrder`,
// and the rule counted that property as a value use and stayed silent, so the import kept its module
// loaded under verbatimModuleSyntax. Each row below is one shape of that miss: the import is type-only,
// and the file also names a property, a property key or a property read the same way.
func TestConsistentTypeImportsIgnoresPropertiesSpelledLikeTheImport(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name   string
		source string
		ids    []string
		fixed  string
	}{
		{
			// The shape found in the wild, with the property read from an enum declared in the file.
			name: "anEnumMemberRead",
			source: "import { CommerceOrder } from 'commerce';\n" +
				"enum ShopifyMappingKind { CommerceOrder = 'CommerceOrder' }\n" +
				"export function mapped(order: CommerceOrder): string {\n" +
				"    return ShopifyMappingKind.CommerceOrder;\n}\n",
			ids: []string{"typeOverValue"},
			fixed: "import type { CommerceOrder } from 'commerce';\n" +
				"enum ShopifyMappingKind { CommerceOrder = 'CommerceOrder' }\n" +
				"export function mapped(order: CommerceOrder): string {\n" +
				"    return ShopifyMappingKind.CommerceOrder;\n}\n",
		},
		{
			// A const object, whose property key is a second identifier spelled like the import.
			name: "aConstObjectPropertyRead",
			source: "import { CommerceOrder } from 'commerce';\n" +
				"const ShopifyMappingKind = { CommerceOrder: 'CommerceOrder' } as const;\n" +
				"export function mapped(order: CommerceOrder): string {\n" +
				"    return ShopifyMappingKind.CommerceOrder;\n}\n",
			ids: []string{"typeOverValue"},
			fixed: "import type { CommerceOrder } from 'commerce';\n" +
				"const ShopifyMappingKind = { CommerceOrder: 'CommerceOrder' } as const;\n" +
				"export function mapped(order: CommerceOrder): string {\n" +
				"    return ShopifyMappingKind.CommerceOrder;\n}\n",
		},
		{
			// A namespace import read as a value, which keeps its own declaration and reports the other.
			name: "aNamespaceMemberRead",
			source: "import { CommerceOrder } from 'commerce';\n" +
				"import * as ShopifyMappingKind from 'kinds';\n" +
				"export function mapped(order: CommerceOrder): string {\n" +
				"    return ShopifyMappingKind.CommerceOrder;\n}\n",
			ids: []string{"typeOverValue"},
			fixed: "import type { CommerceOrder } from 'commerce';\n" +
				"import * as ShopifyMappingKind from 'kinds';\n" +
				"export function mapped(order: CommerceOrder): string {\n" +
				"    return ShopifyMappingKind.CommerceOrder;\n}\n",
		},
		{
			// Two names in one statement, each also read as a property, so the whole declaration moves.
			name: "twoImportsInOneStatement",
			source: "import { Warehouse, ProductVariant } from 'inventory';\n" +
				"import { Kind } from 'kinds';\n" +
				"export function mapped(warehouse: Warehouse, variant: ProductVariant): string[] {\n" +
				"    return [Kind.Warehouse, Kind.ProductVariant];\n}\n",
			ids: []string{"typeOverValue"},
			fixed: "import type { Warehouse, ProductVariant } from 'inventory';\n" +
				"import { Kind } from 'kinds';\n" +
				"export function mapped(warehouse: Warehouse, variant: ProductVariant): string[] {\n" +
				"    return [Kind.Warehouse, Kind.ProductVariant];\n}\n",
		},
		{
			// A value import beside the type-only one, so only the type-only name moves.
			name: "aTypeOnlyNameBesideAValueName",
			source: "import { CommerceOrder, build } from 'commerce';\n" +
				"import { Kind } from 'kinds';\n" +
				"export function mapped(order: CommerceOrder): string {\n" +
				"    build();\n    return Kind.CommerceOrder;\n}\n",
			ids: []string{"someImportsAreOnlyTypes"},
			fixed: "import type { CommerceOrder} from 'commerce';\n" +
				"import { build } from 'commerce';\n" +
				"import { Kind } from 'kinds';\n" +
				"export function mapped(order: CommerceOrder): string {\n" +
				"    build();\n    return Kind.CommerceOrder;\n}\n",
		},
		{
			name: "anOptionalChainRead",
			source: "import { Profile } from 'profile';\n" +
				"import { kind } from 'kinds';\n" +
				"export function stored(profile: Profile): string | undefined {\n" +
				"    return kind?.Profile;\n}\n",
			ids: []string{"typeOverValue"},
			fixed: "import type { Profile } from 'profile';\n" +
				"import { kind } from 'kinds';\n" +
				"export function stored(profile: Profile): string | undefined {\n" +
				"    return kind?.Profile;\n}\n",
		},
		{
			// A string key is no identifier, so this row never depended on resolution. It is here so the
			// family reads whole.
			name: "anElementAccessWithAString",
			source: "import { Profile } from 'profile';\n" +
				"import { kind } from 'kinds';\n" +
				"export function stored(profile: Profile): string | undefined {\n" +
				"    return kind['Profile'];\n}\n",
			ids: []string{"typeOverValue"},
			fixed: "import type { Profile } from 'profile';\n" +
				"import { kind } from 'kinds';\n" +
				"export function stored(profile: Profile): string | undefined {\n" +
				"    return kind['Profile'];\n}\n",
		},
		{
			// A property name in a destructuring pattern names the property, and the binding is `local`.
			name: "aDestructuredPropertyName",
			source: "import { CommerceOrder } from 'commerce';\n" +
				"import { kinds } from 'kinds';\n" +
				"const { CommerceOrder: local } = kinds;\n" +
				"export function mapped(order: CommerceOrder): string {\n" +
				"    return local;\n}\n",
			ids: []string{"typeOverValue"},
			fixed: "import type { CommerceOrder } from 'commerce';\n" +
				"import { kinds } from 'kinds';\n" +
				"const { CommerceOrder: local } = kinds;\n" +
				"export function mapped(order: CommerceOrder): string {\n" +
				"    return local;\n}\n",
		},
		{
			// The import really is a value here, and the property read beside it changes nothing.
			name: "aRealValueUseStaysSilent",
			source: "import { CommerceOrder } from 'commerce';\n" +
				"import { Kind } from 'kinds';\n" +
				"export function mapped(order: CommerceOrder): string {\n" +
				"    new CommerceOrder();\n    return Kind.CommerceOrder;\n}\n",
		},
		{
			// An export by name is a value use, found through GetExportSpecifierLocalTargetSymbol, the one
			// place that accessor is asked.
			name: "anExportByNameStaysSilent",
			source: "import { CommerceOrder } from 'commerce';\n" +
				"import { Kind } from 'kinds';\n" +
				"export function mapped(order: CommerceOrder): string {\n" +
				"    return Kind.CommerceOrder;\n}\n" +
				"export { CommerceOrder };\n",
		},
		{
			// A shorthand property is a value use of the binding it names.
			name: "aShorthandPropertyStaysSilent",
			source: "import { CommerceOrder } from 'commerce';\n" +
				"import { Kind } from 'kinds';\n" +
				"export function mapped(order: CommerceOrder): string {\n" +
				"    return Kind.CommerceOrder;\n}\n" +
				"export const made = { CommerceOrder };\n",
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedWithOptions(test, ConsistentTypeImports, "consistent_type_imports.ts",
				testCase.source, DefaultConsistentTypeImportsOptions())
			if len(testCase.ids) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.ids...)
			rule_testing.ExpectFixedSource(test, result, testCase.fixed)
		})
	}
}
