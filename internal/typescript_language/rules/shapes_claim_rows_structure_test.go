package rules

// structureShapesClaimRows are the structure plugin's rows, each in a project that reaches Nexus and Structure by their
// aliases.
var structureShapesClaimRows = []shapesClaimRow{
	// A tag is the theme's by the name its component is declared under, which only the component's own file says: the
	// one here is exported as Tag before the edit and after it.
	{
		rule: "structure/boundary-no-project-theme-value",
		files: map[string]string{
			"tsconfig.json":        fingerprintRowConfiguration,
			fingerprintRowTagTheme: "export const shop = 'corner';\n// How a tag may look.\n" + fingerprintRowTagNames,
			fingerprintRowTag: fingerprintRowTagImports + "// A word on a card.\n" +
				"function Tag(properties: { variant: string }): void {}\nexport { Tag };\n",
			"libraries/structure/source/components/days/UseTag.tsx": "import { Tag } from '../tags/Tag';\n" +
				fingerprintRowTagUsed,
		},
		judged: "libraries/structure/source/components/days/UseTag.tsx",
		edited: map[string]string{
			fingerprintRowTag: fingerprintRowTagImports + "// A word on a card.\n" +
				"function Day(properties: { variant: string }): void {}\nexport { Day as Tag };\n",
		},
	},
	// A value is let through when the library writes it in the property's type, here in an alias two files away.
	{
		rule: "structure/boundary-no-project-theme-value",
		files: map[string]string{
			"tsconfig.json":        fingerprintRowConfiguration,
			fingerprintRowTagTheme: "export const shop = 'corner';\n// How a tag may look.\n" + fingerprintRowTagNames,
			fingerprintRowTagKinds: "// What a tag takes of its own.\nexport type Kind = 'Bold' | 'Brand';\n",
			fingerprintRowTag: fingerprintRowTagImports + "import type { Kind } from './Kinds';\n" +
				"// A word on a card.\nexport function Tag(properties: { variant: Kind }): void {}\n",
			"libraries/structure/source/components/days/UseTag.tsx": "import { Tag } from '../tags/Tag';\n" +
				fingerprintRowTagUsed,
		},
		judged: "libraries/structure/source/components/days/UseTag.tsx",
		edited: map[string]string{
			fingerprintRowTagKinds: "// What a tag takes of its own.\nexport type Kind = 'Bold';\n",
		},
	},
	// A call shows a notification when the member it names is the one Structure's provider declares.
	{
		rule: "structure/localization-no-literal-text",
		files: map[string]string{
			"tsconfig.json":                fingerprintRowConfiguration,
			fingerprintRowTranslationsHook: fingerprintRowTranslates,
			fingerprintRowNotifications:    fingerprintRowNotifies,
			"source/Hooks.ts": "export const shop = 'corner';\n// How a page tells a person something.\n" +
				"export { useNotifications } from " +
				"'@structure/source/components/notifications/NotificationsProvider';\n",
			"source/pages/Page.tsx": "import { useNotifications } from '../Hooks';\n" +
				"export function save(): void {\n\tconst notifications = useNotifications();\n" +
				"\tnotifications.addNotification({ title: 'Saved' });\n}\n",
		},
		judged: "source/pages/Page.tsx",
		edited: map[string]string{
			"source/Hooks.ts": "export const shop = 'corner';\nexport declare function useNotifications(): {\n" +
				"\taddNotification(notification: { title?: unknown }): void;\n};\n",
		},
	},
	// A result is a section when its type is an object, which the file that holds a page's words gives.
	{
		rule: "structure/localization-require-translations-reach",
		files: map[string]string{
			"tsconfig.json": fingerprintRowConfiguration,
			fingerprintRowTranslationsHook: "export const shop = 'corner';\n// Reads a page's words.\n" +
				"export function useTranslations<T extends object>(defaultTranslations: T): T {\n" +
				"\treturn defaultTranslations;\n}\n",
			"source/pages/translations/PageTranslations.ts": "export const shop = 'corner';\n// A page's words.\n" +
				"export const PageTranslations = { Page: { title: 'Welcome' } };\n",
			"source/pages/usePage.ts": "import { useTranslations } from " +
				"'@structure/source/localization/hooks/useTranslations';\n" +
				"import { PageTranslations } from './translations/PageTranslations';\n" +
				"export function usePage(): unknown {\n\tconst translations = useTranslations(PageTranslations);\n" +
				"\tconst page = translations.Page;\n\treturn page;\n}\n",
		},
		judged: "source/pages/usePage.ts",
		edited: map[string]string{
			"source/pages/translations/PageTranslations.ts": "export const shop = 'corner';\n" +
				"export const PageTranslations = { Page: 'Welcome' };\n",
		},
	},
	// A file is told to use NetworkService only where the module its settings name exports one.
	{
		rule: "structure/network-no-direct-fetch",
		files: map[string]string{
			"tsconfig.json": fingerprintRowConfiguration,
			fingerprintRowNetwork: "export const shop = 'corner';\n// How a page asks the server for something.\n" +
				"export class NetworkService {}\n",
			"source/orders/Orders.ts": "export const load = () => fetch('/orders');\n",
		},
		judged: "source/orders/Orders.ts",
		option: `{"networkServiceModule": "@structure/source/services/network/NetworkService"}`,
		edited: map[string]string{
			fingerprintRowNetwork: "export const shop = 'corner';\nexport type NetworkService = string;\n",
		},
	},
	// A properties type that is a schema's value is the schema's to name, which the alias says where it is declared.
	{
		rule: "structure/react-component-require-properties-type-suffix",
		files: map[string]string{
			"tsconfig.json": fingerprintRowConfiguration,
			fingerprintRowSchemaInterface: "export const shop = 'corner';\n// The value a schema describes.\n" +
				"export type SchemaOutputType<Schema> = { readonly name: string; of: Schema };\n",
			"source/emails/Types.ts": "import type { SchemaOutputType } from " +
				"'@nexus/source/schema/SchemaInterface';\n// What the email says.\n" +
				"export type WelcomeEmailType = SchemaOutputType<string>;\n",
			"source/emails/WelcomeEmail.tsx": "import type { WelcomeEmailType } from './Types';\n" +
				"export function WelcomeEmail(properties: WelcomeEmailType) {\n\treturn properties.name;\n}\n",
		},
		judged: "source/emails/WelcomeEmail.tsx",
		edited: map[string]string{
			"source/emails/Types.ts": "export type WelcomeEmailType = { readonly name: string };\n",
		},
	},
	// An icon has no words, and a component is one while its properties are an svg's, which its own file says.
	{
		rule: "structure/react-element-require-accessible-name",
		files: map[string]string{
			"tsconfig.json": fingerprintRowConfiguration,
			"types.d.ts": "declare namespace JSX {\n\tinterface Element { readonly kind: 'Element' }\n" +
				"\tinterface IntrinsicElements { [name: string]: any }\n}\n// React's own types.\n" +
				"declare module 'react' {\n\texport interface SVGAttributes { viewBox?: string }\n}\n",
			"source/CloseIcon.tsx": "import type { SVGAttributes } from 'react';\n// A cross.\n" +
				"export function CloseIcon(properties: SVGAttributes) {\n\treturn <svg {...properties} />;\n}\n",
			"source/CloseButton.tsx": "import { CloseIcon } from './CloseIcon';\n" +
				"export const closeButton = <button><CloseIcon /></button>;\n",
		},
		judged: "source/CloseButton.tsx",
		edited: map[string]string{
			"source/CloseIcon.tsx": "export function CloseIcon(properties: { size?: number }) {\n" +
				"\treturn <b>{properties.size}</b>;\n}\n",
		},
	},
	// Whether a hook is an Api's is the name it is declared by, which only its own file says.
	{
		rule:  "structure/consistency-require-api-hook-result-name",
		files: apiHookClaimFiles("useShelfApiRead", "ApiReadFunction"), judged: "Panel.tsx",
		edited: map[string]string{"Hooks.ts": apiHookClaimHooks("useShelfThing")},
	},
	// Whether it is given one of Nexus's functions is the class that function is made of, two files away.
	{
		rule:  "structure/consistency-require-api-hook-result-name",
		files: apiHookClaimFiles("useShelfApiRead", "ApiReadFunction"), judged: "Panel.tsx",
		edited: map[string]string{"Functions.ts": apiHookClaimFunctions("PlainFunction")},
	},
	// The older rule on a hook's result leaves the variables that rule judges, so it reads the same two declarations.
	{
		rule:  "structure/react-hook-require-result-naming",
		files: apiHookClaimFiles("useShelfThing", "ApiReadFunction"), judged: "Panel.tsx",
		edited: map[string]string{"Hooks.ts": apiHookClaimHooks("useShelfApiRead")},
	},
	{
		rule:  "structure/react-hook-require-result-naming",
		files: apiHookClaimFiles("useShelfApiRead", "PlainFunction"), judged: "Panel.tsx",
		edited: map[string]string{"Functions.ts": apiHookClaimFunctions("ApiReadFunction")},
	},
}

