# 🖨️ Output

The query commands print the same fields on every system, in three formats. Back
to the [README](../README.md); see also
[configuration](configuration.md).

## 📋 Formats

`-o FORMAT` (`--output`) picks the format, else `UPKG_OUTPUT`; by default
`auto`: human on a terminal and text when piped.

| Format  | Looks                                                                                                                                  |
| ------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| `human` | A table with a bold header, aligned columns, every other row shaded, wrapped to fit the terminal, with links; `info` a box per package |
| `text`  | Tab-separated fields, a record a line, no header or colors: for `cut`, `awk`, and `while read`                                         |
| `json`  | An array of objects named by the fields                                                                                                |

```sh
upkg find ripgrep                        # a table
upkg -c name,rank find neovim            # chosen columns
upkg ls bash | cut -f2                   # 5.3.20-1
upkg -o json info ripgrep | jq -r '.[].url'
```

## 🏷️ Fields

| Command | Fields                                                                                                            |
| ------- | ----------------------------------------------------------------------------------------------------------------- |
| `find`  | name, version, repository, installed, description, the popularity fields, size, origin, worth                     |
| `info`  | name, version, repository, size, license, url, depends, description, source, the popularity fields, origin, worth |
| `ls`    | name, version, repository, size, explicit, description, the popularity fields, origin, worth                      |
| `files` | package, path                                                                                                     |
| `owner` | path, package, version                                                                                            |
| `apply` | action, then `ls`'s fields                                                                                        |

A system that lacks a field leaves it empty. Sizes are in bytes, and in human
output in B, KiB, MiB, or GiB, as pacman prints them, right-aligned in tables,
as every number but the version is, so that their digits line up. `repository`
is the system's package repository, such as Arch's `extra`, and `source` the
project's code repository. `origin` is where a package comes from, the same on
every system: `official`, the system's own repositories; `community`, recipes by
the community, such as the AUR; or `local`, installed by hand from no
repository. Arch tells it now; the other systems leave it empty until they do.

