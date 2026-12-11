import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';

export default {
    go: {
        rules: {
            'cohere-go/printf': 'off',
            'cohere-go/nilness': 'warn',
        },
    },
} satisfies CohereConfigurationInterface;
