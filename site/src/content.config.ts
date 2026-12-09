// SPDX-License-Identifier: Apache-2.0
// The pages of the docs, synced from docs/ by scripts/sync-docs.mjs. A page
// without a title fails the build.
import { defineCollection } from 'astro:content';
import { glob } from 'astro/loaders';
import { z } from 'astro/zod';

export const collections = {
	docs: defineCollection({
		loader: glob({ pattern: '**/*.md', base: './src/content/docs' }),
		schema: z.object({
			// The first heading of the page in docs/.
			title: z.string(),
			// Its path in docs/, for the "Edit on GitHub" link.
			source: z.string(),
			// The latest release, when the repository has one.
			release: z.string().optional(),
		}),
	}),
};
