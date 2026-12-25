#!/bin/sh
# {{SCRIPT}}
#
# Description:
#   Build and install upkg, its package files, man page, and zsh, bash, fish, and
#   ksh completions.
#   Run it from a checkout to install that checkout, or straight from the
#   web to download it:
#
#     curl -fsSL https://raw.githubusercontent.com/sobh/upkg/main/install.sh | sh
#
#   On Arch, Void, Debian, and Fedora, it builds this system's package and
#   installs it with the package manager, through packaging/local.sh: the
#   package makes the _upkg user and the cache, and has the systemd files
#   where the system runs systemd. It installs the files instead with -F,
#   -d, -p, or -u, on OpenBSD, and when the system lacks a build tool, which
#   it names. A release's tarball builds that release; a branch's, its
#   version and the build time.
#
#   upkg is built with Go. Without go, a downloaded release installs its
#   prebuilt binary from the GitHub release, and a downloaded branch the
#   latest release's; -b installs a binary built before, as packages do.
#
#   Files go under PREFIX: bin/upkg, the package files in share/upkg/packages (one
#   file per package; packages no longer among them are removed), the man
#   page in
#   share/man/man1 (man/man1 on OpenBSD), and the completions in
#   share/zsh/site-functions, share/bash-completion/completions, and
#   share/fish/vendor_completions.d. doas or sudo is used when PREFIX is not
#   writable.
#
#   The index sync runs as the _upkg user, who owns the system's cache,
#   /var/cache/upkg. -s installs its systemd files, for packages: the
#   service and timer in lib/systemd/system, and the user and cache in
#   lib/sysusers.d and lib/tmpfiles.d; on Arch, also pacman's hook that
#   refreshes upkg's package index, in share/libalpm/hooks,
#   or /etc/pacman.d/hooks outside /usr. -S sets the system up: it makes the
#   user and the cache, and on systemd installs those files. Then
#   "upkg index schedule on" turns the daily sync on.
#
# Usage:
#   {{SCRIPT}} [-h] [-n] [-F] [-s] [-S] [-u] [-b BINARY] [-d DESTDIR]
#              [-p PREFIX] [-r REF]
#
# Options:
#   -b BINARY  Install this upkg binary instead of building one
#   -d DESTDIR Install into DESTDIR as if it were /, without root, for
#              packaging: files go to DESTDIR/PREFIX/...
#   -F         Install the files, not a package
#   -h, --help Show this help message
#   -n         Dry run: print the commands without running them
#   -p PREFIX  Install under PREFIX (default: /usr/local)
#   -r REF     Branch or tag to download (default: main)
#   -s         Install the systemd service, timer, sysusers, and tmpfiles
#              files, and on Arch pacman's hook
#   -S         Set the system up for the index sync: the _upkg user, the
#              cache, and on systemd the files of -s; needs root
#   -u         Install for this user only: PREFIX is ~/.local
#
# Environment:
#   UPKG_REPO_URL     Base URL of the release tarballs, REF.tar.gz
#                     (default: https://github.com/sobh/upkg/archive)
#   UPKG_RELEASE_URL  Base URL of the releases' binaries, TAG/upkg-OS-ARCH
#                     (default: https://github.com/sobh/upkg/releases/download)
#
# Requirements:
#   POSIX sh and tar with gzip; Go 1.24 or later to build; curl, wget, or
#   OpenBSD's ftp to download; doas or sudo for a PREFIX you cannot write to
#
# Exit codes:
#   0  Success or help displayed
#   1  Invalid usage
#   2  A download or an install step failed

