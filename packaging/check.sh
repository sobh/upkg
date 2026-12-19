#!/bin/sh
# {{SCRIPT}}
#
# Description:
#   Run every check CI runs: build upkg into build/, and vet, format-check,
#   and test the Go code; lint the scripts, completions, docs, man page, and
#   workflows; check the versions and the catalog; install into a temporary
#   directory; and dry-run the package commands on every system.
#   Offline and harmless: no Repology lookups, and dry runs only. A missing
#   tool skips its check with a warning, unless -s is given.
#
# Usage:
#   {{SCRIPT}} [-h] [-f] [-s]
#
# Options:
#   -f  Fix formatting first: gofmt, shfmt, and rumdl rewrite what they can
#   -h, --help Show this help message
#   -s  Strict: a missing tool fails, as in CI
#
# Requirements:
#   POSIX sh and go 1.24 or later; for the lint checks: shellcheck, shfmt, checkbashisms, bash,
#   zsh, fish, rumdl, groff, typos, and actionlint
#
# Exit codes:
#   0  Every check passed (or was skipped), or help displayed
#   1  Invalid usage, or a check failed

ROOT=$(cd "$(dirname "$0")/.." && pwd)
SCRIPTS="install.sh packaging/check.sh packaging/local.sh
packaging/openbsd/plist.sh packaging/void/INSTALL packaging/debian/postinst"
SYSTEMS="arch void debian fedora openbsd"
# The upkg the checks run: built from this checkout.
UPKG="$ROOT/build/upkg"

usage() {
	sed -n '2,/^$/s/^#[[:space:]]\{0,1\}//p' "$0" |
		sed "s/{{SCRIPT}}/$(basename "$0")/g"
}

# ==== Reporting ===============================================================
passed=0
failed=0
skipped=0

# Run a check quietly; on failure, show its output.
# $1: name; $2...: command
check() {
	name=$1
	shift
	if output=$("$@" 2>&1); then
		printf 'ok    %s\n' "$name"
		passed=$((passed + 1))
	else
		printf 'FAIL  %s\n' "$name"
		printf '%s\n' "$output" | sed 's/^/      /'
		failed=$((failed + 1))
	fi
}

# Succeed when the tools are installed; else skip the check, or fail it
# when strict.
# $1: name; $2...: tools
need() {
	name=$1
	shift
	for tool; do
		command -v "$tool" >/dev/null 2>&1 && continue
		if [ "$strict" = true ]; then
			printf 'FAIL  %s: %s is missing\n' "$name" "$tool"
			failed=$((failed + 1))
		else
			printf 'skip  %s: %s is missing\n' "$name" "$tool"
			skipped=$((skipped + 1))
		fi
		return 1
	done
}

# ==== Checks ==================================================================
syntax() {
	for script; do
		sh -n "$script" || return 1
	done
}

man_page() {
	warnings=$(groff -mdoc -ww -z upkg.1 2>&1)
	[ -z "$warnings" ] || {
		printf '%s\n' "$warnings"
		return 1
	}
}

# Succeed when upkg prints a shell's completion, and the shell reads it.
# $1: shell
completion() {
	script=$(mktemp) || return 1
	"$UPKG" completion "$1" >"$script" && "$1" -n "$script"
	status=$?
	rm -f "$script"
	return "$status"
}

# Succeed when gofmt would change nothing.
go_format() {
	unformatted=$(gofmt -l cmd internal)
	[ -z "$unformatted" ] || {
		printf 'Not formatted: %s\n' "$unformatted"
		return 1
	}
}

# Succeed when every version release-please keeps agrees with its manifest.
versions() {
	expected=$(sed -n 's/^[[:space:]]*"\.": "\([^"]*\)".*/\1/p' .release-please-manifest.json)
	[ -n "$expected" ] || {
		echo "No version in .release-please-manifest.json."
		return 1
	}
	{
		printf 'cmd/upkg/main.go %s\n' \
			"$(sed -n 's/^var version = "\([0-9.]*\)".*/\1/p' cmd/upkg/main.go)"
		printf 'packaging/aur/upkg/PKGBUILD %s\n' \
			"$(sed -n 's/^pkgver=\([0-9.]*\).*/\1/p' packaging/aur/upkg/PKGBUILD)"
		printf 'packaging/void/template %s\n' \
			"$(sed -n 's/^version=\([0-9.]*\).*/\1/p' packaging/void/template)"
		printf 'packaging/fedora/upkg.spec %s\n' \
			"$(sed -n 's/^Version:[[:space:]]*//p' packaging/fedora/upkg.spec)"
		printf 'packaging/openbsd/sysutils/upkg/Makefile %s\n' \
			"$(sed -n 's/^GH_TAGNAME =[[:space:]]*v//p' packaging/openbsd/sysutils/upkg/Makefile)"
	} | awk -v expected="$expected" '
		$2 != expected { printf "%s is at %s, not %s\n", $1, $2, expected; bad = 1 }
		END { exit bad }
	'
}

