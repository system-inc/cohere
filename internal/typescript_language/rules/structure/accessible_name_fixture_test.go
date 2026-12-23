package structure

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// accessibleNameFile is the page each row's JSX is written in.
const accessibleNameFile = "source/pages/Page.tsx"

// accessibleNameReact stands in for React's types, each interface and property named as React names it, since an icon
// is known by them.
const accessibleNameReact = `
declare namespace JSX {
    interface Element { readonly kind: 'Element' }
    type ElementType = string | ((properties: any) => unknown);
    interface ElementChildrenAttribute { children: {} }
    interface IntrinsicAttributes { key?: string }
    interface IntrinsicElements { [name: string]: any }
}
declare module 'react' {
    export type ReactNode = JSX.Element | string | number | boolean | null | undefined | ReactNode[];
    export interface HTMLAttributes { id?: string; title?: string; children?: ReactNode; 'aria-label'?: string;
        'aria-labelledby'?: string; 'aria-hidden'?: boolean | 'true' | 'false'; onClick?: () => void }
    export interface ImgHTMLAttributes extends HTMLAttributes { alt?: string; src?: string; useMap?: string }
    export interface SVGAttributes extends HTMLAttributes { viewBox?: string; className?: string }
    export interface SVGProps extends SVGAttributes { ref?: (element: unknown) => void }
    export interface FunctionComponent<Properties> { (properties: Properties): ReactNode; displayName?: string }
}
declare module '*.svg' {
    const content: any;
    export default content;
}
declare module 'icons' {
    import type { FunctionComponent, SVGProps } from 'react';
    export interface IconProps extends Omit<SVGProps, 'ref'> { alt?: string; size?: number }
    export type Icon = FunctionComponent<IconProps>;
    export const CloseIcon: Icon;
    export const StarIcon: Icon;
    export const Badge: FunctionComponent<{ size?: number }>;
}
declare module 'next/image' {
    import type { ImgHTMLAttributes } from 'react';
    export type ImageProps = Omit<ImgHTMLAttributes, 'alt' | 'src'> & { alt: string; src: string };
    export default function Image(properties: ImageProps): JSX.Element;
}
declare module 'widgets' {
    import type { HTMLAttributes } from 'react';
    export function Pill(properties: HTMLAttributes & { hint?: string }): JSX.Element;
}
`

// These are where the fixture's `paths` map Structure's components.
const (
	accessibleNameButtonFile         = "libraries/structure/source/components/buttons/Button.tsx"
	accessibleNameAnimatedButtonFile = "libraries/structure/source/components/buttons/AnimatedButton.tsx"
	accessibleNameTipButtonFile      = "libraries/structure/source/components/buttons/TipButton.tsx"
	accessibleNameLinkFile           = "libraries/structure/source/components/navigation/Link.tsx"
)

// accessibleNameButton stands in for Structure's Button, whose tip names it.
const accessibleNameButton = `
import type { FunctionComponent, HTMLAttributes, ReactNode, SVGProps } from 'react';
export interface ButtonProperties extends HTMLAttributes {
    icon?: FunctionComponent<SVGProps> | ReactNode;
    tip?: ReactNode;
    asChild?: boolean;
    href?: string;
}
export function Button(properties: ButtonProperties) {
    return <button {...properties} />;
}
`

// accessibleNameAnimatedButton stands in for Structure's AnimatedButton, which takes Button's properties. It draws a
// plain button, so a row can change what Button's module exports.
const accessibleNameAnimatedButton = `
import type { ButtonProperties } from '@structure/source/components/buttons/Button';
export function AnimatedButton(properties: ButtonProperties) {
    return <button {...properties} />;
}
`

// accessibleNameTipButton stands in for Structure's TipButton, which draws its tip beside its button.
const accessibleNameTipButton = `
import type { ButtonProperties } from '@structure/source/components/buttons/Button';
export function TipButton({ tip, ...properties }: ButtonProperties) {
    return <div><button {...properties} />{tip}</div>;
}
`

