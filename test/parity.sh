#!/bin/sh
# {{SCRIPT}}
#
# Description:
#   Compare upkg with its shell version, the reference, on the same
#   commands: stdout, stderr, and exit code. Builds upkg into build/ first.
#   Run from the repository's root.
#
#   The shell version left the tree when the Go port replaced it: the
#   reference is its last version, read from git history, or the script
#   PARITY_SHELL names.
#
# Usage:
#   {{SCRIPT}} [-h|--help]
#
# Environment:
#   PARITY_NETWORK  off to leave out the cases that ask Repology
#   PARITY_SHELL    The shell version to compare with (default: the last
#                   one in git history)
#
# Options:
#   -h, --help Show this help message
#
# Requirements:
#   POSIX sh, go, and git or PARITY_SHELL
#
# Exit codes:
#   0  Every case matched
#   1  A case differed, or invalid usage

usage() {
	sed -n '2,/^$/s/^#[[:space:]]\{0,1\}//p' "$0" |
		sed "s/{{SCRIPT}}/$(basename "$0")/g"
}

case ${1-} in
-h | --help)
	usage
	exit 0
	;;
'') ;;
*)
	usage >&2
	exit 1
	;;
esac

# Without Go, as in a container, the port built before is compared.
if command -v go >/dev/null 2>&1; then
	CGO_ENABLED=0 go build -o build/upkg ./cmd/upkg || exit 1
elif [ ! -x build/upkg ]; then
	echo "No go, and no build/upkg to compare." >&2
	exit 1
fi
work=$(mktemp -d) || exit 1
trap 'rm -rf "$work"' EXIT
# The reference: the shell version, from before the commit that removed it.
reference=${PARITY_SHELL-}
if [ -z "$reference" ]; then
	removed=$(git rev-list -1 HEAD -- upkg 2>/dev/null)
	reference="$work/upkg"
	if [ -z "$removed" ] || ! git show "$removed^:upkg" >"$reference" 2>/dev/null; then
		echo "No shell version in git history: set PARITY_SHELL." >&2
		exit 1
	fi
fi
# The system the tests run on: its package commands are compared.
if command -v pacman >/dev/null 2>&1; then
	system=arch
elif command -v xbps-install >/dev/null 2>&1; then
	system=void
elif command -v apt-get >/dev/null 2>&1; then
	system=debian
elif command -v dnf >/dev/null 2>&1; then
	system=fedora
else
	system=arch
fi
mkdir "$work/groups" "$work/empty"
printf 'bat # the cat\n\ndelta\n' >"$work/groups/base"
printf 'nope\n' >"$work/groups/bad"
failed=0

# Compare one case: the label, environment assignments, then the arguments.
# The catalog is listed byte by byte (LC_ALL=C), as the port does, not by
# the locale.
compare() {
	label=$1
	assignments="LC_ALL=C XDG_CONFIG_HOME=$work/empty UPKG_CATALOG=packages UPKG_GROUPS=$work/groups UPKG_SYSTEM=$system COLUMNS=100 $2"
	shift 2
	# shellcheck disable=SC2086 # split intended: one assignment per word
	env $assignments sh "$reference" "$@" >"$work/sh.out" 2>"$work/sh.err"
	sh_code=$?
	# shellcheck disable=SC2086
	env $assignments ./build/upkg "$@" >"$work/go.out" 2>"$work/go.err"
	go_code=$?
	# The help's requirements changed with the port: jq, curl, and POSIX
	# utilities are no longer needed.
	for file in "$work"/sh.out "$work"/sh.err "$work"/go.out "$work"/go.err; do
		sed -e 's/ (needs jq)$//' -e '/^Requirements:$/,/^$/d' "$file" >"$work/normalized"
		cat "$work/normalized" >"$file"
	done
	if cmp -s "$work/sh.out" "$work/go.out" && cmp -s "$work/sh.err" "$work/go.err" &&
		[ "$sh_code" = "$go_code" ]; then
		printf 'same  %s\n' "$label"
	else
		printf 'DIFF  %s: exit %s, port %s\n' "$label" "$sh_code" "$go_code"
		diff "$work/sh.out" "$work/go.out" | head -6
		diff "$work/sh.err" "$work/go.err" | head -6
		failed=1
	fi
}

