import { fallback } from "./library.js";
declare module "./library.js" { interface Box { extra?: string } const fallback: Box; }
fallback.size.toFixed();
