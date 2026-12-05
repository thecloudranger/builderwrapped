# builderwrapped design system

The website and the posters share one system. Tokens live in `design/tokens.css`, which the site links to and the binary embeds into the story and posters.

## The idea: your year as a construction drawing

The product is for builders, and its maker is an architect. Every poster is a sheet from a set of drawings for one person's year:
- **Act 1, Vibes**: the sales brochure, printed in loud risograph pink and yellow.
- **Act 2, Plumbing**: the blueprint, white linework on cyanotype blue. Pipes, sections and a month-by-month elevation.
- **Act 3, What exploded**: the incident report. Hi-vis orange on deep navy, with the cause written in.

### The signature: the title strip
Every poster has an architect's title strip across its full width at the bottom (the horizontal form of a title block), and it holds real information:

```
┌──────────────────┬────────────────────┬──────────────────────┬────────┬────────┐
│ @handle          │ Harnesses          │ Source               │ Sheet  │ Scale  │
│ Builder wrapped  │ Claude Code, Codex │ rebuilt from prompt  │ 2 of 4 │ 1:1 yr │
│ 2026             │ OpenCode           │ log, git and shell   │        │        │
└──────────────────┴────────────────────┴──────────────────────┴────────┴────────┘
```

The title strip is the one memorable element. Everything around it stays quiet: no gradients for decoration, no glows, no stacks of cards.

## Color

| Token | Hex | Use |
|---|---|---|
| `--cyanotype` | `#1D3FA8` | Blueprint ground (Act 2), and the site's main ground |
| `--chalk` | `#EAF0FB` | Linework and text on cyanotype; the light ground |
| `--navy` | `#0C1838` | Deep ground for Act 3 and body text on chalk. Never pure black |
| `--hivis` | `#FF5B14` | Act 3 only: what exploded, warnings |
| `--riso-pink` | `#FF3D8B` | Act 1 ground |
| `--riso-yellow` | `#FFE14D` | Act 1 overprint, and the site's single call to action |

Contrast pairs that pass AA for large type: chalk on cyanotype, navy on chalk, navy on yellow, navy on pink, hivis on navy (big numbers only).

## Type

- **Big Shoulders Display** (OFL, Google Fonts). Headline numbers and titles, and the type inside the title block. Use it condensed and huge, tight at -0.02em: a number like `2,771` should fill the sheet's width.
- **Instrument Sans** (OFL). Body copy, captions and legends, in sentence case.
- **Monospace** only for real commands and paths that people will type (`npx builderwrapped`). Never for labels.

Scale, a 1.333 ratio from a 16px base: 12 · 16 · 21 · 28 · 38 · 50 · 67 · 89 · 119 · 159. Poster hero numbers go beyond the scale and fill the width.

Line length is 65 characters at most. Copy is left aligned. The only centered elements are hero numbers on the story-size posters.

## Layout

Posters sit on a 12-column drawing grid with a 48px margin, and the drawing frame is a 2px chalk border with corner registration ticks.

```
Plumbing poster (1080×1350)
┌─────────────────────────────────────┐
│ +                                 + │  registration ticks
│  2,771                              │  hero number, Big Shoulders
│  commits since March                │  caption, Instrument Sans
│                                     │
│  ▁▁▂▇▅▁▂▂▇█▄▂   ← month elevation   │  bars drawn as pipe sections;
│  M A M J J A S O N D                │  rebuilt months are hatched
│                                     │
│               ┌────────────────────┐│
│ +             │ title block        ││
└───────────────┴────────────────────┴┘
```

Sizes: X 1200×675, LinkedIn 1080×1350, story 1080×1920.

## Data rules

- **Hatching means rebuilt.** Months with token data are filled solid; months rebuilt from activity alone are drawn with 45° hatching, and the legend says so. That way the poster tells the truth on its own.
- Show each number once, at the precision it's actually known: "~890M tokens" when it's an estimate, "2,771 commits" when it's counted.

## Motion

The story has one orchestrated moment: on the first slide of each act, the drawing's linework draws itself in (stroke-dashoffset). Nothing else moves. With `prefers-reduced-motion`, everything shows at once.

## Voice

Plain, dry and a little proud, like a site foreman's notes. "73 projects started. 31 still breathing." Never "Wow!" and never emojis on the posters.
