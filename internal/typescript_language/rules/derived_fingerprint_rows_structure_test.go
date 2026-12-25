package rules

// The files Structure's rows share: a theme with two variants, the module the settings name NetworkService's, and
// nexus's SchemaInterface module, which exports the schema output type through a barrel.
const (
	fingerprintRowTagTheme         = "libraries/structure/source/components/tags/TagTheme.ts"
	fingerprintRowTag              = "libraries/structure/source/components/tags/Tag.tsx"
	fingerprintRowTagKinds         = "libraries/structure/source/components/tags/Kinds.ts"
	fingerprintRowTagNames         = "export const TagVariants = ['Solid'] as const;\n"
	fingerprintRowTagImports       = "import type * as Theme from './TagTheme';\n"
	fingerprintRowTagDeclared      = "export function Tag(properties: { variant: string }): void {}\n"
	fingerprintRowTagUsed          = "export const a = <Tag variant=\"Brand\" />;\n"
	fingerprintRowNetwork          = "libraries/structure/source/services/network/NetworkService.ts"
	fingerprintRowNetworkExports   = "libraries/structure/source/services/network/NetworkExports.ts"
	fingerprintRowApiRead          = "libraries/structure/source/api/functions/hooks/useApiRead.ts"
	fingerprintRowApiWrite         = "libraries/structure/source/api/functions/hooks/useApiWrite.ts"
	fingerprintRowApollo           = "import { gql } from '@apollo/client';\nexport const Use = gql;\n"
	fingerprintRowSchemaInterface  = "libraries/nexus/source/schema/SchemaInterface.ts"
	fingerprintRowSchemaExports    = "libraries/nexus/source/schema/SchemaExports.ts"
	fingerprintRowTranslationsHook = "libraries/structure/source/localization/hooks/useTranslations.ts"
	fingerprintRowTranslates       = "export function useTranslations(): unknown {\n    return {};\n}\n"
	fingerprintRowNotifications    = "libraries/structure/source/components/notifications/NotificationsProvider.tsx"
	fingerprintRowNotifies         = "export interface NotificationInterface { title?: unknown; content?: unknown }\n" +
		"interface NotificationsContextInterface {\n" +
		"    addNotification: (notification: NotificationInterface) => void;\n}\n" +
		"export declare function useNotifications(): NotificationsContextInterface;\n"
	fingerprintRowSchemaTypes = "libraries/nexus/source/schema/SchemaTypes.ts"
)

