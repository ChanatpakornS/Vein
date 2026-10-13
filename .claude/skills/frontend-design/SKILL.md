---
name: frontend-design
description: Visual and interaction design standards for Vein's web app - the
  theme tokens, the shared components in src/components/ui, phone-first
  layout, states, forms, accessibility, Thai typography and the screenshot
  check. Load before creating or changing a screen, a component's look, or
  any .css file in src/web.
---

# Frontend Design

Load this file before building a screen or changing how one looks. It sits
beside `typescript-standards`, which says how the code is written; this says
how the result looks and behaves. Run every command in `src/web`.

## Who it is for

Nurses and ward staff on a phone, often mid-shift, in a bright ward, in
Thai; Roster Managers and Org Admins on a desktop. Vein is a tool people
operate, not a page that persuades: calm, plain and predictable beats
striking. The product's character comes from type, palette and the shift
types' colour code, never from unusual layout, navigation or controls.

## Theme

Each hospital builds Vein from its own copy of the source and sets its look
in one file, `app/theme.css`: its design tokens, in one `@theme`.
`app/globals.css` imports it and holds only the base styles. A hospital's
guide to changing it is `THEMING.md`; keep it true when the tokens change.
The colours come in two layers:

1. **Palette**, the hospital's corporate identity (CI): `primary-50` to
   `primary-950`, `secondary-50` to `secondary-950`, `neutral-50` to
   `neutral-950`, and the status steps (`danger-*`, `warning-*`,
   `success-*`). These are the only hex values in the app. Tailwind's own
   colours are off (`--color-*: initial`).
2. **Roles**, what a colour is for, each pointing at a palette step:
   `background`, `surface`, `foreground`, `muted`, `muted-foreground`,
   `border`, `input`, `ring`, `primary` (+ `-hover`, `-foreground`),
   `accent` (+ `-foreground`), `secondary` (+ `-hover`, `-foreground`),
   `secondary-soft` (+ `-foreground`), `danger` (+ `-foreground`, `-soft`),
   `warning` (+ `-soft`), `success` (+ `-soft`). Also `rounded-control`,
   `rounded-card`, `shadow-card` and `font-sans`.

- Components use roles only: `bg-primary`, `text-muted-foreground`,
  `border-border`, `bg-secondary-soft`. Never a palette step
  (`bg-primary-700`, `text-white`), a Tailwind colour (`bg-slate-800`) or a
  hex: `pnpm check:theme` fails on them, naming the file and line, because
  a hospital's palette would not reach that screen. A component that needs
  a new kind of colour gets a new role in `theme.css`, pointing at a
  palette step, added to the pairs in `scripts/check-theme.mjs`, and a line
  in `THEMING.md` if a hospital may need to move it.
- **To change the CI**, follow `THEMING.md`: replace the palette's values
  (the eleven steps of `primary`, `secondary` and, if the CI calls for it,
  `neutral`, darkest at 950), and if the new colour is lighter or darker,
  move a role to another step (`--color-primary: var(--color-primary-800)`).
  `pnpm check:theme` (`pnpm build` runs it too) checks every text pair for
  4.5:1 and the control borders and focus ring for 3:1 (WCAG 2.2 AA), and
  names the pair that fails. Take before and after shots.
- Keep a hospital's edits to `theme.css`: a change to Vein's look that a
  hospital would otherwise have to redo goes in a role or token there, not
  in a component, so a newer Vein merges into its copy cleanly.
- Primary is for actions, links and the current place (today, the chosen
  tab). Secondary is supporting: info notices (`secondary-soft`) and a
  second filled action. Saturated colour otherwise means something:
  danger, warning, success, and a shift type's own colour (`ShiftBadge`),
  which the CI must not imitate. Colour is never the only signal: a status
  also has words, a shift type its code, today is bold as well as tinted.
- Light theme only, for now: wards are bright. A dark theme is a decision:
  a second set of roles under a selector, pointing at other palette steps,
  checked the same way, not a `dark:` sprinkle.

## Type

- IBM Plex Sans Thai, self-hosted under `app/fonts` (`font-src 'self'`
  allows nothing else) and named by `font-sans`. Weights 400 (body), 500
  (labels, emphasis), 600 (headings). No 700, no second family. A hospital
  may swap in its own Thai typeface in the same weights (`THEMING.md`).
- Sizes: `text-sm` (14 px) for secondary lines, `text-base` (16 px) for body
  and every input (smaller makes iOS zoom), `text-lg` for card titles,
  `text-2xl` for a screen's `h1`. Nothing larger on a phone.
