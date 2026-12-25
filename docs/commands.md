# 🧰 Package commands

Every package command, what it runs on each system, and the previews it shows
before it changes anything. Back to the [README](../README.md); see also
[declaring packages](lists.md), [output](output.md), and
[configuration](configuration.md).

## Names

A `PACKAGE` is what your [`packages.map`](lists.md#-packagesmap) says it is,
when it has a line for it: `upkg add delta` runs `pacman -S git-delta` on Arch
and `xbps-install delta` on Void. Else it is this system's package of that name;
else an Arch package name or a [Repology](index.md#-repology) project, used
under its name on this system: `upkg add fd` runs `apt-get install fd-find` on
Debian. A name nothing knows is passed on as it is.

## What each command runs

| Command               | Arch                  | Void               | Debian                        | Fedora                  | OpenBSD                   |
| --------------------- | --------------------- | ------------------ | ----------------------------- | ----------------------- | ------------------------- |
| `upkg add PACKAGE…`   | `pacman -S --needed`  | `xbps-install -S`  | `apt-get install`             | `dnf install`           | `pkg_add`                 |
| `upkg add -f PKG…`    | `pacman -S`           | `xbps-install -Sf` | `apt-get install --reinstall` | `dnf reinstall`         | `pkg_add -r -D installed` |
| `upkg add -d PKG…`    | `pacman -S --asdeps`  | `xbps-install -SA` | then `apt-mark auto`          | `dnf mark dependency`   | `pkg_add -a`              |
| `upkg rm PACKAGE…`    | `pacman -Rsn`         | `xbps-remove -R`   | `apt-get remove --autoremove` | `dnf remove`            | `pkg_delete`, then `-a`   |
| `upkg up`             | `yay -Syu --devel`    | `xbps-install -Su` | `apt-get update`, `upgrade`   | `dnf upgrade --refresh` | `pkg_add -u`              |
| `upkg find TERM…`     | the index, the AUR    | the index          | `apt-cache search`            | the index               | `pkg_info -Q`             |
| `upkg info PACKAGE…`  | the index, the AUR    | the index          | the index                     | the index               | `pkg_info`                |
| `upkg files PACKAGE…` | `pacman -Ql`          | `xbps-query -f`    | `dpkg -L`                     | `rpm -ql`               | `pkg_info -L`             |
| `upkg owner FILE…`    | `pacman -Qo`          | `xbps-query -o`    | `dpkg -S`                     | `rpm -qf`               | `pkg_info -E`             |
| `upkg ls [PACKAGE…]`  | the local database    | the pkgdb plist    | `dpkg-query -W`               | `rpm -qa`               | `pkg_info`                |
| `upkg clean`          | `paccache -rk3`       | `xbps-remove -O`   | `apt-get autoclean`           | `dnf clean packages`    | `PKG_CACHE` files         |
| `upkg prune`          | `pacman -Rns` orphans | `xbps-remove -o`   | `apt-get autoremove`          | `dnf autoremove`        | `pkg_delete -a`           |
| `upkg apply`          | see [lists](lists.md) |                    |                               |                         |                           |

`find` and `info` read the [package index](index.md) while it is current, and
ask the package manager otherwise (`pacman -Ss`/`-Si`, `xbps-query -Rs`/`-R`,
`apt-cache show`, `dnf repoquery`). Commands that change the system run through
`doas` or `sudo`, unless you are root, and show the package manager's own
output.

## ➕ add, rm, mark

`upkg add -f` (`--force`, or `--reinstall`) reinstalls, and builds AUR packages
again from fresh build files. `upkg add -d` (`--asdeps`) installs packages as
dependencies, so that `upkg prune` removes them once nothing needs them, and
`ls -e` leaves them out; packages installed already keep how they were
installed. On Arch, packages only the AUR has are installed with yay or paru,
yay first; `UPKG_AUR_HELPER` picks one.

`add -H` (`--host`) also declares the packages in this host's file of lists, and
`add -l LIST` (`--list`) in `lists/LIST`, or a file such as `hosts/hera`; with
`-d`, as `~NAME`. `rm -H`, `rm -l LIST`, and `rm --forget` take their lines out
of that file, or of every file, so that [apply](lists.md) does not install them
again.

```sh
upkg add bat delta
upkg add -H htop                    # and declare it in hosts/HOST
upkg add -l desktop -d noto-fonts-emoji
upkg rm --forget htop               # and out of every list
```

`upkg rm` removes packages and the dependencies nothing else needs. pacman,
`xbps-remove`, and `pkg_delete` refuse to remove a package that others depend
on; upkg then names those, and how to remove them too. `-C` (`--cascade`) does:
pacman gets `-Rsnc`, and on Void and OpenBSD upkg finds the dependents, and
theirs, with `xbps-query -X` and `pkg_info -qR`.

`upkg mark -d` (`--asdeps`) changes installed packages to dependencies, and
`upkg mark -e` (`--explicit`) to explicit: `pacman -D --asdeps` or
`--asexplicit`, `xbps-pkgdb -m auto` or `manual`, `apt-mark auto` or `manual`,
`dnf mark dependency` or `user`, and on OpenBSD `pkg_add -aa` or `pkg_add`.

## 🔄 up

`upkg up` upgrades both kinds of package: those from the **repositories**, and
those built here from recipes, the **builds**; `up repos` upgrades only the
first, `up builds` only the second.

| System  | Repositories                       | Builds                                   |
| ------- | ---------------------------------- | ---------------------------------------- |
| Arch    | core, extra, multilib              | the AUR, with yay or paru                |
| Void    | Void's, and the ones you add       | `void-packages` with `xbps-src`: planned |
| OpenBSD | the mirror                         | the ports tree: planned                  |
| Debian  | Debian's, and the sources you add  | none                                     |
| Fedora  | Fedora's, COPR, and the ones added | none                                     |

On Arch with yay or paru, `up` runs `-Syu --devel`, so AUR packages upgrade too,
and `-git` ones when their repository has new commits; without one,
`pacman -Syu`. Where upkg cannot build yet, `up builds` says so.

## 🔎 find, info, ls, files, owner

`find` lists the package named the term first, then the system's packages, then
the AUR's, each highest ranked first; `-i` (`--installed`) lists installed ones
only, `--origin` those from `official`, `community`, or `local`, and
`--outdated` those whose version is up to date (`none`), has an `update`, or is
`flagged`; several of either separated by commas. In human output the most
relevant come last, just above the prompt; `UPKG_SEARCH_ORDER=first` puts them
first.

`ls` lists every installed package, or those named, in name order, with its
version, repository, origin, size, rank, and description, and why it is
outdated. `-e` (`--explicit`) lists only the packages installed by name, `-u`
(`--upgradable`) only those with an update, `--origin` only those from
`official`, `community`, or `local` (`--origin community,local`), `--outdated`
only those whose version is up to date (`none`), has an `update`, or is
`flagged`, and `-s FIELD` sorts.

```sh
upkg ls -e -s size    # what you installed, the largest last
upkg ls -s -name      # Z to A
upkg ls --origin community   # on Arch, what came from the AUR
upkg ls --outdated flagged   # what the AUR flags out of date
```

Arch reads pacman's local database, and the repository from the index: a package
in none is `aur` when the AUR has it, else `local`. Void reads xbps's pkgdb,
Debian `dpkg-query` and `apt-mark showmanual`, Fedora `rpm -qa` and
`dnf repoquery --userinstalled`, and OpenBSD `pkg_info` and `pkg_info -m`, which
has no sizes.

`files` lists an installed package's files; `owner` the packages that own files,
or commands on `PATH` when a word has no slash.

## 🧹 clean, prune

`upkg clean` removes outdated downloaded packages; `-a` (`--all`) removes all of
them. On Arch it uses `paccache` from `pacman-contrib`, falling back to
`pacman -Sc`, and keeps the 3 newest versions of each package: `-k N` (`--keep`)
keeps N, and `-r` (`--removed`) removes only those of removed packages.
`upkg prune` (`autoremove`) removes the packages installed as dependencies that
nothing needs any more.

## 👀 Previews and totals

Before it changes anything, `add`, `rm`, `prune`, `up`, and `apply` print what
they would do, as `ls` prints packages, and ask once; then the package manager
does not ask again. The package managers' own dry runs give the list:
`pacman -Sp`, `xbps-install -n`, `apt-get -s`, `dnf --assumeno`, and
`pkg_add -n`; for `up`, `checkupdates` and the AUR's versions on Arch, and
`xbps-install -Mun` on Void, so that nothing is synced without upgrading. On
Arch, the AUR packages are listed themselves, and yay or paru, which build them,
still ask.

| Command | Arch                    | Void                | Debian                  | Fedora                      | OpenBSD                                   |
| ------- | ----------------------- | ------------------- | ----------------------- | --------------------------- | ----------------------------------------- |
| `rm`    | `pacman -Rsp`           | `xbps-remove -Rn`   | `apt-get -s remove`     | `dnf remove --assumeno`     | the names, and with `-C` their dependents |
| `prune` | `pacman -Rsp` orphans   | `xbps-remove -on`   | `apt-get -s autoremove` | `dnf autoremove --assumeno` | no preview                                |
| `up`    | `checkupdates`, the AUR | `xbps-install -Mun` | `apt-get -s upgrade`    | `dnf upgrade --assumeno`    | no preview                                |

Under each table, a Totals table sums it up: how many packages, what to
download, what is installed, and the net change from the versions replaced, or
what a removal frees. Packages built here, such as the AUR's, have no size until
built: they are counted under "No Size". `-s FIELD` (`--sort`) sorts these
tables; see [sorting](output.md#-sorting).

```text
$ upkg add kitty
NAME                     VERSION    REPO   SIZE       EXPLICIT  RANK  DESCRIPTION
kitty                    0.51.1-1   extra  81.93 MiB  yes       77    A modern, hackable, …
kitty-shell-integration  0.51.1-1   extra  93.23 KiB  no        77    Shell integration …
librsync                 1:2.3.4-2  extra  98.38 KiB  no        91    Library for calculating …
upkg: Proceed with installation? [Y/n]
```

## ✋ -y and -n

`-y` (`--yes`) answers every question yes, for scripts: it skips upkg's own
question, and lets the package managers answer theirs: pacman, yay, and paru
with `--noconfirm`; `xbps-install`, `xbps-remove`, `apt-get`, and `dnf` with
`-y`; `pkg_add` and `pkg_delete` with `-I`.

`-n` (`--dry-run`) prints the commands that would change the system instead of
running them, after the preview. The totals and the dry-run commands go to
stderr, so stdout stays the rows alone; in text and json output, so does what
the package managers print. A dry run of `add` also names the packages installed
already, which the package manager skips.

## 🔧 config

`upkg config` prints every setting, its value, and where it comes from;
`config get`, `config defaults`, `config current`, and `config edit` print
values, write out a `config.toml`, and edit yours. See
[configuration](configuration.md#-upkg-config).

## ✂️ Short names and help

The commands' long or old names work too: `add` (`install`), `rm` (`remove`),
`up` (`upgrade`), `find` (`search`), `ls` (`list`, `versions`), `prune`
(`autoremove`). A misspelled command gets a suggestion. Options may come before
or after the command, and every option has a long name, such as `--dry-run`.
`upkg -h` lists the commands; `upkg help COMMAND`, or `upkg COMMAND -h`, prints
a command's usage, options, and examples.

## ⌨️ Completion

The install script adds completion for zsh, bash, fish, and OpenBSD's ksh. upkg
completes itself in zsh, bash, and fish (`upkg completion zsh`, `bash`, or
`fish`, generated by [cobra](https://cobra.dev)): every command and option, the
values of `-o`, `-c`, `-s`, and `-k`, your `packages.map` ids, and the system's
package names, from the [index](index.md), so completing a word takes a few
thousandths of a second; the installable ones for `add`, `info`, and `find`,
with the AUR's on Arch, and the installed ones for `rm`, `files`, and `ls`.
OpenBSD's ksh completes from lists read when its file is loaded: add
`. /usr/local/share/upkg/upkg.ksh` to `~/.kshrc`.
