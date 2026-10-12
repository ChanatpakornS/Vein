# Your hospital's design tokens

Each hospital builds Vein from its own copy of this source. Its look, the colours of its corporate identity (CI), the corners and the typeface, is set in one file, [`app/theme.css`](app/theme.css), and every screen follows it. Run every command here in `src/web/`.

## What you can change

| Section of `theme.css` | Tokens                                                            | Used for                                                                |
| ---------------------- | ----------------------------------------------------------------- | ----------------------------------------------------------------------- |
| 1. Brand               | `--color-primary-50` to `-950`                                    | buttons, links, today, the chosen tab, the focus ring                   |
|                        | `--color-secondary-50` to `-950`                                  | information notices, a second filled button                             |
|                        | `--color-neutral-50` to `-950`                                    | the background, text, lines and fields                                  |
| 2. Status              | `--color-danger-*`, `--color-warning-*`, `--color-success-*`      | a refusal, a warning, a thing done; leave them                          |
| 3. Roles               | `--color-primary: var(--color-primary-700)` and the rest          | which step of a scale each use takes; change one only when a check says |
| 4. Shape               | `--radius-control`, `--radius-card`, `--shadow-card`              | the corners of buttons and fields, of cards; a card's shadow            |
| 5. Type                | `--font-sans`, with the files in `app/fonts` and `app/layout.tsx` | the typeface (optional, see below)                                      |

The hospital's name comes from its organisation in Vein (`vein-api create-org`), and the shift types' colours from the Shift types step of its setup in the app; neither is in the theme.

## Change the colours

1. **Make the scales.** Put your CI colour into a Tailwind palette generator, such as [uicolors.app](https://uicolors.app), and copy its eleven steps, 50 (lightest) to 950 (darkest), as `#rrggbb`. Do this for primary, your main CI colour, and secondary, a second one (or keep Vein's blue). Neutral is optional: a grey, tinted a little toward your primary if you like.
2. **Replace the values** in section 1 of `app/theme.css`, keeping the names. For a violet primary:

   ```css
   --color-primary-50: #f5f3ff;
   --color-primary-100: #ede9fe;
   --color-primary-200: #ddd6fe;
   --color-primary-300: #c4b5fd;
   --color-primary-400: #a78bfa;
   --color-primary-500: #8b5cf6;
   --color-primary-600: #7c3aed;
   --color-primary-700: #6d28d9;
   --color-primary-800: #5b21b6;
   --color-primary-900: #4c1d95;
   --color-primary-950: #2e1065;
   ```

3. **Check it** with `pnpm check:theme`. It prints each pair of colours the screens put together and fails when text is below 4.5:1 or a field's border or the focus ring below 3:1 against its background (WCAG 2.2 AA), naming the pair:

   ```text
   FAIL primary-foreground on primary: 2.93:1 (needs 4.5:1)
   ```

   That one says the white text on a primary button is too faint: the step the button uses, 700, is too light. Point the role at a darker step in section 3, `--color-primary: var(--color-primary-800);`, and `--color-primary-hover` one darker again. A light CI colour, such as yellow, light green or orange, always needs this, so buttons use a darker shade of it; a tint (`--color-accent`) can move to a lighter step the same way.

4. **Look at it.** `pnpm build`, then `pnpm shots`, writes each screen at 360 and 1280 px wide into `test-results/shots/`. The first time, run `pnpm exec playwright install chromium` to get the browser.
5. **Commit `app/theme.css`** in your copy, then build the release as [`src/deploy/README.md`](../deploy/README.md) says. `build-release.sh` runs `pnpm build`, which runs the check again, and names a release built from uncommitted changes `-dirty`.

## What the check holds you to

- **Readable colours.** Every text, border and focus ring meets WCAG 2.2 AA in your colours, as in Vein's own.
- **One palette.** Tailwind's own colours (slate, red, teal …) are switched off in `theme.css`, and `pnpm check:theme` fails on a screen that names a colour that is not a role (`bg-slate-800`, `text-white`, `bg-primary-700`), giving the file and line. So your palette reaches every screen, and a screen added later cannot skip it.

## Keep in mind

- Red means a refusal or a destructive action. If your CI colour is red, use it as the secondary rather than the primary, or every button reads as a destructive one.
- The shift types' colours carry the roster's meaning. Keep the primary clearly apart from them.
- Vein is light only, for bright wards.

## Change the corners

`--radius-control` rounds buttons and fields, `--radius-card` cards and menu rows: `0` for square corners, `1rem` for rounder ones. Keep the card's at least the control's.

## Change the typeface (optional)

The typeface must have Thai letters, and Vein must serve it itself: the Content Security Policy lets the app load fonts from its own address only, so a link to Google Fonts will not load.

1. Put its `.woff2` files, in weights 400, 500 and 600, in `app/fonts`, with its licence.
2. In `app/layout.tsx`, point the `localFont` calls at them.
3. In section 5 of `theme.css`, keep `--font-sans` naming them first.
4. Take the shots and look at Thai text with marks above and below its letters (ที่, ผู้): they must not touch the line above.

## Taking a newer Vein

Merge the new version into your copy as usual. Your changes are values in `theme.css`, so they stay; a role Vein adds arrives as a new line beside them. If git reports a conflict in `theme.css`, keep your values and take Vein's new lines. Then run `pnpm check:theme` again.
