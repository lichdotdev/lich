# lich: design language

How the native window looks and behaves. The tokens live in `ui/theme.go`, the components in `ui/`, and
`ui-gallery` shows every one of them. When this file and the code disagree, the code is a holdout to migrate,
unless a line here says the code is the exception.

Read it before drawing a new screen or changing an old one. A pattern the maintainer corrected in review
belongs here, in the same PR as the fix, so the next screen starts right.

Foundations win over a screen's own section: a section that still gives another radius, row height or edge is
a holdout too, corrected in the PR that redraws that screen.

## The one idea: open surfaces, not boxes

Elements are defined by space, hover and islands, not by enclosure.

- **Rows, not cards.** A list item is one line with no border and no fill of its own. Hover and selection
  paint it; at rest it paints nothing. A list has no box around it either: only the active row has a fill.
- **Panels are islands.** The window's regions (sidebar, rail, stage, dock, the Git and extension panels,
  Settings, Pulls, and the sidebar's and dock's peeks) are rounded surfaces floating on `Canvas`, separated by the `gutter`
  (6px, `cmd/lich-native/main.go`) instead of a rule between them, the stage and the dock running down to the
  window's foot as the sidebar does. The sidebar and the dock are resized from the gutter between them and the
  stage, all of its width (`ui.ResizeHandle.LayoutGap`), which shows only the resize cursor and paints nothing. An island has no outline: its fill on
  `Canvas` is its edge, at `RadiusXL`; a theme whose island and canvas are too close to tell apart gets a 1px line instead (`th.IslandEdge`). `th.Island` draws one: the `Sidebar` fill, the clip to its corners and that
  line; a screen only places it. The rail's entry swaps the stage for a screen.
  Pulls, Settings, the Marketplace and Services stand as two islands, list and content, a gutter apart and with no
  header across both; Usage is an island a block (see Usage), and any other screen is one island (see Full
  screens). A layout's
  panes, and a panel beside the stage (the browser, the dock, a channel's rail and Work panel), are islands of their own. A layout has no stage island: each of its panes is an island of its
  own on `Canvas`, a gutter apart, running to the stage's edges (`layoutPanes`). The top bar and the app rail sit on the
  canvas itself, unboxed: a project tab is a pill a gutter clear of the islands, `Card` when active (with a
  `Border` hairline where the theme's `Card` blends into the canvas, `th.Blends`), the foreground at 4% on hover, and `Accent` with a `Border` hairline on `ui.ElevationLow` while dragged. It takes hover and clicks on the pill alone. Adjacent tabs stand
  5px apart (`tabGap`); where the pinned tabs end the gap widens by `tabGroupMargin`, space and no rule. Close
  controls hide while any tab is being dragged. A project on a server wears its host in front of the name
  (see Remote servers), and its width comes on top of `tabWidthMax`, so its name keeps the room a local one's has.
  The footer is a line on the foot of each session's island (see below).
- **Floating surfaces stand on an elevation; islands stay flat.** What floats over the window (a tooltip, a menu,
  a panel, a toast, a dialog) stands on `ui.ElevationLow`, `ElevationMid` or `ElevationHigh` with the 1px ring
  `th.FloatEdge`, and grows in from where it was called (see Elevation and Motion).
- **Parts are set apart by space, never a rule, except a menu's groups.** A screen's header and its body, a list's
  groups, a title bar's groups (`CaptionDivider`), a panel's foot, two comments, two settings rows: each stands
  apart by the gap between them. The window keeps three lines: a floating surface's edge, an input's edge, since
  a field needs one to read as editable, and the line between a menu's groups; the code editor's gutter
  rule is the line inside a view (see The editor). An edge of
  a field or a floating surface is `ui.InsetBorder`, which extensions draw with too.
- **Group labels and heads count in the states' tones.** A group's title is sentence case, `TextXS`, semibold and
  muted (`th.SectionHeading`, the size and gray of the composer panels' `panelHeading`; a panel's Running); what it counts follows it, each part in its state's tone and
  " · " between them (the bell's "1 waiting · 3 done", a zoomed pane's
  "· 1 waiting"), muted when no part carries a state.
- **State is the glyph.** A check, a dot, a switch, a spinner or a lock says it; a word joins the glyph only
  where it adds something the glyph cannot (an error, an exit code, a custom path, restarting). The word stays
  as the glyph's semantic label (`labeledGlyph`), so a screen reader still reads it.
- **Badges are text and glyph**, never a filled pill or an edged one (`th.Pill` draws no edge): a pull request is
  its forge's logo, its state's glyph and `#N` (`!N` on GitLab), with Lucide's `link` before `#N` when the person
  linked it by hand (`prbadge.go`), a diff is `+a -d` in the tones.
- **State is fill, not chrome.** Selection uses a flat fill without a side bar or shadow. Project tabs are the
  exception: the active tab uses `Card`, and only a dragged one adds a 1px `Border` hairline; other selections
  use flat `Accent`.
- **Keys stand where they act.** A button a key presses wears its cap: `ButtonStyle.Keys` leads the text,
  `ButtonStyle.AlsoKeys` follows it for a second key (Esc on a permission's one-time reject). A list's row under
  the cursor carries `↵` at its end (`toolsPick`). No line of the screen spells the keys out as a legend.
  The browser's Select and Draw bar is the exception: two three-key caps outweighed the tools they name, so its
  buttons show the icon and the name only.
- **Actions stand on one line at the right.** The action that resolves the state is filled and stands last; the
  rest lead it, Cancel first. What removes or cannot be undone is `VariantDestructive`. A floating surface
  closes from a ghost `SizeIconXS` × at its top right. Two exceptions keep their order: a permission's buttons
  stand in the provider's order, the suggestion filled wherever it falls (see The chat view), and the editor's
  disk banner keeps Reload secondary under the view's one `Primary` (see The editor).
- **What does not fit the line goes to the tooltip.** A row carries what you scan for; the rest (path,
  model, the tool a turn runs, how long) is one hover away, never a second line.

Inside an island, a change that adds a border, a rule, a pill, a second line or a nested surface is probably wrong. Reach for spacing,
a hover state or the tooltip first. The folder tray is the one nested surface, and the reason is written
under it; the bar of comments to send at a panel's foot is the other, set apart from the code it lies under.

## Foundations

### Units

- Every length is `ui.Space(n)`, Tailwind's spacing scale (`Space(2)` is `p-2`, 8dp), at one of the steps
  Spacing lists. A `unit.Dp` literal is for a measure that is not a space (a 1px border, a ring's radius, a
  glyph's size), named in a constant.
- Text sizes are `ui.Text2XS` (10.5), `ui.TextXS` (12), `ui.TextSM` (14) and `ui.TextBase` (16). A size off
  the scale is a named `unit.Sp` constant beside the screen that uses it (`pullsTitleSize`),
  declared once: a second constant of the same value for the same role is a bug.
- Radius is `ui.RadiusSM` (4), `ui.RadiusMD` (6), `ui.RadiusLG` (8) and `ui.RadiusXL` (12). Islands, floating
  panels, dialogs, the composer's box and the person's message are `RadiusXL`; rows, buttons, fields, the
  segmented control's track and the folder tray are `RadiusLG`; a chip, a segment inside its track and a menu's
  row are `RadiusMD`. A menu is 10, between the two, named in a constant.
- A rounded box inside another, nearer its edge than the outer radius, is concentric: its radius is the outer
  radius minus the space between them. The composer's Send is the model: `Space(2)` from the edge of a
  `RadiusXL` box, so it is `RadiusSM`; a list's rows `Space(1)` inside a `RadiusXL` panel are `RadiusLG`, and a
  segment `Space(0.5)` inside its `RadiusLG` track is `RadiusMD`. The same radius on both draws a band that
  thickens at the corner. Once the space reaches the outer radius the corners stop reading together, and the
  inner box keeps its own role's radius. A radius that fits neither is the bug to fix, not a new constant.
- A list row is 28 tall, in the sidebar, a screen's list, a table and a floating list alike (the composer's
  `/`, `@` and `#`, the palette, Pulls, Usage). A menu's row is 26. A row that holds a control keeps the
  control's room (a provider's row with its switch is 36), and a form's field is 32. A bot's and a channel's row
  in the sidebar is 48, two lines, its picture 36; a bot's face in a channel's lists (New channel, Add member)
  is 24, where a face at 28 or over touches the next one, on its rail 36 and over its messages 48.
- A screen's geometry lives in one `var` block at the top of its file, each value named and, when it comes
  from a mockup or a Tailwind class, saying which. Never a bare number inside a layout.

### Spacing

One scale for every gap, margin and padding: **2, 4, 6, 8, 12, 16, 24** (`Space(0.5)`, `1`, `1.5`, `2`, `3`,
`4`, `6`). A space is picked by its role below, never by eye, and the same role is the same number on every
screen. A value off the scale (5, 10, 14, 18, 20) is a bug to fix, not a constant to name. Two measures are
kept off it, each inside one primitive and nowhere else: the 10 between a control's edge and its text, and
the menu row's 26.

| Role | Space |
| --- | --- |
| between islands, and from the islands to the window's edge (`gutter`) | 6 |
| from an island's edge to what it holds: a list's rows, a header's controls, a strip | 8 |
| from an island's edge to a body that is not a list: prose, a form, cards, a chart | 16 |
| a list row's padding, left and right | 8 |
| inside a row: mark to text, text to meta, meta to the end column | 8 |
| between two rows of a list | 0 |
| in a channel, between two balloons of a group; between two groups | 4; 16 |
| over a group's label, and between two groups with none | 12 |
| under a group's label; a label's left and right are the row's | 4; 8 |
| a screen's header: left, right, top and bottom | 16, 8, 8, 8 |
| between controls on a line: buttons, a field and a button | 8 |
| between icon buttons of one group; between ghost chips | 4; 2 |
| inside a control: edge to text, edge to a leading icon, icon to text | 10, 8, 6 |
| a segmented control's track around its segments | 2 |
| a floating panel or a menu around its rows | 4 |
| a dialog's padding; between its title, body and actions | 24; 16 |
| a toast's padding; a card's padding; between two cards | 12; 12; 12 |
| a form: label to field, between two fields, between two sections | 6, 12, 24 |
| a line of meta: glyph to text, between two items | 4, 12 |
| stacked lines of one item: a title over its detail | 2 |

- **Text lands on one line down a screen.** The header's title is 16 from the island's edge because a row's
  mark is: 8 to the row, 8 of padding. A group's label, a notice in an empty list and a body of prose start on
  that same 16. A screen whose title and rows start on different lines is the bug.
- **Boxes land on one line too.** A header's last button, a row's fill and a strip's field all end 8 from the
  island's edge, so the active row's fill and the button above it share an edge.
- **A control's height sets its vertical padding**, never the other way round: a button is 24, 28 or 32 tall
  and its content is centered in it. A top or bottom padding written on a control is a bug.
- **A row's columns are fixed.** A mark's column is as wide as the widest mark the list shows (an icon's 14,
  a face's 18), each mark centered in it, so text starts on one line whatever the mark. A column at the
  row's end (a time, a count) has a fixed width and its text ends on its right.
- **The composer's box** holds its text 12 from the left and top and its tools 8 from the right and bottom;
  the line under it, with the folder and the branch, stands 6 below and starts on the text's 12.
- A list row in the code is `th.NavRow` at `ui.RowHeight` and `rowInset`, and a screen that builds a row by
  hand from an inset and a flex is rewritten onto it. A screen's `var` block names what is its own (a
  column's width, a pane's ceiling), never a copy of a space this table gives.

### Color

Never a hex or OKLCH value in a widget: always a `Theme` token. Themes are JSON (`docs/themes.md`).

Two colors are literals on purpose, each named in a constant that says why: the browser notes' tag and halo sit on the website and keep one
look on every page (`browser_notes_view.go`), and Windows' close button hovers in the system's red
(`caption.go`). A page's icon on its browser tab is the site's own picture, in the site's colors
(`browser_icon.go`). A fourth needs the same kind of reason.

| Token | Role |
| --- | --- |
| `Canvas` | the ground the islands float on |
| `Background` | the well: code, a diff, a log set inside an island or a raised surface |
| `Sidebar`, `Card`, `Popover` | islands and raised parts: sidebar, dock, a code or log island and a thread's card on Pulls, menus, dialogs |
| `Accent` | hover and selection fill |
| `MutedForeground` | secondary text, icons at rest, paths, meta, the tree's links and neutral rings |
| `Border` | panels, dividers and a floating surface's edge |
| `Input` | the edge of a field, a checkbox and a select, and the wash of an unchecked switch |
| `Primary` | the one high-emphasis button of a view |
| `Foreground` | primary text |

The default dark scheme, the one the mockups are drawn in. A role with no token is worked out from the
theme's own colors, `th.Soft`, `th.Dim`, `th.Faint`, `th.Raised`, `th.Lifted` and `th.Strong`, never a literal and never a
new required token: a theme somebody published keeps loading. `canvas` is the one new token, and optional:
a theme without it gets its canvas from its background.

| Role | Value |
| --- | --- |
| the canvas | `#08080a` |
| an island | `#141414` |
| raised on an island, and a floating surface: a segmented control's track, a search field, a menu, a panel, the composer's box | `#1b1b1b` |
| the active row, the active segment, hover at 60% | `#262626` |
| an edge | `#2a2a2a` |
| the edge of a field, a checkbox and a select (`Input`) | Foreground at 20%, translucent, in dark and light alike: `#484848` on a dialog. A field's own fill washes by half as much, which is raised |
| a well: code, a diff, a web page | `#101010` |
| text | `#fafafa` for a title and the active row, `#d4d4d4` for body |
| muted | `#a3a3a3`, then `#8a8a8a` (`th.Dim`) for meta, a count and a time; `#525252` (`th.Faint`) only for what is not read: decoration, a disabled control |
| primary | `#f4f4f5` under `#0a0a0a` |
| pass, wait, destructive | `#4ade80`, `#f59e0b`, `#f87171` |

Primary is white, and white is rare: the sidebar's New, the composer's Send, the Welcome's Continue and a
permission's Allow. Every other button is a gray or a ghost.

The light scheme is the dark one turned over, role by role, with the same measures: the islands are the
lightest surface and the canvas the gray between them.

| Role | Light value |
| --- | --- |
| the canvas | `#f0f0f1` |
| an island, and a floating surface (menu, dialog, palette, toast, tooltip) | `#ffffff`, the floating one with a `#dcdcdf` edge (`th.FloatEdge`) and its shadow |
| raised: a card, a tray | `#f4f4f5` |
| the active row, hover at 60% | `#e2e2e5` |
| an edge | `#dcdcdf` |
| a well: code, a diff; inside a card, where that is lost, `#ffffff` with the `#dcdcdf` edge (`th.CardWell`) | `#f6f6f7` |
| text | `#0a0a0a`, `#262626` for a row at rest |
| muted | `#525252`, then `#6b6b6b` (`th.Dim`), `th.Faint` derived toward the island |
| primary | `#18181b` under `#fafafa` |
| pass, wait, destructive | `#16a34a`, `#d97706`, `#dc2626` for dots and icons |

A switch that is off has its knob in `MutedForeground`, on every screen; on, it is `PrimaryForeground`, and a
locked one is the same switch faded to half.

**Text reads at 4.5:1** on the surface it stands on, in dark and light alike, and a glyph that carries meaning at
3:1. Only decoration and a disabled control go lower, so no text is `th.Faint`. `th.Dim` is measured against
`th.Surface` as `th.Soft` is: on the active row it is `th.On(fill).Dim()`. A published theme's own tokens stay as its
author wrote them: where its `MutedForeground` reads under 4.5:1, `Dim` stops at it.

As text a light theme's pass, wait and destructive are `th.Ink`, deepened until they read at 4.5:1 on the
active row; `th.Text` applies it by itself. Godemirror's light diff tints are kept at 70%.

A filled button's gray is Foreground over the surface it stands on (`th.Over`), the same in dark and light:

| Button | Fill | On a dark dialog |
| --- | --- | --- |
| `VariantDefault` (`th.Strong`), its text Foreground semibold | 20%, less where the label needs it | `#484848` |
| `VariantDefault` disabled, its text `th.Faint`, moved toward Foreground where it would read under 2.47:1 on the fill | 10% | `#313131` |
| `VariantSecondary`, `VariantOutline` (`th.Lifted`) | 8% | `#2d2d2d` |
| a ghost under the pointer (`th.Raised`) | 3% | `#222222` |

A published theme whose Foreground reads under 4.5:1 on 20% gets the strongest fill it reads on, down to
12% and no further, so Default still stands apart from Lifted. A Secondary's label, and a ghost's under the
pointer, are `th.Soft` measured against the button's own fill.

Raised stays at 3%: the composer, a tray, a card.

A translucent token goes through `th.Over` before it is painted, and a widget that paints a background
hands its children `th.On(background)`. Gio blends in linear light; `Over` composites the way a browser
does. A tint that must read on a known surface is an opaque `ui.MixOKLab(surface, tone, weight)`.

`th.Over` of a transparent color is the surface itself, opaque. A row at rest that paints `th.Over(layer)`
covers whatever it sits on, a folder's tray included: paint the translucent layer, or nothing, unless the
fill is meant to hide what is under it.

Interaction fills: rest transparent, hover `Alpha(Accent, 0.6)` (`hoverFill`), active or selected `Accent`.
A card painted a color mixes it into the accent: `tintRest` 0.10 at rest, `tintHover` 0.22, `tintActive`
0.38 (`cardcolor.go`).

### Semantic color

The only chromatic color besides a card's own paint and the history graph's lanes. It encodes state and never
decorates. A lane's color (`th.GraphLanes`, one set per scheme, not a theme token) carries which branch a line is,
which the eye cannot follow through a crossing in one gray: use it for that graph and nothing else. `ToneMerged`
is one color per scheme too, not a theme token, and so are `ToneNote` and `ToneImportant`.

| Token | Meaning |
| --- | --- |
| `TonePass` | done, passed, added lines |
| `ToneWait` | waiting on the user, running, outdated |
| `Destructive` | destructive action, failure, removed lines |
| `ToneMerged` | a merged pull request |
| `ToneNote`, `ToneImportant` | a Markdown note and important alert, and nothing else |

Added and removed lines in a code excerpt tint their row with `MixOKLab(Background, tone, 0.12)` and color
their text with the tone itself.

### Typography

- **Onest** for all interface text, **the system monospace** for code, paths, diffs, counts and dense meta.
- Body is `TextSM`, meta and paths `TextXS`, a group's title `TextXS` semibold muted, in sentence case; headings
  named per screen.
- Markdown prose is 15sp: larger than interface body text for sustained reading, while leaving more room for
  long descriptions than `TextBase`. A line of it stands its size times 1.5 under the last (22.5 for 15sp, the
  composer's leading), a person's message at `TextSM` 21, a heading 1.25 and a code block 1.3. The leading is set
  from the cell's largest span size (`LineHeight`), never left to styledtext, which scales the glyph's ascent
  plus descent instead and put lines about 2.25 times the size apart, the extra all under each line, so a
  message's bubble sat lower in its box than it should.
- In Markdown a heading stands `Space(6)` under what is over it and `Space(2)` over what it opens (a document's
  look keeps its own), list items `Space(1)` apart at every level, a nested list included, their text on a column
  24 past an ordered marker and 16 past a bullet. Struck text (`~~`) is muted behind a 1px line.
- Inline code is 13 (`smallSize`) in mono on the prose's baseline, on a `RadiusSM` ground with 4 of room on either
  side of the text: a width, never a count of spaces, which a mono font turns into twice that. A path's mark
  stands inside the ground, 4 before the path.
- A table has no box: a hairline in `Border` between its rows, rows at least `Space(8)` tall, columns
  `Space(6)` apart and aligned as the delimiter row says, the header in medium, muted, at 13.
- In Markdown a blockquote is `MutedForeground` text `Space(4)` behind a `Space(1)` bar in `Border`, and a code
  block sits across the body on the inline code's fill, `RadiusLG`, `Space(3)` padding, its text at `TextSM`
  (`ui/markdown`). A block whose fence names a language never wraps: it scrolls sideways under a thin bar in its
  own room below the last line, taking the horizontal wheel only, so a vertical one goes on scrolling the
  conversation. One with no language wraps.
  A block whose fence names a language the code views know is highlighted with their palette (`ui.Theme.Code`),
  so it reads as the editor does; one with no language, or one they leave plain, stays in prose's code color.
  Its copy button is a ghost `SizeIconXS` one (Lucide `copy`, a check for 1.5s after a click) shown only while the
  pointer is over the block, as a message's copy is, with no tooltip; it stands on the first line inside the
  right padding, and the code wraps, or scrolls, short of it, so nothing moves when it shows.
  A block past 20 lines (`codeShown`, the chat's edit diff count) shows those, cut under the last one's glyphs,
  and a muted `TextXS` "Show N more lines" under the panel that opens it at once, no animation, as a shell
  command's output does, and turns into "Show less". A `diff` or `patch` fence tints its added and removed rows
  across the panel with `MixOKLab(fill, tone, 0.12)` and colors their text with the tone; header and `@@` lines
  are `MutedForeground`.
- A GitHub alert (`> [!NOTE]`, `[!TIP]`, `[!IMPORTANT]`, `[!WARNING]`, `[!CAUTION]`) is a blockquote whose bar
  takes its tone (`ToneNote`, `TonePass`, `ToneImportant`, `ToneWait`, `Destructive`), headed by its Lucide icon
  (`info`, `lightbulb`, `message-square-warning`, `triangle-alert`, `octagon-alert`) and its name in `TextSM`
  semibold, both in the tone, `Space(0.5)` over the text. The text is prose's color, not a quote's muted one:
  an alert is meant to be read. These are GitHub's five colors, kept as GitHub draws them so an alert reads
  the same here as on the agent's pull request.
- Markdown text is selectable, across the paragraphs, headings, list items and code blocks of one message: a drag
  past 3dp selects by character, a double click (its presses within 6dp of each other) a word, a triple click the
  whole block, a drag after either goes on by word or by block, Shift+click extends to the click, and the text
  cursor shows over it. Inside one table cell a drag selects its characters; from one cell to another it takes the
  rectangle of whole cells between them, so a drag down a column takes that column alone, and one that leaves the
  table takes its rows whole. Ctrl+C puts a tab between the cells of a row, a comment's quote a bar. The selection fills each rune's glyph box, not the line's leading, in the code views'
  `Theme.Code.Selection` composited on the surface, under the glyphs. A plain click opens a link or a file's name,
  with Ctrl too; a press that becomes a drag selects instead. Ctrl+C copies what is read (no room around inline
  code or before a mark, no `~~`; a file's name or an address drawn shortened as it was written), Escape or a press
  anywhere else lets go, and the composer keeps the keyboard.
- Text a person reads goes through `i18n.T`; nothing literal (see the `lich-i18n` skill).
- Text from the outside world (a diff hunk, a PR body, a commit message) is cleaned before it is shaped:
  tabs become four spaces, because the fonts have no glyph for a tab and draw a missing-glyph box.
- A name too long for its row is cut with an ellipsis. Nothing leaves the row to make room for it: the
  sidebar's minimum width (`sidebarMinRem`) is the lever.

### Icons

Lucide through `icons.Lucide`, at `Space(3.5)` or `Space(4)`; `Space(3)` (12) inside dense meta and rows.
Provider marks and file-type logos have their own sets in `ui/icons`. lich's own marks are pixel art
(`icons.Lich`, `ui/icons/lich/`): 14×14 PNGs, black on clear with 1px strokes, tinted like a Lucide glyph and
scaled by whole blocks only, so a fractional screen scale draws them a step smaller, centered, never smeared.
A new one is drawn on the same grid and stroke. An icon centered in a box of odd
leftover goes through `ui.CenteredIcon`, at a fractional offset, or it lands half a pixel off.

### Elevation

A surface that floats over the window stands on a shadow, `ui.Elevation` (`ui/shadow.go`), by how high it stands,
and wears a 1px edge over it (`th.FloatEdge`, composed over the popover: `Border` on a light theme, Foreground at 7% on a dark one): a shadow is lost on a light theme, the edge is not. A floating panel
is the raised fill at `RadiusXL`; a list inside it stands `Space(1)` from its edge. Islands are not floating
surfaces: they stay flat, with no edge at all.

| Elevation | Surfaces |
| --- | --- |
| `ElevationLow` | tooltips, the dragged tab, a layout's drop label, the Latest pill, the browser's notes bar |
| `ElevationMid` | menus, dropdown panels and popovers, a channel's dragged face, the composer's panels and lists, toasts, the terminal's drop hint, the peeks while they float, the card in hand, a note's popover and the notes tray, the theme trial bar, the tour |
| `ElevationHigh` | dialogs, the browser's JS dialog included |

A layout's drop label stands on its ground with no ring; the dragged tab keeps the `Border` hairline it wears at
rest, and a peek takes the floating edge while it floats. `Elevation.Reach` is how far under its box a shadow
falls: the toast stack stands `ElevationMid.Reach()` above the footer, so a toast's shadow never darkens it.

Each elevation has a dark and a light set of shadows, picked by the theme's `Background` (OKLab lightness past
0.6 reads as light): the light set is a third as dark, so a surface reads as high on either ground. An extension
draws by the same rules: its `separator` and `railHairline` leave space, no rule (`extrender`).

### Wells, fields and tabs

- **A well** holds what is not interface: code, a diff, a web page. It is darker than its island,
  `RadiusLG`, with no edge, and it is the only thing darker than the island on a screen.
- **A session's terminal** is no well: its island, a lone session's or a layout's pane, is filled whole with the
  theme's terminal background, the header and the footer on it. The text stands 16 from both of the island's
  sides, on the header's mark (`terminalInset`).
  What stands on it keeps the theme's own colors where its text reads at 4.5:1 or more on that ground, and only
  the muted text is deepened toward `Foreground`, as far as it must to read at 4.5:1 too; where a theme pairs a
  light terminal with a dark interface, or the reverse, it takes the bundled palette that reads there
  (`Theme.Grounded`). The tooltips, menus and popovers opened from it float on their own surface in the
  interface's own colors (`Theme.Floating`). The color is the terminal's only while the island
  shows the terminal: a session drawn as a chat, header and all, stands on the interface's. A terminal ground too close to the window's
  canvas gives the island the interface's `Border` line.
- **A field** is the island's fill with the 1px `Border` edge, `RadiusLG`: the edge is what says it is
  editable. A search field that only filters a list is the raised fill with no edge, 28 tall.
- **Tabs are the segmented control**, the one the stage's GUI and TUI switch is: 28 tall, a raised `RadiusLG` track
  with no edge,
  `Space(0.5)` around segments of `RadiusMD`, the active one on the active fill with `Foreground` text, the
  others muted, a count after the name in mono. A screen's tabs, a panel's and the palette's are all this one;
  no underline and no pill of another shape.
- **A picker** is a ghost chip, `RadiusMD`, its value in `TextXS` and a chevron (the composer's model and mode
  chips). Its menu opens below the chip, clear of it, never over it.
- **An alert dot** on a rail icon or a tab says something there needs the person: `Destructive` for a failure,
  `ToneWait` for an update or a wait, 8px with a 2px ring in the ground's color. On the rail it is 6px with no ring,
  its centre 8 right of and 8 above the glyph's, clear of it.
- **Toasts belong to the window, never to the composer**: they stand in its bottom-right corner on every screen, on
  a floating panel. Their buttons stand on a row under the text, taking another row when one is full.

- **A scrollbar** (`ui/scrollbar.go`) shows only while there is something to scroll. Its thumb is never shorter than
  `Space(6)`, or than three quarters of a track too short for that, and at least three times as long as it is wide,
  so it never reads as a dot.
- **A channel's talk and its message field share their edges**, scrolling or not: its bar is the thin one, which lies
  in the column's margin and takes no lane from it.

## Controls

### Buttons

`th.Button` with a variant and a size; never a hand-drawn clickable for something that is a button.

| Size | Height | Use |
| --- | --- | --- |
| `SizeSM` / `SizeIconSM` | 28 | **the default for actions on a screen**, in `TextXS`: headers, thread and comment actions, dialogs; a button with no size set is this one. A list row's height, so a button beside a row lines up with it |
| `SizeMD` / `SizeIcon` | 32 | a form's main row, beside a 32px field |
| `SizeXS` / `SizeIconXS` | 24 | inline inside dense rows (a file row, a binary preview, a folder header's `⋯`), and the × that closes a floating surface |
| `SizeLG` | 40 | rare; a lone call to action |

Buttons side by side share one size. A row that mixes 24px and 28px buttons is a bug, and every frame a `lich-native` test draws fails on one (`mixedButtonRows`).

Variants: `VariantPrimary` is the white one, and only the four Color names wear it (New, Send, the Welcome's
Continue, a permission's Allow). `VariantDefault`, a strong gray, is for the one action a view exists for,
`VariantSecondary`, the lifted fill, for the next most likely, for an empty screen's button and for the
Welcome's per-agent ones, `VariantRaised`, a barely raised fill, `VariantOutline` for an action that should stand out from ghost ones, `VariantGhost` for
the rest, `VariantDestructive` for what removes or cannot be undone, or `VariantDestructiveGhost`, red words
filled only on hover and ringed with the keyboard on it, where it stands on a floating surface beside quieter ones
(the page notes' Clear and Delete). A disabled button says why in a tooltip. A button
whose action is still running is `Busy`: the kit's spinner in its icon's place, no click, and its neighbours
disabled until it ends (the /plugin panel's Update).

Buttons do not move when pressed; only their color changes.

Every button that opens a menu or a panel wears a `chevron-down` after its label (`ButtonStyle.TrailingIcon`),
`Space(3)`, `th.Dim` on a ghost, outline or secondary one, `Space(2)` from the button's end. Never before the label: a label too long for the button is cut before it.
Two go without it, as drawn: a pull request's Merge and the Git header's branch.

Anything that answers a click shows the hand (`ui.Clickable`, `ui.Bool` and `ui.Enum` do it by themselves, a hand-drawn click area calls `ui.HandCursor`); editable text shows the text cursor; a disabled control keeps the arrow.

In the browser's drawing toolbar, the shape picker uses the outline variant so
the current tool reads as a button that can switch tools.

### The keyboard's focus

- **Every button shows it**, whatever its variant, with one ring: 1.5px, outside the button and 1.5 clear of its
  edge, concentric with its radius. `#7a7a7a` in dark, `#8a8a8a` in light. It takes no room: nothing moves when it
  appears, and it is drawn deferred, over what holds the button, so no list or bar cuts it. A segmented control's
  option, a tab, a chip and a toggle wear the same one; a switch and a checkbox keep a field's own.
- **Only the keyboard draws it**, on one control at a time. A click leaves no ring and clears the one that is up.
- **It reads at 3:1** on the surface around the button; where it would not (a light active row, a published theme) it
  moves toward `Foreground` until it does.
- Fields and lists keep the focus they have: a field its edge, a list the arrows walk its row's fill, the chat's
  composer neither (see The chat view).
- The focused control is scrolled into view and nothing floating covers it.

### What goes where

- **The action a state calls for is a button, in reach.** When something is wrong and lich can hand it to an
  agent (Resolve conflicts, Fix checks), the button sits in the header beside the main actions, not in an
  overflow menu.
- **The `⋯` menu holds the routine and the rare**: Approve, Refresh, Open on GitHub. Never the action the
  current state calls for.
- **A row's actions are its menu.** A list row has no buttons of its own at rest. Its menu opens two ways,
  the right click and a `⋯` that shows in the row's corner under the pointer, and both hold the same
  entries. Opening something in a group (a session in a folder or a checkout) is the menu's first entry,
  never a `+` on the row.
- **A row that cannot act here stays, dead, with its reason as its note.** A `MenuEntry` that is `Disabled` carries
  the reason in `Shortcut`, muted at the row's end ("not on a server", `hereOnly`), so a missing action never reads
  as an oversight and a person is not left guessing why a row did nothing. A button that cannot act is disabled
  with the reason in its tooltip.
- A menu's groups stand apart by a line (`MenuSeparator`): 1px, 4 over and under it and 8 from the rows' ends,
  `#333333` on the default dark popover and the floating edge on a light one, both derived from the theme. A line
  that would open, end or double takes no room, so a group with nothing to offer goes with its line.
- A menu's rows are `th.Soft` with muted glyphs, `AccentForeground` on the lit one.
- **A menu's main action is a raised row** (`MenuEntry.Variant` `VariantSecondary`), only New session here: 32
  tall, filled and edged, medium weight in `Foreground`, never white, 4 from its neighbours, its menu 224 wide at
  least. It wears the mark of the agent a click opens (`MenuEntry.Mark`) before its chevron; with no default
  agent, or in a folder over several checkouts, it has none and the click opens its submenu.
- A session's menu runs open (Browser, Open in, pull request), conversation (Fork, Continue in, Schedule prompt,
  Make it a bot, Copy reply command), organize (Rename, Pin, Color, Move to folder, Take out of the layout),
  close. Continue leads a card stopped mid-turn, with no line before New session here.
- The pull request is one row: Link pull request… while the branch has none, else Pull request with its number,
  a click opening it and the submenu holding link and unlink.
- A submenu stands `menuSubGap` (4px) off its parent's edge, level with the row that opens it, and never
  over the parent. At the window's edge it flips to the parent's other side, the same gap away.
- **A choice with a default is one row, its alternatives its submenu.** New's Session and New session here open
  the default agent on a click or Enter; hover or the right arrow lists the others (`MenuEntry.OnClick` on a
  `MenuSubTrigger`). One alternative is a plain row. Never a row per provider in a menu that also lists other kinds.
- **A popup never covers its anchor** (`popupPlace.box`, `popupPlace.limit`, base-ui's flip with its
  `--available-height`). A menu, a dropdown panel or a tooltip takes its preferred side when it fits whole,
  the opposite when that fits, else whichever has the more room; one that fits on neither is cut to that
  room along the side's axis (its height above or below, its width beside), never shifted over the anchor,
  and its content scrolls inside: a menu's rows with the wheel and the keyboard's highlight, a panel's content
  in the scroll area the kit gives it. A panel's content is laid out with the height it may take as its
  maximum (`DropdownPanelStyle.MaxHeight` caps it lower), so a panel with a fixed part, as the model panel's
  search and effort, keeps it and scrolls the rest itself. `Above()` makes a panel prefer the room over its
  trigger; `Beside()` opens it off the trigger's right, their bottoms level, for a trigger on the rail.
- **An open menu or dropdown panel holds the keyboard.** What is under it, a terminal or a composer, leaves the
  focus alone while `Root.MenuOpen` says so, so Escape closes the popup wherever its trigger stands.
- **Escape closes only what is on top.** A widget in a panel that answers Escape takes it first, then the panel,
  then the dialog the panel is in (which needs its `Root` for that).
- **A held Escape closes one thing.** From the press a menu, panel, dialog or anything of a chat's takes until
  the release, the repeats are taken too (`OverlayCount.TakeHeldEscape`), so none reaches what was under it. A
  new Escape reader over a chat calls `OverlayCount.Took` with the event it read.

### Pickers, steppers and add rows

- **A select** is `th.SelectTrigger`: a 36px field with its edge, the value, an optional lead (a provider's mark,
  a profile's avatar) and the chevron, opening on `Popover` with the current choice checked. A new select uses
  it rather than drawing its own; the theme's trigger, with its miniature, is the one still drawn apart.
- **A stepper** is minus, the reading and plus as ghost buttons in one bordered track, the segmented control's,
  so it stands as tall as one beside it (`settings_stepper.go`). The reading is the reset to the default; there
  is no Reset button.
- **A slider** is `th.Slider` (`ui/slider.go`): a 4px track filled in `MutedForeground` up to a 14px
  `Foreground` thumb, 160px wide, its value read beside it in a fixed 44px column so the row does not shift
  while it moves. A drag shows at once and is stored when let go.
- **An add row** (New profile, Import theme, Add service) is a ghost `SizeSM` button with a plus, at the list's
  left under its last row, never a dashed card or an outline button across the column.

### Key caps, dialogs and empty screens

- **A key cap** (`th.KeyCap`) is the whole chord on one cap ("Ctrl+1", Enter reading ↵): mono `Text2XS` muted on
  the lifted fill, `RadiusSM`, 16 tall, no border. Inside a filled button it takes a wash of the button's ink,
  and on `VariantPrimary`, `VariantDefault` and `VariantSecondary` its letters are the button's text
  color, not faded; in a ghost button it is the standalone cap.
- **Keyboard shortcuts** scrolls its lines with the bar in an 8 margin past the keys (`scrolled`), never on them.
- **A dialog** (`th.Dialog`) is 448 or 576 wide (`DialogWidthMD`, `DialogWidthXL`), no width of its own, over the
  one scrim. Title `TextSM` semibold, description `TextXS` muted `Space(1)` under it, `Space(4)` before the body
  and the actions. A field's label is `th.Label` (`TextXS` medium), `Space(1.5)` over its field, two fields
  `Space(3)` apart. Dismissing is `VariantGhost`, whatever the other button is. A body that may outgrow a low
  window scrolls (`DialogStyle.Scroll`): the title and the actions stay, the panel keeps `Space(4)` from the
  window's edges and the bar stands past the body's right edge, never on it.
- **An empty screen** (`th.EmptyState`) is a 20 icon in the faintest gray, the title `TextSM` semibold, one muted
  `TextXS` line and a `VariantSecondary` button, centred, `Space(3)`, `Space(1.5)` and `Space(4)` apart.

### The command palette

640 wide, an island's radius, over the dialog scrim. The field is 44 tall with no box, a rule under it; its glyph
stands in the rows' 18 mark column, so the query and every title start on one line. Under the rule the segmented
control, then groups headed by `th.SectionHeading` and `th.NavRow` rows at `ui.RowHeight` (44 for a closed session
with a snippet): the title in `Soft`, `Foreground` on the cursor, the path in mono `Dim`, the trailing note in
`TinyTextSize` mono, and on the cursor's row what Enter does and ↵. No match is one muted line where the first row
would start. Rows stand 8 from both edges of the panel; the list reaches the right edge and its thin bar lies
in that 8, over no row.

### Tooltips

`th.Tooltip`, a floating surface of radius 10 with no arrow, in a few words: what an icon-only control does, or why a control is disabled. What a row left
off its line (a session's path, model and turn; a checkout's branch in full, path, base and pull request)
is the card variant, `th.TooltipCard`, on the row's right side.

## Screens

### Full screens

Settings, the Marketplace, Services, Pull requests, Usage and an extension's own screen take the whole window under the
top bar, from the app rail to its right edge, with no sessions sidebar (`full_screen.go`). Sessions, Bots and Esc
leave them, and the sidebar comes back as it was left: open or collapsed, its width, scroll, folds and selection. The
project tabs start at the island's left edge, over the screen; where the window's own buttons sit on the left
(macOS), they stay clear of those first. Changes keeps the sidebar, since it belongs to a session. A dropped
server's cover takes Pulls' place with the sidebar beside it, as over the sessions.

- **The sidebar slides out under the rail and back**, as when it is collapsed, and the tabs ride the stage's
  edge with it. The stage takes its new width at once and slides, so a terminal is never resized to a
  width in between. Nothing of a sliding sidebar takes the pointer or a key, and nothing brings a collapsed one
  out over a full screen.
- **A shortcut on the session where it stands does nothing** there, and is not in the palette: rename, close,
  pin, the pane's zoom, unsplit and rotate, the sidebar and dock toggles. It would act on what nobody sees. What
  leads to a session (a card, pane or terminal shortcut, Search in files, a split, a notification, the palette, a
  guide) brings the sidebar back with it.
- **No dock and no extension panel** under a full screen; both return as they were.
- **An extension's screen has an island only where lich draws it:** starting and stopped. A live surface, and its
  last tree dimmed through a restart, sit on the canvas and draw their own islands. The project's tab stays lit
  over it, as over the others, and a click on it goes back to the sessions.
- **Width goes to columns, not to stretched rows.** The Marketplace's rows take a second column when it fits; a
  Settings form keeps its 760 cap.

### The picture screen

A picture or a file card of a chat opens a full screen, not a dialog (`picture_screen.go`, `picture_stage.go`), the
same for an agent's chat, a bot's and a channel. The rail lights nothing over it. ×, Esc, Sessions and Bots go back
to the conversation where it was, and it closes on its own when what it stands over changes (the session or channel
goes away).

- **Header:** `ScreenHeader` with no title; the name in `TextSM` semibold 12 from the island's edge, its path the
  tooltip, never over half the line; 8 after it the facts in `TextXS` muted (dimensions, format, size; a file with
  no picture has its type and size). At the end: the count, the percentage, Copy, Open in default app and × as ghost
  `SizeIconSM` buttons with 14 icons, `Space(1)` apart. A file with no picture has × alone.
- **The well** is `Background`, `RadiusLG`, 8 from the island's sides. The picture stands centred between the room
  the arrows take (`Space(14)` each side, there for one alone too) and `Space(4)` above and below, on the checker
  so a transparent one reads.
- **Size:** fitted to that room, never past its own size, but for one whose longest side is under `Space(48)`,
  scaled up by the smallest whole factor that reaches it, nearest pixel.
- **Zoom** (`picture_zoom.go`): the wheel with Ctrl (Command on macOS) zooms any picture from fitted to 800% (or
  fitted, where that is more), the point under the pointer standing still; off the picture, its nearest point does.
  1.25 a notch, a small delta a small step, stopping at fitted and at 100% when it would cross them or come within 2% of them. Mod with +
  (or =) and − zooms around the centre, Mod+0 fits. Up to 200% pixels are drawn smoothed, past it nearest, and a
  tiny picture that opens enlarged is nearest as it opens. A click on the picture
  does nothing. The percentage goes back to fitted, and from fitted to 100% where that is another size; else it is
  plain text. Another picture opens fitted; a resize keeps fitted, else the scale and the centre.
- **Past its room** the picture has the whole well, to its four edges and clipped to its radius, with the arrows
  over it: centred on an axis it fits, and on one it does not, dragged under the grab cursor or scrolled by the
  wheel to its far edges. A zoom past the preview's pixels reads the whole file, once.
- **Sharp under 100%** (`picture_sharp.go`): drawn with fewer pixels than the file has, the picture is the file
  reduced to exactly the drawn size (Catmull-Rom), off the frame, once that size holds still for 150 ms; the
  preview stands there until it lands, never a blank. The GPU's own reduction softens small text.
- **Arrows, small pictures and the count** go through the pictures of the same message, one per file, in reading
  order, and are not there for one alone. Left and Right do it too, round from the ends. A picture still loading
  keeps its place, blank; one that cannot be read leaves all three. The arrows are secondary `SizeIcon` buttons
  `Space(3)` from the well's sides. A small picture is `Space(10)` high at its own aspect, between `Space(3)` and
  `Space(30)` wide, `Space(1)` inside its ring (2dp `Foreground` on the one shown), 8 over and under the row.
- **A file with no picture** is its icon at `Space(12)`, "No preview for this file" and a secondary Open in default
  app, centred on the well. A file the OS has a picture of shows that picture, with Open and × alone.
- **Open in default app** is off for a file on a server, with the hint that says so. Copy puts the picture on this
  computer's clipboard, a check for a moment once it lands.

### The screen header

Settings, Usage, Services, Pull requests and Changes open with one line, `th.ScreenHeader`:
28 tall (`ui.ScreenHeaderHeight`), 8 from the island's top and 8 over the body. The title is `TextSM`
semibold, 16 from the island's edge, what belongs to it (a count) 8 after it, the actions at the right ending
8 from the edge. Pull requests has no title, its filter field starts the line, and neither has Changes, whose way
back to the session does. The title does not scroll with
the body. No screen the rail opens has a close ×: Sessions and Bots leave each, and Esc leaves Usage, Services, the
Marketplace, Settings and an extension's screen once no field, dialog, menu or extension shortcut takes it.
The Marketplace's title heads its own column. A detail page inside Settings (a provider, a skill, a provider's subagents) has no header, its way back and
name lead it. The dock's, a pane's, the browser's and the sidebar's headers are not this one.

### The island's edge

Every island keeps its content `Space(2)` (8px) from its rounded edge, on all four sides: the sidebar
(`sidebar.go`, `UniformInset(Space(2))`), the Settings nav (`settings_nav.go`) and the Pulls header strip
(`pullsToolbarPad`). Controls and rows sit flush on that edge, box first: the sidebar's New button,
the Settings search field, a nav row, the Pulls filter, back button and tree toggle all start at 8px, and their
hover fill spans the 8px edge to edge.

Every list row is padded `Space(2)` (8px, `rowInset`; `navRowPadX` is the same), so
the window's lists read on one grid, the sidebar's tree's:

- **The node column** starts at 16px from the island's edge and is 18px wide: a tree row's ring sits in it,
  and so does a list row's leading icon, a Pulls row's state included, centred in a box of the ring's width
  (`inNodeColumn`), its centre at 25px with the ring's.
- **The label** follows the column `Space(2)` after it, at 42px, in a sidebar row.
- **A row with no icon** (a search hit) starts its text in the node column, at 16px.

A screen body follows its rows: the Pulls body sits at 14px (`pullsPadX`), where its rows start.

Rows of a text list stand `Space(0.5)` to `Space(1.5)` apart, groups of rows `Space(2)`; tree rows stand
flush (see the sidebar).

In the dock the bar stands in the 8px margin between the content and the island's edge: it never covers anything and
never pushes the content in. Outside the dock, a scrolling list lays its bar over the rows (`material.Overlay`), never
beside them: a bar that takes its own width pushes the rows' right edge in, and their hover lands farther from the
right edge than the left.
A chat's tool panel (`chatTools.scrolled`) has a margin of its own as the dock does, its popover's 4px padding,
and its bar stands there. Two exceptions end their rows in facts a bar over them hides, so while their rows
overflow the bar takes its own column (`material.Occupy`): a channel's thread (`channelsIsland`), whose messages end in their time at the right, and the rail's
⋯ menu, whose rows end in a dot or a chevron.

The geometry is shared; the look is not. Every screen lays out on the island's edge, its rows' padding and
the sidebar's hover shape, and keeps what makes it itself: the Settings pane its reading column, the Pulls list
its columns. Its rows and a `PanelRow` light rounded, as the sidebar's do. Matching a screen to the sidebar means its
spacing, never its decoration.

### The backdrop

A session's island wears a field of dots behind its content (`backdrop.go`): long bands that flow from an
ember in the island's bottom-right corner toward the far corner, dithered by Bayer 8x8 on a lattice of 3dp
cells with 2dp dots. The dots are the theme's `Primary`, going toward white at the field's brightest, so each
theme's field wears the color of its own buttons. The ember sits in the corner so the bands run along the
edges and leave the middle, where the text is, calm.

- **No list and no small text reads over the dots.** A list, or anything at `TextSM` and under, that stands on
  the field takes an opaque card of its own (`th.Popover` with a `th.Border` edge); a title or a button on it has
  the field hushed behind it (`hush`).
- **Where.** The stage island of a session, each pane of a layout, Home, the start screen of a project with no session and the screen with no project open, and the stage
  editor. The dock, Settings, Pulls, a service's console and a browser page have none. A terminal paints no
  ground of its own (`Snapshot.Bare`): the island is filled with the terminal's background and the dots show
  between its cells.
- **How much.** A session's field eases out from the top of its island with no visible edge, faint by 55%
  and gone by 65% (`backdropFade`): the field brightens toward the ember, so a fade that waits to start
  reads as a cut. It shows at the backdrop's Strength, `backdropOpacity` (0.25) until the user sets it; the
  editor's holds still at the same opacity. A chat
  with nothing in it shows the whole field at full strength, its middle calm (`centreFloor` of it around the
  start screen's block) and lulled to `lineFloor` round the line under the composer; it folds back to the band
  as the start screen fades.
- **Picture.** The user's own PNG, JPEG or GIF dithered on the same lattice (`backdrop_picture*.go`): every
  dot is lit and the dither picks its colour, each channel in 16 levels above the ground, so dark parts fall to
  the ground rather than to black dots. Theme and Custom dither in one ink going toward white instead. It eases
  out as the field does, or covers the whole pane; a GIF plays its frames when the field would move (When it
  moves below) and holds its frame otherwise, while Settings' preview always plays. It
  keeps its Strength on a chat's start screen too, where Grain goes full: a bright picture would bury the text.
- **Its settings.** Backdrop is a select (None, Grain, Picture). Grain adds only its Strength; Picture opens a
  card under the row: the dithered preview across the card, 260px tall and nothing else in it, the picture's
  name with Change… and Remove, then its rows grouped under Dots and Glow, and a ghost Reset that keeps the
  picture. With no picture yet the card is a dashed empty state with one button.
- **When it moves.** A session's field moves while its agent works (a chat's own turn; a terminal's status that
  spins the card) or its user types, and holds still `backdropAwake` (10s) after; a chat's start screen moves
  it for as long as it shows. A still field asks for no frame, and starting again it goes on from where it
  stopped. It takes a step every 66ms by itself; while a status corner or the chat's snake glides (a frame every
  30ms) or anything else loops (`Theme.Loop`, 42ms) it steps on their frames, up to one late, and asks for none
  of its own: each frame redraws the whole window.
- **The start screen's mark.** lich's logo, still, at half size, drawn in the field's own dots in the
  `Primary`'s tones: the bands lift its dots and drop some where they thin, so the mark keeps its shape and
  moves with the field. The question over the composer is 17sp semibold, 36dp above it.
- **What sits on it.** Text on the field reads in the foreground, not muted: a session's header names the
  provider in the name's ink and the name in semibold, and the line under the start screen's composer (the
  project, the branch and its line counts, no separator) is the foreground at 14sp. A control over it takes a
  ground of its own (the GUI | TUI selector). The composer's edge leans to `Primary`, its fill stays near the
  theme's ground.

### Header and strips

A screen's header and every strip under it (a toolbar, a file list's top bar) sit on the island's 8px edge.
The first control's box, not its glyph, sits on that edge, so an icon button's glyph lands at its own
padding inside it.

Each header line is a flex row: what the screen is about on the left, flexing; its actions on the right,
`Rigid`, separated by `ui.Gap(2)`. When the actions and the title no longer fit on one line, the actions take
their own line above the title rather than squeezing it.

Space closes the header off from the body, never a rule.

### The dock's tabs

The dock's tabs (Code, Artifacts, Bot and an extension's surfaces) stand at the left of its header, on the line of
its actions, `Space(0.5)` apart. **They are the one exception to the segmented control:** icons with no track, and
only the tab on screen spells out its name, on an `Accent` fill at `RadiusLG`, 28px tall: its icon, its name in
`TextXS` medium, and what it holds, the count muted in `TextXS`. The others are icon-only `BarIconButton`s with
their name in a tooltip, and one that holds something (Artifacts with files) wears a 5px `Foreground` dot on its
icon, never a count. In a narrow dock the count goes first and then the name is cut; the dock is never narrower
than its actions, the icons and 96px of the open tab. No line under the header repeats what the tab says.

A tab with nothing to show says why in one muted line where its first row would start (`dockEmpty`). Loading and a
search with no match stay a `Notice` there too.

### The dock's Artifacts

The list (`dock_artifacts.go`): `This session` over the session's own files, then each other open session of the
project under its provider mark and name, both lines in `Text2XS` semibold muted on the rows' text edge. The list's
scrollbar stands in the 8dp margin at its right, never on a row, and an open Markdown or image keeps its own in the
same place, past the well. A row is `ui.RowHeight`: the kind's glyph, the name in `TextXS` with its unread dot, the age in
mono `Text2XS` faint, ending on the rows' text edge; under the pointer ⋯ takes its place.

A click opens the file **in the dock**, over the list (`dock_artifact_view.go`). The header keeps the file tree's
button, then `Artifacts ›`, which goes back, and the file's name with its place ("3 of 4"), which drops the list;
at the right attach to prompt, open outside (the stage's editor for Markdown, its browser for the rest), collapse
and full screen. The place in the list goes before the name is cut, and a name that still does not fit turns the
crumb into a ‹. Markdown is rendered and an image shown in a well (`Surface`, `RadiusLG`, `Space(2)` in from the island), what is read in it `Space(2)` further, on the rows' text
column; any other file is a page of the session's browser with no tabs or bar. A link to another site swaps the
name for a back arrow and the address, which is no field. A page taken to the stage leaves the dock on the list, and
so does another session: the browser is never drawn twice, at two sizes. A browser with a window of its own
(headed) is never drawn in the dock.

### Review's file header and the comments to send

Each file of a diff is a well of its own (`codeWell`), a `Space(2)` from the next, the same on Changes and on a
pull request. Its header, on top inside the well, is its chevron, its file icon, its name in semibold, its folder
muted, what became of the file and its `DiffStat`, a zero left out, and it stays in sight while the file's lines
scroll (`layoutSticky`). The paperclip and discard show only while the pointer is on the header, which takes the
row's hover fill, before the `DiffStat`, so nothing there at rest moves. What the state asks for stays: a
conflict's "In conflict" in words alone and Resolve, a Markdown file's preview. Where "In conflict" would cut the file's name it
is its glyph alone, the words in the tooltip; Resolve stays whole. On the Pulls screen the paperclip stays too.

A diff's row is 20 tall (`diffLineHeight`) with one line number, the old one on a removed line and the new one on
the rest, then `+` or `-`. A changed row is one color from the number to the end, with no bar at its left and no
hover of its chunk (`changesCode`); the words that changed are tinted only when under half of the line changed. A
file git reports in conflict draws its markers' block in the conflict's amber. The bar of the diff's list stands in
the margin right of the cards, never on them.

A comment for the session on a diff is written in the box the Pulls screen writes in, under its lines, where it is going
said under the text. Until the batch is sent it stays under its last line with "Not sent yet". The batch is one bar
at the panel's foot (`commentBatch`), on the commit card's `Card` at `RadiusLG`, `Space(2)` off the edges and off
the diff over it: a chevron and the count,
then Clear and Send, the panel's `Primary`. A click on the count unfolds the comments and the note about the whole
change over the bar (`ui.Collapse`), so Send never moves. A comment is one line, its pencil and × only under the
pointer. While they outgrow their room the scrollbar stands in the bar's own padding, never on a comment.

### The Code tab's tree

One tree (`ui/filetree`, `Rows.Layout`), its rows `Space(6)` (24) at `RadiusLG`, `Space(2)` from the island's
sides, in the interface face at `TextXS`: the chevron, the glyph and the name `Space(2)` apart, a level
`Space(4)`. A folder's name is medium in `th.Soft`, a file's muted until the pointer or the open file lights the row
in `Accent`. A name longer than the column is cut before what stands at the right and tells its path on a tooltip:
the tree never scrolls sideways.

A changed file's name takes its git state's color and, at the right, the lines it added and deleted
(`DiffStat`, a zero left out), with no letter:

| State | Token |
|---|---|
| modified | `ToneWait` |
| untracked, added, renamed | `TonePass` |
| conflict | `Destructive`, and a `!` after the counts |

A folder takes the color of the most urgent file inside it (conflict, then modified, then the rest) and a
`Space(1.5)` dot at the right, with no counts. A deleted file and an ignored one get nothing: the tree lists only
what is on disk and not ignored. The state comes from the git status store (`DiffStats.Changes`), never from a
read of the tree's own.

In the dock the tree keeps an 8dp margin at its right and along its bottom, whether it scrolls or not, and the
scrollbar stands in it; the search's lists stand theirs in the same right margin, never over a row.

### The Code tab's search

Out of sight at rest: a magnifier `IconAction` in the header's actions, before collapse and full screen and only
on this tab, wears the `Accent` fill while the bar is open. A click on it, or the search hotkey, unfolds the bar
(`ui.Collapse`, 200ms) over the tree and gives its field the keyboard. The field is borderless, `Space(7)` (28),
`Space(2)` from the island's sides and from what stands under it. Escape empties it and, once it is empty, folds
the bar.

With nothing typed the tree shows. A query shows one of two lists behind a segmented control (`th.Tabs`), each
tab its name and its count in mono `Text2XS` in `th.Dim`: **Files** and **Text**. A count not read yet is a dash.
Files opens; when no name matches and the text does, the switch goes to Text by itself, once per query and never
after the person picked a tab. With nothing in either, one muted line stands where the first row would and there is
no switch.

- **Files.** Every file whose name matches, rows of 24: the glyph, the name with the query marked, then its folder
  in `th.Dim`. Names that start with the query come first, then names that hold it, then folders that hold it.
- **Text.** Each file is its name on the island, a row of 28 (chevron, glyph, name in semibold, folder, count),
  centred in the row, and right under it its lines in a well (`Background`, `RadiusLG`, `Space(1)` above and under them), `Space(2)` between two
  files and `Space(1)` under a folded one. A line is 22: its number right-aligned in a `Space(7)` column,
  `Space(3)`, the text in mono `TextXS` muted, the match on the `ToneWait` mark in the full ink. The lit line
  takes `Accent` and the full ink. A line shows from its start; only when the match would fall off the end is it
  cut at a word before it, or mid-word. The match is never cut short or left unmarked: it and the closing … fit,
  or the line starts further on, and a match wider than the column shows its start, marked. A click on a name folds its file, and the button at the right of the
  switch folds or opens them all, the ones still to load too. While a file's lines scroll, its name stays at the
  top. The list runs to the end: the next 500 lines load as the scroll nears it. A page that fails says why at
  the foot, the count and the lines held staying; scrolling to the end again asks once more.

Up and Down move the lit row while the field keeps the keyboard, and Enter opens it, a line on its number. Opening
keeps the search, both lists' places and the lit row, and an open search stays with its checkout.

### The session's foot

The footer is a line on the foot of the session's island, with no ground of its own: the left side the footer
editor arranges at the left, the right side at the right (`footer_balloons.go`). An item is a header's 28
(`footItemHeight`), 8 from the island's sides and foot, so its mark stands on the header's 16. Each side is one
line: the right one is measured first, the left takes what is left, and an item that does not fit is left out
with the ones after it, never wrapped onto a second line nor squeezed: `fit` measures each with no limit.

The footer never covers the agent's prompt. A terminal over it gives up a band at its foot (`balloonBand`, 44,
the line and the 8px edge above and below it), the mirror of the header's, so the PTY has fewer rows; the grid
only loses whole rows. The band follows the session's kind, not the agent live in its PTY, so the grid is
resized once, not each time an agent starts or ends. In a layout each terminal's pane keeps a footer and a band
of its own, whichever pane has the focus, so moving the focus resizes no pane. The focused pane's is the
footer of the session it follows; another pane's tells what its own checkout does, its items take no click,
light up on no hover, carry no tooltip and have no context menu, and a press on the pane focuses it. The line
under another pane's composer is inert the same way.

A plain terminal (a `shell` session), a service's console and Home carry no footer and no band: the terminal
takes the island's full height. A session drawn as a chat carries none either: its footer stands in the
composer (see The chat view), and the chat takes the band back. Settings, Pulls and an
extension's screen cover the stage and carry none either. A project with no session keeps
the changes item alone, on a patch of the island's fill: no attach and no branch, whatever the saved layout
holds, since the start screen's line names the branch and takes the click into Changes.

The footer's items are the readings of the session under it and the ways into the screens it opens: by
default attach and the changes on the left, the branch and the context on the right (the branch followed by what
it has to push and pull, "↑2 ↓1" in muted mono, each count left out at zero and the name cut first, in the
footer and the chat's crumbs alike); the model, the cost and
the hands-on time wait in the editor's pool. A fact another place already shows is no item: the pull request
is the card's chip, the project the tab, the plan's usage the sidebar's account row.

An extension's panel rises from the stage's foot over the band: while it is up the footer is not drawn and the
terminal takes the band back, in the one resize the panel's slide already makes. Changes takes the stage whole and
resizes nothing under it.

### The context tooltip

The context ring's tooltip is one component for the balloon and the chat's composer (`footer_context.go`): a
card with "Context" at the left and the share used at the right in medium, the continuous bar every gauge is
(`GaugeBar`; `SweepBar` is its form for work with no share to tell) filled in `Foreground` up to 70%, `ToneWait` up to 90% and `Destructive` past it, then
lines of a muted label at the left and its value at the right: Tokens (compact, "585.7K", the window muted after
it), Model window only when the limit named beside Tokens is not it, Cache with its hit rate and Session cost, each only when the report has it. Numbers are
compact with the locale's decimal mark. When the share is over the limit the provider compacts at rather than the
window, Tokens names that limit in the window's place, in the same muted ink ("59.6K · compacts at 512K"), and
Model window stays the real one; only Antigravity in a terminal reports it. The limit never goes on Model window's
line, where it cuts the longer labels, and gets no line of its own. There is no line for compactions: lich keeps
no count of them.

### The usage menu

The account row at the sidebar's foot is where the plan's usage lives; the footer has no plan item. It follows the
active card's provider (the default one for a terminal or no card) and shows while that provider has logins to
switch between or a plan reading for the account its new sessions spend, so one login, and a provider with no
profiles at all, keep it (`sidebar_account.go`). On a server's project it follows the tab like the rest of the
footer: the plan it reads is the login on that server, taken through the server's own backend, there is no profile
to pick (the profiles are this computer's), and a limit reset is spent there. The row is the provider's glyph, the profile's avatar and name (the
provider's name with no profiles), the five-hour readout in mono at the right ("5h 28%", "wk Locked" when a locked
window outranks it) in the readout's tone, and the chevrons. It opens a panel on a click (`DropdownPanel`, rising
above the row, scrolling when the window is short); hovering it draws nothing. The top of the panel is the usage of
the shown profile's account, in blocks (`usage_tip.go`) built from the context tooltip's pieces
(`tipHead`, `tipRow`, `contextBarColor`, `GaugeBar`). Under the plan's name ("Claude Code · Max 5x"),
a block per window, in the order session, weekly, then a model's own cap: the window's name (lich's own for a window
it names, with its length: "Session · 5h") at the left and the share spent at the right in medium, the bar in the
same tones as the context's (70%, 90%), then muted `Resets in 4h 12m` and, only when the pace so far empties a
weekly window before it resets, `Runs out in 1d 9h` in `ToneWait`. A locked window reads "Locked" with its bar and
the provider's reason in `Destructive`. After the windows, `Extra usage` with the amount against the cap at the right
("$12.50 of $50.00", "$141.57 · no limit") and a bar only when there is a cap, then a `Reset credits` line like a
context row ("1 available") for Codex, each only when the account has them. Amounts follow the locale (`money.go`):
its separators, the symbol before or after, the sign outside the symbol, the ISO code where there is no symbol. The
account's email sits under the plan's name. The chosen login carries no usage note in the list below: its blocks are above.

Claude Code's limit resets are a `Resets` block of their own: its title with "N left" (every reset of every live
grant) at the right, and a line per grant. The line is its name at the left ("Full" when it clears the weekly window,
the model's name for a model's own cap, the provider's text otherwise), "×2" and a muted "until Dec 10" (the month in
the interface language) at the right, and a `Use` button, a ghost `SizeXS` one (no outline or fill at rest), when the grant can be spent now. A
grant that cannot (paused, or not usable) is muted whole and has no button; with no live grant the block is not drawn.
Use never spends on the first click: it replaces its row, in place and never in a dialog, with the question ("Use one
Full reset?"), a muted line saying what it clears ("Clears the session and weekly limits.") and, at the right,
`Cancel` (outline) and `Use` (`Destructive`: a reset does not come back). Cancel gives the row back; Use sends the
spend, and the answer comes as a toast and an immediate re-read of the usage. While one is out every Use is disabled.
The panel closing drops a confirmation left open.

With logins to switch between, space under the usage, then what the footer's menu always held: the logins to switch to, each with its avatar
and its five-hour usage and the chosen one checked, "Use Global" while the project sets its own, and the other
providers' logins, each provider a group label (its glyph and its name) over its rows: the submenu of the old menu, opened in
place. Choosing a row runs it and closes the panel. A provider with no per-profile reading (anything but Claude Code
and Codex) on a profile other than Personal, the machine's own login, shows a single muted line in place of the usage,
saying usage is not measured per profile; while the first
reading is in flight there is no usage section at all, rather than one that says nothing. The rail's profile button
keeps the old menu.

### The chat view

A session whose view is chat draws its conversation in place of the terminal, on the same island and in a
layout's pane alike (`chat_view.go`, `chat_items.go`). The composer's box takes the pane's width less `Space(6)`
each side, up to 960px (`chatPadX`, `chatBoxMax`): wide enough for a long line of code, and no wider than a
paragraph can be read in. The conversation is a column exactly as wide, so the messages, their cards and the
box share one left and one right edge; what stands inside a box or a card (the composer's text, the line under
it, a card's rows) starts `Space(3)` (12) in. Its rows are `Space(3)` apart.
The answer starts max(32, 1.8×B) under the person's message and its time (`chatAnswerGapMin`,
`chatAnswerGapLines`), and the next turn max(48, 2.8×B) under the last row (`chatTurnGapMin`,
`chatTurnGapLines`), in the person's message or the day line over it, B the prose size: at the default size 32
and 48, and both grow with the text. Each gap belongs to one row, so two never stack. Rounds are told apart by
that space alone, never by a rule. Every row starts on the column's left edge, with the text: a fold's chevron comes
after its words, but a run of calls' line leads with its chevron (`Space(3.5)`, `Space(2)` before its words, which
stand on its calls' column), and a row that leads with a glyph puts the glyph there.
A conversation shorter than the view rests on the composer, its newest message at the bottom and the older
ones above, and a new one comes in under them and pushes them up, as in a messaging app; one taller than the
view stays pinned to its end while items arrive, until the person scrolls up. The list ends `Space(6)`
(24px, `chatComposerGap`) above the composer's box in both cases, so the last message and its time never touch it.
The list's scrollbar shows only while the rows outgrow the view: a message sent into a conversation that fits
draws none while it grows in, because the room above the rows is measured in the frame that draws them.
A message that starts a turn (the agent idle, not a `!` command, `/new` or `/resume`) in a conversation taller
than the view rises to `chatSendPeek` (100dp) under the view's top, the end of what came before showing over it
(`chat_anchor.go`): the list keeps scroll room past its last row, drawn as nothing, that the answer fills, and
once the answer fills it the list follows its end as before. The room enters with the send's 220ms run.
Scrolling up gives it up for the rest of the turn; a message taller than the view shows from its end; a
conversation that still fits rests on the composer; a message queued or steered leaves the view alone. The room
never makes the Latest pill show.

- **The person's message** is a balloon in `Accent` against the column's right edge, at most 70% of it:
  `RadiusXL` on
  all four corners, `Space(3)`×`Space(2)` inside. It breaks "rows, not cards" on purpose: a turn starts where a message does, and the eye finds it by the
  box faster than by a rule. Its text is Markdown as the agent's is, at `TextSM` (the renderer's sp scaled
  down), every line the person broke kept broken.
- **The agent's text** is Markdown at the prose size (`ui/markdown`). A link is `Theme.Link` with no underline,
  behind a 13px mark, GitHub's or a globe, ours: no site is asked for an icon. The mark of a link, a file or a
  #number stands 4px before the name in any interface font (`fitMarks`). A bare address drops `https://` and
  `www.`, cut in the middle past 48 characters and never inside its host (`links.go`); its tooltip holds it whole,
  and a link whose text is another address than its target keeps showing where it goes. Only http(s) opens. In
  the chat and a channel, a bare GitHub issue or pull request address of another repository than the checkout's
  reads `owner/repo #N`, whole in the tooltip. A
  path in code that the checkout's listing holds, from the checkout or as the tail of a file the way a terminal's
  path:line is found, reads as a file: its type's icon and its name in medium in the text's own font, no ground,
  the `:42` muted, its folders in the tooltip, a parent folder kept only when two files of one answer share a
  name; a folder reads as its path. A path it does not hold stays code, mono behind the file's mark. The pointer on
  a link or a file fills it in the code's ground and takes the hand; a click opens a file in the stage editor at its
  line, a picture on the picture screen, a folder unfolded in the dock's Code tab (`chat_paths.go`). Its right
  click is its own menu (`chat_link_menu.go`): Open, Show in Code and Copy path, the whole path as the checkout's
  machine reads it; or Open in browser and Copy link. Both open under the line
  of the name pressed, above it where there is no room, and the name stays lit while the menu is open.
  Anything else in code is plain. A `#number` in prose, yours or the agent's, that names an issue
  or a pull request of the checkout's repository is drawn as the Pulls screen draws its state (`chat_refs.go`):
  the state's glyph in the room before it, the glyph and the number in medium in the state's tone, green open,
  muted draft or not planned, merged purple for a merged pull request and a done issue, destructive for a closed
  pull request. No ground, no pill. The pointer resting on it shows a tooltip card with the state, the age, the
  title and the author; A click opens its page. One the repository does not know, in code, in a
  link or mid-word (`C#1`) stays text. An answer has no header: who wrote it is the
  foot's (see A message's time); the provider's avatar marks no row of the chat: no answer, call or notice of lich's. Two kinds of row are excepted: the harness's own notes about its background work (see A harness's background note) and what another session sent this one (see A message from another session). A thought is a muted fold, closed, with the
  sparkles before its label.
- **A finished turn** (`chat_turn_fold.go`) is what the person said, its answer and the files it changed: the way
  there folds, when the turn ends, under one muted `TextXS` line over the answer, "Worked for 4m 6s", from their
  message to the last thing the turn did, "Worked" where nobody reported times or under a second. In a long turn
  the texts on the way ("now the tests") weighed as much as the conclusion, which had to be hunted for. The
  answer is the last run of the agent's texts; what folds is every other text, thought, run of calls, failed
  edit and denied permission. Never folded: a message or a steer, an answer to a question, a plan, a `!`
  command, a compaction and a notice; what stands between two of the first five is a stretch with its own line
  and answer. A turn with nothing to fold has no line, unless it was stopped, "Stopped after 41s", or failed,
  "Failed after 12s" in `Destructive`, which say so with nothing under them too. There is no closing line and no
  check: the work folding and the live line leaving are the end. A click on the line shows the rows in the
  order they went, the texts in `MutedForeground` so the answer still leads, `chatPartGap` (12px) over the
  answer; the line stays where it was clicked and the rows open under it, though the list was at its end. Every
  finished turn folds, a history read back too; a turn that ends while the person is scrolled up in it stays
  open, so nothing folds under their eyes. The rows go and come as any row does, up to `chatMoved` (40) at once;
  more land dry.
- **The files a finished turn changed** stand once each under its answer, with all the edits the turn made to
  them, and no longer where each edit ran: "Changed 4 files" in muted `TextXS` semibold with the summed `+a -d` at
  the right, whose click opens Changes as the footer's changes item does, then an edit's line per file (see An
  edit), whose diff is the file's edits one after the other. One file has no head. The head and the files are
  one card (`chatFilesCard`): the raised fill, `RadiusXL`, its rows 28 and `Space(1)` from its edge, their text
  `Space(3)` in. It carries no Review button. Past 6, the first 5 show
  (`chatFilesShown`) over a muted `TextXS` "Show 8 more files", which turns into "Show less": a long list would
  push the answer out of view.
- **A turn's tool calls** fold by run: the calls between two of the agent's texts (or the person's message and
  the first text) fold into one muted line where the first of them came. One line for the whole turn stood where
  the turn began while the agent went on working minutes below it; a run's line stands where its calls ran. A
  thought does not end a run. No avatar and no hairline: every ADE surveyed (Paseo, Orca, Sikemux, Cursor,
  Codex and Claude Code desktop) leaves the agent's mark off its calls. A run of one call is no fold: it is that
  call's row, its target in view, the complaint most heard of the apps that fold it. Several read as what they
  did, a clause per kind in one sentence ("Ran 4 commands, read 2 files", `chat_calls.go`: edited, ran, read,
  searched, fetched, "made N lich calls", then "used N other tools"), then "1 failed" in `Destructive` when one did (a call lich opened as a card is
  not a failure); the turn's line has the time. While a call runs the line is that call instead, its
  running verb and target shimmering ("Running go test ./…", cut at 60 characters), the run's time counting,
  and "· 3 tool calls" muted. Open, each call is a 28px row under the line, on its edge, with no
  connector. The line starts shut, whether the turn is in flight or ended, and only a click opens it, which
  holds as the person left it. Open, it shows only its last 5 calls (`chatCallsShown`): a turn can run fifty,
  which would push the view past its height. The rest wait behind a first row, muted `TextXS`
  "Show 12 earlier calls", lit on hover, whose click shows them all and turns it into "Show less". A row is its
  tool's glyph muted (a Lucide mark by tool name, Claude Code's, Codex's, ACP's kinds and the names Antigravity
  and Kiro CLI put in their place, one generic wrench for the rest; a lich tool its family's pixel mark), its
  verb muted (a lich tool's own, "Sent to", "Restarted", where it has one; else the tool's own name, an MCP
  tool's without its server, when it has no kind) in a column as wide as the run's widest verb, up to
  `Space(24)`, so the targets line up, what it acted on in mono, cut to the row, then at the right the time it ran in
  muted mono `Text2XS`. A read file is its icon, name and folder, as an edit's line has them, and a click on the icon
  or name opens it. A failed call wears `×` in `Destructive` and, muted, the verb "Failed" (a lich or unknown tool keeps
  its own). The row says nothing of the output: a call that has one opens it under itself on a click, Enter or Space,
  filled on hover and focus as an edit's line, with a chevron after its target on hover, on focus and while opened by
  hand. The output (`chat_output.go`) is a `Background` well, `RadiusLG`, starting on the verb's column: mono `TextXS`
  in `Soft`, `Space(1)` between lines, wrapped, its copy button at the top right. A failed call stands open by itself
  on its last 8 lines (`chatFailedLines`), where the error is, over "Show N more lines". Only those 8 are
  `Destructive`, shut or open, so no line changes color as the rest comes. Where the
  backend did not keep the middle (`ChatToolCall.OutputEnd`), a muted line in the interface font says so between the
  two ends, `Space(2)` more clear of each than a line is. A call with no output does not open. Opening keeps the
  row where it is, what grows past the view being read by scrolling, and it stays open as the list grows.
  A call lich opened as a card (`chat_veto.go`) keeps its verb in `Destructive`, the
  tone the provider's veto has always worn, keeps the tool's glyph and trades the time and
  output for a badge per card at the right: the card's state dot, its name and `arrow-up-right` in
  `Destructive`, with no fill or edge at rest and an `Accent` fill under the pointer, and a click opens the
  card. The veto's own milliseconds are the hook answering, not work, so they are not shown. A lich call whose
  target is an open session (`chat_lich.go`: send, close, rename, control, file) draws the same badge in place
  of its target, its name in mono `Foreground` as the other targets read and its dot and arrow muted, pulled
  left by its own inset so the name starts on the targets' column; the time stays. A failed one keeps its plain
  row, its output under it saying why. A call that took under a second shows no time, nor does one whose end nobody reported
  (most histories). A call that changed a file is
  not in the fold: it is an edit, a line of its own (see An edit). The group never opens on its own. Only
  the turn in flight is alive: a call an ended turn left running (interrupted) stops with it, its time up to the
  turn's end, or none where nobody saw it.
- **A compaction** (`chat_compaction.go`). While the turn compacts, the live line says "Compacting the
  conversation" in place of the verb, set as the marker it becomes (same row, icon and `TextSM`, muted),
  shimmering with its clock, and the `fold-vertical` glyph squeezing to 0.55 of its height every 1.4s; under the words, indented to them, a `SweepBar`
  at most 220dp wide, a `MutedForeground` stretch running along its track: it never fills, since no provider
  says how far along a compaction is. Once over, a marker stands where it happened, a notice's row (below) in the
  text's column: the glyph, the title ("Conversation compacted", "Conversation
  compacted automatically" for one the provider ran on its own), then muted "182K → 9K tokens" when both
  counts are known. A failure reads "Couldn't compact" in `Destructive` with the provider's reason muted. The
  person's /compact ends its turn in the marker, with no line of its own and none of the command's output; an
  automatic one leaves its turn to carry on and close as any other, and the text before it takes no foot. What the compaction's hooks printed is the
  marker's tooltip, and its summary opens under it on a click, on the title's column, in a well (`th.CardWell`,
  `RadiusLG`), a chevron at the row's right edge saying so. A cancelled compaction draws nothing.
- **What is alive moves.** The text of a live step shimmers: a light band crosses it from left to right once
  every 1.6s (`Label.Shimmer`, looping frames only while it is drawn), and the time it has run counts beside
  it, "6s", "1m 12s", redrawn each second and not each frame. That is "Thinking" for the thought being
  thought, "2 tool calls" for the turn's line while a call runs, and, in a group the person opened, the name
  and target of each call that runs, its time counting from when it was asked for, a wait on a permission included. A running call's name is muted
  under the band, which lights toward `Foreground` and would not show on it; ended, it is `Foreground` again. The
  answer being written is its text alone, coming in dry: no caret at its end, which blinked through every pause
  and read as noise; the live line under it already says the agent is writing. A row new to the conversation enters
  with `ui.Presence.LayoutFlat`, its height and opacity rising with no scale (160ms ease-out, out in 180ms
  ease-in), so its text and the snake never draw at a fractional size; the conversation read when the pane
  opens, or after it, or drawn again after the TUI, does not play as arrivals. A list at its end stays at its
  end while rows grow in.
- **What changes, changes in its place** (`chat_motion.go`). A turn ending folds its work and its live line away as
  rows leave, while its line and its files come in (see A finished turn). A question answered leaves the composer at once, and its answer enters the
  conversation as a new row does. A fold, a thought's text, a group's calls or an edit's diff, opens and shuts with `ui.Collapse`, 200ms, its first draw landing where it
  stands, and a group opens and shuts that way at the edges of its run of calls; a call that comes into an open
  group enters as a row does. Sending a message while the list is scrolled up, queued or steered
  into a turn too, runs it back to its end in 220ms ease-out and pins it there. Scrolled up from the end it
  follows, the list carries a pill centred `Space(3)` over its foot (`chat_jump.go`): `Popover` on
  `ui.ElevationLow` with the floating ring, fully rounded, growing in as the composer's panels do, an arrow down
  and muted `TextXS` "Latest", lit on hover; while the agent
  works, a `Primary` dot leads it and the words read "New activity", shimmering. Its click runs the list to its
  end as a send does, and it is gone there; Paseo and Orca carry the same. Switching between GUI and TUI fades the view that comes in
  from the background in 150ms ease-out, from the first frame that draws it; the one that leaves goes at once.
  The chevrons, the option highlight, the Send and Stop swap, the composer's height, a tool's state, the copy
  check and the footer's changes stay dry.
- **A permission** (`chat_permit.go`, `chat_permit_draw.go`) waits over the composer, where a question does and
  for
  its reason: a raised box, `RadiusXL`, with a 1px edge leaning to `ToneWait`, `Space(2)` over the composer,
  coming in as the question does, its text `Space(3)` in as the composer's is (`chatComposerPadX`). Its head is a `ToneWait` dot (its left edge on the column of what is under it, `chatAskDot`)
  and who asks for what, "Claude Code asks to run a command", "to edit a file", "to use WebFetch", `TextSM` semibold,
  wrapped, `Space(7)` tall at least.
  Under it is what is being approved, whole, never its first line: the command (after the terminal glyph) or target in mono `TextXS` in a
  `Background` well, or an edit's line over its diff per file (see An edit), with no chevron and no "Show more". Past `chatPermitShare` (0.4)
  of the pane it scrolls, the bar in the box's padding, so the answers never leave the window. They are a `SizeSM`
  button per answer the provider offers (the suggested one white, the others secondary), on one line at the right in the provider's
  order (1, 2, 3), each with its digit's key cap (`ButtonStyle.Keys`); the first one-time reject also
  wears Esc's cap after its text (`ButtonStyle.AlsoKeys`). **Enter never answers it**, on the box or on an empty composer under it: an Enter meant
  for a message could land as the box comes. Digits 1..9 answer the nth option and Esc takes the first one-time
  reject (nothing when there is none). The filled button is the suggestion, wherever it falls in the provider's
  order: the first one-time allow, never an "always"; on an ask the provider marks default-no (Claude Code's `default_to_no`) it is the first one-time
  reject, no digit answers and the buttons carry no digit, as Claude Code's own prompt takes none
  (`docs/ceilings.md`). The keys go where the question card's do: to the box when it comes on an empty
  composer, to the composer while a message is being typed, and back to the composer on a click in it.
  Several waiting are answered in the order they came, so a new one never lands under the pointer; a question goes
  before them. The call it is about stays out of the conversation while it waits. Allowed, the call's own line is
  all that tells it; denied, a call's line with a muted `ban` glyph and "Denied" stands in the call's place, an edit's
  naming its file by icon, name and folder.
- **An edit** (`chat_edit.go`), a call that changed a file, is a line of its own out of the turn's fold, and so
  is each file a call with no diff of its own changed (a shell command's `sed`, a script), right after that
  call (`ChatToolCall.Files`, `fileRows`). Edit lines that follow one another with nothing between them are one
  group standing on the conversation, with no ground, no hairline and no box per file, because the turn's
  evidence must never weigh more than the answer around it. It has no head while the turn runs; once the turn ends its edits
  leave for the files under its answer, whose lines are these (see The files a finished turn changed). A line is the
  file's icon (`th.FileIcon`), its name in `TextXS` medium, then its folder in `TextXS` muted without
  its slash, the part cut first, with a `Space(3.5)` icon, `Space(1.5)` over and under, the path relative to
  the checkout, then `+a -d` (`th.DiffStat`) at the column's right edge. The name leads because it is what the eye looks for. No tool name, glyph or time: the line is
  the file. While the call runs its path shimmers and no counts show; failed, the failed glyph and the first
  line of what the tool answered, why it failed, stand in their place in `Destructive` mono, cut at half the line
  (`chatEditWhyShare`) so the name stays in view. Hover fills it with the kit's hover, `Space(2)` past the column each side so the line itself
  keeps its edges; a chevron after its folder shows on hover and while open. A click unfolds the diff under it, set apart by space, and a second folds it;
  a Ctrl+click opens the file in the editor instead, and so does the muted
  `arrow-up-right` that shows before the counts under the pointer. The open diff is the Review panel's code view
  (`chat_edit_diff.go`, `ui/diffview`), unified, in the editors' code font at `TextXS`, a command's size, in a `Background` well, `RadiusLG` (in a turn's card, the chat's or a
  channel's, `th.CardWell`, as a permission's): one column of
  line numbers, only where they are the file's (`ChatToolCall.Unplaced` hides it; `internal/chat/place.go`), a line
  of the file before and after the change, no separator over the first hunk, the
  code's colors, the words that changed, a bare separator between hunks, never git's header lines. It shows
  `chatDiffShown` (20) rows and a muted "Show N more lines" under them for the rest. A diff the code view
  cannot read, and a permission's, draws its lines in their tones without the header and `@@` lines.
- **A question** (`chat_question.go`, `chat_question_draw.go`) waits over the composer, not where the agent
  stopped: it is what holds the turn, so it stands where the person types and does not scroll away. It is
  Claude Code's AskUserQuestion shape, which every provider's request for input is read into, in a raised box,
  `RadiusXL`, the permission's edge and inset (`chatAskBox`), `Space(2)` over the composer, growing out of the box's left corner as the
  lists over it do (`panelMotion`). Its
  head is a `ToneWait` status dot, the question as its title in `TextSM` semibold, the ask's header muted `TextXS`
  and a ghost `SizeIconXS` × at the right that declines; several asks keep the dot and put pill tabs in the title's
  place, as a project tab is (the one on show filled in `Accent`, each led by its muted number, which a `TonePass`
  check replaces once answered, each a click back to it), with no count, and the question under them. The ask's text
  is cut where its last sentence starts when that sentence ends in "?" (`askParts`): that sentence is the title, and
  what leads to it stands under it in muted `TextXS`, held to two lines with a muted `TextXS` "Show all" under it
  when longer ("Show less" once open). A text that does not end in a question is all title, so nothing the agent asks
  hides in the fold. Each option is a
  row: a keycap with its number (a checkbox when it takes several), the label in `TextSM` medium and the
  description muted under it; the row the keys stand on is lit on `Accent`, `RadiusMD`. A label ending in
  Claude Code's "(Recommended)" is drawn without it, a muted `TextXS` "Recommended" beside it; the reply
  keeps the label as it came. A yes or no question has the window's own Yes and No for its rows
  (`questionShown`). The last option row is "Other…", a bare field whose placeholder reads as its
  label. There is no summary,
  as in Claude Code's terminal: a single choice answers on a click, its digit or Enter on the lit row, and that
  row carries Enter's keycap (↵) at its right; once the field holds text, a `SizeSM` Send wearing ↵ stands at
  the card's foot at the right and the field's row carries no cap. Several are marked with a click, Space or
  Enter, and Continue, a `SizeSM` button at the card's foot at the right with "2 marked" muted at its left,
  sends them (it and the Send are white): disabled until something is marked or written, it is the last stop of the arrows and wears ↵
  while the keys stand on it. The card's action always sits in that corner. Answering an ask moves to the
  first one left, and answering the last one left sends them all. An ask with no options is a textarea with a
  `SizeSM` Send under it at the right, wearing Enter's cap; the
  head's × declines, as Esc does. When the options
  carry a preview, the list takes the left half and the highlighted one's preview stands at the right in mono
  on `Background`. The keys go to the card while it waits, Esc declines, and the composer stays clickable: a
  message sent from it declines the questions and reaches the agent. While it waits the live line is left out, as
  for a permission. A plan's question waits over the composer too, the plan itself staying in the
  conversation. Answered, it is the person's own message at the column's right, the bubble of what they type:
  a `TextSM` line per ask, the header muted and the answer, their own words in quotes; declined, a muted
  "Not answered" at the right.
- **A notice** (`chat_notice.go`) is one row, 28 tall: an icon (14), what happened in `TextSM` medium, the
  detail muted beside it, or under it on the title's column where it does not fit, and at the right edge what it
  leads to. What happened is lich's words, in the window's language, by the notice's kind (`info`); the detail is
  the provider's or lich's own English. A login refusal
  on a provider with profiles to log in to reads "Not logged in", in the window's language: the tray's Log in
  answers it, and the provider's own words stay on the item. One of no kind the window knows draws its whole text muted. A failed
  turn's notice is the line it ends on: `×`, "Failed after 12s" and the icon in `Destructive`, the reason, and a
  ghost `SizeXS` Send again while the backend offers it (the last turn, nothing done in it, nothing running). The
  work it did folds over the row as "Worked for". The turn in flight ends the column with the sidebar's working snake, 11
  across and `Space(1.5)` in (`chat_flame.go`), and, at `Space(5.5)`, the calls' column, a verb of the turn, shimmering like "Thinking" with the time it has run beside it; the verb is picked from the language's own list (`chat.view.verbs`, `|`-separated, each language writes its own length) by the session and the turn, so it holds for the whole turn; left out
  while a permission or a question waits: its box already says so.
  The Welcome screen's pixel flame takes its colors (`chatFlameColor`) from tokens, never a fixed hue: the core is `Primary` halfway to the lighter of `Foreground` and
  `Surface`, the body `Primary`, the edge
  `Primary` at 0.65 over `Surface`, and the base and the sparks going out `Primary` at 0.35. The flame burns in
  the theme's own color, as the sidebar's souls do.
- **A harness's background note** (`chat_tasknote.go`), a `<task-notification>` Claude Code writes into the
  conversation when a subagent, a background command or a Monitor moves, is a row of its own: the glyph of how
  it ended, as a worker's outcome draws it (below), the note's summary in `TextSM` medium in the harness's own words, untranslated,
  `Destructive` when its status is failed, and nothing after it. A note
  that carries text (a subagent's result as Markdown, a Monitor's event muted) ends in a muted chevron and
  opens closed, its text unfolding under the summary; a command's note has neither. Notes under each other
  start no turn.
- **A message from another session** (`chat_envelope_draw.go`) is told apart by where it stands and what names
  it, never by a provider mark: the provider is in the tooltip of its name or title while its card is open.
  A worker's outcome (finished, failed, stopped, waiting, expired) reaches the session that opened the worker as
  one shut line, the shape of a background note: a glyph of how it ended (check in
  `TonePass`, cross in `Destructive`, stop square muted, clock in `ToneWait` while it waits and muted once it
  expired), the title in `TextSM` medium, then, muted and cut on one line, the first line of its text with
  Markdown's code and bold marks dropped. A note with text ends in a chevron, and a click on the line unfolds
  the text under it, indented past the glyph, the preview leaving the line while it is open; it opens shut,
  since the agent reads the report and the person seldom needs it. A muted `arrow-up-right` at the far right,
  lit on hover, opens the worker's card while it is still open. The line's own click folds, never opens the
  card.
  A task reaches the worker at the column's left, as the other side of a conversation in a messaging app: over
  the box the sender's name in `TextXS` medium and the same arrow opening the sender, then the
  prompt in a `Card` balloon with a `Border` hairline, `RadiusXL`, `Space(3)` inside.
  The right side is the person's alone, so a message they send the worker mid-task reads as theirs. The task
  stays open: it is what the turn answers. Its time and copy button stand under the box at its left edge.
  A session that is gone has no arrow.
- **What the person asked for with a button** (`chat_request.go`: conflicts, checks, review, page notes, an
  issue) is their own balloon, 360 wide, `Accent`, `RadiusXL`: a line with the topic's glyph, the title in
  `TextSM` medium, the pull request's number in its state's color (muted where the session's own is another) and
  a chevron at the right edge, then 24px rows, a file with its icon, name and folder. The chevron opens the whole
  text the agent read. Only an envelope lich wrote looks like this.
- **An empty chat** (its conversation read and holding nothing: a new session, or after `/new`) draws its start
  screen (`chat_start.go`): lich's mark in pixel art, the Welcome screen's still frame (48x68, pixels of 1.5dp,
  its five tones from the tokens: `Foreground`, a mix of it and `MutedForeground`, `MutedForeground`, and two
  mixes of `MutedForeground` toward `Background`), then a question in `TextBase` medium naming the project in
  mono, then the composer and its line, the block a little over the middle of the pane (`chatStartRise`). The
  question is one of the language's own list (`chat.start.lines`, `|`-separated, one per verb of the live line),
  picked by the session as the turn's verb is, so it holds while the screen is up. The first item fades the mark
  and the question (120ms ease-in) and runs the composer down to the foot (220ms ease-out) while the
  conversation grows over it. A pane too low for the block keeps the composer at its foot, with neither.
  Under the box's line, `Space(4)` down and on the box's width, the card of "Recent" with no project open holds
  up to three closed conversations of this agent, profile and folder (`chat_recent.go`): `history`, the session's
  name on one line (whole in the tooltip when cut), when it closed. A click opens it here; Tab goes from the box
  to the list, which takes neither the focus, the arrows nor Enter on its own. It never moves the box: it comes
  when read, leaves while the box holds anything, and is not drawn in a pane too low for it or a column under
  360. A bot's chat, a channel seat's and a session another opened have none, and the list leaves out the sessions
  a bot or an agent opened, forks aside. The backdrop hushes behind it.
- **The composer** stands at the column's foot: a textarea (Enter sends, Shift+Enter breaks the line) in a
  `RadiusXL` box on the raised fill with no edge, 96 tall at rest, growing with the text to a ceiling and
  scrolling past it. The channel's composer is the same box (`composerField`, `drawComposerBox`). Its
  tools stand on one row at the foot, `Space(2)` from the box's right and bottom: the plus, the model and mode
  chips at the left; at the right the context ring, `Space(2.5)` before Send or Stop, `RadiusSM` by the
  concentric rule. Its
  lists (`/`, `@`, `#`) and its model panel are floating panels over the box, their rows 28 tall.
  Its text and its placeholder, "Ask {provider} about this project", are in the interface font at the body size
  and leading of the messages (15sp at 1.5), `Space(3)` in from the left and down from the top.
  While what Enter sends waits in the queue, the placeholder is "Queue a message".
  A suggested next message takes the placeholder's place, in its muted ink and at its spot, with no key hint
  drawn, only while the box is idle (empty, no file, no turn, nothing queued or waiting to go); Tab puts it in
  the box as text; typing hides it and an emptied box shows it back, until a message is sent or queued
  (`chat_suggest.go`).
  Inside the box stand only the provider's controls, one line under the text: first the attach "+", a ghost
  `SizeIconXS` button with Lucide's `plus` and "Attach files" in its tooltip, always there whatever the footer's
  layout holds, which opens the file picker for that pane's own session; then the model with its effort in one chip
  ("Opus 5.5 · high") and the mode, each a ghost chip with a chevron, the mode's with a glyph of what it is (a hand
  for asking, `file-pen` for accepting edits, `list-checks` for a plan, `lock` for only what is pre-approved,
  `shield-check` for any other).
  At the right, before Send, the footer's context ring with its percentage, the same readout as the terminal's
  footer, when the session reports a window; "Drop to attach" takes its place while a file is dragged over the
  session, and it is left out while the box searches or takes a shell command.
  The mode's menu lists the provider's choices: each its glyph, its name, muted in a column of its own what it
  does on that provider, and a check at the right on the current one (`ui.MenuEntry.Detail`). The line is lich's
  where lich knows the mode (`modeDetails`, `chat_modes.go`), never one text for a name two providers share; else
  the provider's own description, else none. Picking one sets it
  (`ChatSetOption`). It is a `DropdownMenu` on `Popover`, the surface of the model panel and every other menu;
  a theme whose `popover` sits darker than `background` makes both look sunken, and the fix is the theme's token.
  Every mode is named by lich in the window's language, in sentence case like the rest of the menu, never with
  the provider's raw id or English name (`chat_modes.go`, per provider); only an agent the person made keeps the
  name they gave it. The chip's tooltip is lich's "Mode", not the provider's option name. A `Danger` choice (Claude
  Code's bypass, Codex's full access) is drawn in the rainbow, the theme's `GraphLanes` in hue order red to
  magenta: its name and a filled bolt on the chip, its name in the menu, with the filled bolt in the icon's place
  when it is not the checked one. The model chip opens one panel upward, in two columns set apart by space
  (`chat_picker.go`): at the left a search that has the focus, which filters the models as it is typed, then
  28px rows with the name, "Default" muted when the provider's default has a name that does not say so, a check on
  the current one and after it a `Ctrl+1`..`Ctrl+4` keycap on the first four (the chord works with the panel open;
  a row past them keeps the cap's room, so the checks line up), and the row under the cursor carries `↵` at its
  end (`toolsPick`); past six models the rest wait behind
  "Show more", which a search does not need. The arrows walk the rows, Enter takes one, Escape closes. At the
  right, the effort when the provider offers it: its title, muted `TextXS` semibold in sentence case, and a row
  per level with a check on the current. Choosing a model leaves the
  panel open for the effort; choosing an effort closes it. A provider with only one of the two has that
  column alone. The panel opens over the whole box, the tray included, `Space(2)` above it and on its left edge,
  and the mode's menu the same, starting where its chip does (`OverBox`): neither covers what is typed or flips
  under the box. It holds at 420px or the room above, whichever is
  less: the search and the effort stay put and the models scroll under the search. A category the provider does not offer has no chip. A
  dangerous choice (`Danger`, Claude Code's bypass mode) wears a bolt in `ToneWait` while it is active. At the
  right end, Send, a `Primary` icon button (arrow up), or Stop, an outline one (square), each named by a
  tooltip and no word; while the agent works the chips take no click and a tooltip says why. A chip that
  does not fit whole is not drawn, never cut nor under Send or Stop (`fitWhole`): the model's goes first, so the mode
  outlasts it, then the attach (a file still pastes or drops in), then the context ring, and the mode's last. The rest of the footer stays out of a chat. Under
  the box, outside it with no fill (on the start screen on a patch of the island's own fill, `RadiusLG`, so the line never
  stands on the dots), one line, `Space(1.5)` (`chatCrumbsPad`) under the box and `Space(3)` clear
  of the island's bottom edge, its left on the composer's text, in a lone session and in each pane of a split, its items `chatCrumbGap` (`Space(3)`) apart, one rhythm
  along the line: at the left a `TextXS` muted project, a slash and the branch,
  which opens Changes as the terminal's footer does, then the changes, only while there are some
  (files above 0): in the left's style, a small file-diff glyph, the file count and `+added -deleted` (`TonePass`,
  `Destructive`) in `TextXS`, the conflict mark and their count (`ToneWait`) in their place while files are in
  conflict, on the same line and height, no fill at rest and the kit's hover fill under the
  pointer, which stands `Space(1.5)` by `Space(1)` (`chatChangesPadX`, `chatChangesPadY`) round the text and grows
  outward from it: the item takes the room of its text alone. A click opens Changes. It is never drawn pressed, as the footer's buttons are while what they open is up:
  on this line a lit item reads as a button switched on for no reason. Last, after the branch or the changes,
  the branch's pull request (`prBadge` in the line's size): a click opens it on Pulls or in the browser
  (`prTarget`), its title in a tooltip; it shows with no checkout or changes, and the branch truncates first, so
  neither it nor the changes is ever cut. Changes and the branch show only when the user's footer layout has them, and
  in every pane, each for its own session (its checkout, branch and changes, with or without the focus, but only the
  followed pane's items take a click); the context ring, in the box, is the followed session's alone, so another
  chat pane of a layout has the "+", the provider's chips and Send. The footer's own attach item stays the footer's, for a session
  in its terminal.
  Ctrl+Z (Cmd+Z on macOS) undoes the last step of the text, bringing back the caret and selection it started from,
  and Ctrl+Shift+Z or Ctrl+Y redoes it (`ui.EditHistory`, which takes the keys from Gio's editor: its own undo is one
  keystroke a step and cannot be cleared). A run of characters typed or deleted side by side, less than a second
  apart, is one step; a paste, a cut or a replaced selection is a step of its own. Sending a message, or a refused
  one coming back, forgets the history. Only the focused composer takes the keys: the terminal's Ctrl+Z is still
  the agent's suspend, and the sketch, the browser pane and the resolver keep theirs under their own focus.
  `/` at the start of a line opens the provider's commands and skills over the box, as wide as it and `Space(2)`
  above it, on the popover surface (`ui.PopoverPanel`, which takes no focus: the box keeps the keyboard), up to
  360px and scrolling past it (`chat_slash.go`). A row has no glyph: the command in medium with its arguments muted
  in a column `Space(52)` wide, the description muted on the rest of the line, lit on `Accent` under the cursor, with
  `↵` in a key cap at its end (`toolsPick`). Where the provider tells its skills from its commands and both are in
  the list, each part has a head, "Commands" and "Skills", muted `TextXS` semibold on a `Space(6)` line, commands
  first; else one list with no head. A channel's `@` list heads its paths "Files" the same way, past its members and `Space(2)` under them.
  The list stands over the tray. Scrolling, the `/`, `@` and `#` lists put their bar in the panel's own `Space(1)` margin, over no row and narrowing none (`surfaceOverBox`). It grows out of the box's left corner, where it was typed (`panelMotion`, see Motion).
  Typing filters it,
  names that start with what was typed first; the arrows walk it, Enter or Tab put the command in place of what
  was typed, with a space, unsent, and Escape shuts it until the start changes. A path, a slash mid-line or a
  start that matches nothing opens nothing, so Enter sends. An Enter or Tab that comes in the same frame as the
  last keys typed waits for the editor to hold them before it picks, so "/mcp" typed fast never leaves "cp"
  behind. lich's own commands lead the list: `/new` (and Claude Code's `/clear` and `/reset`, read as it) starts
  an empty conversation in the card (`chat.New`) instead of reaching the agent, the conversation it replaces
  leaving at once with no row playing out; `/mcp`, `/skills`, `/plugin`, `/permissions`, `/hooks`, `/memory` and
  `/agents`, where the provider reports what they open (Claude Code, Codex), open a panel instead of being sent.
  The lists and the panels take the room above the box: on the start screen, where the box stands mid-pane,
  only what is above it there.
- **A panel over the composer** (`chat_tools*.go`, `chat_plugins*.go`, `chat_permissions*.go`, `chat_hooks.go`,
  `chat_memory*.go`) stands where the slash list does, on the same popover surface, as wide as the box and
  `Space(2)` above it, up to 460px and the room above, scrolling past it, growing out of the box's right corner,
  where the chips that open it stand (`panelMotion`, see Motion). It is the provider's own TUI screen for the
  command, drawn as rows, and it has no second screen and no foot.
  **Head:** one line, `toolsHeadH` tall (`Space(8)`): the title in `TextSM` semibold, the screen's tabs beside it
  as the segmented control with what each holds counted, each as wide as its own words (`fitTabs`; under the
  title where the two do not fit, `toolsTabsHead`), a
  ghost `SizeXS` sort on Skills, and a ghost `SizeIconXS` × at the end (`toolsClose`, laid over the view, so every
  head keeps `toolsCloseRoom` free). Escape also shuts the panel and no line says so. No count stands beside the
  title; only a workflow's progress does (`toolsHeadTones`).
  **Rows** are `panelRowH` (`Space(8)`) navigation rows: the name in `TextSM` medium, muted when off, what says
  more of it on the rest of the line, its facts muted at the end, then its buttons (`SizeXS`) and its switch
  (`ui.SwitchSizeSM`). What needs the person stands first, its reason in words ("Needs sign-in" in `ToneWait`, a
  failure's own error in mono `Destructive`, "Connecting…" muted) and the button that mends it in the row (Sign in,
  Reconnect, Trust). The order holds while the panel is open (`raise`): a mended row never moves under a second
  click. Groups stand under a heading in sentence case, `TextXS` semibold muted, their file in mono beside it,
  set off what is over it and close to its own rows: `Space(1)` under it, 28px from its center to its first row's
  (`panelHeading`). A file reads short, under the checkout by
  its place in it and under a home with `~`, the whole path in its tooltip (`memoryFilePlace`, `pathTip`). A
  subagent's model reads by its name ("Sonnet"), nothing for the session's own. Hooks that do not run are muted,
  and why stands under the title, over the list.
  **The bar** of a list that scrolls stands in the popover's padding (`toolsBarW`), as the dock's does in its
  margin: it covers nothing and moves nothing.
  **On and off is the switch.** It is drawn only where the provider offers the change, and it shows what the
  backend said: it moves once the call answered and the list was read again, goes back with a toast when refused,
  and takes one click at a time. One nobody may turn (lich's own server, a locked skill, a managed hook) is dim,
  with no hand cursor and the reason in its tooltip.
  **A click or Enter unfolds a row in place** (a skill's row keeps Enter for on and off), on a card (the ghost hover
  fill, a `Border` edge, `RadiusLG`): the row, then its facts as label and value lines in `TextXS`, the label
  column muted, a file or command in mono, and its actions at
  the end of the last line, or on their own line where they would leave it less than half the card
  (`withButtons`). It does not repeat what the row's line says: an error or a description stands whole under it
  only where the line cut it or it is more than one line (`saidWhole`), the error selectable as a code block at
  `TextXS`. Update stands on the row with a
  newer version known, and among the unfolded row's actions without one. What removes is `VariantDestructive` and stands
  first. A control in a row never unfolds it.
  A button that leaves once clicked (Trust) stands before the switch, so nothing takes its place under the pointer.
  An add (a rule, a subagent) is a row that unfolds into its fields. Escape folds an unfolded row, then shuts the
  panel.
  A search is a bare row of the panel (`Input` with `Bare`), never a filled box inside it. The keys stay on the box
  (a panel never takes the focus: rows of a focused non-editor tag drop out of the semantic tree), the arrows walk
  the rows, and typing in the box shuts it. A provider that reports nothing for the command, an empty list, a
  search with no match and a failed first read are one muted line under the title, on the rows' column and at
  their height (`toolsNote`); a read on its way is three skeleton rows there (`rowsSkeleton`). lich's own plugin
  shows no action that would cut lich off.
  `@` at the start of a word opens the checkout's folders and files in the same place, on the same surface and
  rows (`chat_mention.go`): a folder's glyph or the file's icon, the name in medium and the folder it sits in
  muted on the rest of the line, so a deep path cuts its folder and never its name. It ranks as Claude Code does,
  its 15 best; Enter puts `@path ` in, Tab first puts in what every path shown shares and keeps the list open on
  it, and Escape shuts it until the word changes. An `@` mid-word, as in an email, opens nothing. In a channel
  the same list leads with the channel's members, their label matched anywhere: the face (a look still at
  `Space(5)`, or the provider's mark while its chat is closed), the label in medium and the role muted; a pick puts `@label `, the word
  the channel wakes a member on, and Tab picks while members are shown.
  `#` at the start of a word opens the repository's issues and pull requests touched last, the same way
  (`chat_refpick.go`): the state's glyph in its tone, the number in mono medium, the title truncated on the rest of
  the line and the state muted at its end. Digits filter by the number's start, anything else by the title; Enter
  puts `#number ` in, nothing more, since the agent reads the issue itself.
  A file dropped on a session drawn as a chat, or picked with the attach "+", stands as a card in a strip of its
  own at the top of the box (`chat_attach.go`), `chatComposerPadY` from the box's top edge and set off the comments
  and the text under it by space alone. A box with no file has no strip. Cards are `Space(14)` high, `Space(2)`
  apart in a row that scrolls sideways. An image is its thumbnail at its own aspect. Any other file is the low card
  a sent one is (`lowCard`): its type's icon, or the OS's picture of it where there is one (`attach_thumb.go`,
  `Space(10)`), its name and, muted under it, its type and size (no size for a file on a server), `RadiusLG`, the
  raised fill and a `Border` hairline. The ×, a `SizeIconXS` secondary button `Space(1.5)` in from the top right
  corner, shows while the pointer is on the card and removes without opening. A low card in the box is filled as the
  island is and keeps `Space(9.5)` free past its name (`chatCardRemoveRoom`): the × and `Space(2)` between it and the name. A click on the card opens the picture
  screen, on the attached pictures where it is one, with the box as it was on leaving. In the conversation an
  attached image is the picture itself, as an answer's (below), `Space(28)` high, and any other file the same low
  card; the person's at the column's right over the text.
  These cards are the chat's one exception to rows over boxes: a thumbnail needs an edge to read as a file.
  Ctrl+V with an image and no text on the clipboard makes a card the same way.
  **An image an answer names in code** (`chat_shots.go`), a file of the checkout, an absolute path or one in the
  session's artifact folder, stands under the block that names it, `Space(4)` below, `RadiusLG` with a `Border`
  hairline, no fill around it and no name under it: the name is its tooltip. One alone keeps its aspect within
  `Space(120)`×`Space(80)`; several stand in rows `Space(39)` high, each at its own aspect, `Space(2)` apart either
  way, wrapping at the column. No cap on how many. A click opens the picture screen. A path that does not resolve,
  or is still being read, draws nothing.
  **A file dragged over the session** (anywhere on it, not only the box) shows where it will land, in a chat only;
  a session in its terminal keeps the drop hint, since there the file becomes a pasted path: the island,
  footer included, veiled in its own color, so what stands on it fades and the ground does not change, and, at its
  centre, a floating panel (`Popover`, `FloatEdge`, `RadiusXL`, `ElevationMid`) with the
  headline and what the drop does, a line per part and wrapped where a narrow pane does not hold them. The box's edge turns to dashes in `Foreground` at 0.75 (`ui.DashedRing`, 1.5dp), a ghost card stands at the end of the strip, and "Drop to
  attach" in `TextXS` `Foreground` medium takes the context ring's place before Send. With no file yet the strip opens for the drag. The ghost is `Space(21)` by `Space(14)`,
  dashed in the box's own tone, with Lucide's `file` in `MutedForeground` at its center: Gio hands a drag's files over only
  on the drop (`app.DropEvent` carries `Types` on enter and the `text/uri-list` only on `DropDrop`), so one ghost
  stands for every file dragged, with no name, type or thumbnail. Dropped, the ghost holds its place while the
  drop resolves (a confined session's upload) and the files' cards take it in the same frame, the first where the
  ghost stood, so nothing in the strip moves; a drag that leaves the session takes the ghost along and closes a
  strip it opened.
  **A comment on a passage** (`chat_comment.go`, drawn in `chat_comment_draw.go`; the box alone, given what it
  stands over, in `comment_box.go`): Markdown selected in an answer or in the person's message shows, once the press
  is let go, a floating Comment over the selection's first word, a ghost `SizeXS` button with Lucide's
  `message-square` on `ui.PopoverPanel`, out of the layout so nothing moves. Until it is clicked the keyboard stays
  where it was and Ctrl+C copies.
  - **The box** takes the button's place and the keyboard: `Space(120)` wide on `ui.PopoverPanel`, 3 above its
    passage and never on it, under it where it does not fit above. Its text is a bare `Textarea` from 3 lines to
    10, then it scrolls; it grows upward. At its foot, on the right, a ghost + and the arrow, `SizeIconSM`, off
    with no words. Their names and keys (Add to message, Enter; Send now, Ctrl+Enter) are in tooltips on the row's
    empty side, both ending `Space(2)` left of the +, so neither covers text (`TooltipStyle.Offset`). With its
    passage out of sight the box stands over the composer. It keeps `Space(2)` from the pane's edges and the
    scrollbar. While a dialog or a menu is open it steps aside, its words kept.
  - **Leaving it**: + puts the comment in the composer, a plain quote with no words. The arrow sends that comment
    alone and leaves the composer as it is; into a running turn it goes as the queue's Send now does. A press
    elsewhere saves the edit of a comment the composer holds, a plain quote with no words left. Esc leaves that
    comment as it was, and one never added stays out of the message either way: the words typed wait for the next
    Comment on the same passage.
  - **The mark**: a commented passage keeps `Theme.Code.Selection` at half strength (`ui/markdown/marks.go`), full
    while its box is open, until the message is sent or its × is clicked. A click on it opens the box again, a link
    inside it still opens.
  - **In the composer** comments stack over the text, under the cards' strip, `Space(3)` apart, in the order they
    were made: a `Space(0.5)` bar in `MutedForeground` at 0.3, `Space(2)` from one line of the passage in `TextXS`
    muted, a ghost `SizeIconXS` × at its right, and under it the whole comment in `TextSM`, wrapped. A click on
    one opens its box. Past `Space(60)` the list scrolls, the text and Send stay. A `Separator` stands between
    them and the text once one has words. A box holding only comments counts as not empty.
  - **Sent** it is plain text on every path and provider: each passage behind "> ", its comment under it, and
    `---` before the message's own text. In the person's messages (`LayoutMessageWindow`) a quote stands `Space(1)`
    over what follows it, behind a bar as thin and as close as the composer's, and a rule `Space(3)` from either
    side, both in `Foreground` at 0.1, since `Border` is nearly the bubble's fill. The rule is as wide as the
    bubble its text makes, never what widens it.
  - **In the channel list** a last message that opens with a quote shows what it says of it, or the quote without
    its ">" when it says nothing.
- **A channel message shown short** (the channel's row, a reply's quote, the bell's row for a waiting post) reads
  as it does rendered, without its marks: `markdown.PlainLine` for the row and the quote, `FirstLine` for the
  bell's one line.
- **New since your last visit** (`channel_news.go`): a `Strong` hairline across the column, broken by the words in
  `TextXS` medium `Foreground` and the time of the first unread message in `Dim`, `Space(1.5)` apart and
  `Space(3)` from the line on each side, `Space(5)` over it and `Space(4)` under. It takes the pause's time line when
  both fall there, with its day. A channel opens with the row over the line in sight, or at its end when what is new
  fits. The line stays while the channel is on screen and what arrives does not move it: only what comes while the
  window is behind another one, once the person has seen the earlier new ones, takes it to the first of those (not
  seen yet, it stays and the count adds up). Leaving or sending takes it. Notes
  alone never make it. Far back, the thread is a skeleton of balloons (`Accent`) standing over Latest, which gives
  the read up. What came while the window was behind another one, with the line above what is on screen, is
  counted in a pill like Latest's (`pillBox`), `Space(3)` from the list's top, with `arrow-up`.
- **The tray** (`chat_activity.go`) is what runs or waits for this chat, over the box in the box's column: one
  raised fill, `RadiusXL` with a `Border` hairline, its rows `ui.RowHeight` (28) and `Space(1)` from its edge,
  `Space(2)` from the box; no tray while nothing is in it. One order: the login, the usage limit, the merged pull request, the
  tasks, the native subagents, the shells, the sessions this one opened, and the queue, next to the box. A row lights on `Accent`
  under the pointer (`trayRow`). A `/`, `@` or `#` list and a panel open over the tray. While the turn waits on
  other sessions, the line saying on whom stands for the tasks, subagents and sessions.
  - **The login** (`chat_login.go`), under a turn the provider refused for want of one: `circle-alert` in
    `Destructive`, "{provider} is not logged in" in `TextSM` medium, the profile muted `TextXS`, and a secondary
    `SizeXS` Log in, which opens Settings on the session's project at its provider and logs in the profile the
    session runs in. It goes once that profile logs in on that machine, and Send again then stands on the failed
    row. A provider with no profiles has no row.
  - **The usage limit** (`chat_limit.go`): `circle-alert` in the step's tone, the title in `TextSM` medium, when it
    resets in muted `TextXS`, then the buttons, `SizeXS`: near the limit Plan usage (secondary) and ×; reached, Plan
    usage and Use reset (ghost) and Continue in (secondary), with no ×. Short of room the reset time goes to the
    row's tooltip, and only then is the title cut with "…"; a button never gives way.
  - **The merged pull request** (`close_merged.go`): `git-merge` and the number in `ToneMerged`, "merged into main" in
    `Soft`, all `TextXS`, and Close and remove worktree, a secondary `SizeSM` that fills the row, `Space(1)` from the
    tray's edge on every side. Where "merged into main" does not fit it goes whole, the glyph and the number staying;
    never the button. Writing on takes the line. Its dialog
    is the `DialogWidthMD` one; what else goes stands under the description in `Foreground` `TextXS`, `Space(3)`
    apart: the agent at work, the other sessions by mark and name, the uncommitted files by icon and path, five of
    each and then "and 3 more", and last one line counting the closed conversations that leave the history.
  - **A channel's usage limit** (`channel_limit.go`): the same tray and row over the channel's box, one row an
    account its members' seats spend, the fullest first, with the faces of those members (18, `Space(0.5)` apart,
    their names in the tooltip) before the buttons, `Space(2)` from Plan usage. The lines stand over the box of a
    member that waits, whose plan scrolls in what they and the composer leave. Short of room the reset goes to the
    tooltip first, then the faces go, and only then is the title cut. No Continue in: it moves one bot, not the
    channel.
  - **The tasks** (`chat_plan.go`): the task in progress behind a 14dp 3x3, in semibold `Foreground` and
    shimmering as the live line's verb does, then "2 of 5" in muted `TextXS` and the chevron at the row's end; a click
    unfolds the task before it and the next, with a muted `TextXS` line under them counting the rest ("+2 more ·
    2 of 5 done"). The 3x3 is the sidebar's, drawn with `drawCells` at one side so a zoom keeps it whole: a block
    in `TonePass` done, with no strike, a diagonal wave in `Primary` running (110ms a step, the snake's fade and
    glide), the waiting ring still in `ToneWait` once the turn stops with it open, and faint cells pending. It
    goes when every task is done.
  - **The sessions it opened** (`chat_children.go`): a head, chevron, "3 sessions" and at the right how many
    need the person (`ToneWait`) and how many run. It starts folded and never unfolds by itself; what the person
    did holds while the chat is open. A row is its mark, its name, what it waits on in `ToneWait` or "model ·
    branch" muted, and its age; its tooltip says the rest. Those waiting first, then working, then the rest. A row
    opens its session. Five are in view and the rest scroll inside the group, its bar in the tray's margin. While
    the box is empty the arrows walk the rows, Enter opens one (`↵` on it) and Esc folds; typing takes the keys
    back.
  - **The queue** (`chat_queue.go`): a message written while the turn runs waits here: one muted `TextSM` line per
    message, truncated, × shown only on hover; a click takes it back into the box, and ↑ edits the queue. Under
    them the count, ↑'s key cap with "edit" and Send now, a ghost `SizeXS` button wearing the Ctrl+Enter cap, which
    with Ctrl+Enter sends the whole queue, and what the box holds after it, into the turn in one message.
  A message sent waits 2s in the window before it reaches the agent (`chat_hold.go`), drawn sent with its turn
  running from Enter, so the wait does not show; Esc or Stop in that time takes it back.
- **Shell mode**: a line that starts with `!` turns the box into a faint `ToneWait` over the island with a stronger edge in that tone, the tone of a mode
  that runs unchecked, and the box's foot shows "Shell mode" in that tone in the chips' place, which do not apply
  to a command; Send stays at the right, with Enter's glyph (`corner-down-left`) in place of its arrow. The command is the
  person's, so it and all it printed are one balloon on their side (`chat_command.go`), never a call on the agent's:
  the terminal glyph in the mark's place and the command in mono `TextSM` medium, the output under it in muted mono
  `TextXS`, 20 lines and "Show N more lines". It shimmers while it runs; failed, the glyph and the output are
  `Destructive`. A command that comes back to a box holding a draft is alone in it: a muted `TextXS` line over the text
  says the draft returns once the box is empty (`composerDraft`). How long it took stands before the message's time, "2s · 14:41", and not under a second. Shift+Tab walks the mode chip's choices in the provider's order, never onto a `Danger` one.
- **Background shells** (`chat_shells*.go`): they are rows of the tray,
  a 28dp line each in the order they started, while one runs and after one fails until its × dismisses it; one
  that completed or was stopped leaves, and no chip or panel lists them. A line is the program's file icon where
  lich knows the program (`go`, `npm`, `docker`…), the terminal glyph otherwise, muted; once it failed, the
  terminal glyph in `Destructive` whatever the program, since an icon's own colors cannot say it; what the agent said it is for in medium `TextSM`, the command in mono where it said nothing; the last
  line of its output in muted mono `TextXS`, taking the room left; and its state at the end, "running · 4m"
  shimmering, "monitor · 2m" for a Monitor's watch, "failed · exit 3" in `Destructive`. It lights on `Accent`
  under the pointer, and a click opens the last 8 lines of its output under it, the tail leaving the line, with a
  ghost Stop at the right while it runs: no key presses it, since a letter typed in the box would stop a shell.
  `/tasks` opens the first one. Past three, the rest fold under a muted `TextXS` line behind a chevron, "Show 2
  more shells", that lists them all and turns into "Show less". While the turn waits on a command Claude Code can
  move, the live line ends in Ctrl+B's key cap and a muted "to the background", and Ctrl+B in the box moves it:
  the box holds that chord ahead of the window hotkey bound to it.
- **Native subagents** (`chat_subagents.go`): the subagents the agent runs inside its own process, not as lich
  sessions, get their own row of the tray while one runs: the provider's mark, "2 subagents" and a chevron. It
  stays apart from the sessions' group because none of them opens. Its panel lists them those running first,
  with no group labels, a row being muted and `Destructive` once it
  failed: the call's words, the type muted, and its state in words at the end: "running · 31s" shimmering,
  "failed · 8s" in `Destructive`, the time alone once it completed. A row takes no hover and opens nothing. A
  workflow's panel draws its agents the same way under their phases, "waiting" for one not begun. The workflow's
  line over the box keeps the `workflow` glyph whatever its state; once it failed the glyph turns `Destructive`
  and the line ends in "failed" in the same tone, never a ×.
- **The end of plan mode** is a question card (`chat_proposal.go`): the plan in Markdown over it in the
  conversation, the card's header "PLAN" and the question, and the choices as the card's rows, the last a field
  for what to change.
  The box has no edge at rest and no focus ring: the raised fill is the box, and the blinking caret says where
  the keyboard is, since in a chat the composer is nearly always the focused thing. A file dragged over the
  session (dashes) and shell mode are the two states that draw an edge.
- **Copy** is an icon-only button that shows only while the pointer is over a message, on the line of its time and
  at the left of it: for the person's message the line is at the right edge, for an answer at the left. It copies the item's whole text, an answer's Markdown source, through the
  window's clipboard path, and becomes a check for 1.5s. It has no tooltip: the glyph says it. The line is as tall with it as
  without (`chatCopySlot`), so it pushes nothing; the button is a little larger than the line and reaches past it. Texts the
  agent writes one after another in a turn, nothing between them, read as one answer: only the last keeps the
  time and copy line, and its copy takes the whole run, so the texts stand a row gap apart, not a line apart.
  The texts on the way to the answer, and every text while the turn runs, have neither: the line, empty at rest,
  set them twice as far from the row under them as from the one above. Their right click still copies.
  A right click on a message, the person's or an answer, opens its menu (`chat_copy_menu.go`, opened through
  `MenuState.OpenFrom` from the message's hover area, since a `ContextMenu` trigger clips its content and would cut
  the floating Comment): Copy, what the hover button takes; Copy conversation up to here; under a separator,
  Comment while text in that message is selected, the keyboard's way to its box; and, last and set apart on the person's own message, Edit from here. The conversation is Markdown built from its rows in the
  order they went, folded or not, never past the clicked message: each message under "## You" or "## <Provider> (<model>)", a run of
  calls as its fold's sentence, an edit as its path and lines, files by name with a line saying their bytes
  were not copied, a compaction as one line, and "(incomplete)" closing a turn still running. Thoughts,
  notices, questions and permissions stay out. Its words are the interface language's: lich types none of it
  into a session. Both copies answer with the copy button's check, no toast.
- **Edit from here** (`chat_rewind.go`, `chat_rewind_draw.go`) takes the conversation back to before one of the
  person's messages. Its menu row is there only for a provider the backend says goes back (`chat.RewindKinds`), dead
  with "while it works" or "work in the background" as its note. It asks in place, not in a dialog: a strip under
  the message, as far from it as an answer is, on the permission box's raised fill and inset with no edge, says how
  many of the person's messages leave, then offers the files changed since behind a checked box with their
  `+a −b`, dead with a spinner after its words while they are counted, a muted line when they cannot come back, or
  nothing when none changed. Cancel, a ghost wearing Esc, and Edit from here, destructive and busy until it is
  answered, stand at the right. What would leave is drawn at 0.45 (`chatLeavingOpacity`), the message itself whole.
  The strip opens in view. Then the message is in the box, unsent, ahead of a draft already there. The box is
  checked by the first count that finds files, and is the person's from then on. Asked for before the count came,
  the files stay, which the strip says in the count's place and the notice after. A refusal that
  changed nothing is a muted `TextSM` line in the strip's place until Esc or the next turn; one that did change the
  conversation is a muted notice at its end, until the next turn.
- **A message's time** is a `Text2XS` mono line in `Dim`, the window's short clock ("14:32") under a tooltip that holds
  the footer clock's full date: under the person's box at the right edge, always, led by its day when that is
  not today ("Nov 17 · 23:05", the year too past this one); under an answer's text at the
  left, its foot, only while the pointer is over the answer (with the copy button before it; the line is there at
  rest, empty, so nothing moves). The foot reads "Sonnet 5.5 · high · 14:32": the model and effort that wrote the
  answer as its own item says them (`ChatItem.Model`, `Effort`; the options are never read for it, so changing the
  model leaves old answers as they were; an empty one is left out), then the time. Its tooltip is the provider's
  name before the full date.
  Between two turns that start on different days a muted, centred line names the later day: Today, Yesterday,
  else its date, with the year when it is not this one. A message with no time draws none.

### The session's strip

An agent session's terminal, or its chat, gives up a band at its top (`sessionBandHeight`, `session_band.go`):
44, a header's 28 with 8 over and under it, so the PTY has fewer rows and nothing floats over the agent's
banner. Channels, Changes and the other screens head their islands at the same height. It follows the
session's kind like the foot's band, so the grid is resized once, and Changes over the stage does not take it
back. A plain terminal, a service's console, Home and a split carry none. The chat starts under it.

A bot's own chat heads itself as a channel does (`botStrip`, `bot_chat.go`): its look at 36, 12 from the island's
edge, its name in `TextBase` semibold and its role in `TextXS` `th.Dim`, the selector at the right, 52 tall; a chat
with nothing in it keeps the selector alone. In its terminal, and in a split's pane, it is the strip below.

The strip has no ground. At its left the bot's look, where the session is a bot's, 16 from the island's edge, then
the session's label in `TextSM` semibold, cut with an ellipsis when the room is short. At its right, 8 from the
edge, the GUI | TUI selector (`chat_switch.go`), which takes its room first: the segmented control, items h-5
with a `Text2XS` label and a size-3 icon, the view on screen in `Accent`. Only a provider `chat.Kinds` lists
gets the selector, and any session already on its chat, so the way back is always there: a Crush below 1.2.0 has the
name alone. While the agent works, or a switch is on its way, it takes no click and says why in a tooltip.

A split's pane is headed by this same strip (`sessionHeader`), at the same height, with the same type and
spacing and no hairline under it, so a session reads the same alone and in a layout. Only the pane's own controls
are added at its right, 8 after the selector: the delegates chip, then zoom and unsplit (`IconAction`, 4 apart), or
while zoomed the chip that names what the zoom hides, "2 more" muted and "· 1 waiting" in `ToneWait`. Out of focus the label turns `MutedForeground`. In a layout whose panes come
from more than one project, the project leads the muted run, "lich · Claude Code · Claude 3", and the label is
the part cut first; a layout of one project names none.

The name stays, cut with an ellipsis, 8 clear of what follows, while the controls leave it room: a pane under
about 220 wide has none, and its last control is cut off. In a narrow header the delegates chip goes
first, before the name is cut at all, as a bot's role in a pane does, shown only after a whole name; then a bot's look, once it would leave the name under 64 (`minNameRoom`),
and the project is cut to keep that much.

A terminal that does not have the keyboard (a split's other panes, any pane while a field or dialog is typing, every
terminal while the window is out of focus) draws its cursor as a 1px outline in the cursor's color; the one that has it
draws the block.

A split's panes out of focus fade under a veil of their own ground (`paneVeil`): 35% on a dark ground, 6% on a light
one, where a reply keeps 80% of its strength. Gio blends in linear light, so one share for both would wash out the
light theme. A placeholder out of focus still reads at 4.5:1.

### The session's browser

A page pane (`browser_bar.go`, `browser_tabs.go`, `browser_pane.go`) is four islands on the canvas: a row of
three, `Space(11)` (44) high whatever is open in them, and under it, a `gutter` away, the page in its own. Nothing
moves or grows when another page opens (`TestPageChromeKeepsItsPlaceAsPagesOpen`). Each island of the row holds
`RowHeight` controls inset `Space(2)`; an icon button is `RowHeight` square with a `Space(3.5)` glyph, filled
`Accent` under the pointer.

**What the row shows follows the pane's width alone**, never the number of pages (`browserBandOf`):

| The pane | The row |
| --- | --- |
| 448 or more | navigation, the pages, the pane's controls |
| 342 to 447 | the pages and the controls; Back, Forward and Reload head the `⋯` menu |
| under 342 | the front page's capsule, with no icon, and `⋯`, which takes the rest |

Under 342 the menu holds, in this order: every other page as a row with its ×, New tab, Back, Forward, Reload, the
Zoom row, Reset, Open DevTools, then Zoom this pane, Minimize and Close the browser, groups parted by a line
(`MenuSeparator`). In a short window it scrolls.

- **Navigation**: back, forward and reload, `MutedForeground`.
- **The pages**, the middle island, taking what the other two leave: the tabs in their order, then the new-tab
  button, `Space(1)` between them. The front page is a capsule: its 14px icon (corners `RadiusSM`), its title in
  `TextXS` medium, its address muted (`shortURL`), then, only when they say something, the zoom off 100% and a
  `key-round` while the page keeps its logins ("Logins are kept" in its tooltip, a click opens the project's
  Settings › Browser). The × is always up. Beside an address a long title is cut at half the capsule; under
  `Space(60)` (240) the capsule drops the address, the zoom and the key, and a click still opens the address. The
  title is `Foreground` in the focused pane and `MutedForeground` in the others. Every other page is a `RowHeight`
  square on `Raised` with its icon, its name in a tooltip; a click brings it into the capsule. The squares never
  shrink and the capsule keeps `Space(30)` (120): the pages that do not fit go behind a button before `+`, their
  number and a `chevron-down` ("{count} more" in its tooltip), `Accent` while open. It is `Space(9)` wide whatever it
  counts, so a second digit moves nothing and the capsule keeps its 120. Its list is a menu of 26 rows,
  icon and title, the × on the row the pointer or the keyboard is on.
- **Closing a page.** A middle click closes any page: the capsule, a square, a row of the counter's list or of `⋯`.
  A right click on the capsule or a square opens a context menu with Close tab and Close others (Close tab alone
  with one page), the square lit `Accent` while it is up. Close others brings the clicked page to the front. Closing
  a page behind leaves the front one where it is. Closing the last page, by the menu, the middle click or its ×,
  closes the browser, its DevTools with it. The squares carry no ×.
- **The capsule's color** is its page's icon averaged over its colorful pixels (`iconTone`), held between 3:1 and
  8:1 against the island (`siteTone`), at 0.14 on `Raised` for the fill and 0.30 for the 1px edge, in dark and
  light alike; the text takes the theme's colors. A page with no icon is gray under a globe; a DevTools tab wears
  `code-xml`, or a `ToneWait` pause while its page is paused.
- **Loading** runs a 2px line along the capsule's foot, over and over: it says nothing of how far. A page behind
  spins in its square.
- **The address** is typed in the capsule's place: a click on it shows the whole URL, selected, on a
  `Background` well edged in the page's color at 0.60. Esc drops what was not sent and gives the keys back to the
  page. A blank page and the new-tab page show the placeholder.
- **The pane's own controls**: `⋯`, expand, minimize and close, the last three in `th.Dim`. At 448 or more the `⋯` menu is the
  page zoom (its reset wears the chord in a key cap) and Open DevTools, in a menu's 26 rows under the Zoom row's
  28. Open in a window is not here: it is an
  item of the browser row's menu in the sidebar.
- **The page** is an island, `RadiusIsland`, edged only where the theme needs it (`IslandEdge`). Where the page is
  a window of the system's, the corners are cut out of it on whole pixels, without smoothing. In the dock it is a
  `RadiusLG` card with its hairline, as before. The notes bar floats over it on `ui.ElevationLow` with the
  floating ring, growing in as the composer's panels do, except on the new-tab page; while a note or a sketch
  waits it becomes the head of the notes tray, on `ui.ElevationMid`, whose Clear is red words and Send filled at
  its end.
- **What floats over the page** (the pill, the tray, a popover, the dialog) wears one line, the popover color's
  `th.On(th.Popover).FloatEdge()`, never darker than its ground, whole inside its box: a page that is a window of its own shows nothing drawn past the box cut for it. For the same
  reason the agent's cursor shows its badge there only when the badge fits the page whole.
- **A JavaScript dialog** (`browser_dialog.go`) the page holds open is a card over the top of the page, with no
  scrim, on `ui.ElevationHigh` with the floating ring, growing in as the composer's panels do: who asks, muted,
  the message and a prompt's field, the ghost `SizeIconXS` × at its top right, which answers as Esc does, and the
  buttons at the right, Cancel (outline) wearing Esc's cap and the answer wearing `↵`'s.
- **A note's popover** (`browser_notes_view.go`) opens beside the picked element, `Space(80)` (320) wide or what the page holds with
  `Space(2)` at its sides, on
  `Popover` in `RadiusIsland` on `ui.ElevationMid` with the floating ring: it floats over a website, often a light
  one, where a hairline alone is lost. `Space(3)` in and `Space(2)` between its parts: the number tag, "Note"
  ("Note 2" while editing one) in `TextSM` medium and the element in mono `Text2XS` muted on one line, cut with an
  ellipsis; the field, at least 80dp tall; the buttons at the right, Cancel (ghost) then Add note (Default, never
  white) with a plus, or Save, wearing `↵`'s cap and disabled while the field is blank, so Enter keeps nothing then
  either; Delete (`VariantDestructiveGhost`) stands at the left end while a note is edited. It has no ×: Cancel and Esc close it.
- **The notes tray** floats `Space(2)` from the page's edges. Every box in it is `Space(1)` from its edge and every
  content starts on the column `Space(3)` in: the head (Select, Draw, how many wait, Clear
  (`VariantDestructiveGhost`) and Send, the one white button), a `RowHeight` row per note, and the closing field, both note fields
  padded `Space(2)` at the sides and on the popover's ground. A row's × ends `Space(3)` from the tray's right edge. It does not name the
  session, and the tools' chords are in their tooltips. Send is never cut: where the head does not fit on one line
  Clear and Send go under, each on a line of its own where even the two do not, and a tray narrower than Send
  alone drops its key cap. While it draws, the shape (filled as Draw is, unless the eraser is on), the colors and
  the eraser stand on a line over Select and Draw, here and in the bar with nothing waiting, so that Draw stays where it
  was clicked; the tray has them beside where the whole head still fits on one line. A failed send's message stands
  `Space(1)` under the head, `Destructive`, wrapped whole.
- **On a short page** the tray stops `Space(2)` from the page's top and its head stays whole (`shareTray`): the rows
  shrink first and scroll, then the closing field, then the failed send's message, each down to one line; with no
  room for those, the rows go, then the field, and what was written is kept.
- **A note's number** is a `Space(4)` square of the pick's color, `RadiusSM`, the digits centered, wider only past
  what they need: in the tray, in the popover and on the page, where its bottom is square on the outline. The
  sketch's pencil stands in the same column. From ten notes on, every number in the tray is `Space(5.5)` (22) wide.
- **The new-tab page** is the backend's HTML, drawn with the window's tokens sent over `browser.NewTabPage`
  (`browser_newtab.go`): `Background` for the page, `Card` for the address field, `Accent` for a hovered row,
  `Border` for the field's edge and `MutedForeground` for the section labels, the commands and the ages. One
  column, 560px wide, centered, with nothing over it: the address field (42px, 9px radius, an inset `Border`) 104px
  under the page's top, then the sections, each a 12px semibold `MutedForeground` label over 34px rows with no fill until hovered. The
  tab is named New tab, its capsule shows the address placeholder, and there is no Select and Draw bar.

### Changes

The screen that takes the stage for the active session's checkout (`git_panel.go`), the dock and the footer under
it. Its line counts open it on **Changes**, its branch on Changes when there is something to commit and on
**History** when there is not; Ctrl+G toggles it. It has no ×: the way back is the button naming the session at the
header's left, and it closes when the person goes to another session or screen.

- **Two islands** (`git_islands.go`), a `gutter` apart, no rule between them and no header across the two: the way
  back, the tabs, the files and the commit at the left; the diff's actions, the branch, the push or pull, the merge
  strip and the diff at the right. History splits the same way around an open commit: the log at the left, the
  commit in a code well at the right. With nothing to pick from (nothing to commit, no commit open) it is one
  island holding the same header, as is a narrow one. The left island is resized from the gutter as the sidebar
  is, its width kept (312 for the files, 500 for the log).
- **One header line** on each island. The way back (`VariantSecondary`, `arrow-left` and the session's name), then
  the tabs (segmented, at their content's width, as Pulls'); at the end the diff's split or unified and collapse
  all while Changes has files, the branch, and the push or pull it calls for, all 8 apart. Nothing that stays
  moves between one island and two: the way back is cut against the narrower of the two left widths in every
  state, and the left island is never narrower than the tabs, nor, while the diff keeps its own floor beside it,
  than the session's whole name asks for (up to the button's 280; the wider column is not stored). Out of room the
  session's name is cut at the left and the branch at the right, never the tabs or the push. A header button whose
  words do not fit (Push, Pull, Publish, Create pull request) keeps its icon alone, 28 square, named by the words
  in its tooltip, over the reason it waits where it has one.
- **Push and pull** (`git_sync.go`) stand after the branch, and only the action the branch's
  standing against its upstream calls for: Push with the commits to send ("Push 2", Lucide `arrow-up`), Pull with
  the commits to bring ("Pull 1", `arrow-down`), or Publish (`cloud-upload`) for a branch with no upstream; even
  with its upstream, or on a detached HEAD, the header has none. The one that resolves the state stands last, filled,
  or outline while there are uncommitted changes, since Commit is then the view's filled button. Diverged, Pull
  resolves and Push is a ghost, disabled, saying why in its tooltip ("Pull first: origin/x has 1 commit this branch
  doesn't"). While one runs it is `Busy` and the other is disabled. A pull
  under a session asks first, naming it, in the dialog a checkout under a session uses; a push changes no file
  and asks nothing. A failure is a toast with git's own words. There is no Fetch button: the counts come from the
  status read, and lich already fetches origin for the base status.
- **Create pull request** (`git_pr.go`, `git_pr_view.go`) takes the place of Push and Publish, filled or outline as
  they are, once the branch is on origin, has nothing to send or bring, holds commits outside the default branch and
  has no open pull request. It opens a panel under itself, right edges level, 440 wide (the window less two gutters
  when narrower), `RadiusIsland`, content 16 from its sides: "New pull request" with the base picker at its end,
  Title, Description (204 tall, scrolls), then the sparkle, Draft and Create. An error stands over that line in
  the destructive ink, in the forge's words; a reason the branch cannot be opened as it stands, muted. While the
  agent writes, the line is the commit's spinner, which cancels, and "Writing from the N commits", the fields read
  only. The base menu filters past eight branches. Created, the header shows the state's glyph and the number in
  the state's tone, which opens it in Pulls.
- **Changes** (`git_commit.go`) is the files over the message and the Review of all of them. The first row is
  **All files**, whose box checks every file and shows a dash while only some are checked,
  then the files under their folders, each folder's name `TextXS` muted (the root's is the repository's), a folder
  holding a conflict first and whole, its conflicted files first in it, and the Review stands in the same order; a row is its box, its file icon, its name, what
  became of it and its `DiffStat`, a zero left out. Only New, Deleted, Renamed and In conflict are said, a modified
  file says nothing, and In conflict stands where the counts would. A click brings the file's card up, open, in the
  Review. A file's box is the index itself (checked while it holds the file), a conflicted file's box is disabled
  with why in its tooltip.
- **The commit's card** is the composer's shape: raised, `RadiusIsland`, the message bare and growing with the
  text, then a foot with the ghost sparkle (Lucide `sparkles`) that has an agent write it, git's first line in
  `Destructive` after a failure (the rest in its tooltip), and Commit, never white, counting its files, with its
  keys after the text; disabled, it says why in its tooltip. While the agent writes, the field is read only and the
  sparkle is the kit's spinner, which cancels.
- **A merge in progress** takes the commit's card away, since Commit merge ends it, and keeps a message already
  typed for after. Its strip is over the diff, on the diff's island:
  raised at `RadiusLG`, a dot in `ToneWait` (`TonePass` once
  nothing is left), "Merging x into y" in semibold and the files in conflict in `ToneWait`, both at the buttons' `TextXS`, then Abort
  merge (ghost)
  and Commit merge. While it asks before aborting, the strip is tinted `Destructive`.
- **An island under 860** holds the files or their diffs, one at a time, as Pulls does: the branch and the split
  leave the header, a file's click opens its diff, and a row over it goes back to Files, says which file the diff's
  top is in ("1 of 4") and collapses all.
- **With nothing to commit** the screen is `EmptyState`, a check and "No uncommitted changes". A folder that
  stopped being a repository keeps the screen, with one line saying so.
- **A conflict** (`dock_review_resolver.go`) takes the whole island, the screen's header included: each side
  needs the width a column beside the files cannot give. × and Esc return to Changes, where the conflicted files,
  Abort and Commit merge are; what was resolved stays. An open menu or dialog takes Esc first, and so does the
  Result while it has the keys and more than one cursor. In the strip over the files, Abort and Commit merge go under the text
  where the two do not fit on one line, the abort question's two buttons as well. One header line (the file's icon, name and folder,
  "N conflicts left" in `ToneWait` while there are any, previous and next, Apply, and × since it closes one
  thing), then this checkout, Result and incoming side by side, each a code well under its own title row; a title
  row out of room leaves the side's role out rather than cut it. Each side's Accept stands over the side it
  accepts and "Apply N changes" over Result; there is no strip at the foot.
- **The conflict's amber** is `Theme.ConflictFill`: the `ToneWait` mixed into the ground on dark, a pale yellow
  derived from it on light, where the same mix reads as peach. An open conflict's lines take `ConflictShare`,
  past the other chunks.
- **History** (`git_log.go`) is the log, the whole width with no commit open, under a search field (raised
  fill, no edge, 28). Author, Date and Path are a
  line of their own under it, shown by the filter icon and while one of them is set; the icon is then lit, and a
  click clears them. A click on a commit opens it beside the log (`git_detail.go`); a click on the same commit shuts
  it. The commit is one list: its subject, who, when, hash and refs on one muted line with the
  commit's total `DiffStat` at its end, the message, the files. A file's diff takes that list's place, a back arrow before its name.
- **A log row** is the graph, the subject, then the commit's one ref right after it (Lucide `git-branch` or `tag`
  and the name in mono `Dim`: the graph has the color), and who and when at the right: when in a fixed column, who
  as wide as the name, up to 96, so the subject has the rest. The author is left out of a row narrower than 400. The ref is laid out first, so a long subject is cut short of it.
- **The graph.** Lanes 12dp apart, 2dp lines, a lane changing lanes on an S curve. A commit is a disc of radius 4
  on a 2dp halo of its row's own ground (rest, hover or selection), so a line stops short of it; a merge is a
  hollow ring; HEAD wears a second ring 3dp out. The lanes' colors are the one exception to "color encodes
  state" (see Semantic color).
- **The branches** (`git_refs.go`) open from the branch in the header: a field that finds one or names a new one, the
  branch HEAD is on first with its check, the other local ones by their whole name, then Remote branches and Tags, shut
  until clicked or until something typed is in them. A click goes there: a checkout, or the session on the branch, whose
  name stands at the row's end; a tag shows its history. Everything else a ref offers (Merge, New branch from here,
  Rename, Show its history, Delete) is in the row's `⋯` and right click.

### Pulls

Two islands a `gutter` apart: the list (320) at the left, the pull request being read at its right.
The gutter is canvas, with no rule, hover or click in it; each island is a `th.Island`. Under 860 it is one island, one at a time, the list, then the pull request behind a back button. The
account gate has no list, so it is one island over the whole screen; the screen still being read keeps both.
The screen opens on the pull
request of the session's branch, else the last one read in this project, else the first of the list; filtering
never closes the one being read, and with none to read the right island is there and blank.

Every tab is one list in that pane, a 28 line a row (`pullsLine`): the state's glyph in the node column (18), the
text after it (`pullsTextX`), the facts in muted `TextXS`, who and when in columns at the right, the age mono `Dim`.
No card, rule or zebra separates the rows; a group is a muted heading with its count (`pullsHeading`) and
the space over it. A line out of room drops its last facts first and cuts the title last (`lineText`). A line that
stands for the whole list (loading failed, nothing there, `gh` signed out) starts 16 from the island.

- **The list is sorted by what each one needs** (`needOf`): Ready to merge, Needs work, In review, Drafts; a group
  with nothing in it is left out, and Closed and Merged have no groups. A conflict or another block on the merge is
  Needs work, its × in `Destructive`, or In review under the dashed circle where it waits on something else. A
  merge still being worked out draws the dashed circle for the check, keeps its group and says nothing. A row is
  the state's glyph, the title and the number, filled for the one being read (for the keyboard's cursor once a key moved it). Its tooltip card, at
  the row's right (under it when the list is alone), holds the whole title, the reason in its tone (a failed
  count, Changes requested, checks done of all, Conflicts with the base), then branch, author and age, then checkout, fork, checks passed
  and approval where there are any. Over the list, the filter (raised fill, no edge, 28) takes the room, then the
  state picked and a `+` for a new pull request. No screen the rail opens has a ×.
- **The head** is two strips: the title with its pencil, number and diff size, the actions and `⋯` at the right
  end; under it the tabs (Conversation, Commits, Files, Checks), segmented at their content's width. Tabs never
  shrink or cut. The actions are what the state calls for (Fix, Send open threads, Submit review), Go to session
  and Merge, all secondary. On a pane under 760 they take the line under the title, so the loading head, which
  cannot know how many there will be, stands as tall; on a wider one they go under it only where the title would
  keep less than 300 beside them. `⋯` stays on the title's line. A pull request that is over keeps a disabled
  ghost naming how it ended in Merge's place. The loading head is laid out by the same code (`pullHead`), so
  nothing moves when the read lands. Under it, the loading Conversation already has the session and checkout lines
  where the list's row or the checkout's chip names the branch.
- **Keys**: `j`/`k` and the arrows move the list's cursor, Enter opens it, `/` goes to the filter, Alt with an
  arrow steps the pull request along the list. Esc closes an open log, goes back to the list where it is out of
  sight, else leaves the screen; with the tour up it is the tour's. In the filter it empties the field, then lets
  the keyboard go, and opening a row takes the keyboard from the field.
- **What is typed into a pull request stays with it**: comment, review summary and the pending comment being
  reworded follow the pull request, never the box on screen. The branch's pull request read late opens then,
  unless the person has chosen one, is typing or has a dialog or menu up.
- **Conversation** opens first, with the facts in a column (260) at its right, a line each (`factLine`):
  branches, conflicts, checks, a reviewer with what they said, the sessions and checkout it has here. A fact it
  does not have is left out, never "none". The facts stand still while the conversation scrolls; a window that
  shows one side at a time, or a pane under 760, puts them on top. The first message is the description, by whoever opened the pull request, with no `⋯` and
  out of the tab's count; with none it says so in one muted line. The head's pencil edits title and description,
  the box open in the message's place and down to `Space(4)` from the island's foot, its text scrolling inside it
  and the panel not at all, and nothing is said under it until the edit closes. A window too short leaves it its
  floor (`editorMinHeight`), and the panel scrolls. While the comments are read, or when the read
  fails, the skeleton or the error stands where they will, under a description that does not move. A merge
  request ends at its description: lich reads no GitLab threads, so it has no count and no comment box.
- **What is said** has no box around it when it is to everyone: an avatar (24), `Space(2)`, the name and age, the
  text under them. What is said about a file's lines is a card where that text starts (`talkCard`): the `Card` fill
  with no edge, its head the fold, the file, the lines and the folder (folded, what the thread opens with), then the
  code in a well and the talk at `Space(3)`. A reply stands in by an avatar and its gap, with no line joining it to
  the comment it answers. Reply is a 28 field at rest under the talk, with Send to session and Resolve at its right.
  The comments of a review not sent yet are cards of the same shape, and so is the box for a comment on the pull
  request. An entry's own actions are in a `⋯` under the pointer. A box being written in (`writeBox`) has no field
  in it, `Textarea.Bare`, and is filled with what it does not stand on: `Card` on the screen, `Sidebar` in a
  card.
- **Files** gives each file a header on the island and its code in a well (`codeWell`) under it, ending 8 from
  the island's edge (the scrollbar lies over that gutter). Where the tree would leave the diff under 480 it starts
  hidden; the toggle shows it, and that choice holds while the pull request is in view. The tree at its left (240)
  is rows of a list
  (`filetree.Rows.LayoutList`): 28, the interface face, the file the diff stands in marked (the one clicked while
  the diff cannot scroll it to the top). Its threads, pending comments and the box writing one are the
  conversation's cards between the lines, without the file in their head; on light, a card inside a well is the
  island's white with a `Border` edge (`Theme.CodeCard`). The Review on Changes keeps the header inside the card.
- **Checks** are grouped Failed, Running and Passed. A finished job opens its log in the same tab (`pulls_log.go`):
  the checks stay in a column (240) at the left under All checks, and the log is a code well at the right,
  its steps (GitLab's has none) folding lines with the failed one open and scrolled to its first error. The log's text is mono
  `TextXS` in `Soft`; only what the runner marked an error or a warning takes a tone. A narrow island shows the log alone
  with a back button. A check with no log to read here opens its page.
- **Viewed is kept** (`pulls_viewed.go`): a file ticked comes back ticked and folded after a restart while its diff
  is the same. One whose diff moved comes back unticked and open, "changed since your review" in `TextXS`
  `ToneWait` after its path, and the Files bar's left says "2 files changed since your review on Nov 24", muted
  `TextXS`, only while there is one. There is no switch between "all changes" and "since my review": the moved
  files open by themselves, the rest stay folded.
- **A run of commits** (`pulls_commit_range.go`): a ghost `SizeXS` chip at the Files bar's left, "All commits",
  "1 commit" or "3 commits", opens a dropdown panel: All commits with the count, space, then each commit
  oldest first, a check in a `Space(4)` column, the short oid in mono muted, the title and its age at the right;
  the row under the pointer ends in Shift's key cap (`⇧`) with "range", where the key acts, and no line under the
  list spells it out. A click picks one commit and shuts the panel, Shift+click stretches a contiguous run and
  keeps it open. While a run is shown the chip names it, with an ✕ back to all
  of them, and the bar says, muted, that comments and Viewed are off, and the line menu offers only adding the file to a session: the run's lines are
  not the pull request's. On a Commits row, a ghost "View changes" shows under the pointer and opens Files on
  that commit alone; the row's click still opens its body.
- **States are glyphs** (`pullState`): Open, Merged, Closed, Draft, Approved and Changes requested are
  a glyph in the state's tone, each word the glyph's semantic label; a branch with nothing in the way of a merge
  says nothing. A draft is muted, on a list row and in the head alike, since amber on a row is the verdict waiting on its reviewer.
- **Actions** stand at the right. In a comment, reply or edit box, Cancel then the action, which wears
  Ctrl+Enter's cap (`ctrlEnterCap`, Cmd+Enter on macOS) or `↵`'s where Enter sends. A thread's are ghost `SizeXS`
  beside its reply field: Send to session, then Resolve, which folds it away. A pending comment's Edit and Discard are the
  same small neutral ghosts: what Discard drops was never sent.
- **A pull request linked by hand** (`linkpr_panel.go`): the session's card menu has Link pull request…, a
  `DropdownPanel` (`Space(75)` wide) with one field for `#N` or a GitHub or GitLab URL, Cancel (ghost) and a
  primary Link disabled while the field is empty, not a dialog. The linked pull request wears the `link` glyph
  on every badge of the session; the same card menu holds Unlink pull request (Unlink merge request on GitLab),
  which hides the branch's own as well, until it is linked again.

### Usage

The app rail's `activity` button opens Usage over the stage (`usage_screen.go`). It is islands, `gutter` apart,
and no outer one: the header (title, then the project and period pickers as ghost `SizeSM` buttons, no ×), four
totals, the chart, By provider (312), the table and Plans (312). The header stays; the rest is one scroll, and the
table's line takes what is left of the window. A body narrower than `usageSplitW` puts the totals two by two,
By provider and Plans on one line (stacked under `usageHalfW` each), and the table last, as tall as its rows.

- **Gray, but for the providers' marks and a plan's state.** This period is `Foreground`, the period before
  `usageBeforeInk`; the ring and its list wear the marks' colors (`th.Soft` for a mark with none), its slices cut
  square and 2 apart.
- **A total** is its label, the figure (22sp) with the change in a gray chip, never green or red, what it leaves
  out (`Text2XS`, `th.Dim`), and the period in ten bars at the right, which give way before a figure is cut. A
  change, the gray bars and the legend need lich to have been recording on the first day of the period before;
  short of that the chart is one bar a day.
- **The chart** is a pair of bars a day, a week past 30 days (counted back from today, the oldest short), three
  steps of a round number and up to five dates that never meet. The segmented control at its head picks Cost,
  Tokens, Sessions or Hands-on, which By provider, the table's shares, order and strong column follow. The column
  under the pointer is `Raised`, its card naming the day or week, its figure and the one before, at the plot's top
  beside that column (to its left, or to its right where the left has no room) and inside the island. Short of room the
  legend goes, then the control takes a line of its own.
- **The table** is one segmented control, Project, Model, Bot, Provider, its column heads on the same line (under
  it where they do not fit). A row is `ui.RowHeight`, no fill: the name on the title's 16, the share's bar and
  percent, then the columns, each as wide as its widest. Model has no hands-on column. A figure the provider never
  reports is a `th.Dim` "—" whose tooltip says why, never a zero.
- **Plans** is every signed-in account in one island, 12 apart: mark, name, plan, then a `ui.GaugeRowStyle` per
  window. The pickers never change it.
- **No cost** (readout off, or nothing priced): the Cost total holds Count cost, or a "—" over how many sessions
  are unpriced, and Cost leaves the control and the table. The chart opens on Tokens.
- **The other states.** The first read is the same islands with bars in place of figures. A failed read is one
  muted line in an island; a period with nothing counted is an `EmptyState` in one. Plans stay beside or under it.

### The editor

A file opened from the Code tab, a `path:line` in a terminal or an
agent's `show_code` takes the whole stage, in place of the session, as a service's console does
(`stage_editor*.go`). The dock stays beside it, its Code tab the tree and the search.

- The editor stands on the island's `Sidebar`, never on a terminal's ground. Its strips and the code are boxes
  `Space(2)` from the island's sides, `RadiusLG`, `Space(2)` from the box under them, and every word starts on the
  column `Space(4)` from the island's edge: a box's `Space(2)` plus as much inside it, the header's inset, a
  notice and the Vim line.
- The header is a screen's: a `RowHeight` line inset `Space(2)`, `Space(4)` at the left. The file's glyph, the
  folder in `th.Dim` and the file's name in `Foreground`, both mono `TextXS`, and the unsaved dot (`ToneWait`, 6px)
  after the name while the text is not the disk's: between an edit and its save, or while a failed save or a disk
  change waits. In a short room the folder is cut from its start, "…native/", and the file's name is always whole.
  At the right, `Space(3)` clear of the name, the language server's counts and name, `TextXS` mono in `th.Dim`, then, for a
  Markdown file, Split and Preview in a raised track as a segmented control. There are no Undo or Save buttons: the
  editor saves itself (`autoSaveDelay`, 1 s after the last edit, and at once when it is left), and Ctrl+Z and
  Ctrl+S stay on the keyboard.
- The code stands in a well (`Background`, `#f6f6f7` in light), the backdrop over it. A 1px rule in `Border` runs
  down it on the gutter's last column (`Geometry().GutterWidth-1`), between the line numbers and the code, the usual
  half cell before the text: the one rule inside a view the space rule leaves. The `ToneWait` mark of a changed
  line stays in the gutter cell, left of it. A line the user changed since the file was read or saved wears a
  `ToneWait` strip down its gutter cell, and a run of deleted lines marks the line that took their place.
- A rendered Markdown page is on the island, no well, at most `markdownWidth` (720) wide and centered.
- A file that cannot be read is one muted line where the file would start, with Open and Show in folder under it.
- The cursor's line, and no other, ends in its blame, `blameGap` (32) past the code: "author, age · summary"
  or "You · Uncommitted changes" for a line not committed or not saved, `TextXS` in `MutedForeground`, leaning
  as italic (Onest has none, so it is sheared, `oblique`), cut with "…" where the code area ends and left out
  under `blameMinRoom` (80). Its tooltip is the short hash and full date, the author, then the whole message.
- An agent's note is a raised strip under the header, over the code, naming its lines: the editor hangs no widget
  under a line. It is the provider's glyph, who wrote on which lines in `th.Dim`, then what it says.
- **A comment for the session** (`stage_editor_comment.go`), from the menu over selected lines, is written in the
  chat's comment box (`comment_box.go`, see The chat view) by those lines, which stay lit; no code moves for it.
  - **The box** stands 3 under the last line, its left edge on the code's first column, and 3 over the first line
    where it does not fit under. It is as wide as the code where that is under `Space(120)`. It scrolls with its
    lines and stops at the code's edge once they leave. + (Add to batch, Enter) is off with no words, as the arrow is.
  - **Added**, the lines keep the chat's mark, `Theme.Code.Selection` at half strength (`markdown.MarkAlpha`), until
    the comment is sent or removed. A click on it opens the box again. The mark, and the lines sent, follow edits.
  - **The bar** of the comments waiting (`commentBatch`) stands at the editor's foot, on the strips' edges, under
    Vim's line. There is one bar at a time: the dock's Code tab draws it only while no file is open.
  - **Sent**, by the bar or alone by the arrow, only the marks of what went leave, and a toast names the session,
    with Show. Refused, the comments stay in the batch. One reworded before the session answered stays either way,
    with its new words.
  - Esc or a press elsewhere closes the box and keeps a new comment's words for the next Comment on the same lines.
    On a comment already in the batch a press elsewhere saves the edit, as does the editor leaving the screen or its
    file closing; Esc does not, and keeps it for when the mark is clicked. An edit with no words left changes nothing.
- A disk change under unsaved edits is a strip under the header tinted `ToneWait` at `editorBannerTint` (0.14): one
  sentence, then Keep mine and Reload, both Secondary, the two ways out of the warning weighing the same
  (`stage_editor_disk.go`). Under them, in the same box, the diff of what the disk changed since the read on the
  code's ground, unchanged runs collapsed to git's three lines of context, as tall as its lines and at most
  `diskBannerDiff` (240), so the code stays in sight.
- Another file or Close asks nothing: the text is saved first. Only a failed save or an undecided disk change
  asks, in a dialog: Cancel (ghost), Discard (destructive), Save (Default, never white).
- A Markdown file an agent left in the session's artifact folder (the dock's Artifacts tab) opens in the same
  editor, on the stage and already rendered, read only: the header carries a muted `lock` glyph after the name,
  "From the agent · read only" its semantic label, nothing is saved and the unsaved dot never lights, the source view takes
  no edits, and the context menu that hands lines to a session is left out. Its row in the sidebar is the file's name
  like any other, closed from the same menu.
- In the sidebar every open file is a row under the session working in its checkout, in the order opened: the
  file glyph and the file's name in mono, the unsaved dot after the name, lit as an active session is while that
  file is on the stage. Opening a file already open lights its row; each file keeps its own editor (text, cursor,
  scroll, Vim buffer) while another is on the stage. The row carries no button: a middle click closes the file, and
  its menu holds Close, Close others and Copy path. Ctrl+W over the editor closes the file on the stage, its
  neighbour after it (else before it) taking the stage; the last one closed gives the stage back to the session.
  With Vim on, Ctrl+W stays Vim's, and `:q` closes the file. In the rail each file is the glyph in the card's
  32px square, the path and the unsaved state in its tooltip.
- Several places for one name (a definition with more than one answer, the references) open godemirror's location
  list under the word, in the completion menu's popup colors: a header in the person's language ("3 definitions of
  Writer"), then a row per place with its path from the checkout, `:line` and the line's code. With Vim on, a list
  Neovim would open in its quickfix window opens there instead, and the list keeps its keys from Vim while open.

### The Welcome

The first launch's screen, and the menu's Welcome after it (`welcome_view.go`, `welcome_grid.go`). It covers
the window's whole content under the top strip, which keeps the window's controls: one island of `Background`
on the canvas, inside the `gutter`, as the screens under it are, never a box floating in the middle of the UI.
It takes every press and the focus off what is under it, cuts a browser page under it (`coverPages`), and
Escape, Enter, Continue and Skip for now close it, the first launch included. A sign-in dialog it opens draws over it and
has Escape first. It is a poster, so its margins run past the spacing scale: `Space(12)` round the intro and
under the books' last line, `Space(8)` before a book.

- **The agents found on this computer come first**, the ready ones before the rest of them, and the order holds
  until the Welcome closes: nothing moves under the pointer when a sign-in or an install lands. It is fixed once
  every found agent's login was read, the books waiting up to `welcomeOrderWait` (2s) for that.
- **Two columns, laid out for the room there is.** The books take half the island or two 328dp cells, the
  larger; the intro the rest. With less than 360dp left the intro goes, and its foot (Continue) ends the line
  under the books. Cells share the island's height and center their row in it, each at least `Space(6)` taller
  than its book; a window too short for that scrolls the books, cut `Space(3)` over the line under them.
- **The intro**: the logo at the largest whole pixel that fits, up to 5dp; the title at 44sp, the line with
  lich's name muted, where the language puts it; the line under it in `TextSM` muted; then the way out at the
  left, `SizeSM`: Continue, the view's one `Primary` button wearing `↵`'s cap, once an agent is ready, and before
  that Skip for now, a ghost one whose words start on the title's column. They are two buttons, so no click is
  shared by them. Esc closes it too, as it closes every
  dialog, and no line says so. The way out and the books' hint stand on one line.
- **A cell is a row, not a card**: cells, and the intro and the books, stand apart by space, no fill at rest. The
  book at 3dp a pixel, then the name in `TextBase` semibold, the state in one `TextXS` muted line, a check in `TonePass`
  before Ready, or before Default in medium on the default's book, the word in `Destructive` for a failure, whose whole line is in the
  tooltip, and the state's one action as a `SizeXS` `VariantSecondary` button. A terminal sign-in with no project to
  run in says so in the state line, never a disabled button.
- **Choosing is the cell itself.** A ready book that is not the default is the whole cell's click, hovered
  in `Alpha(Accent, ghostHoverFill)` with its gem lit. The line under the books says how to choose only once two
  are ready; a short window takes the room under it for the books first.
- **The pixel art is symbols painted with tokens** (`native/grimoire`), the chat flame's four and 5:
  1 `Accent`, 5 `Accent` toward `MutedForeground` at 0.45, 3 `MutedForeground`, 2 `MutedForeground` toward
  `Foreground` at 0.55, 4 `Foreground`; a gray theme draws gray books. Every frame is a function of
  `gtx.Now` (a journey from the time its move was seen, the flame and the logo from the clock), never a
  goroutine that sleeps, so a test reaches any frame.

### No project open

The stage with no project on screen, and Home with no session in it (`home_start.go`), which is what a new
workspace opens on: the start screen's canvas, the whole island in the backdrop's field with the mark in its
dots, moving as a new conversation's does, and hushed behind the mark, the title and the buttons (`hush`). No dock
and no footer. The Basics tour's step to open a project waits under it, since the screen says the same, and the tour
goes on once one opens.

- **The block**: the mark, the title at the start screen's question size, then Open folder… (`VariantDefault`, the
  one action the view exists for) and Add server… (ghost), centred in a column of at most 480dp.
- **Recent** under them are the `+` menu's recent projects on one card: `th.Popover` with a `th.Border` edge,
  `RadiusXL`, its rows `Space(2)` from its edge and their text `Space(4)` in. With none there is no
  card. A row is a `NavRow`: the folder, `server` or `folder-x` glyph, the name in medium, the path in muted mono
  cut in the middle where it does not fit, and only then whole in a tooltip, then the server's name and "relocate" where they apply.
- The block stands where a full list would put it, so a list that lands late moves nothing above it. A window too
  short for it goes without the mark.

### A project with no session

The stage with no session on it (`start_screen.go`), in the Sessions list with every session in a layout too: a new
conversation's screen before any session exists. The same field, mark and question, over the chat's composer at
the same place, so the first message only runs it down. Nothing reaches the backend until Send, which opens the
session and sends the message. No dock change, and of the footer only the changes item: the line under the box
names the server, the project and the branch, the branch a click into Changes under the kit's ghost hover fill and a
"Review changes" tooltip, both grown outward (28px tall) so the line keeps its place; the server and project
are text. No text lies on the field's dots: the question (here and on a new
chat's start screen), the no-agent title and line, New terminal and the agent beside New session each stand on a
patch of the island's own fill, with no edge, as the line does.

- **The box** holds "+", the agent, the model and effort, and Send. The agent is picked only here, since a session
  never changes it: the ones New offers, "Default" muted by the default, then "Set up agents…". Model and effort
  are what that agent's last chat listed, this session's alone, never a setting; with none listed, no chip. No
  mode: the first message runs on the agent's default. `@` and `#` complete from the checkout; `/` waits for an
  agent.
- **One line over the text** says "Starting <agent>…" while the session is born, typing going on into its box, or
  why it could not be, in the destructive ink, the text, files and picks back in the box.
- **Where the session would open in its terminal**, by Settings or for an agent with no chat, a
  `VariantSecondary` New session takes the box's place, the line centred under it; the agent with no chat keeps
  its picker beside the button.
- **Recent** (the new chat's card) stands under the line, this folder's and agent's, and leaves while something is
  typed. A click opens that session again.
- **No agent**: the mark, "No agent on this computer" or "No agent on <server>", one muted `TextXS` line, then Set up
  agents (the Welcome) beside a ghost New terminal, or "Install an agent on <server>".
- Each project keeps its own box. A session born elsewhere takes the screen, and a toast says the unsent message
  is kept.

### Remote servers

A project on a server is a tab like any other, and the window says which machine it is on in one mark, used
wherever the project is named: the Lucide `server` glyph and the server's name in `TextXS` muted mono. Nothing
else changes: a remote project has no color, badge or border of its own.

- **The tab** (`topbar_tabs.go`) puts the mark before the project's name: the glyph at `tabGlyph`, `tabHostGap`
  (1.5 steps), then the host. The mark's width comes on top of the `tabWidthMax` ceiling (`tabNatural`). A strip
  too full for every name drops the host first and keeps the glyph (`hostless`); the name is cut only after. The
  tooltip's card is the name over `<ssh destination> · <path on the server>` in mono. While the window has no way
  to the server (reconnecting, or given up) a spinner takes the glyph's place.
- **The cover.** A project whose server dropped has a stale stage, and a terminal there would type into nothing:
  its stage shows one centred spinner line, "Reconnecting to <server>…" (`serverCover`), on `Background`. Only
  that server's tabs get it; local tabs and other servers' are untouched.
- **No agent there.** The start screen of a project on a server whose lich found no provider installed
  (A project with no session) opens Settings › Providers in that server's scope, and goes the moment one provider
  is installed there; a local project never shows it.
- **The Open project menu** (the `+`, `topbar_open_menu.go`) is 360 wide, 240 with nothing closed. A search field comes first, 32 high and
  bare with the `search` glyph, with the focus on it; a full-width rule; the closed projects, the five newest while
  the field is empty and every match of every server while it is not; a rule; then Open folder…, one "Open folder
  on <server>…" per saved server and Add server…. No group has a title. With nothing closed the field and the
  project rows are gone. A search that finds nothing says so in one muted `TextXS` line where the first row was.
- **A project row** is one `NavRow`, `RowHeight`: the `folder`, `server` or `folder-x` glyph at 14, the name, and
  at the end, in `TextXS` `Dim`, the folder it is in, or the whole path where the last folder is not its name,
  behind "<server> · " for one on a server. A place that does not fit is cut in the middle and whole in a tooltip.
  A project whose folder is gone is in `Dim`, "relocate" in medium after its place.
- **What a search finds** stands in this order: names starting with what is typed, names holding it, matches in
  the path alone, and folders that are gone always last; within each, the last closed first. Case folds as the
  store's does. With nothing typed the order is the closing one.
- **The lit row** is the accent fill, on the first project until the arrows or a moving pointer choose another, which
  a late server answer then leaves lit. A project's carries the `↵` cap, and a gone one's name takes the place's
  tone there. The arrows go round every row, actions included, and Enter opens the lit one, a project only once
  the list answers what is typed. The command palette closes the menu.
- A server's row carries at its end a `TonePass` dot once connected or a spinner while it connects. Where ssh
  cannot do it (`serversOff`) Add server… stays at `rowOffOpacity` with the reason in its tooltip, instead of a
  connect that fails with a toast.
- **The bell** opens beside the rail, 320 wide. What waits comes first, then what finished. A row is a 24 column,
  the name and, muted `TextXS`, the project and what it asks in one line (" · "), whole in a tooltip at the right:
  a post with all its lines, cut with "…", without the `**` and backticks it was written with.
  A finished turn says in place of an ask what the agent said last, after the " · ", its Markdown off, on two
  lines at most and cut with "…"; with nothing said the row is the project alone. The preview starts at the first
  paragraph or list item and leaves headings and tables out; a message with neither paragraph nor list shows its
  first heading, else its code, and one that is only tables shows nothing. The column, the host and the
  × stay centered on the name and the first line under it. The sidebar's session tooltip shows the same words
  between its title and where the session works, `TextXS` in `Soft`, two lines, only while the turn is done.
  The column holds a waiting bot's face in its waiting pose, still, else the status glyph at 16. A bot seated in a
  channel is "<name> in <channel>". Past the window's height the rows scroll and the title stays.
- **The bell** marks a server's session with the same host, muted mono, before the dismiss button. A local item
  has none. The needs-your-input toast ends its lines with the mark, the `server` glyph and the name, after the
  project's, and a local session's toast has no such line.
- **Add server** (`servers_add.go`) is one dialog of two fields. **Host** takes a `~/.ssh/config` host or
  `user@host:port`; as it is typed, up to `hostRows` (5) matching hosts list under it as popover rows, `Space(1)`
  below the field, the name at the left and `user@hostname` in muted mono at the right, giving way to the name, a
  click filling the field. A muted `TextXS` hint under
  the field says the two shapes. **Name** is optional and its placeholder is the host. The description says lich
  connects over the person's own ssh and installs itself there if it has to: the dialog writes a binary to
  another machine, so it says so before Add. A refusal is a `Destructive` `TextXS` line under the fields. Cancel
  (ghost) and "Add and connect", which wears `↵`, is `Busy` while saving and is disabled while Host is empty; it
  hands over to Open folder on. Edit… is the same dialog on a saved server, titled "Edit <name>", with no
  description, "Save" in place of the action, and it connects nothing.
- **ssh's questions** stand over the dialog that asked, which is hidden while one is open (`servers_ask.go`). A host
  key seen for the first time is "Trust <name>?" with a line saying to check the key with whoever runs the host,
  the key's type and fingerprint in `TextXS` mono under it, and "Trust and connect" (no key cap: Enter
  confirms nothing there). A password is "Password for <user@host>" over a masked field with focus; any
  other secret is "Sign in to <name>" with ssh's own prompt in mono over the field. Both end on "Connect" with
  `↵`. Cancel is ghost, and an answer is given once.
- **Open folder on <server>** (`servers_open.go`) is one dialog in two states. While the connection comes up its
  description is the ssh destination and its body is the steps (`servers_steps.go`), one `TextSM` row each:
  Signed in over ssh, Installing lich, Starting lich. Each has a mark at the left: a spinner while it runs, a
  `TonePass` check once done, a blank while still to come, which also mutes its label. Installing is listed only
  when this connect goes through an install, and carries "received / total MB" in muted mono at its end. A
  failed step takes a `Destructive` `x` and label, with ssh's error in its tooltip and nowhere else, and the
  primary button reads Retry in place of Open. A failure before any step can carry it is a toast. Ready, the body
  is a mono path field over the folders of the directory it names, the field focused and starting at `~/`: up to
  `folderRows` (6) popover rows, a folder glyph and the name, narrowed as the name is typed (hidden folders once
  it starts with a dot), the one under the keyboard's cursor drawn lit (`PopoverRowStyle.Lit`) and carrying `↵`.
  While the directory is read, three skeleton rows stand there (`rowsSkeleton`); one with no folder at all says "No
  folder here." (hidden ones count), and one where nothing starts with what was typed "No folder matches."
  (`toolsNote`). The arrows
  move the cursor, Enter or a click goes into the folder, and Open takes what the field names as a
  project on that server and puts its tab on screen. Open is `Busy` while it adds; a refusal, or a directory that
  cannot be read, is a `Destructive` `TextXS` line under the list, and a refusal stays while the next one is read. Cancel is ghost. A project whose folder is gone
  opens this same dialog, its description naming the project and where it was, and Open repoints it there.
- **Outdated** is a confirm that replaces Open folder on when the server runs another lich: "Update lich on
  <name>?", the version and how many sessions updating ends (or that they could not be counted) as its
  description, Cancel ghost and Update `Destructive`, since it ends them. Cancel closes both dialogs.
- **Dead here.** What opens on this computer is dead for a server's project, by the rule in What goes where: the
  card menu's Open in › Editor and File manager and an artifact's Show in file manager keep their row with "not
  on a server" as the note, while Open in › Terminal stays, since it opens a shell there. On a binary file Open in
  default app and Show in folder are disabled `SizeXS` buttons with "Opens on this computer, and this file is on
  a server" in their tooltips.

### The guides

A step is a floating panel (`tour.go`): the title with × at its end, the body muted, what a waiting step expects
by a `ToneWait` dot, then the progress in mono and the actions, `Space(4)` from every side. The × is there on
every step: the card floats over the window, it is not a screen the rail opens, and on a step with Back and Next
it is the one way out for the mouse. Escape leaves from any step too.

### Toasts

Toasts belong to the window, never to the composer: they stand in its bottom-right corner on every screen. There is
one stack, the `gutter` and `ElevationMid.Reach()` over the right footer's right side and ending at its right edge, or
over the stage's foot at the window's edge where there is none (`layoutToasts`), so a toast's shadow ends before the
footer. Where a chat's column reaches the corner, the toast covers Send while it is up. A toast is a floating panel
380 wide, `RadiusXL`, `Space(3)` of padding, on `ui.ElevationMid`, `Space(2)` from the next. Its content is a 14 glyph (info muted, success `TonePass`, warning
`ToneWait`, error `Destructive`), the title `TextSM` medium, the description `TextXS` muted, and under the text,
starting where it starts, the buttons at 28: secondary ones lifted, the action strong. The stack grows upward, and a
toast comes in and leaves by the bottom edge. A screen keeps its actions at the right of its header, so nothing the
window raises stands in the top-right corner; a question that waits for an answer goes on the same stack as a passing
note, not in a corner of its own. The stack stands over a session's browser page too: the page, a window of the
system's, is cut under it (`floatingBoxes`), as under the sidebar's and the dock's peeks.

**An error stays until it is closed** when what the person asked for did not happen, or when it leaves them something
to do: a push that failed, a branch that was not checked out. It carries a × (`SizeIconXS`, ghost, muted) at its top right,
level with the title, unless one of its buttons already dismisses it. It goes by itself only once its cause is solved.
The same failure again updates the toast that is up and never stacks a second: a toast with no `ID` is matched by its
title, and one whose title does not name what failed takes an `ID` with the reason in it, so that two different
failures both stay. An error lich retries by itself still runs out, and the other kinds of toast keep the time their
caller gives them.

**A toast saying a channel's member needs you** is not raised over that member's wait row or box: while either is on
screen, nothing covers it and the window has the focus, the toast goes.

**Errors that pile up** stand behind the newest, two edges showing over it. Under the pointer the pile opens every
toast, not only three, and so does the keyboard on one of its buttons; one that does not fit the window's height
comes forward as those in front are closed, and the three it shows at rest are always among them. Closing
the front one from the keyboard brings the next forward with the focus on its ×.

### Body

Settings is two islands: the nav (232px) and the pane, a gutter apart (`settingsScreen.islands`). The nav's scrollbar stands in the 8 beside its
rows, never on them. Every screen body follows its rows (see the
island's edge), Settings included: the pane insets `settingsPanePadX` (8px) and a row, a heading, a note or a
card another `rowPadX` (8px, `bodyInset`), so the header's title, every label and every provider mark start at
16 from the pane's edge. Escape closes Settings, once no dialog, menu, hotkey recording or theme trial takes
it; while the search is open it closes the search first.

### Settings

The nav sorts its entries under group labels, General, Appearance, Agents and Workspace: `SectionHeading`s, set apart by the space above them (`navHeading`). Updates and Help stay in the foot, set
apart by space, with no label.

A section whose rows fall into groups gives each group an entry and a page of its own (`settingsSection.pages`):
General is Language, Window and Notifications; Appearance is Interface, Terminal (its font, its size
and Copy on select) and Footer. The entry is named after the group, the page's title is that name, and the page draws no
group heading under it. A section with a structure of its own (Providers, Sandbox, Extensions, Services, Version
Control, Hotkeys, Updates, Help) stays one entry. A search result's path is its nav group and its page
("Appearance › Editor"); a provider's block names Providers and the provider, Updates and Help stand alone.

The pane's rows sit in a reading column at most `settingsColumn` (760px) wide, against the pane's left so
they start on the title's line. Every control ends on one right edge, 8 inside that column.

Every page has one header line of 28, 8 over and under it, kept to the same column, so what stands at its end
(Restore default, Add server, a switch) ends where the rows' controls do. A detail page keeps its way back on
that line: the chevron alone, the list's name in its tooltip ("All providers", "Subagents", "Skills"), then the
mark, the name and the rest (`detailHeader`). In a project's or a server's scope the scope pill stands right
after the title or name, its name cut past 240 and said whole in its tooltip. The documentation link of a provider goes under the line only when it does not fit.

A page
may carry a subtitle: one muted `TextXS` line under the header saying what the page decides, for a page whose rows
cannot say it alone, because the idea is new to the reader or the list starts in a state worth naming
(everything off). It never repeats the title or the rows; a page whose rows read plainly has none. The Footer's line, first in
its body, says how to use the editor; Restore default sits at the end of the header line. A count beside the title, in muted mono, appears only on Notifications (switches on) and Footer (items shown).

The measures of a row live once, in `settings_row.go`: 8 over and under, so a row with one line of description
is about 52 and one with none 44; the title in medium, the description muted extra small, at most 520 wide and
24 from the control; the description, the line under it and the scope line 2 apart. A block, whose control
stands under its text, runs its description to 600. Every control in a row is 28 tall (`settingsControlH`):
segmented controls, steppers, buttons, fields, and selects, which are 224 wide on every page (`settingsSelect`),
with the provider's mark when they pick one. A stepper has no border. A field of several lines is the exception.

Every row keeps its control at its right, a segmented control included; what the chosen answer does is a line
under the description (`settingRow.detail`), never under the control. The control drops under the text only
when the row is too narrow for both. Rows stand apart by space, as the Welcome's cells do. A group of rows inside
a page is headed by the nav's own label (`groupHeading`), 24 over it and 4 under, the first one 8 under the
header.

A row a project changed says so in its scope line and nothing else: "Global: Claude Code" muted, then Use Global
as plain text with its glyph, no border (`resetButton`). No scope line is amber, "Overridden in lich" included:
amber is for what waits on someone. No side bar, no tint. The search's flash is the one fill a row takes. A row whose unchanged value comes from somewhere
other than Global names it: a new chat's model in a project follows the profile its chats are born in ("Follows
Work: Sonnet", changed "Work: Sonnet · Use Work's").

A project's scope draws only what that project can change. A row only Global sets is left out, never dimmed with a
"Global only" pill, and the page ends on one line, set apart by space: the rest are the same in every project, muted, with
Open Global (secondary, `SizeSM`) at its right (`globalElsewhere`). A page with nothing a project sets is that line
alone. The pane has no intro sentence under its title in a project; the scope lines say it.

Ctrl+F (Cmd+F on macOS) opens the search while Settings is open. It is Settings' own key, not a window hotkey,
and not in the Hotkeys table.

#### The scope selector

The nav's top is the scope being edited, one line of 28 on the raised fill (`settings_scope_menu.go`): the
kind's icon (`globe`, `server`, `folder`) on the rows' icon column, the name in medium and the chevrons, the
active fill while pointed at or open. Beside it a 28 square opens the search, its shortcut in the tooltip. No
path and nothing about what runs there: the line picks where a setting applies.

The search takes that line: the icon on the icon column, the text where a row's label starts and × at the end.
Escape or × gives the scope back and clears the text, whether or not anything was typed; the next Escape closes
Settings. With text, the results take the whole column, the foot's entries gone: each hit's title over its muted path,
the first 8 under the field, with no count.

The menu, on `Popover` and as wide as the nav's inside, holds Global and each server the window reaches now (a
disconnected one stays only when it is the selected Global), a menu line, then every open project: rows of 26, radius 6, the active fill on
the scope being edited and under the pointer, a check on the former. At its right end a row says only what
helps to choose: "This computer" on Global once a server is listed, a remote project's server, or how many
settings a project of this computer changed (a remote one shows its server, which tells it from a namesake; its
nav counts the changes). The row's tooltip is where the scope is: a project's path, under its server's name for
a remote one, or a server's ssh destination. The scope's line has the same tooltip, "Scope" on this computer's
Global. A long name is cut before the note moves. A project has no color here or anywhere: the pane's header names the scope in a pill of its
name alone (`scopePill`), a server's as well. The menu keeps to the window and scrolls, opening with the current
scope in view. The note at a row's end is muted, on the active row too.

When a server drops, its Global and its projects keep the nav and the checked scope. The section title and
scope pill share the header. The settings give way to the stage’s centred Reconnecting line, then return on
their own. If retries stop, a centred server glyph, “Not connected to {name}” and one secondary small
“Open Servers” button lead to the connection details. Removing the saved server opens Servers directly.

The nav's count is a gray pill (`TallyBadge`): amber is for someone waiting. Only a project's nav counts
settings, the ones it changed; a Global's page already says who overrides each row. In a Global, Skills, MCP
servers and Plugins count what appeared on the machine since the last visit.

A project's nav has only the pages it can change (Providers, MCP servers, Plugins, Sandbox, Browser, Version
Control, Services), and no note under them. A scope that lacks the open page shows Providers' list; a search result it
cannot show, a page or a row it lacks, opens in the Global of its machine, or this computer's where the server
has no such page. While a project's server is out of reach, a result that would open that server's Global is not
listed and the page's last line has no Open Global: neither ever falls back to this computer's.