// structureFingerprintRows are the rows of Structure's derived rules.
var structureFingerprintRows = []fingerprintRow{
	{
		rule:   "structure/react-element-no-anchor",
		data:   "whether the project can import what the finding names",
		files:  map[string]string{"tsconfig.json": fingerprintRowOwnSourceAlone, "source/Other.ts": "export {};\n"},
		judged: "source/Case.tsx",
		source: "export const page = <a href=\"/about\">About</a>;\n",
		edit:   writing("libraries/structure/source/components/navigation/Link.tsx", "export {};\n"),
	},
	{
		rule:   "structure/react-element-no-horizontal-rule",
		data:   "whether the project can import what the finding names",
		files:  map[string]string{"tsconfig.json": fingerprintRowOwnSourceAlone, "source/Other.ts": "export {};\n"},
		judged: "source/Case.tsx",
		source: "export const page = <hr />;\n",
		edit:   writing("libraries/structure/source/components/layout/HorizontalRule.tsx", "export {};\n"),
	},
	{
		rule:   "structure/storage-no-direct-local-storage",
		data:   "whether the project can import what the finding names",
		files:  map[string]string{"tsconfig.json": fingerprintRowOwnSourceAlone, "source/Other.ts": "export {};\n"},
		judged: "source/Case.ts",
		source: "export const kept = localStorage.getItem('kept');\n",
		edit:   writing("libraries/structure/source/services/local-storage/LocalStorageService.ts", "export {};\n"),
	},
	{
		rule:   "structure/network-no-direct-fetch",
		data:   "whether the project can import what the finding names",
		files:  map[string]string{fingerprintRowNetwork: "export const NetworkService = 1;\n"},
		judged: "source/Case.ts",
		source: "export const load = () => fetch('/orders');\n",
		edit:   writing("libraries/nexus/source/protocols/Http.ts", "export {};\n"),
		option: `{"networkServiceModule": "@structure/source/services/network/NetworkService"}`,
	},
	// What the program's themes say and which components are tied to them, where nothing the judged file imports moves.
	{
		rule: "structure/network-no-forbidden-import",
		data: "whether the project can import the Write hook the finding names",
		files: map[string]string{
			"tsconfig.json":       fingerprintRowOwnSourceAlone,
			fingerprintRowApiRead: "export {};\n",
		},
		judged: "source/Case.ts",
		source: fingerprintRowApollo,
		edit:   writing(fingerprintRowApiWrite, "export {};\n"),
	},
	{
		rule: "structure/network-no-forbidden-import",
		data: "whether the project can import the Read hook the finding names",
		files: map[string]string{
			"tsconfig.json":        fingerprintRowOwnSourceAlone,
			fingerprintRowApiWrite: "export {};\n",
		},
		judged: "source/Case.ts",
		source: fingerprintRowApollo,
		edit:   writing(fingerprintRowApiRead, "export {};\n"),
	},
	{
		rule:   "structure/network-no-forbidden-import",
		data:   "whether the project can import the NetworkService the finding names",
		files:  map[string]string{"tsconfig.json": fingerprintRowOwnSourceAlone, "source/Other.ts": "export {};\n"},
		judged: "source/Case.ts",
		source: fingerprintRowApollo,
		edit:   writing(fingerprintRowNetwork, "export {};\n"),
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "a value of another theme file with the same set",
		files: map[string]string{
			fingerprintRowTagTheme: fingerprintRowTagNames,
			fingerprintRowTag:      fingerprintRowTagImports + fingerprintRowTagDeclared,
			"libraries/structure/source/components/porch/TagTheme.ts": "export const TagVariants = ['Brand'] as const;\n",
		},
		judged: "libraries/structure/source/components/days/UseTag.tsx",
		source: "import { Tag } from '../tags/Tag';\n" + fingerprintRowTagUsed,
		edit: writing("libraries/structure/source/components/porch/TagTheme.ts",
			"export const TagVariants = ['Soft'] as const;\n"),
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "a theme file added",
		files: map[string]string{
			fingerprintRowTagTheme: fingerprintRowTagNames,
			fingerprintRowTag:      fingerprintRowTagImports + fingerprintRowTagDeclared,
		},
		judged: "libraries/structure/source/components/days/UseTag.tsx",
		source: "import { Tag } from '../tags/Tag';\n" + fingerprintRowTagUsed,
		edit: writing("libraries/structure/source/components/porch/TagTheme.ts",
			"export const TagVariants = ['Brand'] as const;\n"),
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "another theme file whose list can no longer be read",
		files: map[string]string{
			fingerprintRowTagTheme: fingerprintRowTagNames,
			fingerprintRowTag:      fingerprintRowTagImports + fingerprintRowTagDeclared,
			"libraries/structure/source/components/porch/TagTheme.ts": "export const TagVariants = ['Soft'] as const;\n",
		},
		judged: "libraries/structure/source/components/days/UseTag.tsx",
		source: "import { Tag } from '../tags/Tag';\n" + fingerprintRowTagUsed,
		edit: writing("libraries/structure/source/components/porch/TagTheme.ts",
			"export const TagVariants = ['Soft'];\n"),
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "a theme of its own for a component that took another's names",
		files: map[string]string{
			"libraries/structure/source/components/popovers/PopoverTheme.ts": "export const PopoverVariants = " +
				"['Plain'] as const;\n",
			"libraries/structure/source/components/tips/Tip.tsx": "import type * as Theme from " +
				"'../popovers/PopoverTheme';\nexport function Tip(properties: { variant: string }): void {}\n",
		},
		judged: "libraries/structure/source/components/days/UseTip.tsx",
		source: "import { Tip } from '../tips/Tip';\nexport const a = <Tip variant=\"Brand\" />;\n",
		edit: writing("libraries/structure/source/components/tips/TipTheme.ts",
			"export const TipVariants = ['Bright'] as const;\n"),
	},
	// The themes say of themselves whether a component takes their names, and import none of them.
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "the last component to import a theme, on the theme's own file",
		files: map[string]string{
			fingerprintRowTag: fingerprintRowTagImports + fingerprintRowTagDeclared,
		},
		judged: fingerprintRowTagTheme,
		source: fingerprintRowTagNames,
		edit:   writing(fingerprintRowTag, fingerprintRowTagDeclared),
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "one of two components that import their themes, on the theme's own file",
		files: map[string]string{
			fingerprintRowTag: fingerprintRowTagImports + fingerprintRowTagDeclared,
			"libraries/structure/source/components/lamps/LampTheme.ts": "export const LampVariants = ['Amber'] as const;\n",
			"libraries/structure/source/components/lamps/Lamp.tsx": "import type * as Theme from './LampTheme';\n" +
				"export function Lamp(properties: { variant: string }): void {}\n",
		},
		judged: fingerprintRowTagTheme,
		source: fingerprintRowTagNames,
		edit:   writing(fingerprintRowTag, fingerprintRowTagDeclared),
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "the first component under a theme's name, tied to none, on a file that uses none",
		files: map[string]string{
			fingerprintRowTagTheme: fingerprintRowTagNames,
		},
		judged: "source/Case.ts",
		source: "export const kept = 1;\n",
		edit:   writing(fingerprintRowTag, fingerprintRowTagDeclared),
	},
	// What the judged file's tag leads to, which its imports hold.
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "a value of the theme its tag leads to",
		files: map[string]string{
			fingerprintRowTagTheme: fingerprintRowTagNames,
			fingerprintRowTag:      fingerprintRowTagImports + fingerprintRowTagDeclared,
		},
		judged:     "libraries/structure/source/components/days/UseTag.tsx",
		source:     "import { Tag } from '../tags/Tag';\n" + fingerprintRowTagUsed,
		edit:       writing(fingerprintRowTagTheme, "export const TagVariants = ['Solid', 'Brand'] as const;\n"),
		movesTypes: true,
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "a value of an interface its tag leads to",
		files: map[string]string{
			fingerprintRowTagTheme: fingerprintRowTagNames,
			fingerprintRowTag:      fingerprintRowTagImports + fingerprintRowTagDeclared,
		},
		judged:     "libraries/structure/source/components/days/UseTag.tsx",
		source:     "import { Tag } from '../tags/Tag';\n" + fingerprintRowTagUsed,
		edit:       writing(fingerprintRowTagTheme, "export interface TagVariantsInterface {\n    Brand: string;\n}\n"),
		movesTypes: true,
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "whether its component imports the theme",
		files: map[string]string{
			fingerprintRowTagTheme: fingerprintRowTagNames,
			fingerprintRowTag:      fingerprintRowTagImports + fingerprintRowTagDeclared,
		},
		judged:     "libraries/structure/source/components/days/UseTag.tsx",
		source:     "import { Tag } from '../tags/Tag';\n" + fingerprintRowTagUsed,
		edit:       writing(fingerprintRowTag, fingerprintRowTagDeclared),
		movesTypes: true,
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "that its component imports the theme again",
		files: map[string]string{
			fingerprintRowTagTheme: fingerprintRowTagNames,
			fingerprintRowTag:      fingerprintRowTagDeclared,
		},
		judged:     "libraries/structure/source/components/days/UseTag.tsx",
		source:     "import { Tag } from '../tags/Tag';\n" + fingerprintRowTagUsed,
		edit:       writing(fingerprintRowTag, fingerprintRowTagImports+fingerprintRowTagDeclared),
		movesTypes: true,
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "the component a barrel gives",
		files: map[string]string{
			fingerprintRowTagTheme: fingerprintRowTagNames,
			fingerprintRowTag:      fingerprintRowTagImports + fingerprintRowTagDeclared,
			"libraries/structure/source/components/days/Kit.ts":  "export { Tag } from '../tags/Tag';\n",
			"libraries/structure/source/components/days/Day.tsx": "export function Day(): void {}\n",
		},
		judged: "libraries/structure/source/components/days/UseTag.tsx",
		source: "import { Tag } from './Kit';\n" + fingerprintRowTagUsed,
		edit: writing("libraries/structure/source/components/days/Kit.ts",
			"export { Day as Tag } from './Day';\n"),
		movesTypes: true,
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "the name its component is declared under",
		files: map[string]string{
			fingerprintRowTagTheme: fingerprintRowTagNames,
			fingerprintRowTag:      fingerprintRowTagImports + fingerprintRowTagDeclared,
		},
		judged: "libraries/structure/source/components/days/UseTag.tsx",
		source: "import { Tag } from '../tags/Tag';\n" + fingerprintRowTagUsed,
		edit: writing(fingerprintRowTag,
			fingerprintRowTagImports+"function Day(): void {}\nexport { Day as Tag };\n"),
		movesTypes: true,
	}, {
		rule: "structure/boundary-no-project-theme-value",
		data: "a string in the type of a component's property",
		files: map[string]string{
			"tsconfig.json":        fingerprintRowConfiguration,
			fingerprintRowTagTheme: fingerprintRowTagNames,
			fingerprintRowTagKinds: "export type Kind = 'Brand';\n",
			fingerprintRowTag: fingerprintRowTagImports + "import type { Kind } from './Kinds';\n" +
				"export function Tag(properties: { variant: Kind }): void {}\n",
		},
		judged:     "libraries/structure/source/components/days/Row.tsx",
		source:     "import { Tag } from '../tags/Tag';\n" + fingerprintRowTagUsed,
		edit:       writing(fingerprintRowTagKinds, "export type Kind = 'Bold';\n"),
		movesTypes: true,
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "a property a library file nobody imports adds to a component",
		files: map[string]string{
			"tsconfig.json":        fingerprintRowConfiguration,
			fingerprintRowTagTheme: fingerprintRowTagNames,
			fingerprintRowTag: fingerprintRowTagImports + "export interface TagProperties {\n    label?: string;\n}\n" +
				"export function Tag(properties: TagProperties): void {}\n",
		},
		judged: "libraries/structure/source/components/days/Row.tsx",
		source: "import { Tag } from '../tags/Tag';\n" + fingerprintRowTagUsed,
		edit: writing("libraries/structure/source/components/tags/TagExtras.ts",
			"import './Tag';\ndeclare module './Tag' {\n    interface TagProperties {\n        variant?: 'Brand';\n"+
				"    }\n}\n"),
		movesTypes: true,
	},

	{
		rule: "structure/boundary-no-project-theme-value",
		data: "a second component at the path it imports",
		files: map[string]string{
			fingerprintRowTagTheme: fingerprintRowTagNames,
			fingerprintRowTag:      fingerprintRowTagImports + fingerprintRowTagDeclared,
		},
		judged: "libraries/structure/source/components/days/UseTag.tsx",
		source: "import { Tag } from '../tags/Tag';\n" + fingerprintRowTagUsed,
		edit: writing("libraries/structure/source/components/tags/Tag.ts",
			"export function Tag(properties: { variant: string }): void {}\n"),
		movesTypes: true,
	},
	{
		rule: "structure/network-no-direct-fetch",
		data: "a barrel between the settings' module and NetworkService",
		files: map[string]string{
			fingerprintRowNetwork:        "export * from './NetworkExports';\n",
			fingerprintRowNetworkExports: "export {};\n",
		},
		judged: "source/orders/Orders.ts",
		source: "export const load = () => fetch('/orders');\n",
		option: `{"networkServiceModule": "@structure/source/services/network/NetworkService"}`,
		edit:   writing(fingerprintRowNetworkExports, "export const NetworkService = 1;\n"),
	},
	{
		rule: "structure/react-component-require-properties-type-suffix",
		data: "a barrel between SchemaInterface.ts and SchemaOutputType",
		files: map[string]string{
			fingerprintRowSchemaInterface: "export * from './SchemaExports';\n",
			fingerprintRowSchemaExports:   "export type { SchemaOutputType } from './SchemaTypes';\n",
			fingerprintRowSchemaTypes:     "export type SchemaOutputType<Schema> = { readonly name: string; of: Schema };\n",
		},
		judged: "source/emails/WelcomeEmail.tsx",
		source: "import type { SchemaOutputType } from '@nexus/source/schema/SchemaTypes';\n" +
			"type WelcomeEmailType = SchemaOutputType<string>;\n" +
			"export function WelcomeEmail(properties: WelcomeEmailType) {\n    return properties.name;\n}\n",
		edit: writing(fingerprintRowSchemaExports, "export {};\n"),
	},
	{
		rule:   "structure/network-no-direct-fetch",
		data:   "the file the settings' module maps to",
		judged: "source/orders/Orders.ts",
		source: "export const load = () => fetch('/orders');\n",
		option: `{"networkServiceModule": "@structure/source/services/network/NetworkService"}`,
		edit:   writing(fingerprintRowNetwork, "export const NetworkService = 1;\n"),
	},
	{
		rule: "structure/react-component-require-properties-type-suffix",
		data: "what an alias two files away names",
		files: map[string]string{
			fingerprintRowSchemaInterface: "export type SchemaOutputType<Schema> = { readonly name: string; of: Schema };\n",
			"source/emails/Types.ts":      "export type { WelcomeEmailType } from './Deep';\n",
			"source/emails/Deep.ts": "import type { SchemaOutputType } from '@nexus/source/schema/SchemaInterface';\n" +
				"export type WelcomeEmailType = SchemaOutputType<string>;\n",
		},
		judged: "source/emails/WelcomeEmail.tsx",
		source: "import type { WelcomeEmailType } from './Types';\n" +
			"export function WelcomeEmail(properties: WelcomeEmailType) {\n    return properties.name;\n}\n",
		edit:       writing("source/emails/Deep.ts", "export type WelcomeEmailType = { readonly name: string };\n"),
		movesTypes: true,
	},
	{
		rule:   "structure/localization-no-literal-text",
		data:   "the file the translations hook maps to",
		judged: "source/pages/Page.tsx",
		source: "export const page = <h1>Welcome</h1>;\n",
		edit:   writing(fingerprintRowTranslationsHook, fingerprintRowTranslates),
	},
	{
		rule: "structure/localization-no-literal-text",
		data: "which file declares the notifications hook an import reaches",
		files: map[string]string{
			fingerprintRowTranslationsHook: fingerprintRowTranslates,
			fingerprintRowNotifications:    fingerprintRowNotifies,
			"source/LookAlike.ts":          fingerprintRowNotifies,
			"source/Hooks.ts":              "export { useNotifications } from './Chosen';\n",
			"source/Chosen.ts":             "export { useNotifications } from './LookAlike';\n",
		},
		judged: "source/pages/Page.tsx",
		source: "import { useNotifications } from '../Hooks';\nexport function save(): void {\n" +
			"    const notifications = useNotifications();\n" +
			"    notifications.addNotification({ title: 'Saved' });\n}\n",
		edit: writing("source/Chosen.ts", "export { useNotifications } from "+
			"'@structure/source/components/notifications/NotificationsProvider';\n"),
		movesTypes: true,
	},
}
