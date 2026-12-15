import { make } from "./library.js";
interface Labelled { readonly label: string }
declare module "./library.js" { interface Box extends Labelled {} }
make().label.length;
