# Style guide: the workshop site

How the participants' site looks, and the rules that keep it so. The site is what the referee
serves from `cmd/referee/web/`: the guide at `/workshop/`, the big screen at `/`, the join
page at `/join`, the phone view at `/watch`, and the style page at `/style/`.

- **Values** live in one file, `cmd/referee/web/tokens.css`. No other stylesheet holds a
  colour, a type size or a space of its own.
- **Rules** live here, with their reasons.
- **The style page,** `/style/`, draws every token and every part of the guide as the browser
  draws them. It is built like a page of the guide and holds no rule of its own.
- **The check** is `go test ./cmd/referee/`: `site_test.go`, `contrast_test.go` and
  `stylepage_test.go` hold the rules below that a machine can hold.

## The choices behind it

| Choice | Why |
|---|---|
| One city-neutral look | the same site serves any city's game |
| A calm event site is the reference; its energy and feel only | a page a room reads at a glance |
| No taxi theme | the game is about taxis; the look is about the route |
| Google's four base colours are the accents, never the colour of text | they fail contrast as text (§ *The four accents*) |
| The direction is "Line": one route, a stop a step | below |
| Every page the room sees is light, on the standard Google map | Google's plain look, the same as a slide deck and the map people know |
| The game's name is set per session at deploy; the design carries no city | § *The game's name, and no city* |
| Type is Roboto and Roboto Mono, set by the rules of good design | § *Type* |

What was taken from the reference: a calm page, one confident headline, generous space, a
numbered agenda, and always knowing which step you are on. What was not: its sidebar, its
type, its four-colour stripe, its blue active states.

## The idea: one route, a stop a step

A start takes 30 minutes and covers steps 1 to 4; steps 5 and 6 are for whoever stays on into the
next slot or finishes later. The look says that with one figure: **a
route with six stops,** the four of the 30-minute start solid and the two after it dashed.

- The top bar carries the route on every page. It stands in for a sidebar.
- The home page draws the same route through the agenda, and once more on an invented
  street grid. In the agenda's table of starts it runs down the step column, thin as in the
  top bar, and it is the only colour there: rows, times and heads stay ground and ink.
- The big screen shows real streets and real stops. The guide borrows its way of drawing
  them, so the two read as one thing.

A **stop** is a ring in ink with a number in it. A **leg** is a coloured line with a dark
edge (`--case`), so it reads on a light page and on a night one. The legs take the four
colours in turn: blue, red, yellow, green. A leg has one colour wherever it is drawn: the first,
blue, runs from Home to stop 1, so the agenda, which starts at stop 1, starts on red.

A stop's state is shown twice, never by colour alone:

| State | Looks like | Also said in |
|---|---|---|
| Done | green fill | the stop's label, and "N of 4 done" |
| The page you are on | ink fill | `aria-current` |
| Where the room is by the clock | a red dot | the agenda row |
| The start that is on, in the agenda's table of starts | its head turned round, an ink edge, bolder times | "on now" in its head, and the line above the table |
| Not part of the 30-minute start | dashed ring | "later" for a step in the agenda; "all day" in the head of a page off the route, which has a mark in place of a number |

## Colour

### Grounds and inks

Each has a light and a night value, written on one line as `light-dark(light, night)`.

| Token | Light | Night | Use |
|---|---|---|---|
| `--bg` | `#ffffff` | `#0d1320` | the page |
| `--surface` | `#ffffff` | `#151c2c` | a raised part: a table, a callout, a stop |
| `--surface-2` | `#f1f3f4` | `#1d2639` | a sunk part: a table head, output |
| `--stage` | `#f4f5f7` | `#0d1320` | the big screen's ground, under its white cards |
| `--line` | `#dadce0` | `#2a3550` | hairlines |
| `--ink` | `#202124` | `#e8ecf3` | headings, body text, rings |
| `--ink-2` | `#5f6368` | `#a9b2c4` | a lede, a description, a label |
| `--ink-3` | `#5f6368` | `#8a94a8` | a time, a hint |
| `--case` | `#202124` | `#0d1320` | the dark edge of a leg: ink by day, the ground by night |

The light values are Google's plain look: a white page, `#202124`
for text, `#5f6368` for secondary text, `#dadce0` for rules, no gradient, no shadow beyond a
hairline. By day `--ink-2` and `--ink-3` are one grey.

**Every text is one of the three inks.** On the readout's panel it is `--panel-ink` or
`--panel-ink-2`; on a coloured fill it is `--on-accent`.

