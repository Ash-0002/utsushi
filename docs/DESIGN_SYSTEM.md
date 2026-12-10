# Design system — Layer Lines

The visual direction chosen from four candidates. Near-black ground, bone text,
one acid-lime accent, monospace for every number. The premise: this is a shop
run by engineers, and the specs are the selling point.

---

## Tokens

Defined once in `frontend/src/styles/tokens.css`, mirrored into
`tailwind.config.ts`. Never hardcode a hex in a component.

```css
:root {
  --void:        #0C0D0F;  /* page ground */
  --panel:       #16181C;  /* cards, header */
  --panel-2:     #1D2025;  /* image wells */
  --band:        #101216;  /* alternating sections */
  --line:        #26292F;  /* hairlines */
  --line-2:      #3A3E45;  /* interactive borders */
  --accent:      #C6F24E;  /* lime: price, CTA, focus */
  --accent-ink:  #0C0D0F;  /* text on accent */
  --second:      #5AC8E8;  /* cyan: PETG, secondary */
  --bone:        #E8E8E3;  /* body text */
  --muted:       #9D9E96;  /* secondary text */
  --dim:         #7E8078;  /* labels, meta */
  --radius:      4px;
  --radius-lg:   8px;
}
```

Alternatives explored and kept on file: Amber Workshop (warm dark), Blueprint,
Paper Grid, Clean Room (all light). Swapping is ~40 values in this one file.

## Type

| Role | Family | Weight | Notes |
| ---- | ------ | ------ | ----- |
| Display | Inter | 700 | `-2.4px` tracking at 68px, `-0.8px` at 24px |
| Body | Inter | 400 | 16px, line-height 1.6 |
| **Every number and label** | JetBrains Mono | 400/700 | Specs, prices, nav, buttons, order numbers |

The split is the single rule that makes this direction hold together. Prose in
Inter, anything measurable in mono.

## Spacing and layout

8px base. Container `max-width: 1240px`, padding 40px desktop / 16px mobile.
Section rhythm 72–80px desktop, 48px mobile.

---

## Components

| Component | Rules |
| --------- | ----- |
| `ProductCard` | Square image, name, spec line, hairline divider, price in lime + swatches. Lead time always present |
| `SpecLine` | `PLA+ / 0.24 / 66 G` — mono, 10px, `--dim`. Hidden at rest on grid cards, revealed on hover |
| `SwatchPicker` | 40px targets, 10px gaps. Unavailable = 35% opacity + `disabled`, never hidden |
| `Button` | Primary: lime fill, ink text, 4px radius. Ghost: 1px `--line-2`. Height 46–56px |
| `StatusPill` | Order status. Lime = done, cyan = in progress, amber = waiting, muted = cancelled |
| `PrintProgress` | The signature motif: layer-line stripes filling bottom-up |

---

## Motion

Six interactions, and deliberately nothing else.

| # | Interaction | Implementation |
| - | ----------- | -------------- |
| 1 | Card lift + spec reveal | `transform: translateY(-5px)`, border → lime, 180ms |
| 2 | Skeleton shimmer | Background-position keyframe in the card's own shape |
| 3 | Add to cart | Button becomes `QUEUED ✓` for 1.6s; header count scales 1.35 |
| 4 | Filter chips | Instant, in-memory, no spinner |
| 5 | Print progress | `height` keyframe over layer-line stripes. Loader and order status |
| 6 | Nav underline + section rise | `scaleX` from left; sections rise 16px, 100ms stagger, once |

**Four rules**

1. 150–250ms. Under 100ms is invisible; over 300ms feels slow.
2. `transform` and `opacity` only. Never animate width, height or margin on a real page — except the progress bar, which is small and deliberate.
3. One moving thing per eyeline.
4. `prefers-reduced-motion` disables all of it:

```css
@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after {
    animation-duration: .01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: .01ms !important;
  }
}
```

---

## Launching with a thin catalogue

The design assumes few products. Encoded rules:

- Round the grid with the custom-print tile so the last row is never half empty
- Do not pad with colour variants — one card, several swatches
- Hide every count until the numbers flatter you
- Four photos per object (plain, in use, in hand, scale) beats four more objects
- Fill the page with process: materials table, three-step band, reels strip
