# Theme JSON

lich ships bundled `light` and `dark` themes and accepts user-imported JSON themes.
The Appearance settings can save a valid dark starter template that uses hex
colors everywhere but the two tone tokens; it is `themes/template.json`, embedded in the binary, and it names every
supported color.
Imported themes are stored under the user config directory:

- Production: `<config-dir>/lich/themes/<id>.json`
- Dev mode (`LICH_DEV`): `<config-dir>/lich/themes-dev/<id>.json`

The file name is managed by lich on import. A stored theme lich cannot load (a
file that fails the rules below, is named anything but its own `<id>.json`, or
carries a newer `formatVersion`) is not dropped: Marketplace › Themes lists it
as a theme that can't load, with the reason, and it can be removed from there. A
file whose name is not a valid theme id is not one lich could have written, and
is skipped silently.

The theme format and the pack manifest are covered by lich's semver promise; see
[stability.md](stability.md).

## Import Shape

```json
{
  "id": "tokyo-night",
  "name": "Tokyo Night",
  "scheme": "dark",
  "app": {
    "background": "oklch(0.18 0.05 276)",
    "foreground": "oklch(0.92 0.03 270)",
    "card": "oklch(0.22 0.05 276)",
    "card-foreground": "oklch(0.92 0.03 270)",
    "popover": "oklch(0.22 0.05 276)",
    "popover-foreground": "oklch(0.92 0.03 270)",
    "primary": "oklch(0.75 0.13 255)",
    "primary-foreground": "oklch(0.14 0.04 276)",
    "secondary": "oklch(0.27 0.05 276)",
    "secondary-foreground": "oklch(0.88 0.04 270)",
    "muted": "oklch(0.25 0.04 276)",
    "muted-foreground": "oklch(0.65 0.05 270)",
    "accent": "oklch(0.32 0.07 276)",
    "accent-foreground": "oklch(0.92 0.03 270)",
    "destructive": "oklch(0.7 0.18 25)",
    "tone-pass": "oklch(0.72 0.14 160)",
    "tone-wait": "oklch(0.8 0.15 75)",
    "border": "oklch(0.95 0.02 270 / 12%)",
    "input": "oklch(0.95 0.02 270 / 16%)",
    "ring": "oklch(0.75 0.13 255)",
    "chart-1": "oklch(0.75 0.13 255)",
    "chart-2": "oklch(0.78 0.13 150)",
    "chart-3": "oklch(0.82 0.13 85)",
    "chart-4": "oklch(0.73 0.15 320)",
    "chart-5": "oklch(0.76 0.14 25)",
    "sidebar": "oklch(0.16 0.04 276)",
    "sidebar-foreground": "oklch(0.92 0.03 270)",
    "sidebar-primary": "oklch(0.75 0.13 255)",
    "sidebar-primary-foreground": "oklch(0.14 0.04 276)",
    "sidebar-accent": "oklch(0.27 0.05 276)",
    "sidebar-accent-foreground": "oklch(0.92 0.03 270)",
    "sidebar-border": "oklch(0.95 0.02 270 / 12%)",
    "sidebar-ring": "oklch(0.75 0.13 255)"
  },
  "terminal": {
    "background": "#1a1b26",
    "foreground": "#c0caf5",
    "cursor": "#c0caf5",
    "selectionBackground": "#33467c"
  }
}
```

`formatVersion` is optional and names the theme file format; omitted means `1`,
the only format so far. lich writes it into every theme it stores. A lich that
reads an older format than the file declares refuses the theme by that number,
instead of by whichever token it no longer recognizes.

`origin` is optional in imported JSON. The backend overwrites it with `custom`
before saving. `source` is written by lich for a theme installed from a
repository (below) and stripped from a picked file — a standalone theme carries
no version and is never updated in place.

## Schema

`themes/lich-theme.schema.json` is generated from the token sets and color
patterns the importer itself validates against. Naming it turns the rules below
into editor completion and errors, before the file is ever imported:

```json
{
  "$schema": "https://raw.githubusercontent.com/lichdotdev/lich/main/themes/lich-theme.schema.json",
  "id": "tokyo-night"
}
```