A server's scope is that machine's own Global, and it draws what a lich holds: Providers (with profiles and
sign-in), Subagents, Skills, MCP servers, Plugins, Sandbox and Version control. What belongs to this window
(General, Hotkeys, Appearance, Editor, Chat, Services, Extensions, Servers, Updates and Help) exists only in this
computer's Global: a server's nav leaves those rows out rather than dim them, and a search result on one opens it
there (`windowSections`). Where a control would act on this computer (the binary's Browse, a profile's Choose
image) it is not drawn, and plan usage is not shown, since a plan reading names no machine.

#### Providers in Settings

A provider is its book's pixel mark wherever Settings names it, never the vector logo (`providerGlyph`): at the
sidebar's 1dp a cell in a box of 16, the room of Cursor's fifteen cells, so every name after one starts on the
same line. A provider with no book keeps its vector mark in that box. A list row is 36 tall
(`settingsListRowH`), its parts 8 apart and its chevron muted. The name has a column of 120 (`listName`), so what
follows starts on one line in every row; a longer name takes the room it needs and pushes the rest. Every list of
Settings with a name and something after it uses that column. Its sign-in state or plan reading is never cut: the warning of other versions on `$PATH` shows only
where that stays whole (`providerFacts`).
An installed provider in Add provider is its mark, its name and its switch on one line, the mark saying it is
there with no word; a custom path or "not found" stays on that line, muted. A provider's screen says whether it is
on with its switch alone, "Enabled" in its tooltip.

