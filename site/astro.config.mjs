// SPDX-License-Identifier: Apache-2.0
import starlight from '@astrojs/starlight';
import { defineConfig } from 'astro/config';
import mermaid from 'astro-mermaid';

// The pages come from docs/, translated by scripts/sync-docs.mjs.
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
	integrations: [
		// Before Starlight, so that its code blocks are left to Mermaid.
		mermaid({ autoTheme: true }),
		starlight({
			title: 'Vesper',
			description: 'Ephemeral preview environments for Kubernetes, one per pull request.',
			logo: { light: './src/assets/mark-night.svg', dark: './src/assets/mark.svg' },
			favicon: '/favicon.svg',
			social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/eventide-oss/vesper' }],
			customCss: [
				'@fontsource-variable/inter',
				'@fontsource-variable/jetbrains-mono',
				'./src/styles/vesper.css',
			],
			// The eight sections of the docs, one folder of docs/ each (#252).
			sidebar: [
				{ label: 'Get started', items: ['overview', 'get-started/quickstart', 'get-started/try-on-a-server'] },
				{ label: 'Guides', items: ['guides/github-integration', 'guides/databases', 'guides/gitops', 'guides/troubleshooting'] },
				{ label: 'Security', items: [{ label: 'Security model', slug: 'security' }] },
				{
					label: 'Architecture',
					items: [
						{ label: 'Overview', slug: 'architecture' },
						{ label: 'Isolation', slug: 'architecture/isolation' },
						{ label: 'Lifecycle and TTL', slug: 'architecture/lifecycle' },
						{ label: 'Multi-service previews', slug: 'architecture/multi-service' },
						{ label: 'GitHub integration', slug: 'architecture/github-integration' },
						{ label: 'HTTPS for previews', slug: 'architecture/https' },
						{ label: 'Implementation', slug: 'architecture/implementation' },
					],
				},
				{ label: 'Compare', items: ['compare/argo-cd-and-flux'] },
				{
					label: 'Reference',
					items: ['reference/cli', 'reference/cheatsheet', 'reference/crd', 'reference/preview-sources', 'reference/metrics'],
				},
				{ label: 'Project', items: ['project/development', 'project/release', 'project/brand'] },
			],
		}),
	],
});