### The four accents

| Token | Value |
|---|---|
| `--blue` | `#4285f4` |
| `--red` | `#ea4335` |
| `--yellow` | `#fbbc04` |
| `--green` | `#34a853` |
| `--orange` | `#fa7b17` |
| `--on-accent` | `#0b1220` |

The four are Google's base colours, and the same in both themes. `--on-accent` is the text on
one of them.

- **They are fills and lines:** the route's legs, a small marker beside a figure, the
  underline of the headline, the edge of a callout, a button.
- **They are never the colour of text.** As text on the light ground they read 3.38, 3.72,
  1.62 and 2.90 to 1, all under the 4.5 that WCAG AA asks. `contrast_test.go` fails if one
  of them ever reaches 4.5 there, so the rule is looked at again and not dropped silently.
- **Text on a fill is `--on-accent`,** a near-black, on all four. White on the blue would
  read 3.56.
- **A colour that means something is also said in words.** A callout has a title, a car's
  state has a sentence ("Answering in time").
- Blue is the first among the four: the button, the focus ring, the underline of a link.
  It is not the mark of the active item; that is ink.

### The action colour

| Token | Light | Night | Use |
|---|---|---|---|
| `--action` | `#1a73e8` | `#4285f4` | a button, an on switch, a focus ring, the edge of the picked question, on the big screen |
| `--on-action` | `#ffffff` | `#0b1220` | text on `--action` |

Google blue by day, with white text on it (4.51 to 1); the base blue by night, with dark text,
as `--on-accent` on `--blue`. The big screen uses it too.

### The panel, the QR code's ground and the map

| Token | Light | Night | Use |
|---|---|---|---|
| `--panel` | `#f1f3f4` | `#080b11` | the ground of a command block, of the car readout and of the token on the join page |
| `--panel-2` | `#ffffff` | `#161c2a` | a field or a button on the panel |
| `--panel-line` | `#dadce0` | `#252d3d` | hairlines on the panel |
| `--panel-ink` | `#202124` | `#f2f4f8` | text on the panel |
| `--panel-ink-2` | `#5f6368` | `#a4adbf` | a label or a hint on the panel |
| `--ph` | `#fde68a` | `#5c4a00` | a part of a prompt the reader fills in; text on it is `--ink` |
| `--ph-done` | `#cdeed6` | `#14402a` | the same part once the guide has filled it; text on it is `--ink` |
| `--paper` | `#ffffff` | the ground of a QR code, in any theme |
| `--land` | `#e9ecf1` | `#1a202c` | the ground of the map |
| `--street` | `#ffffff` | `#343d4d` | a street |
| `--avenue` | `#ffffff` | `#465168` | a wide street |
| `--water` | `#cfe0f5` | `#0b1220` | water |
| `--map-label` | `#566074` | `#8a94a8` | a street name |

The panel is light grey by day and dark by night: no dark part on a light page. A state dot on it (`.game`, `.verdict`) has an
ink edge, so a yellow or green dot keeps 3 to 1 on the light grey; its state is also in words.
The map's light values draw the street grid on the home page. The big screen's and the phone
view's real maps are Google's standard map, with no colour style and no map id; they only
hide places, transit and the city's own name.
`TestStyleGuideGivesEveryColour` fails when a row here and `tokens.css` disagree.

### Themes

- Every page is light whatever the device says: `tokens.css` sets
  `color-scheme: light` on the root, and each page's `<meta name="color-scheme">` says `light`.
- The big screen also sets `data-theme="day"` on `<html>`.
- `data-theme="day"` or `"night"` on any element fixes the theme for that part. The style
  page uses it to show both side by side.
- The readout ("Is my car answering?"), command blocks and the token are on the panel: light
  grey by day.

- With forced colours (a high-contrast mode) the browser drops every fill. The route is then
  drawn in the system's own colours: legs, the end of the line and the red dot in the text
  colour, a done stop in the highlight colour, the stop you are on turned round. The colour
  samples on the style page keep their colours. `e2e/tests/look.spec.js` holds this.

`light-dark()` needs Chrome 123, Safari 17.5 or Firefox 120. An inference, not a
measurement: an older browser drops each colour it cannot read and shows the pages in
black on white. No older browser was used to look.

### Contrast

Measured by `TestContrastIsAA` from the values in `tokens.css`, WCAG 2 contrast ratio, on
2026-11-30; the light column again on 2026-12-10, after the light values changed. Text needs 4.5 to 1; a line that carries meaning needs 3 to 1.

