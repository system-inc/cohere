import Foundation
import SwiftSyntax

/*
 Which files the typed rules leave alone when code of ours does not type-check, under `--lint`, whose run is not stopped
 by a type error (#qbwphz7).

 The compiler reports an error once, where the broken code is. In a file that only uses the broken declaration it says
 nothing, and the names whose types hang on it are recorded wrongly or not at all, so a typed rule would find nothing
 there and look clean. So a file is judged only when it has no error itself and spells no name a broken file declares,
 followed from file to file: a file that spells such a name is reached, and the names it declares reach others.

 Read by name alone, over every file of ours, since the compiler's answer is what cannot be trusted here. A value of a
 broken or reached type gets into a file only through some declaration, and following the names finds it: either the
 file spells that declaration's name, or the declaration is in a file that spells the type and is reached itself. So a
 name shared by chance reaches a file for nothing, and that file is said not to be judged, never called clean.

 What reaches a file with no name to spell is given one:
 - an operator is its token, and a file spells each operator it applies;
 - a subscript or an initializer is its type's, whose name its file declares, an extension's included. `[Int]`, `Int?`
   and a literal list or dictionary spell the types they are sugar for. A subscript in an extension or a protocol may be
   used on a type nobody spells, so there every subscript in a file spells it;
 - what an extension adds to a string's interpolation is spelled by every interpolation;
 - a conformance an extension gives a type that is not ours also declares the protocols it names.

 Some code makes names nobody can read here: a macro at the top of a file, one attached to a declaration there, an
 extension or a protocol that makes its type callable or gives it members looked up by name, and a tree the parser could
 not read whole. A broken or reached file holding one reaches every file.

 What is private to its file reaches none, and a standalone script is a module of its own, which reaches nothing and is
 reached by nothing.
 */
struct TypeErrorReach {
    /* The files the typed rules leave alone, by path: the broken ones among `files`, and every one they reach. */
    static func files(broken: Set<String>, among files: [ParsedFile]) -> Set<String> {
        var reached = broken.intersection(files.map(\.url.path))
        let shared = files.filter { $0.scriptPlatform == nil }
        guard shared.contains(where: { reached.contains($0.url.path) }) else { return reached }

        let declarations = shared.map(Declarations.init(of:))
        let types = declarations.reduce(into: Set<String>()) { $0.formUnion($1.types) }
        var spelling: [String: [Int]] = [:]
        for (index, file) in shared.enumerated() {
            for name in Spellings.names(in: file) {
                spelling[name, default: []].append(index)
            }
        }
        var pending = shared.indices.filter { reached.contains(shared[$0].url.path) }
        var followed: Set<String> = []
        while let index = pending.popLast() {
            let declared = declarations[index]
            /* An attribute that names a type of ours is a property wrapper, a result builder or a global actor, which adds no name. */
            guard !declared.reachesEveryFile, declared.attributes.isSubset(of: types) else {
                return reached.union(shared.map(\.url.path))
            }
            var names = declared.names
            for conformance in declared.conformances where !types.contains(conformance.type) {
                names.formUnion(conformance.protocols)
            }
            for name in names where followed.insert(name).inserted {
                for user in spelling[name] ?? [] where reached.insert(shared[user].url.path).inserted {
                    pending.append(user)
                }
            }
        }
        return reached
    }

    /* The name a file spells by any subscript, and one declares by a subscript in an extension or a protocol. */
    static let subscripting = "subscript"
    /* What a string's interpolation calls, which is what an extension adds to it. */
    static let interpolation = "appendInterpolation"

    /* Each file's spelled names: its identifiers, the operators it applies, and what its syntax stands for. */
    final class Spellings: SyntaxVisitor {
        private var found: Set<String> = []

        static func names(in file: ParsedFile) -> Set<String> {
            let visitor = Spellings(viewMode: .sourceAccurate)
            visitor.walk(file.tree)
            return visitor.found.union(UnusedDeclarations.names(in: Syntax(file.tree)))
        }

        override func visit(_ token: TokenSyntax) -> SyntaxVisitorContinueKind {
            switch token.tokenKind {
                case .binaryOperator(let text), .prefixOperator(let text), .postfixOperator(let text):
                    found.insert(text)
                default:
                    break
            }
            return .skipChildren
        }

        override func visit(_ node: SubscriptCallExprSyntax) -> SyntaxVisitorContinueKind {
            spell(subscripting)
        }

        override func visit(_ node: KeyPathSubscriptComponentSyntax) -> SyntaxVisitorContinueKind {
            spell(subscripting)
        }

