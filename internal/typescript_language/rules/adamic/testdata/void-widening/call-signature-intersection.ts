type Labelled = { (): void } & { readonly label: string };
const make: Labelled = Object.assign(() => 'x', { label: 'step' });
const wider: () => number | void = make;
const next = wider();
if (next) console.log(next.toFixed(1));
