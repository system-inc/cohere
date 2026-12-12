import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';

export default {
    ignorePatterns: [
        {
            pattern: 'mixed/vendored.go',
            reason: 'One vendored file beside a kept one in a single package, kept byte for byte.',
            kind: 'ThirdParty',
        },
    ],
    rules: {},
} satisfies CohereConfigurationInterface;
