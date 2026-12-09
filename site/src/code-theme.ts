// SPDX-License-Identifier: Apache-2.0
// The colors of code in the docs, for Shiki: a night panel, strings in Gold,
// keywords and keys in Violet, comments muted. Every color reads at 4.5:1 or
// more on Night.

export const codeTheme = {
	name: 'vesper-night',
	type: 'dark',
	colors: {
		'editor.background': '#101026',
		'editor.foreground': '#CFC7B8',
	},
	tokenColors: [
		{ settings: { foreground: '#CFC7B8' } },
		{ scope: ['comment', 'punctuation.definition.comment'], settings: { foreground: '#9A93A8' } },
		{ scope: ['string', 'string.quoted', 'string.unquoted.plain'], settings: { foreground: '#FFE29A' } },
		{
			scope: ['keyword', 'storage', 'keyword.control', 'support.function.builtin', 'entity.name.tag', 'support.type.property-name'],
			settings: { foreground: '#C9BBEE' },
		},
		{ scope: ['entity.name.function', 'support.function', 'entity.name.command'], settings: { foreground: '#FFF4D6' } },
		{ scope: ['constant', 'constant.numeric', 'constant.language', 'variable.other.constant'], settings: { foreground: '#F2B48F' } },
		{ scope: ['variable', 'variable.parameter', 'variable.other'], settings: { foreground: '#FFF4D6' } },
		{ scope: ['punctuation', 'keyword.operator', 'meta.brace'], settings: { foreground: '#A49DB8' } },
	],
};
