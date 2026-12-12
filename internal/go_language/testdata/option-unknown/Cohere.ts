import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';

export default {
    go: {
        rules: {
            'cohere-go/correctness-report-limit': ['error', { nope: true }],
        },
    },
} satisfies CohereConfigurationInterface;
