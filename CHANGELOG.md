# Changelog

The notable changes of each release, written by
[release-please](https://github.com/googleapis/release-please) from the
Conventional Commits, and polished in its release pull request. Versions follow
[Semantic Versioning](https://semver.org/): before 1.0.0, a minor release may
change commands or the catalog format.

## [0.1.0] - 2026-12-19

### Added

- One package command for Arch Linux (with the AUR), Void Linux, Debian and its
  derivatives, Fedora and its relatives, and OpenBSD: `install`, `remove`,
  `update`, `search`, `info`, `files`, `owner`, `version`, `prune`, and
  `autoremove`, with short command prefixes and a dry run.
- A catalog of package files, one per package, mapping each package to its name
  on every system, with its description, category, tags, url, repository,
  language, license, size, and lines of code; `upkg catalog` to show, search,
  check, update, and clean it.
- Groups: lists of catalog ids to install together.
- Repology lookups for names that are not catalog ids.
- A weekly workflow that refreshes the catalog's details.
- An install script, a man page, zsh, bash, and fish completions, and packages
  for the AUR, Fedora COPR, Debian, Void Linux, and OpenBSD.

[0.1.0]: https://github.com/sobh/upkg/releases/tag/v0.1.0
