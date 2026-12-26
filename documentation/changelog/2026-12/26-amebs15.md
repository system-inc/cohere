`nexus/consistency-require-boolean-name` lets a boolean open with `evenIf` and what may hold, `evenIfShipped` or
`evenIfAnothersCard`, since such a name says to go ahead anyway, as `skipIfExists` says to stop. `evenIf` with nothing
after it, `evenRows` and `evenWhenShipped` are still asked for a question, and so is `evenIfOpen` on a component that
has an `onEvenIfOpenChange` beside it (#amebs15).
