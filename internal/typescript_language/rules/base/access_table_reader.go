package base

import (
	"crypto/sha256"
	"hash"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// Nexus's and Base's names are looked for wherever the program's `paths` reach each library, whatever folder of it
// holds them (mapped_module.NameOf), so a file moved inside a library is still found and a project's own declaration of
// one of these names never is.
const (
	nexusAliasPrefix = "@nexus/"
	baseAliasPrefix  = "@base/"
)

// callersFact is which of the caller's own a value is, since a profile's id is never a device's. Nexus's `Caller` has
// no account, so an account's id is none of them. noFact is a value that isn't the caller's own.
type callersFact string

const (
	noFact      callersFact = ""
	profileFact callersFact = "profile"
	deviceFact  callersFact = "device"
	addressFact callersFact = "address"
)

// tableFacts are the members of Nexus's `Caller`, by which a table holds a column to one of the caller's own.
var tableFacts = map[string]callersFact{
	"profileId":          profileFact,
	"deviceId":           deviceFact,
	"provenEmailAddress": addressFact,
	"mainEmailAddress":   addressFact,
}

// callersMembers are the members that hold what is the caller's own, by the interface or class of Base's that declares
// each.
var callersMembers = map[string]map[string]callersFact{
	"SessionContextInterface": {"actorId": profileFact},
	"AccountContextInterface": {"profileId": profileFact},
	"SessionAccountContext":   {"actorId": profileFact, "profileId": profileFact},
	"BaseApiCallerInterface":  {"deviceId": deviceFact},
	"SessionRequestInterface": {"deviceId": deviceFact},
}

// memberFacts is each member's fact by its name alone, which spares nearly every comparison a question to the checker.
var memberFacts = map[string]callersFact{"actorId": profileFact, "profileId": profileFact, "deviceId": deviceFact}

// callersContexts are what Base declares `getAccount` and `getProfile` on, which return the caller's own account and
// the profile they act as.
var callersContexts = []string{"AccountContextInterface", "SessionAccountContext"}

// callersFunction is a function of Base's that returns what is the caller's own, or compares an address with it.
type callersFunction struct {
	fact callersFact
	// account is the place of the argument that has to be the caller's account, and -1 for one handed the request.
	account int
}

// callersFunctions return what is the caller's own: a device's id, an address, or a list of addresses. One handed an
// account returns whoever's that is.
var callersFunctions = map[string]callersFunction{
	"heldDeviceIdFromRequest":              {fact: deviceFact, account: -1},
	"provenEmailAddressFromRequest":        {fact: addressFact, account: -1},
	"provenEmailAddressesFromAccount":      {fact: addressFact, account: 0},
	"provenPrimaryEmailAddressFromAccount": {fact: addressFact, account: 0},
	"emailAddressesOfAccountAlone":         {fact: addressFact, account: 1},
}

// addressComparers are Base's functions that compare an address with those of an account they are handed.
var addressComparers = []string{"isProvenEmailAddressOfAccount", "isUnderProvenPrimaryEmailAddress"}

// callersWords are the names one of which a file with a finding holds: those the caller's own is read by. The name a
// table is made by is among them, so a project that is skipped is said to be by its table's file at least.
var callersWords = slices.Concat(slices.Collect(maps.Keys(memberFacts)), slices.Collect(maps.Keys(callersFunctions)),
	addressComparers, []string{"getProfile", "fromEntity", "accessFromEntity"})

// holdsCallersWord is whether a file writes one of callersWords as a name or as a string, `account['profileId']`.
func holdsCallersWord(file *ast.SourceFile) bool {
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if (node.Kind == ast.KindIdentifier || ast.IsStringLiteralLike(node)) &&
			slices.Contains(callersWords, node.Text()) {
			return true
		}
		return node.ForEachChild(visit)
	}
	return visit(file.AsNode())
}

// tableRelationship is a relationship of an access table that goes by one column, held to something of the caller's
// own, and by nothing else.
type tableRelationship struct {
	// name is the relationship as a request asks for it, `LoanAccess.Holder` or `LoanAccess['Lent To']`.
	name string
	// entity is what the table is about, its column empty.
	entity tableColumn
	// link is the name that entity has the column's entity by, `visit`, and empty for a column of its own.
	link string
	fact callersFact
}

