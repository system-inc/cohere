package rules

// The files Structure's rows share: a theme with two variants, the module the settings name NetworkService's, and
// nexus's SchemaInterface module, which exports the schema output type through a barrel.
const (
	fingerprintRowButtonTheme      = "export interface ButtonVariantsInterface {\n    Ghost: string;\n    Outline: string;\n}\n"
	fingerprintRowNetwork          = "libraries/structure/source/services/network/NetworkService.ts"
	fingerprintRowNetworkExports   = "libraries/structure/source/services/network/NetworkExports.ts"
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
		rule: "structure/boundary-no-project-theme-value",
		data: "a value of a theme interface",
		files: map[string]string{
			"libraries/structure/source/components/buttons/ButtonTheme.ts": fingerprintRowButtonTheme,
		},
		judged: "libraries/structure/source/components/buttons/UseButton.tsx",
		source: "export const a = <Button variant=\"Ghost\" />;\n",
		edit: writing("libraries/structure/source/components/buttons/ButtonTheme.ts",
			"export interface ButtonVariantsInterface {\n    Outline: string;\n}\n"),
	},
	{
		rule: "structure/boundary-no-project-theme-value",
		data: "a theme file",
		files: map[string]string{
			"libraries/structure/source/components/buttons/ButtonTheme.ts": fingerprintRowButtonTheme,
		},
		judged: "libraries/structure/source/components/cards/UseCard.tsx",
		source: "export const a = <Card variant=\"Ghost\" />;\n",
		edit: writing("libraries/structure/source/components/cards/CardTheme.ts",
			"export interface CardVariantsInterface {\n    Plain: string;\n}\n"),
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
