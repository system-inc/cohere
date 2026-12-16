function make(): void;
function make(value: number): void;
function make(value?: number) { return value ?? 'x'; }
const kept: () => void = make;
kept();
