#!/bin/sh
# {{SCRIPT}}
#
# Description:
#   Build this system's upkg package from the checkout, uncommitted changes
#   included, and install it with the package manager, as a release would:
#   the package's hooks make the _upkg user and the cache, and install the
#   systemd files where the package has them.
#
#   The version is the last release's, then the commits since it, such as
#   0.3.0.r1.g403f9a6 on Arch; uncommitted changes add the build time, so
#   that every build counts as newer. A release sorts after it, and replaces
#   it. Outside a git checkout, as in a downloaded tarball, the version is
#   upkg's own, and with UPKG_LOCAL_SNAPSHOT set, the build time too. The
#   packages go to dist/ in the checkout.
#
#   System   Builds with                       Installs with
#   arch     makepkg, the AUR PKGBUILD         pacman -U
#   void     install.sh and xbps-create        xbps-install, from dist/
#   debian   dpkg-buildpackage                 apt-get install
#   fedora   rpmbuild, the spec                dnf install
#
#   On OpenBSD, install from the checkout with install.sh instead. install.sh
#   runs this script when it can, and -t tells it whether it can.
#
# Usage:
#   {{SCRIPT}} [-h|--help] [-b] [-n] [-t]
#
# Options:
#   -b         Build only: leave the package in dist/
#   -h, --help Show this help message
#   -n         Dry run: print the version and the steps without running them
#   -t         Test only: succeed when this system can build the package,
#              else print what is missing
#
# Requirements:
#   POSIX sh, tar, gzip, and go 1.24 or later, and git in a checkout;
#   makepkg and fakeroot (not as root), xbps-create, dpkg-buildpackage with
#   debhelper, or rpmbuild with systemd-rpm-macros, and gcc on Debian and
#   Fedora; doas or sudo to install
#
# Exit codes:
#   0  Success or help displayed
#   1  Invalid usage
#   2  Unsupported system, a missing tool, or a failed step

# ==== Constants ===============================================================
ROOT=$(cd "$(dirname "$0")/.." && pwd)
DIST="$ROOT/dist"
SUMMARY="One package command and package catalog for several systems"
MAINTAINER="Mohamed Sobh <m@sobh.dev>"
HOMEPAGE=https://github.com/sobh/upkg

# ==== Functions ===============================================================
usage() {
	sed -n '2,/^$/s/^#[[:space:]]\{0,1\}//p' "$0" |
		sed "s/{{SCRIPT}}/$(basename "$0")/g"
}

info() { printf 'upkg local: %s\n' "$*"; }
error() { printf 'upkg local: error: %s\n' "$*" >&2; }

# Run a command; in a dry run, only print it.
run() {
	if [ "$dry_run" = true ]; then
		printf 'Dry run: %s\n' "$*"
		return 0
	fi
	"$@" || {
		error "Failed: $*"
		exit 2
	}
}

# Run a command as root, with doas or sudo unless this is root.
run_root() {
	if [ "$(id -u)" -eq 0 ]; then
		run "$@"
	elif command -v doas >/dev/null 2>&1; then
		run doas "$@"
	elif command -v sudo >/dev/null 2>&1; then
		run sudo "$@"
	else
		error "Installing needs root, and no doas or sudo found."
		exit 2
	fi
}

# Print what this system lacks to build the package, or nothing.
# $1: system
missing_tools() {
	case $1 in
	arch)
		tools="makepkg fakeroot"
		[ "$(id -u)" -eq 0 ] && echo "makepkg run as a user other than root"
		;;
	void) tools="xbps-create xbps-rindex" ;;
	# Debian's and Fedora's packages link upkg against libc, with cgo.
	debian) tools="dpkg-buildpackage dh gcc" ;;
	fedora)
		tools="rpmbuild gcc"
		rpm -q systemd-rpm-macros >/dev/null 2>&1 || echo systemd-rpm-macros
		;;
	esac
	# A checkout needs git, even when it is missing: without it, is_checkout
	# would take the checkout for a tarball.
	[ -e "$ROOT/.git" ] && tools="git $tools"
	for tool in tar gzip go $tools; do
		command -v "$tool" >/dev/null 2>&1 || echo "$tool"
	done
}

# Succeed in a git checkout, as opposed to a downloaded tarball.
is_checkout() {
	[ -e "$ROOT/.git" ] && command -v git >/dev/null 2>&1 &&
		git -C "$ROOT" rev-parse --git-dir >/dev/null 2>&1
}

# Print this system: arch, void, debian, or fedora.
detect_system() {
	if [ -n "${UPKG_SYSTEM-}" ]; then
		printf '%s\n' "$UPKG_SYSTEM"
	elif command -v pacman >/dev/null 2>&1; then
		echo arch
	elif command -v xbps-install >/dev/null 2>&1; then
		echo void
	elif command -v apt-get >/dev/null 2>&1; then
		echo debian
	elif command -v dnf >/dev/null 2>&1; then
		echo fedora
	else
		uname | tr '[:upper:]' '[:lower:]'
	fi
}