install_test() {
	stage=$(mktemp -d) || return 1
	sh install.sh -p /usr -d "$stage" >/dev/null &&
		"$stage/usr/bin/upkg" -V &&
		UPKG_SYSTEM=debian "$stage/usr/bin/upkg" catalog check
	status=$?
	rm -rf "$stage"
	return "$status"
}

# Sync the catalog from a local tarball into a temporary cache: offline,
# and on a system catalog update does not support, so that the download is
# kept as it is.
sync_test() {
	work=$(mktemp -d) || return 1
	mkdir -p "$work/src/upkg-main" "$work/cache" &&
		cp -R packages "$work/src/upkg-main/" &&
		(cd "$work/src" && tar -cf - upkg-main | gzip >../main.tar.gz) &&
		UPKG_SYSTEM=openbsd UPKG_CACHE="$work/cache" \
			UPKG_SYNC_URL="file://$work/main.tar.gz" "$UPKG" catalog sync -l &&
		diff -r packages "$work/cache/catalog"
	status=$?
	rm -rf "$work"
	return "$status"
}

# A config file sets what the environment does not.
config_test() {
	work=$(mktemp -d) || return 1
	mkdir -p "$work/upkg" "$work/catalog"
	printf 'name: Test\n' >"$work/catalog/only-in-config"
	printf '# a comment\nUPKG_CATALOG="%s"\n' "$work/catalog" >"$work/upkg/config"
	from_config=$(
		unset UPKG_CATALOG
		XDG_CONFIG_HOME="$work" "$UPKG" catalog ids
	)
	from_environment=$(XDG_CONFIG_HOME="$work" UPKG_CATALOG="$ROOT/packages" \
		"$UPKG" catalog ids delta)
	rm -rf "$work"
	[ "$from_config" = only-in-config ] && [ "$from_environment" = delta ]
}

# Dry-run the package commands on a system.
# $1: system
dry_runs() {
	group=$(mktemp) || return 1
	printf 'bat\ndelta\nneovim\n' >"$group"
	UPKG_SYSTEM=$1 "$UPKG" -n install delta bat &&
		UPKG_SYSTEM=$1 "$UPKG" -n group install "$group" &&
		UPKG_SYSTEM=$1 "$UPKG" group list -s "$1" "$group" &&
		UPKG_SYSTEM=$1 "$UPKG" -n remove delta &&
		UPKG_SYSTEM=$1 "$UPKG" -n update &&
		UPKG_SYSTEM=$1 "$UPKG" -n autoremove &&
		UPKG_SYSTEM=$1 "$UPKG" -n prune
	status=$?
	rm -f "$group"
	return "$status"
}

# ==== Main ====================================================================
fix=false
strict=false
# --help is -h, up to --.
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
while getopts ':fhs' opt; do
	case $opt in
	f) fix=true ;;
	h)
		usage
		exit 0
		;;
	s) strict=true ;;
	*)
		printf 'check: unknown option: -%s\n' "$OPTARG" >&2
		usage >&2
		exit 1
		;;
	esac
done
shift "$((OPTIND - 1))"
if [ "$#" -gt 0 ]; then
	usage >&2
	exit 1
fi
cd "$ROOT" || exit 1
# Offline: no Repology lookups.
UPKG_REPOLOGY=off
export UPKG_REPOLOGY

# shellcheck disable=SC2086 # split intended: one script per word
if [ "$fix" = true ]; then
	need "fix Go format" gofmt && gofmt -w cmd internal
	need "fix shell format" shfmt && shfmt -ln posix -w $SCRIPTS
	need "fix Markdown" rumdl && rumdl fmt . >/dev/null
fi

# Everything after needs upkg built.
need "go" go || exit 1
mkdir -p build
if ! CGO_ENABLED=0 go build -o "$UPKG" ./cmd/upkg; then
	printf 'FAIL  build\n'
	exit 1
fi
check "go vet" go vet ./...
check "go format" go_format
check "go test" go test ./...

# shellcheck disable=SC2086 # split intended: one script per word
{
	need "shellcheck" shellcheck && check "shellcheck" shellcheck -s sh $SCRIPTS
	need "shell format" shfmt && check "shell format" shfmt -ln posix -d $SCRIPTS
	need "bashisms" checkbashisms && check "bashisms" checkbashisms $SCRIPTS
	check "shell syntax" syntax $SCRIPTS completions/upkg.ksh
}
need "bash completion" bash && check "bash completion" completion bash
need "zsh completion" zsh && check "zsh completion" completion zsh
need "fish completion" fish && check "fish completion" completion fish
need "Markdown" rumdl && check "Markdown" rumdl check .
need "man page" groff && check "man page" man_page
need "spelling" typos && check "spelling" typos
need "workflows" actionlint && check "workflows" actionlint .github/workflows/*.yaml
check "versions" versions
check "catalog" env UPKG_SYSTEM=debian "$UPKG" catalog check
check "install" install_test
check "config" config_test
need "sync" curl gzip && check "sync" sync_test
for system in $SYSTEMS; do
	check "dry runs on $system" dry_runs "$system"
done

printf '\n%s passed, %s failed, %s skipped\n' "$passed" "$failed" "$skipped"
[ "$failed" -eq 0 ]