// tableColumn is a field written in an entity's own fields: the file and the const of the entity, and the field's name.
type tableColumn struct {
	file   tspath.PathKey
	entity string
	column string
}

/*
 * accessTables is what every `Access.fromEntity` table of a program holds to something of the caller's own, by column.
 *
 * It is read from syntax alone, a name followed through the imports to what it was declared as, and never from a type.
 * A type inferred in a file no worker checked yet can come out another way by who asked first, and what is read here
 * decides the verdict on other files.
 */
type accessTables struct {
	byColumn map[tableColumn][]tableRelationship

	// hasTable is whether the program has a table at all, one that goes by nothing of the caller's among them.
	hasTable bool

	// isBaseNameless is whether the program has files of Base's and none of them declares any name the caller's own is
	// known by, so a comparison with it can't be told from any other. Asked only of a program with a table.
	isBaseNameless bool

	fingerprint [sha256.Size]byte
}

// accessTablesCache holds the last program's tables, for every file of it to share. It holds names and no node, so it
// keeps no replaced program in memory.
var accessTablesCache struct {
	sync.Mutex
	program rule.ProgramIdentity
	tables  *accessTables
}

// accessTablesOf is the program's tables, read when first asked for.
func accessTablesOf(program rule.Program) *accessTables {
	cache := &accessTablesCache
	cache.Lock()
	defer cache.Unlock()
	if cache.tables == nil || cache.program != program.Identity() {
		cache.program, cache.tables = program.Identity(), readAccessTables(program)
	}
	return cache.tables
}

// accessTablesFingerprint is the rule's program fingerprint: each relationship that goes by one column and something of
// the caller's own, in the order a message names them, and whether Base's names were found. So a table added, changed
// or deleted anywhere judges every file again, and any other edit leaves it alone, one to a file a table imports among
// them.
func accessTablesFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return accessTablesOf(program).fingerprint
}

// readAccessTables reads each table a file of the program declares as a const at its top. Test material's are left out:
// a test's own table says nothing of the product's columns.
func readAccessTables(program rule.Program) *accessTables {
	type foundTable struct {
		path string
		name string
		file *ast.SourceFile
		call *ast.Node
	}
	var found []foundTable
	root := rule.ProjectRoot(program)
	for _, file := range program.SourceFiles() {
		if file.IsDeclarationFile || ast.IsSourceFileJS(file) {
			continue
		}
		fileName := file.FileName().AsString()
		for _, declaration := range topConstants(file) {
			call := accessTableCall(declaration)
			if call == nil || test_material.IsTestMaterial(fileName, rule.PathFromRoot(root, fileName),
				program.TestsRoutes()) {
				continue
			}
			found = append(found, foundTable{path: rule.FingerprintPath(program, fileName),
				name: declaration.Name().Text(), file: file, call: call})
		}
	}
	// By path, so the order the program loaded its files in never changes a message.
	slices.SortStableFunc(found, func(left foundTable, right foundTable) int {
		return strings.Compare(left.path, right.path)
	})
	reader := &accessTableReader{
		program: program,
		tables:  &accessTables{byColumn: map[tableColumn][]tableRelationship{}},
		hash:    sha256.New(),
	}
	for _, table := range found {
		reader.readTable(table.name, table.file, table.call)
	}
	if reader.tables.hasTable {
		reader.tables.isBaseNameless = isBaseNameless(program)
		if reader.tables.isBaseNameless {
			reader.write("Base has none of the names")
		}
	}
	copy(reader.tables.fingerprint[:], reader.hash.Sum(nil))
	return reader.tables
}

// topConstants are the consts a file declares by one name at its top, each with its initializer.
func topConstants(file *ast.SourceFile) []*ast.Node {
	var constants []*ast.Node
	for _, statement := range file.Statements.Nodes {
		if statement.Kind != ast.KindVariableStatement {
			continue
		}
		list := statement.AsVariableStatement().DeclarationList
		if list.Flags&ast.NodeFlagsConst == 0 {
			continue
		}
		for _, declaration := range list.AsVariableDeclarationList().Declarations.Nodes {
			if declaration.Name().Kind == ast.KindIdentifier && declaration.AsVariableDeclaration().Initializer != nil {
				constants = append(constants, declaration)
			}
		}
	}
	return constants
}

