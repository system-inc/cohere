import Foundation
import SwiftParser
import SwiftSyntax

/*
 Whether an executable target's entry runs an app, read from its syntax (#bd30r28). SwiftPM spells an app and a
 command-line tool the same way (`executableTarget`), and so does an Xcode `tool` target read as SwiftPM's words.
 Importing a framework makes nothing an app: Scratchpad's `Checks`, a test runner whose stdout is its interface, imports
 AppKit to drive text views, and an import test read it as an app and called its 635 prints findings. Running one does.
 An entry runs an app when the target holds any of:

 - a `@main` type conforming to SwiftUI's `App`, to `NSApplicationDelegate` or to `UIApplicationDelegate`, in its own
   declaration or in an extension of it;
 - a delegate marked `@NSApplicationMain` or `@UIApplicationMain`, the attributes `@main` replaced;
 - a call to `NSApplicationMain` or `UIApplicationMain`;
 - a `run()` of the shared application: `NSApplication.shared.run()`, `NSApp.run()`, or a run of a name bound to either.

 Every file of the target is read, in every branch of every `#if`, since an entry's `main()` may start the app from
 another file. When the entry cannot be read, the target stays an app, so a doubt fails toward a finding and never
 toward silence: a file that is no UTF-8 or that the parser could not read whole may hold the entry, and a target
 with no `main.swift`, no top-level code and no `@main` type has an entry this reading did not find.
 */
enum ApplicationEntry {
    /* The protocols a `@main` type conforms to when it is an app's entry, by their last name. */
    static let applicationProtocols: Set<String> = ["App", "NSApplicationDelegate", "UIApplicationDelegate"]
    /* The functions that run an app's event loop, and the attributes that made a delegate an entry before `@main`. */
    static let applicationMains: Set<String> = ["NSApplicationMain", "UIApplicationMain"]

    static func runsApplication(_ sources: [URL]) -> Bool {
        let visitor = Visitor(viewMode: .sourceAccurate)
        var entryFound = false
        for source in sources {
            guard let text = try? String(contentsOf: source, encoding: .utf8) else { return true }
            let tree = Parser.parse(source: text)
            if tree.hasError {
                return true
            }
            visitor.walk(tree)
            entryFound =
                entryFound || source.lastPathComponent == "main.swift"
                || StandaloneScript.hasTopLevelCode(tree.statements)
        }
        if visitor.runsLoop || !visitor.runReceivers.isDisjoint(with: visitor.sharedApplicationNames) {
            return true
        }
        if visitor.mainTypes.contains(where: { mainType in
            !visitor.conformances[mainType, default: []].isDisjoint(with: Self.applicationProtocols)
        }) {
            return true
        }
        /* No app was found, so the target is a tool when its entry was, and an app when its entry is still unread. */
        return !entryFound && visitor.mainTypes.isEmpty
    }

    /* What the target's files declare and call, gathered across all of them, since an extension or a binding may sit in another. */
    final class Visitor: SyntaxVisitor {
        /* The types marked `@main`. */
        private(set) var mainTypes: Set<String> = []
        /* Every protocol and class each type names in its declaration's or an extension's inheritance clause, by last name. */
        private(set) var conformances: [String: Set<String>] = [:]
        /* Whether a call or an attribute that runs an app's event loop was found. */
        private(set) var runsLoop = false
        /* The names bound to the shared application, by `= NSApplication.shared`, `= NSApp` or a type of `NSApplication`. */
        private(set) var sharedApplicationNames: Set<String> = []
        /* The names a `run()` was called on: `application` in `application.run()` or `self.application.run()`. */
        private(set) var runReceivers: Set<String> = []

        override func visit(_ node: StructDeclSyntax) -> SyntaxVisitorContinueKind {
            record(node.attributes, node.name.text, node.inheritanceClause)
        }

        override func visit(_ node: ClassDeclSyntax) -> SyntaxVisitorContinueKind {
            record(node.attributes, node.name.text, node.inheritanceClause)
        }

        override func visit(_ node: EnumDeclSyntax) -> SyntaxVisitorContinueKind {
            record(node.attributes, node.name.text, node.inheritanceClause)
        }

        override func visit(_ node: ActorDeclSyntax) -> SyntaxVisitorContinueKind {
            record(node.attributes, node.name.text, node.inheritanceClause)
        }

        override func visit(_ node: ExtensionDeclSyntax) -> SyntaxVisitorContinueKind {
            guard let name = ApplicationEntry.names(of: node.extendedType).last else { return .visitChildren }
            return record([], name, node.inheritanceClause)
        }

