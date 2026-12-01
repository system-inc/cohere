package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	tailwind "github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/collapse"
)

// placesPerLine is how many places one string of the record's place list holds, so the list reads as lines.
const placesPerLine = 64

// measuredDocument is what enumerate.mjs measured, with the parts the record keeps as they are left raw.
type measuredDocument struct {
	TailwindVersion     string                  `json:"tailwindVersion"`
	EntryPoint          string                  `json:"entryPoint"`
	KeysByNamespace     json.RawMessage         `json:"keysByNamespace"`
	UtilityBlocks       json.RawMessage         `json:"utilityBlocks"`
	PerDeclarationRoots json.RawMessage         `json:"perDeclarationRoots"`
	KnownExceptions     json.RawMessage         `json:"knownExceptions"`
	ShadowQuirkProbes   json.RawMessage         `json:"shadowQuirkProbes"`
	DefaultThemeEntries map[string]string       `json:"defaultThemeEntries"`
	SyntheticCases      []measuredSyntheticCase `json:"syntheticCases"`
	NullReadings        int                     `json:"nullReadings"`
	Cases               []measuredCase          `json:"cases"`
}

// measuredSyntheticCase is one synthetic design system as enumerate.mjs measured it.
type measuredSyntheticCase struct {
	Name          string            `json:"name"`
	Stylesheet    string            `json:"stylesheet"`
	RejectionOnly bool              `json:"rejectionOnly"`
	ThemeEntries  map[string]string `json:"themeEntries"`
	UtilityBlocks json.RawMessage   `json:"utilityBlocks"`
	Cases         json.RawMessage   `json:"cases"`
}

// measuredCase is one class, Tailwind's parse of it and its reading, null where Tailwind gave none.
type measuredCase struct {
	ClassName     string           `json:"className"`
	CandidateKind *string          `json:"candidateKind"`
	Root          *string          `json:"root"`
	ValueKind     *string          `json:"valueKind"`
	Value         *string          `json:"value"`
	ValueDataType *string          `json:"valueDataType"`
	Fraction      *string          `json:"fraction"`
	ModifierKind  *string          `json:"modifierKind"`
	Modifier      *string          `json:"modifier"`
	Reading       *json.RawMessage `json:"reading"`
}

// sweepParse is one distinct parse among the sweep's classes. RootIsSweepRoot stands for the root the class
// was written for, which nearly every parse names; a parse naming another root, or none, states it.
type sweepParse struct {
	CandidateKind   *string `json:"candidateKind"`
	RootIsSweepRoot bool    `json:"rootIsSweepRoot,omitempty"`
	Root            *string `json:"root,omitempty"`
	ValueKind       *string `json:"valueKind"`
	Value           *string `json:"value"`
	ValueDataType   *string `json:"valueDataType"`
	Fraction        *string `json:"fraction"`
	ModifierKind    *string `json:"modifierKind"`
	Modifier        *string `json:"modifier"`
}

// recordDocument is the fixture: what enumerate.mjs measured, with the sweep placed and the default theme
// stated once.
type recordDocument struct {
	TailwindVersion     string                  `json:"tailwindVersion"`
	EntryPoint          string                  `json:"entryPoint"`
	KeysByNamespace     json.RawMessage         `json:"keysByNamespace"`
	UtilityBlocks       json.RawMessage         `json:"utilityBlocks"`
	PerDeclarationRoots json.RawMessage         `json:"perDeclarationRoots"`
	KnownExceptions     json.RawMessage         `json:"knownExceptions"`
	ShadowQuirkProbes   json.RawMessage         `json:"shadowQuirkProbes"`
	DefaultTheme        recordedDigest          `json:"defaultTheme"`
	SyntheticCases      []measuredSyntheticCase `json:"syntheticCases"`
	NullReadings        int                     `json:"nullReadings"`
	Sweep               recordSweep             `json:"sweep"`
	Cases               []measuredCase          `json:"cases"`
}

// recordedDigest is a population's size and UtilityRecordDigest.
type recordedDigest struct {
	Count  int    `json:"count"`
	Digest string `json:"digest"`
}

// recordSweep is the sweep's answers by place: for each class in the population's order, `parse.reading`,
// indices into Parses and Readings.
type recordSweep struct {
	recordedDigest
	Parses   []sweepParse       `json:"parses"`
	Readings []*json.RawMessage `json:"readings"`
	Places   []string           `json:"places"`
}

