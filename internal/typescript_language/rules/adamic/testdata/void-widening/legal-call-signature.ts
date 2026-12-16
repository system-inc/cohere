interface Callback { (): void }
const make: Callback = () => 'x';
const kept: () => void = make;
kept();
