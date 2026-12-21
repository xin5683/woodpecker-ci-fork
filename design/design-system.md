## crow design system

How the crow web UI looks, and how to build a screen of it in FigCraft.
The rules here pin the visual language that `web/` already ships, so a mockup and the code agree.
`design-lint.toml` encodes the rules a machine can check, and `audit.md` lists where the UI departs from them today.

### Source of truth

- The default theme `web/src/lib/themes/crow-ci.ts` sets every base color, because it overrides the `:root` and `.dark` blocks in `web/src/tailwind.css` at runtime.
- `web/src/tailwind.css` sets the status tokens (`--status-*`, `--graph-*`, `--tint-*`, `--link`), the type scale and the radius.
- The shadcn components in `web/src/components/ui/` set control sizes and variants.
- When the theme file and `tailwind.css` disagree, the theme file wins, and the difference is a bug to remove from `tailwind.css`.

### Library

`library/crow-library.figcraft` holds the system as a published FigCraft library.
Start every design from it instead of drawing parts by hand.

| Kind             | Contents                                                                                                                                                                                                                                                                 |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Color variables  | Collection `Color` with modes `Light` and `Dark`: every theme token, the status tokens, their `-soft` (10%) and `-border` (40%) mixes, `tint-failure`, `tint-warning`, `surface-raised`, `primary-soft`, `ring-soft`, `shadow`, `overlay`. Code syntax is `var(--name)`. |
| Layout variables | Collection `Layout`: `radius-sm` 3, `radius-md` 5, `radius-lg` 7, `radius-xl` 11, the Tailwind spacing steps, `control-sm` 28, `control-md` 31.5, `control-lg` 35, `row-height` 43, `sidebar-width` 224, `topbar-height` 42.                                             |
| Type variables   | Collection `Type`: `font-sans` (Geist) and `font-mono` (JetBrains Mono). Every text style binds its family to one of them.                                                                                                                                               |
| Text styles      | `App/Page title`, `App/Section title`, `App/Group title`, `App/Body`, `App/Body medium`, `App/Small`, `App/Small medium`, `App/Small semibold`, `App/Caption`, `App/Caption medium`, `App/Mono`, `App/Mono small`.                                                       |
| Effect styles    | `Shadow/xs`, `Shadow/popover`, `Focus ring`, `Focus ring/destructive`.                                                                                                                                                                                                   |
| Brand            | Logo (the crow mark, one color, bound to `foreground`).                                                                                                                                                                                                                  |
| Actions          | Button (Primary, Outline, Ghost, Destructive outline, Destructive in Sm and Md, with `Label` and `Icon` properties), Icon button.                                                                                                                                        |
| Status           | Status icon (Success, Failure, Running, Pending, Blocked, Killed, Skipped), Badge (Neutral and the five status tones), Avatar, Kbd, Meta (Branch, Pull request, Tag, Duration, Time, Commit, Agent).                                                                     |
| Forms            | Input, Search, Checkbox, Switch, Select, Filter chip.                                                                                                                                                                                                                    |
| Navigation       | Tab, Segment, Nav item (with an `Icon` slot), Breadcrumb.                                                                                                                                                                                                                |
| App layout       | Top bar, Sidebar, Page header, Panel, Empty state.                                                                                                                                                                                                                       |
| Rows             | Pipeline row, Workflow header, Step row, Log line (Default, Error, Cause).                                                                                                                                                                                               |

The Foundations page shows every token in light and dark.
The Components page holds the main components in light, and "Components · dark" beside them shows an instance of every variant in `Dark`.
When you add a variant, add an instance of it there too.

#### Use it in a design file

1. Run `library.add` with the library path.
2. Import the color variables with `library.importVariable`, then bind fills and strokes to them. Never type a hex value into a design.
3. Apply text styles with `library.applyStyle`, and effects with the effect styles.
4. Place components with `library.import` and `instance.create`, then set variants and text with `instance.setProperties`.
5. Set `Color` to `Light` or `Dark` on each top-level frame with `library.setVariableMode`. Duplicate a light frame for dark rather than recoloring it.

When the library changes, run `library.updates` and `library.acceptUpdates` in each design file.

#### Change the library

1. Add the token to the theme file or `tailwind.css` first, or note in this file why the library leads the code.
2. Open the library, change the variable, style or component, and set a new variable's code syntax to `var(--name)`.
3. Run `library.publish` with a one-line description, then save.
4. Run the lint on the library and on every file that uses it.

#### Pitfalls

- Each `library.publish` gives the library a new id while the version stays at 1, so a design file linked before the publish reports "the file now holds another library". Finish library changes before building a mockup, or remove and re-add the library and rebuild the mockup.
- A re-added library leaves the old variable copies in the file, so binding by name becomes ambiguous. Bind by the current library's variable id (`<library id>:VariableID:<n>`).
- An SVG with masks imports with luminance masks, so binding its fills to a dark token hides it. Set `maskType` to `alpha` on the mask layers, which is how the logo was made.
- On agent-dev the worktree under `~/.t3/worktrees` sits outside the FigCraft automation roots, so build in a scratchpad copy of `design/` and copy the files back.