// accessibleNameLink stands in for Structure's Link.
const accessibleNameLink = `
import type { HTMLAttributes } from 'react';
export function Link(properties: HTMLAttributes & { href: string }) {
    return <a {...properties} />;
}
`

// accessibleNameTsconfig is a project that reaches Structure by its alias.
const accessibleNameTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"jsx": "preserve",
		"paths": { "@structure/*": ["./libraries/structure/*"] }
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// accessibleNameOpening is what every row's page imports and is handed, so a row is only its JSX.
const accessibleNameOpening = `
import type { FunctionComponent, HTMLAttributes, ReactNode, SVGProps } from 'react';
import { Badge, CloseIcon, StarIcon, type Icon } from 'icons';
import Image from 'next/image';
import { Pill } from 'widgets';
import { AnimatedButton } from '@structure/source/components/buttons/AnimatedButton';
import { Button } from '@structure/source/components/buttons/Button';
import { TipButton } from '@structure/source/components/buttons/TipButton';
import { Link } from '@structure/source/components/navigation/Link';
import Logo from '../assets/Logo.svg';
interface PageProperties extends HTMLAttributes {
    label: string; optionalLabel?: string; count: number; isOpen: boolean; node: ReactNode; anything: any;
    branded: string & { readonly brand: 'Words' }; icon: Icon; eitherIcon: Icon | FunctionComponent<SVGProps>;
    mixedIcon: Icon | FunctionComponent<{ size?: number }>;
}
function ProjectIcon(properties: SVGProps) {
    return <svg {...properties} />;
}
export const Kept = [Badge, CloseIcon, StarIcon, Image, Pill, AnimatedButton, Button, TipButton, Link, Logo,
    ProjectIcon];
export function Page<Words extends string>(properties: PageProperties & { words: Words }) {
    const PropertyIcon = properties.icon;
    const EitherIcon = properties.eitherIcon;
    const MixedIcon = properties.mixedIcon;
    void [PropertyIcon, EitherIcon, MixedIcon];
    return (
`

// accessibleNamePage is a page drawing one piece of JSX.
func accessibleNamePage(drawn string) string {
	return accessibleNameOpening + drawn + "\n    );\n}\n"
}

// accessibleNameFiles is the fixture's program with subject as the page, and edits in place of the fixture's own files.
func accessibleNameFiles(subject string, edits map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":                  accessibleNameTsconfig,
		"globals.d.ts":                   accessibleNameReact,
		accessibleNameButtonFile:         accessibleNameButton,
		accessibleNameAnimatedButtonFile: accessibleNameAnimatedButton,
		accessibleNameTipButtonFile:      accessibleNameTipButton,
		accessibleNameLinkFile:           accessibleNameLink,
		accessibleNameFile:               subject,
	}
	for name, contents := range edits {
		files[name] = contents
	}
	return files
}

// accessibleNameBare is the rule turned on with no options, as the sets turn it on.
var accessibleNameBare = rule.Given[ReactElementRequireAccessibleNameOptions]{}

// accessibleNameListing is the rule turned on with a project's own components.
func accessibleNameListing(
	components ...AccessibleNameComponent,
) rule.Given[ReactElementRequireAccessibleNameOptions] {
	return rule.Configured(ReactElementRequireAccessibleNameOptions{Components: components})
}

// runAccessibleName runs the rule over a program's page, once the program is known to type-check, since a tag the
// checker can't resolve is no component and a quiet row would pass for the wrong reason.
func runAccessibleName(
	test *testing.T,
	files map[string]string,
	fileName string,
	options rule.Given[ReactElementRequireAccessibleNameOptions],
) rule_testing.Result {
	test.Helper()
	expectLocalizationProgramTypeChecks(test, files, fileName)
	return rule_testing.RunTypedFilesGiven(test, ReactElementRequireAccessibleName, files, fileName, options)
}
