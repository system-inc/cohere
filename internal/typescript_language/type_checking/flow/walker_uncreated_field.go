package flow

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// uncreatedKey is a field, by the checker's name for it, of instances of one class.
type uncreatedKey struct {
	class *ast.Symbol
	name  string
}

/*
 * isNeverCreated is whether property, a member of the class instance type source, is a field no instance has
 * (#pkjhz78): `declare readonly type?: Value` in an injection token, or `declare readonly _: Config` in an ORM's
 * column, which are there for the type checker alone. The walk passes one by, since no value sits behind it to be seen
 * as another type.
 *
 * `declare` says only that this line creates nothing, and much else can: a base class's own field, a decorator, a
 * constructor that writes it, or one that hands out `this`, as `Object.assign(this, init)` does in a base class that
 * fills in its subclasses' fields. So the whole chain is read, and the field is empty only where every class of it is
 * written in source, has no decorator, declares the field with `declare` or not at all, and neither writes it nor
 * lets `this` go anywhere but a `return`. Anything that can't be read is taken to create it. A declaration file's class
 * is such a one: it writes no body, and no `declare` either, so its fields are judged like any other's.
 *
 * Only a readonly field, which code outside the constructor can't write: a mutable one is created by the first write
 * through any of its names. The caller asks the same of the view's own property.
 *
 * What it can't see is a value of the type that is more than the type says: a subclass that has the field for real, or
 * a plain object typed as the class. A field such a value holds is passed by with the empty ones.
 */
func (walker *Walker) isNeverCreated(source *checker.Type, property *ast.Symbol) bool {
	if !IsClassInstance(source) || !isDeclaredOnly(property) ||
		!checker.CheckerIsReadonlySymbol(walker.typeChecker, property) {
		return false
	}
	class := declaredInstance(source)
	key := uncreatedKey{class: class.Symbol(), name: property.Name()}
	if answer, asked := walker.uncreated[key]; asked {
		return answer
	}
	answer := !walker.mayCreate(class, property.Name(), 0)
	if walker.uncreated == nil {
		walker.uncreated = map[uncreatedKey]bool{}
	}
	walker.uncreated[key] = answer
	return answer
}

// declaredInstance is the instance type a class declares, for an instance of it with any type arguments.
func declaredInstance(instance *checker.Type) *checker.Type {
	if instance.ObjectFlags()&checker.ObjectFlagsReference != 0 && instance.Target() != nil {
		return instance.Target()
	}
	return instance
}

// isDeclaredOnly is whether every declaration of property is a class field written with `declare`.
func isDeclaredOnly(property *ast.Symbol) bool {
	declarations := property.Declarations()
	return len(declarations) != 0 && !slices.ContainsFunc(declarations, func(declaration *ast.Node) bool {
		return declaration.Kind != ast.KindPropertyDeclaration ||
			!ast.HasSyntacticModifier(declaration, ast.ModifierFlagsAmbient)
	})
}

// mayCreate is whether class, or a class it extends, may create the field called name on its instances.
func (walker *Walker) mayCreate(class *checker.Type, name string, depth int) bool {
	if depth > maximumDepth || !IsClassInstance(class) || class.Symbol() == nil {
		return true
	}
	own := checker.CheckerGetPropertyOfType(walker.typeChecker, class, name)
	if own != nil && !isDeclaredOnly(own) {
		return true
	}
	extends, isWritten := false, false
	for _, declaration := range class.Symbol().Declarations() {
		if !ast.IsClassLike(declaration) {
			continue
		}
		if declaration.Flags&ast.NodeFlagsAmbient != 0 || isDecorated(declaration) || bodyMayCreate(declaration, name) {
			return true
		}
		isWritten = true
		extends = extends || ast.GetClassExtendsHeritageElement(declaration) != nil
	}
	if !isWritten {
		return true
	}
	if !extends {
		return false
	}
	bases := checker.CheckerGetBaseTypes(walker.typeChecker, class)
	return len(bases) == 0 || slices.ContainsFunc(bases, func(base *checker.Type) bool {
		return !IsClassInstance(base) || walker.mayCreate(declaredInstance(base), name, depth+1)
	})
}

// isDecorated is whether a class, a member of it or a parameter of its constructor has a decorator, any of which is
// handed the class or its instances and can define a field on them.
func isDecorated(class *ast.Node) bool {
	return ast.HasDecorators(class) || slices.ContainsFunc(class.Members(), func(member *ast.Node) bool {
		return ast.HasDecorators(member) ||
			ast.IsFunctionLike(member) && slices.ContainsFunc(member.Parameters(), ast.HasDecorators)
	})
}

// bodyMayCreate is whether what a class's instance members run may create the field called name: they write it through
// `this` or `super`, write a key that isn't spelled out, or let `this` go somewhere other than a member's access or a
// `return`. A static member's `this` is the class.
func bodyMayCreate(class *ast.Node, name string) bool {
	var creates func(node *ast.Node) bool
	creates = func(node *ast.Node) bool {
		if ast.IsTypeNode(node) {
			return false
		}
		if node.Kind == ast.KindThisKeyword || node.Kind == ast.KindSuperKeyword {
			return mayCreateThrough(node, name)
		}
		return node.ForEachChild(creates)
	}
	return slices.ContainsFunc(class.Members(), func(member *ast.Node) bool {
		return !ast.IsStatic(member) && member.ForEachChild(creates)
	})
}

// mayCreateThrough is bodyMayCreate's answer for one `this` or `super`.
func mayCreateThrough(self *ast.Node, name string) bool {
	holder := self.Parent
	switch {
	case holder.Kind == ast.KindPropertyAccessExpression:
		return holder.Name().Text() == name && ast.IsWriteAccess(holder)
	case holder.Kind == ast.KindElementAccessExpression && holder.Expression() == self:
		argument := holder.AsElementAccessExpression().ArgumentExpression
		isSpelled := argument != nil && ast.IsStringLiteralLike(argument)
		return (!isSpelled || argument.Text() == name) && ast.IsWriteAccess(holder)
	case self.Kind == ast.KindSuperKeyword:
		return false
	}
	return holder.Kind != ast.KindReturnStatement
}