        override func visit(_ node: FunctionCallExprSyntax) -> SyntaxVisitorContinueKind {
            if let called = ApplicationEntry.lastName(of: node.calledExpression),
                ApplicationEntry.applicationMains.contains(called)
            {
                runsLoop = true
            }
            if let member = node.calledExpression.as(MemberAccessExprSyntax.self),
                member.declName.baseName.text == "run",
                node.arguments.isEmpty, node.trailingClosure == nil, let base = member.base
            {
                if ApplicationEntry.isSharedApplication(base) {
                    runsLoop = true
                }
                else if let receiver = ApplicationEntry.lastName(of: base) {
                    runReceivers.insert(receiver)
                }
            }
            return .visitChildren
        }

        override func visit(_ node: PatternBindingSyntax) -> SyntaxVisitorContinueKind {
            if let name = node.pattern.as(IdentifierPatternSyntax.self)?.identifier.text {
                let typed =
                    node.typeAnnotation.map { ApplicationEntry.names(of: $0.type).last == "NSApplication" } ?? false
                let assigned = node.initializer.map { ApplicationEntry.isSharedApplication($0.value) } ?? false
                if typed || assigned {
                    sharedApplicationNames.insert(name)
                }
            }
            return .visitChildren
        }

        private func record(
            _ attributes: AttributeListSyntax,
            _ name: String,
            _ inheritance: InheritanceClauseSyntax?,
        ) -> SyntaxVisitorContinueKind {
            for attribute in attributes {
                guard
                    let attributeName = attribute.as(AttributeSyntax.self).flatMap({
                        ApplicationEntry.names(of: $0.attributeName).last
                    })
                else { continue }
                if attributeName == "main" {
                    mainTypes.insert(name)
                }
                if ApplicationEntry.applicationMains.contains(attributeName) {
                    runsLoop = true
                }
            }
            for inherited in inheritance?.inheritedTypes ?? [] {
                conformances[name, default: []].formUnion(ApplicationEntry.names(of: inherited.type))
            }
            return .visitChildren
        }
    }

    /*
     The last name of each type a type expression names: `App` for `SwiftUI.App`, both for `NSObject & NSApplicationDelegate`,
     and the type under an attribute (`@preconcurrency NSApplicationDelegate`) or an unwrap (`NSApplication!`).
     */
    static func names(of type: TypeSyntax) -> [String] {
        if let identifier = type.as(IdentifierTypeSyntax.self) {
            return [identifier.name.text]
        }
        if let member = type.as(MemberTypeSyntax.self) {
            return [member.name.text]
        }
        if let attributed = type.as(AttributedTypeSyntax.self) {
            return names(of: attributed.baseType)
        }
        if let composition = type.as(CompositionTypeSyntax.self) {
            return composition.elements.flatMap { names(of: $0.type) }
        }
        if let unwrapped = type.as(ImplicitlyUnwrappedOptionalTypeSyntax.self) {
            return names(of: unwrapped.wrappedType)
        }
        if let optional = type.as(OptionalTypeSyntax.self) {
            return names(of: optional.wrappedType)
        }
        return []
    }

    /* The last name an expression reaches: `NSApplicationMain`, `AppKit.NSApplicationMain`, `application` in `self.application`. */
    static func lastName(of expression: ExprSyntax) -> String? {
        if let reference = expression.as(DeclReferenceExprSyntax.self) {
            return reference.baseName.text
        }
        if let member = expression.as(MemberAccessExprSyntax.self) {
            return member.declName.baseName.text
        }
        if let unwrapped = expression.as(ForceUnwrapExprSyntax.self) {
            return lastName(of: unwrapped.expression)
        }
        if let chained = expression.as(OptionalChainingExprSyntax.self) {
            return lastName(of: chained.expression)
        }
        return nil
    }

    /* Whether an expression is the shared application: `NSApp`, `NSApplication.shared` or `AppKit.NSApplication.shared`. */
    static func isSharedApplication(_ expression: ExprSyntax) -> Bool {
        if let unwrapped = expression.as(ForceUnwrapExprSyntax.self) {
            return isSharedApplication(unwrapped.expression)
        }
        if let chained = expression.as(OptionalChainingExprSyntax.self) {
            return isSharedApplication(chained.expression)
        }
        if let reference = expression.as(DeclReferenceExprSyntax.self) {
            return reference.baseName.text == "NSApp"
        }
        guard let member = expression.as(MemberAccessExprSyntax.self), member.declName.baseName.text == "shared",
            let base = member.base
        else { return false }
        return lastName(of: base) == "NSApplication"
    }
}
