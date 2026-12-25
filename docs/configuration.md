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
ls   = ["name", "version", "repository", "size", "rank", "description"]
find = ["name", "version", "installed", "repository", "size", "rank", "description"]

[repology]
enabled = true

[style]
color = "auto"                   # truecolor, 256, 16, or off
theme = "auto"                   # dark, light, or a theme's name
dark  = "dark"                   # what auto picks on a dark background
light = "light"                  # and on a light one
heatmap = ["size", "rank"]       # colored by value; ["off"] for none

[style.icons]
set = "auto"                     # nerd, emoji, unicode, or off
# action.install = "+"           # single icons

[style.labels]                   # header labels, by field
repository = "REPO"
installed  = "INS"

[style.fields]                   # styles, by field, or field.value
name         = { fg = "magenta", bold = true }
action.drift = { fg = "yellow", bold = true }
header       = { fg = "blue", bold = true }   # the headers
zebra        = { bg = "color236" }            # the shaded rows; "" for none
```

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
  style is a table, `{ fg = "#c678dd", bold = true }`, or its words,
  `"bold #c678dd"`; see [output](output.md#-human-output).

## 🔧 Settings

| Key                  | Environment               | Type    | Default                        | Sets                                                                                                                                                                 |
| -------------------- | ------------------------- | ------- | ------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `system`             | `UPKG_SYSTEM` only        | string  | found from the package manager | Act for another system: `arch`, `void`, `debian`, `fedora`, `openbsd`                                                                                                |
| `host`               | `UPKG_HOST` only          | string  | the host name, no domain       | This host's name in `hosts/`                                                                                                                                         |
| `lists`              | `UPKG_LISTS` only         | string  | `~/.config/upkg`               | The directory of `hosts/`, `lists/`, and `packages.map`                                                                                                              |
| `aur_helper`         | `UPKG_AUR_HELPER`         | string  | `yay`, else `paru`             | The AUR helper on Arch                                                                                                                                               |
| `cache`              | `UPKG_CACHE`              | string  | `/var/cache/upkg`              | The [index](index.md)'s cache                                                                                                                                        |
| `output`             | `UPKG_OUTPUT`             | string  | `auto`                         | The output format: `human`, `text`, `json`, or `auto` (human on a terminal, else text)                                                                               |
| `table`              | `UPKG_TABLE`              | string  | `box`                          | The tables' style: `box` or `plain`                                                                                                                                  |
| `footer`             | `UPKG_FOOTER`             | number  | `4`                            | Repeat the header at the bottom of tables with more rows than this                                                                                                   |
| `links`              | `UPKG_LINKS`              | string  | `auto`                         | Terminal hyperlinks: `auto` (none on the Linux console), or `off`                                                                                                    |
| `search_order`       | `UPKG_SEARCH_ORDER`       | string  | `last`                         | Where `find` puts the best matches: `first` or `last`                                                                                                                |
| `columns.ls`         | `UPKG_LS_COLUMNS`         | list    | see [output](output.md)        | `ls`'s human columns                                                                                                                                                 |
| `columns.find`       | `UPKG_FIND_COLUMNS`       | list    | see [output](output.md)        | `find`'s human columns                                                                                                                                               |
| `repology.enabled`   | `UPKG_REPOLOGY`           | boolean | `true`                         | Whether upkg asks [Repology](index.md#-repology)                                                                                                                     |
| `repology.repo`      | `UPKG_REPOLOGY_REPO` only | string  | from `/etc/os-release`         | Repology's repository for this system, such as `debian_13`                                                                                                           |
| `style.color`        | `UPKG_COLOR`              | string  | `auto`                         | The colors: `auto` (the terminal's), `truecolor`, `256`, `16`, or `off`; never more than the terminal shows                                                          |
| `style.theme`        | `UPKG_THEME`              | string  | `auto`                         | The theme: `auto` (`style.dark` or `style.light`, by the terminal's background), or a theme's name                                                                   |
| `style.dark`         |                           | string  | `dark`                         | The theme `auto` picks on a dark background                                                                                                                          |
| `style.light`        |                           | string  | `light`                        | The theme `auto` picks on a light background                                                                                                                         |
| `style.heatmap`      | `UPKG_HEATMAP`            | list    | size, rank, popularity         | The columns colored by their values' place in the table, from `heat-low` to `heat-high`; `off` for none                                                              |
| `style.icons.set`    | `UPKG_ICONS`              | string  | `auto`                         | The icons beside the words: `auto` (`nerd` on Ghostty and WezTerm, else `unicode`), `nerd`, `emoji`, `unicode`, or `off`; none without UTF-8 or on the Linux console |
| `style.icons.KEY`    |                           | string  | the set's                      | A single icon, by `field.value` or field; `""` for none                                                                                                              |
| `style.labels.FIELD` |                           | string  | `REPO`, `INS`                  | A header's label                                                                                                                                                     |
| `style.fields.FIELD` |                           | string  | see [output](output.md)        | A field's style, or `FIELD.VALUE`'s: words such as `bold #c678dd`                                                                                                    |

In the environment, a list is separated by commas or spaces, and a boolean is
`on`, `true`, `yes`, or `1`, or `off`, `false`, `no`, or `0`. Tables are set in
the files only. `NO_COLOR`, set and not empty, turns colors off.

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