// apiHookClaimFiles is a page holding what a hook returns for an Api's function, with the hook declared by hook and the
// function made of class.
func apiHookClaimFiles(hook string, class string) map[string]string {
	return map[string]string{
		"tsconfig.json": fingerprintRowConfiguration,
		"Functions.ts":  apiHookClaimFunctions(class),
		"Hooks.ts":      apiHookClaimHooks(hook),
		"Apis.ts": "import { make } from './Functions';\n// What a shelf can do.\n" +
			"export const ShelfApi = { Read: make() };\n",
		"Panel.tsx": "import { useShelf } from './Hooks';\nimport { ShelfApi } from './Apis';\n" +
			"export function Panel() {\n\tconst widget = useShelf(ShelfApi.Read);\n\treturn widget;\n}\n",
	}
}

// apiHookClaimFunctions is a file whose make returns a class of the name given.
func apiHookClaimFunctions(class string) string {
	return "export const shop = 'corner';\n// A request that only reads.\nexport class " + class +
		" {\n\treadonly isRead = true;\n}\nexport const make = () => new " + class + "();\n"
}

// apiHookClaimHooks is a file that declares a hook by the name given and exports it as useShelf.
func apiHookClaimHooks(hook string) string {
	return "export const shop = 'corner';\n// What a shelf holds.\nfunction " + hook +
		"(given: object): string {\n\treturn String(given);\n}\nexport { " + hook + " as useShelf };\n"
}