# Print the version in upkg's source, such as 0.3.0.
own_version() {
	sed -n 's/^var version = "\([0-9.]*\)".*/\1/p' "$ROOT/cmd/upkg/main.go"
}

# Write upkg's source with a version in a staged copy.
# $1: directory; $2: version
set_version() {
	sed "s/^var version = \"[^\"]*\"/var version = \"$2\"/" \
		"$ROOT/cmd/upkg/main.go" >"$1/cmd/upkg/main.go" || exit 2
}

# Set base (the last release, such as 0.3.0), count (commits since it), and
# commit (such as g403f9a6), and snapshot (a build time when the checkout
# has uncommitted changes, else empty).
read_version() {
	snapshot=""
	if ! is_checkout; then
		# A tarball: upkg's own version, and the build time for a branch's.
		base=$(own_version)
		count=""
		commit=""
		if [ -n "${UPKG_LOCAL_SNAPSHOT-}" ]; then
			snapshot=d$(date +%Y%m%d%H%M%S)
		fi
		return
	fi
	described=$(git -C "$ROOT" describe --tags --long --match 'v[0-9]*' \
		2>/dev/null)
	if [ -n "$described" ]; then
		# v0.3.0-1-g403f9a6: the tag, the count, and the commit.
		commit=${described##*-}
		rest=${described%-*}
		count=${rest##*-}
		base=${rest%-*}
		base=${base#v}
	else
		base=$(own_version)
		count=$(git -C "$ROOT" rev-list --count HEAD)
		commit=g$(git -C "$ROOT" rev-parse --short HEAD)
	fi
	if [ -n "$(git -C "$ROOT" status --porcelain)" ]; then
		snapshot=d$(date +%Y%m%d%H%M%S)
	fi
}

# Print the version in a system's form: pacman's and xbps's 0.3.0.r1.gSHA,
# Debian's 0.3.0+r1.gSHA, and RPM's 0.3.0^r1.gSHA, which sort after 0.3.0.
# $1: separator after the release: ., +, or ^
version_as() {
	if [ -z "$count" ]; then
		# A tarball: the release, or the release and the build time.
		printf '%s%s\n' "$base" "${snapshot:+$1$snapshot}"
		return
	fi
	printf '%s%sr%s.%s%s\n' "$base" "$1" "$count" "$commit" \
		"${snapshot:+.$snapshot}"
}

# Copy the checkout's files, tracked and new but not ignored, as they are on
# disk, into a directory, with the version in upkg's source.
# $1: directory; $2: version
stage_source() {
	mkdir -p "$1" || exit 2
	if ! is_checkout; then
		cp -R "$ROOT/." "$1" || exit 2
		rm -rf "$1/dist" "$1/build"
		set_version "$1" "$2"
		return
	fi
	# File names in this repository have no newlines.
	git -C "$ROOT" ls-files --cached --others --exclude-standard |
		while IFS= read -r file; do
			# Deleted but not yet committed.
			[ -e "$ROOT/$file" ] || continue
			mkdir -p "$1/$(dirname "$file")" &&
				cp -p "$ROOT/$file" "$1/$file" || exit 2
		done || exit 2
	set_version "$1" "$2"
}

# Make a tarball of a staged source, with its directory as the top one.
# $1: directory, under work; $2: tarball
make_tarball() {
	(cd "$(dirname "$1")" && tar -cf - "$(basename "$1")" | gzip >"$2") ||
		exit 2
}

# ---- Builds: each leaves the package in DIST and sets package to it -------
build_arch() {
	version=$(version_as .)
	source="$work/upkg-$version"
	stage_source "$source" "$version"
	make_tarball "$source" "$work/upkg-$version.tar.gz"
	# The release's PKGBUILD, at this version: makepkg finds the tarball
	# under the name it would download, and skips the download.
	sed "s/^pkgver=.*/pkgver=$version/" "$ROOT/packaging/aur/upkg/PKGBUILD" \
		>"$work/PKGBUILD" || exit 2
	(cd "$work" && PKGDEST="$DIST" makepkg -f --noconfirm) || {
		error "makepkg failed."
		exit 2
	}
	package="$DIST/upkg-$version-1-$(uname -m).pkg.tar.zst"
}

build_void() {
	version=$(version_as .)
	source="$work/upkg-$version"
	stage_source "$source" "$version"
	(cd "$source" && sh install.sh -p /usr -d "$work/stage" >/dev/null) || exit 2
	# Makes the _upkg user and its cache when installed.
	install -m 755 "$source/packaging/void/INSTALL" "$work/stage/INSTALL" ||
		exit 2
	machine=$(xbps-uhelper arch)
	(cd "$DIST" && xbps-create -q -A "$machine" -n "upkg-${version}_1" \
		-s "$SUMMARY" -l GPL-3.0-or-later -H "$HOMEPAGE" -m "$MAINTAINER" \
		"$work/stage") || exit 2
	package="$DIST/upkg-${version}_1.$machine.xbps"
	xbps-rindex -a "$package" >/dev/null || exit 2
}

build_debian() {
	version=$(version_as +)
	source="$work/upkg-$version"
	stage_source "$source" "$version"
	cp -R "$source/packaging/debian" "$source/debian" || exit 2
	chmod 755 "$source/debian/postinst"
	{
		printf 'upkg (%s) unstable; urgency=medium\n\n' "$version"
		printf '  * Local build from %s.\n\n' "$ROOT"
		printf ' -- %s  %s\n' "$MAINTAINER" "$(date -R)"
	} >"$source/debian/changelog"
	(cd "$source" && dpkg-buildpackage -us -uc -b) || {
		error "dpkg-buildpackage failed."
		exit 2
	}
	machine=$(dpkg --print-architecture)
	package="$DIST/upkg_${version}_$machine.deb"
	mv "$work/upkg_${version}_$machine.deb" "$package" || exit 2
}

build_fedora() {
	version=$(version_as ^)
	source="$work/upkg-$version"
	stage_source "$source" "$version"
	mkdir -p "$work/rpm/SOURCES" || exit 2
	make_tarball "$source" "$work/rpm/SOURCES/upkg-$version.tar.gz"
	{
		sed "s/^Version:.*/Version:        $version/" \
			"$ROOT/packaging/fedora/upkg.spec"
		printf '* %s %s - %s-1\n- Local build.\n' \
			"$(date '+%a %b %d %Y')" "$MAINTAINER" "$version"
	} >"$work/upkg.spec" || exit 2
	rpmbuild --define "_topdir $work/rpm" -bb "$work/upkg.spec" || {
		error "rpmbuild failed."
		exit 2
	}
	machine=$(rpm --eval '%{_arch}')
	package="$DIST/upkg-$version-1.$machine.rpm"
	for built in "$work"/rpm/RPMS/"$machine"/upkg-*.rpm; do
		mv "$built" "$package" || exit 2
	done
}

# ---- Installs ----------------------------------------------------------
# $1: system
install_package() {
	case $1 in
	# pacman asks before replacing upkg-git.
	arch) run_root pacman -U "$package" ;;
	# -f: install the version in dist/, even over the same or a newer one.
	void) run_root xbps-install -f --repository="$DIST" upkg ;;
	debian) run_root apt-get install "$package" ;;
	fedora) run_root dnf install "$package" ;;
	esac
}

