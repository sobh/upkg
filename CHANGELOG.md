# Changelog

The notable changes of each release, written by
[release-please](https://github.com/googleapis/release-please) from the
Conventional Commits, and polished in its release pull request. Versions follow
[Semantic Versioning](https://semver.org/): before 1.0.0, a minor release may
change commands or the catalog format.

## [0.3.0](https://github.com/sobh/upkg/compare/v0.2.1...v0.3.0) (2026-12-19)


### Added

* **install:** reinstall with -f, building AUR packages again ([1eef7dd](https://github.com/sobh/upkg/commit/1eef7dd993e5a314f3a26199398ae7aef55050df))


### Fixed

* **update:** update AUR and -git packages with yay or paru on Arch ([1eef7dd](https://github.com/sobh/upkg/commit/1eef7dd993e5a314f3a26199398ae7aef55050df))

## [0.2.1](https://github.com/sobh/upkg/compare/v0.2.0...v0.2.1) (2026-12-19)


### Fixed

* **catalog:** report a stopped timer or a failed sync in schedule status ([9e5b892](https://github.com/sobh/upkg/commit/9e5b8926cd28eaddcc42d841949fab30b63287b1))

## [0.2.0](https://github.com/sobh/upkg/compare/v0.1.0...v0.2.0) (2026-12-19)


### Added

* **catalog:** add ripgrep ([d2a4cf6](https://github.com/sobh/upkg/commit/d2a4cf6b6c8ee85f58008beb56617297aeff0cc6))
* **catalog:** sync the catalog daily into a system-wide cache ([70e0f5c](https://github.com/sobh/upkg/commit/70e0f5c859081f5d313606b414617eb7cb2a26c8))
* **completion:** complete every command, option, and package name ([e6f5c35](https://github.com/sobh/upkg/commit/e6f5c35aff4af2e342a88aaac319eee901b1ac0c))
* **config:** read settings from /etc/upkg/config and ~/.config/upkg/config ([70e0f5c](https://github.com/sobh/upkg/commit/70e0f5c859081f5d313606b414617eb7cb2a26c8))
* **output:** uniform human, text, and json output ([70e0f5c](https://github.com/sobh/upkg/commit/70e0f5c859081f5d313606b414617eb7cb2a26c8))
* support paru as an AUR helper ([e6f5c35](https://github.com/sobh/upkg/commit/e6f5c35aff4af2e342a88aaac319eee901b1ac0c))


### Fixed

* **catalog:** give dnf real tabs and keep sizes in MiB ([70e0f5c](https://github.com/sobh/upkg/commit/70e0f5c859081f5d313606b414617eb7cb2a26c8))
* **catalog:** leave the gh note out of quiet syncs ([7562853](https://github.com/sobh/upkg/commit/75628537fbe27d167518214a171762f7f28f8d2e))
* **install:** make installed files readable under any umask ([a7c1ddd](https://github.com/sobh/upkg/commit/a7c1ddd3389ce09f5029270a497b011e2facb0d7))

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