| Text on ground | Light | Night |
|---|---|---|
| `--ink` on `--bg` | 16.10 | 15.67 |
| `--ink` on `--surface` | 16.10 | 14.36 |
| `--ink` on `--surface-2` | 14.46 | 12.76 |
| `--ink-2` on `--bg` | 6.05 | 8.71 |
| `--ink-2` on `--surface` | 6.05 | 7.98 |
| `--ink-2` on `--surface-2` | 5.44 | 7.10 |
| `--ink` on `--stage` | 14.76 | 15.67 |
| `--ink-2` on `--stage` | 5.55 | 8.71 |
| `--ink-3` on `--bg` | 6.05 | 6.08 |
| `--ink-3` on `--surface` | 6.05 | 5.58 |
| `--ink-3` on `--surface-2` | 5.44 | 4.96 |
| `--bg` on `--ink` (turned round) | 16.10 | 15.67 |
| `--on-accent` on `--blue` | 5.25 | 5.25 |
| `--on-accent` on `--red` | 4.77 | 4.77 |
| `--on-accent` on `--yellow` | 10.96 | 10.96 |
| `--on-accent` on `--green` | 6.13 | 6.13 |
| `--on-action` on `--action` | 4.51 | 5.25 |
| `--panel-ink` on `--panel` | 14.46 | 17.89 |
| `--panel-ink` on `--panel-2` | 16.10 | 15.46 |
| `--panel-ink-2` on `--panel` | 5.44 | 8.73 |
| `--panel-ink-2` on `--panel-2` | 6.05 | 7.55 |
| `--on-accent` on `--paper` (the QR code) | 18.72 | 18.72 |
| `--map-label` on `--land` | 5.34 | 5.35 |

The lowest text pair is 4.51, white on Google blue. The lines (rings, the focus ring, state markers on the panel,
each leg against its edge) read between 3.38 and 18.09; the full list prints with
`go test ./cmd/referee/ -run TestContrastIsAA -v`.

A new pair of text and ground goes into that test's table first, then onto a page.

## Type

One family, Roboto, and Roboto Mono for code, served by the referee from `/fonts/`, so the
look does not wait on another host. Latin and Latin Extended only. Roboto is one variable file
per subset (weights 100 to 900; the site uses three); Roboto Mono is the static 400. Both are
under the SIL Open Font License 1.1, quoted in `cmd/referee/web/fonts/LICENSE.md`.

| Token | Family | Use |
|---|---|---|
| `--font-display` | Roboto | headings, names |
| `--font-body` | Roboto | body text, labels, figures, times, buttons |
| `--font-mono` | Roboto Mono | code, commands, token names |

Three weights. No other weight appears.

| Weight | Use |
|---|---|
| 700 | headings, names, `strong` |
| 500 | labels, buttons, tabs, figures, times, the stops on the route |
| 400 | body text, code |

One scale of seven sizes. No other size appears.

| Token | Size | Use |
|---|---|---|
| `--t-7` | 64 px | the home headline |
| `--t-6` | 40 px | a page title; the home headline on a phone; a figure in the readout |
| `--t-5` | 30 px | a section head, a figure |
| `--t-4` | 20 px | a lede, the title of a row |
| `--t-3` | 16 px | body |
| `--t-2` | 14 px | secondary text, code |
| `--t-1` | 12 px | a label, a time, a tag |

The rules, each with its reason:

- **One family for headings and body.** Hierarchy comes from size and weight, not from a
  change of face, so the page reads as one voice.
- **Three weights, 400, 500 and 700.** Each step is plain to see; a fourth (600 or 800) sits
  too close to its neighbour to mean anything. Code stays at 400 even
  inside a bold line, because Roboto Mono is served in 400 only and a browser would fake the
  bold.
- **One scale of seven sizes,** as before: every size on a page is one of them.
- **Body is 16 px on a line height of 1.6, in lines of at most `--measure`, 32 em.** A line
  of 45 to 75 characters is easy to follow back to its start. Measured on 2026-11-30 in
  headless Chrome on the guide's own paragraphs: Roboto averages 0.432 em a character, so
  32 em holds about 74; the old 38 em held 88, and the full 760 px column 110. A phone's
  column holds about 50. The measure is in em, so a lede at 20 px keeps the same count.
- **Figures and times use `tabular-nums`,** so a changing number does not move its
  neighbours and a column of figures lines up.