The saved template already carries the line, and lich ignores the key on import.

The URL follows `main` rather than a release tag: the schema is generated and
checked in, so a tagged copy would need a release commit rewriting its own
`$id`, and the file an editor fetches always describes the newest format. What a
given lich accepts is decided by `formatVersion`, not by the schema URL.

## Theme Repositories

A repository is the versioned way in. It is a plain git repository with a
manifest at its root and one or more theme files beside it:

```
lich-theme.json      { "name": "Sample pack", "version": "1.2.0", "minLichVersion": "0.51.0" }
tokyo-night.json
gruvbox.json
```

- `name` is required and cannot exceed 128 characters.
- `version` must be `MAJOR.MINOR.PATCH` (a leading `v` is accepted and dropped).
  A pre-release is rejected.
- The manifest deliberately does not list the themes. Every other root-level
  `*.json` is read as one, up to 32; anything else in the repository — `README`,
  subdirectories — is ignored.
- Version is per repository, not per theme. Installing takes the whole pack, and
  so does updating it.
- `minLichVersion` is optional: the oldest lich release the pack is written
  for, as `MAJOR.MINOR.PATCH`. An older lich refuses the install or update and
  names the version it needs; what is already installed stays as it is. A dev
  build, or one between release tags, cannot be ordered and skips the check.
- `formatVersion` is optional and follows the same rule as in a theme file:
  omitted means `1`, and a newer one is refused.

Install clones the repository shallowly into a temporary directory, validates
the manifest and every theme, and only then writes. One invalid file fails the
whole install — a half-installed pack is worse than a rejected one. Theme ids
already present are reported back for confirmation before anything is replaced.
The clone is discarded: an update is another clone.

The stored theme records where it came from:

```json
"source": { "url": "https://github.com/you/lich-themes.git", "version": "1.2.0" }
```