- Thai stacks marks above and below its letters: body line height is 1.65
  (set on `body`); never `leading-none` or a fixed height on Thai text, and
  never `tracking-*` on it. Uppercase and title case do not exist in Thai.
- Thai has no spaces between words and the browser breaks lines by
  dictionary: never `break-all` or `keep-all` on prose. Long names wrap; use
  `truncate` only where the full text is reachable another way (the
  hospital's name in the header). `min-w-0` on a flex child that holds text.
- Times and counts compared down a list use `tabular-nums`. Dates go
  through `src/i18n/format.ts` (Thai, Buddhist-era years, the hospital's
  zone); never format a date in a component.

## Layout

- Design at 320 to 360 px first; nothing scrolls sideways (AC-12). `Frame`
  sets the width: `max-w-xl` for staff screens, `max-w-5xl` for `/admin` and
  `/roster`. A screen is one column of cards with `gap-5`; desktop gets the
  same column, not a stretched one.
- Space in steps of 4 px (Tailwind's scale): related things close
  (`gap-1`, `gap-2`), groups apart (`gap-4`, `gap-5`). More space above a
  heading than below it.
- Use `flex`/`grid` with `gap-*`, not `space-y-*` or margins between
  siblings. No fixed widths on anything holding text: Thai and English
  differ in length.
- Wide data (a month's roster) never forces the page sideways: one clearly
  bounded scroll region, or a day-by-day list on a phone. No scroll region
  inside another.
- Use `min-h-dvh`, not `min-h-screen`. A bar fixed to the screen's edge
  pads for `env(safe-area-inset-*)` and the content pads for the bar, so it
  never hides the focused element.

## Components

Use what exists before writing markup. Shared pieces live in
`src/components/ui`; `className` on them is for layout (`self-start`,
`w-full`), never for restyling.

| Need                                                              | Use                                                                                                                                                                                        |
| ----------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| An action                                                         | `Button` (`primary`, `secondary`, `outline`, `ghost`, `danger`; `size="tight"` beside a title or in a bar of short buttons)                                                                |
| A Link that looks like a button                                   | `<Link className={buttonClass('outline')}>`                                                                                                                                                |
| A screen's frame                                                  | `Screen`, with `title` (its `h1`) and an optional `back` (a `BackLink`); a setup screen uses `AdminPage`, which is `Screen` leading back to the checklist                                  |
| A topic of a screen                                               | `Card`, with `title` (it becomes a `section` its `h2` names) and an optional `action` beside the title; `flush` for a table that draws its own lines to the edges, as the calendar's month |
| A card that must stay a `<form>` (or another element)             | `className={cardClass}` on it, its heading `cardTitleClass`, as `TracksScreen`'s form                                                                                                      |
| A wide table                                                      | `TableCard` (a card whose table scrolls sideways on a phone while the page does not), with `tableClass`, `thClass` and `tdClass`                                                           |
| A control `Field` does not cover (select, number, date, textarea) | `controlClass` on it and `labelClass` on its label, both in a `flex flex-col gap-1`; `checkClass` on a checkbox or radio                                                                   |
| Rows inside a card, edge to edge                                  | `<ul className={cardList}>` as the card's last child                                                                                                                                       |
| Going to another screen                                           | `MenuLink` (a whole tappable row with a chevron)                                                                                                                                           |
| Going back up, above a screen's `h1`                              | `BackLink`                                                                                                                                                                                 |
| A prompt or a problem in a box                                    | `Notice` (`info`, `success`, `warning`, `danger`; `role="status"` or `"alert"` for one that arrives after an action)                                                                       |
| A shift in a list                                                 | `VeinRow` inside a `ul` with `divide-y divide-border`                                                                                                                                      |
| A shift type                                                      | `ShiftBadge`                                                                                                                                                                               |
| A text field                                                      | `Field`                                                                                                                                                                                    |
| An API refusal                                                    | `ErrorMessage`                                                                                                                                                                             |

- One `primary` button per screen, for its main action. Most others are
  `outline` or `ghost`; `secondary` (filled in the CI's second colour) is
  for a second action that must stand out beside the primary one. A destructive action is `danger`, kept apart from
  the others, and is confirmed or can be undone.
- Navigation is a `Link` (or `MenuLink`), never a `button` or a `div` with
  `onClick`. A link inside a sentence stays an underlined text link.
- Cards do not nest. Rows inside a card are separated by dividers; to run a
  list to the card's edge, use `cardList`, as `NextWeek` does.
- A screen opens with `Screen`: a `BackLink` and an `h1` in `text-2xl font-semibold`;
  a form screen (sign-in) is one centred column, `max-w-sm`, its fields in
  one `Card` and its submit button `primary` and full width.
- `className` cannot override what a component already sets (Tailwind
  orders classes by its own rules, not by the attribute): to change a
  component's padding or colour, add a prop to it, as `Button`'s `size`.
- Icons are inline SVG, `aria-hidden`, from one style (1.75 stroke, round
  caps, `currentColor`), as `Chevron`. No emoji as icons. A button with only
  an icon has an `aria-label` from `t()`.
- No `style` prop, no `<style>`: the CSP blocks them and `pnpm build`
  fails. A value that varies goes in a class picked from a fixed set, a
  `data-*` or `aria-*` attribute with a Tailwind variant, or an SVG
  attribute (`ShiftBadge`'s `fill`).
- Do not add a library that injects inline styles at run time (many
  tooltip, chart and animation libraries do). Adding any dependency is a
  decision for the user, not the agent. When shadcn/ui is adopted, its
  components go in `src/components/ui` and use the same token names.

## States

Every view that loads data designs each of these, with the mocked API:

- Loading: `t('app.loading')` in `text-muted-foreground` where the content
  will be; a skeleton, if any, has the final layout's shape.
- Empty: says so plainly and, where there is one, what to do next.
- Error: `ErrorMessage`, which says what happened; the person can always go
  on (retry, go back, or the rest of the screen still works).
- Refused or read-only: a published or locked roster reads as read-only, not
  as disabled controls; say why something cannot be changed.
- Busy: a button whose request is in flight is `disabled` and keeps its
  label, so it cannot be sent twice.

## Interaction

- Every tappable thing is at least 44 px tall (`min-h-11`; `Button`,
  `Field` and `MenuLink` already are), with at least 8 px between targets.
- Focus is always visible: the global `:focus-visible` ring. Never remove
  an outline without a replacement. After a failed submit, focus moves to
  the first invalid field or the error (`useFocusOnError`).
- Never move focus, autoplay motion or open anything the person did not
  ask for. Motion is feedback for their own action, 150 to 200 ms, on
  `transform` or `opacity` (or `transition-colors`), never `transition-all`;
  `prefers-reduced-motion` turns it off globally.
- Filters, tabs, the date and the month live in the URL (`useQueryParams`),
  so Back works and a link can be shared.
- Never disable zoom.

## Forms

- Every input has a visible label (`Field`); a placeholder is never the
  label. Correct `type`, `autoComplete` and `inputMode`; never block paste.
- Errors sit under the field, linked with `aria-describedby`, and the field
  is `aria-invalid`. The person's input stays after an error.
- The submit button says what it does ("เข้าสู่ระบบ", not "ตกลง") and
  stays enabled until the request starts.

## Words

- Every string through `t()`, in `th.json` and `en.json`. Use the ward's
  words, not the system's. Name an action by what it does, and keep the
  name: the button and the message after it use the same verb.
- An error says what happened and what to do, without apologising or
  blaming.

## Do not

Eyebrow labels above headings; gradient text; decorative glass or blur;
a thick coloured `border-l` on cards or alerts; identical icon-and-heading
cards as a page's whole structure; hover-only actions; a modal for a task
that needs neither interruption nor held focus; numbered "01 / 02" for
things that are not a sequence; page-load animation.

## Check before calling a screen done

1. `pnpm lint`, `pnpm typecheck`, `pnpm test` and `pnpm format:check` pass.
2. `pnpm build` passes (it fails on a theme pair below AA, on a colour that
   is not a role and on any inline style).
3. `pnpm test:e2e` passes: the 320 and 360 px phone checks.
4. `pnpm shots` writes each screen at 360 and 1280 px to
   `test-results/shots/`, against the mocked API in `shots/fixture.ts`
   (long Thai names). Look at every screen you changed, in both widths,
   and add the screen to `shots/screens.spec.ts` if it is missing. A change
   that alters a screen's look is reviewed with before and after shots.
5. Tab through the screen: every control is reachable and visibly focused,
   in a sensible order.

## Sources

Written for Vein in our own words, drawing on:
[anthropics/skills `frontend-design`](https://github.com/anthropics/skills/tree/main/skills/frontend-design)
(Apache-2.0),
[Vercel Web Interface Guidelines](https://github.com/vercel-labs/web-interface-guidelines)
(MIT),
[pbakaus/impeccable](https://github.com/pbakaus/impeccable) (Apache-2.0;
its "operate" surfaces),
[UI/UX Pro Max](https://github.com/nextlevelbuilder/ui-ux-pro-max-skill)
(MIT) and the
[shadcn/ui skill](https://github.com/shadcn-ui/ui/tree/main/skills/shadcn)
(MIT).
