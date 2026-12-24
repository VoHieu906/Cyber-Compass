# Design System

The direction was set with the Hallmark design skill. Genre: **modern-minimal** (SaaS platform). Theme: **Console** (dealt 2 of 3), adapted for CyberCompass. Colourway: **navy graphite**, with cyan in place of Console's amber, as the brief asks.

> An instrument kept by careful people. A navy-graphite ground stepped in three lightnesses, hairline panels cut from one surface, a calm grotesk for what a person reads, and a mono face for what was measured: scores, durations, IDs, commands. One cyan signal means *you*: your position, your progress, your next action. Nothing glows.

It is **not** a neon hacker terminal, a glassmorphism dashboard, matrix rain, or a sci-fi control room. Security is serious work, and the UI should feel like a well-kept lab notebook.

## 1. Principles

1. **One idea per screen.** Every screen has one lead element set large: the roadmap, the current lesson, the score. Everything else supports it.
2. **The product is the picture.** Marketing pages show the real roadmap, a real result and a real exercise, rendered from the components. No stock "hacker in a hoodie" photos and no illustrations.
3. **Two meanings, never swapped.** Cyan is *the learner* (you are here, your progress, primary action). Amber is *attention* (a knowledge gap, a streak at risk, review suggested). Green and red mean right or wrong, and appear only in exercise feedback and diffs.
4. **Measured things look measured.** Scores, durations, timestamps, IP addresses, ports and commands use the mono face with tabular figures. Labels, headings and buttons never use mono.
5. **State over decoration.** Every colour, border change and motion reports a state change. Nothing is ornamental.

## 2. Colour tokens

Defined once in `frontend/src/styles/tokens.css` in OKLCH. Components use only role tokens, never literal colours.

| Role | Dark (default) | Light | Used for |
|---|---|---|---|
| `--color-paper` | `oklch(17% 0.014 255)` | `oklch(98.4% 0.004 250)` | Page ground |
| `--color-paper-2` | `oklch(21% 0.016 255)` | `oklch(100% 0 0)` | Panels, one step up |
| `--color-paper-3` | `oklch(13.5% 0.012 255)` | `oklch(95.6% 0.006 250)` | Deepest step: inputs, code, terminals, bands |
| `--color-ink` | `oklch(95% 0.006 250)` | `oklch(20% 0.02 258)` | Headings, primary text |
| `--color-ink-2` | `oklch(83% 0.01 250)` | `oklch(32% 0.02 258)` | Lede, emphasized body |
| `--color-muted` | `oklch(71% 0.014 250)` | `oklch(46% 0.018 255)` | Body, labels, captions |
| `--color-rule` | `oklch(31% 0.016 255)` | `oklch(89% 0.008 255)` | Hairlines, panel seams |
| `--color-rule-2` | `oklch(42% 0.018 255)` | `oklch(78% 0.012 255)` | Selected row, outline controls, graph edges |
| `--color-field-edge` | `oklch(54% 0.018 255)` | `oklch(62% 0.015 255)` | Input boundary: 3:1 against its surface (WCAG 1.4.11) |
| `--color-accent` | `oklch(82% 0.13 190)` | `oklch(52% 0.11 195)` | **The learner**: primary button, current node, progress fill, links on hover |
| `--color-accent-ink` | `oklch(18% 0.04 195)` | `oklch(99% 0 0)` | Text on an accent fill |
| `--color-accent-soft` | `oklch(29% 0.05 190)` | `oklch(94% 0.03 195)` | In-progress tint, selected chip |
| `--color-attn` | `oklch(82% 0.15 80)` | `oklch(58% 0.14 70)` | **Attention**: gap band, streak at risk, "review" recommendation |
| `--color-attn-soft` | `oklch(29% 0.05 80)` | `oklch(95% 0.04 80)` | Attention tint |
| `--color-ok` / `-soft` | `oklch(76% 0.15 150)` / `oklch(24.5% 0.03 150)` | `oklch(52% 0.14 150)` / `oklch(95% 0.04 150)` | Correct answer, passed checkpoint |
| `--color-bad` / `-soft` | `oklch(70% 0.17 25)` / `oklch(24.5% 0.035 25)` | `oklch(55% 0.19 27)` / `oklch(95.5% 0.03 25)` | Incorrect answer, destructive action, form error |
| `--color-focus` | `= accent` | `= accent` | Focus ring |

Contrast target: **WCAG AA** for all text (4.5:1 body, 3:1 large text and UI boundaries) in both themes. The sweep checks this.

**Theme switching:** `next-themes` puts `class="dark"` or `"light"` on `<html>`. "System" follows `prefers-color-scheme`. Tokens live under `:root` (light) and `.dark`, and `color-scheme` is set in both so native controls and scrollbars follow.

### shadcn/ui mapping

shadcn variables are aliases to the role tokens, so the primitives inherit the system:

```css
--background: var(--color-paper);        --foreground: var(--color-ink);
--card: var(--color-paper-2);            --card-foreground: var(--color-ink);
--popover: var(--color-paper-2);         --popover-foreground: var(--color-ink);
--primary: var(--color-accent);          --primary-foreground: var(--color-accent-ink);
--secondary: var(--color-paper-3);       --secondary-foreground: var(--color-ink);
--muted: var(--color-paper-3);           --muted-foreground: var(--color-muted);
--accent: var(--color-paper-3);          --accent-foreground: var(--color-ink);   /* shadcn "accent" = hover surface */
--destructive: var(--color-bad);         --border: var(--color-rule);
--input: var(--color-rule);              --ring: var(--color-focus);
--radius: 10px;
```

## 3. Typography

| Role | Face | Size / weight | Notes |
|---|---|---|---|
| Display (h1, hero) | **Be Vietnam Pro** 500 | `--text-display` clamp(2.75rem → 5.25rem), lh 1.04, tracking −0.03em | Sentence case, roman, never bold 700 |
| Section head (h2) | Be Vietnam Pro 500 | `--text-section` clamp(2rem → 3.5rem) | |
| Title (h3, panel titles) | Be Vietnam Pro 500 (600 in the learner reader, `font-title`, D100) | `--text-title` clamp(1.25rem → 1.625rem) | |
| Body | Be Vietnam Pro 400 | 16 to 17px, lh 1.55, `--color-muted` | Reader text: 17px (1.0625rem), lh 1.7, `--color-ink-2`, at most `--reading-measure` wide (D115) |
| Inline bold, italic, underline | Be Vietnam Pro 700; its italic 400 and 700 (`font-emphasis`, not preloaded) | inherits | Content text only (D114). Bold is `--color-ink`; an underline has the text's own colour and no icon, so it is not taken for a link |
| Label, caption, table head, chip, nav | Be Vietnam Pro 500 | one step down (`--text-sm`) | **Sentence case, untracked, never all caps** |
| Measured | **JetBrains Mono** 400/500 | 14 to 15px; display size for a lead score | `tabular-nums slashed-zero`. Scores, times, IDs, commands, IPs. |

**Why these faces:** Console specifies Host Grotesk and Atkinson Hyperlegible Mono, but neither ships a Vietnamese subset, and Vietnamese is a required UI language. Be Vietnam Pro is a neo-grotesk drawn for Vietnamese diacritics, and JetBrains Mono covers Vietnamese and has a slashed zero. Both load through `next/font/google` with `subsets: ['latin', 'vietnamese']`, self-hosted at build time.

Scale: `--text-xs .8125rem · sm .875rem · md 1rem · lg 1.25rem · xl 1.5625rem · 2xl 1.953rem · 3xl 2.441rem`.

### Heading levels in lessons and posts (D113)

A section heading is level 1, 2 or 3. The page title is the `h1`, so the levels are `h2`, `h3` and `h4`. Each level differs from the others and from the body text (17px, 400, `--color-ink-2`) in size, weight and colour:

| Level | Tag | Size | Weight | Colour (light / dark) |
|---|---|---|---|---|
| 1 | `h2` | `--text-title` clamp(1.25rem → 1.625rem) | 700 (`font-title-strong`) | `--heading-1`: orchid, `oklch(45% 0.17 320)` / `oklch(63% 0.16 322)` |
| 2 | `h3` | `--text-lg` 1.25rem | 600 (`font-title`) | `--heading-2`: burnt orange `oklch(54% 0.13 56)` / orange `oklch(70% 0.14 50)` |
| 3 | `h4` | `--text-heading-3` 1.125rem, tracking 0.01em | 600 (`font-title`) | `--heading-3`: deep green `oklch(38% 0.12 140)` / lime `oklch(81% 0.14 128)` |

The three are clearly coloured on purpose, outside the quiet page palette, but not neon (owner, 2026-12-22; softened the same day after real use). In the dark theme level 2 and 3 are never more saturated than level 1, so the largest heading stays the strongest. A reader must tell a level by its colour alone at a glance, on the heading and on its rail. `heading-contrast.test.ts` holds them, in both themes: 4.5:1 on `--color-paper` and `--color-paper-2`; hues at least 60° apart and lightness at least 5 points apart; at least 0.2 apart in OKLab, and 0.089 with simulated colour blindness (a search found no light purple, orange and green that also reach 4.5:1 and do better; size, weight and indentation tell the levels apart too); at least 0.135 from body ink and the link accent.

| Smallest distance between two levels (OKLab) | Dark | Light |
|---|---|---|
| Normal vision | 0.21 | 0.23 |
| Deuteranopia | 0.10 | 0.17 |
| Protanopia | 0.18 | 0.09 |
| Tritanopia | 0.12 | 0.12 |

**Folding.** A heading has a chevron button before it (`aria-expanded`, `aria-controls`; named "Contents of “…”"), pointing down when open and right when folded; the chevron turns over `--dur-micro` and not at all with reduced motion. Folding hides the heading's own block and every section up to the next heading of the same or a higher level, with `hidden="until-found"`, so find-in-page and #links still reach it. One "Collapse all" / "Expand all" text button sits above the first section. "On this page" is a tree: each level is indented one step more (`pl-3`, `pl-6`, `pl-9`) on the panel's one rule, so the current-section marker lines up at every level, and a heading with sub-headings has its own small chevron. By default the chevron folds the heading in the content too, and the list follows every fold of the content; the setting "Fold the list and the text together" (Settings, Preferences) turns this off, and the list then folds alone. While they fold together, a heading without sub-headings whose text is folded shows a small, muted "…" after its name (read as "text folded"; it is not a button), and the current-section marker of a section inside a folded branch sits on the nearest heading still shown. Printing shows everything and hides the buttons.