// accessTableCall is the call a const is initialized with when the name it calls is a table's, and nil otherwise. Whose
// name that is, accessTableReader asks.
func accessTableCall(declaration *ast.Node) *ast.Node {
	call := unwrapped(declaration.AsVariableDeclaration().Initializer)
	if call.Kind != ast.KindCallExpression || len(call.Arguments()) != 2 {
		return nil
	}
	callee := unwrapped(call.Expression())
	if callee.Kind == ast.KindIdentifier ||
		callee.Kind == ast.KindPropertyAccessExpression && callee.Name().Text() == "fromEntity" {
		return call
	}
	return nil
}

// unwrapped is an expression inside its parentheses and whatever TypeScript erases around it.
func unwrapped(expression *ast.Node) *ast.Node {
	return ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
}

// isDeclaredUnder is whether a file is one the program reaches by names beginning with aliasPrefix.
func isDeclaredUnder(program rule.Program, aliasPrefix string, file *ast.SourceFile) bool {
	if file == nil {
		return false
	}
	_, isMapped := mapped_module.NameOf(program.Options(), program.GetCurrentDirectory(),
		program.UseCaseSensitiveFileNames(), aliasPrefix, file.FileName().AsString())
	return isMapped
}

// isBaseNameless is whether the program has files of Base's and none declares a name the caller's own is known by.
func isBaseNameless(program rule.Program) bool {
	hasBase := false
	for _, file := range program.SourceFiles() {
		if !isDeclaredUnder(program, baseAliasPrefix, file) {
			continue
		}
		hasBase = true
		for _, statement := range file.Statements.Nodes {
			switch statement.Kind {
			case ast.KindInterfaceDeclaration, ast.KindClassDeclaration, ast.KindFunctionDeclaration:
				if name := statement.Name(); name != nil &&
					(callersMembers[name.Text()] != nil || callersFunctions[name.Text()].fact != noFact) {
					return false
				}
			}
		}
	}
	return hasBase
}

// accessTableReader reads one program's tables into tables, and what they say into hash.
type accessTableReader struct {
	program rule.Program
	tables  *accessTables
	hash    hash.Hash
}

// write adds one fact to the fingerprint, each part ended so that no two facts make the same bytes.
func (reader *accessTableReader) write(parts ...string) {
	for _, part := range parts {
		reader.hash.Write([]byte(part + "\x00"))
	}
	reader.hash.Write([]byte{1})
}

// readTable reads the table a const called name is initialized with, where the call is Nexus's.
func (reader *accessTableReader) readTable(name string, file *ast.SourceFile, call *ast.Node) {
	if !reader.isNexusAccess(file, call.Expression(), "fromEntity", "accessFromEntity") {
		return
	}
	reader.tables.hasTable = true
	entity, isEntity := reader.entityOf(file, call.Arguments()[0], nil)
	if !isEntity {
		return
	}
	options, _ := reader.propertiesOf(file, call.Arguments()[1], nil)
	for _, option := range options {
		if option.name != "relationships" {
			continue
		}
		relationships, _ := reader.propertiesOf(option.file, option.value, nil)
		for _, relationship := range relationships {
			reader.readRelationship(name, entity, relationship)
		}
	}
}

/*
 * readRelationship reads a relationship that goes by one column held to something of the caller's own, the entity's or
 * that of what a link goes to.
 *
 * One that asks anything beside it, a status, a date or a null, is another question than whose the column is, and
 * `isCallerTo` answers false where the comparison is true. So it is left out, and so is one with a part that can't be
 * read, a computed name or a spread that leads nowhere, which could be such a condition.
 */
