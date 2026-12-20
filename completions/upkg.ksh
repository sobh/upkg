# ksh completion for upkg, for OpenBSD's ksh (and oksh), which completes the
# Nth argument from the array complete_upkg_N. Load it from ~/.kshrc:
#
#   . /usr/local/share/upkg/upkg.ksh
#
# The lists are read when the file is loaded: commands, subcommands, catalog
# ids, installed packages, and groups. Load it again to refresh them.

set -A complete_upkg_1 -- install remove upgrade search info files owner \
	versions names prune autoremove group catalog help

set -A complete_upkg_2 -- install packages show search ids check update rank sync schedule clean snapshot \
	$(upkg -o text group 2>/dev/null | cut -f1) $(upkg -o text catalog ids 2>/dev/null) \
	$(upkg -o text names -i 2>/dev/null)

set -A complete_upkg_3 -- $(upkg -o text group 2>/dev/null | cut -f1) \
	$(upkg -o text catalog ids 2>/dev/null) $(upkg -o text names -i 2>/dev/null)
