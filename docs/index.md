# 📚 The package index

The package index is what upkg knows of every package this system can install:
the package manager's details, and popularity across systems. Back to the
[README](../README.md).

```sh
upkg index                  # its state
upkg index sync             # refresh the popularity tables, and build it
upkg index schedule on      # daily: a systemd timer, else a cron job
upkg index clean            # remove expired Repology answers
```

## 📄 index.tsv

`/var/cache/upkg/index.tsv` has a line for each package this system can install,
sorted by name, with what the package manager knows of it and the
[popularity fields](output.md#-popularity); on Arch, the AUR's packages too.
`find`, `info`, `ls`, and completion read it rather than asking the package
manager, which takes from a quarter of a second (pacman) to a second or two
(apt, dnf), and find a name by halving the file rather than reading it all:
completing a word takes a few thousandths of a second.

Its first line lists the package lists it was read from. While one of them is
newer, as after `pacman -Sy`, `xbps-install -S`, `apt update`, or dnf's refresh,
upkg asks the package manager instead, and keeps the popularity.

| System  | Index from                                             | Package lists                     | `find` reads it |
| ------- | ------------------------------------------------------ | --------------------------------- | --------------- |
| Arch    | `pacman -Si`, and the AUR's dump                       | `pacman.conf`, the sync databases | ✅              |
| Void    | `xbps-query -Rs ''`, and `-p` for each property        | the repodata files, `xbps.d`      | ✅              |
| Debian  | `apt-cache dumpavail`                                  | `/var/lib/apt/lists`, the sources | ❌ (long texts) |
| Fedora  | `dnf repoquery`, the newest of each, the system's arch | each repository's `repomd.xml`    | ✅              |
| OpenBSD | the names alone                                        | none                              | ❌              |

Debian's `apt-cache search` matches the long descriptions too, which the index
leaves out, so it is still asked.

## 🔄 Sync

`upkg index sync` refreshes the popularity tables that are due, pkgstats' and
popcon's weekly and the AUR's daily, about 18 MB, or with `-f` (`--force`) all
of them, then builds the index and removes the expired cache entries. One sync
runs at a time. On Arch, pacman's hook (`packaging/pacman/upkg-index.hook`)
builds the index again after every transaction, from the tables already there.

`upkg index schedule on` runs the sync daily, with the `upkg-sync.timer` systemd
timer, else a line in `_upkg`'s crontab; `off` turns it off. Scheduled syncs log
to the journal (`journalctl -u upkg-sync.service`) or to syslog, tagged
`upkg-sync`. `upkg index` alone prints the index's file, package count, build
time, whether it is current, this host's name and file of lists, and the
schedule.

> [!NOTE]
> The cache belongs to the `_upkg` user, which the packages and `install.sh -S`
> make. Everyone reads it; only `_upkg` writes, so downloads never run as root.
> upkg runs `index sync` and `index clean` through `doas -u _upkg` or
> `sudo -u _upkg` for you.

## 🗄️ The cache

| Path                  | Holds                                                         |
| --------------------- | ------------------------------------------------------------- |
| `index.tsv`           | The package index                                             |
| `sources/popularity/` | pkgstats', popcon's, and the AUR's tables                     |
| `repology/`           | Repology's answers, kept for a week                           |

`UPKG_CACHE` moves it. `upkg index clean` removes the expired Repology answers,
or with `-a` (`--all`) every one, and prints what is left; sync removes the
expired ones and what older versions of upkg kept.

## 🔎 Repology

[Repology](https://repology.org) tracks the packages of hundreds of repositories
and matches them up into projects, so it knows that Arch's `git-delta` is Void's
`delta`. upkg asks it for names that neither
[`packages.map`](lists.md#-packagesmap) nor this system knows.

upkg keeps Repology's terms: no more than one request a second, an identifying
`User-Agent`, and answers cached for a week, keeping only the names of the
systems upkg supports. Where it cannot write the system's cache, it keeps them
in `~/.cache/upkg`. This system's repository comes from `/etc/os-release`, such
as `debian_13` or `ubuntu_24_04`, else Debian's `debian_unstable` or Fedora's
`fedora_rawhide`; `UPKG_REPOLOGY_REPO` picks another. Another system's names,
for `packages.map`, come from the newest release each project is in, such as
`debian_14` or `fedora_45`, else the rolling repository, so no release needs
naming. `repology.enabled = false`, or `UPKG_REPOLOGY=off`, never asks.

> [!NOTE]
> Lookups send the package names you ask for to repology.org.
