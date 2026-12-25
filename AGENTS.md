# 🤖 AGENTS.md

How upkg is designed, and why, for anyone changing it, human or agent. The
user-facing docs are in [`docs/`](docs/); the layout and checks are in
[development](docs/development.md).

## 🧭 Principles

- **One small, orthogonal command line.** Every command works the same on Arch
  (with the AUR), Void, Debian, Fedora, and OpenBSD. Short flags all have long
  forms; `-h` is help, so `-H` is "this host".
- **Nothing to maintain upstream.** upkg ships no package database, groups, or
  curated files: what the user declares lives in their own plain files, and what
  upkg needs to know comes from the package manager, Repology, and the
  popularity sources.
- **Plain, readable files the user owns**, safe in public dotfiles: read, never
  run; sorted, so diffs stay small.
- **Detect, don't configure.** What the machine can tell (system, host, the
  terminal, the Debian release) is found on it; settings are overrides.
- **Clean over compatible.** upkg has one user; renames and removals don't keep
  aliases or migrations. Mark them `feat!` with a `BREAKING CHANGE`.

## 🗂️ Declaring packages

- **`upkg apply`** makes this host's packages what its lists declare, and a
  second run changes nothing. It manages the local machine only: several hosts
  share lists in dotfiles, and stead runs `upkg apply` on each.
- **Packages only**: files, services, and dotfiles are stead's.
- **Extras are drift**: reported, removed only with `--prune`.
- **Lists are plain text**, not TOML, so long lists stay easy to edit:
  `hosts/HOST`, else `hosts/default` (one or the other, never merged), and
  `lists/NAME`. A line is `NAME`, `~NAME` (as a dependency), `@LIST`, or
  `-NAME`. No groups: the user's lists are the grouping.
- **`packages.map`** makes one name mean the same package everywhere: a line per
  package, `ID[!] repology=P arch= aur= void= debian= fedora= openbsd=`, a value
  a name, `a,b`, or `-` for none; `!` pins. upkg fills it from Repology and this
  system, lazily (a system's field when a host of it needs it); the user settles
  what is ambiguous. Lines are found by id, then any package name, then a
  project only one line has, so renaming an id is safe.
- **Names that don't resolve** don't stop the rest: apply converges what it can
  and exits 3; `--strict` changes nothing then.
- **`add -H`/`-l LIST`, `rm -H`/`-l`/`--forget`, `apply --adopt`** keep the
  lists in step with what is installed by hand.

## 📇 The index

- One sorted, memory-mapped file, `/var/cache/upkg/index.tsv`, of what this
  system can install: the package manager's fields and popularity (pkgstats,
  popcon, the AUR). Built locally by `upkg index sync`, kept fresh by a pacman
  hook and a daily timer or cron job, owned by `_upkg`.
- **Repology** is asked only for what neither `packages.map` nor this system
  knows, at its pace (a request a second), cached for a week, in the user's
  cache when the system's is not writable. This host's repository comes from
  `/etc/os-release`; other systems' names from the newest release each project
  is in, so no release is ever hard-coded.

## ⚙️ Configuration