func (reader *accessTableReader) readRelationship(table string, entity tableEntity, said literalProperty) {
	condition, isAlone := reader.onlyPropertyOf(said)
	if !isAlone {
		return
	}
	relationship := tableRelationship{name: relationshipName(table, said.name), entity: columnNamed(entity, "")}
	holder := entity
	if link := unwrapped(condition.value); link.Kind == ast.KindCallExpression && len(link.Arguments()) == 2 &&
		reader.isNexusAccess(condition.file, link.Expression(), "linked", "accessLinked") {
		relationship.link = condition.name
		holder, _ = reader.entityOf(condition.file, link.Arguments()[0], nil)
		condition, isAlone = reader.onlyPropertyOf(literalProperty{file: condition.file, value: link.Arguments()[1]})
		if !isAlone {
			return
		}
	}
	relationship.fact = reader.factOf(condition.file, condition.value, nil)
	if relationship.fact == noFact || !holder.columns[condition.name] {
		return
	}
	column := columnNamed(holder, condition.name)
	reader.tables.byColumn[column] = append(reader.tables.byColumn[column], relationship)
	reader.write(relationship.name, rule.FingerprintPath(reader.program, string(relationship.entity.file)),
		relationship.entity.entity, relationship.link, string(relationship.fact),
		rule.FingerprintPath(reader.program, string(column.file)), column.entity, column.column)
}

// onlyPropertyOf is the one property of what a property holds, and false where it has another, none, or one that can't
// be read.
func (reader *accessTableReader) onlyPropertyOf(holder literalProperty) (literalProperty, bool) {
	properties, isWhole := reader.propertiesOf(holder.file, holder.value, nil)
	if !isWhole || len(properties) != 1 {
		return literalProperty{}, false
	}
	return properties[0], true
}

// relationshipName is a relationship as code reads it off its table: by a dot, or in brackets where its name is no
// identifier.
func relationshipName(table string, name string) string {
	if scanner.IsIdentifierText(name, core.LanguageVariantStandard) {
		return table + "." + name
	}
	return table + "['" + strings.NewReplacer(`\`, `\\`, "'", `\'`, "\n", `\n`).Replace(name) + "']"
}

// literalProperty is a property an object literal gives, and the file its value is written in.
type literalProperty struct {
	name  string
	file  *ast.SourceFile
	value *ast.Node
}

// propertiesOf are the properties of an object literal, or of the one a const is initialized with, a spread of another
// among them, each with the value written last. The second answer is whether every one of them could be read. following
// is the consts on the way here.
func (reader *accessTableReader) propertiesOf(
	file *ast.SourceFile,
	expression *ast.Node,
	following []*ast.Node,
) ([]literalProperty, bool) {
	object := unwrapped(expression)
	if object.Kind != ast.KindObjectLiteralExpression {
		initializer, home := reader.constantAt(file, object, following)
		if initializer == nil {
			return nil, false
		}
		return reader.propertiesOf(home, initializer, append(following, initializer))
	}
	var properties []literalProperty
	isWhole := true
	give := func(given literalProperty) {
		if place := slices.IndexFunc(properties, func(property literalProperty) bool {
			return property.name == given.name
		}); place >= 0 {
			properties[place] = given
			return
		}
		properties = append(properties, given)
	}
	for _, property := range object.AsObjectLiteralExpression().Properties.Nodes {
		switch property.Kind {
		case ast.KindSpreadAssignment:
			spread, isSpreadWhole := reader.propertiesOf(file, property.Expression(), following)
			for _, each := range spread {
				give(each)
			}
			isWhole = isWhole && isSpreadWhole
		case ast.KindPropertyAssignment:
			name, isWritten := writtenName(property.Name())
			if isWritten {
				give(literalProperty{name: name, file: file, value: property.Initializer()})
			}
			isWhole = isWhole && isWritten
		case ast.KindShorthandPropertyAssignment:
			give(literalProperty{name: property.Name().Text(), file: file, value: property.Name()})
		default:
			isWhole = false
		}
	}
	return properties, isWhole
}

// writtenName is the name a property is written by, and false for a computed one.
func writtenName(name *ast.Node) (string, bool) {
	if name.Kind == ast.KindIdentifier || name.Kind == ast.KindStringLiteral {
		return name.Text(), true
	}
	return "", false
}

