// This port's answer for every class the signature record covers on one design system: the population,
// generated rather than copied, and each class's signature state and hash (#1mcvp3r). signature_record.go
// says what the record holds.
package tailwind

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
)

// SignatureMeasurement is this port's answer for every class of the population on one design system: the
// rows by root, each root's in name order, and how many classes each population holds and how many were
// skipped as carrying a variant or `!`.
type SignatureMeasurement struct {
	ListedCount  int
	TargetCount  int
	SkippedCount int
	// Skipped are the classes left out for a variant or `!`, sorted.
	Skipped []string
	// UnlistedDropped are recorded dropped classes this design system's list does not hold, which a record
	// written against another list would name.
	UnlistedDropped []string
	Rows            map[string][]SignatureRow
}

// ExpandedClassList is the population upstream's precomputed lookup searches before it drops anything:
// every listed class, and each one with every modifier it is offered that is not a number, since upstream
// computes those rather than lists them. Sorted.
func ExpandedClassList(system *LoadedDesignSystem) []string {
	var classes []string
	for _, entry := range BuildClassList(system) {
		classes = append(classes, entry.Name)
		for _, modifier := range entry.Modifiers {
			if !isValidSpacingMultiplier(modifier) {
				classes = append(classes, entry.Name+"/"+modifier)
			}
		}
	}
	slices.Sort(classes)
	return classes
}

// MeasureSignatures answers every class of the population: the expanded class list less dropped, then
// each target the listed population lacks. A class with a variant or `!` is counted and skipped, since the
// pass canonicalizes it by its bare utility and never asks its own signature.
func MeasureSignatures(system *LoadedDesignSystem, targets []string, dropped []string) SignatureMeasurement {
	measurement := SignatureMeasurement{Rows: map[string][]SignatureRow{}}
	isDropped := map[string]bool{}
	for _, className := range dropped {
		isDropped[className] = true
	}
	listed := map[string]bool{}
	var population []SignatureRow
	for _, className := range ExpandedClassList(system) {
		if isDropped[className] {
			delete(isDropped, className)
			continue
		}
		listed[className] = true
		population = append(population, SignatureRow{ClassName: className})
	}
	for className := range isDropped {
		measurement.UnlistedDropped = append(measurement.UnlistedDropped, className)
	}
	slices.Sort(measurement.UnlistedDropped)
	measurement.ListedCount = len(population)
	sortedTargets := slices.Clone(targets)
	slices.Sort(sortedTargets)
	for _, className := range slices.Compact(sortedTargets) {
		if !listed[className] {
			population = append(population, SignatureRow{ClassName: className, IsTarget: true})
			measurement.TargetCount++
		}
	}

	roots := signatureRecordRoots(system)
	compiler := NewSignatureCompiler(system)
	collapsed := SignatureFeaturesFor(true, true)
	uncollapsed := SignatureFeaturesFor(false, true)
	for _, row := range population {
		if hasVariantsOrImportance(row.ClassName, system) {
			measurement.Skipped = append(measurement.Skipped, row.ClassName)
			continue
		}
		row.Collapsed = signatureSide(compiler, row.ClassName, collapsed)
		row.Uncollapsed = signatureSide(compiler, row.ClassName, uncollapsed)
		root := signatureRecordRootOf(row.ClassName, roots)
		measurement.Rows[root] = append(measurement.Rows[root], row)
	}
	measurement.SkippedCount = len(measurement.Skipped)
	slices.Sort(measurement.Skipped)
	for _, rows := range measurement.Rows {
		slices.SortFunc(rows, func(left, right SignatureRow) int {
			return strings.Compare(left.ClassName, right.ClassName)
		})
	}
	return measurement
}

// signatureRecordRoots is every functional root the design system registers, framework and repository,
// negated names included, as buildClassListIndex gathers them.
func signatureRecordRoots(system *LoadedDesignSystem) map[string]bool {
	roots := map[string]bool{}
	for root := range frameworkFunctionalRoots {
		roots[root] = true
	}
	for root, kinds := range system.utilityRoots {
		if kinds[UtilityKindFunctional] {
			roots[root] = true
		}
	}
	return roots
}

// signatureRecordRootOf is the root a class is recorded under: the longest functional root it equals or
// extends at a dash, or the class itself when it extends none, as a static does.
func signatureRecordRootOf(className string, roots map[string]bool) string {
	candidate := className
	for !roots[candidate] {
		dash := strings.LastIndexByte(candidate, '-')
		if dash <= 0 {
			return className
		}
		candidate = candidate[:dash]
	}
	return candidate
}

// signatureHash is a signature's hash as signatures.mjs writes it: the first twelve hex digits of its
// SHA-256.
func signatureHash(signature string) string {
	sum := sha256.Sum256([]byte(signature))
	return hex.EncodeToString(sum[:])[:12]
}

// hasVariantsOrImportance reports whether any reading of a class carries a variant or `!`.
func hasVariantsOrImportance(className string, system *LoadedDesignSystem) bool {
	for _, candidate := range ParseCandidate(prefixedClass(className, system), system) {
		if len(candidate.Variants) > 0 || candidate.Important {
			return true
		}
	}
	return false
}
