package tailwind

import "fmt"

// ThemeSelector is one entry of cohere's own `themes` option: a theme is a variable whose every
// string, at any depth in its object values, is a class string.
//
// A variable is a theme when its declared type matches DeclaredType, read from the type's name, its
// alias's name, or an alias's type arguments, so `DeepPartialThemeType<ButtonThemeInterface>` is a
// theme as `ButtonThemeInterface` is. Name decides only for a variable with no type to read: one with
// no annotation, one whose annotation does not resolve, or any variable in a run with no checker.
//
// A theme also holds strings that are not classes, a variant name in `defaultVariant: { kind:
// 'Filled' }`, so a string is read only where its contextual type, short of `undefined` and `null`,
// is plain `string`, or where it has none. That is what tells `kind: BadgeKindType` from `base:
// string` in Structure's ThemeInterfaces, and it is the only thing that can: Structure writes no
// class-string type of its own, and TypeScript keeps no alias on plain `string` for one to be read by.
// A CSS value a theme holds, a color or a dash pattern, is told apart only when it is typed as
// something other than `string`, a template literal type such as `var(--${string})`.
//
// Only a variable's initializer is a theme. A theme written where no variable holds it is not read: a
// JSX prop's object, `theme={{ variants: {...} }}`, and the values nested in StructureSettings, whose
// `Button?: DeepPartialThemeType<ButtonThemeInterface>` sits inside a settings object.
type ThemeSelector struct {
	DeclaredType string `json:"declaredType"`
	Name         string `json:"name,omitempty"`
}

// selector is the variable selector a theme reads through: every object value, at any depth.
func (theme ThemeSelector) selector() Selector {
	return Selector{
		Kind:         SelectorKindVariable,
		Name:         theme.Name,
		DeclaredType: theme.DeclaredType,
		Match:        []SelectorMatcher{{Type: MatcherTypeObjectValues}},
	}
}

// checkThemes refuses a theme that names no declared type, which would read as a plain variable
// selector and judge every string in it, variant names included.
func checkThemes(themes []ThemeSelector) error {
	for index, theme := range themes {
		if theme.DeclaredType == "" {
			return fmt.Errorf("themes[%d]: a theme needs a declared type", index)
		}
	}
	return nil
}
