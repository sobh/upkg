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

| Command | Fields                                                                                                  |
| ------- | ------------------------------------------------------------------------------------------------------- |
| `find`  | name, version, repository, installed, description, the popularity fields, size                          |
| `info`  | name, version, repository, size, license, url, depends, description, source, the popularity fields      |
| `ls`    | name, version, repository, size, explicit, description, the popularity fields                           |
| `files` | package, path                                                                                           |
| `owner` | path, package, version                                                                                  |
| `apply` | action, then `ls`'s fields                                                                              |

A system that lacks a field leaves it empty. Sizes are in bytes, and in human
output in B, KiB, MiB, or GiB, as pacman prints them. `repository` is the
system's package repository, such as Arch's `extra`, and `source` the project's
code repository.

Human output shows a few columns: `find` name, version, installed, repository,
size, rank, and description; `ls` the same without installed. `-c COLUMNS`
(`--columns`) picks others, in its order, separated by commas, for any command
and format; `columns.find` and `columns.ls` in
[config.toml](configuration.md#-configtoml) set the human defaults. Text and
json keep every field without `-c`.

## 📈 Popularity

| Field                         | Meaning                                                                                           |
| ----------------------------- | ------------------------------------------------------------------------------------------------- |
| `arch_installs`               | Share of Arch systems with the package installed, from [pkgstats](https://pkgstats.archlinux.de/) |
| `debian_installs`             | Share of Debian systems with it installed, from [popcon](https://popcon.debian.org/)              |
| `aur_votes`, `aur_popularity` | The AUR's votes and popularity score                                                              |
| `rank`                        | 0 to 100, combining them                                                                          |
| `outdated`                    | Why the version is out of date: `update`, `flagged`, `upstream`                                   |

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
colors, an SGR code by field, or by `field.value` for one value:

```toml
[style.fields]
name         = "1;36"
version      = "33"
action.drift = "33"
```

The defaults:

```text
name=1;35  package=1;35  version=36  repository=34  size=36  path=36
license=33  url=4;34  source=4  depends=2  aur_votes=33
aur_popularity=32  arch_installs=32  debian_installs=32  rank=1;32
installed=32  Totals=1;35  grows=31  shrinks=32
action.install=1;32  action.install-dep=32  action.mark=1;36
action.mark-dep=36  action.drift=1;33  action.remove=1;31  action.keep=2
action.absent=2  action.ambiguous=1;35  action.unknown=1;31
setting=1  from.environment=1;33  from.default=2  zebra=48;5;236
```

`header` sets the headers' code, by default `1;34`, and `1;4;34` in a plain
table; `zebra` shades every other row, and `zebra = ""` shades none.

Headers name `repository` `REPO` and `installed` `INS`; `[style.labels]` changes
or adds labels, such as `repository = "REPOSITORY"`. `table = "plain"` drops the
borders; `footer` repeats a table's header at its bottom when it has more rows
than that (default 4); `NO_COLOR` turns colors off.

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
