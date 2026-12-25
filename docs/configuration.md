# ⚙️ Configuration

upkg has two kinds of configuration: **settings**, which say how it behaves, and
**lists**, which say what each host has installed. Back to the
[README](../README.md); the same is in `man 5 upkg-config`.

## 📂 Files

| File            | Holds                                       | Default path                     |
| --------------- | ------------------------------------------- | -------------------------------- |
| System config   | Settings for every user of the machine      | `/etc/upkg/config.toml`          |
| User config     | Your settings                               | `~/.config/upkg/config.toml`     |
| `hosts/HOST`    | This host's packages                        | `~/.config/upkg/hosts/HOST`      |
| `hosts/default` | The packages of a host without its own file | `~/.config/upkg/hosts/default`   |
| `lists/NAME`    | Packages that host files include            | `~/.config/upkg/lists/NAME`      |
| `packages.map`  | What each package is called on every system | `~/.config/upkg/packages.map`    |

- `~/.config` is `$XDG_CONFIG_HOME` when it is set.
- The lists and `packages.map` are in `~/.config/upkg`, or `UPKG_LISTS`;
  [declaring packages](lists.md) describes them.
- Every file is optional, and upkg creates no config file. `apply` writes
  `packages.map`; `add -H` and `-l` and `apply --adopt` write the lists.
- A host uses `hosts/HOST` if it is there, else `hosts/default`: one or the
  other, never both.

## 🥇 Precedence

For each setting on its own, the first of these that sets it wins:

1. **A command-line option**, for the settings that have one: `-o` over
   `output`, and `-c` over `columns.ls` and `columns.find`.
2. **The environment**: `UPKG_TABLE=plain upkg ls`.
3. **The user config**: `~/.config/upkg/config.toml`.
4. **The system config**: `/etc/upkg/config.toml`.
5. **upkg's default**: see [settings](#-settings).

The files are merged setting by setting, and a table's entries each, not file by
file: with this system config and user config,

```toml
# /etc/upkg/config.toml
table = "plain"

[repology]
enabled = false

[style.labels]
repository = "REPOSITORY"
installed  = "INSTALLED"
```

```toml
# ~/.config/upkg/config.toml
table = "box"

[style.labels]
repository = "REPO"
```

upkg uses `table = "box"` and the `REPO` label from your file, and
`repology.enabled = false` and the `INSTALLED` label from the system's, which
your file does not set.

**An empty value** still counts as set: it hides the files below it and means
the default. `UPKG_TABLE= upkg ls` ignores both files' `table` and uses `box`.

## ✍️ config.toml

