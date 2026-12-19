# 📦 upkg: one package command, one package catalog

`upkg` is a POSIX shell script with the same package commands on every system it
supports. Its catalog maps each package to its name on every system, with
details such as its description, category, tags, url, repository, language,
license, size, and lines of code. Groups are lists of catalog ids you install
together, so one list sets up the same software everywhere.

| System                                   | Package manager           | Catalog field |
| ---------------------------------------- | ------------------------- | ------------- |
| Arch Linux                               | pacman, yay or paru (AUR) | `arch`, `aur` |
| Void Linux                               | xbps                      | `void`        |
| Debian and derivatives (Ubuntu, Mint, …) | apt                       | `debian`      |
| Fedora and relatives (RHEL, Rocky, …)    | dnf                       | `fedora`      |
| OpenBSD                                  | pkg_add                   | `openbsd`     |

`upkg` finds the system from its package manager; set `UPKG_SYSTEM` to act for
another, for example to list another system's names.

## 🚀 Install

From your system's packages:

| System                 | Install                                                                                   |
| ---------------------- | ----------------------------------------------------------------------------------------- |
| Arch Linux             | From the AUR: `yay -S upkg` or `paru -S upkg`, or `upkg-git` for the development version  |
| Fedora and relatives   | `dnf copr enable msobh/upkg && dnf install upkg`                                          |
| Debian and derivatives | `apt install ./upkg_VERSION_all.deb`, from the latest release                             |
| Void Linux             | `xbps-rindex -a upkg-*.xbps && xbps-install --repository=. upkg`, from the latest release |
| OpenBSD                | The port in the latest release: `upkg-VERSION-openbsd-port.tar.gz`                        |

