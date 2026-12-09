# Brand

Vesper is the evening star, Venus at dusk: it appears, shines for a while,
and is gone before dawn. A preview does the same: it appears with a pull
request, serves it while it is reviewed, and is deleted when its time to live
ends, leaving nothing behind.

Vesper belongs to [eventide-oss](https://github.com/eventide-oss), whose logo
is a sunset with an evening star. The Vesper star is drawn on its own, with
curved branches, so that it is distinct from the straight star of the Eventide
logo, which is never cut out of it.

## The logo

| File | Use |
| --- | --- |
| [`images/icon.svg`](../images/icon.svg) | The icon: the star at the top of its path across the night sky, over the horizon. Avatars, favicons, the site. |
| [`images/mark.svg`](../images/mark.svg) | The star alone, in Cream, on Night or Indigo: inline with text, in the CLI, as a bullet. |
| [`images/mark-night.svg`](../images/mark-night.svg) | The star alone, in Night, on a light background. |
| [`images/banner.png`](../images/banner.png) | The banner of the README. |
| [`images/social-preview.png`](../images/social-preview.png) | The preview of a link to the repository (1280×640), set in the settings of the repository. |

The name is written `vesper`, in lowercase, next to the star in the logo, in
Inter Semi Bold; and `Vesper` in sentences.

## Colors

Vesper uses the six colors of Eventide. Eventide puts Dusk, the sun, first;
Vesper puts Gold and Cream, the star, first.

| Color | Hex | Use in Vesper |
| --- | --- | --- |
| Night | `#101026` | main background |
| Indigo | `#14142E` | surfaces and cards |
| Violet | `#4A2670` | the sky; the `Pending` phase |
| Dusk | `#F2784B` | the `Expired` and `Failed` phases, and alerts |
| Gold | `#FFE29A` | the accent: the star, links, the `Ready` phase |
| Cream | `#FFF4D6` | text and the star |

### The colors of the phases

The same colors mean the same phase everywhere: the CLI, the site and the
docs.

| Phase | Color | Meaning |
| --- | --- | --- |
| `Pending` | Violet | the star rises |
| `Ready` | Gold | it shines |
| `Expired` | Dusk | it sets |
| `Failed` | Dusk | something blocks it; the reason says what |

## Type

Instrument Sans for titles and text; JetBrains Mono for code, commands and
labels. Titles are set light and tight, often in two tones: the first sentence
in Cream or Night, the second muted.

On the site, night bands carry the product (the hero, the proofs, the
terminal) and alternate with bands on a paper ground, `#F7F3EA`, that carry
the story. The tokens are in
[`site/src/styles/tokens.css`](../../site/src/styles/tokens.css).

## Rules

Do:

- Put the star in Cream or Gold on Night or Indigo, and in Night on a light
  background.
- Keep the curved star, distinct from the straight star of Eventide.
- Use the colors of the phases the same way everywhere.

Avoid:

- Cutting the star out of the Eventide logo to use it alone.
- Adding a moon, planets or other stars.
- A Dusk star outside of the `Expired` and `Failed` phases and alerts.
- Animating the star out of its cycle: it rises, shines and sets.

The source files of the identity are kept in the Figma file of eventide-oss,
by the maintainers.
