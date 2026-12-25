# 📦 upkg: one package command, one package index

`upkg` is one Go program with the same package commands on every system it
supports. Its package index knows each package's name on every system, with
details such as its description, category, tags, url, repository, language,
license, size, lines of code, and popularity. Groups are lists of package ids
you install together, so one list sets up the same software everywhere.

| System                                   | Package manager           | Package field |
| ---------------------------------------- | ------------------------- | ------------- |
| Arch Linux                               | pacman, yay or paru (AUR) | `arch`, `aur` |
| Void Linux                               | xbps                      | `void`        |
| Debian and derivatives (Ubuntu, Mint, …) | apt                       | `debian`      |
| Fedora and relatives (RHEL, Rocky, …)    | dnf                       | `fedora`      |
| OpenBSD                                  | pkg_add                   | `openbsd`     |

`upkg` finds the system from its package manager; set `UPKG_SYSTEM` to act for
another, for example to list another system's names. `UPKG_SYSTEM=aur` is Arch,
showing the AUR's names.

## 🚀 Install

From your system's packages:

| System                 | Install                                                                                   |
| ---------------------- | ----------------------------------------------------------------------------------------- |
| Arch Linux             | From the AUR: `yay -S upkg` or `paru -S upkg`, or `upkg-git` for the development version  |
| Fedora and relatives   | `dnf copr enable msobh/upkg && dnf install upkg`                                          |
| Debian and derivatives | `apt install ./upkg_VERSION_amd64.deb` (or `arm64`), from the latest release              |
| Void Linux             | `xbps-rindex -a upkg-*.xbps && xbps-install --repository=. upkg`, from the latest release |
| OpenBSD                | The port in the latest release: `upkg-VERSION-openbsd-port.tar.gz`                        |

