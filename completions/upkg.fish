# fish completion for upkg: commands, catalog ids, and group names.

# The words before the cursor, without the command name and options.
function __upkg_words
    set -l tokens (commandline -opc)
    for token in $tokens[2..-1]
        string match -q -- '-*' $token; or echo $token
    end
end

# True when there are as many words as the first argument.
function __upkg_count
    set -l words (__upkg_words)
    test (count $words) -eq $argv[1]
end

# True when the word at the first argument's position is one of the others.
function __upkg_word
    set -l words (__upkg_words)
    set -l position $argv[1]
    test (count $words) -ge $position; and contains -- $words[$position] $argv[2..-1]
end

complete -c upkg -f
complete -c upkg -s h -d 'Show the help'
complete -c upkg -s n -d 'Dry run: print the commands that change the system'

set -l top '__upkg_count 0'
complete -c upkg -n $top -a install -d 'Install packages'
complete -c upkg -n $top -a remove -d 'Remove packages and their unneeded dependencies'
complete -c upkg -n $top -a update -d 'Sync the package lists and upgrade everything'
complete -c upkg -n $top -a search -d 'Search the package lists'
complete -c upkg -n $top -a info -d 'Describe packages'
complete -c upkg -n $top -a files -d 'List the files of installed packages'
complete -c upkg -n $top -a owner -d 'Print the package that owns a file or command'
complete -c upkg -n $top -a version -d 'Print the versions of installed packages'
complete -c upkg -n $top -a prune -d 'Remove downloaded packages from the package cache'
complete -c upkg -n $top -a autoremove -d 'Remove dependencies nothing needs any more'
complete -c upkg -n $top -a group -d 'List, show, or install groups'
complete -c upkg -n $top -a catalog -d 'Show, search, check, or update the catalog'
complete -c upkg -n $top -a help -d 'Show the help'

complete -c upkg -n '__upkg_word 1 install remove info files version' \
    -a '(upkg catalog ids 2>/dev/null)'
complete -c upkg -n '__upkg_word 1 owner' -F

complete -c upkg -n '__upkg_word 1 group; and __upkg_count 1' -a install -d 'Install the packages of groups'
complete -c upkg -n '__upkg_word 1 group; and __upkg_count 1' -a list -d 'Print the package names of groups'
complete -c upkg -n '__upkg_word 1 group; and __upkg_count 1' -a show -d 'Print the catalog rows of groups'
complete -c upkg -n '__upkg_word 1 group; and __upkg_word 2 install list show' \
    -a '(upkg group 2>/dev/null)'
complete -c upkg -n '__upkg_word 1 group; and __upkg_word 2 list' -s s -x \
    -a 'arch aur void debian fedora openbsd' -d 'Column'

complete -c upkg -n '__upkg_word 1 catalog; and __upkg_count 1' -a show -d 'Print catalog rows'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_count 1' -a search -d 'Print the ids matching a term'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_count 1' -a ids -d 'Print every id'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_count 1' -a check -d 'Check the package files'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_count 1' -a update -d 'Fill the details of package files'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 show' -a '(upkg catalog ids 2>/dev/null)'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 update' -a '(__fish_complete_directories)'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_count 1' -a clean -d 'Remove expired Repology answers'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 clean' -s a -d 'Remove every answer'
complete -c upkg -n '__upkg_word 1 prune' -s a -d 'Remove every cached package'
complete -c upkg -n '__upkg_word 1 prune' -s k -x -d 'On Arch, versions of each package to keep'
complete -c upkg -n '__upkg_word 1 prune' -s u -d 'On Arch, remove only uninstalled packages'
