package rules

// The files Structure's rows share: a theme with two variants, the module the settings name NetworkService's, and
// nexus's SchemaInterface module, which exports the schema output type through a barrel.
const (
	fingerprintRowButtonTheme     = "export interface ButtonVariantsInterface {\n    Ghost: string;\n    Outline: string;\n}\n"
	fingerprintRowNetwork         = "libraries/structure/source/services/network/NetworkService.ts"
	fingerprintRowNetworkExports  = "libraries/structure/source/services/network/NetworkExports.ts"
	fingerprintRowSchemaInterface = "libraries/nexus/source/schema/SchemaInterface.ts"
	fingerprintRowSchemaExports   = "libraries/nexus/source/schema/SchemaExports.ts"
	fingerprintRowSchemaTypes     = "libraries/nexus/source/schema/SchemaTypes.ts"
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
}
