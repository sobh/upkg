# 🚀 Releasing

Releases come from
[release-please](https://github.com/googleapis/release-please) and the
[Conventional Commits](https://www.conventionalcommits.org/) on `main`. Back to
the [README](../README.md); see also [development](development.md).

1. 📝 Commit with Conventional Commits: `feat:` for new features, `fix:` for
   fixes. They become the changelog; `docs`, `ci`, `chore`, `refactor`, `style`,
   `test`, and `build` commits stay out of it. One commit can list more changes
   as more `feat:` or `fix:` headers in its body.
2. 🔄 On every push to `main`, release-please keeps a release pull request open,
   "chore: release upkg X.Y.Z", with the next version and the changelog. Before
   1.0.0, `feat` bumps the minor version and `fix` the patch.
3. ✏️ Edit `CHANGELOG.md` in that pull request to polish the notes.
4. ✅ Approve it when you want the release: auto-merge squashes it once CI
   passes. That tags `vX.Y.Z` and creates the GitHub release, and
   [`release.yaml`](../.github/workflows/release.yaml) builds the Arch, Void,
   Debian, and Fedora packages in their own containers and publishes:
   - every package, static binaries for Linux and OpenBSD on amd64 and arm64
     (`upkg-OS-ARCH`, which `install.sh` downloads where it cannot build), the
     Void template with its checksum, and the OpenBSD port with its `distinfo`
     and `PLIST`, attached to the GitHub release;
   - the AUR packages `upkg` and `upkg-git`, with the tarball's checksum;
   - a build on Fedora COPR.

release-please sets the version in `cmd/upkg/main.go`, the PKGBUILD, the Void
template, the RPM spec, and the OpenBSD Makefile, at their `x-release-please`
markers; the release workflow writes the Debian and Fedora changelog entries and
the OpenBSD `PLIST` at build time. Run by hand from the Actions tab, the release
workflow only builds. Publishing needs the `AUR_SSH_PRIVATE_KEY` and
`COPR_CONFIG` secrets, and optionally the `COPR_PROJECT` variable.

> [!NOTE]
> A GitHub App opens the release pull requests and turns auto-merge on for them,
> with the `BOT_APP_ID` variable and the `BOT_PRIVATE_KEY` secret: with
> `GITHUB_TOKEN`, CI would not run on those pull requests, nor the release
> workflow on their merge. A ruleset on `main` asks for pull requests with an
> approval and a passing `🔍 Check`, squash merges only, and no force pushes;
> the repository's admin bypasses it.
