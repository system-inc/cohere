package main

// skippedGenerateSteps are the generators of cohere's that need what a clean checkout doesn't hold: each is declared so
// explain names it and a run says it wasn't regenerated, its step ending Skipped with what it needs. Each turns into
// a run, in generateSteps, once what it needs is installed or recorded where generate runs (#t6hxdcd).
var skippedGenerateSteps = []generateStep{
	{
		name:        "TailwindCollapse",
		description: "the collapse families and property order the canonical and class-order rules read",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindDescriptorBase",
		description: "the framework-invariant half of the descriptor table, shipped Go",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindFrameworkVariants",
		description: "Tailwind's variant registrations, shipped Go",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindStatics",
		description: "the static utilities every design system registers, shipped Go",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindSuggestions",
		description: "Tailwind's suggestion recipes that rebuild getClassList, shipped Go",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindClassList",
		description: "Tailwind's getClassList records for the public and synthetic themes",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindCandidate",
		description: "recorded candidate parses, in order, from Tailwind's parser",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindClassLiterals",
		description: "upstream's default selectors, and the class literals its listener reads for each case",
		skip:        "needs node with ESLint, better-tailwindcss and typescript-eslint's parser installed",
	},
	{
		name:        "TailwindClassOrder",
		description: "per-system registration tables for the class-order differential",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindCssParser",
		description: "recorded parse trees from Tailwind's CSS parser",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindDataType",
		description: "recorded data-type inferences from Tailwind",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindReadings",
		description: "the readings oracle, {order, count} per class per theme",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindSignatures",
		description: "Tailwind's signatures on the public theme beside the port's classification",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindSyntaxTree",
		description: "recorded compiled utility trees and their readings",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindTheme",
		description: "recorded resolved themes for the public and planted stylesheets",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindUtility",
		description: "recorded @utility evaluations for the Go evaluator",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindValueParser",
		description: "recorded node trees from Tailwind's value parser",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindVariant",
		description: "recorded variant orders over the planted and public trees",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindDescriptorTable",
		description: "the public theme's descriptor table, the oracle the lookup is held to",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindDescriptorContext",
		description: "the public theme's namespaces, keys, property order and per-declaration roots",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindFunctional",
		description: "recorded functional-value resolutions on the public theme",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindCanonicalSingles",
		description: "Tailwind's canonicalizer answer for each single class",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindStrictVariants",
		description: "goldens of the variants strict class order groups each class by",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "TailwindPlantedRepository",
		description: "the generated .tsx trees whose class lists the corpus measurements read",
		skip:        "needs node with Tailwind's installed modules",
	},
	{
		name:        "StringWidth",
		description: "the east-Asian-width and emoji tables Prettier's getStringWidth uses",
		skip:        "needs node with the Prettier fork's installed modules",
	},
	{
		name:        "RegexpNodeAnswers",
		description: "Node's RegExp answers for property escapes, as test recordings",
		skip:        "needs node whose Unicode version matches the property tables",
	},
	{
		name:        "OptionSchemas",
		description: "each ported rule's upstream options schema, and ajv-judged samples",
		skip:        "needs node with ESLint and every ported plugin installed",
	},
	{
		name:        "PolicyWords",
		description: "the English word list folder names are split by, and its licenses",
		skip:        "needs node with cspell's English and software-terms dictionaries installed",
	},
	{
		name:        "EslintCorpus",
		description: "each upstream rule test row with the authority's verdict",
		skip:        "needs node with ESLint and its plugins installed, and the network to fetch their tests",
	},
	{
		name:        "ReactFixtures",
		description: "React compiler's error-named fixtures vendored at a pinned commit",
		skip:        "needs the network to fetch React's compiler fixtures",
	},
	{
		name:        "ReleaseProfile",
		description: "the CPU profile a release's Go is compiled with",
		skip:        "needs a box with Adamic and Loom checked out at their pinned commits",
	},
	{
		name:        "UpstreamText",
		description: "the upstream text every copied file is held to, with licenses and SHA256SUMS",
		skip:        "needs the module cache and a Go distribution's source root",
	},
}