// factOf is which of the caller's own a value is by Nexus's `Caller`, or by a const initialized with a member of it.
func (reader *accessTableReader) factOf(file *ast.SourceFile, value *ast.Node, following []*ast.Node) callersFact {
	read := unwrapped(value)
	if read.Kind == ast.KindPropertyAccessExpression {
		named := reader.declarationAt(file, read.Expression())
		if isDeclaredAs(named.declaration, "Caller") &&
			isDeclaredUnder(reader.program, nexusAliasPrefix, named.file) {
			return tableFacts[read.Name().Text()]
		}
	}
	initializer, home := reader.constantAt(file, read, following)
	if initializer == nil {
		return noFact
	}
	return reader.factOf(home, initializer, append(following, initializer))
}

// isNexusAccess is whether a callee is a member of Nexus's `Access`, or the function that member is.
func (reader *accessTableReader) isNexusAccess(
	file *ast.SourceFile,
	callee *ast.Node,
	member string,
	function string,
) bool {
	called := unwrapped(callee)
	named, name := reader.declarationAt(file, called), function
	if called.Kind == ast.KindPropertyAccessExpression && called.Name().Text() == member {
		named, name = reader.declarationAt(file, called.Expression()), "Access"
	}
	return isDeclaredAs(named.declaration, name) && isDeclaredUnder(reader.program, nexusAliasPrefix, named.file)
}

// tableEntity is an entity a table is about, or links to: the const it is, and the columns written in its own fields.
type tableEntity struct {
	file    *ast.SourceFile
	name    string
	columns map[string]bool
}

// columnNamed is an entity's column of a name, or the entity itself for none.
func columnNamed(entity tableEntity, column string) tableColumn {
	if entity.file == nil {
		return tableColumn{}
	}
	return tableColumn{file: entity.file.PathKey(), entity: entity.name, column: column}
}

/*
 * entityOf is the entity an expression names: a const initialized with a call of `Schema.entity` and its fields, or
 * with a call handed that first, as `withStorageHints(Schema.entity(...), ...)` is. The table it is handed to is
 * Nexus's, so whose `entity` made it isn't asked.
 *
 * Its columns are the fields written in the literal handed to `Schema.entity`. One a spread brings is left out, since
 * every entity that spreads the same fields has it, and by its declaration no reader could tell them apart.
 */
func (reader *accessTableReader) entityOf(
	file *ast.SourceFile,
	expression *ast.Node,
	following []*ast.Node,
) (tableEntity, bool) {
	initializer, home := reader.constantAt(file, unwrapped(expression), following)
	if initializer == nil {
		return tableEntity{}, false
	}
	made := unwrapped(initializer)
	for made.Kind == ast.KindCallExpression && len(made.Arguments()) > 0 {
		if fields := entityFieldsOf(made); fields != nil {
			entity := tableEntity{file: home, name: initializer.Parent.Name().Text(), columns: map[string]bool{}}
			for _, field := range fields.AsObjectLiteralExpression().Properties.Nodes {
				if field.Kind != ast.KindPropertyAssignment && field.Kind != ast.KindShorthandPropertyAssignment {
					continue
				}
				if name, isWritten := writtenName(field.Name()); isWritten {
					entity.columns[name] = true
				}
			}
			return entity, true
		}
		made = unwrapped(made.Arguments()[0])
	}
	return reader.entityOf(home, made, append(following, initializer))
}

// entityFieldsOf is the literal of fields a call named `entity` is handed, and nil for any other call.
func entityFieldsOf(call *ast.Node) *ast.Node {
	callee := unwrapped(call.Expression())
	name := callee
	if callee.Kind == ast.KindPropertyAccessExpression {
		name = callee.Name()
	}
	if name.Kind != ast.KindIdentifier || name.Text() != "entity" || len(call.Arguments()) < 2 {
		return nil
	}
	if fields := unwrapped(call.Arguments()[1]); fields.Kind == ast.KindObjectLiteralExpression {
		return fields
	}
	return nil
}

