# 🐹 Porting upkg to Go

upkg grew from a small POSIX shell script into about 4,300 lines with 86
embedded awk programs. Most of its recent bugs came from the shell and awk
themselves: one global namespace, text passed between pipes as tab-separated
fields, input-model traps such as `NR == FNR` with an empty file, and no Unicode
width. This note planned a port to Go that keeps upkg's behavior and makes it
maintainable; the port is done, and the shell version has left the tree.

> [!NOTE]
> During the port, `test/parity.sh` compared the two versions on the same
> commands. Its cases now live on as golden files in
> `cmd/upkg/testdata/golden/`, checked against the shell version when they were
> recorded; `go test ./cmd/upkg -update` records them again.

## 🎯 Goals

- The same command line: commands, short prefixes, options, exit codes, and
  output fields, so that the completions, the man page, and scripts keep
  working.
- The same files: the catalog's package files, groups, config files, and the
  cache in `/var/cache/upkg`, so that a Go upkg and a shell upkg can share a
  system during the switch.
- One static binary per system and architecture, with no runtime dependency
  beyond the package manager: HTTP, JSON, gzip, and tar come from Go's standard
  library, so curl, jq, and gawk are no longer needed.
- Code that is tested: parsers against recorded package manager output,
  renderers against golden output.

Not goals: new features during the port, or a different catalog format.

## 🧱 Layout

```text
cmd/upkg/            main: options, command dispatch, exit codes
internal/config/     config files and the environment
internal/output/     records and the human, text, and json renderers
internal/system/     system detection, and running commands as root
internal/pkgmgr/     one backend per package manager: arch (with the AUR),
                     void, debian, fedora, openbsd
internal/catalog/    package files, groups, name resolution
internal/repology/   Repology's API, rate limited and cached
internal/popularity/ pkgstats, popcon, the AUR's dump, and the index
internal/update/     catalog update: package managers, forges, and Repology
internal/cache/      the shared cache's files and who may write them
internal/ui/         formats, colors, labels, and messages
```

`catalog sync`, `schedule`, and `clean` live in `cmd/upkg/sync.go`.

Go's standard library, and two modules: `mattn/go-runewidth`, for the columns
text takes in a terminal, and `spf13/cobra`, which generates the shells'
completion and answers it. It is vendored in `vendor/`, so that every system's
package builds offline, with `-mod=vendor`. The module targets Go 1.24, which
Debian 13 and OpenBSD 7.8 ship.

## 📏 The behavior to keep

The shell version is the specification. Each of these must match it:

- `test/parity.sh`, which ran both on the same commands and compared stdout,
  stderr, and exit codes; each step added its commands. It was removed with the
  shell version, its cases kept as golden files.
- `packaging/check.sh`, run against the Go binary.
- The output of every query command in text and json, byte for byte, on Arch,
  Void, Debian, and Fedora, compared in the same containers the shell version is
  tested in.
- Human output, compared as text without colors and links.
- The dry run of every command that changes the system (`-n`).

## ↔️ Intended differences

Where the shell version is wrong or limited, the port does better, and the shell
version gets the same fix when it is cheap:

- `--help` prints the help, as `-h` does; the shell version rejects it.
- `-o json` needs no jq.
- The AUR's dump is read as JSON, a package a line, not matched with patterns.
- The popularity index is written in byte order; the shell version sorts it by
  the locale. Lookups go by name, so the order shows nowhere.
- An AUR url with quotes in it stays as the AUR has it; the shell version's
  `jq @tsv` turns it into `\`.
- `catalog sync` downloads with Go's HTTP client, so it needs no curl, and reads
  `file:` URLs for tests.
- Exit codes the shell version loses in pipelines: `version` of a package that
  is not installed, and `names` with two prefixes, exit 0 there; the port exits
  with the package manager's status, or 1.
- On Fedora, `version` of a package that is not installed prints rpm's message
  on stderr; the shell version prints it as a record.
- The catalog is listed in byte order, the same everywhere; the shell version
  lists it in the locale's order, which can put `gnu-diffutils` after `gnucash`.
- No external tools for upkg's own work: the shell version needs `dirname`,
  `sed`, `awk`, `sort`, `curl`, `jq`, and more on the `PATH`.

## 🪜 Order

1. ✅ Config files and the environment; the human, text, and json renderers.
2. ✅ System detection; `run` and `run_root`; the dry run; `-h` and `-V`;
   command prefixes.
3. ✅ The catalog: package files, ids, groups, `catalog show`, `search`, `ids`,
   `check`, `group`, `group list`, `group show`; name resolution without
   Repology. `group install` and `names` come with the package managers.
4. ✅ The package managers' backends: `install`, `remove`, `update`, `search`,
   `info`, `files`, `owner`, `version`, `prune`, `autoremove`, with parsers
   tested against recorded output.
5. ✅ Repology, rate limited and cached, in the cache's format.
6. ✅ Popularity: the sources, the index, ranks, links, and out-of-date
   versions.
7. ✅ `catalog update`, `rank`, `sync`, `schedule`, and `clean`.
8. ✅ Packaging: per-architecture builds in the release workflow, `install.sh`,
   and `packaging/local.sh`; then the shell version goes.

Each step landed with its tests.