A provider the scope's machine lacks, and that lich can install there, wears Install (`VariantSecondary`,
`SizeSM`) at the row's right in place of its disabled switch; on the provider list, where a provider still on
keeps its switch, Install stands before it. The tooltip says it runs the provider's official installer on that
machine ("on <server>" in a server's scope). While it runs the button is `Busy`, the row's line is "Installing…
N%" muted, and every other Install of that machine is disabled. A failure puts the installer's own line on the
row in `Destructive` and the button reads Retry; a success turns it into an installed provider's row, switched
on. One lich has no install for on that machine's OS keeps the "How to install" link after "not found".

A provider's screen sorts its blocks under group headings: Accounts (Profile, Profiles, Plan usage), New chats
(Model, Effort), Sessions (the skip ladder, restored sessions, ultracode, pastes) and Advanced (Binary), each
present only where the provider has it, the groups set apart by space. Binary is a plain block, not a fold.

Plan usage is one line of 24 a window, not the usage menu's blocks: the window's name in a column of 128, the
`GaugeBar` taking the rest, the share in mono right-aligned in 48, then when it resets in 128, so every window's bar
starts and ends together (`planLine`). The name's column and the reset's grow to their longest text and the bar
gives up the room. Extra usage is one more such line, with no share and its money in the reset's column. The plan's
name is muted on the title's line, and Reset credits puts its value in the reset's column. A lock takes the reset's
place in `Destructive`, a pace that empties the
window first in `ToneWait`. The resets are one line, "Resets" then,
from the bars' column, the grants joined by " · " (`resetsLine`). Every line is 24; one that wraps grows
downwards, its first line on the others' step.
The account is on the profile's row, never repeated under the bars.

In a project's scope, Profile has no list of profiles to log in from: when the profile its new sessions are born
in has no login, the row offers the list's secondary `SizeSM` Log in left of the picker, which logs that profile in
on the scope's machine. Global offers it on the list's rows alone.

From Global, a profile's row names the model and the effort its new chats start on at the end of its account
line, in the same muted text; a value left to the provider is not named. They are set from Model and effort…,
the first item of the row's `⋯`, in a dialog with one select each and Cancel and Save; nothing is stored before
Save. Effort shows once a chat offered one. The line saying terminals keep the provider's own setting is the
dialog's description, not the block's.

A profile's row is 48 tall, its mark 8 from its name. When the open scope's sessions spawn from a binary of
their own, the Profile row says so under its description, muted with a warning glyph, over secondary `SizeSM`
Show binary and Use the default binary.

A profile's row shows its `⋯` under the pointer and while its menu is open, its room kept at rest so nothing on
the line moves. A settings row's title wraps, never cut. A hotkey's row ends on its chord; under the pointer, with the menu open or the keyboard on a
button, Reset and `⋯` take the chord's place, both always laid out so Tab reaches them and nothing moves. The row's hover is registered over its content with a `pointer.PassOp`,
never under it: under, the `⋯` takes the pointer from the row that draws it, the row hides it and finds the
pointer again, every frame, and the cursor flickers with no click landing.

#### Appearance, Hotkeys and the rest

- **Theme.** Interface opens on two rows. Theme is Browse themes (secondary, `SizeSM`, level with the select
  beside it) and a select of the installed themes, the bundled two named "lich Dark" and "lich Light", or one "lich"
  while the OS picks between them. Auto light/dark is a switch; a theme with no pair leaves it off and disabled,
  and only then does the row carry a description, saying which variant is missing.
- **Interface** then holds Zoom, the interface font and Chat width, a segmented control of Comfortable (the chat's
  960px column), Wide (1280px) and Full (the pane less its edges), which the chat's messages, its composer and
  its start screen follow (`chatColumnWidth`). Reduce motion is a segmented control of System, On and Off, System at
  first; only on System, and only where the system does not report the setting, a line under it says so (see Motion).
- **Version Control.** A tool is a row of 52 (`settings_vcs_setup.go`): its brand mark on a `Muted` square of 36px
  at `RadiusMD`, the name in semibold with its version in muted mono, and one detail line: who commits land as,
  or the account the CLI is signed in as, muted; what is left to set up (no account, no name or email) in
  `ToneWait`; a missing tool in `Destructive`. A ready tool ends on a `TonePass` check and a `⋯` (Edit identity,
  or Sign in with another account, then Open website); one with something left ends on its one Primary action:
  Install, which runs the package manager's command in a shell card with Website beside it as a ghost, or Sign
  in, which runs its auth login there. The path is the name's tooltip. Git's identity form opens under its row,
  inset to the text. The rows follow one another with no gap.
- **Footer.** The preview is a stage on `Background` with the two sides at its foot, each one's items read
  with example values and left out past the room, as on a session (`previewBalloon`). The editor's zones and
  chips stay as they are, a chip resting on its fill with no edge (the ring marks the keyboard's): dragging is
  the editor.
- **Hotkeys.** The chord is a `KeyCap` that records a new one on a click; recording, it is a bordered box in the
  ring. Reset is a ghost icon button only while the chord is not the default, and the row's `⋯` holds Record a
  new shortcut and Unassign.
- **Sandbox.** The machine's answer is a line, not a box: a shield in `TonePass` (a crossed one muted when it
  cannot confine), the sentence in medium and the backend in muted mono. A provider is a list row of 44
  (`layoutList`): mark, name in its column, the scope line beside it, the segmented control at the end. The
  scope line goes under the name when it does not fit beside it; the control drops under only when the name
  itself leaves it no room.
- **Skills, MCP servers and Plugins.** A row is 36 (`libraryLine`); a provider's switch inside one, its heading
  and the line saying why it cannot are 32 (`settingsSwitchRowH`). Move in and Move in all are secondary.
- **Help.** Open log folder stands at its row's right, the log's path as the row's detail; Repository is a link
  with the external glyph, as a provider's Documentation.
- **Servers** (Workspace group, this computer's Global only) is a list of rows, not cards
  (`servers_settings.go`): the Lucide `server` glyph, the name in `TextSM` medium, the ssh destination in muted
  `TextXS` mono, and at the end where the connection stands as the glyph says it: a `TonePass` dot once connected,
  a spinner on its way, "Failed" in `Destructive` with ssh's error in its tooltip, "Outdated" in `ToneWait` with
  what Update would end in its tooltip, nothing while disconnected. The name's tooltip reads the lich version
  there and when it was last reached, for a server reached once. Add server is a secondary `SizeSM` button with a
  plus at the title's right, disabled with its reason in the tooltip where ssh cannot do it (`serversOff`). The
  row's `⋯` shows under the pointer and while its menu is open, its room kept at rest: Connect (opens Open
  folder on, see Remote servers) while the connection is down or Disconnect while it is held, Edit…, space, then
  Stop lich on <server> and Remove, both `Destructive`. Stop asks first, in a dialog whose body is the one
  thing it has to say (how many sessions end, or that every session there does), Cancel ghost and Stop lich
  `Destructive`; Remove only drops the row and leaves lich running there. Connect and Stop are dead where Add
  server is.
- **Worktrees** (Version Control, a project's scope only, `settings_worktrees.go`) is a group to pick from: a row of
  36px with its checkbox, the folder's name in `TextSM` medium, the state in muted `TextXS` from a column of its own,
  the size in muted mono at the end. Rows are sorted by name. The state takes no tone and no glyph: none of them
  calls for an act. A row that has to stay keeps its box dimmed, and its tooltip says why
  where the state does not, under the branch and the path. Nothing starts picked and there is no select all. A size
  still being measured is a skeleton bar in its column, and the row can be picked before it lands. Remove stands at
  the group heading's right, `VariantDestructive` `SizeSM`, dead until a row is picked and then counting them
  ("Remove 2"); it asks in the closed session's own Remove worktree dialog, each sentence only when it is true.
- **Services and Extensions** carry no line under their title.
- **Browser** (`settings_browser.go`) is a page of a project's scope alone, its rows with no "only in this project"
  line: Keep logins, a switch, and under it Saved site data with Delete (`Destructive`, `SizeSM`) only while there is
  some. The switch moves once the work is done, never on the click: turning it on asks in a dialog, the one place the
  whole risk is said, and so does turning it off with something saved. A sentence about the open pages ends the
  description only when there are any, naming the session when it is one.
- **A dialog whose action takes seconds and can fail** (the Browser page's) stays up while it runs: the action `Busy`,
  Cancel disabled, Escape and the scrim ignored (`DialogStyle.Held`). It closes on success. On failure one `TextXS`
  `Destructive` line says what is true now, not why, and the action reads Retry; the line goes while it runs again.
- The diff layouts are Unified and Split.

### Loading

A skeleton is the loaded screen with a bar where each piece of text will land, faithful to it in every
measure, so nothing moves when the content arrives:

- the same insets and columns, laid out by the same constants the loaded screen uses;
- a row the loaded row's exact height, its bars centred in the text's line height (`TextSM` in 20px, `TextXS`
  in 16px) and as tall as the font size, never thinner;
- a list as many rows as fill the area, not a handful stacked at the top;
- a fixed column (a row's checks, a facts column) keeps its width and its bar where the value sits.

A test pins the skeleton row's height to the loaded row's. A generic block of bars is a bug, and so is a
skeleton that only looks close: compare it with a shot of the loaded screen at the same size.

### The Marketplace

The rail's store button opens the Marketplace (`market.go`): a menu of its own, as wide as Settings' nav, with
Extensions, Themes and Bots, a red 6px dot (`MarkDot`) on the page with an update or something broken, then the page,
each its own island as Settings' two are. No × closes it.
One page a kind: the title, the search, Installed, then Available. No tabs, categories, sorting or stars; a
listing is found by the search, and the listed ones come newest first. Bots is the exception: a template is never
installed, so the page is the catalog's own headings in its order, and no dot.

- **A row, not a card.** 78px on `ListFill` at `RadiusMenu`: an 88×54 cover, the name in medium with the check
  for an official one, up to two lines of description and a line of facts, then its buttons. Two to a line from
  880px of page, one below that; under 420px of row the buttons take a line of their own under it, and a ⋯ that
  would be alone there stands on the name's line. A row's press opens its page, `ListHover` fills it under the
  pointer, and its buttons are siblings of the press, never inside it. `ListFill` and its hover are the
  Foreground over the island rather than `Card`, which a published theme may give the island's own color.
- **One strong button.** A row's and a variant's buttons are `VariantSecondary`; only Install from… and the main
  button of a detail's head take `VariantDefault`. Removing what the catalog took down stays `Destructive`.
- **A narrow page** stands 16 from its island's left edge and 8 from the right, where the scrollbar takes its width
  off the page, having no margin to hold it.
- **A heading's action** (Check for updates) is a ghost whose words end on the cards' edge, its hover fill past it;
  a card's state in a button's place ("In use") ends on the buttons' edge.
- **Search** is a field on `Raised()` with what narrows or adds after it: the All, Dark and Light group on
  Themes, and Install from… (a `DropdownPanel`). Under `marketNarrow` they wrap below the field.
- **States.** Skeleton rows, their cover and lines pulsing in `ListBone`, while the catalog is read; a failed read says so with Try again and leaves
  Installed usable; a search with no result says it in one muted line. With nothing installed there is no
  Installed heading: the page starts at Available.
- **A running extension says nothing.** Failed, Restarting, Stopped and Invalid take the row's last line in
  their tone, its tooltip holding the source, the error and the permissions. Failed offers Restart, on the row
  and in the menu of any that is not running; an invalid one says why where the description goes; one taken
  out of the catalog says why there in `Destructive`, with Remove… and no last line.
- **A detail is a page**, not a dialog: Back, the cover, name and buttons on one head, then what is read. A
  state that is not Stopped takes the list's tone on its Status line, and an installed one "runs" as you where
  the rest "will run". An extension's head carries README on GitHub before its buttons, and why the last
  install or restart failed above them. Its screenshots stand left of About (facts, permissions), under it in a
  narrow page. A theme's variants are its painted covers at `RadiusLG`, two to a line while each keeps 300px,
  each with Use or Try. Only the variant on screen says "In use": with Auto on, the chosen one its pair stands in
  for offers Use, which pins it.
- **Permissions are always asked.** Review & install and Review update open the confirmation with author,
  source and permissions, from a row, a detail, the update toast and Install from… alike. No path installs or
  updates an extension without it.
- **An extension's cover** is the publisher's picture, else its icon in the same space; one that fails to load
  falls back to the icon.

#### Bots

- **A row is a template**: its look at New bot's `lookLarge` standing on the row with no well (the frame's clear margin hangs past the
  cover, so the row keeps its height), its name, what it does, then "role · what
  wakes its first routine", and Use.
- **Its page** is the head, then the whole instructions in a `Background` box, one paragraph a line, with the
  routines in a `Space(86)` column beside it (under it below 880px). A routine says its schedule or everything that
  narrows its event; a click unfolds its prompt. None says "When you ask".
- **Use** is New bot filled in. Under Look come the instructions Create saves, whole, read only and as plain text,
  in a `Background` well (`RadiusLG`, `Space(2.5)` as a field, `TextXS` in `Soft`, `Space(1.5)` between lines);
  then a row a routine: glyph, name, chevron, what wakes it and its switch. The row unfolds the whole prompt under
  the name, up to where the schedule ends; the switch never does. Every template opens folded, at the top. Why an
  event routine cannot run here stands under the rows in `Destructive` while one is on. With no project open there
  is no Use.

#### Themes

- **A row is a pack.** Its picture is painted from the colors of its first dark theme, else its first
  (`themeThumb`), never fetched; lich's own is painted light on a light window. Update and Remove act on every variant; an imported file is a pack of one and
  the bundled two are the pack "lich", with no ⋯. The variants line wraps before it is cut.
- **Use** wears a theme at once (a row's takes the pack's variant of the window's scheme, else the one it
  has), and its toast offers Switch back, which restores the theme and Auto
  light/dark. A theme picked by name (a variant's Use, Keep, Settings' select) is the one on screen: when Auto
  would wear its pair, the choice turns Auto off. A row's Use and the one "lich" option name no variant and
  leave Auto alone.
- **Try** paints the window in a theme not yet installed and stores nothing: a bar on `Popover` at the
  window's foot, on `ui.ElevationMid` with the floating ring, says "Trying <name>" with Revert and Keep
  (Primary). Keep installs the pack if it must and chooses the theme; everything else gives the window its
  theme back: Revert, Escape, leaving the Marketplace, a selection from outside, the system's light and dark
  switching, and a Keep that failed.
- A theme that cannot load is a row under Installed with its reason and Remove.

### Fixed headings

A heading that stays put while the content under it scrolls stands apart from it by space, never a rule.

### Boxes inside a screen

A pending comment or a composer is a box on `Sidebar` with `RadiusMD` and `Space(3)` padding. Its children draw on
`th.On(th.Sidebar)`. On Pulls they and the threads are its cards (see Pulls › What is said), where the lines a thread
is about are a diff from edge to edge and its comments stand `Space(4)` apart.

Code quoted inside such a box (a diff hunk) never shares the box's fill: it sits in its own block on
`Background`, `RadiusSM`, `Space(2)` padding, so code and prose read as two things.

Vertical rhythm inside a box: `Space(2)` above a code block, `Space(2.5)` between comments and before the
action row. Comments one after another inside a box stand `Space(2.5)` apart, with no rule.

A box's actions stand on one line at the right: Cancel then the action, which wears its key's cap
(`ButtonStyle.Keys`).

A comment, in a box or on the screen's ground, sits beside its author's avatar: a `Space(6)` disc in a gutter
`Space(2.5)` from the comment, its byline and body in the column to the right. Until the picture arrives, and
for an account with none, the disc is `Accent` with the initial in `MutedForeground`, never a color.

## The sidebar: a list of rows

The sidebar is the window's reference list; its geometry lives in `sidebar_card.go` and
`sidebar_tree_draw.go`. It is a list, not a tree of worktrees. A project has two of them, and the app rail
picks which: **Sessions** and **Bots** (`sidebar_lists.go`). Neither has headings. The list follows what is on
the stage, and the rail button of a list puts its last item back there; closing a session takes the stage to a
neighbor of its own list while there is one. Next waiting session walks the list up, then the other.

- **Sessions**: the sessions filed nowhere come first, with no header, then the folders, and inside each the
  sessions stand in their stored order, whatever checkout they run in and whatever their status: a row never
  moves because its session changed phase.
- **Bots**: bots and channels in one flat list, the latest activity first (a turn of the bot, of a seat or a
  routine of it, a message of the channel), ties by name. The sessions a bot opened, at any depth and filed or
  not, stand under it and nowhere in Sessions; one that nobody lists a bot for goes back to Sessions. The order
  holds still while the pointer is over the list, a row's menu or rename is open or the keyboard is on a row,
  and reorders once after; what is new meanwhile waits at the foot. Previous and next session follow the order
  on screen. Rename is offered only for a session with a row on screen. With neither a bot nor a channel the stage says so with New bot.

### A row

A session's row is one line, 28 (`ui.RowHeight`), as a group header's is; a row under an item (a browser, an
editor) is 24 (`childRow`); a bot's and a channel's is 48 (`botRow`), two lines beside a 36 picture
(`botTile`). Rows stand flush, 8 from their edges, a session's mark in an 18px column 16 from the island's edge
and its name at 42. Only the active row is filled; a name is `th.Soft` at regular weight, `Foreground` on the
active one.

- **A session row**: the provider's mark, the shield and fork glyphs it earns, its name and the corner slot.
  Nothing on the line says the branch: no label over the sessions of a checkout, no branch or pull request glyph.
  The branch, the checkout's changes and the pull request are the tooltip's: the row's width belongs to the name.
- **A row's tooltip** (`sessiontooltip.go`) is `tipWidth` wide for every session, in groups `Space(2)` apart. The
  name in `TextSM` medium, with the status in a word and its age at the end of the line (Working 42s; Waiting on
  you in `ToneWait`; Done in `TonePass`). Where it works: the branch in mono `Foreground`, wrapped and never cut,
  with the changes at its line's end; the folder, only away from the project's own (the worktree's name, the
  subfolder it went into, or the whole path outside its checkout); the pull request's glyph and number in its
  tone, then how far behind the base. Then the files a merge would conflict on, the rare notes (a path the
  sandbox left out, what a subagent brought, a scheduled prompt) and last the model, muted. It names no running
  tool, and draws no line for what there is nothing to say about.
- **A pull request** (`prBadge`, on the chat composer's line): the forge's logo at 12px in
  `MutedForeground` (`Foreground` on hover where it is a link), then the state's glyph at 12px and the number in
  the line's text size, both in the state's tone: open `git-pull-request` in `TonePass`, draft `git-pull-request-draft` muted, merged `git-merge` in
  `ToneMerged`, closed `git-pull-request-closed` in `Destructive`. A merged or closed one stays while the
  checkout is on its branch. The forge is the checkout's, from the window's forge store; while it is unknown
  no pull request is drawn, so the wrong logo never flashes.
- **A bot's row**: its look in the 36 picture, the name with the shield, fork and `pause` marks, and the status
  in the corner slot; under it the role in `TextXS` `th.Dim`. No provider mark: the look names it. Nothing on the
  row says a routine is running: the status is the session's.
- **A channel row**: its picture, the name in medium with the time of the last message at the end, and under it
  "Author: text" (You for the person's) cut to the line; with no message yet, its topic, else "No messages yet".
  The end of that line holds one thing: the waiting corner while a member waits for the person, else a gray pill
  counting what is unread, else the working corner while a member shows a live block in the thread (a turn that
  only reads shows nothing). Work starting moves neither the time nor the row. The `⋯` takes the place under the
  pointer. Unread, the name is semibold `Foreground`. Its menu is Open, Rename, Delete channel; Rename edits the
  name on the row, over the whole first line, stops at the name's limit and stays open with "Name already taken".
- **A channel's picture** (`channelPicture`) is its members' faces on a `th.Tile` tile, one opaque gray on any
  surface, `RadiusLG`: one fills it, two stand on the diagonal, three as a triangle, four as a grid, and past
  four the last place counts the rest.
- **A rename or topic field on a channel** keeps `Space(1)` between text and ring, outside its box
  (`InlineEditStyle.Bleed`), so the text does not move when it opens. Both are 22 tall: the topic's smaller line
  takes 2 more above and below (`BleedY`). A bot's rename field keeps the same room and, as a channel's,
  covers the time.
- **A row's date** is in the interface language (`usage.date`, `usage.dateYear` for another year).
- **A child row**: a 12px glyph under its session's name and the label in muted `TextXS`, `Foreground` while on
  the stage.
- **The provider's mark** is its book's medallion in pixel art (`grimoire.Mark`), 1dp a pixel, in the
  provider's brand color (`markColors`) or `Foreground` for a logo in black and white; a provider with no
  book keeps its vector mark. Nothing is drawn around it or over it: no ring, no status.
- **A browser row**: a session's running browser, under it: the globe, the page's title as its name (its host
  while it has none), the corner slot. The name is `MutedForeground` while the page is off the stage. A
  folded mother shows a globe on her own row instead.
  A channel seat's or a routine session's browser has no card to hang from: its row goes under the member or bot it
  works for, after that session's own, a child indented as its sessions are, with where it is from after the
  title (the channel's or the routine's name). The tooltip says it whole.
- **An editor row**: a file open in the stage editor for a session's checkout, one row a file in the order opened, its node the file's icon (`th.FileIcon`, as the Files tree), under the session working in
  that checkout (the active one, else the first drawn), after its browser row. Its name is `MutedForeground`
  until it is the one on the stage.
- **The lit session** stays lit under every screen of the app rail that keeps the sidebar: it is where Sessions
  and Bots go back to. A channel or a file on the stage is a row of its own and takes the fill.
- **A session in a layout** carries the columns glyph before its corner slot in its project's sidebar. The
  layout's own sidebar draws none: every card there is in it.
- **A layout's sidebar**: the layout's name where New stands, then its sessions under each
  project's name in `TextXS` `MutedForeground`, in the same list of session, browser and editor rows, with their motion. The
  focused pane's session wears the active fill, which follows the focus, and its header names it in
  `Foreground`, the others' in `MutedForeground`. A session is its 28 row and a bot its 48 one,
  both under the project, and the rail lights Sessions or Bots as the focused pane's kind. A bot's pane header
  has its role after the name, muted, giving way before it. A pane wears no frame for focus, only its 1px hairline.
- **A pane's motion**: a pane new to the stage grows out of the edge it was split on in 200ms ease-out, and
  one that leaves shrinks back into it in 180ms ease-in, the neighbours giving and taking the room over the
  same time. A zoom, a divider and a change of tab move at once.
- **A group header** (a folder, the pinned block) is a row too, the same 28dp, so its hover lights as a
  row's does: the glyph in the node's column (`folder-open` over its rows, `folder` closed, the pin), the name as
  typed in muted `TextSM` semibold, its count faint mono, and the `⋯` in the corner slot, under the pointer as a row's is.

The header, the same on both lists, is one row of `railHeaderRow` (32): New, white (`Primary`), its `+` and label 10 from its edge, then
search and collapse, each a 28px raised square.

**Search** replaces New and the magnifying glass in the same row. Collapse and the first list row stay
put. The raised field is 28 high with a 14px magnifying glass, a status tag when filtered, the query and
two 24px buttons for status and close. The status button lights while filtering. Its 160px menu checks
the selected states and counts each state against the text alone. Any status clears the selection.
Multiple states share a tag showing the first and how many more are checked. A long name yields to the count.

An empty search keeps the current list. Text or a status searches both lists in one scroll area, Sessions
then Bots. Only groups with hits have a `SectionHeading` and a mono count. Only matches and their
parents appear. Parents kept for context add nothing to the counts. The active session stays on stage
even when filtered out of the list. No hits leaves only a muted line where the first row would be.
From a session outside the results, next picks the first visible session and previous picks the last.
Opening a result keeps the search and lights its list in the rail. Esc in the field or × restores New.
A layout keeps its own header and pane list.

The corner slot (`cardSlotSize`, 18px, the mark's column) is always reserved, so nothing on the line moves when
it fills: the `⋯` under the pointer or while its menu is open; at rest the session's status, else the mark of a
turn lich ended under, else the mark of work its agent left running in the background, else a pin on a pinned
session, else nothing. The two marks are still glyphs at `cornerMarkSize` (14px) in `MutedForeground`, since the
session is at rest: `circle-dashed` for the cut turn, whose menu Continue leads, and `activity` for the work. The status is pixel art, 11x11 at `soulsSize` (16dp, under the mark's box), each
cell's edges on whole device pixels, each status in a palette of its own: while the session runs, three souls
diving to the center and back (`sidebar_spinner.go`, 20 frames of 70ms) in the theme's `Primary`, heads full and
tails fading over the row's surface; while it waits on you, an hourglass in gray wood whose `ToneWait` sand runs
down and that turns over; for a turn nobody read, a check in `TonePass` that asks for no frame, gone once the
turn is read. A status reached on screen from working plays out of the spinner when its souls meet in
the center: they become the hourglass, or an ember that stretches into the check (`sidebar_status_sprites.go`);
one read at startup is drawn at once. Idle shows nothing. Opening a session in the checkout a card runs in is the first entry of its menu.

### The node

- A child is indented `sessionTreeIndent` (16px) a generation, with no line to its mother.
- A node that folds (a mother of the Sessions list, a group header) shows the fold's chevron in place of its glyph under the
  pointer; there is no separate disclosure column. A folded node keeps a count and the mark of what it hides:
  `ToneWait` for a session waiting, `TonePass` for an unread turn.
- A bot is never a child: it stands on its own whoever opened it, and its row leads with its
  look (`botFaceSize`) in place of the ring, children or not. A session under a bot stands under its name: its
  mark (`underBotMark`, 14) starts where the name does, 52 from the row's edge, and its own name 22 after
  (`underBotInset`, `underBotGap`); one it opened goes `sessionTreeIndent` further. A browser or an editor row
  there keeps to its own session's name; the bot's own stands its glyph in the mark's column, so its name is in the
  sessions' names' (`childMark`). Nothing folds in the Bots list, or in a layout's sidebar: a bot's
  sessions and the ones those opened are always shown, a fold stored for one is not read, and neither the face nor
  a mark turns into a chevron, a click on it being the row's. The bots it opened are not its descendants: Close
  child sessions, a folder's count (`sessionView.treeMother`), the chat's group of sessions it opened and the layout's delegates
  (`model.childOf`) leave them out.

### The folder tray

A folder is the one nested surface: its header and rows sit on a tray, `RadiusLG`, so where a folder ends
reads against the rows after it, with 2 under its last row. The tray is `Alpha(Accent, 0.45)`, or the
folder's color at `tintRest`; a card painted the folder's color paints nothing at rest on it. Rows run to
the tray's edges, clipped to its corners, so a lit row fills it to the end. A closed folder is its header
alone, no tray.
A bot that hit its usage limit gets the limit toast with its own words: "*Bot* hit its usage limit" · "*Profile*
still has quota. Its chat, seats and routines move with it.", Wait and "Move *Bot* to *Profile*", up until
answered.

### The foot and the services

The sidebar's foot is the account card (`sidebar.foot`), raised, `RadiusLG`, 8 of padding: the provider's mark,
the profile's name, the plan's name and the chevrons, over the five-hour window's label, `GaugeBar` and reading.
Nothing else stands there: the services have a screen of their own. With no account to show there is no foot. A
layout's sidebar has the same foot.

The Services screen (`services_screen.go`) opens from the app rail's `server` button while a
project is on screen, and closes from it, from Sessions or Bots or with Esc (a focused console keeps Esc). The button's
glyph is in the services' state (`servicesInk`): `Destructive` once one failed, `TonePass` while any runs, muted
with none up; its tooltip counts them. That glyph is the quick look: there is no panel. The screen stands
in the stage's place as two islands, a gutter apart (`services_islands.go`). The left one, 240 wide, has the
`ScreenHeader` with Services and New service (plus, secondary; a long language cuts the title, never the button),
the scrolling list, and at its foot, 8 from the edges and in sight however long the list is, Start all and Stop
all as ghost buttons `Space(1)` apart, each while it has something to do. No counts: the rows say it. The right
one is the service picked, its head 8 from the top. Under 600dp of stage, where the list would be squeezed, the
screen is one island: the header across it with Start all, Stop all and New service, then the list (two fifths of
the body) and the service, a hairline between them. It opens on the first failed
service when one has failed, else on the one it showed last when that service is the project's, else on the
first; a service that fails while the screen is up takes nothing from the one being read.

A project with none shows one island: the header, and the empty state with New service centred in it.

A service is a list row (`ui.RowHeight`), `Space(0.5)` from the next: its glyph in its state's tone (`TonePass`
while it runs, `ToneWait` while it stops, `Destructive` once it failed, `th.Dim` while it is down), the name
(muted while it is down), and at the end, in mono, the muted port of the address it printed (the host where the
address has none) or its exit code in `Destructive`, nothing while it is down. Under the pointer, or with its menu open, the `⋯` takes the
end's place, as the souls spinner does while it stops, with no word. No dot: the glyph is the state. No button on
the row: its actions are its menu; a click shows it. The list scrolls.

The service's head stands on the island: the name, the dot (beating while it runs) and the state's words over
the command in mono, one line, cut at the end and whole in its tooltip. The buttons at the right are never cut:
the state's words are left out first; where the name still does not fit, the address keeps its icon alone, 28
square, the address its tooltip; then the command and the name are cut. Running: the address it printed,
raised (secondary) with `external-link`, which opens the browser, then Edit, Restart and Stop, ghost, Stop's
tooltip saying Ctrl+C. Down or failed: Edit and Start, Start raised. Stopping: Edit and Force stop in red ghost.

Under it the output alone, on a `RadiusLG` well with no edge, `Space(2)` from the island's edges and
the head: its terminal's background, or the theme's `Background` where that is the island's own color. Its text
starts `Space(2)` in, on the name's column. A service that never ran has one muted line there instead.

Adding a service and editing one happen in a dialog over the screen
(`settings_service_dialog.go`), from the screen's New service, a row's Edit or Settings › Services alike,
whose rows open it on a click: the folder it runs in as the description, the name over the command (mono), each
the whole row wide, with one muted line under the command on staying in the foreground, Start with lich as a
setting's row, its note under it and the switch at the end, then Delete for a saved service that is down at the
foot's start (`DialogStyle.Lead`), apart from Cancel and Save.

### Bots and channels

A bot is a session with a role, and its place is the dock's **Bot** tab (`bot_tab.go`), after Artifacts; the
card's menu (Make it a bot…, or Bot) opens the session with the dock on it. The tab is for using the bot and the gear
for setting it: one page, no sub-tabs, and a page of its own in the tab's place for the settings or a routine, behind
a ghost ‹ and its title in `SemiBold` (`botPageHead`). Every line of the tab starts at `botRowPad` (8dp past the body's 8dp, the line the artifacts' rows stand on), rows are `TextXS`, and a
section is its label in the artifacts' group look with a muted count at the right (`botSection`), apart by space alone.
The scrollbar of every page stands in the tab's 8dp margin, the list reaching over it (`scrolled`), never on what the
rows hold.

A session that is no bot shows, centred in 300dp, the look a bot made now would take at 64dp, Make *name* a bot, one
line, the role's field, Make it a bot as wide as the field, and New bot ghost. A terminal gets a `dockEmpty` line under
`terminal` instead, and no session open `dockEmpty` over New bot.

The header (`bot_tab_head.go`) is the bot's look at 64dp (48 would break the sprite's whole multiple), its name in
`TextBase` `SemiBold` with the role muted after it, one line of state under them, and `settings` as an `IconAction`.
The line is a 6dp dot and words, the first that holds of: waiting for the person, paused (both all in `ToneWait`),
"Working on *routine* · *2m*" with a `Primary` dot as the sidebar's corner has it, else "Asleep · *routine* in *12m*" muted, its soonest
routine. A long name gives way to the role, which keeps up to `botRoleShare` of their line. Paused is no banner: the line says why, the day's limit (the runs counted, of the limit now set) or failures in a row with the last one's first
line after a colon, wraps, and has Resume `VariantSecondary` `xs` at its right, or under it below `botStateWidth`. Resume stays
while a paused bot's line says it waits for the person, since the pause still holds; the answer brings the reason back.

**Today** (`bot_tab_runs.go`), its runs counted at the right, is a 28dp `NavRow` a run: time mono, a 6dp dot only
when the run wants something (`Primary` news, `Destructive` failed, `ToneWait` waiting), the routine in medium, the
first line of what it said muted, read as rendered (`markdown.FirstLine`, no marks), led by "Working" or "Waiting for you" while it runs and by "Skipped" or "Stopped" when it ended so and "Failed: *why*" when it failed, "Nothing new" for a quiet
one with no words. The page opens on the newest four, so a busy day does not push the routines out of sight, with
"Show *n* more runs" under them. A click grows the row into one `Card` ground (`RadiusLG`): the whole summary as Markdown at the tab's `TextXS`, not the chat's size, its links live, under
the name and, muted, how it ended when not well; model · effort · how long at the right of the line, or under it where the name would be cut (what came from the provider's default left out, with
its separator), and Open in chat `VariantSecondary` `xs` while the session it ran in is there. One run is open at a time, and it stays shown.
**Routines** is a 44dp `NavRow` a routine: `repeat`, `clock` or the event's glyph, the name over its schedule as one sentence ("Every 30m, weekdays, 09:00 to 18:00", `routineSentence`) and "added by" muted in `Text2XS`, the next run in muted mono `Text2XS` ("in *12m*", "14:30", "tomorrow *09:00*"; "running" while it runs, "Waiting for you" while that run does, "paused" while the bot is), no button, no switch and no menu; a click opens its page. One switched off reads "off" there, its name in `th.Dim` and its glyph and sentence in `th.Faint`. Add routine ghost `xs` closes the section.
**Channels**, only while the bot is in any, is a 28dp `NavRow` a channel (its members' faces, the sidebar's channel picture at 24, the name in medium, "worked *3m* · *11:06*" from its latest worked
line or "asleep" while its seat's process is stopped, the seat's corner, a chevron) that opens its seat.

**Secrets** (`bot_tab_secrets.go`), in the settings between MCP servers and What it knows: a 32dp `NavRow` a secret,
its name in mono medium, its description muted and truncated (the name keeps two thirds at most), a chevron; Add secret
ghost `xs` under them, and with none, one muted line saying what a secret is for. A row unfolds in place into its form on
a `Card` (`RadiusIsland`), and Add secret gives way to the same card for a new one: each label muted over a 32dp field,
12 apart, name and value in mono, the value masked, never filled from what is saved, and not copyable. A refused name
rings its field in `Destructive` with the reason under it and Save off. The foot is Remove in `Destructive` at the left
for a secret there is, Cancel and Save (`VariantDefault`) at the right; Remove turns it into its question. The line
about the next start shows under the section only while the backend says a change is pending. Enter saves, Escape
closes the form, and a draft does not outlive the page. A card that opens or grows (a refused name,
a failed save, Remove's question) scrolls the list once, as little as shows it whole, or its start when it is taller.

A routine's page (`bot_routine_page.go`) is its name with Run now `VariantSecondary` `xs` at the title's right, disabled
while the routine runs or the form holds changes it would not run; the routine's small `Switch` with "On" and, muted,
"next run in *12m*" or, on an event, "next look in *12m*" (lich only looks then; the bot runs when something is new),
never cut in a 320dp dock, or "Off", which acts at once and has no part in Save; the form; then **LAST RUNS**, the
routine's own runs only. A page of a new routine is the form alone.

The form (`bot_routine_form.go`) is every label over its field (`underLabel`), 16 apart, in the order a person says it:
Name, What it does (`Textarea`, 76dp at least), When it runs, and Runs on, a line with the composer's model chip at its
end, hung out by its padding so its words end where the fields do. When it runs is one `Raised` card (`RadiusXL`): the
schedule's sentence behind the routine's glyph, 36dp, which a click unfolds in place; a new routine opens unfolded, and
a schedule that cannot be one stays so. Unfolded, a `ToggleGroup` of Every, At and On an event with the interval or the
clock in mono beside it (each keeps what was typed while another is tried), then rows with their labels in one column,
as wide as the longest: Days, the seven `Toggle`s, Monday first; Hours, on Every alone, two mono fields around an en dash,
09:00 to 18:00 on a new routine; and "Only when a command exits 0" behind a chevron, open when the routine has one:
a mono field one line tall that grows to four (`checkRows`) with what each exit status does under it. On an event drops
Days, Hours and the command for When, a chip over a 320dp panel of the eight events, each over its muted detail (in a
card narrower than `narrowBelow` the chip stands alone on its row under the three, without the word When, so the
longest event name of each language fits); Only,
what narrows it (base and label for a pull request, label alone for an issue, branch and workflow for a run, the
repository's default branch in words); its boxes under them, 8 apart, each on the first line of a label that wraps:
Skip drafts for a pull request, Only failed runs for a run, and Only from people with write access, on in a new routine
but for a pull request or an issue that opens, and absent for a GitLab run, which names nobody; and Look every in minutes, with the note that lich looks without AI. An event left without a name takes the
event's, its field's placeholder. In a card narrower than `narrowBelow` the interval takes a row of its own, the days
are 28dp squares (less where the labels leave no room, never cut) and Only's two filters stack, the label on the first.

A last run is a 28dp `NavRow`: its time today or its day before that, in one mono column, the Today row's dot, what it
said or "Failed: *why*", and a chevron; a click grows it as in Today. Three show, with "Show *n* more runs" under them.

The foot stays put while the page scrolls: Delete in `Destructive` at the left for a routine there is. Cancel and Save
(`VariantDefault`) join it only once something changed; a new routine has Cancel and Add. A way out that would lose the
edit (‹, Escape, another dock tab, another session) turns the foot into "Save your changes?" with Discard and Save, and
goes on where it was headed once answered; until then the tab stays on that routine, whichever session is on the stage.
Collapsing the dock keeps the edit, so it asks nothing. A save the backend refuses leaves the page as it was, and one it takes closes it
unless something was typed meanwhile, which stays as an edit.

The settings (`bot_tab_settings.go`) open on who the bot is: its look at 64dp over Change `VariantSecondary` `xs`, beside
Name, which renames its session, and Role. Under them Runs on is a line with its chip at the end, and **DAILY LIMITS** a
row a limit (`limitRow`): its name, how much of it the day used in `Text2XS` `th.Dim`, and its mono field at the right,
saving on Enter or on leaving it. Runs is first, then the spend limit (`bot_tab_spend.go`) in the unit the backend names, Tokens ("50M", "*32.4M* used today") or Cost
("$5", "*$1.80* used today"), "none" while empty; what is no limit stays in the field, `Invalid`, with how to write one in `Destructive`
in place of what the day used, wrapping. Both limits' fields are 72dp (`botLimitWidth`). A bot that can have none gets a `Stat` in `ToneWait` with `info` in the row's place, and so does, under the row, a saved
limit in a unit its agent no longer reports, and one Resume switched off until midnight, whose Turn on (`VariantSecondary` `xs`) stays whole at the right while the words wrap. A bot either spend limit
paused has the header's line there, "Paused until midnight · 50M tokens today", with Resume in the same place (`limitNote`), which stands
alone where the bot can have no spend limit. Change opens a 316dp panel of the
eight looks as 70dp `NavRow` tiles, four a row, the bot's lit. Runs on is a chip of the agent, model and effort, the agent's name dropped first in a narrow dock since its mark says it, whose picker (`bot_runtime.go`) hangs under the chip like any `DropdownPanel`, kept inside the window. It goes in two steps: first the agents alone, a 256dp column under an AGENT label, a
row each (mark, name, then the one in force with its "*model* · *effort*" muted ("Default" for no model picked, the name being beside it) and a check, the rest with a
chevron); an agent with more than one logged-in profile is a row for each, naming the login in muted `TextXS` in place of the model, the one in force checked; a click on any of them replaces it with the composer's model panel (`chat_picker.go`) for that agent,
with a ghost ‹ and the agent's mark left of the search. A column the agent is not born on, or whose last chat
offered nothing, is left out, and an agent with nothing to pick is taken at once. The panel holds what is picked
and applies it once as it closes: a model or effort changes in the bot's own chat, another agent or login opens it a new session. The chat the bot left then keeps a line over its top (`bot_former.go`), a `Muted` `RadiusMD` ground
inset 8dp: the new provider's mark, "*bot* now runs on *provider*. This chat stays on *old*.", Hand off ghost `xs`
(gone once asked) and Open new chat `VariantSecondary` `xs`.
Under the fields, **GIT** is three 32dp rows (`switchRow`: what it lets the bot do, the command it stands for in muted mono, a small `Switch`, no glyph),
and under them, only while a switch is off, one `Stat` in `ToneWait` with `triangle-alert` per reason a session of the
bot does not hold them (an old lich-plugin, a chat that runs no hooks). **MCP SERVERS** is the same row a server of lich's
library, its command for the detail; a server Settings turns on for every session reads "On for every session in
Settings" with its switch disabled and on. A bot whose agent takes them only in the chat, drawn in its terminal, gets
a `Stat` in `ToneWait` with `message-square` under the label, and one whose agent takes none on this system (Crush on
Windows) the same with `ban`; an empty library a muted line and a `HoverLink` to Settings › MCP servers, under it where both do not fit; a switch
changed since the bot came on screen a `Footnote` under the rows, never before. **WHAT IT KNOWS** (`bot_tab_files.go`), only while there is any, is a 30dp row a
file of the bot's home, its notes (`INSTRUCTIONS.md`, `MEMORY.md`, each `CHANNEL-<name>.md`) with their age, then its skills with `book-open`,
the description muted and "skill" at the end, both with the Artifacts row's menu without Attach to prompt. A file changed since the person last
looked carries its `DiffStat` and a chevron in the menu's slot at rest; a click unfolds its diff under it in the chat
edit's code view (`chat_edit_diff.go`) and a second folds it and marks it seen, while an unchanged one opens on the
stage. One the bot deleted keeps a row after its kind, in path order, with `file-x` and its name muted, until it is
seen. Remove bot role in `Destructive` is the page's foot, put while the rest scrolls.

A channel is a row of the Bots list (`sidebar_channel_row.go`, A row above); no folder files a channel.
Opening it puts the channel on the stage in the session's place and its rail in the dock's
(`channelStage`, The channel's rail below). The island's header (`botHead`) is the channel's picture at 36, 12 from
the island's edge and 8 over and under it, the name in `TextBase` semibold and the topic muted in `TextXS`, edited where it stands ("Add topic" with
none). No provider mark stands in the header or on a message.

**A channel reads as a group conversation** (`channel_talk.go`). The person's messages are the chat's balloon at
the right, their file cards over it. A member's are balloons of the same tone (`Accent`, `RadiusXL`, 12 by 8) at the
left, `TextSM` as the person's, stopping 80 short of the column's right: the text as an answer's Markdown (paths,
`#` refs and the images they name, `chatShots`), then the file cards it attached. Messages in a row from one author
are one group, 4 apart: the member's name once over it (`TextXS` medium muted, on the balloons' text) and its 36dp
look, still, beside the last one (a bot no more has its provider's mark, centred there). The face takes no height, so
a row does not move when the face leaves it for a new one. Groups stand 16 apart. Nothing is folded: a long answer
shows whole.

**The files a turn changed** hang under its message (`channel_changes.go`), on the balloon's own column, 4 under it,
shut: a conversation of several bots leads with the words. Shut, it is the chat card's head as wide as its words
("Changed 3 files", the summed `+a -d`, a chevron), and one file is its line instead (type, name, folder, counts,
chevron). A click opens the chat's card (`chatFilesCard`) the column wide, its head shutting it again; past 6 files the
first 5 show. A file's diff is read when its row opens, and one lich kept only part of says so in a muted line under it.
The thread stays put while it opens, so it opens under the pointer.
A turn that ended with no message, stopped or not, shows the same card 4 under its `worked` line, and the row keeps 4
under the card, as an event's padding.

**Time** is one centred `TextXS` `Dim` line when the thread starts and after a quiet of 15 minutes or more
(`channelPause`): "Today, 11:02", then the time alone while the day is the same. A handoff is its sender's balloon,
with a centred line under it, "Handed to", the member's face at 18, its name and the time; the line ends the group. A task handed to a bot since deleted has no
name left and draws no line.

**A balloon's details** show beside it, to its right (to its left for the person's), never over its text or past its
top: a popover-toned strip with the float edge, `TextXS`, 8 between items, that moves nothing. Only what stands whole
in the free width is in it, nothing cut: the time (the time line's face) and the copy button always, "worked *3m* ›"
(`workedOn`; a click opens the seat) when it fits, the author's role last. A member's balloon stops 80 short of the
column's right, or as far as the time and copy button take where a larger text needs more (`messageDetails.room`).
The strip shows under the pointer or while the keyboard is on one of its buttons, which stay laid out unseen for Tab.
The message's menu always has the role and time as a label, and the worked row with the same click.

**A reply** draws the message it answers inside its balloon, over its text (`channel_quote.go`): the bar of a quote
in a message, the author in semibold ("You" for the person) and the text, muted, two lines at most, broken between
words. A click takes the thread to the original, reading older pages until one holds it; an original that is gone
still draws and does not click.

**Waiting on the person** says nothing in words: the member's last face in the thread, its face on the channel's rail,
the channel's row and the rail's Bots dot take the marks of a bot that waits (`onPerson`).

A member called with
@ reads as its face at 18, still, and its name in medium (`markdown.Mentions`), a bot's look or a plain session's
provider mark, in members' messages and the person's; code, links and addresses keep what was typed, a name that is
no member's stays written, and what is selected and copied is still @name. Both take the chat's
right-click menu, its Comment over a selection, and the jump pill (`channel_thread.go`, every piece the chat's own,
on a `chatPane` per channel). What is no message is a thread event, its glyph centred where the look stands and its
words on the balloons' column: the member's look, still, and "*name*
worked *3m* in its session" when a woken member's turn ended with no message of its own to say it (the look in an 18dp box that takes the glyph's height,
so the row stays as tall as the others; one that is a bot no more has its provider's mark), the same face and "*name*
joined" or "*name* left" with no chevron when a member comes or goes, `octagon-pause` for a handed-on request stopped, and
a chevron opens the seat it names. Under
the messages each member whose seat waits on a permission or a question has a raised row, 36 tall at `RadiusLG`, on
the balloons' column, 12 under what is over it: `clock` and "*name* is waiting for you" in `ToneWait`, what it asks in medium when
its agent says, a chevron, the whole row opening the seat. A member whose seat is in a turn that has done more than read (`reads`) has a live block at the thread's end, one per member,
the earliest woken first (`channel_live.go`). A balloon holds only what a member said, so what it is doing stands
outside any: its look at 36 playing its seat's state, and on the middle of the look's height, from where the balloons'
text starts, its name in `Soft` medium, the step, `Space(2)` after it, and the turn's time, `Space(2)` after that. Name
and step are at the messages' `TextSM` on one baseline with the time, muted at `TextXS`; the step alone shimmers. The
name always shows, under a message of the same member too: there the message hands its face to the line, `Space(1)`
under it. A group's `Space(4)` is over the first line otherwise and `Space(2)` between two lines. A narrow column cuts
the step alone, with "…", and keeps the name and the time whole. The step is in the chat's running-call words, but a
terminal command (`kindOf`) reads "Running a command", the whole command in a tooltip over it; the line of a session
under the member and the rail still spell it. It reads "Waiting on *n* sessions" while the seat runs none or one of
lich's tools and its children work. Under the line a 28dp `NavRow` per session the seat opened that still works or
waits, its mark on the balloon's text and its fill reaching 8 past it: the name in `TextXS` medium, its step muted and
truncated, `arrow-up-right` at the end, the row opening the session. Who it
handed to is no row: a handoff is the member's own message in the thread. The block goes when the turn ends. A turn that only reads shows on the member's face on the rail alone, so a member that reads and stays
quiet never flickers in. A seat, a member's own conversation in one channel, is no row of the sidebar: it opens
from those chevrons, a member's card and the Bot tab, titled "*name* in *channel*" in the band, the bot's tab
in its dock. The thread and the composer stand in the chat's column (`chatColumn`). The composer is the chat's box without its model and mode chips: cards and comments over the text,
the "+" and Send in its foot, the `#` list over it, Ctrl+R's search in the foot, and a draft per channel. New channel follows Worktree in New: name (taken: `Destructive`
ring and line), topic, the project's bots as checks in a bordered list with "First" at the right of the
one that is, *n* of *total*, and, from two checked on, the First select with its line. A bot to check is a 32dp row
in both: its box, its look at 24dp, still, name and role, no provider mark. The list stops at six rows and a half
(`channelPicksMax`) and scrolls inside its border on the plain `ScrollArea`, since the thin one's bar would cover
"First". With no bot in the project the dialog has no field: its description says so, and New bot stands in
Create's place and opens that dialog.

New bot is New's last item (`bot_dialog.go`), and the Bot tab offers it where there is no bot to show. The dialog: the chosen look at 64dp beside Name, Role, the Agent select (the
providers New launches, each with its mark), and Look as one row of the eight 32dp stills in `NavRow` tiles, the
chosen one lit, preselected with the look the project's bots use least. Create opens the session named at birth,
then gives it its role and look, and shows it with the dock on Bot; it stays disabled until Name and Role are
filled, and a failure is a toast with the dialog still open.

A bot lives in the Bots list, never under a folder or the pinned block: a bot filed or pinned before it had its
role stays there in the store and shows in Bots, its unfiled children with it, and no card is dropped into the
list or filed from it. A bot's row or session is still dragged onto a pane.
A bot's own chat leads with it (`bot_chat.go`), on every provider's chat: the agent's rows stand in a
60dp column (`channelMarkColumn`), the first after the person under the face at 48, the name in `TextBase` semibold and the time, no role.
A finished turn's "Worked for" line is that head's "worked *48s* ›", a stopped or failed one its own words. Only the
answer under way plays a state, and its face takes the place of the working spinner. Whatever leads an answer (text,
a call, a fold, a file) stands 4 under the name: under a finished turn's head the face takes no height, the rows
beside it (`underFoldHead`). The composer's hint is "Message {name}". Empty, the chat is the face at
128, the name at 22 semibold and the role muted, in the middle over the composer at the foot, with no question and no
mark. The composer is already where it stays, so the line under it keeps its size and the first message draws with no
run.

A look is a 32px sprite sheet per character (`bot_look.go`, `botlooks/`), drawn only at a
whole multiple of its frame and nearest-neighbour; the faces of a sidebar row (32dp), a channel's picture and
a channel's lists (24dp) are the exception, a drawing decision, as is a chat's 48dp face on a 1x screen
(`drawFullLook`, never smoothed). It plays the pose of its session's state (working, waiting, a
quiet run once, a finished turn once) and asks for a frame only when the next one is due; at rest, and paused, it
holds a frame, so a still bot redraws nothing. At rest on its sidebar row a bot's eyes glance away from the centre,
left, right, up or up and right, one per bot by its id (`bot_gaze.go`); the pointer on the row centres them, each time
one of three ways drawn at random (the glance sliding back, a blink, a wink), and leaving it glances them out again.
Only the row does this: the rail, the Bot tab and a channel keep the eyes centred, and a bot in any other state keeps
its state's pose under the pointer.

A routine that came due reads in the chat as one muted line, `repeat`, its name and time
(`chatRoutineLine`): the prompt it hands the agent is the agent's to read.

#### The channel's rail

A 48dp island on `Sidebar` at the channel's right (`channel_rail.go`), its controls 32dp boxes at `RadiusLG`, 8
from its edges (a face's box 36, 6 from them), filled `Accent` while what they open is open. From the top: Work (`list-checks`), 16 of room,
the members' faces in the order they answer, 6 apart, and `+` (Add member). A face is the member's look in a 36dp box
playing its seat's state (a bot no more, its provider's mark), with one dot, `ToneWait` on a ring of the
island, over its bottom right corner while it waits on the person. Faces that do not fit scroll between Work and `+`, which stay put. Hints
open to the left: "Work", "Add member", a face's "*name* · *role*".

A face drags to another place in the order, with no handle: it lifts onto `Popover` with `ElevationMid` and the
`Border` hairline, the others step aside, and dropped the new order shows at once and is sent whole
(`channels.Reorder`). Letting a drag go is no click.

One thing floats at a time: a member's card, Add member or a floating Work. A docked Work stays under the first
two, so the thread keeps its width. What floats hangs with its right edge 14 from the rail and closes on Esc or a
click outside, as every popover does; Esc leaves a docked Work alone, whose button stays lit. It hangs where it
opened until it closes or the stage changes size, whatever the rail does under it, and a floating Work shuts with
the channel it was opened on.

- **Work** is a 300dp island between the thread and the rail, shut until asked for. Where docking it would leave
  the thread under 480dp (`channelThreadMin`) it floats over the thread instead. A screen header's line ("Work"
  and the count), then Waiting on you, Working and Done, each a `SectionHeading` with its count, 12 apart, an
  empty one left out. A row is a 28dp `NavRow`: the opener's look, still, in an 18dp box, the session's title in
  `Soft`, and at the end its pull request (number mono muted and one glyph: an open one's checks in the Pulls list's glyphs
  and tones, running a `circle-dot` in `ToneWait` instead of its ring, else the state's glyph, which drafts and
  GitLab keep), with the clock in `ToneWait` while it waits, or else its corner while it works and a faint check
  once done. No session is one `Dim` line where the first row would start.
  **Delivered** closes the panel: the merged pull requests of the sessions no longer open, newest first, a row
  being the member's look (its initial once neither its bot nor its chat is there), the session's title, the number
  and the merged glyph in `ToneMerged`. Five, then a "Show N more" row on the titles' column that shows the rest in
  place. A title a Work or Delivered row cuts is whole in a tooltip. The header counts open sessions alone. Nothing delivered is no group, and with deliveries only, no line
  says there is no session. A click opens Pulls, another repository's the browser.
- **A member's card**, 280dp, its top 8 over its face: the look at 32dp, name `SemiBold`, role `Dim`, what it
  does and for how long, then `Space(3)` apart its seat's context and, from 80%, its account's limit, each as the
  context tooltip draws a block (title and share, `GaugeBar`, the limit's reset muted under it) in the bar's own
  tones, then a Work row per session it opened from this channel, scrolling in the room left, and always
  under them the order line ("Answers first.
  Drag to change the order." on the first alone) and Open conversation (`VariantSecondary`), its seat or, before
  it has one, the bot's own session. While the seat's turn runs in a chat, stopped on a request included, Stop
  (`square`, `VariantSecondary`) stands beside it, `Space(2)` off, and goes under it where the two do not fit;
  under them a muted line says the sessions it opened that still run keep running. Stop asks nothing first and
  closes the card.
- **A seat that waits on the person** is answered over the channel's composer, `Space(2)` above it, in the chat's
  own permission or question box (`channel_ask.go`): the bot's face (`mentionFaceSize`, still, with no waiting
  badge) where the chat has its dot, its name where the chat names the provider, and a plan inside the box, since
  the channel has no conversation to hold it: the plan alone scrolls, its question and answers always in view.
  A box's scrollbar stands in the middle of the padding, clear of the text and the edge. Several waiting get a pill per bot over the head, in the order they asked, the face in
  each and none on the head; the one on show stays until answered. The box never takes the keyboard: a click on
  it or Tab puts it there, and only then do the answers wear their key caps and a row light. A seat in a terminal
  keeps the wait row, which opens its session.
- **Add member**, 280dp and no taller than 360, its top level with `+`'s: the search and a row per bot of the
  project, scrolling under the search, each check saved at once.

### The app rail

The column on the canvas at the window's left (`rail.go`), 38 wide, no island: 32x28 buttons at `RadiusXL` a
gutter in from the window's edge and a gutter off the sidebar, 16px icons, `Space(1.5)` apart, the open screen's
filled with `Accent`. It is the only way into those screens from the chrome: the top bar keeps the lich mark over
the rail and the project tabs from the stage's edge. Sessions and Bots leave any of them. An extension's button is the
rail's own, its `iconFile` picture in its colors or as a silhouette, and wears an amber dot while the extension
restarts, a red one once it failed. Notifications wear an amber dot while something is pending, the Marketplace a red
one while an extension or theme update is out. The Marketplace is a screen of its own, without Settings' nav.

A lich bot's glyph is the flame with eyes (`icons.BotMark`), wherever a glyph means a bot: the rail's Bots, the
dock's Bot tab, New › Bot, Make it a bot and the empty Bots screen. Lucide's `bot` is an agent's subagent.

It is one list in two groups, the person's to arrange (`rail_layout.go`). By default: at the top Sessions, Bots,
Pull requests, Services (with a project on screen), Usage and one button per extension screen; at the foot
Notifications, Marketplace, Guides (with the Welcome) and Settings. A new extension's screen enters at the end of
the top, and one that left keeps its place.

- **⋯** shows only when the height cannot hold every screen, after the last icon of the top: the top gives way
  first, from the bottom up, then the foot. Its menu (`rail_menu.go`) opens beside it, 190 wide, a menu's rows:
  icon, name, dot. The ⋯ wears the worst dot in the menu (red over amber) and is filled while its menu or one of
  its screens is open.
- **Drag** any button, Sessions and Bots too, inside the rail, inside the menu or between them; where it would land is a
  dashed slot, and resting on the ⋯ opens the menu. Let go off the rail and the menu, or press Esc, and nothing
  moved.
- **Right-click** a button or a menu row (Shift+F10 from the keyboard): Move up, Move down, Hide (every screen but
  Sessions and Bots) and, once the order changed, Reset order. Hidden items, a submenu that brings one back to its place, is
  there and at the end of the ⋯ menu only while something is hidden; the empty rail offers it too. A hidden
  screen shows no dot, and hiding the open one goes back to the sessions. Sessions and Bots wear an amber dot
  while something in their list waits on the person. Otherwise, and only while their list is out of sight (the
  other list up, or a full screen or a layout's sidebar in its place), a 5dp `Foreground` dot with no count says
  it holds something not seen: a turn that ended unread on a row, or for Bots an unread channel too. A pane of
  the layout on screen has its row there and lights nothing. It goes when that was read, not when the list
  opens. One dot a button.
- **Sessions or Bots with a layout on screen** leaves it for that list, the focused pane's included; the layout
  stays in its tab. The stage takes what the list had there last outside every layout, else its first such row,
  else nothing, so a list whose rows are all panes opens over an empty stage.
- The guided tour keeps the button it points at on the rail, hidden or not.

### The collapsed sidebar

Collapsed, the sidebar leaves the window whole: only the app rail stays and the stage starts where the sidebar
did. It slides out under the rail and back, in the full screen's time and curve, and the stage takes its new
width at once. It is stored (`lich.sidebar.open`), and starts out of sight with no slide.

- **The pointer at rest on the rail's Sessions or Bots** (`sidebar_peek.go`) brings that list out over the stage,
  as wide and where the open sidebar stands, with the 1px floating edge and a shadow. With one list out, the
  other button swaps it at once. The lit button stays the screen's, and the two have no hint while they do this.
- **A click** on either goes to its screen, the sidebar still collapsed. On the screen already open it keeps the
  list open, as the button at the list's top right and the hotkey do; a list kept open that was not the screen's
  takes the stage to it.
- **A layout's sidebar** is what either button brings out while a layout is on screen.
- **A full screen** brings nothing out.
- **A guide** whose step is on a card or on New brings the list out.
- **A search** closes once the list is out of sight: an unseen filter would narrow what the next and previous
  session shortcuts walk.
- **The amber dot** on Sessions and Bots says someone in that list waits on the person, collapsed or open.

### The peek

A collapsed panel comes out over the stage when the pointer rests (`panel_peek.go`): the sidebar on the rail's
Sessions or Bots, the dock from the window's right gutter once it is off the stage (see The narrow window). The
stage keeps its width, so the terminal is not resized and nothing the agent printed rewraps; only keeping the
panel open, from its button or the hotkey, gives it the stage's room. Both slide in and out on the same curve
(`dockSlide`), take no input while moving, and wear the 1px floating edge (`peekEdge`), which they drop once
docked. Through the dock's slide beside the stage, the chat follows the stage's edge on every frame and a
terminal keeps its grid until the slide lands, so the agent redraws once, after the motion. A page in the stage
is a window of the system's that nothing the window draws covers, so the panel's box each frame
(`floatingBoxes`) is what the page cuts out of itself. The sidebar comes out after `peekOpenDelay` (150ms) of
rest; the dock comes out the moment the pointer touches the window's edge, even a flick that goes on past it
within one frame, since the edge is somewhere you throw the pointer, not something it crosses on its way. A
pointer gone out of the window across that edge still counts as on it until it comes back onto the stage. A panel
goes back `peekCloseDelay` (300ms) after the pointer left it, never while a menu, a field or a drag in it is in
use. A press on the stage beside a list out by the pointer alone reaches the stage. Escape goes to a field or
menu in the list before it sends a pinned dock back. The dock never closes: it is docked or collapsed, and opens
on the tab of lich's it was last on (`lich.dock.tab`, Code until one is stored; an extension's tab is not stored,
as its surface is placed only after the first frames). A tab opened from a balloon brings a collapsed dock out
until the pointer has been in it.

### The narrow window

The conversation, a terminal, a bot's chat or the editor, never goes under `paneMinWidth` (480) for the dock; in a
layout the 480 is the whole stage, not each pane. The dock gives first, down to its narrowest (320, more where its
tabs need it), and past that it leaves the stage as a collapsed one does. Neither touches the person's width or
collapse: a wider window puts it back as it was, without a slide. The sidebar does not give.

While the dock is off the stage, collapsed or for room, the header of the session, bot, editor or top right pane
(a browser pane in an island of its own at the bar's end) ends on a `panel-right-open` button that brings it over
the stage on the tab it was on, raised (`Popover`). Opened by that button or the hotkey it stays until the dock's
own button, Esc or a press on the stage; by the window's edge it goes as the pointer leaves. A file opened from it
takes the stage and the dock goes.

Over the stage the dock keeps the person's width, but leaves at least 64 (`dockOverStrip`) of the stage in sight, even
under the dock's own narrowest; the width cut to is never stored. Brought by the button or the hotkey, a press on what
stays in sight sends the dock back and reaches nothing under it, and the pointer does not scroll or hover there;
brought by the window's edge, the stage takes the pointer as it always does. A plain terminal and a screen with no
session have no header, so only the edge and the hotkey bring it there. In a narrow window the dock's own button only
closes it.

## Motion

Motion says where something came from and where it went. It never holds anything up: a session's pane opens
at once, whatever its row is still doing.

- **Rows move in and out of the list.** Coming in (a mother or a folder opens, a session appears), the row
  opens with its name already on it and the mark comes in after; leaving (a mother or a folder folds, a
  session closes) plays the other way. A folder's last session leaving fades the folder's header and closes
  its tray after it; a new folder plays that backwards. The rail moves the same way, in the same timings, its
  marks without the names. Timings live in `sidebar_tree_motion.go`. A folded folder keeps its tray until its
  rows have left.
- **A dragged card lands where the list keeps it.** While it is in the air its slot draws a dashed ring
  (`sidebar_drag_links.go`); a mother in the air folds over her children, and the slot only stops where the
  list will keep the card (`treeSnap`). The card in hand stands on `ui.ElevationMid` with the floating ring. A
  block the card would go to lights its whole tray, a border in its color, in the open sidebar and the rail alike.
- **Other lists** enter and leave with `ui.Presence`: 160ms in, 180ms out, from a 0.6 scale at the top
  edge. The chat's rows use `LayoutFlat`, the same timings with no scale (see The chat view). A fold is
  `ui.Collapse`, 200ms.
- **A floating surface grows from where it was called** (`panelMotion`, `chat_panel_motion.go`): 160ms
  ease-out from a 0.92 scale, its edges opening from the origin and its shadow kept whole as it grows. A panel
  over the composer grows from the box's right corner, where its chips stand; the / and @ lists and the question
  card from its left, where they are typed; Vim's completion menu from the word it completes; the Latest pill, a
  layout's drop label, the notes bar, the browser's JS dialog and the theme trial bar from their own edge. A change
  of what one shows fades the new content in over 120ms. They shut at once, so the frame that shuts one shows it
  gone.
- **Menus and dialogs** open the same way, over 160ms ease-out from 0.92 (`surfaceEnter`, `surfaceZoomFrom`), a
  menu from its anchor's side; a menu shuts at once and a dialog leaves in 100ms (`dialogExit`).
- **One motion per arrival.** An item another motion brings in is settled in `Presence`
  (`Presence.Settle`), or Presence plays its own entry once the first one hands the item back, and the row
  jumps.
- **A moving item takes no input**, but advances its tween before `gtx.Disabled()`: a disabled context drops
  the redraw request, and the motion freezes on its first frame.
- **A click shows in the frame that took it.** Gio draws one frame per event, so a click read after the
  thing it changes was laid out leaves the old state on screen until the mouse moves. Read the click before
  that layout, as `actGit` does for Changes, whose stage comes before the balloon that opens it.
  A control that opens, closes or resizes something laid out elsewhere gets a `frameRig.click` test
  (`stale_*_test.go`), which fails on exactly this.

### Reduced motion

On when Settings › Interface says On, or says System and the system asks for less motion. Everything then draws its
final state in the frame it changes:

- Rows, folds, panels, menus, dialogs and toasts come and go at once: no slide, scale or fade. What follows the hand, a
  dragged card or a scroll, still moves with it.
- What only says "running" by moving stands still: a shimmering verb is plain text and the flame holds one frame. The
  clock beside them keeps counting, so work still reads as going on. A spinner with no clock beside it keeps turning:
  a status corner, a ring, an indeterminate download bar and the address's loading line.
- What moves on its own stands still too: a skeleton's pulse, a dot's beat, a bot's pose, the backdrop's field, the
  Welcome's flames and the agent cursor's glide.
- Nothing waits for a motion that is not drawn: what an animation's end sets off happens at once.
- A new animation says what it draws here before it ships.

## Fixed by decision: do not "fix" these

- **The bundled themes stay achromatic.** A colored palette is a custom theme, not a widget's color.
- **The layout**: top tabs, left sidebar, terminal, right dock always there (docked or collapsed), the footer a
  line at the foot of each session's island, and Changes over the whole stage. An extension's panel rises from the stage's
  foot, one panel at a time, and its dock surface is a tab of the dock. It takes height, never width: fewer
  terminal rows repaint, while fewer columns would rewrap what the agent printed.
- **Pinned project tabs** stay at the left of the top strip, grouped before unpinned tabs with a wider gap
  between the groups (`tabGroupMargin`), never a rule; they carry a pin glyph and close from their context menu
  only.
- **Semantic color**: it carries meaning.
- **Buttons do not move when pressed**; only their color changes.
- **A session's sidebar row is one line.** Its branch, pull request and changes are in its tooltip; a name too long is cut,
  not wrapped.