**Thread rails.** Every open heading draws one stroke in the left gutter, in its level's colour: a 2px rail from 3px under the chevron's tip to 8px under the end of what the heading owns, a 9px round corner and a short foot. The chevron has the same colour and the same centre line. Strokes rest at 75% (`--thread-rest`, still 3:1 on the page) and stand at full strength (the heading's own 4.5:1 colour) for the heading being read and those above it, and for the one pointed at, whose heading takes an 8% tint. Feet that end together step down 7px each, the innermost first. Nothing here is the only signal: the levels also differ by tag, size and indentation.

| Token | From 768px | Phone | What it places |
|---|---|---|---|
| `--thread-step` | 12px | 8px | The next level's chevron and rail; the text, one step right of its own rail |
| `--thread-hang` | 12px | 4px | How far the first rail hangs into the page's gutter (text of level 1 stays in line with the page title from 768px) |
| `--thread-chevron` | 16px | 14px | The chevron; its tip is a sixth of this below its middle |
| `--thread-foot` | 20px | 16px | The foot's length |
| `--thread-rail`, `--thread-clear`, `--thread-drop`, `--thread-stagger`, `--thread-radius`, `--thread-gap` | 2px, 3px, 8px, 7px, 9px, 2.5rem | same | Stroke, gap under the chevron, room under the last section, step between feet, corner, space between sections |

Change a position through these tokens only: chevron and rail are both computed from them, and `e2e/thread-rails.spec.ts` measures the drawn result.

## 4. Space, radius, depth, motion

```css
--space-3xs: 2px; --space-2xs: 4px; --space-xs: 8px; --space-sm: 12px; --space-md: 16px;
--space-lg: 24px; --space-xl: 40px; --space-2xl: 64px; --space-3xl: 96px; --space-4xl: 144px;
--container: 1440px; --gutter: 64px (24px < 768px, 16px < 400px); --gap-columns: 32px;
--radius-card: 10px; --radius-control: 6px; --radius-chip: 4px; --rule-hair: 1px;
--shadow-card: none;   /* depth comes from the three paper steps, never shadows */
--shadow-overlay: 0 12px 32px oklch(0% 0 0 / 0.35);   /* menus, dialogs only */
--ease-out: cubic-bezier(0.16, 1, 0.3, 1); --ease-in-out: cubic-bezier(0.65, 0, 0.35, 1);
--dur-micro: 120ms; --dur-short: 220ms; --dur-long: 420ms;
--z-dropdown: 100; --z-sticky: 200; --z-sticky-nav: 300; --z-modal: 400; --z-toast: 500; --z-tooltip: 600;
```

**Motion character: brisk and functional.** A value animates when its source changes: a progress bar fills, a roadmap node expands, a score counts up once. Only `transform` and `opacity` animate, over `--dur-short` with `--ease-out`. No scroll-triggered reveals, parallax or hover lifts. Under `prefers-reduced-motion: reduce`, every transition ends immediately. Motion is the library used for layout transitions such as roadmap expand/collapse and exercise feedback.

## 5. Surfaces and layout

- **Hairline panels.** A panel is `--color-paper-2` inside a 1px `--color-rule`, radius 10px. Adjacent panels form **one surface divided by 1px seams** (a grid with `gap: 1px` on a rule-coloured background). That replaces stacks of separate rounded cards.
- **Never a card inside a card.** Inside a panel, group with spacing or seams.
- **Three depths, no lamp.** Ground, then panel, then deepest (inputs, code, terminal, the changed row). No glow, bloom, gradient surfaces or glass. **One exception (D110):** the tension block's track is a continuous gradient from side A's hue through a neutral centre to side B's; no other surface, line or block uses a gradient.
- **Container** capped at 1440px and centred. At wide viewports the gutters grow, not the grid.
- `overflow-x: clip` on `html` and `body`.
- **Sticky side panels.** A side column that must stay in view while the main column scrolls (a theory panel, a side nav, a task list) uses `lg:sticky-panel` from `globals.css`, never its own `sticky top-… max-h-… overflow-…` string. It puts `position: sticky`, the top offset, `max-height` and `overflow-y: auto` on the **same element**, with `overscroll-behavior: contain` and a thin, stable scrollbar. Rules: sticky and overflow never go on different elements (a sticky child of an overflow box sticks to the box, not the page); no ancestor may get `overflow` (it silently disables sticky); in a grid or flex row add `lg:self-start`; where focusable controls touch the panel's edge add `-m-1 p-1` so focus rings are not clipped. Below `lg` the panel is plain flow. Users: the exercise theory panel, the assessment domains nav, the settings and admin navs, the lab task list. Course and career detail columns are reference lists and stay in flow; the lesson's and the post's "On this page" nav keeps its own `sticky` (a panel whose inner list scrolls, D110).
- **Lab workspace.** On `lg+` the lab's tasks and console fill the screen below the header (`100dvh` minus the header and 3rem, at least 32rem): the progress and the open task stay put, only the task map scrolls, with a 0.75rem edge fade; the terminal grows to fill (at least 26rem); the firewall and HTTP consoles scroll inside their column. When a task passes, the map (not the page) scrolls to the next open task, instantly under reduced motion. Focus moves to the new task's title only when it was in the old task's form.
- **Lab task map** (`features/labs`, D118). A vertical list grouped by phase, joined by a line; tasks in any order branch from it. Each task shows its state, its type and whether it is optional as **icon and text**, never colour alone. States: done, current, open, better done later, condition broken. Below `lg` the map is a bar that opens. After the lab starts the briefing is folded.
- **Lab visuals** (D120). The system picture, tables, charts and pipe stages sit beside the raw terminal, can each be hidden, have a text version, and stand still under reduced motion. Statuses are an icon with a word: works, at risk, does not work, off, not checked.
- **App shell:** a 64px top bar (wordmark, primary nav, search, notifications, avatar) and a left rail inside the learning views only (lesson outline). No sidebar dashboard on every page. Below 1280px the primary nav, language and theme move into the Menu button, because the signed-in bar (six links, search, bell, account and the two switches) needs that width; search, the bell and the account stay in the bar at every width. Search is an icon button that also opens with `/` or Ctrl+K (rebindable, D52), in a native dialog with results grouped by kind and the match marked.

## 6. Components and states

Every interactive control defines **eight states**: default, hover, focus-visible, active, disabled, loading, error, success where relevant. `:focus-visible` shows instantly as a 2px `--color-focus` outline with 2px offset.

| Component | Spec |
|---|---|
| Primary button | Accent fill, `--color-accent-ink` text, 6px radius, 40px tall (36 compact), weight 500. One primary per view. |
| Secondary button | `--color-paper-2` with a 1px `--color-rule-2` outline, same size |
| Ghost / link | Ink text, `--color-rule-2` underline that turns accent on hover |
| Input | `--color-paper-3` inside a 1px rule, 6px radius, 40px. Error: `--color-bad` border plus a message below (never colour alone). |
| Chip | Carries state only (domain, difficulty, status). Label face inside a 1px rule at 4px radius, tinted by meaning. |
| Status | Icon plus text, never a bare coloured dot |
| Progress | 4px track on `--color-rule`, accent fill, mono percentage beside it |
| Tables | Hairline rows, label-face heads in sentence case, mono for numeric columns |
| Toasts | Bottom-right, `--color-paper-2`, auto-dismiss after 5s, pause on hover |
| Empty state | One line saying what's missing and one action that fixes it |

### Roadmap node states (Module D)

| State | Fill | Border | Icon | Text |
|---|---|---|---|---|
| Locked | `paper-3` | `rule` dashed | lock | muted, with the prerequisite named in the tooltip |
| Available | `paper-2` | `rule-2` | circle | ink |
| In progress | `accent-soft` | `accent` | half-ring with the mono percentage | ink |
| Completed | `accent` | `accent` | check | accent-ink |
| Review (recommended to skip) | `paper-2` | `attn` | bookmark | ink + "Review" chip |

Edges use `--color-rule-2` at 1.5px. An edge into a completed node becomes accent. The current node carries a static 2px accent ring with no pulse. Below 768px, the graph collapses to an outline list with the same states and data.

### Charts (Module H, D32)

Charts come from `frontend/src/lib/charts` (`ColumnChart`, `LineChart`, `ChartTable`; pure scales in `scale.ts`). One series, one colour: the accent. Columns are at most 24px wide with a 4px rounded data end and a square foot on the baseline; lines are 2px over a 10% accent wash, with a dot and the value at the last point. Gridlines and axes are solid 1px hairlines in `rule`; a reference such as the weekly goal is a solid `ink-2` hairline with its own label. Text is never in the series colour. Each chart is one tab stop: arrow keys, Home and End move a readout that is also announced, and pointer hover shows the same readout. Every chart has a "Show as a table" disclosure, so no value depends on hovering or on colour. Charts draw at their measured pixel width (no viewBox stretching) and sit in panels that already follow container width. Durations tick in minutes, then hours ("1.5 h"). A chart appears only when it has something to compare: one assessment is a number, two or more are a line.

### Notifications (Module J)

The header bell is an icon button whose accessible name carries the unread count ("Notifications, 3 unread"); the badge is decorative, accent on `accent-ink`, capped at 9+. Unread rows sit on a faint `accent-soft` wash and say "New" with an icon, never a bare dot. The panel is a disclosure like the account menu (Escape and outside click close it and focus returns to the bell); on phones it spans the screen under the header. Row actions are named for the notification they act on.

### Compass menu (F1, D51)

A round menu for moving around with the mouse or the keyboard alone. It is **in addition to** the header: `MainNav` and `MobileMenu` stay as they are and remain the path when the compass is switched off (Settings → Preferences).

- **Items** come from `useCompassItems()` (`features/compass`), built only from the shared lists: `LINKS` and `isActive` in `lib/navigation.ts`, `SETTINGS_TABS`, `ADMIN_AREAS`. Never retype a route for the compass. Visibility follows the header (dashboard, notifications and settings once signed in; the admin console for admins). Search opens the header's dialog through `openSearch()`; the unread count reuses the bell's query.
- **Page items.** A page adds its own sections with `useCompassPageItems([{ id, label, run, current }])`; they show under "On this page" while the page is mounted and disappear on unmount. Users: lesson reader (its headings, the one being read marked through `useActiveSection`, which also marks the reader's own table of contents), lab (Tasks, Console, Next unfinished task), exercise (Theory, Questions), assessment attempt (domains). A page with none hides the segment and the ring re-divides.
- **Geometry** (`lib/radial/layout.ts`, pure and unit-tested). Bearings are degrees from north, clockwise. `layoutRing(count, { innerR, outerR, gapDeg, startDeg, spanDeg })` gives each segment `span / count` minus the gap, so any count covers the ring exactly; the top ring starts half a segment left of north so the first item is centred at the top. A submenu is `layoutChildRing()`: an arc centred on its parent's bearing, 32° per child, clamped to 360°, one ring further out (`ringRadii`), for any depth. Labels are drawn level, so they are always upright; above 10 items a ring shows icons only, and the hub and a tooltip give the name. `placeCompass()` centres the menu as near the trigger as fits below the header and scales it down when the screen is smaller than the menu (phones).
- **Hub and needle.** The hub names the hovered or focused item and announces it politely ("Settings, 8 of 11, has submenu"). A needle on the hub's rim turns to that item; the four ticks are decorative.
- **States**, all from tokens and checked in both themes: hover or open parent `paper-3`; current page `accent-soft` fill with an `accent` edge and accent icon (`aria-current`); keyboard focus a 3px `ink` edge (`:focus-visible`). Text is 10:1 or better; segment edges (`field-edge`) are at least 3.5:1 against the page.
- **Motion.** The menu and each new ring fade and scale in from 96% over `--dur-short`; the needle turns with a transform. The global reduced-motion rule removes both.
- **Trigger.** A 44px round button, `position: fixed`, in the right gutter of the page container: `right: max(12px, calc(max(var(--gutter), (100vw - var(--container)) / 2) - var(--gutter) / 2 - 22px))`, `bottom: var(--space-lg)`. On an ultrawide screen it sits beside the content, not in the far corner. Layer `--z-sticky`: under the header, dialogs and toasts. It sits beside the lab console at 1280px and does not touch the editor's top toolbar; on phones it overlaps the content edge. It opens on hover (120 ms intent), click or tap, and its shortcut; Escape, an outside click or choosing an item closes it and focus returns to the trigger. The rings load on first hover, focus or shortcut (about 8 KB); the trigger adds about 2 KB to every page.
- **Pointer.** Hovering a parent for 120 ms opens its ring, and a quick diagonal pass over a sibling changes nothing. On touch, the first tap on a parent opens its ring and a second tap goes to the parent's own page.
- **Keyboard and screen readers** (WAI-ARIA menu pattern): the trigger has `aria-haspopup="menu"` and `aria-expanded`; each ring is `role="menu"` (a submenu is labelled by its parent) of `menuitem`s with roving `tabindex`. ←/→ and Tab/Shift+Tab move around the ring (focus never leaves the menu), Enter/↓/Space opens a submenu or chooses, ↑/Backspace goes back a ring, Home/End, 1 to 9 jump to that item, a letter jumps to the next item starting with it, Escape closes a ring and then the menu.

### Reading column (F29, D115)

Lessons, posts and the editor preview share two tokens: `--reading-width` (64rem, `max-w-reading`) and `--reading-measure` (`min(68ch, 49rem)`, `max-w-measure`).

- **The column** fills the space beside "On this page" up to 64rem (1008px in a 1408px window). Boxes, tables, code and drawings end at its right edge.
- **Text** ends at the measure: 781px for the 17px body, about 90 characters a line. The `ch` limit gives small text a shorter line; the rem limit keeps larger text (the summary) on the body's edge. Inside a full-width box the text still stops there. `.reading-column` caps every `p`, `figcaption` and text-version list; other text that can run long (a list, an option label) takes `max-w-measure`; a bordered `p` that is a box takes `max-w-none`.
- **Drawings are not blown up:** a sequence diagram grows to at most 1.2 times its size (its labels are then body size), and an image never grows past its own pixels, so a small one may end before the right edge.

### Blog reader (F2, D55)

The post reader is the lesson reader's layout (`DocumentLayout`: the sticky "On this page" panel marked through `useActiveSection`, the compass's page items, the reading column below), with the lesson-only header and footer swapped for the post's. Additions, on posts only for now (`enhanced`):

- **Reading progress.** A 3px `accent` bar fixed under the header, `scaleX` set from the scroll position on each animation frame. It follows the scroll directly with no transition, so there is no motion to reduce; it is `aria-hidden`, because "On this page" carries the same information.
- **Heading links.** After each section heading, a 28px link button (`Link2`, `muted`, `ink` on hover) copies the section's address and puts it in the address bar; it shows a check for 2 s and announces "Link copied". On devices with hover it is hidden until the heading is hovered or the button is focused; on touch it is always visible.
- **Heavy blocks** (`flow`, `tree`, `topology`, `calculator`) mount when they come within 1200px of the viewport, behind a `paper-3` placeholder of about their size (16:10, at most 27.5rem high for `flow` and `tree`; 24rem for a calculator). 3D blocks already mount near the viewport (D22).
- **Back to top** is the compass's Scroll to top, not another floating button.
- **Cards.** `/blog` uses separate `panel` cards with a gap rather than the joined `panels` grid, because a young blog rarely fills a row. A card without a cover shows the `Newspaper` glyph on `paper-3`, like course thumbnails. Tags are measured-face chips linking to `/blog?tag=`; the active filter chip is `ink` on `paper`.

### Course map (F3, D57 to D59; UI round after F4, D64 and D65)

The map at the top of a course page (`features/course-map`). HTML nodes over static SVG relations, like the roadmap graph (D27): no canvas, no pan or zoom, the page scrolls normally, and a wide map scrolls sideways in its own `paper-3` box.

- **Nodes.** A lesson is a 224×92 `button` (184×92 on a narrow map, D61; `rounded-card`, `paper-2`, `rule-2` border, `ink-2` on hover) with its shape glyph in `accent`, its title (up to three lines, then clamped) and its completion icon (`statusIcon`, from `/courses/{slug}/progress`), centred vertically. Its name is the title; the problem, shape and completion state are its description (`aria-describedby`). The goal is a 236×132 box with a 2px `ink-2` border and the `Target` icon, in the column after the last lesson (a band under the lessons on a narrow map).
- **The problem tooltip.** A lesson's problem shows in a tooltip (`paper-2`, `rule-2` border, the overlay shadow, at most 20rem) after 300ms of mouse hover, or at once on keyboard focus; never on a click, which opens the lesson. It holds the problem only, is `aria-hidden` (the node's description already reads it), sits above the node or below when there is no room, stays inside the viewport, and closes on Escape (the next Escape leaves focus mode), on leaving the node and on any scroll. On touch, focus mode and the mobile outline show the problem instead. The same tooltip, at the pointer, names a relation: "IP addressing → requires → Subnetting".
- **States** (`data-state` on each node). `normal`; `focused`: `accent` border, `accent-soft` fill, a 2px ring; `related` (an edge either way, or a part link): `ink-2` border, unchanged text; `dimmed`: `rule` border on `paper`, desaturated, the title in `muted` (still above 4.5:1 in both themes) and the glyph at reduced opacity. Dimmed nodes stay where they are and stay focusable.
- **Highlight on hover and focus** (`data-hot`). Hovering a lesson, or focusing it from the keyboard, keeps its relations and the lessons at their other ends at full strength and fades everything else to 30%. A faded node fades its content only: its card stays opaque, so lines behind it never show through its title. The lesson open in focus mode never fades. A hovered relation is 0.75px heavier.
- **Relations: one style map** (`EDGE_STYLES` in `components/edge-style.tsx`, D65). The map, the focus panel (also the admin architecture preview), the legend and the arrowheads all draw from it through `EdgePath` and `EdgeMarkers`, so they cannot drift apart. Colour says the scope; weight, line and arrowheads say the kind, so no two kinds differ by colour alone:

  | Scope | Kind | Colour | Weight | Line | Arrowheads |
  |---|---|---|---|---|---|
  | between lessons | requires | `ink-2` | 2.25px | solid | filled |
  | between lessons | builds on | `ink-2` | 1.5px | solid | open |
  | between lessons | feeds into | `ink-2` | 1.5px | dashed 5/4 | filled |
  | between lessons | contrasts with | `ink-2` | 1.5px | dotted 0/4, round caps | open at both ends |
  | between lessons | runs parallel to | `ink-2` | double line | — | none |
  | into the big problem | contributes | `muted` | 1px | dotted | small open |
  | inside a lesson | an authored relation between parts | `attn` | 1.5px | solid | small filled |
  | inside a lesson | the shape's order (pipeline, cycle) | `muted` | 1.5px | solid | small open |
  | inside a lesson | the shape's spokes and branches (hub, tree) | `muted` | 1.5px | solid | none |
  | from a part to a lesson | the part leads to that lesson | `accent` | 1.5px | dashed 5/4 | a dot at the part, filled at the lesson |

  Every colour is at least 3:1 against the canvas, the lane bands and the panel in both themes (the lowest is `attn` in light, 3.9:1 on the canvas); `rule-2` (under 2.4:1) is never used for a line. `ok` and `bad` stay out: they mean success and error elsewhere, and red against green is the pair colour-blind readers confuse most. Arrowheads keep one size whatever the line's weight (10px, 7px small). Any highlight keeps a line's own colour and makes it 0.75px heavier while the rest dims; it never recolours a line, since a colour is a kind.
