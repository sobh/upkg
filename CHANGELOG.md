# Changelog

The notable changes of each release, written by
[release-please](https://github.com/googleapis/release-please) from the
Conventional Commits, and polished in its release pull request. Versions follow
[Semantic Versioning](https://semver.org/): before 1.0.0, a minor release may
change commands or the catalog format.

## [0.4.0](https://github.com/sobh/upkg/compare/v0.3.0...v0.4.0) (2026-12-26)


### ⚠ BREAKING CHANGES

* the built-in themes' palette names, shade, plum, teal, amber, forest, and crimson, are gone; and rows are shaded with the terminal's bright black or white, not color236 or color254.
* a style written as words, such as "bold red", or as an SGR code, such as "1;36", is a problem; write { fg = "red", bold = true }. "" for no style is {}.
* repository.aur and repository.local are origin.community and origin.local; style.icons.alone and the default columns have origin where they had repository.
* style.icons.set defaults to emoji; the outdated icon key is outdated.flagged; header.FIELD goes beside the label, alone only in style.icons.alone's columns; Totals keys are totals.
* style.icons.set no longer takes off, UPKG_ICONS takes auto or off, and the set is UPKG_ICON_SET.
* upkg config SETTING is upkg config get SETTING; [labels] is [style.labels]; repology.debian and repology.fedora (UPKG_DEBIAN_REPOLOGY, UPKG_FEDORA_REPOLOGY) are gone.
* ~/.config/upkg/config and /etc/upkg/config are no longer read; write config.toml. UPKG_COLORS and UPKG_LABELS are gone, UPKG_SEARCH_COLUMNS is UPKG_FIND_COLUMNS, and UPKG_SYSTEM, UPKG_HOST, UPKG_LISTS, and UPKG_REPOLOGY_REPO cannot be set in a file.
* UPKG_HEADER and UPKG_ZEBRA are gone; set header= and zebra= in UPKG_COLORS.
* group, index show, tags, ids, check, fill, and rank, UPKG_INDEX, UPKG_GROUPS, UPKG_SYNC_URL, UPKG_SHOW_COLUMNS, and UPKG_SYSTEM=aur are gone; so are the stars, loc, language, category, and rank_per_loc fields.
* catalog's commands are index's, catalog find is find, UPKG_CATALOG is UPKG_INDEX, and the cache's layout changed.
* dry runs print their commands to stderr, not stdout.
* autorm is prune, and prune is no longer clean; group packages -s SYSTEM is -S SYSTEM.
* in text and json output, info's size is in bytes, as ls's and the catalog's are.
* **catalog:** the catalog is TOML only: upkg no longer reads "field: value" package files, and earlier versions cannot read the catalog that catalog sync downloads. Your own package files in ~/.config/upkg/packages need converting to ID.toml. In text and json output, the catalog's size is in bytes.
* prefix abbreviations such as "ins" or "g i" are gone, and clean -u is clean -r.
* update is upgrade, version is versions, and group list is group packages; the old names are gone.
* **go:** packages are per architecture, and building upkg needs Go 1.24 or later; curl, jq, and awk are no longer needed.

### Added

* -y lets the package managers answer their own questions ([a76b20e](https://github.com/sobh/upkg/commit/a76b20ecdbbf5b368ef2fdef2300e823816645a0))
* 16-color themes, [style.roles], and NO_COLOR keeps attributes ([e23daf6](https://github.com/sobh/upkg/commit/e23daf64e7d9339b951982d75e320c2deff5a008))
* a dry run of add names the packages installed already ([3306b6f](https://github.com/sobh/upkg/commit/3306b6fcbe0c3feda1c52bd16362cb7780f93adb))
* add -d installs as dependencies; mark changes the install reason ([49bc350](https://github.com/sobh/upkg/commit/49bc3508829bf5c5941c03cb70ece8572442b141))
* **add:** show what will be installed, and ask ([d402828](https://github.com/sobh/upkg/commit/d4028288b4d562f7f7c4a549e2e854412d9e85a4))
* **apply:** declare packages from add, rm, and apply; ~ for dependencies ([aa10b8d](https://github.com/sobh/upkg/commit/aa10b8d5fc2cbcd105c6ac29d08c519728a48a7f))
* **apply:** make this host's packages what its lists declare ([b60fa68](https://github.com/sobh/upkg/commit/b60fa6867dd9a618014efe6aa90bf544699e7054))
* **catalog:** list the tags; check that tags are one word ([1c1b5b0](https://github.com/sobh/upkg/commit/1c1b5b0cb29728195be2d20967001bf67d27c0fc))
* **catalog:** package files in TOML, with typed values ([b498163](https://github.com/sobh/upkg/commit/b498163bb40181ee63ec92cd2a8bc17923a241e3))
* **catalog:** rank packages by popularity across systems ([2c970e6](https://github.com/sobh/upkg/commit/2c970e629dbd52d0f7c734319ba3277d1286e39b))
* **catalog:** show git host stars, and Debian popcon's votes and popularity ([ce58e1d](https://github.com/sobh/upkg/commit/ce58e1db860005da3889c2f389eeaa2702cad1e7))
* complete zsh, bash, and fish with cobra ([be1eb8a](https://github.com/sobh/upkg/commit/be1eb8ad72bc86a9f4fa48dc4af4873849859016))
* **completion:** complete the old command names ([cee8b0a](https://github.com/sobh/upkg/commit/cee8b0a074e774f329ba8941cd8f06f9a2da4c9f))
* config get, defaults, current, and edit; Repology picks releases ([3a1f5fe](https://github.com/sobh/upkg/commit/3a1f5fe448b1e471d66e4c425a51625e4b0604dc))
* emoji icons by default, colored, alone in their columns ([5e8e6f1](https://github.com/sobh/upkg/commit/5e8e6f10eeb3a4eaa6257d5a5a385cceaf8665c5))
* **go:** catalog update, rank, sync, schedule, and clean ([cbb619a](https://github.com/sobh/upkg/commit/cbb619ab5f6dfab82b9e99cf3fd3e3133e450fd4))
* **go:** detect the system, run commands, and dispatch them ([0eeccf3](https://github.com/sobh/upkg/commit/0eeccf32f1e41206e5c0f5b85ea613dab6e364ca))
* **go:** index popularity, links, and out-of-date versions ([0071312](https://github.com/sobh/upkg/commit/0071312c0e0d1e70326246ae6c382e96b9e000c0))
* **go:** read the catalog and groups, and compare with the shell version ([766b601](https://github.com/sobh/upkg/commit/766b6014f12e338548e983501a2191b0f1021874))
* **go:** replace the shell version with the Go port ([1909be9](https://github.com/sobh/upkg/commit/1909be930c35230c0256302131a9f68599fa79ae))
* **go:** resolve names through Repology ([14aaa41](https://github.com/sobh/upkg/commit/14aaa41d10c3fbb4c3b4b0414ffaadc4b4c1c68e))
* **go:** run Arch's package manager and the AUR ([e7c5e60](https://github.com/sobh/upkg/commit/e7c5e609cb0980346f0f47eef1cf4c5e9f00d915))
* **go:** run Void's, Debian's, Fedora's, and OpenBSD's package managers ([a071cac](https://github.com/sobh/upkg/commit/a071cac489fdb0d3721788ec2fc9c6eeb896052c))
* **go:** start the Go port with config and output ([3b3300c](https://github.com/sobh/upkg/commit/3b3300ce65dca87e057f98c5ef102c907f844f20))
* header icons, a column's header as its icon alone ([33d64bd](https://github.com/sobh/upkg/commit/33d64bd03e2f49781a537956a982980ef5053c7d))
* heatmaps for size, rank, and popularity ([316858f](https://github.com/sobh/upkg/commit/316858f52f76f60652ed39192051f9464f7be69c))
* icons beside the words, as the terminal can show them ([e18060e](https://github.com/sobh/upkg/commit/e18060efb6cd6f0eb3f0e00cdfd3efc1dd946ddb))
* **info:** describe the AUR's packages, and take installed AUR packages in files, version, and remove ([8efa639](https://github.com/sobh/upkg/commit/8efa639bea70a01291d5b2299e6522d7e676a2ad))
* **install:** build and install this system's package by default ([edf238e](https://github.com/sobh/upkg/commit/edf238e74c9141d752fe59826e25c135d1410a96))
* **ls:** list as find does, by name or by a field, and only explicit packages ([cac314a](https://github.com/sobh/upkg/commit/cac314a10ebeef1fd41c0c79741ef95f121012c0))
* no groups, no package files; names come from packages.map ([cc2a6b7](https://github.com/sobh/upkg/commit/cc2a6b7d46d8288fc4637c0f617bd081566828ea))
* one package index for every system; retire the catalog ([f5b3219](https://github.com/sobh/upkg/commit/f5b32196b1eee65f62f5b4d743227e8cec6c2419))
* origin, where a package comes from on any system ([cb5348c](https://github.com/sobh/upkg/commit/cb5348cead302d1eec67e6f909256b297d14e273))
* **output:** link versions to their source and repositories to the package's page ([dab0fbf](https://github.com/sobh/upkg/commit/dab0fbf105dde2b76951b834ff3df109521d90ec))
* **output:** mark out-of-date versions red ([dab0fbf](https://github.com/sobh/upkg/commit/dab0fbf105dde2b76951b834ff3df109521d90ec))
* **output:** pick columns with -c, UPKG_SEARCH_COLUMNS, and UPKG_SHOW_COLUMNS ([dab0fbf](https://github.com/sobh/upkg/commit/dab0fbf105dde2b76951b834ff3df109521d90ec))
* **output:** repeat a tall table's header at the bottom ([8292664](https://github.com/sobh/upkg/commit/8292664551b88e1cd569f2ae51c6a1b1331bfe6b))
* **output:** show the rank per 10,000 lines as RPL ([8292664](https://github.com/sobh/upkg/commit/8292664551b88e1cd569f2ae51c6a1b1331bfe6b))
* **output:** take homepages and sources from the index, built by sync ([84a8600](https://github.com/sobh/upkg/commit/84a86001e5096dcc2448f1082ec46b2ba8885fac))
* preview rm, prune, and up; up repos|builds; size totals ([c37a6ee](https://github.com/sobh/upkg/commit/c37a6ee3fc99834239277921895c51ccf6a30621))
* prune for autorm; group packages -S; UPKG_SYSTEM=aur ([25eb9bd](https://github.com/sobh/upkg/commit/25eb9bd87a91335461a51213a69a0635fbad518b))
* rename update, version, and group list; read pacman's snapshot ([f70a721](https://github.com/sobh/upkg/commit/f70a721b0975307f242a6afafdf7b56b4e15ea94))
* **rm:** -C removes the dependents too; a blocked removal names them ([e9fc926](https://github.com/sobh/upkg/commit/e9fc926f12d05ffb1c01cff757ff927cd4b83a7d))
* **search:** include the AUR's packages on Arch ([8efa639](https://github.com/sobh/upkg/commit/8efa639bea70a01291d5b2299e6522d7e676a2ad))
* **search:** list only installed packages with -i ([dab0fbf](https://github.com/sobh/upkg/commit/dab0fbf105dde2b76951b834ff3df109521d90ec))
* **search:** list the most relevant last, above the prompt, or first with UPKG_SEARCH_ORDER ([8292664](https://github.com/sobh/upkg/commit/8292664551b88e1cd569f2ae51c6a1b1331bfe6b))
* **search:** popularity from every system, out-of-date versions, and chosen columns ([dab0fbf](https://github.com/sobh/upkg/commit/dab0fbf105dde2b76951b834ff3df109521d90ec))
* **search:** put the package named first, then the most popular, on Arch ([3b05089](https://github.com/sobh/upkg/commit/3b050892ea8882ed5b3d291b6ea7b2724526f2be))
* settings in config.toml ([d6262be](https://github.com/sobh/upkg/commit/d6262bec76e251b7120e9a68ec124f406868cd43))
* short command names, per-command help, on a cobra command tree ([c84737d](https://github.com/sobh/upkg/commit/c84737d8985bb40ddf57e576a57225adadbb9f9c))
* style.icons.show apart from the set ([d3a9052](https://github.com/sobh/upkg/commit/d3a90526056172cd0a10d1ab0c955d71dcfdeb43))
* styles are tables only ([ddf3d1a](https://github.com/sobh/upkg/commit/ddf3d1aaa988775279bccc09ce98036942c72afa))
* styles as tables or words, in the colors the terminal shows ([4b56ec0](https://github.com/sobh/upkg/commit/4b56ec0c9db8a4fc12f70ab16199d1bd87a0562d))
* the systems' logo icons in the terminal's 16 colors ([f97dea5](https://github.com/sobh/upkg/commit/f97dea5364d15d47c8deb62fc13598f136390ff8))
* themes, picked by the terminal's background ([5567972](https://github.com/sobh/upkg/commit/5567972b5cb7e28d97100992f28159ed3672cc81))
* upkg config prints the settings and where they come from ([fb26fc0](https://github.com/sobh/upkg/commit/fb26fc0a1eb33c61a67ef5ae7f15c0a872714b30))
* worth, filters, recipe sources, and measured icons ([cf94b32](https://github.com/sobh/upkg/commit/cf94b3293b4937092b7696756524e1ab6838a819))


### Fixed

* accept --help as -h in every script ([deacc10](https://github.com/sobh/upkg/commit/deacc1064a66255a2d87a15f1008af8b30462cbc))
* an installed AUR package's size, in info and find ([f7bcfa0](https://github.com/sobh/upkg/commit/f7bcfa0820ea4695940b34c05431abfc04b1e16a))
* **catalog:** add stars and ranks ([ac17aa0](https://github.com/sobh/upkg/commit/ac17aa05e4d3f9cd5b2a40fd3c2d1b361f1b7b17))
* **catalog:** download the popularity data again with sync -f ([84a8600](https://github.com/sobh/upkg/commit/84a86001e5096dcc2448f1082ec46b2ba8885fac))
* **catalog:** keep catalog update's changes whichever package comes last ([ce58e1d](https://github.com/sobh/upkg/commit/ce58e1db860005da3889c2f389eeaa2702cad1e7))
* **catalog:** keep the cached name lists readable by everyone ([f9a0347](https://github.com/sobh/upkg/commit/f9a0347c220e854dfa5202470bd62a90243e387b))
* **completion:** complete package names after search ([2ed4ed5](https://github.com/sobh/upkg/commit/2ed4ed54c423808cf5239ea2c4cea0a0875b3ada))
* exact sizes, in bytes, shown in the unit that fits ([4b9d20b](https://github.com/sobh/upkg/commit/4b9d20b5ec51d3885898b57789124842818209c6))
* **install:** ask the system and the AUR before Repology, and say when asking Repology ([403f9a6](https://github.com/sobh/upkg/commit/403f9a6318b9594e12215ac6e1b52a977dbe19b5))
* **output:** align wide characters, such as CJK, in tables and boxes ([8292664](https://github.com/sobh/upkg/commit/8292664551b88e1cd569f2ae51c6a1b1331bfe6b))
* **output:** link every row of a long search ([c2074e4](https://github.com/sobh/upkg/commit/c2074e472a5830d06effdd619f78f1472a7416e4))
* safer catalog writes and syncs; port the shell version's fixes ([734412c](https://github.com/sobh/upkg/commit/734412c9a1192926d7147a66eca02f591ff7fbcb))
* **search:** build the popularity index on every sync, list repository packages first, and size columns by what they show ([8292664](https://github.com/sobh/upkg/commit/8292664551b88e1cd569f2ae51c6a1b1331bfe6b))
* **sync:** download the popularity sources weekly, not daily ([0949d77](https://github.com/sobh/upkg/commit/0949d7768f16c509f8ed9c0d66a155195a83608f))
* **test:** leave the version out of the golden files ([3c4d786](https://github.com/sobh/upkg/commit/3c4d786476a6887541dd90565b4ca5f43198d337))


### Performance

* complete package names from local files, by prefix ([9248f7d](https://github.com/sobh/upkg/commit/9248f7ddba77677a316a2b563c31c2929864ad68))
* read only the index lines and updates a command needs ([1786c15](https://github.com/sobh/upkg/commit/1786c151e34b3f1a97f11c8a34617f946a79c0ca))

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
