#!/bin/sh
# {{SCRIPT}}
#
# Description:
#   Print the OpenBSD port's packing list, pkg/PLIST, for the files
#   install.sh installs, generated so that it follows install.sh. On
#   OpenBSD, "make update-plist" in the port gives the same.
#
# Usage:
#   {{SCRIPT}} [-h] > sysutils/upkg/pkg/PLIST
#
# Options:
#   -h, --help Show this help message
#
# Exit codes:
#   0  Success or help displayed
#   1  Invalid usage

if [ "${1-}" = -h ] || [ "${1-}" = --help ]; then
	sed -n '2,/^$/s/^#[[:space:]]\{0,1\}//p' "$0" |
		sed "s/{{SCRIPT}}/$(basename "$0")/g"
	exit 0
fi
if [ "$#" -gt 0 ]; then
	printf 'Unexpected argument: %s\n' "$1" >&2
	exit 1
fi

# The user that syncs the package index: a uid from the range ports leave to
# local packages, until the port is in the tree.
cat <<'PLIST'
@newgroup _upkg:899
@newuser _upkg:899:_upkg:daemon:upkg index sync:/var/empty:/sbin/nologin
bin/upkg
@man man/man1/upkg.1
@man man/man5/upkg-config.5
@man man/man5/upkg-lists.5
share/bash-completion/
share/bash-completion/completions/
share/bash-completion/completions/upkg
share/fish/
share/fish/vendor_completions.d/
share/fish/vendor_completions.d/upkg.fish
share/upkg/
share/upkg/upkg.ksh
share/zsh/
share/zsh/site-functions/
share/zsh/site-functions/_upkg
@mode 755
@owner _upkg
@group _upkg
@sample /var/cache/upkg/
@mode
@owner
@group
PLIST