// record turns what enumerate.mjs measured into the fixture, failing for a swept class it did not measure
// or a synthetic system that dropped a default entry, which the record could not state.
func record(measuredBytes []byte, sweep []tailwind.UtilitySweepClass) ([]byte, error) {
	var measured measuredDocument
	if decodeError := json.Unmarshal(measuredBytes, &measured); decodeError != nil {
		return nil, fmt.Errorf("decoding the measurement: %w", decodeError)
	}
	document := recordDocument{
		TailwindVersion:     measured.TailwindVersion,
		EntryPoint:          measured.EntryPoint,
		KeysByNamespace:     measured.KeysByNamespace,
		UtilityBlocks:       measured.UtilityBlocks,
		PerDeclarationRoots: measured.PerDeclarationRoots,
		KnownExceptions:     measured.KnownExceptions,
		ShadowQuirkProbes:   measured.ShadowQuirkProbes,
		NullReadings:        measured.NullReadings,
	}

	var defaultLines []string
	for _, key := range slices.Sorted(maps.Keys(measured.DefaultThemeEntries)) {
		defaultLines = append(defaultLines, key+"\t"+measured.DefaultThemeEntries[key])
	}
	document.DefaultTheme = recordedDigest{Count: len(defaultLines), Digest: tailwind.UtilityRecordDigest(defaultLines)}
	for _, syntheticCase := range measured.SyntheticCases {
		own := map[string]string{}
		for key, value := range syntheticCase.ThemeEntries {
			if defaultValue, isDefault := measured.DefaultThemeEntries[key]; !isDefault || defaultValue != value {
				own[key] = value
			}
		}
		for key := range measured.DefaultThemeEntries {
			if _, present := syntheticCase.ThemeEntries[key]; !present {
				return nil, fmt.Errorf("synthetic system %s has no %s, and the record states only what it adds",
					syntheticCase.Name, key)
			}
		}
		syntheticCase.ThemeEntries = own
		document.SyntheticCases = append(document.SyntheticCases, syntheticCase)
	}

	byClassName := make(map[string]measuredCase, len(measured.Cases))
	for _, measuredCase := range measured.Cases {
		byClassName[measuredCase.ClassName] = measuredCase
	}
	swept := map[string]bool{}
	parseIndex := map[string]int{}
	readingIndex := map[string]int{}
	var places []string
	for _, class := range sweep {
		measuredCase, found := byClassName[class.ClassName]
		if !found {
			return nil, fmt.Errorf("enumerate.mjs measured no %s of the sweep", class.ClassName)
		}
		swept[class.ClassName] = true
		parse := sweepParse{
			CandidateKind: measuredCase.CandidateKind,
			Root:          measuredCase.Root,
			ValueKind:     measuredCase.ValueKind,
			Value:         measuredCase.Value,
			ValueDataType: measuredCase.ValueDataType,
			Fraction:      measuredCase.Fraction,
			ModifierKind:  measuredCase.ModifierKind,
			Modifier:      measuredCase.Modifier,
		}
		if parse.Root != nil && *parse.Root == class.Root {
			parse.RootIsSweepRoot, parse.Root = true, nil
		}
		parseKey, parseError := json.Marshal(parse)
		if parseError != nil {
			return nil, parseError
		}
		parseAt, interned := parseIndex[string(parseKey)]
		if !interned {
			parseAt = len(document.Sweep.Parses)
			parseIndex[string(parseKey)] = parseAt
			document.Sweep.Parses = append(document.Sweep.Parses, parse)
		}
		readingKey := "null"
		if measuredCase.Reading != nil {
			readingKey = string(*measuredCase.Reading)
		}
		readingAt, interned := readingIndex[readingKey]
		if !interned {
			readingAt = len(document.Sweep.Readings)
			readingIndex[readingKey] = readingAt
			document.Sweep.Readings = append(document.Sweep.Readings, measuredCase.Reading)
		}
		places = append(places, strconv.Itoa(parseAt)+"."+strconv.Itoa(readingAt))
	}
	for start := 0; start < len(places); start += placesPerLine {
		document.Sweep.Places = append(document.Sweep.Places,
			strings.Join(places[start:min(start+placesPerLine, len(places))], " "))
	}
	document.Sweep.recordedDigest = recordedDigest{
		Count:  len(sweep),
		Digest: tailwind.UtilityRecordDigest(tailwind.UtilitySweepLines(sweep)),
	}
	for _, measuredCase := range measured.Cases {
		if !swept[measuredCase.ClassName] {
			document.Cases = append(document.Cases, measuredCase)
		}
	}
	return json.Marshal(document)
}
