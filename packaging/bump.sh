#!/bin/sh
# {{SCRIPT}}
#
# Description:
#   Set upkg's version in every file that holds it: upkg itself, the AUR
#   PKGBUILD, the Void template, the Debian and Fedora changelogs and spec,
#   and the OpenBSD port. Package revisions go back to 1. With -c, only check
#   that the files agree, and with the tag when one is given.
#
# Usage:
#   {{SCRIPT}} [-h] VERSION
#   {{SCRIPT}} [-h] -c [TAG]
#
# Arguments:
#   VERSION  The new version, such as 0.2.0
#   TAG      A release tag the files must match, such as v0.2.0
#
# Options:
#   -c  Check the versions instead of setting them
#   -h  Show this help message
#
# Exit codes:
#   0  Success, or help displayed
#   1  Invalid usage, or the versions do not agree

ROOT=$(cd "$(dirname "$0")/.." && pwd)
P=$ROOT/packaging

usage() {
	sed -n '2,/^$/s/^#[[:space:]]\{0,1\}//p' "$0" |
		sed "s/{{SCRIPT}}/$(basename "$0")/g"
}

# Print "file<TAB>version" for every file that holds the version.
versions() {
	printf 'upkg\t%s\n' "$(sed -n 's/^VERSION=//p' "$ROOT/upkg")"
	printf 'packaging/aur/upkg/PKGBUILD\t%s\n' \
		"$(sed -n 's/^pkgver=//p' "$P/aur/upkg/PKGBUILD")"
	printf 'packaging/void/template\t%s\n' \
		"$(sed -n 's/^version=//p' "$P/void/template")"
	printf 'packaging/debian/changelog\t%s\n' \
		"$(sed -n '1s/^upkg (\([^)]*\)).*/\1/p' "$P/debian/changelog")"
	printf 'packaging/fedora/upkg.spec\t%s\n' \
		"$(sed -n 's/^Version:[[:space:]]*//p' "$P/fedora/upkg.spec")"
	printf 'packaging/openbsd/sysutils/upkg/Makefile\t%s\n' \
		"$(sed -n 's/^GH_TAGNAME =[[:space:]]*v//p' \
			"$P/openbsd/sysutils/upkg/Makefile")"
}

check() {
	expected=$(sed -n 's/^VERSION=//p' "$ROOT/upkg")
	if [ -n "${1-}" ] && [ "${1#v}" != "$expected" ]; then
		printf 'The tag %s is not upkg %s.\n' "$1" "$expected" >&2
		return 1
	fi
	bad=$(versions | awk -F'\t' -v want="$expected" '$2 != want')
	if [ -n "$bad" ]; then
		printf 'Not version %s:\n%s\n' "$expected" "$bad" >&2
		return 1
	fi
	printf 'Every file is at version %s.\n' "$expected"
}

# $1: new version
bump() {
	version=$1
	author="Mohamed Sobh <m@sobh.dev>"
	sed -i.bak "s/^VERSION=.*/VERSION=$version/" "$ROOT/upkg"
	sed -i.bak "s/^pkgver=.*/pkgver=$version/; s/^pkgrel=.*/pkgrel=1/" \
		"$P/aur/upkg/PKGBUILD"
	sed -i.bak "s/^version=.*/version=$version/; s/^revision=.*/revision=1/" \
		"$P/void/template"
	sed -i.bak "s/^GH_TAGNAME =\([[:space:]]*\)v.*/GH_TAGNAME =\1v$version/" \
		"$P/openbsd/sysutils/upkg/Makefile"
	# Debian: a new changelog entry on top.
	{
		printf 'upkg (%s) unstable; urgency=medium\n\n' "$version"
		printf '  * Release %s.\n\n' "$version"
		printf ' -- %s  %s\n\n' "$author" "$(LC_ALL=C date -R)"
		cat "$P/debian/changelog"
	} >"$P/debian/changelog.new" && mv "$P/debian/changelog.new" "$P/debian/changelog"
	# Fedora: the version, release 1, and a changelog entry on top.
	awk -v version="$version" -v author="$author" \
		-v day="$(LC_ALL=C date '+%a %b %d %Y')" '
		/^Version:/ { sub(/[^[:space:]]+$/, version) }
		/^Release:/ { sub(/[0-9]+%/, "1%") }
		{ print }
		/^%changelog/ {
			printf "* %s %s - %s-1\n- Release %s\n\n", day, author, version, version
		}
	' "$P/fedora/upkg.spec" >"$P/fedora/upkg.spec.new" &&
		mv "$P/fedora/upkg.spec.new" "$P/fedora/upkg.spec"
	rm -f "$ROOT/upkg.bak" "$P"/*/*.bak "$P"/*/*/*.bak "$P"/*/*/*/*.bak
	sh "$P/openbsd/plist.sh" >"$P/openbsd/sysutils/upkg/pkg/PLIST"
	check
}

case ${1-} in
-h)
	usage
	;;
-c)
	check "${2-}"
	;;
'' | -*)
	usage >&2
	exit 1
	;;
*)
	case $1 in
	*[!0-9.]* | .* | *. | *..*)
		printf 'Not a version: %s\n' "$1" >&2
		exit 1
		;;
	esac
	bump "$1"
	;;
esac
