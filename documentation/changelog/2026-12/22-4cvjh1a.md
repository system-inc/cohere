Swift types are checked on Xcode 26.6 (Swift 6.3) again. From 0.2.515, `cohere` in a Swift package there never ran the
Swift compiler: it reported a type error at the package's own Package.swift, "the build server's build/initialize exited
before answering: error: Build server requires --build-system swiftbuild", and exited 1, whatever the package held. The
error was cohere's, not the package's, and no Swift file's types were checked, so a clean lint there said nothing about
them. Swift 6.4 was never affected. cohere now names the build system in the one form both take, and no setting changes
(#4cvjh1a).
