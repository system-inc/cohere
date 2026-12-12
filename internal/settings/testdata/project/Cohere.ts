import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';

export default {
    extends: ['cohere:react', 'cohere:next', 'cohere:tailwind', 'cohere:system-inc/structure'],
    ignorePatterns: [
        {
            pattern: 'data/**',
            reason: 'What the project writes as it runs, not source.',
            kind: 'Generated',
        },
    ],
    overrides: [
        {
            files: ['modules/**'],
            reason: 'modules/** are command lines and servers, where fetch is the transport.',
            rules: {
                'structure/network-no-direct-fetch': 'off',
            },
        },
    ],
} satisfies CohereConfigurationInterface;
