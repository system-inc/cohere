A `tsconfig.json` saved while cohere is starting no longer hides errors from the runs after it (#fnxg0d6). cohere read
the file once to check your code and again to name what it kept of the answers, so a save between the two left the old
options' answers under the new ones: turning `strict` on just as a run began could leave every cached run saying there
were no type errors, until something changed again. What a run keeps is now named by the bytes it checked with, for the
tsconfig, each file it extends, each project it references, a runtime's own, and your settings files. One deleted during
a run no longer leaves its answers behind either, and one an `extends` named before it was there is read once it is. The
first run after the update starts without its cache.
