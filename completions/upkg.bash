# bash completion for upkg: commands, catalog ids, and group names.

_upkg() {
	local cur=${COMP_WORDS[COMP_CWORD]}
	local commands="install remove update search info files owner version prune autoremove group catalog help"
	local -a words=()
	local i
	# The words before the cursor, without options.
	for ((i = 1; i < COMP_CWORD; i++)); do
		[[ ${COMP_WORDS[i]} == -* ]] || words+=("${COMP_WORDS[i]}")
	done

	if ((${#words[@]} == 0)); then
		if [[ $cur == -* ]]; then
			mapfile -t COMPREPLY < <(compgen -W "-h -n" -- "$cur")
		else
			mapfile -t COMPREPLY < <(compgen -W "$commands" -- "$cur")
		fi
		return
	fi

	case ${words[0]} in
	ins* | r* | inf* | f* | v*)
		mapfile -t COMPREPLY < <(compgen -W "$(upkg catalog ids 2>/dev/null)" -- "$cur")
		;;
	o*)
		mapfile -t COMPREPLY < <(compgen -c -f -- "$cur")
		;;
	p*)
		mapfile -t COMPREPLY < <(compgen -W "-a -k -u" -- "$cur")
		;;
	g*)
		if ((${#words[@]} == 1)); then
			mapfile -t COMPREPLY < <(compgen -W "install list show" -- "$cur")
		elif [[ ${COMP_WORDS[COMP_CWORD - 1]} == -s ]]; then
			mapfile -t COMPREPLY < <(compgen -W "arch aur void debian fedora openbsd" -- "$cur")
		else
			mapfile -t COMPREPLY < <(compgen -W "$(upkg group 2>/dev/null)" -- "$cur")
		fi
		;;
	c*)
		if ((${#words[@]} == 1)); then
			mapfile -t COMPREPLY < <(compgen -W "show search ids check update clean" -- "$cur")
		else
			case ${words[1]} in
			sh*) mapfile -t COMPREPLY < <(compgen -W "$(upkg catalog ids 2>/dev/null)" -- "$cur") ;;
			u*) mapfile -t COMPREPLY < <(compgen -d -- "$cur") ;;
			cl*) mapfile -t COMPREPLY < <(compgen -W "-a" -- "$cur") ;;
			esac
		fi
		;;
	esac
}

complete -F _upkg upkg