- **Endpoints and routes (D64).** Every end that meets a node side (relations, goal lines, part links) gets its own point, spread along the side in the order of where the other end sits, so lines leave towards their targets and no two arrowheads land on one point. In the overview, relations are the D59 curves through the gaps between columns, and runs through the same gap take lanes 4px apart. In focus mode every line is routed at right angles around every lesson node, the expanded node and the lane names (`lib/graph/ortho.ts`), with 8px corners. Labels sit on the line's longest level stretch, or beside an upright one, at the first spot clear of every node and every other label; authored labels go first, and focus mode's type word is left out where there is no clear room (the relation's tooltip still names it).
- **Legend.** Under the map, grouped by scope ("Between lessons", "Inside a lesson", "From a part to a lesson"), listing only the kinds the map draws, then the shapes in the course. Each row is a button with a sample drawn by `EdgePath`: hovering or focusing it shows only that kind on the map (the rest dims to 30%); a click keeps it (`aria-pressed`) until a second click or Escape.
- **Shape glyphs.** One 20×20 stroke glyph per shape in `lib/graph/shapes/glyphs.ts`, drawn by `ShapeGlyph` (always `aria-hidden`: the shape's name is in text beside it). A glyph must read at 20px in one colour and differ from every other glyph in outline, not only in detail.
- **Focus mode: the node grows in place.** Enter, Space or a click on a lesson turns that lesson's own node into its architecture. No card, panel or drawer is added, and nothing zooms.
  - **The frame.** The node's box grows to the expanded footprint (a 2px `accent` border on `paper-2`, a `region` named "{title}: how it is built"). Its title card stays at the top left, unchanged and focused.
  - **Beside the card**, centred on it: two 40×40 icon actions, Open lesson (`accent`) and Back to overview. Each is named by its `aria-label`, keeps the global focus ring, and shows its name in a small tooltip after 300ms of hover or at once on keyboard focus. The shape's name is on the card's glyph and in its description, not repeated here.
  - **Below the card:** the parts in the lesson's shape (footprint 600×340, or 480×320 when the wide one would not fit the map's box, shortened to what the shape needs by `fitBox`). No line joins the card to its own parts. Relations between parts are routed around the other parts (`lib/graph/shapes/route.ts`), each with its own ports. A part that leads to another lesson has a part link: routed around the other parts, the card, the actions and the detail strip to the frame's edge, then around the lessons to its own point on the target's side.
  - **Hover on a part.** Hovering or focusing a part keeps its own lines and the parts at their other ends and dims the rest to 30%, its part link included.
  - **The detail strip** at the bottom is only as tall as what it shows (`detailHeight`): the chosen part's label, note, "Read this in the lesson" and "Go to {lesson}"; before a part is chosen, the lesson's problem ("The problem: …") in one or two lines; nothing when there is neither.
  - **Reflow.** The grid reflows around the frame (`layoutGrid` with a per-item size): its column widens, so the columns to the right move right, and its row grows, so the rows below move down.
  - **Scrolling.** If the map is then wider than its box, only the box scrolls sideways to bring the frame into view; the page never scrolls.
  - **Closing.** Escape, Back to overview or a click on the empty canvas closes it and returns focus to the title card.
- **Motion.** Node moves are a `transform` transition and the expanded frame fades in with `@starting-style`, at `--dur-long`. Routes are computed once per layout; on a focus change the new routes fade in over `--dur-long` instead of morphing. Hover dimming and highlights take `--dur-micro`. Under `prefers-reduced-motion` every one of them is instant (`motion-reduce:transition-none`): the routes simply swap.
- **Keys** (fixed actions `courseMap.*` in `lib/shortcuts`, listed under "Inside a course map"). One tab stop for the whole map (roving `tabindex`). → follows a relation forward (the goal after the last lesson), ← one backward, ↓ and ↑ go through the lessons in course order, Enter or Space opens, Escape closes the problem tooltip, then returns. Inside an expanded node the arrow keys move through the parts in their order. The legend's rows are separate tab stops after the map.
- **Architecture parts.** Buttons over the shape's SVG (`rounded-control`, 12px text, `rule-2` border; `accent-soft` when chosen; an `accent` dot when the part links to a section or a lesson). Rings, bands, brackets and the queue's tube are `rule-2` decoration at 1.5px, never a style or arrowhead from the style map, so a frame cannot be read as a relation; the shape's own lines and authored relations follow the style map above. The queue has no lines between its parts: they sit as slots in a tube open at both ends, front and dequeue over the exit at the left, enqueue and back over the entry, with small vees on both rails in each gap pointing the way items move, towards the front. With more than five parts the second row runs right to left and the tube bends round to it on the right, so the entry is at the bottom left. Markers (push and pop, front and back, core, outer ring) are measured-face `muted` text.
- **Phones and text.** Below `md` the outline is the map (D25): the big problem, then each lesson with its problem, relations and parts as a nested list, with 24px line boxes so every link is a full touch target. From `md` the same outline sits under the map as "Text version".
- **Adding a shape glyph and layout.** A layout is a pure function in `lib/graph/shapes/layouts.ts`: sub-nodes in, rectangles inside the box out, with markers as message keys; its authored relations go through `routeEdges`. Its glyph goes in `glyphs.ts` and its height rule in `sizes.ts`. `layouts.test.ts` then checks it from one node to its maximum in both footprints and in the fitted box: inside the box, no two parts touching, the same result every time; `route.test.ts` checks that no routed relation crosses a part.
- **Adding a kind of line.** One entry in `EDGE_STYLES` with a scope, a token colour at 3:1 in both themes, and a weight, line and arrowheads that no other entry shares (a Vitest test enforces the last), plus its words under `courseMap.edges`.

### Keyboard shortcuts (F1, D52)

Every shortcut is an action in `lib/shortcuts/registry.ts` (`ACTIONS`: group, default bindings, whether it fires inside fields, whether it is a fixed menu key) and is used through `useShortcut(actionId, handler)`. Never add a raw `keydown` listener for a global shortcut. Matching: a combo with Ctrl, Alt or ⌘ matches the physical key (`event.code`; a letter combo without Alt also matches the typed letter); a bare key such as `/` matches the character and ignores Shift; modifiers match exactly; `mod` is Ctrl or ⌘. Plain keys never fire while the learner types in a field (`typing()`).

Defaults: compass Alt+Shift+C (⌥⇧C), which also works in fields and the lab terminal. Why that combination: Chrome, Edge and Safari bind nothing to it; Firefox uses Alt+Shift as its access-key modifier on Windows and Linux, which is free because the app sets no `accesskey`; Windows switches the keyboard layout only when Alt+Shift is pressed and released alone; on macOS ⌥⇧C types "Ç", which the physical-key match ignores. Tested in Edge on Windows (with Playwright); the other browsers and systems rest on their published defaults, and anyone who meets a clash can rebind it. Other defaults: search `/` and Ctrl/⌘+K; lesson editor save Ctrl/⌘+S. Settings → Keyboard shortcuts lists them by group (General, Search, Lesson editor for admins, Inside the compass menu, Inside a course map). Each rebindable shortcut can be changed (press the new keys; Escape cancels), turned off or reset, and everything can be reset at once. A new combination is refused when another shortcut uses it or the browser or system keeps it (new tab, close, reload, address bar, find, zoom, copy and paste, developer tools, back and forward, Alt+letter menus), and a bare key like Enter must take a modifier. The menu keys are listed but fixed, so they stay the same for screen readers. Overrides are saved on the account (D53).

### Shell code (F15, D98)

Shell code (`bash`, `console`, `powershell`) is coloured by role through `data-tok` spans (`ShellCode`). Tokens in `tokens.css`: `--syntax-command`, `-subcommand`, `-option`, `-string` (string and path), `-variable`, `-quiet` (operator, prompt, comment, keyword); an argument is `--color-ink`, program output `--color-ink-2`. Every colour is at least 4.5:1 on `--color-paper-3` in both themes (`syntax-contrast.test.ts` reads the tokens). Weight and style carry meaning too: command and keyword 500, comment italic. Colour is a visual aid only: there is no legend, and the role of a token is named later by the F16 option popover. The subcommand is `oklch(50% 0.105 235)` in light and `oklch(80% 0.12 230)` in dark, chromatic enough to read apart from an argument. No token is focusable. Code that is not shell is coloured by four roles (comment, string, number, keyword) from the same tokens (D101): comment `--syntax-quiet` italic, string `--syntax-string`, number `--syntax-variable`, keyword `--syntax-command` weight 500; `text`, `markdown`, `html`, `http` and unknown languages are plain `--color-ink`.

### On this page (D110)

In lessons and posts, "On this page" is a panel: `border-rule`, `bg-paper-2` (a step up from the page's `paper`), `rounded-card`, `p-4`, sticky under the header and never taller than the screen below it (`100dvh - header - 3rem`). The title stays put; the list scrolls inside the panel (`overscroll-contain`) and keeps the section being read in view, centring it when it leaves the list's view. The current entry is `ink` with an `accent` edge on the list's rule.

### Option explanations (F16, D99, D110)

Hovering (mouse), tapping (touch) or focusing (Tab) an option in a shell block opens one popover above its line: the meaning itself (no header line; a combined option such as `-la` keeps one line per letter, `-l  Use a long listing format.`), "takes a value" or the attached value when there is one, and "from man X" at the bottom (an external link, `ExternalLink` icon, the attribution). It uses `bg-paper-2`, `border-rule`, `shadow-[var(--shadow-overlay)]` and `z-[var(--z-dropdown)]`, is at most 24rem or the block's width, never covers the pointed word, flips below when there is no room, and closes with Escape, a press outside, blur or the pointer leaving. Each explained option is a tab stop (the global focus ring) and no other token is; the popover is `aria-hidden` and the option is described (`aria-describedby`) by a hidden copy of the same words. There is no list under the block (D110). Verified at 360 and 1280 px, light and dark.

### Comparison and tension colours (D110)

- **Comparison:** each compared thing takes a kind slot by position (k1..k4, the layer-stack palette): its header is `--kind-kN-fill` with `--kind-kN-ink` text and icon under a 3 px `--kind-kN` edge, and its values sit on a 22 % tint of the fill; on a phone each thing's card has the same coloured header. The header always names the thing.
- **Tension:** side A is blue (`--tension-a`), side B orange (`--tension-b`): colour-blind safe, with no good or bad meaning. Each side card has a 4 px top edge in its hue; the favoured side has a full border in its hue and a 9 % tint. The track (8 px) is the one gradient in the system, in OKLab, A to `--tension-mid` (a light neutral in light, white in dark) to B. Stop dots, the thumb and the recommended mark sit on a 2 px `paper` halo, so they keep 4.5:1 wherever they land. `tension-contrast.test.ts` holds every pair in both themes.

### Node popovers (D111)

`tree`, `flow` (and its loop), `topology` and `cluster` open a clicked node's details in the layer stack's popover (`AnchoredPopover`, D106; rules under Recursive layers: placement right, left, top, bottom, never over the node, fixed to the viewport, a bottom sheet below 640 px, Escape or a click outside closes it and focus returns to the node). Content: the node's name (`font-title`), then its address (topology, measured face) and detail (`ink-2`); a cluster group shows what its members share and their names, an item its groups and reference link (`muted` for the secondary lines). The selected node keeps its accent ring. Under the drawing only a one-line `muted` hint remains; the popover does not print, the text version does.

### Diagram colours (D112)

`flow` (and its loop), `tree`, `topology` and `cluster` may colour a node or connector with a slot of the layer-stack palette (`k1` to `k6`, the same tokens as the recursive layers). A coloured node: `--kind-kN-fill` fill, `--kind-kN` edge (1.75 px; topology 2 px), `--kind-kN-ink` for its label, note and icon, its "has details" dot in `--kind-kN`. A coloured connector: `--kind-kN` line (2 px) and arrowhead; its dash pattern (topology `wireless`, `vpn`; loop outside edges) stays. A cluster chip and a stacked loop step take the same fill, edge and ink. A tree child's `edge_color` colours the line from its parent. A role mark survives a colour, drawn outside it: a coloured `attacker` gets a 2.5 px `--color-bad` ring 5 px outside its disc, a coloured `lever` a 2 px `--color-accent` outline 4 px outside its box (in the stacked list, its accent left edge stays); both reach 3:1 on paper-3. In a drawing with any colour, selection never recolours: the selected node keeps its colours with a thicker edge (an uncoloured one gets an accent edge), and the shapes and lines of the rest fade to 0.4 (`data-dimmed`) while every label keeps full contrast. A drawing without colours is unchanged, accent selection included. The key (`DiagramLegend`) sits under the drawing as swatches (tint with a 2 px solid edge) and labels; the text version names each colour in words ("Blue: Automatic"). Pairs held by `diagram-colour-contrast.test.ts`: solid on paper, paper-2 and paper-3 at 3:1, ink on its tint at 4.5:1, solid dot on its tint at 3:1.

### Recursive layers (F20, D105 to D107)

The `layer-stack` block has two faces. A payload as it was before F20 (no scopes, kinds, `uses`, items, `open`, `pattern` or `repeats`) keeps the plain tabbed stack, unchanged. Anything recursive gets the **stage** (`layer-stack-recursive.tsx`, its own chunk, loaded on use; the pure layout is `layer-stack-layout.ts`):

- **Stage** (always full width; D106): a pan-and-zoom viewport over a world laid out by the pure geometry step (`layer-stack-geometry.ts`, never measured from the DOM). Scopes are faint full-height stripes with their label on top; bands are placed by depth (a layer using nothing has depth 1, otherwise 1 + the deepest layer it uses), deepest on top; inside one depth, the author's order, each band in the first lane where its scopes are free. Each band shows `depth n` (beside its name, or under it when the band is narrow). Column widths come from their content (at least 128 px, and never narrower than the widest chip plus its padding); items are centred in their column. A band with `open` (review 6) keeps its solid fill to the drawing's edge on that side, past its scope column (facing another band in its row, to a quarter of the gutter), so it reads as one whole layer; that side has no border (the top and bottom edges run to it), and a row under the chips (18 px) shows an outward chevron at the fill's open end and the layer's `open_label` inside the band's body, clear of any shared-point outline (13 px semibold, kind ink; "continues outside" when absent). Flat: no gradient, no fade. The legend lists "Continues outside the drawing" under "Where layers meet"; the popover and the text version say "Layer C continues outside the drawing: to neighbour network". Spacing (review 4 plus 30 %, review 5): column gutter 48, depth-row gap 96, band padding 21 (header top 16, header gap 13, bottom 21), chip gap 12, connector lane 18 px, outline inset 10. Chips (+10 %): 19 px semibold text on 24 px lines, 8 px above and below, 13 px at the sides, a 13 px kind shape with an 8 px gap, the ↻ marker at 15 px. Fit's floor follows the chip text: 16/19.
- **Pan and zoom** (D106, review 4): a drag on empty canvas pans at every zoom (cursor `grab`/`grabbing`; a drag of more than a few pixels never selects); Ctrl/⌘ + wheel and pinch zoom at the cursor; a plain wheel scrolls the page. Soft bounds: the drawing may move anywhere while at least a quarter of it, or 120 px if that is more (never more than all of it), stays in the stage on each axis. Double-click on empty canvas recentres at the current zoom; Fit (and `0`) recentres and resets the zoom. Touch: in the inline view one finger scrolls the page; a tap on the stage arms it ("Drag to move · tap outside to scroll", announced) and then one finger pans, until a tap outside; the expanded view pans with one finger; two fingers pan and pinch everywhere. Shift + arrows pan by 48 px (plain arrows move the selection); `+` `−` `0` while focus is in the stage. 50 to 250 %. Toolbar at the bottom right, in space the stage reserves: zoom out, %, zoom in, Fit, 100 %, expand (Fullscreen API, else a full-viewport dialog). **Fit** never goes below body text size (16/19, chip text being 19 px) nor above 100 % inline (150 % expanded); where it stops (phones) the view starts at the left with "Drag to see more →" and a faded right edge. The toolbar's buttons and keys animate the transform for 150 ms, only with motion on. Print removes the transform and the toolbar.
- **Lines**: one per relation. A derived line connects an item to the items at its scope in each layer it uses (without scopes, the `via` item connects to the whole band below and is marked with a ↓, "opens into …" for screen readers); an authored link (D107) replaces the derived line between the same two items. **Ends on items (review 5):** an item end starts on its chip's edge (bottom when the other end is lower, top when it is higher; both bottom in one row) and an arrowhead's tip stops 2 px short of the chip; the lines on one chip edge are spread evenly along it, ordered by the other end, at least 10 px apart (16 where a port slides to make a line straight); a chip is widened to fit its lines 16 px apart. Inside a band a line keeps 6 px from other chips and 10 px from the header text: where it cannot rise or drop straight it steps aside in the free strip next to the chip (under the header, or between chip rows) to a clear column. A whole band's end (a layer-level relation, as the converted lessons' `via` lines into the band below) stays on the band's edge, under or over where the line leaves the other band. Lines are drawn over the bands and chips (review 5), so each end reaches its chip; a chip's own border is never covered (the halo ends square, an arrow tip stops 2 px short, a dot sits beside its end) and no line passes over another chip or header text. Routing: straight when the ends share a column; otherwise one bend in a gap; a line that would cross a band or chip that is not one of its ends goes round through the nearest free gutter lane (two horizontal segments), else is drawn under the bands with breaks. Corners are rounded (8 px). Every line has a `paper-2` halo and ends in an arrowhead or a dot. Labels sit in gaps as solid pills in the line's colour (review 4). **Clearances** (checked by `problems()` in the geometry tests, met by widening; review 4 plus 30 %): parallel segments 16 px apart; a label or badge 10 px from any line it does not belong to and from chips, headers and other labels; a line 10 px from a band edge it runs beside; no line over a chip that is not its end, over any band text (name, depth, open label) or over the header strip of a band it neither starts nor ends in (review 6); item ends on their chips as above. A line's invisible 12 px hit path (never over a chip, which lines keep 6 px from) and its label take the pointer; a band header takes it only on its text; the keyboard reaches lines through the "Connections" list under the stage.
- **Shared points**: two layers share a scope only where a layer above uses both of them there (owner, 2026-12-18), plus any the author adds. Drawn as a 2 px `--layer-shared` **dash-dot** outline (10 3 2 3) with an 8 % wash, exactly round the scope column and the two bands, with the same whole-pixel inset on every side, and a "∩ label" badge placed by the label rules: a solid bright neutral pill (`--layer-badge`, text `--layer-badge-ink` at 4.5:1, a 2 px `--layer-badge-edge` at 3:1 on the canvas and every fill), never dimmed. Listed as buttons under the stage ("Shared points"); the badge also selects it.
- **Popover** (D106, `AnchoredPopover`): opens on a layer, item, shared point or line; non-modal `role="dialog"`, fixed to the viewport, so the page never reflows or scrolls sideways. Tried right, left, top, then bottom of the anchor, never covering the anchor or its own lines' labels, arrow at the anchor; it may cover other parts of the drawing. It follows the anchor on pan and zoom and closes when the anchor leaves the stage. Escape or a click outside closes it and returns focus to the anchor; below 640 px it is a bottom sheet. Content: the layer (tag, name, depth, kind, description, facts, examples, note, built on, used by, beyond this picture, ↻ repeats), the item (kind, note, detail, sits on, carries, connections, ↻ same role as …), the shared point (layers, where, joined by) or the line (from → to, line style, built-on line or authored, kind). A visually hidden live region names the selection.
- **Highlight**: hover or focus on a layer keeps it and every layer it uses, transitively; an item keeps its layer's; a shared point keeps its two layers and the one joining them; a line keeps itself and its two ends. The rest dims to **15%** opacity and what stays gets a 1px ring outside its border (`box-shadow`). Never a colour change. A lit line gets +1 px stroke and an outlined label. Hover or focus on an item outlines the other items of its kind (dashed `ink-2`). An item whose kind appears lower carries `↻n` (n = depths below that hold it; screen readers hear "repeats in n depths below"). Chips are `user-select: none`.
- **Legend**: up to four groups: "Layer kinds" (a 44×22 swatch: the fill plus the 2 px edge in the kind's style), "Where layers meet" (the shared-point swatch), "Item kinds" (the shape) and "Connections" (link kinds, and "Built on (default line)" for derived lines). Every swatch is large enough to show its pattern at 3:1. A row picks its kind out while hovered or focused; a click pins it, one pin at a time, a second click or Escape clears.
- **Peel**: a button opens a bar above the stage, never over a band: previous, "Step n of m: <the top layer(s) still shown>", next, "Back to the top layer". Bands keep their computed `depth n`; the bar counts steps, so the two numberings never meet (F20 review). One depth per step from the top; peeled layers dim; peeling is not a selection. Transitions are `motion-safe` only.
- **Keys**: one tab stop on the stage (roving `tabindex`); ↑ and ↓ move between bands, ← and → through a band's header and items, Home and End to the first and last band, Enter or Space selects, Escape clears; the view pans to keep the stop in sight. `+` `−` `0` zoom. Toolbar buttons, shared-point and connection buttons and legend rows are their own tab stops.
- **Text version**: the pattern, layer kinds with their border style, item kinds with where they appear, layers deepest first (kind, description, built on, where, beyond, repeats, items with kind and scope), shared points, then connections ("F1 → C1, dashed line: flow allocation"). Never scaled.

**Visual grammar (one meaning per mark, D106).**

| Mark | Means | Never used for |
|---|---|---|
| Closed band, tinted fill, solid 2 px edge | A base layer (`base`) | Lines, shared points |
| Closed band, dashed border | A layer built on layers below (`built`) | Lines, shared points |
| Closed band, dotted border | A side layer (`side`) | Lines, shared points |
| Faint full-height stripe | A scope (machine, zone) | Grouping layers |
| Chip with a shape marker | An item; the shape is its item kind | — |
| Open line ending in an arrowhead or dot, with a halo | A connection; thin solid = built on (derived), dashed, dotted or bold = an authored link | Layer borders |
| Dash-dot outline with a wash and a ∩ badge | A shared point (two layers at one scope) | Anything else |
| 1 px ring | Hovered or kept while something else is picked out | Selection |
| 2 px ring with a gap | Selected (with the popover) | Hover |
| `attn` dashed border | A broken block | Anything inside a working diagram |

**Two-tier colour (review 4: per-theme palette).** Hierarchy, from quiet to loud: scope columns (background only, `--layer-scope`, within 0.04 OKLCH L of the canvas), then bands (a clearly tinted fill `--kind-kN-fill` and a 2 px edge in the kind's solid `--kind-kN`), then lines, pills and chips on top (the solids, the most saturated). The edge is an SVG stroke so its pattern reads at Fit: `base` solid, `built` dashed `10 6`, `side` dotted `0.5 6` with round caps; the legend swatch draws the same rect. Band labels use the kind's `-ink` stop. Lines are 2 px (dotted 2.5, bold 3.5; +1 when lit), arrowheads scale with the width, every line keeps its `paper-2` halo; a line's label is a solid pill in the line's colour with `--layer-on` text. An item is a chip on `--layer-chip` with a 1 px edge in its kind's solid and a 12 px filled shape (2 px ring in the chip colour): circle, diamond, square, hexagon, triangle, in the item kind's colour if it sets one, else the layer kind's. The shared-point outline and its ∩ badge use the neutral `--layer-shared` (outline 2 px dash-dot with an 8 % wash; badge solid with `--layer-on` text). Without kinds, bands are `--layer-neutral-fill` (3 % more `--layer-neutral` per depth below 1, at most 9 %) with a `--layer-neutral` edge, and items keep the zoom-era tone chips. No glow, gradient or shadow; no red–green meaning.

**Tokens** (`tokens.css`, separate values per theme): `--kind-k1` … `--kind-k6` with `-fill` and `-ink`, and `--layer-scope`, `--layer-line`, `--layer-shared`, `--layer-on`, `--layer-chip`, `--layer-neutral-fill`, `--layer-neutral`. Chosen from three scored candidates (vivid, balanced, deep; review 4). `kind-contrast.test.ts` reads the tokens and holds every rule:

| Rule | Target | Light | Dark |
|---|---|---|---|
| Solids, line and neutral edge on the canvas and on every fill (the deepest neutral band too) | ≥ 4.5:1 | 4.54 (worst solid on any fill), 4.82 (line) | 4.55, 5.45 |
| Fill (kinds and neutral) vs canvas and vs scope column, OKLCH ΔL | ≥ 0.08 | 0.11 / 0.08 | 0.11 / 0.085 |
| Fill chroma | ≥ 0.04 | 0.075 | 0.058 |
| Scope column vs canvas, ΔL (and quieter than every band) | ≤ 0.04 | 0.03 | 0.025 |
| Solids apart (OKLab), normal / colour-blind | ≥ 0.10 / ≥ 0.08 | 0.111 / 0.089 | 0.129 / 0.084 |
| Fills apart, normal / colour-blind | ≥ 0.05 / ≥ 0.025 | 0.058 / 0.029 | 0.064 / 0.027 |
| Solid chroma (reads as a colour) | ≥ 0.06 | 0.06 | 0.088 |
| Text: kind ink on fill, ink on chip, pill text, badge text | ≥ 4.5:1 | 7.83, 18.1, 8.66, 13.6 | 9.43, 15.96, 7.86, 14.85 |
| Shared outline on canvas / on fills | ≥ 4.5 / ≥ 3 | 13.6 / 7.14 | 14.0 / 8.61 |
| Chip vs every fill, ΔL | ≥ 0.08 | 0.11 | 0.13 |

Colour-blind distances use Machado, Oliveira and Fernandes 2009 (severity 1, linear sRGB) for deuteranopia, protanopia and tritanopia; the OKLab just-noticeable difference is about 0.02. 0.10 for colour-blind readers is out of reach once every solid must reach 4.5:1 on every fill and stay saturated (the fills pin the solids to a narrow lightness band, and lightness carries most of the colour-blind difference), so the simulated floor is 0.08; kinds never rely on colour alone: layer kinds differ by edge style, item kinds by shape, link kinds by line style.

| Slot | Light solid / fill | Dark solid / fill |
|---|---|---|
| k1 blue | `oklch(42% 0.156 258)` / `oklch(83% 0.075 258)` | `oklch(73% 0.142 254)` / `oklch(36% 0.09 254)` |
| k2 amber | `oklch(40% 0.084 76)` / `oklch(87% 0.075 76)` | `oklch(85% 0.092 52)` / `oklch(34% 0.088 52)` |
| k3 violet | `oklch(33% 0.16 302)` / `oklch(80% 0.075 302)` | `oklch(83% 0.088 286)` / `oklch(32% 0.09 286)` |
| k4 teal | `oklch(35% 0.06 200)` / `oklch(80% 0.075 200)` | `oklch(87% 0.15 180)` / `oklch(32% 0.058 180)` |
| k5 magenta | `oklch(26% 0.118 334)` / `oklch(84% 0.075 334)` | `oklch(75% 0.15 350)` / `oklch(36% 0.09 350)` |
| k6 olive | `oklch(26% 0.072 130)` / `oklch(80% 0.075 130)` | `oklch(72% 0.15 130)` / `oklch(32% 0.086 130)` |

**Broken blocks.** A section the server marks `broken`, a payload the client contract refuses, an unknown diagram key, or a block that throws while rendering (`BlockBoundary` around every section body) shows the one placeholder `BrokenBlock`: dashed `attn` border on `attn-soft`, `AlertTriangle`, one sentence (`learn.brokenBlock`). The heading stays. `attn` is reserved for this inside the layer block (shared points use `--layer-shared`).

### Exercise feedback (Module F)

After submission, each question shows **Correct** or **Incorrect** with an icon and text, the learner's answer (struck through if wrong, on `bad-soft`), the correct answer on `ok-soft`, the explanation, and a "Review: *Section name*" link that scrolls the theory panel to the referenced section. Nothing is revealed before submission.

## 7. Iconography and imagery

- **Lucide** at 16px or 20px with 1.5px stroke, in `currentColor`. Never emoji as icons.
- **Icons in content (F13, D96).** A block item names an icon by registry id (`backend/contracts/icons/registry.json`, one id per concept, labelled in en and vi); the UI never imports a Lucide icon for content by name. An icon is decoration: `aria-hidden`, beside text that says the same thing, never the only carrier of meaning. It has a fixed size (16px beside text, 20px in a heading, 24px in a topology node), never `em`, so it does not scale with text (D59); it takes the colour of the text or `muted`, the same in light and dark. Space for it is reserved before it loads. No brand logos. An icon a layout has no room for (a flow decision, a cluster item in three circles) is not drawn and an import warns.
- **Course thumbnails:** generated from data, not stock art. Each domain has a typographic thumbnail: the domain glyph, the course title in the display face, and a mono "domain / level" line, on `paper-3` with a hairline. They stay consistent and honest until real artwork exists.
- **Diagrams** (OSI, handshake, topology) are React components drawn in SVG with tokens, so they follow the theme and are labeled for screen readers.
- **3D** only where spatial structure is the point (network topology, packet traversal), lazy-loaded with a static SVG fallback.

## 8. Writing in the UI

- Sentence case everywhere. No tracked caps labels.
- Numbers carry units: `42 min`, `68%`, `3 of 7 lessons`.
- No invented social proof on marketing pages: no user counts, testimonials or partner logos unless they're real and supplied.
- Meta lines are separate elements, not middle-dot chains.
- All strings live in `i18n/messages/{en,vi}.json`.

## 9. Landing page direction (Module A)

The full Hallmark Picks block (shape draw, hero, sections, sweep) is produced when the landing page is built in Phase 3, because it needs real course and career data. Direction fixed now:

- **Job:** sign up, then take the assessment.
- **Signature:** an assessment result turning into a roadmap in one panel. Domain scores on the left in mono. On the right, the roadmap graph rearranges: gap topics become required (amber reason), strengths become "review". It's built from the real components and the real seed data.
- **Hero:** headline of seven words or fewer, one sentence, a primary "Start the assessment" action and a secondary "Browse careers". All of it fits within 1280×800.
- **No** stock photography, logo walls, fake metrics or gradient blobs.

## 10. Enforcement

- Tokens are the only source of colour and font. ESLint and stylelint rules reject hex or rgb literals and `font-family` outside `tokens.css`.
- No `transition: all`. Only `transform` and `opacity` animate.
- Hallmark `sloplint --render` runs on the landing and key app screens at the end of each UI phase, and its findings are fixed before the phase closes.
- **Every route is swept on every CI run** (`e2e/sweep.spec.ts`, Phase 7 Part E): public, learner and admin routes at 1280, 768 and 390px in light and dark, with no horizontal page overflow, a header that fits, and no axe violation of impact serious or critical (WCAG 2.2 A and AA rules; lesser findings are attached to the report). The first Tab reaches "Skip to content", which moves focus into `main`.
- **Rules the sweep enforced** (keep them in new work): every page has one `<h1>`; a control whose name differs from its visible content gives the name as visually hidden text, not `aria-label`, so the visible text never contradicts it (WCAG 2.5.3); a box that scrolls sideways is focusable (`tabIndex={0}`) so a keyboard can scroll it; a tab panel keeps the id its tabs point to (`aria-controls`), with any other id on an inner element.
