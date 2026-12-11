import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';

export default {
    go: {
        rules: {
            'cohere-go/consistency-no-long-file': ['error', { max: 40 }],
        },
    },
} satisfies CohereConfigurationInterface;
