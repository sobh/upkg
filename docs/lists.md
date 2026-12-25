# 🗂️ Declaring packages

`upkg apply` makes the machine it runs on have the packages its lists declare,
and nothing else it installed by name. Back to the [README](../README.md); see
also [commands](commands.md) and [configuration](configuration.md).

The lists are plain text in `UPKG_LISTS`, by default `~/.config/upkg` (under
`$XDG_CONFIG_HOME` when it is set):

```text
~/.config/upkg/
├── hosts/
│   ├── default     # a host without its own file
│   └── t430        # this host: hosts/HOST
├── lists/
│   ├── base
│   └── desktop
└── packages.map    # what each name is called on every system
```

`HOST` is `UPKG_HOST`, else the host's name without its domain.

## 📄 Lists

A host's file is `hosts/HOST`, else `hosts/default`. It and the files in
`lists/` hold a name a line:

| Line       | Means                                                           |
| ---------- | --------------------------------------------------------------- |
| `NAME`     | Install the package, by name                                    |
| `~NAME`    | Install it as a dependency, which `prune` removes once unneeded |
| `@LIST`    | Include `lists/LIST`, in place                                  |
| `-NAME`    | Drop the package, whatever included it                          |
| `# …`      | A comment, on its own line or after a name                      |

```text
# hosts/t430
@base
@desktop
gnucash
-tmux               # not on this one
~noto-fonts-emoji   # for the fonts that want it
```

Lists may include lists. Each package counts once; one declared both as `NAME`
and `~NAME` is wanted by name. upkg stops with the file and line for a list that
includes itself, an `@` of a list that is not there, or a line with two names.

A `NAME` is looked up as `upkg add` looks it up: see [names](#-packagesmap).

## ✅ apply

```sh
upkg apply -n          # the plan, changing nothing
upkg apply             # carry it out, after asking once
upkg apply --prune     # and remove what is not declared
```

apply prints a plan, a row per package with its action, then asks once:

| Action        | Means                                                            |
| ------------- | ---------------------------------------------------------------- |
| `install`     | Declared, not installed: install it                              |
| `install-dep` | Declared with `~`, not installed: install it as a dependency     |
| `mark`        | Declared, installed as a dependency: mark it explicit            |
| `mark-dep`    | Declared with `~`, installed explicitly: mark it a dependency    |
| `drift`       | Installed explicitly, not declared: reported                     |
| `remove`      | With `--prune`, drift that goes, with what only it needed        |
| `keep`        | With `--prune`, drift that something else needs: it stays        |
| `absent`      | `packages.map` says this system has none: skipped                |
| `ambiguous`   | Several packages here could be it: settle it in `packages.map`   |
| `unknown`     | No package here, nor a Repology project                          |

The totals count what it installs, removes, and the dependencies pulled in. A
second run changes nothing. When a name is `ambiguous` or `unknown`, apply does
the rest, names them, and exits with 3; `--strict` changes nothing then.
`-s FIELD` sorts the plan, as `ls -s` does; `-n` and `-y` work as for every
command.

`--adopt` goes the other way: it declares the drift, in this host's file with
`-H`, or in `lists/LIST` with `-l LIST`, and changes nothing else. AUR packages
are written to `packages.map` as such.

```sh
upkg apply --adopt -l dev     # declare what you installed by hand
upkg apply --adopt -H
```

`upkg add -H` and `add -l LIST` install and declare in one go, as `~NAME` with
`-d`; `upkg rm -H`, `rm -l LIST`, and `rm --forget` (every file) remove and take
the lines out. A host's file that `-H` makes starts as a copy of
`hosts/default`, which the host used until then. `-l` also takes a path under
the lists' directory, such as `hosts/hera`.

## 🧭 packages.map

One name in a list has to mean the same package on every system: `delta` is
Arch's `git-delta` and Void's `delta`. `packages.map` holds a line per package:

```text
# id[!]  repology=PROJECT  SYSTEM=PACKAGES …
delta    repology=git-delta arch=git-delta void=delta debian=git-delta fedora=git-delta openbsd=delta
code!    arch=code void=vscode debian=- fedora=- openbsd=-
yay      arch=- aur=yay void=- debian=- fedora=- openbsd=-
fonts    arch=noto-fonts,noto-fonts-emoji debian=fonts-noto,fonts-noto-color-emoji!
```

- The first word is the id, the name lists use.
- `repology=PROJECT` is its [Repology](index.md#-repology) project.
- `SYSTEM=` is one of `arch`, `aur`, `void`, `debian`, `fedora`, and `openbsd`,
  in that order: a package, several installed together separated by commas, or
  `-` for none there. A system left out is not resolved yet.
- `!` after the id pins the line, after a value that field: upkg never changes
  them.
- `#` starts a comment; the comments at the top stay first.

upkg writes it: `apply`, and `apply -n` too, adds the lines it lacks and fills
this system's field, from this system's package of that name or from Repology,
and keeps the lines sorted by id; `add`, `rm`, and the rest only read it. You
edit it only to settle what Repology cannot, to rename an id, or to pin a
choice. `apply --refresh` re-resolves every field that is not pinned.

A name is found by its id, else by any system's package name on a line, else by
a project only one line has; on a system with a package of exactly that name, a
project match does not count, so `linux` stays `linux`. Without a line, a name
is this system's package of that name, else an Arch package name or a Repology
project.

Of a project's packages on a system, upkg takes the one named like the Arch
package, else like the project, else the closest name that is not a library,
binding, development, documentation, or debug package. When the Arch package is
one part of a split project, such as `pipewire-alsa` of `pipewire`, only that
part's name will do. When it still cannot tell, the name is `ambiguous`.

> [!NOTE]
> Resolving sends the names to repology.org; `UPKG_REPOLOGY=off` never asks.
> Answers are cached for a week.
