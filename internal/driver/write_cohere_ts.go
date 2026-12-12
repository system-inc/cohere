package driver

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/native"
	"github.com/system-inc/cohere/internal/json_value"
	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/settings/settings_file/typescript_literal"
	"github.com/system-inc/cohere/modules/jsonc"
)

// writeCohereTypeScriptIn moves directory's Cohere.jsonc to Cohere.ts (#znqn563): the same object, comments and all,
// as the default export of a file the project's own type check holds to cohere's shape. A `.jsonc` object is already
// a TypeScript object literal, so the file's own text becomes the export, formatted as the directory formats. The new
// file is read back through the reader every run uses, and it is written, and the old one deleted, only when the two
// say the same settings: a move that changed what a project's settings say would be a change nobody asked for. It
// returns the line the run prints.
func writeCohereTypeScriptIn(directory string) (string, error) {
	jsoncPath := filepath.Join(directory, settings_file.JsoncFileName)
	typeScriptPath := filepath.Join(directory, settings_file.FileName)
	if _, statError := os.Stat(typeScriptPath); !errors.Is(statError, fs.ErrNotExist) {
		return "", fmt.Errorf("%s is there already, so nothing was written: move its settings by hand, or delete it "+
			"and run --write-cohere-ts again", typeScriptPath)
	}
	contents, readError := os.ReadFile(jsoncPath)
	if readError != nil {
		return "", fmt.Errorf("reading %s: %w", jsoncPath, readError)
	}
	information, statError := os.Stat(jsoncPath)
	if statError != nil {
		return "", fmt.Errorf("reading %s: %w", jsoncPath, statError)
	}
	original, standardizeError := jsonc.Standardize(contents)
	if standardizeError != nil {
		return "", fmt.Errorf("reading %s: %w", jsoncPath, standardizeError)
	}

	text, textError := cohereTypeScriptText(contents, original)
	if textError != nil {
		return "", fmt.Errorf("reading %s: %w", jsoncPath, textError)
	}
	// The options the Cohere.jsonc's own chain says, what its directory formatted with while that name was read: the
	// directory itself now refuses the Cohere.jsonc this moves (settings_file.Refuse).
	resolution, resolveError := format_options.ResolveFile(jsoncPath)
	if resolveError != nil {
		return "", fmt.Errorf("resolving how %s formats: %w", jsoncPath, resolveError)
	}
	formatted, formatError := native.Formatter{Options: resolution.Options}.Format(typeScriptPath, text)
	if formatError != nil {
		return "", fmt.Errorf("formatting %s: %w", typeScriptPath, formatError)
	}

	converted, convertedError := typescript_literal.Read(formatted)
	if convertedError != nil {
		return "", fmt.Errorf("%s, as written from %s, does not read: %w", typeScriptPath, jsoncPath, convertedError)
	}
	sameSettings, sameSettingsError := sameJson(original, converted)
	if sameSettingsError != nil {
		return "", fmt.Errorf("comparing %s with %s: %w", jsoncPath, typeScriptPath, sameSettingsError)
	}
	if !sameSettings {
		return "", fmt.Errorf("%s, as written from %s, reads as other settings, so nothing was written", typeScriptPath,
			jsoncPath)
	}

	if writeError := os.WriteFile(typeScriptPath, []byte(formatted), information.Mode().Perm()); writeError != nil {
		return "", fmt.Errorf("writing %s: %w", typeScriptPath, writeError)
	}
	if removeError := os.Remove(jsoncPath); removeError != nil {
		return "", fmt.Errorf("wrote %s, and deleting %s failed, so the directory holds both: %w", typeScriptPath,
			jsoncPath, removeError)
	}
	return fmt.Sprintf("wrote %s from %s, which it replaces, with the same settings", typeScriptPath, jsoncPath), nil
}

// cohereTypeScriptText is a Cohere.ts whose default export is the object contents, a settings file's text, holds.
// standardized is contents with its comments made spaces at their offsets (jsonc.Standardize), which finds where the
// object begins and ends. A comment before the object goes above the export and one after it goes below, since a line
// comment after the closing brace would otherwise comment out the `satisfies` that follows it.
func cohereTypeScriptText(contents []byte, standardized []byte) (string, error) {
	start := bytes.IndexFunc(standardized, func(character rune) bool { return !unicode.IsSpace(character) })
	end := bytes.LastIndexFunc(standardized, func(character rune) bool { return !unicode.IsSpace(character) })
	if start < 0 || standardized[start] != '{' || standardized[end] != '}' {
		return "", errors.New("it holds no object, and a settings file is one")
	}
	leading := strings.TrimSpace(string(contents[:start]))
	if leading != "" {
		leading += "\n"
	}
	trailing := strings.TrimSpace(string(contents[end+1:]))
	if trailing != "" {
		trailing += "\n"
	}
	return "import type { " + typescript_literal.InterfaceName + " } from '" + typescript_literal.ModuleSpecifier +
		"';\n\n" + leading + "export default " + string(contents[start:end+1]) + " satisfies " +
		typescript_literal.InterfaceName + ";\n" + trailing, nil
}

// sameJson reports whether two JSON documents hold the same value, the order of an object's keys aside and numbers
// compared by value, since a formatter may respell one (`1.50` as `1.5`) without changing what it says.
func sameJson(left []byte, right []byte) (bool, error) {
	leftValue, leftError := json_value.Parse(left)
	if leftError != nil {
		return false, leftError
	}
	rightValue, rightError := json_value.Parse(right)
	if rightError != nil {
		return false, rightError
	}
	return sameValue(leftValue, rightValue), nil
}

// sameValue reports whether two decoded JSON values are the same, shape by shape.
func sameValue(left json_value.Value, right json_value.Value) bool {
	switch left := left.(type) {
	case json_value.Object:
		right, isObject := right.(json_value.Object)
		if !isObject || len(left) != len(right) {
			return false
		}
		for key, leftMember := range left {
			rightMember, present := right[key]
			if !present || !sameValue(leftMember, rightMember) {
				return false
			}
		}
		return true
	case json_value.Array:
		right, isArray := right.(json_value.Array)
		if !isArray || len(left) != len(right) {
			return false
		}
		for index := range left {
			if !sameValue(left[index], right[index]) {
				return false
			}
		}
		return true
	case json_value.Number:
		right, isNumber := right.(json_value.Number)
		if !isNumber {
			return false
		}
		leftNumber, leftError := strconv.ParseFloat(string(left), 64)
		rightNumber, rightError := strconv.ParseFloat(string(right), 64)
		return leftError == nil && rightError == nil && leftNumber == rightNumber
	case json_value.String, json_value.Boolean, json_value.Null:
		// Each compares as the plain value it is.
		return left == right
	}
	return false
}