        override func visit(_ node: ExpressionSegmentSyntax) -> SyntaxVisitorContinueKind {
            spell(interpolation)
        }

        override func visit(_ node: ArrayTypeSyntax) -> SyntaxVisitorContinueKind {
            spell("Array")
        }

        override func visit(_ node: ArrayExprSyntax) -> SyntaxVisitorContinueKind {
            spell("Array")
        }

        override func visit(_ node: DictionaryTypeSyntax) -> SyntaxVisitorContinueKind {
            spell("Dictionary")
        }

        override func visit(_ node: DictionaryExprSyntax) -> SyntaxVisitorContinueKind {
            spell("Dictionary")
        }

        override func visit(_ node: OptionalTypeSyntax) -> SyntaxVisitorContinueKind {
            spell("Optional")
        }

        private func spell(_ name: String) -> SyntaxVisitorContinueKind {
            found.insert(name)
            return .visitChildren
        }
    }

    /*
     What one file declares that another can name: every declaration not private to the file, members included, in every
     branch of an `#if`. What a function's body, a closure or a property's value holds is that code's own.
     */
    final class Declarations: SyntaxVisitor {
        private(set) var names: Set<String> = []
        /* The types it declares, extensions left out. */
        private(set) var types: Set<String> = []
        /* The protocols each extension names in its inheritance clause, with the type it extends. */
        private(set) var conformances: [(type: String, protocols: Set<String>)] = []
        /* The attributes on its declarations outside any type that may be a macro's, which may declare names beside them. */
        private(set) var attributes: Set<String> = []
        private(set) var reachesEveryFile = false
        /* One entry for each type or extension the walk is inside, true for an extension or a protocol, which adds to types this file need not name. */
        private var enclosing: [Bool] = []

        /* The freestanding macros that declare nothing another file can name. */
        private static let namelessMacros: Set<String> = ["Preview", "warning", "error"]
        /* The attributes the compiler, the testing library and SwiftData read, none of which declares a name beside its declaration. */
        private static let knownAttributes = UnusedDeclarations.Collector.knownAttributes
            .union(UnusedDeclarations.Collector.objectiveCAttributes)
            .union(["main", "Test", "Suite", "Model", "globalActor", "_spi", "_exported"])

        init(of file: ParsedFile) {
            super.init(viewMode: .sourceAccurate)
            guard !file.tree.hasError else {
                reachesEveryFile = true
                return
            }
            walk(file.tree)
        }

        /* Notes a declaration's attributes, and says whether another file can name it. */
        private func isVisible(_ modifiers: DeclModifierListSyntax, _ attributes: AttributeListSyntax) -> Bool {
            guard !UnusedDeclarations.Collector.isFileScoped(modifiers) else { return false }
            if enclosing.isEmpty {
                self.attributes.formUnion(
                    UnusedDeclarations.Collector.attributeNames(attributes).subtracting(Self.knownAttributes)
                )
            }
            return true
        }

        private func declare(_ name: TokenSyntax) {
            names.insert(name.text.trimmingCharacters(in: ["`"]))
        }

        private func enter(
            _ name: TokenSyntax,
            _ modifiers: DeclModifierListSyntax,
            _ attributes: AttributeListSyntax,
            addsToOthers: Bool = false,
        ) -> SyntaxVisitorContinueKind {
            guard isVisible(modifiers, attributes) else {
                enclosing.append(addsToOthers)
                return .skipChildren
            }
            declare(name)
            types.insert(name.text)
            enclosing.append(addsToOthers)
            return .visitChildren
        }

        override func visit(_ node: StructDeclSyntax) -> SyntaxVisitorContinueKind {
            enter(node.name, node.modifiers, node.attributes)
        }

        override func visitPost(_ node: StructDeclSyntax) { enclosing.removeLast() }

        override func visit(_ node: ClassDeclSyntax) -> SyntaxVisitorContinueKind {
            enter(node.name, node.modifiers, node.attributes)
        }

        override func visitPost(_ node: ClassDeclSyntax) { enclosing.removeLast() }

        override func visit(_ node: ActorDeclSyntax) -> SyntaxVisitorContinueKind {
            enter(node.name, node.modifiers, node.attributes)
        }

        override func visitPost(_ node: ActorDeclSyntax) { enclosing.removeLast() }

        override func visit(_ node: EnumDeclSyntax) -> SyntaxVisitorContinueKind {
            enter(node.name, node.modifiers, node.attributes)
        }

        override func visitPost(_ node: EnumDeclSyntax) { enclosing.removeLast() }

        override func visit(_ node: ProtocolDeclSyntax) -> SyntaxVisitorContinueKind {
            enter(node.name, node.modifiers, node.attributes, addsToOthers: true)
        }

