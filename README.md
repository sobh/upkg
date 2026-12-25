# 📦 upkg: one package command, one package index

`upkg` is one Go program with the same package commands on every system it
supports, a package index that knows each package's details and popularity, and
plain-text lists that say what each of your machines should have.

| System                                   | Package manager           |
| ---------------------------------------- | ------------------------- |
| Arch Linux                               | pacman, yay or paru (AUR) |
| Void Linux                               | xbps                      |
| Debian and derivatives (Ubuntu, Mint, …) | apt                       |
| Fedora and relatives (RHEL, Rocky, …)    | dnf                       |
| OpenBSD                                  | pkg_add                   |

```sh
upkg add bat delta        # pacman -S bat git-delta; xbps-install bat delta
upkg find -i font mono    # search the installed packages
upkg ls -e -s size        # what you installed, the largest last
upkg up                   # sync and upgrade everything, the AUR's too
upkg apply                # make this host what its lists declare
```

## 🚀 Install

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

The script builds this system's package and installs it with the package
manager, so that the package makes the `_upkg` user and the cache. Without the
build tools, which it names, it builds `upkg` with Go, or downloads the
release's static binary, and installs it, the man pages, and the completions
under `/usr/local`, using `doas` or `sudo`. Pass options after `sh -s --`:

| Option       | Does                                                     |
| ------------ | -------------------------------------------------------- |
| `-F`         | Install the files even where it could build a package    |
| `-u`         | Install under `~/.local`, without root                   |
| `-b BINARY`  | Install a binary built before                            |
| `-p PREFIX`  | Install under another prefix                             |
| `-r REF`     | Pick a branch or tag                                     |
| `-d DESTDIR` | Install into a staging directory, for packaging          |
| `-S`         | Set the system up for the index sync                     |
| `-s`         | Install the systemd files, for packages                  |
| `-n`         | Print the steps only                                     |

> [!NOTE]
> With `-u`, add `~/.local/bin` to `PATH`, and for zsh
> `~/.local/share/zsh/site-functions` to `fpath` before `compinit`.

[stead](https://github.com/sobh/stead) installs upkg this way on new machines.

## 🧰 Commands

| Command                | Does                                                         |
| ---------------------- | ------------------------------------------------------------ |
| `add PACKAGE…`         | Install packages, on Arch from the AUR too                   |
| `rm PACKAGE…`          | Remove packages and the dependencies they alone needed       |
| `mark -d\|-e PACKAGE…` | Mark installed packages as dependencies or explicit          |
| `up [repos\|builds]`   | Sync the package lists and upgrade everything                |
| `find TERM…`           | Search the package lists                                     |
| `info PACKAGE…`        | Describe packages                                            |
| `ls [PACKAGE…]`        | List installed packages                                      |
| `files PACKAGE…`       | List the files of installed packages                         |
| `owner FILE…`          | List the packages that own files or commands                 |
| `clean`                | Remove downloaded packages from the package cache            |
| `prune`                | Remove the packages nothing needs any more                   |
| `apply`                | Make this host's packages what its lists declare             |
| `index`                | Show the package index, or sync, schedule, or clean it       |
| `config [COMMAND]`     | Print the settings, or get, write out, or edit them          |

Before it changes anything, upkg prints what it would install, remove, or
upgrade, with the totals, and asks once. `-n` prints the commands instead of
running them, `-y` answers yes, `-o` picks human, text, or json output (by
default human on a terminal), and `-c` the columns. `upkg COMMAND -h` prints a
command's options and examples, and `man upkg` everything.

## 🗂️ Lists

`upkg apply` installs what this host's lists declare and reports, or with
`--prune` removes, what you installed that they do not:

```text
# ~/.config/upkg/hosts/t430
@base               # include lists/base
@desktop
gnucash
-tmux               # not on this one
~noto-fonts-emoji   # as a dependency
```

`upkg add -H htop` installs and declares in one go. `packages.map` says what
each name is called on every system, and upkg fills it from Repology.

## 📚 Docs

| Page                                     | For                                                   |
| ---------------------------------------- | ----------------------------------------------------- |
| [Commands](docs/commands.md)             | What each command runs on each system, and previews   |
| [Declaring packages](docs/lists.md)      | Lists, `apply`, and `packages.map`                    |
| [Output](docs/output.md)                 | Formats, fields, popularity, sorting, and colors      |
| [Configuration](docs/configuration.md)   | Config files and every setting                        |
| [The package index](docs/index.md)       | The index, its sync, the cache, and Repology          |
| [Development](docs/development.md)       | The layout, checks, packaging, and adding a system    |
| [Releasing](docs/releasing.md)           | release-please and what a release publishes           |

The man pages: `upkg(1)`, `upkg-config(5)`, and `upkg-lists(5)`.

## 📜 License

upkg is free software under the GNU General Public License, version 3 or later;
see [`LICENSE`](LICENSE).