- **Mono only where code needs it.** Code, commands and token names need their exact
  characters and their columns. A label, a time or a figure does not, so they are Roboto.
- **A chip of inline code stays on one line.** A flag cut from its dashes at a line end reads
  as two things, and the chip's box would be cut open. So a chip is short: the longest on the
  site is 279 px wide, measured 2026-12-03, and a phone's column is 328 px at 360 px.
  `e2e/tests/look.spec.js` fails when one runs out of its column; a longer piece of code goes
  in a command block, which scrolls.
- **A label is Roboto 500, upper case, tracked out by 0.08 em, at `--t-1`.** Capitals at
  12 px need the space to read; a tag in mixed case opens out by 0.02 em.
- **Tracking follows size.** Body is set as drawn. Headings close up a little: −0.01 em,
  −0.02 em for a page title, −0.025 em for the home headline, where Roboto's spacing,
  drawn for text, reads loose.
- **Contrast stays WCAG AA.** Every text pair in § *Contrast* is 4.5 to 1 or more, the bar
  for text of any size or weight, so a change of size or weight cannot take a pair out of AA.
- **The big screen keeps the same scale and grows it:** its root size is `--screen-type`,
  from 16 px to 22 px with the width of the screen, so a row is readable from the back of
  a room. Its intro has its own root size, `--intro-type`, which follows the screen's width
  and height (18.24 px at 1920 x 1080), so the same layout fits a 1280 x 720 projector.

## Space

One scale of eight steps. Every margin, padding and gap is one of them, or a sum of them.

| Token | `--s-1` | `--s-2` | `--s-3` | `--s-4` | `--s-5` | `--s-6` | `--s-7` | `--s-8` |
|---|---|---|---|---|---|---|---|---|
| px | 4 | 8 | 12 | 16 | 24 | 32 | 48 | 72 |

Corners are `--r-1` (4 px) for boxes, `--r-2` (10 px) for the readout, `--r-3` (20 px) for a card
on the big screen, and round for a stop. The big screen's cards lift off `--stage` with
`--shadow-card`; its one action button (Next) with `--shadow-action`. A `--stripe` (6 px) of the
four accents, blue, red, yellow, green in equal quarters, runs along the big screen's top. Strokes are `--b-1`, `--b-2` and `--b-3`. The sizes of the parts (a stop, the route
line, the text column, the readout beside it) are tokens too.

## Layout

- **Guide, laptop and wider:** a text column of at most 760 px, and "Is my car answering?"
  beside it, staying in view. Attendees check it often, so it is on every page.
- **Guide, under 1100 px:** one column. The readout follows the text.
- **Phone (390 px):** the top bar is two rows, the name with "More", then the route
  across the full width.
  In the agenda's table of starts a head keeps to two lines, "Start 2" over "on now":
  its words stay together, set at 0.02 em. The table does not scroll sideways at 360 or
  390 px; `e2e/tests/look.spec.js` holds both, with a start on and with none on.
- **Big screen:** the map, and a board of `--side` width on the right: the game's name,
  three figures, the leaderboard, the guide's address.

- **The style page** is laid out as a step's page: the text column, and a sample of the car
  readout beside it. A part is shown at the width the guide draws it.

## Parts

A page is made from the parts below and from nothing else. Each is drawn on the style page,
in the guide's own markup; `workshop.css` styles them.

| Part | Class | Use |
|---|---|---|
| Eyebrow, page title, lede | `.eyebrow`, `h1`, `.lede` | the head of every page |
| Section head | `h2`, or `.sec-head` with a `.sub` line | a ruled head; one line of explanation |
| The head of a step | `.step-head`, `.rstop`, `.meta`, `.tag` | the stop, its place and time, a tag a service |
| Button, quiet link | `.btn`, `.quiet` | one button a view, for the next thing to do |
| Link, glossary word, inline code | `a`, `a.term`, `code` | in running text; a chip of inline code stays whole on one line |
| Callout | `.note` with `.info`, `.tip`, `.warn`, `.stop` or `.planned` | a titled aside; the edge takes the colour |
| Command, output | `.code`, `.code.out`, `.copy` | a command on the panel, what it prints on a sunk ground |
| Tabs | `.tabs`, `.tab`, `.panel` | two ways to do one thing |
| Tasks | `.tasks` | what makes a step done |
| A fix | `details.fix` | a problem and its answer, folded |
| A mark of the board | `.mark`, `.mark.over`, `.mark.hosted` | the lock, the leaf, the over-the-ceiling mark and the hosted mark, as the big screen draws them; a fill, always beside its words |
| Table | `.table` around a `table` | rows of facts |
| Figures | `.readout` | the session in numbers |
| The car readout | `.check`, `.game`, `.verdict`, `.nums` | "Is my car answering?", on the panel |
| The route | `.strip`, `.starts`, `.line`, `.map`, `.rules` | the top bar, the agenda, the street grid, the key |
| More | `.more` | the other pages, folded into the top bar under 1100 px |
| A drawing | `.fig`, `.fig-wide`, `.fig-phone`, `.turn` | a diagram as inline SVG, in the route's lines and rings: boxes in ink, a marker in one of the four, words in the three inks; a second drawing for the phone when the first is too wide; a sequence beside its numbered steps |
| Look-up cards, glossary | `.refs`, `dl.terms` | the pages off the route; four cards across, two under 1100 px, one on a phone |
| Previous and next, footer | `.pn`, `.foot` | the end of a page |