# ==== Constants ===============================================================
REPO_URL=${UPKG_REPO_URL:-https://github.com/sobh/upkg/archive}
RELEASE_URL=${UPKG_RELEASE_URL:-https://github.com/sobh/upkg/releases/download}
# The user that syncs the package index, and the cache it owns.
SYNC_USER=_upkg
CACHE=/var/cache/upkg

# ==== Functions ===============================================================
usage() {
	# Piped into sh, $0 is the shell, not this file.
	if [ -f "$0" ] && sed -n 2p "$0" | grep -q '{{SCRIPT}}'; then
		sed -n '2,/^$/s/^#[[:space:]]\{0,1\}//p' "$0" |
			sed "s/{{SCRIPT}}/install.sh/g"
	else
		echo "Usage: install.sh [-h] [-n] [-F] [-s] [-S] [-u] [-b BINARY] [-d DESTDIR] [-p PREFIX] [-r REF]"
	fi
}

info() { printf 'upkg install: %s\n' "$*"; }
error() { printf 'upkg install: error: %s\n' "$*" >&2; }

# Run a command, as root when PREFIX needs it; in a dry run, only print it.
run() {
	if [ "$dry_run" = true ]; then
		printf 'Dry run: %s\n' "$*"
		return 0
	fi
	$ROOT "$@" || {
		error "Failed: $*"
		exit 2
	}
}

# Download a URL to a file with curl, wget, or OpenBSD's ftp.
# $1: URL; $2: file
download() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL -o "$2" "$1"
	elif command -v wget >/dev/null 2>&1; then
		wget -q -O "$2" "$1"
	elif [ "$(uname)" = OpenBSD ]; then
		ftp -V -o "$2" "$1"
	else
		error "No curl, wget, or ftp to download with."
		return 1
	fi
}

# Print the release binary's name for this system, such as
# upkg-linux-amd64, or fail on a system no release has a binary for.
release_binary() {
	os=$(uname -s | tr '[:upper:]' '[:lower:]')
	case $(uname -m) in
	x86_64 | amd64) machine=amd64 ;;
	aarch64 | arm64) machine=arm64 ;;
	*)
		error "No release binary for $(uname -m): install go to build upkg."
		return 1
		;;
	esac
	case $os in
	linux | openbsd) printf 'upkg-%s-%s\n' "$os" "$machine" ;;
	*)
		error "No release binary for $os: install go to build upkg."
		return 1
		;;
	esac
}

# Build upkg from the source with go, into a file; without go, download a
# downloaded release's binary, or the latest release's for a branch.
# $1: file
build_binary() {
	if command -v go >/dev/null 2>&1; then
		info "Building upkg with $(go version | cut -d' ' -f3)..."
		if [ "$dry_run" = true ]; then
			printf 'Dry run: go build -o %s ./cmd/upkg\n' "$1"
			return 0
		fi
		(cd "$source_dir" && CGO_ENABLED=0 go build -trimpath \
			-ldflags '-s -w' -o "$1" ./cmd/upkg) || {
			error "go build failed."
			exit 2
		}
		return 0
	fi
	if [ "$downloaded" = false ]; then
		error "Building upkg needs go 1.24 or later: install go (golang-go on Debian, golang on Fedora), or pass -b."
		exit 2
	fi
	name=$(release_binary) || exit 2
	case $ref in
	v[0-9]*) url="$RELEASE_URL/$ref/$name" ;;
	*)
		url="${RELEASE_URL%/download}/latest/download/$name"
		info "No go: installing the latest release's upkg with $ref's package files."
		;;
	esac
	info "Downloading $url..."
	if [ "$dry_run" = true ]; then
		printf 'Dry run: download %s\n' "$url"
		return 0
	fi
	download "$url" "$1" || {
		error "Cannot download $url."
		exit 2
	}
}

# Install a shell's completion, which upkg prints; a binary built for
# another machine cannot run here, so go run prints it then.
# $1: shell (bash, zsh, or fish); $2: file
install_completion() {
	if [ "$dry_run" = true ]; then
		printf 'Dry run: upkg completion %s > %s\n' "$1" "$2"
		return 0
	fi
	script="$temp_dir/completion.$1"
	if ! "$binary" completion "$1" >"$script" 2>/dev/null; then
		(cd "$source_dir" && go run ./cmd/upkg completion "$1") >"$script" || {
			error "Cannot make the $1 completion."
			exit 2
		}
	fi
	run install -m 644 "$script" "$2"
}

# Set ROOT to doas or sudo when the target cannot be written by this user;
# never for a DESTDIR, which packaging builds as the user.
find_root() {
	ROOT=""
	[ -n "$destdir" ] && return 0
	existing=$target
	while [ ! -e "$existing" ]; do
		existing=$(dirname "$existing")
	done
	[ -w "$existing" ] && return 0
	for command in doas sudo; do
		if command -v "$command" >/dev/null 2>&1; then
			ROOT=$command
			return 0
		fi
	done
	error "Cannot write to '$target', and no doas or sudo found."
	exit 2
}

# Set ROOT to doas or sudo unless this is root, for the system's setup.
find_system_root() {
	ROOT=""
	[ "$(id -u)" -eq 0 ] && return 0
	for command in doas sudo; do
		if command -v "$command" >/dev/null 2>&1; then
			ROOT=$command
			return 0
		fi
	done
	error "-S needs root, and no doas or sudo found."
	exit 2
}

