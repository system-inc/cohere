// Form (c) refuses an optional chain compared with `undefined`, which is true for a nullish `answer` too.
type Unread = { readonly outcome: 'Unread'; readonly words: string };
type Unscanned = { readonly outcome: 'Unscanned'; readonly words: string };
const answers: readonly (Unread | Unscanned | null)[] = [
    null,
    { outcome: 'Unscanned', words: 'b' },
    { outcome: 'Unread', words: 'a' },
];
const present = answers.filter((answer) => answer?.outcome !== undefined);
console.log(present.map((answer) => answer.words).join(' '));
