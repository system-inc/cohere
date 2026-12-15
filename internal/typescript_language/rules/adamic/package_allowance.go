package adamic

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/system-inc/cohere/internal/text"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

/*
 * A package allowance names one declaration of an installed package at one version, so a rule's options can leave
 * a third party's declaration alone without a path glob or a name match. The declaration is the one the checker
 * resolved, named by rule.PackageDeclarationOf from a file the compiler found by searching node_modules, and the
 * version is the one the package's own package.json declares where it is installed. When an install moves the
 * version, the allowance stops applying and the rule reports again, so an allowance is a decision about one
 * release, revisited at the next.
 *
 * A rule taking allowances declares ReadsCompilerOptions, ReadsModuleResolution and ReadsOtherFiles, and keys its
 * findings on packageAllowancesFingerprint, since a package.json is in no import closure.
 */

// PackageAllowance names one declaration of an installed package at one version.
type PackageAllowance struct {
	// Package is the installed package's name, `drizzle-orm` or `@types/react`.
	Package string `json:"package"`

	// Version is the package's version as its package.json declares it, `0.45.4`.
	Version string `json:"version"`

	// Declaration is the declaration's name after the classes, interfaces and namespaces holding it, joined by
	// dots: `SQLWrapper.shouldOmitSQLParens`.
	Declaration string `json:"declaration"`
}

// checkPackageAllowances refuses an allowance missing any of its three fields, or holding one no package,
// version or declaration is spelled as, naming the option field and the entry: an entry naming nothing would match
// nothing, and the rule would judge what the author meant to leave.
func checkPackageAllowances(field string, allowances []PackageAllowance) error {
	for index, allowance := range allowances {
		if !isPackageName(allowance.Package) {
			return fmt.Errorf("%s[%d]: package %q is not a package name, such as `drizzle-orm` or `@scope/name`",
				field, index, allowance.Package)
		}
		if allowance.Version == "" || strings.ContainsFunc(allowance.Version, text.IsWhitespace) {
			return fmt.Errorf("%s[%d]: version %q is not a version, such as `0.45.4`", field, index,
				allowance.Version)
		}
		if !isDottedName(allowance.Declaration) {
			return fmt.Errorf("%s[%d]: declaration %q is not a dotted name, such as `IndexBuilderOn.on`", field,
				index, allowance.Declaration)
		}
	}
	return nil
}

// allowsDeclaration reports whether declared is a declaration one of allowances names, at the version installed
// where the declaration's package is. The version is read only when the package and the name match.
func allowsDeclaration(program rule.Program, allowances []PackageAllowance, declared rule.PackageDeclaration) bool {
	installed, read := "", false
	for _, allowance := range allowances {
		if allowance.Package != declared.Package || allowance.Declaration != declared.Name {
			continue
		}
		if !read {
			installed, read = rule.InstalledPackageVersion(program, declared.Directory), true
		}
		if allowance.Version == installed {
			return true
		}
	}
	return false
}

// packageAllowancesFingerprint is the installed versions every allowance's package could be read at
// (rule.InstalledPackageVersionsFingerprint), for a rule's ProgramFingerprint.
func packageAllowancesFingerprint(program rule.Program, allowances []PackageAllowance) [sha256.Size]byte {
	var packageNames []string
	for _, allowance := range allowances {
		if !slices.Contains(packageNames, allowance.Package) {
			packageNames = append(packageNames, allowance.Package)
		}
	}
	return rule.InstalledPackageVersionsFingerprint(program, packageNames)
}

// isPackageName is a name an installed package's directory can have: one segment, or a scope and a name, with no
// space, and not a path's `.` or `..`.
func isPackageName(name string) bool {
	segments := strings.Split(name, "/")
	if strings.HasPrefix(name, "@") != (len(segments) == 2) || len(segments) > 2 {
		return false
	}
	for _, segment := range segments {
		if segment == "" || segment == "@" || segment == "." || segment == ".." ||
			strings.ContainsFunc(segment, text.IsWhitespace) {
			return false
		}
	}
	return true
}

// isDottedName is identifiers joined by dots, as rule.PackageDeclaration names a declaration.
func isDottedName(name string) bool {
	for part := range strings.SplitSeq(name, ".") {
		if !isIdentifierText(part) {
			return false
		}
	}
	return true
}

// isIdentifierText is a name written as an identifier: a letter, `_` or `$`, then those or digits.
func isIdentifierText(name string) bool {
	if name == "" {
		return false
	}
	for index, character := range name {
		switch {
		case character == '_' || character == '$' || unicode.IsLetter(character):
		case index > 0 && unicode.IsDigit(character):
		default:
			return false
		}
	}
	return true
}
