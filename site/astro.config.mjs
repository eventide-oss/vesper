// SPDX-License-Identifier: Apache-2.0
import sitemap from '@astrojs/sitemap';
import { defineConfig } from 'astro/config';
import mermaid from 'astro-mermaid';
import { codeTheme } from './src/code-theme.ts';

// The pages come from docs/, translated by scripts/sync-docs.mjs; the layout
// of the site and of the docs is our own (#259, #260).
export default defineConfig({
	// Served at the root of its own domain: see docs/project/development.md.
	site: 'https://vesperctl.dvmnthonyy.me',
	trailingSlash: 'always',
	// The pages moved into the sections of the docs (#253): links already
	// shared keep working.
	redirects: {
		'/quickstart/': '/get-started/quickstart/',
		'/try-on-a-server/': '/get-started/try-on-a-server/',
		'/github-integration/': '/guides/github-integration/',
		'/databases/': '/guides/databases/',
		'/troubleshooting/': '/guides/troubleshooting/',
		'/gitops-tools/': '/compare/argo-cd-and-flux/',
		'/cli/': '/reference/cli/',
		'/cheatsheet/': '/reference/cheatsheet/',
		'/crd-reference/': '/reference/crd/',
		'/preview-sources/': '/reference/preview-sources/',
		'/metrics/': '/reference/metrics/',
		'/development/': '/project/development/',
		'/release/': '/project/release/',
		'/brand/': '/project/brand/',
		'/adr/0000-template/': '/architecture/',
		'/architecture/decisions/0000-template/': '/architecture/',
		'/adr/0001-use-kubebuilder/': '/architecture/implementation/',
		'/architecture/decisions/0001-use-kubebuilder/': '/architecture/implementation/',
		'/adr/0002-namespace-per-preview/': '/architecture/isolation/',
		'/architecture/decisions/0002-namespace-per-preview/': '/architecture/isolation/',
		'/adr/0003-namespaced-preview-environment/': '/architecture/isolation/',
		'/architecture/decisions/0003-namespaced-preview-environment/': '/architecture/isolation/',
		'/adr/0004-ttl-semantics/': '/architecture/lifecycle/',
		'/architecture/decisions/0004-ttl-semantics/': '/architecture/lifecycle/',
		'/adr/0005-network-isolation/': '/architecture/isolation/',
		'/architecture/decisions/0005-network-isolation/': '/architecture/isolation/',
		'/adr/0006-preview-tls/': '/architecture/https/',
		'/architecture/decisions/0006-preview-tls/': '/architecture/https/',
		'/adr/0007-github-integration/': '/architecture/github-integration/',
		'/architecture/decisions/0007-github-integration/': '/architecture/github-integration/',
		'/adr/0008-multi-service-previews/': '/architecture/multi-service/',
		'/architecture/decisions/0008-multi-service-previews/': '/architecture/multi-service/',
	},
	markdown: {
		shikiConfig: { theme: codeTheme },
	},
	integrations: [
		sitemap(),
		// Diagrams in the colors of Vesper, drawn in the browser.
		mermaid({
			theme: 'base',
			autoTheme: false,
			enableLog: false,
			mermaidConfig: {
				fontFamily: 'Instrument Sans Variable, system-ui, sans-serif',
				themeVariables: {
					primaryColor: '#F7F3EA',
					primaryBorderColor: '#4A2670',
					primaryTextColor: '#101026',
					lineColor: '#5E5878',
					secondaryColor: '#FFF4D6',
					tertiaryColor: '#FFFFFF',
					noteBkgColor: '#FFF4D6',
					noteBorderColor: '#8A6A10',
				},
			},
		}),
	],
});
