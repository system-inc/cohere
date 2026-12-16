const make: { (): void } = () => 'x';
const kept: () => void = make;
kept();
