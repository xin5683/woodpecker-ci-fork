## UI audit, 2026-11-12

Captured from `main` at 5ebd489986 with a seeded local server, light and dark, at 1440x900 and 390x844 (touch).
Screens: repo list, pipeline list, pipeline detail with logs, agents, repo settings, user settings, an empty repo and a 404.
Ranked by how much a user meets the problem times how far it sits from the tokens.

1. **Pipeline log view on mobile is barely readable.**
   At 390px the log column holds about 30 characters, so a single `ok  <package>  <time>  coverage` line wraps to three or four rows and the step header packs prev, next, status, step picker, search and a menu into one 48px row.
   The pipeline title truncates after three words, and "Rerun" plus "Tasks" take a third of the header.
   On desktop the per-line timestamps collide with long lines (`statements7s` on line 22), and the step tree, the log header and the issue navigator each draw their own border and radius.
2. **Two token sources disagree, and the rendered one is not in CSS.**
   `tailwind.css` sets `:root` to a white page, `--primary: #c96a00`, a `#1b1b1b` dark page and a dark `--border` at 75% lightness.
   The default theme `crow-ci.ts` overrides all of them at runtime: `#f1f5f9` page, `#f08000` primary, `#111827` dark page, `#374151` dark border.
   What ships is `crow-ci.ts`, so the library follows it, and `tailwind.css` should stop carrying a second, unused palette.
3. **Pipeline list mixes seven columns of equal weight.**
   Status icon, number, title, status word, branch, commit, duration, age and author initials all sit at 12 to 13px with the same muted color, so the eye has no column to scan.
   Failing rows switch the title to semibold, which reads as a different font size more than as a state.
   At 390px the toolbar wraps into a row of icon-only controls (selection, run, run menu) with no labels.
4. **Five corner radii in use.**
   Vue files use `rounded-md` 147 times, `rounded-sm` 53, `rounded` 44, `rounded-lg` 15 and `rounded-xl` once, plus `rounded-full`.
   Sidebar groups are rounded cards, list rows are square, buttons are 6px and the log panel is 8px, so adjacent surfaces disagree.
5. **The type scale collapses to two sizes.**
   `text-sm` (13px) and `text-xs` (12px) carry 711 of 763 sized texts, and the `heading-*` utilities from #1711 appear in only 14 places.
   Page titles differ per screen: "Repositories" at 20px, the repo name "crow" in a heavier weight, "Account" at another size, and four `text-[10px]` labels bypass the scale.
6. **Status colors bypass the tokens.**
   About 40 raw palette classes (`bg-red-500`, `border-yellow-500`, `bg-blue-600`) and 15 hex values in Vue files sit beside `--status-*`, `--graph-*` and `--tint-*`, so a theme cannot recolor them.
7. **The top bar spends its space on an unlabeled queue strip.**
   Four icon-plus-number pills (running, pending, queued, blocked) carry no words, the logo sits centered, and on mobile the strip fills the header between the logo and the bell.
8. **Empty and error states use three different patterns.**
   An empty repo shows a generic list icon in a dashed box, the 404 shows a large crow mark with an orange button, and the repo list marks an empty repo with a folder icon and "No pipelines yet".
9. **Settings nest two tab bars.**
   Repository settings put a pill sub-tab row (Triggers, Pipeline execution, ...) under the underline tab row (General, Secrets, ...), and on mobile the inner row becomes a "Section" select.
   Checkboxes in two columns leave the right half of a 1440 frame empty while the help text wraps at about 60 characters.

### Not findings

- Agents read "Unstable" and "Incompatible" in the first capture because the seed had no protocol version; the recapture shows real states.
- Logs looked double spaced because the seed stored a trailing newline that agents trim.

### Mockup targets

The two worst screens, by rank 1 and 3: the pipeline detail with logs, and the pipeline list.

### Decision, 2026-11-13

A blind two-model council (Claude Opus 5.5 and Codex gpt-6.1-sol) scored both variants and the current UI over three rounds.
Both members chose "A · Two-line rows" for the pipeline list and "A · Log first" for the pipeline detail in every round.
The chosen pair rose from 7.83 and 8.08 to 8.25 and 8.58, while the current UI scored 5.92 and 6.83 in the last round.
The B variants stay in `mockups/pipeline-screens.figcraft` for reference.

### Decision, 2026-11-13: shell, repository list and settings

`mockups/shell-repos-settings.figcraft` holds two variants each for the app shell, the repository list and repository settings (audit items 7, 3's twin on the home page, and 9).
pat-s chose "A · Sidebar holds brand and queue" for the shell, with the queue opening as a panel out of the sidebar, "A · Two-line rows" for the repository list, and "A · One page with section list" for settings.