The packages are on the [releases page](https://github.com/sobh/upkg/releases).
Or with the install script, on any of them:

```sh
curl -fsSL https://raw.githubusercontent.com/sobh/upkg/main/install.sh | sh
```

The script downloads the repository's tarball, and on Arch, Void, Debian, and
Fedora builds this system's package from it and installs it with the package
manager, so that the package makes the `_upkg` user and the cache. Elsewhere, or
without the build tools (Go 1.24 or later, and `makepkg` and `fakeroot`,
`xbps-create`, `dpkg-buildpackage`, `debhelper`, and `gcc`, or `rpmbuild`,
`systemd-rpm-macros`, and `gcc`), which it names, it builds `upkg` with Go, or
without Go downloads the release's static binary, and installs it, the package
files, the man page, and zsh, bash, and fish completions under `/usr/local`,
using `doas` or `sudo`. Pass options after `sh -s --`: `-F` installs the files
even where it could build a package, `-u` installs them under `~/.local` without
root, `-b BINARY` installs a binary built before, `-p PREFIX` under another
prefix, `-r REF` picks a branch or tag, `-d DESTDIR` installs into a staging
directory for packaging, `-S` sets the system up for the index sync (see below),
`-s` installs the systemd files for packages, and `-n` prints the steps only.

```sh
curl -fsSL https://raw.githubusercontent.com/sobh/upkg/main/install.sh | sh -s -- -u
```

From a checkout, `./install.sh` installs that checkout's files, and
`sh packaging/local.sh` builds and installs it as this system's package (see
[Packaging and releases](#-packaging-and-releases)).
[stead](https://github.com/sobh/stead) installs upkg this way on new machines.

> [!NOTE]
> With `-u`, add `~/.local/bin` to `PATH`, and for zsh
> `~/.local/share/zsh/site-functions` to `fpath` before `compinit`.

## 🧰 Package commands

A package is a package id, used under its name on this system: `upkg add delta`
runs `pacman -S git-delta` on Arch and `xbps-install delta` on Void. Other names
are looked up on [Repology](#-repology), which tracks the packages of every
system, so you can use the short names you know: `upkg add fd` runs
`pacman -S fd` on Arch and `apt-get install fd-find` on Debian. A name Repology
does not know is passed on as it is.

| Command                 | Arch                  | Void               | Debian                        | Fedora                  | OpenBSD                   |
| ----------------------- | --------------------- | ------------------ | ----------------------------- | ----------------------- | ------------------------- |
| `upkg add PACKAGE…`     | `pacman -S --needed`  | `xbps-install -S`  | `apt-get install`             | `dnf install`           | `pkg_add`                 |
| `upkg add -f PKG…`      | `pacman -S`           | `xbps-install -Sf` | `apt-get install --reinstall` | `dnf reinstall`         | `pkg_add -r -D installed` |
| `upkg add -d PKG…`      | `pacman -S --asdeps`  | `xbps-install -SA` | then `apt-mark auto`          | `dnf mark dependency`   | `pkg_add -a`              |
| `upkg rm PACKAGE…`      | `pacman -Rsn`         | `xbps-remove -R`   | `apt-get remove --autoremove` | `dnf remove`            | `pkg_delete`, then `-a`   |
| `upkg up`               | `yay -Syu --devel`    | `xbps-install -Su` | `apt-get update`, `upgrade`   | `dnf upgrade --refresh` | `pkg_add -u`              |
| `upkg find TERM…`       | `pacman -Ss`, the AUR | `xbps-query -Rs`   | `apt-cache search`            | `dnf search`            | `pkg_info -Q`             |
| `upkg info PACKAGE…`    | `pacman -Si`, the AUR | `xbps-query -R`    | `apt-cache show`              | `dnf info`              | `pkg_info`                |
| `upkg files PACKAGE…`   | `pacman -Ql`          | `xbps-query -f`    | `dpkg -L`                     | `rpm -ql`               | `pkg_info -L`             |
| `upkg owner FILE…`      | `pacman -Qo`          | `xbps-query -o`    | `dpkg -S`                     | `rpm -qf`               | `pkg_info -E`             |
| `upkg ls [PACKAGE…]`    | the local database    | the pkgdb plist    | `dpkg-query -W`               | `rpm -qa`               | `pkg_info`                |
| `upkg clean`            | `paccache -rk3`       | `xbps-remove -O`   | `apt-get autoclean`           | `dnf clean packages`    | `PKG_CACHE` files         |
| `upkg prune`            | `pacman -Rns` orphans | `xbps-remove -o`   | `apt-get autoremove`          | `dnf autoremove`        | `pkg_delete -a`           |

`upkg rm` removes packages and the dependencies nothing else needs. pacman,
`xbps-remove`, and `pkg_delete` refuse to remove a package that others depend
on; upkg then names those, and how to remove them too. `-C` (`--cascade`) does:
pacman gets `-Rsnc`, and on Void and OpenBSD upkg finds the dependents, and
theirs, with `xbps-query -X` and `pkg_info -qR`. `apt-get` and `dnf` remove the
dependents themselves, after asking.

```sh
upkg -n rm -C odin    # sudo pacman -Rsnc odin
```

`upkg ls` lists every installed package, or those named, as `find` lists its
results: with its version, repository, size, rank, and description, and why it
is outdated. They are in name order; `-s FIELD` (`--sort`) sorts by another
field, numbers the largest first, and in human output, as `find`, the largest
last, just above the prompt. `-e` (`--explicit`) lists only the packages
installed by name, not as dependencies, and `-u` only those with an update.

```sh
upkg ls -e -s size    # what you installed, the largest last
upkg ls -s rank       # the most popular last
```

Arch reads pacman's local database, and the repository from the index: a package
in none is `aur` when the AUR has it, else `local`. Void reads xbps's pkgdb,
Debian `dpkg-query` and `apt-mark showmanual`, Fedora `rpm -qa` and
`dnf repoquery --userinstalled`, and OpenBSD `pkg_info` and `pkg_info -m`, which
has no sizes. Only Arch has the repository.

`upkg clean` removes outdated downloaded packages; `-a` removes all of them. On
Arch it uses `paccache` from `pacman-contrib`, falling back to `pacman -Sc`, and
keeps the 3 newest versions of each package: `-k N` keeps N, and `-r` removes
only those of removed packages. On OpenBSD, packages are kept only in
`PKG_CACHE`, when it is set. `upkg prune` removes the packages installed as
dependencies that nothing needs any more; on Arch, those `pacman -Qdtq` lists.

On Arch, package ids with only an AUR name are installed with yay or paru,
whichever is installed, yay first; set `UPKG_AUR_HELPER` to pick one. The helper
also runs `upkg up`, as `-Syu --devel`, so that AUR packages upgrade too, and
`-git` ones when their repository has new commits; without one, `pacman -Syu`.
Before it installs, `upkg add` prints what it would install, dependencies
included, as `ls` prints packages, with `EXPLICIT` yes for those you named, and
asks; then the package manager does not ask again. `-y` skips the question, and
`-n` prints the table and the commands. The package managers' own dry runs, as
you, give the list: `pacman -Sp`, `xbps-install -n`, `apt-get -s`,
`dnf --assumeno`, and `pkg_add -n`. On Arch, the AUR packages are listed
themselves, and yay or paru, which build them, still ask. Where the package
manager cannot preview, it asks as it does.

`rm`, `prune`, and `up` do the same: they print what they would remove, their
dependencies nothing else needs included, or upgrade, to which version, and ask.
Under each table, a second one sums it up as pacman does: how many packages,
what to download, what is installed, and the net change from the versions
replaced, or what a removal frees. Packages built here, such as the AUR's, have
no size until built: they are left out, and counted. The sum goes to stderr, as
a line in text and json output, so that stdout stays the rows alone; so do the
commands a dry run prints, and in text and json, what the package managers
print. `-s FIELD` sorts these tables, as `ls -s` does: `upkg -n up -s size`. A
field can be given by the start of its name, when no other field starts so:
`-s repo` for `repository`, `-s ex` for `explicit`. A `-` before it reverses the
order, as `ps --sort` does: `upkg ls -s -name` lists Z to A, and
`upkg ls -s -size` puts the largest first in human output.

| Command | Arch                    | Void                | Debian                  | Fedora                      | OpenBSD                                   |
| ------- | ----------------------- | ------------------- | ----------------------- | --------------------------- | ----------------------------------------- |
| `rm`    | `pacman -Rsp`           | `xbps-remove -Rn`   | `apt-get -s remove`     | `dnf remove --assumeno`     | the names, and with `-C` their dependents |
| `prune` | `pacman -Rsp` orphans   | `xbps-remove -on`   | `apt-get -s autoremove` | `dnf autoremove --assumeno` | no preview                                |
| `up`    | `checkupdates`, the AUR | `xbps-install -Mun` | `apt-get -s upgrade`    | `dnf upgrade --assumeno`    | no preview                                |

`checkupdates`, from `pacman-contrib`, syncs a copy of the sync databases, and
`xbps-install -M` reads the indexes into memory, so that nothing is synced
without upgrading; Debian syncs its lists first, as `up` does anyway. On Arch,
`up` then runs `pacman -Syu`, and yay or paru the AUR's packages, after asking
themselves; with nothing to upgrade, they still check the `-git` packages.

`upkg up` upgrades both kinds of package: those from the **repositories**,
downloaded, and those built here from recipes, the **builds**; `up repos`
upgrades only the first, and `up builds` only the second.

| System  | Repositories                       | Builds                                     |
| ------- | ---------------------------------- | ------------------------------------------ |
| Arch    | core, extra, multilib              | the AUR, with yay or paru                  |
| Void    | Void's, and the ones you add       | `void-packages` with `xbps-src`: planned   |
| OpenBSD | the mirror                         | the ports tree: planned                    |
| Debian  | Debian's, and the sources you add  | none                                       |
| Fedora  | Fedora's, COPR, and the ones added | none                                       |

Repositories you add, such as COPR or a PPA, are repositories: they are
downloaded, not built. Where upkg cannot build yet, `up builds` says so.

```text
$ upkg add kitty
NAME                     VERSION    REPO   SIZE       EXPLICIT  RANK  DESCRIPTION
kitty                    0.51.1-1   extra  81.93 MiB  yes       77    A modern, hackable, …
kitty-shell-integration  0.51.1-1   extra  93.23 KiB  no        77    Shell integration …
kitty-terminfo           0.51.1-1   extra  3.63 KiB   no        79    Terminfo for kitty, …
librsync                 1:2.3.4-2  extra  98.38 KiB  no        91    Library for calculating …

Totals
  Packages   4
  Download   19.76 MiB
  Installed  82.12 MiB
upkg: Proceed with installation? [Y/n]
```

`upkg add -f` (`--force`, or `--reinstall`) reinstalls, and builds AUR packages
again from fresh build files. `upkg add -d` (`--asdeps`) installs packages as
dependencies, not by name, so that `upkg prune` removes them once nothing needs
them, and `ls -e` leaves them out; packages installed already keep how they were
installed. Debian and Fedora mark the new ones after installing them.
`upkg mark -d` changes installed packages to dependencies, and `upkg mark -e` to
explicit: with `pacman -D --asdeps` or `--asexplicit`, `xbps-pkgdb -m auto` or
`manual`, `apt-mark auto` or `manual`, `dnf mark dependency` or `user`, and on
OpenBSD `pkg_add -aa`, or plain `pkg_add`, which tags an installed package as
installed manually. Commands that change the system run through `doas` or
`sudo`, unless you are root, and `-n` prints them without running them. A dry
run of `add` or `group add` then names the packages installed already, which the
package manager skips, and when there are some, those it would install:

```sh
upkg -n add neovim
upkg -n group add base    # Installed already, 28 of 31: … / To install, 3 of 31: …
```

upkg and the package managers ask before they change the system. `-y` (`--yes`)
answers every question yes, for scripts and unattended installs: it skips the
question `add`, `rm`, `prune`, and `up` ask after their tables, and lets the
package managers answer their own: pacman, yay, and paru with `--noconfirm`,
which takes each question's default; `xbps-install`, `xbps-remove`, `apt-get`,
and `dnf` with `-y`; and `pkg_add` and `pkg_delete` with `-I`.

```sh
upkg -y group add base
```

### 🖨️ Output

The query commands print the same fields on every system, parsed from the
package manager's output:

| Command | Fields                                                                                                                                            |
| ------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| `find`  | name, version, repository, installed, description, then the popularity fields, then the size, from the package index                              |
| `info`  | name, version, repository, size, license, url, depends, description, from the index source, language, loc, category, then the popularity fields   |
| `ls`    | name, version, repository, size, explicit, description, then the popularity fields                                                                |
| `files` | package, path                                                                                                                                     |
| `owner` | path, package, version                                                                                                                            |

So do upkg's own: `names` (name), `group` (group, packages), `group packages`
(id, package), `index tags` (tag, packages), `index ids` (id, and with `-d`
description), and `index show` (every field). A system that lacks a field leaves
it empty, such as Debian's search versions. Sizes are in bytes, and in human
output in B, KiB, MiB, or GiB, as pacman prints them. In `info`, `repository` is
the system's package repository, such as Arch's `extra`, and `source` the
project's code repository, from the package index.

### 📈 Popularity

`find` and `info` end with the popularity fields, the same on every system:

| Field                         | Meaning                                                                                            |
| ----------------------------- | -------------------------------------------------------------------------------------------------- |
| `arch_installs`               | Share of Arch systems with the package installed, from [pkgstats](https://pkgstats.archlinux.de/)  |
| `debian_installs`             | Share of Debian systems with it installed, from [popcon](https://popcon.debian.org/)               |
| `aur_votes`, `aur_popularity` | The AUR's votes and popularity score                                                               |
| `stars`                       | Stars on the project's git host, from the package files                                            |
| `rank`                        | 0 to 100, combining them: see below                                                                |
| `rank_per_loc`                | The rank per 10,000 lines of code, where the package files know it: popularity for the code's size |
| `outdated`                    | Why the version is out of date: `update`, `flagged`, `upstream`; see below                         |

`index sync` downloads pkgstats' and popcon's tables weekly, and the AUR's
daily, about 18 MB, and adds their figures to every package in the index, so
they are there on Void, Fedora, and OpenBSD too. A package is found in them by
its package file's names for it, else by its own name, as `ripgrep` is `ripgrep`
everywhere, with Debian's `python3-` for Arch's `python-`.

The rank grows 20 for each tenfold share of systems with the package installed:
100 for all of them, 80 for a tenth, 60 for a hundredth, down to 0 for a hundred
thousandth. It averages Arch's and Debian's shares; an AUR package without
either takes its AUR popularity on the same scale. `upkg index rank` writes it
into the package files the same way, so packages known only by their package
files' names have it too.

A version is out of date, and red in human output, for any of these:

- `update`: a newer version is installable, from `pacman -Qu` and, for AUR
  packages, the AUR's versions; `xbps-install -un`; `apt list --upgradable`; or
  `dnf list --upgrades`.
- `flagged`: flagged out of date on the AUR.
- `upstream`: behind the project's newest release, from Repology, for packages
  with a package file.

On every system, `find` lists the package named the term first, then the
system's packages, then the AUR's, each highest ranked first; `-i` lists only
installed packages. In human output, the list runs the other way, the most
relevant last, just above the prompt, so that a long list ends with the best
matches; `UPKG_SEARCH_ORDER=first` puts them first. Text and json always list
them first.

### 🎨 Human output

`-o` picks the format, or `UPKG_OUTPUT`; by default human on a terminal and text
when piped:

| Format  | Looks                                                                                                                                                                        |
| ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `human` | A bordered table with a bold header, aligned columns, and every other row shaded, wrapped to fit the terminal, with links; `info` prints a box per package, with every field |
| `text`  | Tab-separated fields, one record per line, no header or colors: for `cut`, `awk`, and `while read`                                                                           |
| `json`  | An array of objects named by the fields                                                                                                                                      |

```sh
upkg find ripgrep                         # a table
upkg find -i zsh                          # installed packages only
upkg -c name,rank,stars find neovim       # chosen columns
upkg ls bash | cut -f2                    # 5.3.20-1
upkg -o json info ripgrep | jq -r '.[].url'
```

Human listings show a few columns: `find` the name, version, installed,
repository, size, rank, rank per loc, and description; `ls` the same without
installed; `index show` the id, name, category, this system's package, rank,
rank per loc, and description. `-c` picks others, in its order, separated by
commas, for any command and format; `UPKG_SEARCH_COLUMNS`, `UPKG_LS_COLUMNS`,
and `UPKG_SHOW_COLUMNS` set the human defaults, in the environment or a config
file. Text and json keep every field without `-c`. Headers name `repository`
`REPO`, `installed` `INS`, and `rank_per_loc` `RPL`; `UPKG_LABELS` changes or
adds labels as `field=LABEL` pairs, such as
`UPKG_LABELS='repository=REPOSITORY'`.

Each kind of field has its color: names in bold magenta, versions in cyan, red
when out of date, repositories in blue, sizes, paths, counts, and lines of code
in cyan, licenses, languages, stars, votes, and system package names in yellow,
ranks in green, urls and sources underlined, dependencies dimmed, and
`installed` green for yes, dimmed for no; a change by sign, such as the totals'
`Net Upgrade Size`, red as it grows (`grows`) and green as it shrinks
(`shrinks`). apply's actions each have their own: `install` green, `mark` cyan,
`drift` yellow, `remove` and `unknown` red. `UPKG_COLORS` changes or adds colors
as `field=SGR` pairs, or `field.value=SGR` for one value, such as
`action.drift=33`,, such as `UPKG_COLORS='name=1;36:version=33'`; `UPKG_TABLE`
picks the tables' style: `box`, with borders (the default), or `plain`;
`UPKG_FOOTER` repeats a table's header at its bottom when it has more rows than
that (default `4`); `UPKG_HEADER` sets the headers' SGR code (default `1;34`,
bold and blue, in a box; `1;4;34`, also underlined, in a plain table);
`UPKG_ZEBRA` sets the SGR code that shades every other row of a table, and every
other field of `info`'s details (default `48;5;236`; empty for none); `NO_COLOR`
turns colors off.

Human output shows lines of code, stars, and votes in thousands or millions,
such as `56.9k`, and `-git` versions without their commit, such as
`0.10.10.462-1`; text and json keep the exact values.

A table repeats its header at the bottom.

Tables fit the terminal: the description wraps between words down to 20
characters, then the widest column gives way. Links are terminal hyperlinks (OSC
8) that most terminals open on Ctrl+click: names to their websites, else their
source repositories, versions to their source repositories, and repositories to
the package's page, such as `archlinux.org/packages/extra/x86_64/acme/` or the
AUR's. `UPKG_LINKS=off` turns them off, and `auto`, the default, leaves them out
on the Linux console.

Commands that change the system, `add`, `rm`, `up`, `clean`, and `prune`, show
the package manager's own output and prompts.

### ✂️ Short commands and help

The commands have short names, and their long or old ones work too: `add`
(`install`), `rm` (`remove`), `up` (`upgrade`), `find` (`search`), `ls` (`list`,
`versions`), `prune` (`autoremove`), and `group add` (`group install`). A
misspelled command gets a suggestion: `upkg instal` asks whether you meant
`add`. Options may come before or after the command, and have long names too,
such as `--dry-run`.

`upkg -h` lists the commands; `upkg help COMMAND`, or `upkg COMMAND -h`, prints
a command's usage, options, and examples.

## 🗂️ Groups

A group is a file in `~/.config/upkg/groups/` (under `$XDG_CONFIG_HOME` when
set) listing one package id per line; `#` starts a comment. Set `UPKG_GROUPS` to
use another directory, or pass a path to a group file.

```text
# ~/.config/upkg/groups/desktop
alacritty
foot
sway   # Wayland
```

| Command                        | Does                                                     |
| ------------------------------ | -------------------------------------------------------- |
| `upkg group`                   | Lists the groups                                         |
| `upkg group add GROUP…`        | Installs the groups' packages                            |
| `upkg group packages GROUP…`   | Prints their names for this system; `-S aur` for another |
| `upkg group show GROUP…`       | Prints their package files' details, aligned             |

## 📚 Package index

The package index is what upkg knows of every package this system can install,
in `/var/cache/upkg/index.tsv`. upkg builds it from its sources: the package
files below, the package manager's lists, pkgstats', popcon's, and the AUR's
tables, and Repology. `upkg index` prints its state: where it is, its packages,
when it was built and whether it is current, the package files it was built
from, and the daily sync's method, state, log, last run, and source.

### 📄 Package files

The package files are the `packages/` directory: one [TOML](https://toml.io)
file per package, named after its id, such as `delta.toml`. `#` starts a
comment, and a field without a value is left out.

```toml
# packages/delta.toml
name = "delta"
description = "Syntax-highlighting pager for git and diff output"
category = "dev"
tags = ["dev", "pager"]
url = "https://dandavison.github.io/delta/"
repo = "https://github.com/dandavison/delta"
size = 13358858
stars = 33093
arch = "git-delta"
void = "delta"
openbsd = "delta"
```

| Field                                                | Holds                                                                    |
| ---------------------------------------------------- | ------------------------------------------------------------------------ |
| `arch`, `aur`, `void`, `debian`, `fedora`, `openbsd` | The package's name there, or an array of names                           |
| `name`, `description`                                | Display name and a one-line description                                  |
| `category`, `short`, `ui`                            | Grouping: e.g. `dev`, `pager`, `cli`                                     |
| `tags`, `groups`                                     | Arrays: e.g. `["dev", "cli"]`, and groups it suits, such as `["base"]`   |
| `url`, `repo`                                        | Homepage and source repository                                           |
| `language`, `license`                                | Primary language and license                                             |
| `size`, `loc`, `stars`                               | Integers: installed size in bytes, lines of code, stars on the git host  |
| `rank`                                               | An integer: popularity across systems, from 0 to 100: see below          |
| `repology`                                           | The package's [Repology](#-repology) project                             |

The other fields are strings. The file name is the id you type: lowercase
letters, digits, and `+.-`, then `.toml`. Your own files in
`~/.config/upkg/packages/` add to the shared ones, and replace those with the
same name; `upkg index update` puts their changes in the index:

```sh
printf 'arch = "foo-bin"\nvoid = "foo"\n' > ~/.config/upkg/packages/foo.toml
upkg index update
upkg add foo
```

The index keeps a package file's id, category, tags, lines of code, and language
on the lines of the packages it names, so `find` also finds the packages whose
id, tags, or category have the term: `upkg find pager` finds `git-delta` by its
tag.

| Command                         | Does                                                                     |
| ------------------------------- | ------------------------------------------------------------------------ |
| `upkg index`                    | Prints the index's state, and the daily sync's                           |
| `upkg index show [ID…]`         | Prints package files as aligned columns; all of them by default          |
| `upkg index tags`               | Prints the tags, each with its number of packages                        |
| `upkg index sync [-f] [-l]`     | Downloads the sources, refreshes them from this system, builds the index |
| `upkg index schedule [on\|off]` | Turns the daily sync on or off                                           |
| `upkg index clean [-a]`         | Removes expired Repology answers from the cache; `-a` all of them        |
| `upkg index check`              | Checks ids, TOML syntax, field types, and one-word tags and groups       |
| `upkg index fill [DIRECTORY]`   | Fills the details from this system; see below                            |
| `upkg index rank [DIRECTORY]`   | Ranks the packages by their installs across systems; see below           |

### 🔄 Updating the details

`upkg index fill` refreshes `language`, `size`, `loc`, and `stars` every time,
and fills the other details only when empty; `-f` overwrites them too. It
rewrites only the changed lines of a file, adding a new field in the order of
the table above, and keeps comments. It fetches up to 8 packages at once; `-j`
changes that.

| Column                   | Source                                                                         |
| ------------------------ | ------------------------------------------------------------------------------ |
| `description`, `license` | The package manager, else the repository                                       |
| `url`                    | The package manager; the repository's homepage when that is only the repo page |
| `repo`                   | `url` on a known forge, else a source URL in the package's build recipe        |
| `size`                   | Installed size from the package manager, in bytes, such as `7245660`           |
| `language`, `loc`        | The repository's primary language, and its bytes divided by 35                 |
| `stars`                  | The repository's stars: GitHub's and Codeberg's stars, GitLab's star count     |

It uses the system's own package manager, so it fills that system's packages;
OpenBSD is not supported. The build recipe is Arch's PKGBUILD, the AUR's, Void's
template, or Fedora's spec; Debian has none in a fixed place. A recipe can list
several repositories, such as helper scripts, so only one named like the
package, or like part of its name, is used.

| Forge                                                    | `repo` | Description | Homepage | Language | `loc` | `stars` |
| -------------------------------------------------------- | ------ | ----------- | -------- | -------- | ----- | ------- |
| GitHub (`gh` logged in, or 60 requests an hour)          | ✅     | ✅          | ✅       | ✅       | ✅    | ✅      |
| Codeberg                                                 | ✅     | ✅          | ✅       | ✅       | ✅    | ✅      |
| GitLab: `gitlab.*`, `salsa.debian.org`, `invent.kde.org` | ✅     | ✅          | ❌       | ✅       | ❌    | ✅      |
| SourceHut (`git.sr.ht`)                                  | ✅     | ❌          | ❌       | ❌       | ❌    | ❌      |

> [!WARNING]
> A package name can belong to a different project than the one you meant,
> especially in the AUR. Review the changes with `upkg -n index fill` first.

It also links each package to its Repology project, in the `repology` field, and
fills the system names a package lacks from that project, such as its `debian`
and `fedora` names.

### 🔎 Repology

[Repology](https://repology.org) tracks the packages of hundreds of repositories
and matches them up into projects, so it knows that Arch's `git-delta` is Void's
`delta` and Fedora's `git-delta`. upkg uses its API:

- For a name that is not a package id, `upkg` keeps it when this system has a
  package of that name. Otherwise it reads it as an Arch package name, such as
  `fd`, or a Repology project, such as `fd-find`, and installs this system's
  package of that project. Arch names are usually the upstream ones, so they
  serve as the common short names.
- `upkg index fill` finds each package's project from one of its names, and
  fills the system names it lacks.

Of a project's packages on a system, upkg takes the one named like the Arch
package, else like the project, else the closest name that is not a library,
binding, development, documentation, or debug package. When the Arch package is
one part of a split project, such as `pipewire-alsa` of `pipewire`, only that
part's name will do, so a system without it gets none rather than a wrong one.

upkg keeps Repology's terms: no more than one request a second, an identifying
`User-Agent`, and answers cached for a week in `/var/cache/upkg/repology/`. Of a
project's packages, the cache keeps only those of the systems upkg supports, and
only their names, a tenth of Repology's answer or less. The repository for this
system comes from `/etc/os-release`, such as `debian_13` or `ubuntu_24_04`; set
`UPKG_REPOLOGY_REPO` to pick another. Set `UPKG_REPOLOGY=off` to never ask
Repology.

`upkg index clean` removes the expired answers, the leftovers of interrupted
downloads, and what older versions kept, then prints the cache's size; `-a`
removes every answer, so the next lookups ask again. `index sync` removes the
expired ones too, so the cache does not grow.

> [!NOTE]
> Lookups send the package names you ask for to repology.org.

### 🔄 Sync

The package files that come with upkg are as old as its release.
`upkg index sync` fetches the latest ones, from the main branch, into the
system's cache, where they replace the ones that came with upkg, and builds the
index:

1. **Download** the tarball, unless its ETag says nothing changed.
2. **Refresh from this system:** sizes from the package manager every time;
   descriptions, urls, and licenses where empty.
3. **Fill the gaps:** for packages that still miss details, the git hosts
   (GitHub, Codeberg, GitLab) give the repository, language, and lines of code,
   and Repology this system's package name. `-l` skips these lookups.
4. **Swap** the new package files in at once, refresh the popularity tables that
   are due, and build the index.

```sh
upkg index sync                # now
upkg index schedule on         # daily: a systemd timer, else a cron job
upkg index                     # the index, and the sync's method, state, log
```

A sync prints what it downloads and a summary, or with `-v` every package and
changed detail. Scheduled syncs log to the journal on systemd
(`journalctl -u upkg-sync.service`) and elsewhere to syslog, tagged `upkg-sync`.

> [!NOTE]
> The cache, `/var/cache/upkg`, belongs to the `_upkg` user, which the packages
> and `install.sh -S` make. Everyone reads it; only `_upkg` writes, so downloads
> and lookups never run as root. Others run `index sync` and `index clean`
> through `doas -u _upkg` or `sudo -u _upkg`, which upkg does for you. Without
> `gh` logged in, GitHub allows 60 requests an hour, plenty for the gaps.

The cache also keeps the package index, `/var/cache/upkg/index.tsv`: a line for
each package this system can install, sorted by name, with what the package
manager knows of it and its popularity fields; on Arch, the AUR's packages too.
`find`, `info`, `ls`, and completion read it rather than asking the package
manager, which takes from a quarter of a second (pacman) to a second or two
(apt, dnf), and find a name by halving the file rather than reading it all:
completing a word takes a few thousandths of a second. `index sync` writes it
daily, and `upkg index update` now, from the sources already here; on Arch,
pacman's hook after every transaction. While a package list is newer, as after
`pacman -Sy`, `xbps-install -S`, `apt update`, or dnf's refresh, upkg asks the
package manager, and keeps the popularity.

| System  | Index from                                             | Package lists                     | `find` reads it |
| ------- | ------------------------------------------------------ | --------------------------------- | --------------- |
| Arch    | `pacman -Si`, and the AUR's dump                       | `pacman.conf`, the sync databases | ✅              |
| Void    | `xbps-query -Rs ''`, and `-p` for each property        | the repodata files, `xbps.d`      | ✅              |
| Debian  | `apt-cache dumpavail`                                  | `/var/lib/apt/lists`, the sources | ❌ (long texts) |
| Fedora  | `dnf repoquery`, the newest of each, the system's arch | each repository's `repomd.xml`    | ✅              |
| OpenBSD | the names alone                                        | none                              | ❌              |

Debian's `apt-cache search` matches the long descriptions too, which the index
leaves out, so it is still asked.

The cache holds the index, its sources, and Repology's answers, and removes what
older versions kept:

| Path                  | Holds                                                                               |
| --------------------- | ----------------------------------------------------------------------------------- |
| `index.tsv`           | The package index; its first line lists the package lists it was read from          |
| `sources/packages/`   | The synced package files; `.sync` in it, their URL and ETag, dated by the last sync |
| `sources/popularity/` | pkgstats', popcon's, and the AUR's tables                                           |
| `repology/`           | Repology's answers, kept for a week                                                 |

The shared package files are `UPKG_INDEX`, else a checkout's `packages/`, else
the synced ones, else the ones that came with upkg; `UPKG_CACHE` and
`UPKG_SYNC_URL` change where the cache is and what sync downloads.

### ⚙️ Config

`/etc/upkg/config` holds the system's settings and `~/.config/upkg/config` the
user's, as `KEY=value` lines with the names of the environment variables, such
as `UPKG_OUTPUT=text` or `UPKG_TABLE=plain`; `#` starts a comment. The user's
file wins over the system's, and the environment over both. upkg reads the
files, never runs them, and names unknown settings.

### 🏆 Rank

`upkg index rank` writes each package file's `rank`, from 0 to 100, from its
share of Arch's and Debian's systems that have it installed, as the index does
(see [Popularity](#-popularity)): it downloads pkgstats', popcon's, and the
AUR's tables, and takes the package's Arch, Debian, and AUR names from its
package file. The weekly refresh runs it, and `index sync` brings the ranks to
every system, so `index show` has them there too.

### 🤖 Weekly refresh

`.github/workflows/packages.yaml` runs `upkg index fill` every Monday, and on
demand, in Arch, Void, Debian, and Fedora containers, one after the other, then
ranks and checks the package files and opens a pull request with the changes, on
the `packages-update` branch, as a `fix(packages)` commit that the next patch
release includes. A system's names must be in the package files for that system
to add its details.

## ⌨️ Completion and manual

The install script adds completion for zsh, bash, fish, and OpenBSD's ksh. upkg
completes itself in zsh, bash, and fish: their scripts come from
`upkg completion zsh`, `bash`, or `fish`, which [cobra](https://cobra.dev)
generates, and ask upkg for each completion. It completes every command and
option, the values of `-o`, `-c`, `-s`, `-k`, and `-j`, group names, package ids
with their descriptions, and the system's own package names: the ones it can
install for `add`, `info`, and `find`, with the AUR's on Arch, and the installed
ones for `rm`, `files`, and `ls`. `owner` completes commands, and files once the
word has a slash. The old names complete only when no command's name starts the
word: `ins` completes to `install`, while `up` stays `up`. The same cobra
commands parse and run upkg's command line, so the completions always match it.

The package names come from the same lists as `upkg names [-i] PREFIX`. The
installable ones, on Arch the AUR's too, come from the package index, so
completing a word takes a few thousandths of a second; without an index, from
the package manager. The installed ones are asked for each time.

OpenBSD's ksh completes from fixed lists, read when its file is loaded: add
`. /usr/local/share/upkg/upkg.ksh` to `~/.kshrc`. It completes commands,
subcommands, groups, package ids, and installed packages; load it again to
refresh them. `man upkg` covers every command; `upkg -h` prints a summary.

## 📦 Packaging and releases

[`packaging/`](packaging/) holds a package for each system; each builds the
binary with `go build ./cmd/upkg` and installs through
`install.sh -b BINARY -p /usr -d STAGING`, so the files go to the same places:

| Path                               | Package                                                               |
| ---------------------------------- | --------------------------------------------------------------------- |
| `packaging/aur/upkg/`              | AUR `PKGBUILD` for releases                                           |
| `packaging/aur/upkg-git/`          | AUR `PKGBUILD` for the development version                            |
| `packaging/void/template`          | A void-packages template                                              |
| `packaging/debian/`                | Debian packaging: copy it to `debian/` and add a `changelog` to build |
| `packaging/fedora/upkg.spec`       | RPM spec, also built on COPR                                          |
| `packaging/openbsd/sysutils/upkg/` | OpenBSD port; `plist.sh` writes its `pkg/PLIST`                       |
| `packaging/systemd/`               | The sync's service and timer, and its user and cache                  |
| `packaging/pacman/`                | pacman's hook, which builds the package index (`upkg index update`)   |
| `packaging/local.sh`               | Builds and installs the package from the checkout                     |

### 🔁 Installing from the checkout

`sh packaging/local.sh` builds this system's package from the checkout,
uncommitted changes included, and installs it with the package manager, so you
can try changes as users get them, hooks and all, before releasing:

```sh
sh packaging/local.sh        # build and install
sh packaging/local.sh -b     # build only, into dist/
sh packaging/local.sh -n     # print the version and the steps
```

It builds the way the release workflow does: `makepkg` on Arch, `xbps-create` on
Void, `dpkg-buildpackage` on Debian, and `rpmbuild` on Fedora. The version is
the last release's and the commits since it, such as `0.3.0.r1.g403f9a6`, plus
the build time when there are uncommitted changes, so each build upgrades the
last one; the next release upgrades it in turn. On Arch, it replaces `upkg-git`.
On OpenBSD, use `./install.sh`.

### 🧪 Checks

`packaging/check.sh` runs every check: it builds `build/upkg`, runs `go vet`,
`gofmt`, and `go test`, then lint for the scripts, completions, docs, man page,
and workflows; the versions; the package files; and an install into a temporary
directory. `go test` compares upkg's output, the dry runs on every system
included, with the golden files in `cmd/upkg/testdata/golden/`: after an
intended change, `go test ./cmd/upkg -update` records them again, and the diff
shows what changed. Run it before pushing; `-f` fixes formatting first, and `-s`
makes a missing tool a failure, as
[`.github/workflows/ci.yaml`](.github/workflows/ci.yaml) does on every push and
pull request.

### 🚀 Releasing

Releases come from
[release-please](https://github.com/googleapis/release-please) and the
[Conventional Commits](https://www.conventionalcommits.org/) on `main`:

1. 📝 Commit with Conventional Commits: `feat:` for new features, `fix:` for
   fixes. They become the changelog; `docs`, `ci`, `chore`, `refactor`, `style`,
   `test`, and `build` commits stay out of it. One commit can list more changes
   as more `feat:` or `fix:` headers in its body.
2. 🔄 On every push to `main`, release-please keeps a release pull request open,
   "chore: release upkg X.Y.Z", with the next version and the changelog. Before
   1.0.0, `feat` bumps the minor version and `fix` the patch.
3. ✏️ Edit `CHANGELOG.md` in that pull request to polish the notes.
4. ✅ Approve it when you want the release: auto-merge squashes it once CI
   passes. That tags `vX.Y.Z` and creates the GitHub release, and
   [`.github/workflows/release.yaml`](.github/workflows/release.yaml) builds the
   Arch, Void, Debian, and Fedora packages in their own containers and
   publishes:
   - every package, static binaries for Linux and OpenBSD on amd64 and arm64
     (`upkg-OS-ARCH`, which `install.sh` downloads where it cannot build), the
     Void template with its checksum, and the OpenBSD port with its `distinfo`
     and `PLIST`, attached to the GitHub release;
   - the AUR packages `upkg` and `upkg-git`, with the tarball's checksum;
   - a build on Fedora COPR.

release-please sets the version in `cmd/upkg/main.go`, the PKGBUILD, the Void
template, the RPM spec, and the OpenBSD Makefile, at their `x-release-please`
markers; the release workflow writes the Debian and Fedora changelog entries and
the OpenBSD `PLIST` at build time. Run by hand from the Actions tab, the release
workflow only builds. Publishing needs the `AUR_SSH_PRIVATE_KEY` and
`COPR_CONFIG` secrets, and optionally the `COPR_PROJECT` variable.

> [!NOTE]
> A GitHub App opens the release and package files pull requests and turns
> auto-merge on for them, with the `BOT_APP_ID` variable and the
> `BOT_PRIVATE_KEY` secret: with `GITHUB_TOKEN`, CI would not run on those pull
> requests, nor the release workflow on their merge. A ruleset on `main` asks
> for pull requests with an approval and a passing `🔍 Check`, squash merges
> only, and no force pushes; the repository's admin bypasses it.

## 📜 License

upkg is free software under the GNU General Public License, version 3 or later;
see [`LICENSE`](LICENSE).

## ➕ Adding a system

1. Detect it in `system.Detect`, add it to `system.Systems`, and write its
   backend in `internal/pkgmgr`: the `Backend` interface, with parsers tested
   against recorded output.
2. Add a field named after it to `Fields` in `internal/catalog`, and the
   package's name there to each package file.
3. For `index fill`, implement `update.Source` (`Detail` and `RecipeURLs`), and
   add a job to the package files workflow.
4. Add the field to the completions and the man page.
