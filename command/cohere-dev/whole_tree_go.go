package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// A whole tree reader that starts go (#a7n5308): guard's tests run go list and go build, so their key and their proof
// take in the one child the list allows, the go of the toolchain that built the keyed binary, whose `bin` is all the
// wrapper's `PATH` holds (wholeTreeWrapper). What that go is and the environment it reads come from the build of the
// readers, which runs in the environment their run will have (buildWholeTreeReaders), and each part is said on a line
// of its own (boxWholeTreeGoMarker).

// boxWholeTreeGoMarker opens each line a build of the whole tree readers says of the go it ran: `root`, `modules` and
// `cache`, each followed by that directory, `environment` followed by `go env -json` in base64, and `variable`
// followed by a variable's name and its value in base64, for every `GO` and `CGO_` variable of the build's environment
// and every name the build was asked of (wholeTreeVariables).
const boxWholeTreeGoMarker = "cohere-dev-gate: whole tree go "

// wholeTreeGo is the go a reader's test starts, as the build of the readers found it: its root, whose `bin` the
// wrapper's `PATH` names alone; its module cache and its build cache, which a test may read under; a digest of its
// `go env -json`; and each variable of the build's environment the build said, by its value.
type wholeTreeGo struct {
	root      string
	modules   string
	cache     string
	settings  string
	variables map[string]string
}

// poolMovedVariables are what cohere-dev's pool sets by its load, never by what a test reads: how many threads a
// process takes, so no part of a key or a digest holds them. `GOFLAGS`' -p is the other, taken out by withoutPoolFlags.
var poolMovedVariables = []string{"GOMAXPROCS"}

// readWholeTreeGo is the go the build of the readers said (boxWholeTreeGoMarker), or why output says none: a build
// that says no root, module cache, build cache or environment names no go a key could hold.
func readWholeTreeGo(output []byte) (*wholeTreeGo, error) {
	child := &wholeTreeGo{variables: map[string]string{}}
	var settings []byte
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	scanner.Buffer(make([]byte, 0, 1<<16), 1<<24)
	for scanner.Scan() {
		said, isGo := strings.CutPrefix(scanner.Text(), boxWholeTreeGoMarker)
		if !isGo {
			continue
		}
		kind, rest, _ := strings.Cut(said, " ")
		switch kind {
		case "root":
			child.root = rest
		case "modules":
			child.modules = rest
		case "cache":
			child.cache = rest
		case "environment":
			decoded, decodeError := base64.StdEncoding.DecodeString(rest)
			if decodeError != nil {
				return nil, fmt.Errorf("the build's go environment doesn't decode: %w", decodeError)
			}
			settings = decoded
		case "variable":
			name, encoded, _ := strings.Cut(rest, " ")
			value, decodeError := base64.StdEncoding.DecodeString(encoded)
			if decodeError != nil {
				return nil, fmt.Errorf("the build's %s doesn't decode: %w", name, decodeError)
			}
			child.variables[name] = strings.TrimSuffix(string(value), "\n")
		}
	}
	if scanError := scanner.Err(); scanError != nil {
		return nil, scanError
	}
	for _, part := range []struct{ name, value string }{
		{"root", child.root}, {"module cache", child.modules}, {"build cache", child.cache},
		{"environment", string(settings)},
	} {
		if strings.TrimSpace(part.value) == "" {
			return nil, fmt.Errorf("the build said no go %s", part.name)
		}
	}
	digest, digestError := goSettingsDigest(settings)
	if digestError != nil {
		return nil, digestError
	}
	child.settings = digest
	return child, nil
}

// goSettingsDigest is the sha256 of `go env -json`'s settings, each `name=value` in name order, with what the pool
// moves taken out (poolMovedVariables, withoutPoolFlags), so a load that gave the build other threads moves nothing.
func goSettingsDigest(settings []byte) (string, error) {
	values := map[string]string{}
	if decodeError := json.Unmarshal(settings, &values); decodeError != nil {
		return "", fmt.Errorf("the build's go env -json doesn't read: %w", decodeError)
	}
	return variablesDigest(values), nil
}

// variablesDigest is the sha256 of values, each `name=value` in name order, the pool's own taken out.
func variablesDigest(values map[string]string) string {
	hash := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if slices.Contains(poolMovedVariables, name) {
			continue
		}
		value := values[name]
		if name == "GOFLAGS" {
			value = withoutPoolFlags(value)
		}
		fmt.Fprintf(hash, "%s=%s\x00", name, value)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// withoutPoolFlags is goFlags less the pool's -p, as `-p=N` or `-p N`, which says how many packages go builds at once
// and never what it builds.
func withoutPoolFlags(goFlags string) string {
	fields := strings.Fields(goFlags)
	kept := []string{}
	for index := 0; index < len(fields); index++ {
		if strings.HasPrefix(fields[index], "-p=") {
			continue
		}
		if fields[index] == "-p" {
			index++
			continue
		}
		kept = append(kept, fields[index])
	}
	return strings.Join(kept, " ")
}

// goVariables is the digest of child's `GO` and `CGO_` variables, the pool's own taken out.
func (child *wholeTreeGo) goVariables() string {
	values := map[string]string{}
	for name, value := range child.variables {
		if strings.HasPrefix(name, "GO") || strings.HasPrefix(name, "CGO_") {
			values[name] = value
		}
	}
	return variablesDigest(values)
}
