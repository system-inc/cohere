class Label { readonly text = 'x'; }
const make: new () => void = Label;
const kept: new () => void = make;
void new kept();