# Options and dispatch.
compare "-h" "" -h
compare "no arguments" ""
compare "unknown option" "" -x
compare "combined options" "" -nx
compare "unknown format" "" -o yaml search x
compare "-o without a value" "" -o
compare "-c without a value" "" -c
compare "unknown command" "" frobnicate
compare "ambiguous command" "" in
compare "help" "" help
compare "-- then a command" "" -- help
compare "unknown table style" "UPKG_TABLE=round" catalog ids
compare "unknown search order" "UPKG_SEARCH_ORDER=middle" catalog ids
compare "unknown system" "UPKG_SYSTEM=bogus" catalog ids
# The catalog.
compare "catalog show" "" catalog show
compare "catalog show ids" "" catalog show bat delta
compare "catalog show, json" "" -o json catalog show bat
compare "catalog show, human" "" -o human catalog show bat delta
compare "catalog show, columns" "" -o human -c id,name,stars catalog show git ripgrep
compare "unknown column" "" -c id,bogus catalog show bat
compare "catalog search" "" catalog search font
compare "catalog search, human" "" -o human catalog search font
compare "catalog search without a term" "" catalog search
compare "catalog ids" "" catalog ids
compare "catalog ids -d" "" catalog ids -d de
compare "catalog ids, json" "" -o json catalog ids z
compare "catalog check" "" catalog check
compare "unknown catalog command" "" catalog bogus
compare "ambiguous catalog command" "" c s
# Catalog maintenance: the state, and the errors before any work.
compare "catalog schedule" "" catalog schedule
compare "catalog schedule, prefix" "" catalog schedule st
compare "catalog schedule, json" "" -o json catalog schedule
compare "unknown schedule action" "" catalog schedule bogus
compare "catalog sync arguments" "" catalog sync x
compare "catalog sync -j 0" "" catalog sync -j 0
compare "catalog update -j without a value" "" catalog update -j
compare "catalog update, no directory" "" catalog update /nonexistent
compare "catalog rank, no directory" "" catalog rank /nonexistent
compare "catalog clean arguments" "" catalog clean x
compare "catalog sync, no cache" "UPKG_CACHE=/nonexistent" catalog sync
# Groups.
compare "group" "" group
compare "group, human" "" -o human group
compare "group list" "" group list base
compare "group list -s" "" group list -s void base
compare "group list -s without a column" "" group list -s
compare "group show" "" group show base
compare "group show, human" "" -o human group show base
compare "unknown group" "" group list nope
compare "group without a group" "" group list
compare "group with an unknown id" "" group show bad

# The package commands, on the system the tests run on: Repology stays off,
# for both to resolve names the same way.
p="UPKG_REPOLOGY=off"
if [ "$system" = arch ] && command -v pacman >/dev/null 2>&1; then
	compare "search" "$p" search ripgrep
	compare "search, regular expression" "$p" search '^zsh-a'
	compare "search -i" "$p" search -i zsh
	compare "search, nothing found" "$p" search zzqqxxnone
	compare "search, json" "$p" -o json search '^ripgrep$'
	compare "search, human" "$p" -o human search ripgrep
	compare "search, columns" "$p" -c name,rank search zsh
	compare "search -x" "$p" search -x zsh
	compare "info" "$p" info ripgrep zsh
	compare "info, AUR" "$p" info yay-bin
	compare "info, unknown" "$p" info zzqqxxnone
	compare "info, human" "$p" -o human info ripgrep
	compare "info, catalog id" "$p" info delta
	compare "version" "$p" version zsh bash
	compare "version, not installed" "$p" version zzqqxxnone
	compare "files" "$p" files ripgrep
	compare "owner, command" "$p" owner ls
	compare "owner, path" "$p" owner /usr/bin/ls
	compare "owner, nothing" "$p" owner /nonexistent
	compare "names" "$p" names zsh-a
	compare "names -i" "$p" names -i zsh
	compare "names, two prefixes" "$p" names a b
	compare "install" "$p" -n install bat delta
	compare "install -f" "$p" -n install -f bat
	compare "install, no package" "$p" install
	compare "remove" "$p" -n remove bat
	compare "update" "$p" -n update
	compare "prune" "$p" -n prune
	compare "prune -a" "$p" -n prune -a
	compare "prune -k" "$p" -n prune -k 2
	compare "prune -u" "$p" -n prune -u
	compare "prune -k x" "$p" -n prune -k x
	compare "autoremove" "$p" -n autoremove
	compare "group install" "$p" -n group install base
elif command -v xbps-install >/dev/null 2>&1 || command -v apt-get >/dev/null 2>&1 ||
	command -v dnf >/dev/null 2>&1; then
	compare "search" "$p" search ripgrep
	compare "search -i" "$p" search -i coreutils
	compare "search, nothing found" "$p" search zzqqxxnone
	compare "search, human" "$p" -o human search ripgrep
	compare "search, json" "$p" -o json search ripgrep
	compare "info" "$p" info ripgrep coreutils
	compare "info, unknown" "$p" info zzqqxxnone
	compare "info, human" "$p" -o human info ripgrep
	compare "info, catalog id" "$p" info delta
	compare "version" "$p" version coreutils
	compare "version, not installed" "$p" version zzqqxxnone
	compare "files" "$p" files coreutils
	compare "owner, command" "$p" owner ls
	compare "owner, nothing" "$p" owner /nonexistent
	compare "names" "$p" names rip
	compare "names -i" "$p" names -i core
	compare "install" "$p" -n install bat delta
	compare "install -f" "$p" -n install -f bat
	compare "remove" "$p" -n remove bat
	compare "update" "$p" -n update
	compare "prune" "$p" -n prune
	compare "prune -a" "$p" -n prune -a
	compare "prune -k, not Arch" "$p" -n prune -k 2
	compare "autoremove" "$p" -n autoremove
	compare "group install" "$p" -n group install base
fi

# Repology, with the network: the system's own packages, the AUR's, and
# names other systems give, such as fd for Debian's fd-find. The answers are
# not cached unless the cache is this user's.
if [ "${PARITY_NETWORK-}" != off ]; then
	case $system in
	arch)
		compare "Repology: the system's package" "" -n install fd
		compare "Repology: the AUR's package" "" -n install yay-bin
		compare "Repology: unknown everywhere" "" -n install zzqqxxnone
		;;
	debian)
		compare "Repology: another system's name" "" -n install fd
		compare "Repology: the system's package" "" -n install ripgrep
		;;
	void | fedora)
		compare "Repology: the system's package" "" -n install ripgrep
		;;
	esac
fi

exit "$failed"
