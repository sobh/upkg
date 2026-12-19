# bash completion for upkg: every command and option, catalog ids, the
# system's package names (installable or installed, as the command needs),
# group names, and catalog columns.

_upkg() {
	local cur=${COMP_WORDS[COMP_CWORD]}
	local prev=${COMP_WORDS[COMP_CWORD - 1]}
	local -a words=()
	local i
	# The words before the cursor, without options and their values.
	for ((i = 1; i < COMP_CWORD; i++)); do
		case ${COMP_WORDS[i]} in
		-s | -k | -j | -o | -c) ((i++)) ;;
		-*) ;;
		*) words+=("${COMP_WORDS[i]}") ;;
		esac
	done

	# Values of options.
	case $prev in
	-s)
		mapfile -t COMPREPLY < <(compgen -W "arch aur void debian fedora openbsd" -- "$cur")
		return
		;;
	-k)
		mapfile -t COMPREPLY < <(compgen -W "0 1 2 3" -- "$cur")
		return
		;;
	-j)
		mapfile -t COMPREPLY < <(compgen -W "1 2 4 8 16" -- "$cur")
		return
		;;
	-o)
		mapfile -t COMPREPLY < <(compgen -W "human text json" -- "$cur")
		return
		;;
	-c)
		local columns="name version repository installed description arch_installs"
		columns+=" debian_installs aur_votes aur_popularity stars rank rank_per_loc outdated"
		mapfile -t COMPREPLY < <(compgen -P "${cur%"${cur##*,}"}" -W "$columns" -- "${cur##*,}")
		return
		;;
	esac

	if ((${#words[@]} == 0)); then
		if [[ $cur == -* ]]; then
			mapfile -t COMPREPLY < <(compgen -W "-c -h -n -o -V" -- "$cur")
		else
			mapfile -t COMPREPLY < <(compgen -W "install remove update search
				info files owner version names prune autoremove group catalog
				help" -- "$cur")
		fi
		return
	fi

	case ${words[0]} in
	ins* | inf* | s*)
		if [[ $cur == -* && ${words[0]} == ins* ]]; then
			mapfile -t COMPREPLY < <(compgen -W "-f" -- "$cur")
			return
		fi
		if [[ $cur == -* && ${words[0]} == s* ]]; then
			mapfile -t COMPREPLY < <(compgen -W "-i" -- "$cur")
			return
		fi
		mapfile -t COMPREPLY < <({
			upkg -o text catalog ids "$cur"
			upkg -o text names "$cur"
		} 2>/dev/null | sort -u)
		;;
	r* | f* | v*)
		mapfile -t COMPREPLY < <({
			upkg -o text catalog ids "$cur"
			upkg -o text names -i "$cur"
		} 2>/dev/null | sort -u)
		;;
	o*)
		mapfile -t COMPREPLY < <(compgen -c -f -- "$cur" | sort -u)
		;;
	n*)
		[[ $cur == -* ]] && mapfile -t COMPREPLY < <(compgen -W "-i" -- "$cur")
		;;
	p*)
		[[ $cur == -* ]] && mapfile -t COMPREPLY < <(compgen -W "-a -k -u" -- "$cur")
		;;
	g*)
		if ((${#words[@]} == 1)); then
			mapfile -t COMPREPLY < <(compgen -W "install list show" -- "$cur")
		elif [[ $cur == -* && ${words[1]} == l* ]]; then
			mapfile -t COMPREPLY < <(compgen -W "-s" -- "$cur")
		else
			mapfile -t COMPREPLY < <(compgen -W "$(upkg -o text group 2>/dev/null | cut -f1)" -- "$cur")
		fi
		;;
	c*)
		if ((${#words[@]} == 1)); then
			mapfile -t COMPREPLY < <(compgen -W "show search ids check update rank sync schedule clean" -- "$cur")
			return
		fi
		case ${words[1]} in
		sh*)
			mapfile -t COMPREPLY < <(upkg -o text catalog ids "$cur" 2>/dev/null)
			;;
		i*)
			[[ $cur == -* ]] && mapfile -t COMPREPLY < <(compgen -W "-d" -- "$cur")
			;;
		u*)
			if [[ $cur == -* ]]; then
				mapfile -t COMPREPLY < <(compgen -W "-f -j" -- "$cur")
			else
				mapfile -t COMPREPLY < <(compgen -d -- "$cur")
			fi
			;;
		r*)
			mapfile -t COMPREPLY < <(compgen -d -- "$cur")
			;;
		sy*)
			[[ $cur == -* ]] && mapfile -t COMPREPLY < <(compgen -W "-f -j -l -v" -- "$cur")
			;;
		sc*)
			((${#words[@]} == 2)) && mapfile -t COMPREPLY < <(compgen -W "on off status" -- "$cur")
			;;
		cl*)
			[[ $cur == -* ]] && mapfile -t COMPREPLY < <(compgen -W "-a" -- "$cur")
			;;
		esac
		;;
	esac
}

complete -F _upkg upkg
