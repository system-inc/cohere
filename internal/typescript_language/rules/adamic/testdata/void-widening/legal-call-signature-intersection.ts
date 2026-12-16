type Labelled = { (): void } & { readonly label: string };
const make: Labelled = Object.assign(() => 'x', { label: 'step' });
const kept: () => void = make;
kept();