// tableColumnOf is the column a declaration is, and false for one that isn't written in the fields an entity's const
// was made with (accessTableReader.entityOf).
func tableColumnOf(declaration *ast.Node) (tableColumn, bool) {
	if declaration.Kind != ast.KindPropertyAssignment && declaration.Kind != ast.KindShorthandPropertyAssignment {
		return tableColumn{}, false
	}
	column, isWritten := writtenName(declaration.Name())
	made := outsideWrappers(declaration.Parent)
	if !isWritten || made.Parent.Kind != ast.KindCallExpression || entityFieldsOf(made.Parent) != declaration.Parent {
		return tableColumn{}, false
	}
	made = outsideWrappers(made.Parent)
	for made.Parent.Kind == ast.KindCallExpression && slices.Index(made.Parent.Arguments(), made) == 0 {
		made = outsideWrappers(made.Parent)
	}
	constant := made.Parent
	if constant.Kind != ast.KindVariableDeclaration || constant.Name().Kind != ast.KindIdentifier {
		return tableColumn{}, false
	}
	file := ast.GetSourceFileOfNode(constant)
	if !slices.Contains(topConstants(file), constant) {
		return tableColumn{}, false
	}
	return tableColumn{file: file.PathKey(), entity: constant.Name().Text(), column: column}, true
}

// outsideWrappers is the outermost expression that unwrapped reads as expression.
func outsideWrappers(expression *ast.Node) *ast.Node {
	outermost := expression
	for outermost.Parent != nil && unwrapped(outermost.Parent) != outermost.Parent {
		outermost = outermost.Parent
	}
	return outermost
}

// namedDeclaration is what a name stands for: the declaration, a const or a function, and its file, or the file alone
// for a module named whole, `import * as Schema`. Neither for a name that leads nowhere.
type namedDeclaration struct {
	file        *ast.SourceFile
	declaration *ast.Node
}

// isDeclaredAs is whether a declaration, nil for none, declares name.
func isDeclaredAs(declaration *ast.Node, name string) bool {
	return declaration != nil && declaration.Name() != nil && declaration.Name().Text() == name
}

// constantAt is what the const an expression names was initialized with, and the const's file. Nil for any other
// expression, and for one following already holds, a const read in its own initializer.
func (reader *accessTableReader) constantAt(
	file *ast.SourceFile,
	expression *ast.Node,
	following []*ast.Node,
) (*ast.Node, *ast.SourceFile) {
	named := reader.declarationAt(file, expression)
	if named.declaration == nil || named.declaration.Kind != ast.KindVariableDeclaration {
		return nil, nil
	}
	initializer := named.declaration.AsVariableDeclaration().Initializer
	if initializer == nil || slices.Contains(following, initializer) {
		return nil, nil
	}
	return initializer, named.file
}

// declarationAt is what a name at the top of file stands for, or a member of a module named whole.
func (reader *accessTableReader) declarationAt(file *ast.SourceFile, expression *ast.Node) namedDeclaration {
	name := unwrapped(expression)
	switch name.Kind {
	case ast.KindIdentifier:
		return reader.declared(file, name.Text(), false, map[moduleName]bool{})
	case ast.KindPropertyAccessExpression:
		module := reader.declarationAt(file, name.Expression())
		if module.file != nil && module.declaration == nil {
			return reader.declared(module.file, name.Name().Text(), true, map[moduleName]bool{})
		}
	}
	return namedDeclaration{}
}

// moduleName is a name a file has at its top, or one it exports.
type moduleName struct {
	file       *ast.SourceFile
	name       string
	isExported bool
}

