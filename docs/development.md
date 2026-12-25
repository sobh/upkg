# 🛠️ Development

How the code is laid out, how to try changes, and how to add a system. Back to
the [README](../README.md); releases are in [releasing](releasing.md).

## 🗺️ Layout

| Path                   | Holds                                                                  |
| ---------------------- | ---------------------------------------------------------------------- |
| `cmd/upkg/`            | The commands (cobra), and their golden tests                           |
| `internal/pkgmgr/`     | A backend per system: the `Backend` interface, and the parsers         |
| `internal/system/`     | Finding the system from its package manager                            |
| `internal/index/`      | The package index: building, and searching it                          |
| `internal/popularity/` | pkgstats', popcon's, and the AUR's tables                              |
| `internal/repology/`   | Repology's API, its cache, and choosing a project's package            |
| `internal/lists/`      | Reading and writing the hosts' files and lists                         |
| `internal/pkgmap/`     | Reading and writing `packages.map`                                     |
| `internal/output/`     | The human, text, and json formats                                      |
| `internal/config/`     | The settings and config files                                          |
| `internal/cache/`      | The cache's directory and its owner                                    |
| `internal/ui/`         | Setting the output up: format, colors, labels                          |
| `packaging/`           | A package for each system, and the checks                              |
| `completions/`         | OpenBSD ksh's completion                                               |

## 🔁 Installing from the checkout

`./install.sh` installs the checkout's files. `sh packaging/local.sh` builds
this system's package from the checkout, uncommitted changes included, and
installs it with the package manager, so you can try changes as users get them,
hooks and all:

```sh
sh packaging/local.sh        # build and install
sh packaging/local.sh -b     # build only, into dist/
sh packaging/local.sh -n     # print the version and the steps
```

It builds the way the release workflow does: `makepkg` on Arch, `xbps-create` on
Void, `dpkg-buildpackage` on Debian, and `rpmbuild` on Fedora. The version is
the last release's and the commits since it, such as `0.3.0.r1.g403f9a6`, plus
the build time when there are uncommitted changes, so each build upgrades the
last one. On Arch, it replaces `upkg-git`. On OpenBSD, use `./install.sh`.

## 🧪 Checks

`sh packaging/check.sh` runs every check: it builds `build/upkg`, runs `go vet`,
`gofmt`, and `go test`, then lints the scripts, completions, docs, man pages,
and workflows; checks the versions; and installs into a temporary directory.
`-f` fixes formatting first, and `-s` makes a missing tool a failure, as
[CI](../.github/workflows/ci.yaml) does on every push and pull request.

`go test` compares upkg's output, the dry runs on every system included, with
the golden files in `cmd/upkg/testdata/golden/`. After an intended change,
record them again and read the diff:

```sh
go test ./cmd/upkg -run TestGolden -update
```

## 📦 Packaging

Each package builds the binary with `go build ./cmd/upkg` and installs through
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
| `packaging/pacman/`                | pacman's hook, which builds the index (`upkg index update`)           |
| `packaging/local.sh`               | Builds and installs the package from the checkout                     |

A new installed file goes in `install.sh`, the RPM spec's `%files`, and
`packaging/openbsd/plist.sh`.

## ➕ Adding a system

1. Detect it in `internal/system`, and write its backend in `internal/pkgmgr`:
   the `Backend` interface, with parsers tested against recorded output.
2. Add it to `pkgmap.Systems`, and its Repology repository to `repology.Repo`.
3. Build its index in `internal/index`, and find its package lists for
   staleness.
4. Add it to the completions, the man pages, and these docs.