The packages are on the [releases page](https://github.com/sobh/upkg/releases).
Or with the install script, on any of them:

```sh
curl -fsSL https://raw.githubusercontent.com/sobh/upkg/main/install.sh | sh
```

The script downloads the repository's tarball and installs `upkg`, the catalog,
the man page, and zsh, bash, and fish completions under `/usr/local`, using
`doas` or `sudo`. Pass options after `sh -s --`: `-u` installs under `~/.local`
without root, `-p PREFIX` picks another prefix, `-r REF` a branch or tag,
`-d DESTDIR` installs into a staging directory for packaging, and `-n` prints
the steps only.

```sh
curl -fsSL https://raw.githubusercontent.com/sobh/upkg/main/install.sh | sh -s -- -u
```

From a checkout, `./install.sh` installs that checkout's files.
[stead](https://github.com/sobh/stead) installs upkg this way on new machines.

> [!NOTE]
> With `-u`, add `~/.local/bin` to `PATH`, and for zsh
> `~/.local/share/zsh/site-functions` to `fpath` before `compinit`.

## 🧰 Package commands

A package is a catalog id, used under its name on this system:
`upkg install delta` runs `pacman -S git-delta` on Arch and `xbps-install delta`
on Void. Other names are looked up on [Repology](#-repology), which tracks the
packages of every system, so you can use the short names you know:
`upkg install fd` runs `pacman -S fd` on Arch and `apt-get install fd-find` on
Debian. A name Repology does not know is passed on as it is.

| Command                 | Arch                  | Void               | Debian                        | Fedora                  | OpenBSD           |
| ----------------------- | --------------------- | ------------------ | ----------------------------- | ----------------------- | ----------------- |
| `upkg install PACKAGE…` | `pacman -S --needed`  | `xbps-install -S`  | `apt-get install`             | `dnf install`           | `pkg_add`         |
| `upkg remove PACKAGE…`  | `pacman -Rsn`         | `xbps-remove -R`   | `apt-get remove --autoremove` | `dnf remove`            | `pkg_delete -a`   |
| `upkg update`           | `pacman -Syu`         | `xbps-install -Su` | `apt-get update`, `upgrade`   | `dnf upgrade --refresh` | `pkg_add -u`      |
| `upkg search TERM`      | `pacman -Ss`          | `xbps-query -Rs`   | `apt-cache search`            | `dnf search`            | `pkg_info -Q`     |
| `upkg info PACKAGE…`    | `pacman -Si`          | `xbps-query -R`    | `apt-cache show`              | `dnf info`              | `pkg_info`        |
| `upkg files PACKAGE…`   | `pacman -Ql`          | `xbps-query -f`    | `dpkg -L`                     | `rpm -ql`               | `pkg_info -L`     |
| `upkg owner FILE`       | `pacman -Qo`          | `xbps-query -o`    | `dpkg -S`                     | `rpm -qf`               | `pkg_info -E`     |
| `upkg version PACKAGE…` | `pacman -Q`           | `xbps-query -p`    | `dpkg-query -W`               | `rpm -q`                | `pkg_info -I`     |
| `upkg prune`            | `paccache -rk3`       | `xbps-remove -O`   | `apt-get autoclean`           | `dnf clean packages`    | `PKG_CACHE` files |
| `upkg autoremove`       | `pacman -Rns` orphans | `xbps-remove -o`   | `apt-get autoremove`          | `dnf autoremove`        | `pkg_delete -a`   |

`upkg prune` removes outdated downloaded packages; `-a` removes all of them. On
Arch it uses `paccache` from `pacman-contrib`, falling back to `pacman -Sc`, and
keeps the 3 newest versions of each package: `-k N` keeps N, and `-u` removes
only those of uninstalled packages. On OpenBSD, packages are kept only in
`PKG_CACHE`, when it is set. `upkg autoremove` removes the packages installed as
dependencies that nothing needs any more; on Arch, those `pacman -Qdtq` lists.

On Arch, catalog ids with only an AUR name are installed with yay or paru,
whichever is installed, yay first; set `UPKG_AUR_HELPER` to pick one. Commands
that change the system run through `doas` or `sudo`, unless you are root, and
`-n` prints them without running them:

```sh
upkg -n install neovim
```

### ✂️ Short commands

Any prefix that names only one command works: `upkg ins` for `install`,
`upkg inf` for `info`, `upkg g i desktop` for `group install desktop`,
`upkg c se font` for `catalog search font`. An ambiguous prefix, such as
`upkg i`, lists the commands it could mean.

## 🗂️ Groups

A group is a file in `~/.config/upkg/groups/` (under `$XDG_CONFIG_HOME` when
set) listing one catalog id per line; `#` starts a comment. Set `UPKG_GROUPS` to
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
| `upkg group install GROUP…`    | Installs the groups' packages                            |
| `upkg group list GROUP…`       | Prints their names for this system; `-s aur` for another |
| `upkg group show GROUP…`       | Prints their catalog details, aligned                    |

## 📚 Catalog

The catalog is the [`packages/`](packages/) directory: one file per package,
named after its id, with one `field: value` line per detail, in the
[recutils](https://www.gnu.org/software/recutils/) and deb822 style. `#` starts
a comment, a line starting with `+` continues the field above it, and a field
without a value is left out.

```text
# packages/delta
name: delta
description: Syntax-highlighting pager for git and diff output
category: dev
tags: dev pager
url: https://dandavison.github.io/delta/
repo: https://github.com/dandavison/delta
arch: git-delta
void: delta
openbsd: delta
```

| Field                                                | Holds                                                    |
| ---------------------------------------------------- | -------------------------------------------------------- |
| `arch`, `aur`, `void`, `debian`, `fedora`, `openbsd` | The package's name there; several separated by spaces    |
| `name`, `description`                                | Display name and a one-line description                  |
| `category`, `short`, `tags`, `ui`                    | Grouping: e.g. `dev`, `pager`, `dev, cli`, `cli`         |
| `groups`                                             | Groups the package suits, such as `base` or `desktop`    |
| `url`, `repo`                                        | Homepage and source repository                           |
| `language`, `license`, `size`, `loc`                 | Primary language, license, installed size, lines of code |
| `repology`                                           | The package's [Repology](#-repology) project             |

The file name is the id you type: lowercase letters, digits, and `+.-`. Your own
files in `~/.config/upkg/packages/` add to the shared catalog, and replace its
files with the same name:

```sh
printf 'arch: foo-bin\nvoid: foo\n' > ~/.config/upkg/packages/foo
upkg install foo
```

| Command                           | Does                                                                |
| --------------------------------- | ------------------------------------------------------------------- |
| `upkg catalog show [ID…]`         | Prints packages as aligned columns; all of them by default          |
| `upkg catalog search TERM`        | Prints the ids whose id, name, description, category, or tags match |
| `upkg catalog ids [PREFIX]`       | Prints every id, or those starting with PREFIX                      |
| `upkg catalog check`              | Checks for bad ids, unknown or repeated fields, malformed lines     |
| `upkg catalog update [DIRECTORY]` | Fills the details from this system; see below                       |
| `upkg catalog clean [-a]`         | Removes expired Repology answers from the cache; `-a` all of them   |

### 🔄 Updating the details

`upkg catalog update` refreshes `language`, `size`, and `loc` every time, and
fills the other details only when empty; `-f` overwrites them too. It rewrites
only the changed lines of a file, adding a new field in the order of the table
above, and keeps comments. It fetches up to 8 packages at once; `-j` changes
that.

| Column                         | Source                                                                         |
| ------------------------------ | ------------------------------------------------------------------------------ |
| `description`, `license`       | The package manager, else the repository                                       |
| `url`                          | The package manager; the repository's homepage when that is only the repo page |
| `repo`                         | `url` on a known forge, else a source URL in the package's build recipe        |
| `size`                         | Installed size from the package manager, such as `6.91 MiB`                    |
| `language`, `loc`              | The repository's primary language, and its bytes divided by 35                 |

It uses the system's own package manager, so it fills that system's packages;
OpenBSD is not supported. The build recipe is Arch's PKGBUILD, the AUR's, Void's
template, or Fedora's spec; Debian has none in a fixed place. A recipe can list
several repositories, such as helper scripts, so only one named like the
package, or like part of its name, is used.

| Forge                                                    | `repo` | Description | Homepage | Language | `loc` |
| -------------------------------------------------------- | ------ | ----------- | -------- | -------- | ----- |
| GitHub (needs `gh`, logged in)                           | ✅     | ✅          | ✅       | ✅       | ✅    |
| Codeberg                                                 | ✅     | ✅          | ✅       | ✅       | ✅    |
| GitLab: `gitlab.*`, `salsa.debian.org`, `invent.kde.org` | ✅     | ✅          | ❌       | ✅       | ❌    |
| SourceHut (`git.sr.ht`)                                  | ✅     | ❌          | ❌       | ❌       | ❌    |

> [!WARNING]
> A package name can belong to a different project than the one you meant,
> especially in the AUR. Review the changes with `upkg -n catalog update` first.

It also links each package to its Repology project, in the `repology` field, and
fills the system names a package lacks from that project, such as its `debian`
and `fedora` names.

### 🔎 Repology

[Repology](https://repology.org) tracks the packages of hundreds of repositories
and matches them up into projects, so it knows that Arch's `git-delta` is Void's
`delta` and Fedora's `git-delta`. upkg uses its API:

- For a name that is not a catalog id, `upkg` keeps it when this system has a
  package of that name. Otherwise it reads it as an Arch package name, such as
  `fd`, or a Repology project, such as `fd-find`, and installs this system's
  package of that project. Arch names are usually the upstream ones, so they
  serve as the common short names.
- `upkg catalog update` finds each package's project from one of its names, and
  fills the system names it lacks.

Of a project's packages on a system, upkg takes the one named like the Arch
package, else like the project, else the closest name that is not a library,
binding, development, documentation, or debug package. When the Arch package is
one part of a split project, such as `pipewire-alsa` of `pipewire`, only that
part's name will do, so a system without it gets none rather than a wrong one.

upkg keeps Repology's terms: no more than one request a second, an identifying
`User-Agent`, and answers cached for a week in `~/.cache/upkg/repology/`. Of a
project's packages, the cache keeps only those of the systems upkg supports, and
only their names, a tenth of Repology's answer or less. The repository for this
system comes from `/etc/os-release`, such as `debian_13` or `ubuntu_24_04`; set
`UPKG_REPOLOGY_REPO` to pick another. Set `UPKG_REPOLOGY=off` to never ask
Repology; lookups also need `curl` and `jq`.

`upkg catalog clean` removes the expired answers and the leftovers of
interrupted downloads, then prints the cache's size; `-a` removes every answer,
so the next lookups ask again.

> [!NOTE]
> Lookups send the package names you ask for to repology.org.

### 🤖 Weekly refresh

[`.github/workflows/catalog.yaml`](.github/workflows/catalog.yaml) runs
`upkg catalog update` every Monday, and on demand, in Arch, Void, Debian, and
Fedora containers, one after the other, then checks the catalog and opens a pull
request with the changes, as a `fix(catalog)` commit that the next patch release
includes. A system's names must be in the catalog for that system to add its
details.

## ⌨️ Completion and manual

The install script adds completion for zsh, bash, fish, and OpenBSD's ksh. In
zsh, bash, and fish it completes every command and option, the values of `-s`,
`-k`, and `-j`, group names, catalog ids (with their descriptions in zsh and
fish), and the system's own package names: the ones it can install for
`install`, `info`, and `search`, with the AUR's on Arch, and the installed ones
for `remove`, `files`, and `version`. `owner` completes commands and files.

The package names come from `upkg names [-i] PREFIX`. The installable ones are
cached for a day in `~/.cache/upkg/names/`, so completing is quick on every
system: from `pacman -Slq` and the AUR's package list, `xbps-query`,
`apt-cache pkgnames`, `dnf repoquery`, or the OpenBSD mirror's `index.txt`. The
installed ones are asked for each time.

OpenBSD's ksh completes from fixed lists, read when its file is loaded: add
`. /usr/local/share/upkg/upkg.ksh` to `~/.kshrc`. It completes commands,
subcommands, groups, catalog ids, and installed packages; load it again to
refresh them. `man upkg` covers every command; `upkg -h` prints a summary.

## 📦 Packaging and releases

[`packaging/`](packaging/) holds a package for each system; each installs
through `install.sh -p /usr -d STAGING`, so the files go to the same places:

| Path                               | Package                                                               |
| ---------------------------------- | --------------------------------------------------------------------- |
| `packaging/aur/upkg/`              | AUR `PKGBUILD` for releases                                           |
| `packaging/aur/upkg-git/`          | AUR `PKGBUILD` for the development version                            |
| `packaging/void/template`          | A void-packages template                                              |
| `packaging/debian/`                | Debian packaging: copy it to `debian/` and add a `changelog` to build |
| `packaging/fedora/upkg.spec`       | RPM spec, also built on COPR                                          |
| `packaging/openbsd/sysutils/upkg/` | OpenBSD port; `plist.sh` writes its `pkg/PLIST`                       |

### 🧪 Checks

`packaging/check.sh` runs every check: lint for the scripts, completions, docs,
man page, and workflows; the versions; the catalog; an install into a temporary
directory; and dry runs on every system. Run it before pushing; `-f` fixes
formatting first, and `-s` makes a missing tool a failure, as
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
4. ✅ Merge it when you want the release. That tags `vX.Y.Z` and creates the
   GitHub release, and
   [`.github/workflows/release.yaml`](.github/workflows/release.yaml) builds the
   Arch, Void, Debian, and Fedora packages in their own containers and
   publishes:
   - every package, the Void template with its checksum, and the OpenBSD port
     with its `distinfo` and `PLIST`, attached to the GitHub release;
   - the AUR packages `upkg` and `upkg-git`, with the tarball's checksum;
   - a build on Fedora COPR.

release-please sets the version in `upkg`, the PKGBUILD, the Void template, the
RPM spec, and the OpenBSD Makefile, at their `x-release-please` markers; the
release workflow writes the Debian and Fedora changelog entries and the OpenBSD
`PLIST` at build time. Run by hand from the Actions tab, the release workflow
only builds. Publishing needs the `AUR_SSH_PRIVATE_KEY` and `COPR_CONFIG`
secrets, and optionally the `COPR_PROJECT` variable.

## 📜 License

upkg is free software under the GNU General Public License, version 3 or later;
see [`LICENSE`](LICENSE).

## ➕ Adding a system

1. Detect it in `detect_system`, add it to `SYSTEMS`, and add its commands to
   `package_command`.
2. Add a field named after it to `FIELDS` in `upkg`, and the package's name
   there to each package file.
3. For `catalog update`, add `<system>_info` and `<system>_sources`, and a job
   to the workflow.
4. Add the field to the completions and the man page.