`TestStylePageShowsEveryPart` fails when `workshop.css` styles a class the style page does not
draw, or `tokens.css` holds a colour, a size, a space, a corner or a stroke the style page does
not name. What the style page leaves out is listed in that test, each with its reason.

Not on the style page: the parts that only the join page, the phone view and the big screen have
(a form field, the taxi's card, the leaderboard, the map's own controls). They take the same
tokens, from `join.css`, `watch.css` and the big screen's own style block; look at the pages.

## The game's name, and no city

The name on the guide and the big screen comes from one setting: the referee's `-game`
flag, or `RUSH_GAME`. `infra/deploy-referee.sh` requires `GAME` and passes it on.

```sh
GAME="Belgrade Rush" JOIN_CODE=<the room's code> infra/deploy-referee.sh
RUSH_GAME="Belgrade Rush" ./run.sh
```

No page, stylesheet or script spells out a name or a city (`TestNoCityInTheSite`). The big
screen opens its map on the game's own landmarks, wherever they are. The street grid on the
home page is invented.

## The mark and the icon

The game's picture is a pair, made for the project and covered by its MIT licence. The full picture (a white taxi with a yellow TAXI
sign on a blue cloud, a sparkle and a road) gives the 192 px icon and the 180 px touch icon (on
white). The simple one (the taxi's front on a flat blue cloud, thick outlines) gives 16, 32 and
48 px and `favicon.ico` (32 px). The icons are in `cmd/referee/web/icons/`, cropped square. Every
page names them in its head. The referee gives them a day's cache. The big screen shows a mark
beside the game's name: the full picture at 80 px on the intro, the simple one at 40 px in the
panel. On the intro, 96 px would push the QR code under its 400 px floor; at 80 px it is 407 px.
In the panel it costs no board row (8 shown whole at 1920x1080). The guide keeps its line-and-dots
glyph.

## What this look avoids

Named so they do not creep back in.

- A sidebar of links down the left, as on a documentation site.
- A four-colour stripe across the top of a guide page, and blue for the active item. The big
  screen's thin `--stripe` is the one place the four accents run in a line.
- Text set in one of the four colours.
- Cards with drop shadows, glass and blur, gradient or blob art.
- Pills on everything, and round number badges in pastel tints.
- Emoji and stock icons. The drawn route, its line samples and the drawings made of them are the
  only pictures.
- A city: no skyline, street name or landmark is part of the look.
- A taxi theme: no checker, no meter, no yellow-and-black. The game is about taxis; the
  look is about the route.

## Checklist

For a change to a page. The first five are held by `go test ./cmd/referee/`.

- [ ] Every colour, type size, margin, padding and gap comes from `tokens.css`
      (`TestStylesTakeTheirValuesFromTokens`).
- [ ] Every pair of text and ground is in `TestContrastIsAA`, and passes in both themes.
- [ ] No name and no city in a page, a stylesheet or a script (`TestNoCityInTheSite`).
- [ ] Nothing is loaded from a font host (`TestPagesLoadNothingFromAFontHost`).
- [ ] A new part of the guide, or a new token, is on the style page
      (`TestStylePageShowsEveryPart`); a new colour is in § *Colour* (`TestStyleGuideGivesEveryColour`).
- [ ] No text in one of the four colours; a colour that means something is also in words.
- [ ] Seen at 390, 1440 and 1920 px, with the device in light and in dark: every page stays light.
- [ ] Reachable by keyboard, with the blue focus ring visible on every stop and button.
