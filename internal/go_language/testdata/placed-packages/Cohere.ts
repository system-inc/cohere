import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';

export default {
    go: {
        rules: {},
        placedPackages: [
            {
                files: ['oracles/testdata/main.go', 'oracles/rules/*/oracle.go', 'oracles/rules/delta/*.go'],
                module: 'tool',
                as: 'placed_oracle',
                tags: ['placedoracle'],
                reason: "Each oracle registers itself with the tool's internal registry, which only a package of the tool's module may import.",
            },
        ],
    },
} satisfies CohereConfigurationInterface;
