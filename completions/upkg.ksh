# ksh completion for upkg, for OpenBSD's ksh (and oksh), which completes the
# Nth argument from the array complete_upkg_N. Load it from ~/.kshrc:
#
#   . /usr/local/share/upkg/upkg.ksh
#
# The lists are read when the file is loaded: commands, subcommands, and
# installed packages. Load it again to refresh them.

set -A complete_upkg_1 -- add rm mark up find info ls files owner clean prune \
	apply index config help

set -A complete_upkg_2 -- sync schedule clean get defaults current edit \
	$(upkg -o text names -i 2>/dev/null)

set -A complete_upkg_3 -- $(upkg -o text names -i 2>/dev/null)
