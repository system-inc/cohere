interface Delayed { (): void; readonly cancel: () => void }
const delayed: Delayed = Object.assign(() => 'x', { cancel: () => undefined });
function onFrame() { }
const idle = Number('1');
const make = idle > 0 ? delayed : onFrame;
const wider: () => number | void = make;
const next = wider();
if (next) console.log(next.toFixed(1));