Human output shows a few columns: `find` name, version, installed, origin, size,
rank, worth, and description; `ls` the same without installed. `-c COLUMNS`
(`--columns`) picks others, in its order, separated by commas, for any command
and format; `columns.find`, `columns.ls`, and `columns.info` in
[config.toml](configuration.md#-configtoml) set the human defaults. `info` shows
description, url, source, size, origin, repository, version, outdated, depends,
license, rank, worth, and the popularity fields, in that order, under the name,
which titles each package wherever `columns.info` puts it. Text and json keep
every field without `-c`.

## 📈 Popularity

| Field                         | Meaning                                                                                                    |
| ----------------------------- | ---------------------------------------------------------------------------------------------------------- |
| `arch_installs`               | Share of Arch systems with the package installed, from [pkgstats](https://pkgstats.archlinux.de/)          |
| `debian_installs`             | Share of Debian systems with it installed, from [popcon](https://popcon.debian.org/)                       |
| `aur_votes`, `aur_popularity` | The AUR's votes and popularity score                                                                       |
| `rank`                        | 0 to 100, combining them                                                                                   |
| `worth`                       | Rank for its size: rank ÷ log₂(size in KiB), so a small, popular package is worth more; empty without both |
| `outdated`                    | Why the version is out of date: `update` (a newer one to install), `flagged` (by the AUR)                  |

The [index](index.md) adds them to every package, so they are there on Void,
Fedora, and OpenBSD too. The rank grows 20 for each tenfold share of systems
with the package installed: 100 for all of them, 80 for a tenth, 60 for a
hundredth, down to 0 for a hundred thousandth. It averages Arch's and Debian's
shares; an AUR package without either takes its AUR popularity on the same
scale.

A version is out of date, and red in human output, for any of these:

- `update`: a newer version is installable.
- `flagged`: flagged out of date on Arch or the AUR.
- `upstream`: behind the project's newest release, from Repology.

## 🔃 Sorting

`-s FIELD` (`--sort`) sorts `ls` and the previews of `add`, `rm`, `up`, `prune`,
and `apply`. Numbers sort largest first, and in human output, as `find`, the
largest last, just above the prompt. A field can be given by the start of its
name when no other field starts so: `-s repo`, `-s ex`. A `-` before it reverses
the order: `upkg ls -s -name` lists Z to A. Empty values stay last.

## 🎨 Human output

Each kind of field has its color: names in bold magenta, versions in cyan, red
when out of date, repositories in blue, sizes and paths in cyan, licenses and
votes in yellow, installs and ranks in green, urls and sources underlined,
dependencies dimmed, and `installed` green. A change by sign, such as the
totals' Net Upgrade Size, is red as it grows (`grows`) and green as it shrinks
(`shrinks`). apply's actions: green installs, cyan marks, yellow drift, red
removals and unknown names, magenta ambiguous ones, dimmed what stays.

`[style.fields]` in [config.toml](configuration.md#-configtoml) changes or adds
styles, by field, or by `field.value` for one value. A style is a table:

```toml
[style.fields]
name         = { fg = "#c678dd", bold = true }
version      = { fg = "yellow" }
action.drift = { fg = "bright-yellow", bold = true }
zebra        = { bg = "#2a2a2a" }

[style.fields.url]
fg        = "blue"
underline = true
```

| Key                                     | Is                                               |
| --------------------------------------- | ------------------------------------------------ |
| `fg`, `bg`                              | The foreground's and the background's color      |
| `bold`, `dim`, `italic`, `underline`    | `true` or `false`                                |

A table under `[style.fields]` whose keys are all these is a style; another one
holds fields, as `action` holds `drift`. A style may also be its words, in a
string, for short: `name = "bold #c678dd"`, `zebra = "bg #2a2a2a"`.

The words, and the colors `fg` and `bg` take:

| Word                                                       | Is                                                                  |
| ---------------------------------------------------------- | ------------------------------------------------------------------- |
| `bold`, `dim`, `italic`, `underline`                       | An attribute                                                        |
| `black` … `white`, `bright-black` … `bright-white`, `gray` | One of the terminal's 16 colors, which its theme sets               |
| `color16` … `color255`                                     | An entry of the 256-color palette (`color0` … `color15` are the 16) |
| `#rrggbb`, `#rgb`                                          | A 24-bit color                                                      |
| `bg`                                                       | Makes the next color the background                                 |

The 16 colors are named, black, red, green, yellow, blue, magenta, cyan, and
white, each with a `bright-` one. A value of digits and semicolons alone, such
as `"1;35"`, is an SGR code, used as it is.

A word may also be one of the theme's roles, such as `warn`, or a color of its
palette (see [themes](#-themes)): `action.drift = "bold warn"`. The defaults are
in roles, so a theme changes them all:

```text
name=bold accent  package=bold accent  version=value  repository=info
size=value  path=value  license=note  url=link  source=underline
depends=muted  aur_votes=note  aur_popularity=good  arch_installs=good
debian_installs=good  rank=bold good  installed=good  totals=bold accent
grows=bad  shrinks=good
action.install=bold good  action.install-dep=good  action.mark=bold value
action.mark-dep=value  action.drift=bold warn  action.remove=bold bad
action.keep=muted  action.absent=muted  action.ambiguous=bold accent
action.unknown=bold bad
setting=bold  from.environment=bold warn  from.default=muted
zebra=zebra
```

`header` sets the headers' style, by default the `header` role, underlined in a
plain table; `zebra` shades every other row, and `zebra = ""` shades none.

### 🌗 Themes

A theme is a TOML file: a `[palette]` of named colors, and `[roles]`, the styles
the fields take. upkg has two, `dark`, the terminal's own colors with a gray
zebra, which `upkg` has always looked like, and `light`, darker colors from the
256-color palette where the terminal's fade on white, with a light gray zebra.

```toml
# ~/.config/upkg/themes/nord.toml
background = "dark"            # what style.theme = "auto" picks it for

[palette]
frost  = "#88c0d0"
aurora = "#bf616a"
polar  = "#3b4252"

[roles]
accent = { fg = "frost", bold = true }
bad    = { fg = "aurora" }
zebra  = { bg = "polar" }
```

| Role                    | The fields that take it                                |
| ----------------------- | ------------------------------------------------------ |
| `accent`                | Names, totals, ambiguous names                         |
| `value`                 | Versions, sizes, paths, what apply marks               |
| `info`                  | Repositories                                           |
| `note`                  | Licenses, votes                                        |
| `good`                  | Installs, ranks, what apply installs, a shrinking size |
| `warn`                  | Drift, what the environment sets                       |
| `bad`                   | Removals, unknown names, a growing size                |
| `muted`                 | Dependencies, what stays, defaults                     |
| `link`                  | URLs                                                   |
| `header`, `key`         | Tables' headers, and `info`'s field names              |
| `zebra`                 | Every other row                                        |
| `heat-low`, `heat-high` | The ends of [heatmaps](#-heatmaps)                     |

- A theme takes the palette and roles of the theme it `extends`, else of the
  built-in theme of its `background`, and changes what it sets: a theme of one
  role is a whole theme. A role may name the palette's colors and the base's
  roles.
- Themes are in `~/.config/upkg/themes/NAME.toml`, `/etc/upkg/themes/`, or built
  in, in that order. `upkg config theme NAME` prints one, to start from:
  `upkg config theme light > ~/.config/upkg/themes/paper.toml`.
- `style.theme` (`UPKG_THEME`) picks one by name; `auto`, the default, picks
  `style.dark` or `style.light`, by default `dark` and `light`, by the
  terminal's background: `COLORFGBG`, the Linux console (dark), else the
  terminal's answer to OSC 11, asked only on a terminal, waiting at most 150 ms;
  else dark. `upkg config terminal` says which, and why.
- A problem in a theme, such as a color that is not one, is a warning; that role
  keeps its base's style.

### 🔣 Icons

Icons go beside the words, so that every cell reads, and copies and greps,
without its icon; a header, or a column you list in `style.icons.alone`, can be
an icon alone:

| Set       | apply's actions          | Installed | Others                                                                                      |
| --------- | ------------------------ | --------- | ------------------------------------------------------------------------------------------- |
| `unicode` | `+ install`, `~ drift`   | `✓ yes`   | `↑` before an updatable version, `Σ Totals`                                                 |
| `emoji`   | `📥 install`, `🔀 drift` | `✅ yes`  | `⏳` with an update, `🚩` when flagged, `📊`, `👥 community`, `🏠 local`, a mark per system |
| `nerd`    | Nerd Font glyphs         | ``        | the system's logo before its repositories                                                   |

Two settings, apart:

- `style.icons.show` (`UPKG_ICONS`) is whether icons show: `auto`, the default,
  shows them where the terminal can, and the words alone where it cannot:
  without UTF-8, or on the Linux console; `off`, never.
- `style.icons.set` (`UPKG_ICON_SET`) is which: `emoji`, the default, `unicode`,
  `nerd`, or `auto`: `nerd` on Ghostty and WezTerm, which bundle Nerd Font
  symbols, and `unicode` elsewhere. Fonts cannot be told from outside, so set
  `unicode` where yours has no emoji, or `nerd` where it has Nerd Font symbols.
  The set never turns icons on where the terminal cannot show them.

Terminals disagree on some icons' widths: an emoji with a variation selector,
such as ⛩️, is two columns in tmux and kitty, but one in Alacritty. So upkg
asks: on a terminal, before a table, it prints each icon it will use, asks the
terminal where the cursor went (CSI 6n), and erases the line, in one exchange
with the terminal, as it asks the background; then it counts each icon as the
terminal moves for it, whatever icons you set, and tables line up.
`upkg config terminal` names the icons whose widths differ from Unicode's here.

Nerd Font icons are one column to the terminal, but many fonts draw them wider,
over the next column. `style.icons.nerd` says which your font does, as upkg
cannot tell: `wide`, the default, puts a space after each icon for it to draw
over; `narrow`, for fonts that fit them in one column, such as Symbols Nerd Font
Mono, does not. In a table, a wide font's icon touches the border, or the word
after it, without the space.

Emoji are only those that show as emoji by themselves, which terminals agree are
two columns wide. The systems' are 🗼 Arch, 🌀 Void, 🍥 Debian, 🎩 Fedora, and
🐡 OpenBSD, before the repositories on that system.

`[style.icons]` changes single icons, by `field.value` or by field, and `""`
drops one; a theme's `[icons]` does too, under the settings':

```toml
[style.icons]
set            = "emoji"
action.install = "🚀"
installed.no   = ""
```

The icons' keys are apply's `action.*`, `installed.yes` and `.no`,
`explicit.yes` and `.no`, `outdated.none` (installed and up to date),
`outdated.update` (a newer version to install) and `outdated.flagged`, `totals`,
`origin.community` (👥) and `origin.local` (🏠), and `system.arch`, `.void`,
`.debian`, `.fedora`, and `.openbsd`, which are also `origin.official`'s on that
system, unless it is set. `upkg config defaults` lists them with each set's.

`header.FIELD` is a column's header's icon, beside its label, `📏 SIZE`; or
alone, where the column is in `style.icons.alone`, as its cells' icons are,
unless its label fits without widening the column. The `emoji` and `nerd` sets
have one for every package column: 🔖 name, 🔢 version, 📚 repository, 💾
installed, 📏 size, 🏆 rank, 📝 description, and the rest in
`upkg config defaults`. Where icons are off, the header is its label alone:

```toml
[style.icons]
header.rank = "★"                # ★ RANK, RANK on the console
header.size = ""                 # SIZE alone
```

`style.icons.alone` lists columns whose cells show their icon without the word,
by default `action`, `installed`, `explicit`, `outdated`, `origin`, `rank`, and
`worth`, and `["off"]` none: `📌` for a package installed by name, `🔗` for one
pulled in as a dependency, `✅` up to date, `⏳` and `🚩` out of date, `🗼` for
the system's own packages, `👥` for the community's, `🏠` installed by hand. A
value without an icon keeps its word, as rank's and worth's numbers do under
`🏆` and `💎`. `info`, a field a line, keeps the words, and names each field by
its title, `Version`, `URL`; `style.icons.info = true` puts its header icon
beside it, `🔢 Version`. Where icons are off, the words are back; text and json
always have them.

```toml
[style.icons]
alone = ["installed"]          # ✅ alone; 📥 install, 👥 community
```

`nerd`'s and `unicode`'s icons are text, so they take colors; emoji keep their
own. An icon takes its cell's color, unless `[style.fields]` gives it one as
`icon.KEY`. By default `installed.yes` is `good`, `installed.no` `muted`,
`explicit.yes` and `outdated.update` `info`, `explicit.no` `muted`,
`outdated.flagged` and `origin.community` `warn`, `origin.local` `note`, and the
systems' logos their brand colors: Arch `#1793d1`, Void `#478061`, Debian
`#d70a53`, Fedora `#51a2da`, and OpenBSD `#f2ca30`. apply's actions keep their
rows' colors.

```toml
[style.fields]
icon.origin.community = "bad"    # the community's icon red
icon.system.arch    = ""         # Arch's logo in its cell's color
```

> [!NOTE]
> TOML cannot hold both a key and keys under it, so `installed` and
> `installed.yes` cannot both be set in one table.

### 🌡️ Heatmaps

Size, rank, and popularity are colored by their place among the table's rows,
from the theme's `heat-low` (green in `dark`) to `heat-high` (red): a big size
is hot, and a high rank or popularity cool, as it is good. The place is a rank
among the column's different values, not the size of the value, so a few huge
packages don't wash out the rest: the lowest value takes one end, the highest
the other, and equal values share a color.

- Truecolor mixes the two in OKLab, where equal steps look equal, in 16 steps;
  256 colors take the nearest palette entry of each; 16 colors color the lowest
  and highest thirds and leave the middle its usual color.
- Only the text is colored, so the shaded rows still show; a column of fewer
  than two different numbers, such as a single package's, has none.
- `style.heatmap` (`UPKG_HEATMAP`) lists the columns: by default `size`, `rank`,
  `worth`, `aur_votes`, `aur_popularity`, `arch_installs`, and
  `debian_installs`; `["off"]` for none. A field set in `[style.fields]` keeps
  that color instead.

### 🖥️ Colors and the terminal

upkg writes each style with the colors the terminal shows: 24-bit colors as they
are on a terminal that shows them, as the nearest of the 256-color palette on
one that shows 256, and as the nearest of the 16 on one that shows 16, by how
alike they look (in OKLab). The 16 named colors stay the terminal's own
everywhere, so they follow its theme.

| The terminal                                                                                  | Shows     |
| --------------------------------------------------------------------------------------------- | --------- |
| `COLORTERM=truecolor` or `24bit`; `TERM` foot, kitty, Ghostty, WezTerm, Alacritty, `*-direct` | 24-bit    |
| `TERM=*-256color`, or another `TERM`                                                          | 256       |
| `TERM=linux` (the console), `vt*`                                                             | 16        |
| `TERM=dumb` or unset, `NO_COLOR` set                                                          | No colors |

`style.color` (`UPKG_COLOR`) asks for `truecolor`, `256`, `16`, or `off`, by
default `auto`, what upkg finds. It caps only where the terminal is known to
show less: `truecolor` on the Linux console is still 16. `upkg config terminal`
prints what upkg finds and uses. Piped, and in text and json, there are no
colors, nor icons.

Headers name `repository` `REPO` and `installed` `INS`; `[style.labels]` changes
or adds labels, such as `repository = "REPOSITORY"`. `table = "plain"` drops the
borders; `footer` repeats a table's header at its bottom when it has more rows
than that (default 4).

Tables fit the terminal: the description wraps between words down to 20
characters, then the widest column gives way. Votes show in thousands or
millions, such as `56.9k`, and `-git` versions without their commit; text and
json keep the exact values. Links are terminal hyperlinks (OSC 8): names to
their websites, else their sources, and repositories to the package's page, such
as the AUR's. `UPKG_LINKS=off` turns them off.

## 🔀 stdout and stderr

stdout holds the rows alone. The totals under a preview, the commands a dry run
prints, and messages go to stderr; in text and json output, so does what the
package managers print.
