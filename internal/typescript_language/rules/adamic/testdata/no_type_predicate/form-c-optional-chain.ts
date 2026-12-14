// Form (c): an inferred claim from `answer?.outcome === 'Unread'`, read as `answer != null && answer.outcome === 'Unread'`.
type Unread = { readonly outcome: 'Unread'; readonly words: string };
type Unscanned = { readonly outcome: 'Unscanned'; readonly words: string };
const answers: readonly (Unread | Unscanned | null)[] = [
    null,
    { outcome: 'Unscanned', words: 'b' },
    { outcome: 'Unread', words: 'a' },
];
const unread = answers.filter((answer) => answer?.outcome === 'Unread');
console.log(unread.map((answer) => answer.words).join(' '));