The config files are [TOML](https://toml.io). Every key is optional; this one
sets each, to its default where it has one:

```toml
# ~/.config/upkg/config.toml
aur_helper   = "yay"             # yay, else paru
cache        = "/var/cache/upkg"
output       = "auto"            # human on a terminal, else text
table        = "box"
footer       = 4
links        = "auto"
search_order = "last"

[columns]
ls   = ["name", "version", "origin", "size", "rank", "worth", "description"]
find = ["name", "version", "installed", "origin", "size", "rank", "worth", "description"]

[repology]
enabled = true

[style]
color = "auto"                   # truecolor, 256, 16, mono, or off
theme = "auto"                   # dark, light, or a theme's name
dark  = "dark"                   # what auto picks on a dark background
light = "light"                  # and on a light one
heatmap = ["size", "rank"]       # colored by value; ["off"] for none

[style.icons]
show = "auto"                    # or off: whether icons show
set  = "emoji"                   # unicode, nerd, or auto: which
# action.install = "+"           # single icons

[style.labels]                   # header labels, by field
repository = "REPO"
installed  = "INS"

[style.fields]                   # styles, by field, or field.value
name         = { fg = "magenta", bold = true }
action.drift = { fg = "yellow", bold = true }
header       = { fg = "blue", bold = true }   # the headers
zebra        = { bg = "bright-black" }        # the shaded rows; {} for none
```

Every setting at its default, as `upkg config defaults` prints it, is
[below](#-every-setting).

- Four settings are environment only, and a file that sets them gets a problem:
  `system`, `host`, and `repology.repo` are the machine's, found on it, which a
  file shared by your machines must not set; `lists` is for a run, such as
  tests, or a preview of other lists: `UPKG_LISTS=~/src/wip/upkg upkg apply -n`.
- Values have TOML's types: strings in quotes, numbers, `true` or `false`, and
  arrays of strings.
- A key twice in one file is an error, as TOML has it.
- upkg reads the files and never runs them, so they are safe to keep in public
  dotfiles.
- `[style.labels]` and `[style.fields]` add to the built-in labels and styles: a
  style is a table, `{ fg = "#c678dd", bold = true }`; see
  [output](output.md#-human-output).

## 🔧 Settings

| Key                  | Environment               | Type    | Default                                                    | Sets                                                                                                        |
| -------------------- | ------------------------- | ------- | ---------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| `system`             | `UPKG_SYSTEM` only        | string  | found from the package manager                             | Act for another system: `arch`, `void`, `debian`, `fedora`, `openbsd`                                       |
| `host`               | `UPKG_HOST` only          | string  | the host name, no domain                                   | This host's name in `hosts/`                                                                                |
| `lists`              | `UPKG_LISTS` only         | string  | `~/.config/upkg`                                           | The directory of `hosts/`, `lists/`, and `packages.map`                                                     |
| `aur_helper`         | `UPKG_AUR_HELPER`         | string  | `yay`, else `paru`                                         | The AUR helper on Arch                                                                                      |
| `cache`              | `UPKG_CACHE`              | string  | `/var/cache/upkg`                                          | The [index](index.md)'s cache                                                                               |
| `output`             | `UPKG_OUTPUT`             | string  | `auto`                                                     | The output format: `human`, `text`, `json`, or `auto` (human on a terminal, else text)                      |
| `table`              | `UPKG_TABLE`              | string  | `box`                                                      | The tables' style: `box` or `plain`                                                                         |
| `footer`             | `UPKG_FOOTER`             | number  | `4`                                                        | Repeat the header at the bottom of tables with more rows than this                                          |
| `links`              | `UPKG_LINKS`              | string  | `auto`                                                     | Terminal hyperlinks: `auto` (none on the Linux console), or `off`                                           |
| `search_order`       | `UPKG_SEARCH_ORDER`       | string  | `last`                                                     | Where `find` puts the best matches: `first` or `last`                                                       |
| `columns.ls`         | `UPKG_LS_COLUMNS`         | list    | see [output](output.md)                                    | `ls`'s human columns                                                                                        |
| `columns.find`       | `UPKG_FIND_COLUMNS`       | list    | see [output](output.md)                                    | `find`'s human columns                                                                                      |
| `columns.info`       | `UPKG_INFO_COLUMNS`       | list    | see [output](output.md)                                    | `info`'s fields, in order, under the name                                                                   |
| `repology.enabled`   | `UPKG_REPOLOGY`           | boolean | `true`                                                     | Whether upkg asks [Repology](index.md#-repology)                                                            |
| `repology.repo`      | `UPKG_REPOLOGY_REPO` only | string  | from `/etc/os-release`                                     | Repology's repository for this system, such as `debian_13`                                                  |
| `style.color`        | `UPKG_COLOR`              | string  | `auto`                                                     | The colors: `auto` (the terminal's), `truecolor`, `256`, `16`, or `off`; never more than the terminal shows |
| `style.theme`        | `UPKG_THEME`              | string  | `auto`                                                     | The theme: `auto` (`style.dark` or `style.light`, by the terminal's background), or a theme's name          |
| `style.dark`         |                           | string  | `dark`                                                     | The theme `auto` picks on a dark background                                                                 |
| `style.light`        |                           | string  | `light`                                                    | The theme `auto` picks on a light background                                                                |
| `style.heatmap`      | `UPKG_HEATMAP`            | list    | size, rank, popularity                                     | The columns colored by their values' place in the table, from `heat-low` to `heat-high`; `off` for none     |
| `style.icons.show`   | `UPKG_ICONS`              | string  | `auto`                                                     | Whether icons show: `auto` (where the terminal can: UTF-8, not the Linux console) or `off`                  |
| `style.icons.set`    | `UPKG_ICON_SET`           | string  | `emoji`                                                    | Which icons: `emoji`, `unicode`, `nerd`, or `auto` (`nerd` on Ghostty and WezTerm, else `unicode`)          |
| `style.icons.nerd`   |                           | string  | `wide`                                                     | How your font draws Nerd Font icons: `wide`, over the next column, or `narrow` (Mono fonts)                 |
| `style.icons.info`   |                           | boolean | `false`                                                    | Header icons beside `info`'s field names                                                                    |
| `style.icons.alone`  |                           | list    | action, installed, explicit, outdated, origin, rank, worth | Columns whose cells show their value's icon without the word; `off` for none                                |
| `style.icons.KEY`    |                           | string  | the set's                                                  | A single icon, by `field.value` or field; `""` for none; `header.FIELD` a header's                          |
| `style.labels.FIELD` |                           | string  | `REPO`, `INS`                                              | A header's label                                                                                            |
| `style.roles.ROLE`   |                           | table   | the theme's                                                | A role's style, over the theme's, for every field of it                                                     |
| `style.fields.FIELD` |                           | table   | see [output](output.md)                                    | A field's style, or `FIELD.VALUE`'s: a table such as `{ fg = \"#c678dd\", bold = true }`                    |

In the environment, a list is separated by commas or spaces, and a boolean is
`on`, `true`, `yes`, or `1`, or `off`, `false`, `no`, or `0`. Tables are set in
the files only. `NO_COLOR`, set and not empty, turns colors off, and keeps bold,
dim, italic, and underline, as no-color.org asks.

## ⚠️ Problems

| Problem                                      | What upkg does                                                       |
| -------------------------------------------- | -------------------------------------------------------------------- |
| A missing file                               | Skips it, silently                                                   |
| A file that is not TOML                      | Prints `FILE:LINE:` and the error, skips the file, runs the command  |
| An unknown key, or a value of the wrong type | Prints `FILE:LINE:` and the problem, skips the key, runs the command |
| A bad boolean in the environment             | Prints the problem, skips it, runs the command                       |
| A bad value, such as `table = "round"`       | Prints the problem and stops, with exit status 1                     |

## 🔎 upkg config

`upkg config` prints every setting, its environment variable, the value upkg
uses, and where it comes from, with each entry of `[style.labels]` and
`[style.fields]` that is set:

| `FROM`                       | Means                                              |
| ---------------------------- | -------------------------------------------------- |
| `environment`                | The environment sets it                            |
| `~/.config/upkg/config.toml` | That file sets it; or `/etc/upkg/config.toml`      |
| `default`                    | Nothing sets it: the value is upkg's default, here |
| `…, empty`                   | Set to empty there: the value is the default       |

```console
$ UPKG_TABLE=plain upkg config
SETTING           ENV                VALUE                   FROM
system            UPKG_SYSTEM        arch                    default
host              UPKG_HOST          t430                    default
lists             UPKG_LISTS         /home/me/.config/upkg   default
table             UPKG_TABLE         plain                   environment
…
style.labels.repository              REPOSITORY              ~/.config/upkg/config.toml
```

It works on any system, and with a bad value too, which it names on stderr
before printing, exiting with 1. Its commands:

| Command                    | Does                                                                                                                         |
| -------------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| `upkg config get SETTING…` | Print the values alone, a line each, for scripts                                                                             |
| `upkg config defaults`     | Print every setting at its default, as a `config.toml` commented out                                                         |
| `upkg config current`      | Print the settings upkg uses now, as a `config.toml`: what is set, from where, and the rest commented out at its defaults    |
| `upkg config terminal`     | Print what upkg finds the terminal can do, and the colors it uses                                                            |
| `upkg config edit`         | Open your `config.toml` in `$VISUAL`, else `$EDITOR`, else `vi`, making it from `defaults` when there is none; then check it |

`get` names a setting by its key, such as `columns.ls` or
`style.labels.repository`, or by its environment variable, with or without
`UPKG_` and in any case, such as `ls_columns`.

`defaults` and `current` write each setting under a comment saying what it sets,
in the same order, so they compare line by line; neither sets the
environment-only settings, and `current` names those the environment sets at the
top:

```sh
upkg config defaults > ~/.config/upkg/config.toml   # a file to start from
upkg config current > config.toml                   # the layers in one file
diff <(upkg config defaults) <(upkg config current) # what you changed
```

## 📜 Every setting

`upkg config defaults` prints this, its settings commented out;
`upkg config edit` starts a file from it. `aur_helper` is the first installed on
Arch, and `[style.icons]` shows the default set's icons, `emoji`'s, with every
set's beside them.

<!-- upkg config defaults: go test ./cmd/upkg -update rewrites it -->

```toml
# ==== General =================================================================
# How upkg prints, and where it keeps its index.
#
# output is human tables on a terminal and tab-separated text when piped, by
# default; json is for scripts. table and footer shape human tables, and links
# makes names, versions, and origins open their pages where the terminal shows
# hyperlinks.
#
# system, host, lists, and repology.repo are this machine's, found on it: set
# them in the environment only, never in a file your machines share, as
# UPKG_HOST=laptop upkg apply -n.

aur_helper   = ""  # yay or paru; else the first installed
cache        = "/var/cache/upkg"  # holds the package index
output       = "auto"  # human, text, json, or auto
table        = "box"  # box or plain
footer       = 4  # the header again under tables of more rows
links        = "auto"  # terminal hyperlinks: auto or off
search_order = "last"  # best matches first, or last by the prompt

# ==== Columns =================================================================
# The columns of human tables, left to right; text and json keep every field. A
# column may be any field the command has: name, version, repository, origin,
# installed (find), explicit (ls), size, rank, worth, description, outdated, and
# the popularity fields, arch_installs, debian_installs, aur_votes, and
# aur_popularity.
#
# -c picks them for one run, as upkg ls -c name,size. info's list orders its
# fields under the name, which titles each package.
[columns]
ls   = ["name", "version", "origin", "size", "rank", "worth", "description"]
find = ["name", "version", "installed", "origin", "size", "rank", "worth", "description"]
info = ["description", "url", "source", "size", "origin", "repository", "version", "outdated", "depends", "license", "rank", "worth", "arch_installs", "debian_installs", "aur_popularity", "aur_votes"]  # after the name, which titles each

# ==== Repology ================================================================
# Repology knows each project's package names on every system. upkg asks it only
# for names neither packages.map nor this system knows, a request a second, and
# keeps the answers a week.
#
# enabled = false keeps upkg offline: a name then resolves only where
# packages.map has it, or this system has a package of that name; apply lists
# the others as problems.
[repology]
enabled = true  # ask Repology names no one here knows

# ==== Style ===================================================================
# How human output looks; text and json have no style.
#
# color is how many colors to use, never more than the terminal shows: auto
# finds it from TERM and COLORTERM; mono keeps bold, dim, italic, and underline
# without colors, as NO_COLOR does; off writes no styles. A color the terminal
# cannot show becomes the nearest it can.
#
# theme names the colors: auto picks dark or light by the terminal's background,
# which upkg asks the terminal. upkg config theme dark prints a theme to start
# your own from, in ~/.config/upkg/themes/.
#
# heatmap colors size, rank, worth, and popularity by their place among the
# table's values, from the theme's heat-low to heat-high: big sizes hot, and
# high rank, worth, and popularity cool.
[style]
color   = "auto"  # auto, truecolor, 256, 16, mono, or off
theme   = "auto"  # auto, or a theme's name
dark    = "dark"  # auto's on a dark background
light   = "light"  # and on a light one
heatmap = ["size", "rank", "worth", "aur_votes", "aur_popularity", "arch_installs", "debian_installs"]  # colored by their place; off for none

# ==== Icons ===================================================================
# Icons go beside the words.
#
# show is whether: auto shows them where the terminal can, with UTF-8 and not on
# the Linux console, else the words alone; off, never.
#
# set is which: emoji, the default; unicode, symbols every font has; nerd, Nerd
# Font glyphs, the systems' logos among them; or auto, nerd on terminals with
# Nerd Font symbols, else unicode.
#
# nerd is how your font draws Nerd Font icons, which upkg cannot tell: wide,
# over the next column, so upkg puts a space after each; or narrow, within one,
# as Symbols Nerd Font Mono does.
#
# alone lists the columns whose cells, and header, show the icon without the
# word: ✅ for installed, 🗼 for the system's own packages. info keeps the
# words; info = true puts header icons beside its field names.
#
# Single icons change the set's, by field.value or field, and "" drops one, as
# action.install = "🚀"; header.FIELD is a column's header icon. The notes
# beside them give every set's icon.
[style.icons]
show  = "auto"  # auto (where the terminal can) or off
set   = "emoji"  # emoji, unicode, nerd, or auto
nerd  = "wide"  # wide (a space after each icon) or narrow (Mono fonts)
info  = false  # header icons beside info's field names
alone = ["action", "installed", "explicit", "outdated", "origin", "rank", "worth"]  # columns whose icons stand for their words; off for none

action.install         = "📥"  # emoji 📥  nerd   unicode +
action.install-dep     = "📎"  # emoji 📎  nerd   unicode +
action.mark            = "📌"  # emoji 📌  nerd   unicode ✓
action.mark-dep        = "🔗"  # emoji 🔗  nerd   unicode ·
action.drift           = "🔀"  # emoji 🔀  nerd   unicode ~
action.remove          = "❌"  # emoji ❌  nerd   unicode ✗
action.keep            = "🔒"  # emoji 🔒  nerd   unicode =
action.absent          = "🚫"  # emoji 🚫  nerd   unicode ∅
action.ambiguous       = "❓"  # emoji ❓  nerd   unicode ?
action.unknown         = "❗"  # emoji ❗  nerd   unicode !
installed.yes          = "✅"  # emoji ✅  nerd   unicode ✓
installed.no           = "🔳"  # emoji 🔳  nerd   unicode ·
explicit.yes           = "📌"  # emoji 📌  nerd   unicode ✓
explicit.no            = "🔗"  # emoji 🔗  nerd   unicode ·
outdated.none          = "✅"  # emoji ✅  nerd   unicode =
outdated.update        = "⏳"  # emoji ⏳  nerd 󰚰  unicode ↑
outdated.flagged       = "🚩"  # emoji 🚩  nerd   unicode ⚑
totals                 = "📊"  # emoji 📊  nerd   unicode Σ
origin.community       = "👥"  # emoji 👥  nerd 
origin.local           = "🏠"  # emoji 🏠  nerd 
system.arch            = "🗼"  # emoji 🗼  nerd 
system.void            = "🌀"  # emoji 🌀  nerd 
system.debian          = "🍥"  # emoji 🍥  nerd 
system.fedora          = "🎩"  # emoji 🎩  nerd 
system.openbsd         = "🐡"  # emoji 🐡  nerd 
header.name            = "🔖"  # emoji 🔖  nerd 
header.package         = "📦"  # emoji 📦  nerd 
header.version         = "🔢"  # emoji 🔢  nerd 
header.repository      = "📚"  # emoji 📚  nerd 
header.installed       = "💾"  # emoji 💾  nerd 
header.explicit        = "📌"  # emoji 📌  nerd 
header.description     = "📝"  # emoji 📝  nerd 
header.size            = "📏"  # emoji 📏  nerd 
header.license         = "📜"  # emoji 📜  nerd 
header.url             = "🔗"  # emoji 🔗  nerd 
header.depends         = "🧩"  # emoji 🧩  nerd 
header.source          = "💻"  # emoji 💻  nerd 
header.path            = "📁"  # emoji 📁  nerd 
header.action          = "🎬"  # emoji 🎬  nerd 
header.arch_installs   = "🗼"  # emoji 🗼  nerd 
header.debian_installs = "🍥"  # emoji 🍥  nerd 
header.aur_votes       = "👍"  # emoji 👍  nerd 
header.aur_popularity  = "🔥"  # emoji 🔥  nerd 
header.rank            = "🏆"  # emoji 🏆  nerd 
header.outdated        = "⏰"  # emoji ⏰  nerd 
header.origin          = "🧭"  # emoji 🧭  nerd 
header.worth           = "💎"  # emoji 💎  nerd 

# ==== Labels ==================================================================
# The headers' labels, by field, over the built-in ones, as repository =
# "REPOSITORY". A column whose header is its icon shows its label where icons
# are off.
[style.labels]
repository = "REPO"
installed  = "INS"

# ==== Roles ===================================================================
# The theme's roles, over its own: the styles the fields take, so that one line
# restyles every field of a role, as warn = { fg = "#ff8800", bold = true } does
# drift and flags. A role is a table, as a field's style is, and may name the
# theme's palette and its other roles. The values below are the dark theme's;
# upkg config theme prints the one in use. A theme of your own, in
# ~/.config/upkg/themes/, changes them for every machine that picks it; this
# table, for those that read this file.
[style.roles]
accent    = { fg = "magenta" }
value     = { fg = "cyan" }
info      = { fg = "blue" }
note      = { fg = "yellow" }
good      = { fg = "green" }
warn      = { fg = "yellow" }
bad       = { fg = "red" }
muted     = { dim = true }
link      = { fg = "blue", underline = true }
header    = { fg = "blue", bold = true }
key       = { fg = "blue", bold = true }
zebra     = { bg = "bright-black" }
heat-low  = { fg = "green" }
heat-high = { fg = "red" }

# ==== Field styles ============================================================
# Styles, by field, or field.value, over the theme's: a table of fg and bg, and
# bold, dim, italic, and underline; {} for none, the terminal's own color.
#
# A color is one of the terminal's 16, black, red, green, yellow, blue, magenta,
# cyan, and white, each with a bright- one, and gray; color16 to color255 of the
# 256-color palette; #rrggbb or #rgb; or a name the theme gives.
#
# The theme's roles are accent (names, totals), value (versions, sizes), info
# (repositories, origins), note (licenses, votes), good (installs, ranks, what
# apply adds), warn (drift, flags), bad (removals, failures), muted
# (dependencies), link (urls), header, key (info's field names), zebra (the
# shaded rows), and heat-low and heat-high (the heatmaps' ends). A role is a
# whole style, so { fg = "warn" } is the theme's warn, bold or not as the theme
# has it. The defaults are in roles, so a theme changes them all. A theme of
# your own may name colors in a palette too, such as frost; upkg config theme
# prints the theme in use. For example:
#  name          = { fg = "#c678dd", bold = true }    # 24-bit, bold
#  version       = { fg = "bright-cyan" }             # one of the 16
#  size          = { fg = "color208" }                # 256-color palette
#  action.drift  = { fg = "warn", underline = true }  # warn role, underlined
#  action.remove = { fg = "white", bg = "red" }       # white on red
#  license       = { italic = true }                  # italic, no color
#  description   = { dim = true }                     # dim
#  zebra         = {}                                 # no shaded rows
#  icon.origin.community = { fg = "bad" }  # 👥 red, in nerd and unicode
#
# header is the headers' style, key info's field names', zebra the shaded rows',
# and icon.KEY an icon's, apart from its cell, as style.icons names them. A
# field set here keeps its style over its heatmap: size above has no heatmap.
[style.fields]
zebra                 = { bg = "zebra" }
key                   = { fg = "key" }
name                  = { fg = "accent", bold = true }
package               = { fg = "accent", bold = true }
version               = { fg = "value" }
repository            = { fg = "info" }
origin                = { fg = "info" }
size                  = { fg = "value" }
path                  = { fg = "value" }
description           = {}
license               = { fg = "note" }
url                   = { fg = "link" }
source                = { underline = true }
depends               = { fg = "muted" }
explicit              = { fg = "value" }
outdated              = { fg = "warn" }
aur_votes             = { fg = "note" }
aur_popularity        = { fg = "good" }
arch_installs         = { fg = "good" }
debian_installs       = { fg = "good" }
rank                  = { fg = "good", bold = true }
worth                 = { fg = "good" }
action.install        = { fg = "good", bold = true }
action.install-dep    = { fg = "good" }
action.mark           = { fg = "value", bold = true }
action.mark-dep       = { fg = "value" }
action.drift          = { fg = "warn", bold = true }
action.remove         = { fg = "bad", bold = true }
action.keep           = { fg = "muted" }
action.absent         = { fg = "muted" }
action.ambiguous      = { fg = "accent", bold = true }
action.unknown        = { fg = "bad", bold = true }
installed             = { fg = "good" }
totals                = { fg = "accent", bold = true }
grows                 = { fg = "bad" }
shrinks               = { fg = "good" }
setting               = { bold = true }
from.environment      = { fg = "warn", bold = true }
from.default          = { fg = "muted" }
icon.installed.yes    = { fg = "good" }
icon.installed.no     = { fg = "muted" }
icon.explicit.yes     = { fg = "info" }
icon.explicit.no      = { fg = "muted" }
icon.outdated.none    = { fg = "good" }
icon.outdated.update  = { fg = "info" }
icon.outdated.flagged = { fg = "warn" }
icon.origin.community = { fg = "warn" }
icon.origin.local     = { fg = "note" }
icon.system.arch      = { fg = "#1793d1" }
icon.system.void      = { fg = "#478061" }
icon.system.debian    = { fg = "#d70a53" }
icon.system.fedora    = { fg = "#51a2da" }
icon.system.openbsd   = { fg = "#f2ca30" }
header                = { fg = "header" }
```

<!-- end of upkg config defaults -->
