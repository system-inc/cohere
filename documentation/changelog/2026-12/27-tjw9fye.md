`nexus/consistency-require-schema-field-by-reference` judges `Schema.literal(['Day', 'Night'])` as it does
`Schema.literal('Day', 'Night')` (#tjw9fye). An array is one argument, so several values handed over that way passed as
a union's tag. It goes by the argument's type, so an array a name holds or a call returns counts too, as in
`Schema.literal(Object.values(PostStatusKind))`. One value, bare or alone in an array, is still a tag and passes.
