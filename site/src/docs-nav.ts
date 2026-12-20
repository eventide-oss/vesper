// SPDX-License-Identifier: Apache-2.0
// The sections of the docs, in reading order (#252). The sidebar shows them,
// and the previous and next links follow this order. A page takes its title
// from docs/ unless a shorter label is given here.

export interface NavItem {
	slug: string;
	label?: string;
}

export interface NavSection {
	label: string;
	items: NavItem[];
}

export const sections: NavSection[] = [
	{
		label: 'Get started',
		items: [{ slug: 'overview', label: 'Overview' }, { slug: 'get-started/quickstart' }, { slug: 'get-started/try-on-a-server' }],
	},
	{
		label: 'Guides',
		items: [
			{ slug: 'guides/github-integration' },
			{ slug: 'guides/multi-service' },
			{ slug: 'guides/databases' },
			{ slug: 'guides/private-images' },
			{ slug: 'guides/gitops' },
			{ slug: 'guides/troubleshooting' },
		],
	},
	{ label: 'Security', items: [{ slug: 'security', label: 'Security model' }] },
	{
		label: 'Architecture',
		items: [
			{ slug: 'architecture', label: 'Overview' },
			{ slug: 'architecture/isolation', label: 'Isolation' },
			{ slug: 'architecture/lifecycle', label: 'Lifecycle and TTL' },
			{ slug: 'architecture/multi-service', label: 'Multi-service previews' },
			{ slug: 'architecture/github-integration', label: 'GitHub integration' },
			{ slug: 'architecture/https', label: 'HTTPS for previews' },
			{ slug: 'architecture/private-images', label: 'Private images' },
			{ slug: 'architecture/implementation', label: 'Implementation' },
		],
	},
	{ label: 'Compare', items: [{ slug: 'compare/argo-cd-and-flux' }] },
	{
		label: 'Reference',
		items: [
			{ slug: 'reference/cli' },
			{ slug: 'reference/cheatsheet' },
			{ slug: 'reference/crd' },
			{ slug: 'reference/preview-sources' },
			{ slug: 'reference/metrics' },
		],
	},
	{ label: 'Project', items: [{ slug: 'project/development' }, { slug: 'project/release' }, { slug: 'project/brand' }] },
];
