class Label { readonly text = 'x'; }
const make: new () => void = Label;
const wider: new () => number | void = make;
const next = new wider();
if (next) console.log(next.toFixed(1));
