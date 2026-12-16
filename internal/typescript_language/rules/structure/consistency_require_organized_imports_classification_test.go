package structure

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestConsistencyOrganizeImportsClassification pins the heading each import is written under, in each tree.
//
// Each row is one import statement and its heading. The verdict is read by asking the rule whether a file holding
// that one import under that one header is organized: a header naming the right heading is silent and any other
// reports, so a disagreement surfaces as a finding rather than as silence.
func TestConsistencyOrganizeImportsClassification(test *testing.T) {
	test.Parallel()

	testCases := []struct {
		tree       organizedTree
		importLine string
		heading    string
	}{
		{importLine: "import x from 'node:path';", heading: "Platform"},
		{importLine: "import x from 'fs';", heading: "Platform"},
		{importLine: "import x from 'fs/promises';", heading: "Platform"},
		{importLine: "import x from 'cloudflare:workers';", heading: "Platform"},
		{importLine: "import type { ExportedHandler } from '@cloudflare/workers-types';", heading: "Platform"},
		{importLine: "import x from 'react';", heading: "Platform"},
		{importLine: "import x from 'react/jsx-runtime';", heading: "Platform"},
		{importLine: "import x from 'react-dom';", heading: "Platform"},
		{importLine: "import x from 'react-dom/client';", heading: "Platform"},
		{importLine: "import x from 'next';", heading: "Platform"},
		{importLine: "import x from 'next/server';", heading: "Platform"},
		{importLine: "import type { T } from 'react';", heading: "Platform"},
		{importLine: "import x from 'next-intl';", heading: "Third-party"},
		{importLine: "import x from '@cloudflare/containers';", heading: "Third-party"},
		{importLine: "import x from 'lodash';", heading: "Third-party"},
		{importLine: "import { useQuery } from '@tanstack/react-query';", heading: "Third-party"},
		{importLine: "import x from 'motion/react';", heading: "Third-party"},
		{importLine: "import x from '@phosphor-icons/react';", heading: "Third-party"},
		{importLine: "import type { T } from 'lodash';", heading: "Third-party"},
		{importLine: "import x from '@nexus/source/Thing';", heading: "Nexus"},
		{importLine: "import type { T } from '@nexus/source/Thing';", heading: "Nexus"},
		{importLine: "import x from '@nexus-projects/x';", heading: "Third-party"},
		{importLine: "import x from '@structure/source/components/Button';", heading: "Structure"},
		{importLine: "import { useThing } from '@structure/source/hooks/useThing';", heading: "Structure"},
		{importLine: "import { ThingProvider } from '@structure/source/ThingProvider';", heading: "Structure"},
		{importLine: "import type { T } from '@structure/source/Thing';", heading: "Structure"},
		{importLine: "import x from '@structure/assets/logo.svg';", heading: "Structure"},
		{importLine: "import x from '@base/source/Thing';", heading: "Third-party"},
		{importLine: "import x from '@nexus-project/source/Thing';", heading: "Nexus Project"},
		{importLine: "import x from '@project/Project';", heading: "Project"},
		{importLine: "import x from '@project/app/components/Thing';", heading: "Project"},
		{importLine: "import x from './Thing';", heading: "Local"},
		{importLine: "import x from '../../Thing';", heading: "Local"},
		{importLine: "import x from './logo.svg';", heading: "Local"},
		{importLine: "import { useThing } from './hooks/useThing';", heading: "Local"},
		{importLine: "import x from './libraries/nexus/Thing';", heading: "Local"},
		{importLine: "import x from '.';", heading: "Local"},
		{importLine: "import '@structure/source/utilities/A';", heading: "Structure"},
		{importLine: "import 'alpha';", heading: "Third-party"},
		{tree: baseTree, importLine: "import x from '@base/source/Thing';", heading: "Base"},
		{tree: baseTree, importLine: "import { useEmailTemplateSettings } from '@base/source/Email';", heading: "Base"},
		{tree: baseTree, importLine: "import x from '@structure/source/Thing';", heading: "Third-party"},
		{tree: baseTree, importLine: "import x from '@basement/x';", heading: "Third-party"},
		{tree: baseTree, importLine: "import x from '@base-ui/react';", heading: "Third-party"},
		{tree: baseTree, importLine: "import x from '../base/thing';", heading: "Local"},
		{tree: connectedTree, importLine: "import x from '@connected/app/Feed';", heading: "Connected"},
		{tree: connectedTree, importLine: "import x from '@nexus/connected/Thing';", heading: "Nexus"},
		{tree: noPathsTree, importLine: "import x from '@nexus/source/Thing';", heading: "Third-party"},
		{tree: noPathsTree, importLine: "import x from '@project/Project';", heading: "Third-party"},
		{tree: noPathsTree, importLine: "import x from 'react';", heading: "Platform"},
		{tree: noPathsTree, importLine: "import x from './Thing';", heading: "Local"},
	}

	for _, testCase := range testCases {
		test.Run(string(testCase.tree)+" "+testCase.importLine+" -> "+testCase.heading, func(test *testing.T) {
			test.Parallel()
			source := strings.Join([]string{
				"// Dependencies - " + testCase.heading,
				testCase.importLine,
				"",
				"export const X = 1;",
				"",
			}, "\n")
			rule_testing.ExpectClean(test, runOrganized(test, testCase.tree, source))
		})
	}
}