// declared follows a name of file's to its declaration, through imports and re-exports: a name an importer asks file
// for when isExported, and one used inside it otherwise. seen is each name on the way here, since modules can export
// each other's in a circle.
//
// Mutates: seen every name asked is added to it
func (reader *accessTableReader) declared(
	file *ast.SourceFile,
	name string,
	isExported bool,
	seen map[moduleName]bool,
) namedDeclaration {
	asked := moduleName{file: file, name: name, isExported: isExported}
	if file == nil || seen[asked] {
		return namedDeclaration{}
	}
	seen[asked] = true
	if isExported {
		if named, isListed := reader.exportedByList(file, name, seen); isListed {
			return named
		}
	}
	for _, statement := range file.Statements.Nodes {
		switch statement.Kind {
		case ast.KindImportDeclaration:
			if isExported {
				continue
			}
			if named, isImported := reader.importedBy(file, statement, name, seen); isImported {
				return named
			}
		case ast.KindFunctionDeclaration:
			if statement.Name() != nil && statement.Name().Text() == name {
				return namedDeclaration{file: file, declaration: statement}
			}
		}
	}
	for _, constant := range topConstants(file) {
		if constant.Name().Text() == name {
			return namedDeclaration{file: file, declaration: constant}
		}
	}
	if !isExported {
		return namedDeclaration{}
	}
	for _, statement := range file.Statements.Nodes {
		if statement.Kind != ast.KindExportDeclaration || statement.AsExportDeclaration().ExportClause != nil {
			continue
		}
		target := reader.moduleAt(file, statement.AsExportDeclaration().ModuleSpecifier)
		if named := reader.declared(target, name, true, seen); named.file != nil {
			return named
		}
	}
	return namedDeclaration{}
}

// importedBy is what an import declaration gives the file under name, and whether it gives anything by it.
//
// Mutates: seen every name asked is added to it
func (reader *accessTableReader) importedBy(
	file *ast.SourceFile,
	statement *ast.Node,
	name string,
	seen map[moduleName]bool,
) (namedDeclaration, bool) {
	declaration := statement.AsImportDeclaration()
	if declaration.ImportClause == nil {
		return namedDeclaration{}, false
	}
	bindings := declaration.ImportClause.AsImportClause().NamedBindings
	if bindings == nil {
		return namedDeclaration{}, false
	}
	if bindings.Kind == ast.KindNamespaceImport {
		if bindings.Name().Text() != name {
			return namedDeclaration{}, false
		}
		return namedDeclaration{file: reader.moduleAt(file, declaration.ModuleSpecifier)}, true
	}
	for _, specifier := range bindings.Elements() {
		if specifier.Name().Text() == name {
			target := reader.moduleAt(file, declaration.ModuleSpecifier)
			return reader.declared(target, writtenOutside(specifier), true, seen), true
		}
	}
	return namedDeclaration{}, false
}

// exportedByList is what an `export { ... }` of the file gives an importer under name, one naming another module or an
// `export * as name` among them, and whether one lists it.
//
// Mutates: seen every name asked is added to it
func (reader *accessTableReader) exportedByList(
	file *ast.SourceFile,
	name string,
	seen map[moduleName]bool,
) (namedDeclaration, bool) {
	for _, statement := range file.Statements.Nodes {
		if statement.Kind != ast.KindExportDeclaration || statement.AsExportDeclaration().ExportClause == nil {
			continue
		}
		specifier := statement.AsExportDeclaration().ModuleSpecifier
		clause := statement.AsExportDeclaration().ExportClause
		if clause.Kind == ast.KindNamespaceExport {
			if clause.Name().Text() == name {
				return namedDeclaration{file: reader.moduleAt(file, specifier)}, true
			}
			continue
		}
		for _, element := range clause.Elements() {
			if element.Name().Text() != name {
				continue
			}
			if specifier == nil {
				return reader.declared(file, writtenOutside(element), false, seen), true
			}
			return reader.declared(reader.moduleAt(file, specifier), writtenOutside(element), true, seen), true
		}
	}
	return namedDeclaration{}, false
}

// writtenOutside is the name an import or export specifier takes a thing by, `a` in `{ a as b }`.
func writtenOutside(specifier *ast.Node) string {
	if specifier.PropertyName() != nil {
		return specifier.PropertyName().Text()
	}
	return specifier.Name().Text()
}

// moduleAt is the program's file a module specifier of file's leads to, and nil for one that leads to none.
func (reader *accessTableReader) moduleAt(file *ast.SourceFile, specifier *ast.Node) *ast.SourceFile {
	if specifier == nil || !ast.IsStringLiteralLike(specifier) {
		return nil
	}
	resolved := reader.program.ResolveModule(file, specifier)
	if !resolved.IsResolved() {
		return nil
	}
	return reader.program.GetSourceFileForResolvedModule(resolved.ResolvedFileName)
}
