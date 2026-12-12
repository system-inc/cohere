import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';

export default {
    ignorePatterns: [
        {
            pattern: 'libraries/typescript_go/**',
            reason: "The TypeScript submodule, system-inc/TypeScript on its adamic branch: upstream's typescript-go with the house's patches, tested upstream, and in go.work, so the Go engine would lint it without this entry.",
            kind: 'ThirdParty',
        },
        {
            pattern: 'adamic/**',
            reason: "cohere written in Adamic, copied from adamic's stage1 at adamic 7cd9a8fbe7 (#sh1e777), sits here untouched until Adamic is ready: Kirk's word, Dec 6. It type-checks only against Adamic's prelude and runs only through the Adamic compiler, and cohere neither pins Adamic nor runs it, so nothing here can judge it whole. Adamic is ready, and cohere starts judging the port, when Adamic lowers tsc and passes all of TypeScript's tests, the bar on #3xnakvg; this entry goes then. Its Go tests and their data stay in adamic's history at 7cd9a8fbe7 until that day.",
            kind: 'Input',
        },
    ],
    go: {
        rules: {},
        targets: ['freebsd/arm64'],
    },
} satisfies CohereConfigurationInterface;
