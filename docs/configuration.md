# ⚙️ Configuration

Every setting is an environment variable, and can also go in a config file. Back
to the [README](../README.md); the same is in `man 5 upkg-config`.

## 📄 Config files

`/etc/upkg/config` holds the system's settings and `~/.config/upkg/config`
(under `$XDG_CONFIG_HOME` when it is set) the user's, as `KEY=value` lines with
the variables' names; the value may be in single or double quotes, and lines
starting with `#` are comments. The user's file wins over the system's, and the
environment over both. upkg reads the files, never runs them, and names unknown
settings.

```sh
# ~/.config/upkg/config
UPKG_OUTPUT=text
UPKG_TABLE=plain
UPKG_COLORS='name=1;36:action.drift=33'
```

## 🔧 Settings

| Setting                | Default                        | Sets                                                                         |
| ---------------------- | ------------------------------ | ---------------------------------------------------------------------------- |
| `UPKG_LISTS`           | `~/.config/upkg`               | The directory of `hosts/`, `lists/`, and `packages.map`                      |
| `UPKG_HOST`            | the host name, no domain       | This host's name in `hosts/`                                                 |
| `UPKG_SYSTEM`          | found from the package manager | Act for another system: `arch`, `aur`, `void`, `debian`, `fedora`, `openbsd` |
| `UPKG_AUR_HELPER`      | `yay`, else `paru`             | The AUR helper on Arch                                                       |
| `UPKG_OUTPUT`          | human on a terminal, else text | The output format: `human`, `text`, or `json`                                |
| `UPKG_SEARCH_COLUMNS`  | see [output](output.md)        | `find`'s human columns                                                       |
| `UPKG_LS_COLUMNS`      | see [output](output.md)        | `ls`'s human columns                                                         |
| `UPKG_SEARCH_ORDER`    | `last`                         | Where human output puts the best matches: `first` or `last`                  |
| `UPKG_TABLE`           | `box`                          | The tables' style: `box` or `plain`                                          |
| `UPKG_HEADER`          | `1;34`, plain `1;4;34`         | The headers' SGR code                                                        |
| `UPKG_FOOTER`          | `4`                            | Repeat the header at the bottom of tables with more rows than this           |
| `UPKG_ZEBRA`           | `48;5;236`                     | The SGR code that shades every other row; empty for none                     |
| `UPKG_COLORS`          |                                | `field=SGR` or `field.value=SGR` pairs, separated by `:`                     |
| `UPKG_LABELS`          |                                | `field=LABEL` pairs for the human headers                                    |
| `UPKG_LINKS`           | `auto`                         | Terminal hyperlinks: `auto` (none on the Linux console), or `off`            |
| `UPKG_REPOLOGY`        |                                | `off` never asks Repology                                                    |
| `UPKG_REPOLOGY_REPO`   | from `/etc/os-release`         | Repology's repository for this system, such as `debian_13`                   |
| `UPKG_DEBIAN_REPOLOGY` | `debian_13`                    | Repology's repository for the `debian` names                                 |
| `UPKG_FEDORA_REPOLOGY` | `fedora_45`                    | Repology's repository for the `fedora` names                                 |
| `UPKG_CACHE`           | `/var/cache/upkg`              | The [index](index.md)'s cache                                                |
| `NO_COLOR`             |                                | Set and not empty, turns colors off                                          |

`UPKG_SYSTEM=aur` is Arch, showing the AUR's names. See [output](output.md) for
the fields, colors, and labels, and [lists](lists.md) for the lists.