# Make the _upkg user, who syncs the package index, and the cache it owns.
setup_system() {
	find_system_root
	if ! id "$SYNC_USER" >/dev/null 2>&1; then
		if [ "$(uname)" = OpenBSD ]; then
			run useradd -L daemon -g =uid -d /var/empty -s /sbin/nologin \
				-c "upkg index sync" "$SYNC_USER"
		else
			nologin=$(command -v nologin || echo /sbin/nologin)
			run useradd -r -U -M -d "$CACHE" -s "$nologin" \
				-c "upkg index sync" "$SYNC_USER"
		fi
	fi
	run install -d -o "$SYNC_USER" -g "$SYNC_USER" -m 755 "$CACHE"
	if [ -d /run/systemd/system ]; then
		run systemctl daemon-reload
	fi
	info "Set up $SYNC_USER and $CACHE; turn the daily sync on with:"
	info "  upkg index schedule on"
}

# ==== Main ====================================================================
# Files everyone can read, whatever the umask of root or this user.
umask 022
dry_run=false
systemd=false
system_setup=false
files=false
destdir=""
binary=""
prefix=/usr/local
ref=main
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
while getopts ':b:d:Fhnp:r:sSu' opt; do
	case $opt in
	b) binary=$OPTARG ;;
	d) destdir=$OPTARG ;;
	h)
		usage
		exit 0
		;;
	n) dry_run=true ;;
	F) files=true ;;
	p)
		prefix=$OPTARG
		files=true
		;;
	r) ref=$OPTARG ;;
	s) systemd=true ;;
	S) system_setup=true ;;
	u)
		prefix=$HOME/.local
		files=true
		;;
	:)
		error "Option -$OPTARG needs a value."
		usage >&2
		exit 1
		;;
	*)
		error "Unknown option: -$OPTARG"
		usage >&2
		exit 1
		;;
	esac
done
shift "$((OPTIND - 1))"
if [ "$#" -gt 0 ]; then
	error "Unexpected argument: $1"
	usage >&2
	exit 1
fi
if [ "$system_setup" = true ] && [ -n "$destdir" ]; then
	error "-S sets this system up: not with -d."
	exit 1
fi
if [ -n "$binary" ] && [ ! -f "$binary" ]; then
	error "No such binary: $binary"
	exit 1
fi
# On systemd, the system's setup needs the systemd files.
[ "$system_setup" = true ] && [ -d /run/systemd/system ] && systemd=true

# ---- Source --------------------------
downloaded=false
# A checkout has upkg's source next to this script; otherwise download the
# tarball, whose files are in one top directory, such as upkg-main/.
temp_dir=$(mktemp -d) || exit 2
trap 'rm -rf "$temp_dir"' EXIT
trap 'exit 2' HUP INT TERM
source_dir=""
if [ -f "$0" ]; then
	script_dir=$(cd "$(dirname "$0")" && pwd)
	[ -f "$script_dir/cmd/upkg/main.go" ] && [ -d "$script_dir/packages" ] &&
		source_dir=$script_dir