        override func visitPost(_ node: ProtocolDeclSyntax) { enclosing.removeLast() }

        override func visit(_ node: ExtensionDeclSyntax) -> SyntaxVisitorContinueKind {
            guard isVisible(node.modifiers, node.attributes) else {
                enclosing.append(true)
                return .skipChildren
            }
            enclosing.append(true)
            /* `[Int]` and `Int?` are extended by the names they are sugar for, and `Outer.Inner` by both. */
            var extended = UnusedDeclarations.names(in: Syntax(node.extendedType))
            if node.extendedType.is(ArrayTypeSyntax.self) {
                extended.insert("Array")
            }
            if node.extendedType.is(DictionaryTypeSyntax.self) {
                extended.insert("Dictionary")
            }
            if node.extendedType.is(OptionalTypeSyntax.self) {
                extended.insert("Optional")
            }
            names.formUnion(extended)
            if let clause = node.inheritanceClause {
                let type =
                    node.extendedType.as(MemberTypeSyntax.self)?.name.text
                    ?? node.extendedType.as(IdentifierTypeSyntax.self)?.name.text ?? ""
                conformances.append((type, UnusedDeclarations.Collector.inherited(clause)))
            }
            return .visitChildren
        }

        override func visitPost(_ node: ExtensionDeclSyntax) { enclosing.removeLast() }

        override func visit(_ node: FunctionDeclSyntax) -> SyntaxVisitorContinueKind {
            if isVisible(node.modifiers, node.attributes) {
                declare(node.name)
                if enclosing.last == true, node.name.text == "callAsFunction" {
                    reachesEveryFile = true
                }
            }
            return .skipChildren
        }

        override func visit(_ node: VariableDeclSyntax) -> SyntaxVisitorContinueKind {
            if isVisible(node.modifiers, node.attributes) {
                for binding in node.bindings {
                    names.formUnion(UnusedDeclarations.names(in: Syntax(binding.pattern)))
                }
            }
            return .skipChildren
        }

        override func visit(_ node: SubscriptDeclSyntax) -> SyntaxVisitorContinueKind {
            if isVisible(node.modifiers, node.attributes), enclosing.last == true {
                names.insert(subscripting)
                if node.parameterClause.parameters.first?.firstName.text == "dynamicMember" {
                    reachesEveryFile = true
                }
            }
            return .skipChildren
        }

        /* An initializer and a deinitializer are their type's, whose name is declared already. */
        override func visit(_ node: InitializerDeclSyntax) -> SyntaxVisitorContinueKind { .skipChildren }

        override func visit(_ node: DeinitializerDeclSyntax) -> SyntaxVisitorContinueKind { .skipChildren }

        override func visit(_ node: EnumCaseDeclSyntax) -> SyntaxVisitorContinueKind {
            for element in node.elements {
                declare(element.name)
            }
            return .skipChildren
        }

        override func visit(_ node: TypeAliasDeclSyntax) -> SyntaxVisitorContinueKind {
            if isVisible(node.modifiers, node.attributes) {
                declare(node.name)
                types.insert(node.name.text)
            }
            return .skipChildren
        }

        override func visit(_ node: AssociatedTypeDeclSyntax) -> SyntaxVisitorContinueKind {
            declare(node.name)
            return .skipChildren
        }

        override func visit(_ node: MacroDeclSyntax) -> SyntaxVisitorContinueKind {
            if isVisible(node.modifiers, []) {
                declare(node.name)
            }
            return .skipChildren
        }

        override func visit(_ node: OperatorDeclSyntax) -> SyntaxVisitorContinueKind {
            declare(node.name)
            return .skipChildren
        }

        override func visit(_ node: PrecedenceGroupDeclSyntax) -> SyntaxVisitorContinueKind {
            declare(node.name)
            return .skipChildren
        }

        override func visit(_ node: MacroExpansionDeclSyntax) -> SyntaxVisitorContinueKind {
            expand(node.macroName)
        }

        override func visit(_ node: MacroExpansionExprSyntax) -> SyntaxVisitorContinueKind {
            expand(node.macroName)
        }

        /* A macro inside a type gives that type members, which are found through the type's name. */
        private func expand(_ macro: TokenSyntax) -> SyntaxVisitorContinueKind {
            if enclosing.isEmpty, !Self.namelessMacros.contains(macro.text) {
                reachesEveryFile = true
            }
            return .skipChildren
        }

        override func visit(_ node: ClosureExprSyntax) -> SyntaxVisitorContinueKind { .skipChildren }
    }
}
