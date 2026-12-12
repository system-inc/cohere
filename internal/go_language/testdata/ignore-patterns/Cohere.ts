import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';

export default {
    ignorePatterns: [
        {
            pattern: 'vendored/plain/**',
            reason: 'A plain glob over vendored code, kept byte for byte.',
            kind: 'ThirdParty',
        },
        {
            pattern: 'vendored/{brace,other}/**',
            reason: 'A brace list over vendored code, kept byte for byte.',
            kind: 'ThirdParty',
        },
    ],
    rules: {},
} satisfies CohereConfigurationInterface;
