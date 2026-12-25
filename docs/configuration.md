# ⚙️ Configuration

upkg has two kinds of configuration: **settings**, which say how it behaves, and
**lists**, which say what each host has installed. Back to the
[README](../README.md); the same is in `man 5 upkg-config`.

## 📂 Files

| File                     | Holds                                       | Default path                     |
| ------------------------ | ------------------------------------------- | -------------------------------- |
| System config            | Settings for every user of the machine      | `/etc/upkg/config`               |
| User config              | Your settings                               | `~/.config/upkg/config`          |
| `hosts/HOST`             | This host's packages                        | `~/.config/upkg/hosts/HOST`      |
| `hosts/default`          | The packages of a host without its own file | `~/.config/upkg/hosts/default`   |
| `lists/NAME`             | Packages that host files include            | `~/.config/upkg/lists/NAME`      |
| `packages.map`           | What each package is called on every system | `~/.config/upkg/packages.map`    |

- `~/.config` is `$XDG_CONFIG_HOME` when it is set.
- The lists and `packages.map` are in `UPKG_LISTS`, `~/.config/upkg` by default;
  [declaring packages](lists.md) describes them.
- Every file is optional, and upkg creates no config file. `apply` writes
  `packages.map`; `add -H` and `-l` and `apply --adopt` write the lists.
- A host uses `hosts/HOST` if it is there, else `hosts/default`: one or the
  other, never both.

## 🥇 Precedence

For each setting on its own, the first of these that sets it wins:

1. **A command-line option**, for the settings that have one: `-o` over
   `UPKG_OUTPUT`, and `-c` over `UPKG_LS_COLUMNS` and `UPKG_SEARCH_COLUMNS`.
2. **The environment**: `UPKG_TABLE=plain upkg ls`.
3. **The user config**: `~/.config/upkg/config`.
4. **The system config**: `/etc/upkg/config`.
5. **upkg's default**: see [settings](#-settings).

The files are merged setting by setting, not whole: with this system config and
user config,

```sh
# /etc/upkg/config
UPKG_TABLE=plain
UPKG_REPOLOGY=off

# ~/.config/upkg/config
UPKG_TABLE=box
```

upkg uses `UPKG_TABLE=box`, from your file, and `UPKG_REPOLOGY=off`, from the
system's, which your file does not set.

- **Within one file**, the last line of a setting wins.
- **An empty value** still counts as set: it hides the files below it and means
  the default. `UPKG_TABLE= upkg ls` ignores both files' `UPKG_TABLE` and uses
  `box`. For `UPKG_COLORS` and `UPKG_LABELS`, empty adds nothing to the built-in
  colors and labels; an empty `NO_COLOR` leaves colors on.

## ✍️ File format

```sh
# ~/.config/upkg/config
UPKG_OUTPUT=text
UPKG_TABLE=plain
UPKG_COLORS='name=1;36:action.drift=33'
UPKG_LISTS=/home/me/src/dotfiles/upkg
```

- One `KEY=value` a line, the key a setting's name, with no spaces around `=`.
- One pair of matching single or double quotes around the value is removed.
  Nothing else is interpreted: no escapes, no `$VARIABLE` or `~`, no `export`.
  Write paths in full.
- A line starting with `#` is a comment. A `#` later in a line is part of the
  value: `UPKG_FOOTER=9 # rows` is a bad value.
- Blank lines and the spaces around a line are ignored.
- upkg reads the files and never runs them, so they are safe to keep in public
  dotfiles.

What goes wrong:

| Problem                                           | What upkg does                                                            |
| ------------------------------------------------- | ------------------------------------------------------------------------- |
| A missing or unreadable file                      | Skips it, silently                                                        |
| A line that is not `KEY=value`, or an unknown key | Prints `FILE:LINE:` and the problem, skips the line, and runs the command |
| A bad value, such as `UPKG_TABLE=round`           | Prints the problem and stops, with exit status 1                          |

## 🔎 upkg config

`upkg config` prints every setting, the value upkg uses, and where it comes
from, in the order above:

| `FROM`                  | Means                                                   |
| ----------------------- | ------------------------------------------------------- |
| `environment`           | The environment sets it                                 |
| `~/.config/upkg/config` | That file sets it; or `/etc/upkg/config`                |
| `default`               | Nothing sets it: the value is upkg's default, here      |
| `…, empty`              | Set to empty there: the value is the default            |

```console
$ UPKG_TABLE=plain upkg -o text config
UPKG_SYSTEM     arch                       default
UPKG_HOST       t430                       default
UPKG_LISTS      /home/me/.config/upkg      default
UPKG_TABLE      plain                      environment
…
```

`upkg config SETTING…` prints the values alone, a line each, for scripts; a
setting may be named without `UPKG_` and in any case. It works on any system,
and with a bad value too, which it names on stderr before printing, exiting with
1.

## 🔧 Settings

| Setting                | Default                        | Sets                                                                                   |
| ---------------------- | ------------------------------ | -------------------------------------------------------------------------------------- |
| `UPKG_SYSTEM`          | found from the package manager | Act for another system: `arch`, `void`, `debian`, `fedora`, `openbsd`                  |
| `UPKG_HOST`            | the host name, no domain       | This host's name in `hosts/`                                                           |
| `UPKG_LISTS`           | `~/.config/upkg`               | The directory of `hosts/`, `lists/`, and `packages.map`                                |
| `UPKG_AUR_HELPER`      | `yay`, else `paru`             | The AUR helper on Arch                                                                 |
| `UPKG_CACHE`           | `/var/cache/upkg`              | The [index](index.md)'s cache                                                          |
| `UPKG_OUTPUT`          | `auto`                         | The output format: `human`, `text`, `json`, or `auto` (human on a terminal, else text) |
| `UPKG_TABLE`           | `box`                          | The tables' style: `box` or `plain`                                                    |
| `UPKG_COLORS`          |                                | `field=SGR` or `field.value=SGR` pairs, separated by `:`                               |
| `UPKG_LABELS`          |                                | `field=LABEL` pairs for the human headers                                              |
| `UPKG_FOOTER`          | `4`                            | Repeat the header at the bottom of tables with more rows than this                     |
| `UPKG_LINKS`           | `auto`                         | Terminal hyperlinks: `auto` (none on the Linux console), or `off`                      |
| `UPKG_LS_COLUMNS`      | see [output](output.md)        | `ls`'s human columns                                                                   |
| `UPKG_SEARCH_COLUMNS`  | see [output](output.md)        | `find`'s human columns                                                                 |
| `UPKG_SEARCH_ORDER`    | `last`                         | Where human output puts the best matches: `first` or `last`                            |
| `UPKG_REPOLOGY`        |                                | `off` never asks Repology                                                              |
| `UPKG_REPOLOGY_REPO`   | from `/etc/os-release`         | Repology's repository for this system, such as `debian_13`                             |
| `UPKG_DEBIAN_REPOLOGY` | `debian_13`                    | Repology's repository for the `debian` names                                           |
| `UPKG_FEDORA_REPOLOGY` | `fedora_45`                    | Repology's repository for the `fedora` names                                           |
| `NO_COLOR`             |                                | Set and not empty, turns colors off                                                    |

`UPKG_COLORS` also sets the headers' code, as `header=SGR`, and the shaded
rows', as `zebra=SGR`, or `zebra=` for none. See [output](output.md) for the
fields, colors, and labels, and [lists](lists.md) for the lists.