# ==== Main ====================================================================
end_options=false
for arg; do
	shift
	if [ "$end_options" = false ]; then
		case $arg in
		--help) arg=-h ;;
		--) end_options=true ;;
		esac
	fi
	set -- "$@" "$arg"
done
build_only=false
dry_run=false
test_only=false
while getopts ':bhnt' opt; do
	case $opt in
	b) build_only=true ;;
	t) test_only=true ;;
	h)
		usage
		exit 0
		;;
	n) dry_run=true ;;
	*)
		printf 'Unknown option: -%s\n' "$OPTARG" >&2
		usage >&2
		exit 1
		;;
	esac
done
shift "$((OPTIND - 1))"
if [ "$#" -gt 0 ]; then
	printf 'Unexpected argument: %s\n' "$1" >&2
	usage >&2
	exit 1
fi

system=$(detect_system)
case $system in
arch | void | debian | fedora) ;;
openbsd)
	error "No local package on OpenBSD: run sh install.sh from the checkout."
	exit 2
	;;
*)
	error "Unsupported system: $system"
	exit 2
	;;
esac
missing=$(missing_tools "$system" | tr '\n' ',' | sed 's/,$//; s/,/, /g')
if [ -n "$missing" ]; then
	error "Missing to build the $system package: $missing"
	exit 2
fi
[ "$test_only" = true ] && exit 0
read_version
if [ -z "$snapshot" ]; then
	note=""
elif is_checkout; then
	note=", with uncommitted changes"
else
	note=", from a branch"
fi
info "Building upkg $(version_as .) for $system$note."
if [ "$dry_run" = true ]; then
	printf 'Dry run: build_%s into %s\n' "$system" "$DIST"
	[ "$build_only" = true ] || printf 'Dry run: install the package\n'
	exit 0
fi

# Built as this user: makepkg refuses root.
umask 022
work=$(mktemp -d) || exit 2
trap 'rm -rf "$work"' EXIT
trap 'exit 2' HUP INT TERM
mkdir -p "$DIST" || exit 2
"build_$system"
info "Built $package."
[ "$build_only" = true ] && exit 0
install_package "$system"
info "Installed $(basename "$package")."