lich looks for a newer version on its own, when it starts and every six hours:
it clones each repository once, whatever number of its themes are installed,
and compares the manifest's `version` with the installed one. A repository the
[catalog](#listing-in-the-catalog) lists is not cloned: its newer version is the
one the catalog lists, so a pack from the catalog never moves past what the
catalog vouched for. A newer version shows on the pack's row under Installed in
Marketplace › Themes, with **Update**, and raises a toast once per
version: **Update** installs it, **Later** puts that version off. Several packs
at once share one toast that opens the Marketplace. **Check for updates**,
beside Installed, looks now. lich never installs an update by itself, and a theme
imported as a single file has nothing to check.

Updating re-clones that URL, or fetches the commit the catalog lists for it,
and installs the pack again when the manifest carries a newer version; an equal
or older one is reported as up to date. A
theme the new pack no longer carries — its file removed or renamed — is kept
where it is and stamped with the version that was just installed, so it stops
being offered the same update forever. Remove it yourself if you no longer want
it.

Accepted remotes are `https://`, `ssh://`, `file://`, an absolute path, and
git's `user@host:path` shorthand. Everything else is rejected before git runs:
`ext::` resolves through a remote helper that executes a shell command, and an
argument starting with `-` would be read as a flag. Credential prompts are
disabled, so a private repository fails instead of hanging — authentication
rides the ssh key git already has; credential helpers are switched off for the
clone.

### Start a repository

```bash
mkdir my-lich-themes && cd my-lich-themes
git init
cat > lich-theme.json <<'EOF'
{
  "name": "My themes",
  "version": "1.0.0"
}
EOF
```

Put a theme beside it. Marketplace › Themes › **Install from…** › **Download template** writes a valid
starter naming every supported color — save it into the repository, then set its
`id`, `name` and `scheme`. File names inside the repository are yours; lich
stores each theme as `<id>.json` under its own directory on install.

```bash
git add . && git commit -m "themes"
```

An absolute path is an accepted remote, so the repository installs before it is
pushed anywhere: **Install from…**, paste the directory, **Install**. Once it is on a
host, the clone URL is what other people paste.

Shipping a change: edit the themes, bump `version` in the manifest, commit and
push. An install still on the old version is offered it within six hours, or at
once with **Check for updates**; forget the bump and nothing is offered.

## Listing in the catalog

Marketplace › Themes lists, under Available, a catalog of packs anyone can install
with one click. It is built from
[github.com/lichdotdev/themes](https://github.com/lichdotdev/themes): its
`themes.json` lists repositories as `"<owner>/<repo>"`, and a build there reads
each one every hour and writes `catalog.json`, which lich reads from
`https://raw.githubusercontent.com/lichdotdev/themes/main/catalog.json`.

To get a pack listed, publish it as a [theme repository](#theme-repositories)
and open a pull request adding it to `themes.json`. A check comments on the pull
request with what fails; a maintainer approves the first listing, and every
later version is picked up within an hour. Run the same check yourself with
`go run ./cmd/catalog check <owner>/<repo>` in that repository.

What the build checks is structural: a manifest with a name and a
`MAJOR.MINOR.PATCH` version and a description of at most 200 characters; 1 to 32
themes, each with a valid id that is not `light`, `dark`, `system` or `match`, a
name, a `dark` or `light` scheme, a `pair` in the same pack, the app colors the
previews draw with and all 16 terminal colors; and no pack id (the repository
name without `-lich`) or theme id another listed pack claimed first. lich
validates every color again when it installs.

A pack is pinned by commit. The build records the commit each version was first
listed at in `versions.lock.json`, and that record never changes: a version whose
files change afterwards stays listed at its first commit, so bump the version to
list a change. lich installs a listed pack by fetching that one commit and
refuses it when the manifest there is not the listed version. A new version that
fails a check keeps the pack at its last good entry, with the reason in `held`.

`catalog.json` carries every theme in full, so the window draws a pack's
previews, and lets you try a theme on the whole window, before anything is
installed:

```json
{
  "formatVersion": 1,
  "generated": "2026-11-21T14:00:00Z",
  "packs": [{
    "id": "rose-pine", "name": "Rosé Pine", "description": "…",
    "publisher": "lichdotdev", "official": true, "stars": 2,
    "repo": "https://github.com/lichdotdev/rose-pine-lich", "repoId": 1,
    "license": "MIT", "version": "1.5.0", "commit": "<40 hex>",
    "minLichVersion": "0.53.0", "updated": "2026-11-02T00:00:00Z",
    "themes": [{ "id": "rose-pine", "name": "Rosé Pine", "scheme": "dark",
                 "pair": "rose-pine-dawn", "app": {}, "terminal": {}, "syntax": {} }]
  }],
  "revoked": [{ "repo": "https://github.com/…", "repoId": 2, "reason": "…" }]
}
```

The format is `api.ThemeCatalog`. lich refuses a `formatVersion` newer than it
reads and keeps the last catalog it read when a new one cannot be read. A
repository in `revoked` is no longer offered; what is already installed from it
stays, since a theme is data and runs nothing.

## Syntax Highlighting

`syntax` is optional and colors the code in the review, diff and file views. A
theme without it is highlighted in the default palette for its `scheme`, which
is what the bundled themes write out.

Each key is a [CodeMirror highlighting tag](https://lezer.codemirror.net/docs/ref/#highlight.tags),
as `@lezer/highlight` prints it: a tag name, or a modifier applied to one, as
in `function(variableName)` or `definition(propertyName)`. Each value is a
color, or an object with a `color` and any of `bold`, `italic`, `underline`
and `strikethrough`:

```json
"syntax": {
  "keyword": "#c4a7e7",
  "string": "#f6c177",
  "comment": { "color": "#6e6a86", "italic": true },
  "function(variableName)": "#ebbcba",
  "heading": { "bold": true }
}
```

It resolves the way CodeMirror's `HighlightStyle` does: code takes the style of
the most specific tag that has one, so `lineComment` falls back to `comment`
and `function(variableName)` to `variableName`, and code no style reaches is
drawn in `app.foreground`. The modifiers are `definition`, `constant`,
`function`, `standard`, `local` and `special`.

A lich that predates `syntax` ignores the key, so a pack can add it without a
`minLichVersion`.

## Pairs

`pair` is optional and names the theme's variant for the other scheme, by id:
`"pair": "everforest-light"` in Everforest Dark, `"pair": "everforest-dark"` in
Everforest Light. In the native window, with Auto light/dark turned on (Settings ›
Appearance › Interface), the window draws the pair while the OS asks for the
pair's scheme and goes back when it stops; the theme chosen stays the one in use.
The bundled Light and Dark pair each other.

Picking a theme by name (a variant's Use, Keep after Try, or the list in Settings)
always shows that theme: where Auto light/dark would show its pair instead, the
choice turns it off. A pack's Use, which names no variant, wears the pack's variant
of the scheme on screen (else the one it has) and leaves Auto as it is.

A pair can be any installed theme, bundled or custom, and need not point back:
Rosé Pine and Rosé Pine Moon can both pair with Rosé Pine Dawn, and Dawn with
one of them. A pair of the same scheme is an error, and lich lists the theme
among the ones that can't load. A pair no installed theme answers to is not: a
pack removed in part leaves its themes loading, with nothing to follow to.

A lich that predates `pair` ignores the key, so a pack can add it without a
`minLichVersion`.

## Validation Rules

- `formatVersion`, when present, is a positive integer no greater than the
  format this lich reads (currently `1`).
- `id` is required, must match `^[a-z0-9][a-z0-9._-]{0,63}$`, and cannot be
  `light`, `dark`, `system`, or `match`. Windows device names (`con`, `prn`,
  `aux`, `nul`, `com1`-`com9`, `lpt1`-`lpt9`) are rejected too: a theme id names
  a file, and those still address a device even with an extension.
- `name` is required, cannot be blank, and cannot exceed 128 characters.
- `scheme` must be `light` or `dark`.
- `app` is required and must include every token shown in the example. This is
  checked on import: an already installed theme that lacks a token added by a
  later lich release keeps working, and the missing token takes its value from
  the bundled theme of the same `scheme`.
- `terminal.background` and `terminal.foreground` are required.
- Optional terminal tokens are: `cursor`, `cursorAccent`, `selectionBackground`,
  `selectionForeground`, `black`, `red`, `green`, `yellow`, `blue`, `magenta`,
  `cyan`, `white`, `brightBlack`, `brightRed`, `brightGreen`, `brightYellow`,
  `brightBlue`, `brightMagenta`, `brightCyan`, `brightWhite`.
- `app.canvas` is optional: the ground the islands float on. Left out, lich derives it from
  `background`, 8% toward black on a light theme and 35% on a dark one. A theme that sets it needs a lich
  that knows it; an older one rejects the file, so a pack that uses it names the first lich release that
  reads `canvas` in its `minLichVersion`.
- Unknown app or terminal tokens are rejected.
- A `syntax` key must name a highlighting tag, and a style object must set a
  color or a font style. Syntax colors take the same values as `app` colors.
- No color value can be blank or exceed 128 characters.

Each color block takes what its consumer actually parses:

- **`app`** values are CSS colors, so they accept hex
  (`#rgb` through `#rrggbbaa`), a CSS color name, or a color function —
  `rgb()`, `rgba()`, `hsl()`, `hsla()`, `oklch()`, `oklab()`, `lab()`, `lch()`,
  `color()`. Anything that could name a resource or defer a value — `url()`,
  `image-set()`, `var()`, `attr()`, `color-mix()` — is rejected. The window
  draws hex, `rgb()`, `rgba()`, `hsl()`, `hsla()`, `oklch()`, `oklab()`,
  `transparent`, `black` and `white` (`native/ui/csscolor.go`); a theme using
  any other form passes validation and is refused when the window applies it.
- **`terminal`** values must be hex. The terminal draws them opaque, so an
  alpha component is dropped.

Import opens a dialog holding both ways in: a repository URL, or the native file
picker for a single theme. Re-importing a theme whose `id` already exists asks
for confirmation before replacing the stored file; cancelling the confirmation
leaves the existing theme unchanged.

The template download uses the native save dialog, so the file lands where you
choose it; the dialog confirms replacing an existing file.
