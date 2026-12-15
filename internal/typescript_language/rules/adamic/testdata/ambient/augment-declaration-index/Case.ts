import { make } from "./library.js";
declare module "./library.js" { interface Box { [key: string]: string } }
for (const value of Object.values(make())) value.toUpperCase();