### Fonts

| Role                      | Font                                                            | Weights in use            |
| ------------------------- | --------------------------------------------------------------- | ------------------------- |
| Interface                 | Geist, self-hosted from `web/public/fonts/Geist-Variable.woff2` | Regular, Medium, SemiBold |
| Code, logs, ids, versions | JetBrains Mono, bundled from `@fontsource/jetbrains-mono`       | Regular                   |

FigCraft on agent-dev has neither font installed.
`design/fonts/` holds TTF copies converted from the shipped files (git-ignored), loaded with `text.loadFont` before a session builds anything.
Regenerate them with `uv run --with fonttools --with brotli` from the two woff2 sources if they are missing.

### Type scale

The root font size is 14px, so Tailwind's rem steps render at 14px multiples.

| Style         | Size / line height                     | Tailwind            |
| ------------- | -------------------------------------- | ------------------- |
| Page title    | Geist SemiBold 20 / 28, tracking -1.5% | `heading-page`      |
| Section title | Geist SemiBold 16 / 24, tracking -1%   | `heading-section`   |
| Group title   | Geist SemiBold 14 / 20                 | `heading-group`     |
| Body          | Geist 14 / 20                          | `text-base`         |
| Small         | Geist 13 / 18                          | `text-sm`           |
| Caption       | Geist 12 / 16                          | `text-xs`           |
| Mono          | JetBrains Mono 13 / 18                 | `font-mono text-sm` |
| Mono small    | JetBrains Mono 12 / 16                 | `font-mono text-xs` |

- Use the three heading styles for every title, never a size class on a heading.
- Do not go below 12px. The four `text-[10px]` labels in the code break this rule.
- Show emphasis by weight (Medium for labels and controls, SemiBold for titles) or by color, never by uppercase.

### Shape

| Radius      | Pixels | Use                                                             |
| ----------- | ------ | --------------------------------------------------------------- |
| `radius-sm` | 3      | badge-sized marks: Kbd, checkbox                                |
| `radius-md` | 5      | controls: buttons, inputs, selects, segments, nav items, badges |
| `radius-lg` | 7      | containers: panels, cards, the log viewer, empty states         |
| `radius-xl` | 11     | dialogs and sheets                                              |
| full        |        | avatars, switches, status dots                                  |

- List rows inside a panel are square, and the panel carries the radius.
- Adjacent surfaces share one radius, so a panel never holds a rounded panel.

### Spacing and size

- Spacing follows the Tailwind steps at a 14px root: 3.5, 7, 10.5, 14, 21 and 28.
- Controls are 28 (`sm`), 31.5 (default) or 35 (`lg`) tall, with 16px icons.
- A list row is 43 tall, the top bar 42 and the sidebar 224 wide.
- Page content uses 14px side gutters on desktop and 14px on a 390 frame.

### Color

- Teal (`primary`) marks the primary action and the active navigation item. It never stands for a state.
- Blue (`link`) marks navigation inside text.
- State always takes a status token (`status-*` for text and icons, `status-*-soft` for fills, `status-*-border` for outlines), paired with an icon of its own shape, so a state never rests on color alone.
- Failure rows and the likely cause in a log take `tint-failure`.
- Use `muted-foreground` for secondary text on `card`, `background` and `muted`, but not on `accent` in dark mode, where it drops below 4.5:1.

#### Where the library leads the code

These values differ from `web/` on purpose and need a code change to match.

- `destructive` in dark mode is `#DC2626`, not `#EF4444`, because white on `#EF4444` is 3.76:1.
- A selected step row fills with `muted`, not `accent`, because muted text on dark `accent` is 4.06:1.
- The avatar is round. The code draws author initials in a rounded square.

### Icons

Phosphor, Regular weight, at 16px in controls and 14px in meta rows.
Path data lives in `web/node_modules/@phosphor-icons/vue/dist/icons/Ph<Name>.vue.mjs`, where the sixth `d` attribute is the Regular weight.
The library has no icon components.
A component that shows a variable icon (Nav item) holds it in an `Icon` slot: delete the vector inside the instance's slot, add a Phosphor vector and bind its fill to the color the slot used.
Icons use a 256 grid, so add the corner dots `M0 0h0.01v0.01h-0.01Z M255.99 255.99h0.01v0.01h-0.01Z` to a path before sizing it.

### Copy

- Write the product as "Crow CI" in prose and "crow" in a wordmark.
- Write in active voice and name the action on a button ("Run pipeline", "Rerun"), never "click here".
- No em dashes and no spaced en dashes.
- Use real names and data in mockups, never `test1` or `org-a`.

### Files

- `library/crow-library.figcraft`: the published library.
- `mockups/*.figcraft`: screen mockups built from the library, with 2x PNG exports beside them (git-ignored).
- `audit.md`: the ranked audit of the current UI that the mockups answer.
- `design-lint.toml`: rules for `design_lint.py` from the `design-mockups` skill.
- `fonts/`: TTF copies of the shipped fonts for FigCraft (git-ignored).