- **Settings are TOML**: `/etc/upkg/config.toml`, then
  `~/.config/upkg/config.toml`, merged key by key (a table's entries each),
  under the environment, under command-line options. One table, `config.Keys`,
  gives each key's environment variable, type, brief note, and whether it is
  environment only, and `config.Sections` each table's title and explanation;
  `upkg config`, the type checks, and the docs follow it.
- **Environment only**: `system`, `host`, and `repology.repo` are the machine's,
  which a file shared by machines must not set; `lists` is for a run (tests,
  previews). A file that sets them gets a problem.
- **Problems name the file and line**, and skip the key; only a value the output
  cannot use stops the command, and `upkg config` still prints.
- **An empty value is set**: it hides the files and means the default.
- **`auto` is spelled out** where a setting has a detected default (`output`,
  `links`), so `upkg config` shows it and a file can undo a system's choice.

## 🎨 Output

- **Formats**: `human` (tables, colors, links), `text` (tab-separated), `json`,
  `auto`. stdout holds the rows alone; previews' totals, dry runs, and messages
  go to stderr in every format. Text and json never carry colors, icons, or
  anything that depends on the terminal.
- **Previews before changes**: add, rm, up, prune, and apply print what they
  would do, with totals, and ask once; `-n` prints the commands, `-y` answers
  yes. Sorting is `-s FIELD`, reversed with `-s -FIELD` (`-r` means recursive
  elsewhere).
- **Style is under `[style]`**: `color` (the depth), `theme` (with `dark` and
  `light` for `auto`), `[style.labels]`, and `[style.roles]` over the theme's,
  `[style.fields]` (a style is a table of `fg`, `bg`, and attributes, decoded
  into `color.Spec`) now; `[style.icons]` (`show`, `set`, and single icons), and
  `heatmap`.
- **Themes are TOML**: a `[palette]` of named colors and `[roles]`, the built-in
  ones of the terminal's 16 colors only, so they follow its palette; fields'
  defaults are written in roles (`bold accent`), so a theme changes them all. A
  theme extends another, else the built-in one of its background, so a theme of
  one role is whole. The built-in `dark` gives the colors upkg always had.
- **The background** comes from `COLORFGBG`, the console, else an OSC 11 query
  followed by DA1, which every terminal answers: no timeout for terminals that
  do not know OSC 11, and no late answer left in the shell's input.
- **Colors fit the terminal**: `internal/term` finds its depth from the
  environment; `internal/color` writes 24-bit and palette colors as the nearest
  the terminal shows, by OKLab distance. The 16 named colors stay the terminal's
  own, so they follow its theme.
- **Icons are measured, not guessed**: on a terminal, upkg asks it the columns
  it moves for each icon in use (CSI 6n, ended by DA1, in one exchange), and
  `output.Width` counts them so; how wide a font draws a glyph no terminal
  tells, so Nerd Font icons get a space after them (`style.icons.nerd`).
- **Detection caps preferences**: style settings are preferences, safe in a file
  shared by machines, and what the terminal cannot do caps them: no icons
  without UTF-8, no Nerd glyphs or emoji on the Linux console, colors
  downsampled to the terminal's depth, nothing when piped or for text and json.
  A theme is a choice, not a capability, so it is never overridden.
- **`origin` over `repository`**: `repository` is each system's own name, kept
  for scripts; `origin` (`official`, `community`, `local`) means the same on
  every system, so the default columns and icons use it. Each backend tells it
  in `pkgmgr.Origin`.
- **Heatmaps** color size, rank, and popularity by their rank among the table's
  different values, not by value, so outliers don't flatten the rest; a ramp
  from `heat-low` to `heat-high` mixed in OKLab, reversed where high is good.
  Foreground only, so zebra shading shows; a field the user styles keeps its
  style.
- **Icons go beside words, never instead**: every cell reads without its icon,
  and copying and grepping still work. Headers have icons beside their labels
  (`header.FIELD`). A cell may be an icon alone only where its column is in
  `style.icons.alone` (by default `action`, `installed`, `explicit`, `outdated`,
  `origin`, `rank`, and `worth`): there the icon is the cell; the header is its
  icon alone too. Where icons are capped, the words are back; text and json keep
  every word.

## ✍️ Conventions

- **Code reads like its neighbours**: comments in full sentences saying what and
  why, at the density around them; names spelled out.
- **Prose**: short, plain sentences; Markdown wrapped at 80 columns
  (`rumdl fmt`); relative links; GFM callouts for notes; emoji headings.
- **Docs move with the code**: `docs/`, the README, `upkg(1)`, `upkg-config(5)`,
  and `upkg-lists(5)` describe what the code does now.
- **Tests**: unit tests beside the code; golden tests in
  `cmd/upkg/testdata/golden`, run against stubs, fixture lists, and no network
  (`go test ./cmd/upkg -update` rewrites them; read the diff).
  `sh packaging/check.sh` runs everything CI does.
- **Trying a change**: `sh packaging/local.sh` builds and installs this system's
  package from the checkout.
- **Commits**: Conventional Commits, which release-please turns into releases;
  commit, merge, and push only when asked.