fi
if [ -z "$source_dir" ]; then
	downloaded=true
	info "Downloading upkg ($ref) from $REPO_URL..."
	download "$REPO_URL/$ref.tar.gz" "$temp_dir/upkg.tar.gz" || {
		error "Cannot download $REPO_URL/$ref.tar.gz."
		exit 2
	}
	(cd "$temp_dir" && gzip -dc upkg.tar.gz | tar -xf -) || {
		error "Cannot unpack the tarball."
		exit 2
	}
	for directory in "$temp_dir"/*/; do
		source_dir=${directory%/}
	done
	if [ ! -f "$source_dir/cmd/upkg/main.go" ] || [ ! -d "$source_dir/packages" ]; then
		error "The tarball has no cmd/upkg and packages/."
		exit 2
	fi
else
	info "Installing from $source_dir..."
fi

# ---- Package -------------------------
# Build and install this system's package, unless files are asked for or
# the system cannot build one; packaging (-d, -b) installs files.
[ -n "$destdir" ] && files=true
[ -n "$binary" ] && files=true
if [ "$files" = false ]; then
	local_build="$source_dir/packaging/local.sh"
	if [ -f "$local_build" ] && missing=$(sh "$local_build" -t 2>&1); then
		# A branch's tarball has no history to count commits in: its version
		# takes the build time, so that it upgrades what is installed.
		if [ "$downloaded" = true ]; then
			case $ref in
			v[0-9]*) ;;
			*)
				UPKG_LOCAL_SNAPSHOT=yes
				export UPKG_LOCAL_SNAPSHOT
				;;
			esac
		fi
		if [ "$dry_run" = true ]; then
			sh "$local_build" -n || exit 2
		else
			sh "$local_build" || exit 2
		fi
		info "Turn the daily index sync on with: upkg index schedule on"
		exit 0
	fi
	if [ -f "$local_build" ]; then
		info "Installing the files: ${missing#upkg local: error: }"
	else
		info "Installing the files: this version cannot build a package."
	fi
fi

# ---- Install -------------------------
# The files go under DESTDIR, for packaging, then PREFIX.
target=$destdir$prefix
man_dir="$target/share/man/man1"
[ "$(uname)" = OpenBSD ] && man_dir="$target/man/man1"
if [ -z "$binary" ]; then
	binary="$temp_dir/upkg"
	build_binary "$binary"
fi
find_root

run mkdir -p "$target/bin" "$target/share/upkg" "$man_dir" \
	"$target/share/zsh/site-functions" \
	"$target/share/bash-completion/completions" \
	"$target/share/fish/vendor_completions.d"
run install -m 755 "$binary" "$target/bin/upkg"
# Replace the package files whole, so packages taken out go too.
run rm -rf "$target/share/upkg/packages" "$target/share/upkg/catalog.tsv"
run cp -R "$source_dir/packages" "$target/share/upkg/packages"
run chmod -R u=rwX,go=rX "$target/share/upkg/packages"
run install -m 644 "$source_dir/upkg.1" "$man_dir/upkg.1"
install_completion zsh "$target/share/zsh/site-functions/_upkg"
install_completion bash "$target/share/bash-completion/completions/upkg"
install_completion fish "$target/share/fish/vendor_completions.d/upkg.fish"
run install -m 644 "$source_dir/completions/upkg.ksh" \
	"$target/share/upkg/upkg.ksh"

if [ "$systemd" = true ]; then
	lib="$target/lib"
	run mkdir -p "$lib/systemd/system" "$lib/sysusers.d" "$lib/tmpfiles.d"
	# The service runs upkg from where it is installed.
	service=$(mktemp) || exit 2
	sed "s|@BINDIR@|$prefix/bin|" "$source_dir/packaging/systemd/upkg-sync.service" \
		>"$service" || exit 2
	run install -m 644 "$service" "$lib/systemd/system/upkg-sync.service"
	rm -f "$service"
	run install -m 644 "$source_dir/packaging/systemd/upkg-sync.timer" \
		"$lib/systemd/system/upkg-sync.timer"
	run install -m 644 "$source_dir/packaging/systemd/upkg.sysusers" \
		"$lib/sysusers.d/upkg.conf"
	run install -m 644 "$source_dir/packaging/systemd/upkg.tmpfiles" \
		"$lib/tmpfiles.d/upkg.conf"
fi

# On Arch, pacman's hook refreshes upkg's package index after every
# transaction; pacman reads hooks from /usr/share/libalpm/hooks and
# /etc/pacman.d/hooks. An older upkg's hook had another name.
if [ "$systemd" = true ] && command -v pacman >/dev/null 2>&1; then
	hooks="$target/share/libalpm/hooks"
	[ "$prefix" = /usr ] || hooks="$destdir/etc/pacman.d/hooks"
	run mkdir -p "$hooks"
	hook=$(mktemp) || exit 2
	sed "s|@BINDIR@|$prefix/bin|" "$source_dir/packaging/pacman/upkg-index.hook" \
		>"$hook" || exit 2
	run install -m 644 "$hook" "$hooks/upkg-index.hook"
	run rm -f "$hooks/upkg-snapshot.hook"
	rm -f "$hook"
fi

if [ -n "$destdir" ]; then
	info "Installed upkg in $target."
	exit 0
fi
[ "$system_setup" = true ] && setup_system
info "Installed upkg in $prefix/bin."
case :$PATH: in
*":$prefix/bin:"*) ;;
*) info "Add $prefix/bin to PATH to run it." ;;
esac
if [ "$prefix" != /usr/local ] && [ "$prefix" != /usr ]; then
	info "For zsh completion, add $prefix/share/zsh/site-functions to fpath."
fi
