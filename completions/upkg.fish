# fish completion for upkg: every command and option, catalog ids with their
# descriptions, the system's package names (installable or installed, as the
# command needs), group names, and catalog columns.

# The words before the cursor, without the command name, options, and the
# values of -s, -k, and -j.
function __upkg_words
    set -l tokens (commandline -opc)
    set -l skip 0
    for token in $tokens[2..-1]
        if test $skip -eq 1
            set skip 0
            continue
        end
        switch $token
            case -s -k -j -o -c
                set skip 1
            case '-*'
            case '*'
                echo $token
        end
    end
end

# True when there are as many words as the first argument.
function __upkg_count
    set -l words (__upkg_words)
    test (count $words) -eq $argv[1]
end

# True when the word at the first argument's position starts like one of
# the others, as upkg's short commands do: "ins" is install.
function __upkg_word
    set -l words (__upkg_words)
    set -l position $argv[1]
    test (count $words) -ge $position; or return 1
    for name in $argv[2..-1]
        string match -q -- "$words[$position]*" $name; and return 0
    end
    return 1
end

# Catalog ids with descriptions, and the system's package names.
function __upkg_packages
    set -l word (commandline -ct)
    upkg -o text catalog ids -d $word 2>/dev/null
    upkg -o text names $argv $word 2>/dev/null
end

complete -c upkg -f
complete -c upkg -n '__upkg_count 0' -s h -d 'Show the help'
complete -c upkg -n '__upkg_count 0' -s n -d 'Dry run: print the commands that change the system'
complete -c upkg -n '__upkg_count 0' -s V -d 'Print the version'
complete -c upkg -n '__upkg_count 0' -s o -x -a 'human\t"Aligned, colored tables" text\t"Tab-separated fields" json\t"An array of objects"' -d 'Output format'

set -l top '__upkg_count 0'
complete -c upkg -n $top -a install -d 'Install packages'
complete -c upkg -n $top -a remove -d 'Remove packages and their unneeded dependencies'
complete -c upkg -n $top -a update -d 'Sync the package lists and upgrade everything'
complete -c upkg -n $top -a search -d 'Search the package lists'
complete -c upkg -n $top -a info -d 'Describe packages'
complete -c upkg -n $top -a files -d 'List the files of installed packages'
complete -c upkg -n $top -a owner -d 'Print the package that owns a file or command'
complete -c upkg -n $top -a version -d 'Print the versions of installed packages'
complete -c upkg -n $top -a names -d 'Print package names, for completion'
complete -c upkg -n $top -a prune -d 'Remove downloaded packages from the package cache'
complete -c upkg -n $top -a autoremove -d 'Remove dependencies nothing needs any more'
complete -c upkg -n $top -a group -d 'List, show, or install groups'
complete -c upkg -n $top -a catalog -d 'Show, search, check, update, sync, or clean the catalog'
complete -c upkg -n $top -a help -d 'Show the help'

# Packages: installable for install, info, and search; installed for remove,
# files, and version.
complete -c upkg -n '__upkg_word 1 install info search' -a '(__upkg_packages)'
complete -c upkg -n '__upkg_word 1 install' -s f -d 'Reinstall, and build AUR packages again'
complete -c upkg -n '__upkg_word 1 search' -s i -d 'Installed packages only'
complete -c upkg -n '__upkg_count 0' -s c -x -d 'Columns to print, separated by commas'
complete -c upkg -n '__upkg_word 1 remove files version' -a '(__upkg_packages -i)'
complete -c upkg -n '__upkg_word 1 owner' -F -a '(__fish_complete_command)'
complete -c upkg -n '__upkg_word 1 names' -s i -d 'Installed packages only'
complete -c upkg -n '__upkg_word 1 prune' -s a -d 'Remove every cached package'
complete -c upkg -n '__upkg_word 1 prune' -s k -x -a '0 1 2 3' -d 'On Arch, versions of each package to keep'
complete -c upkg -n '__upkg_word 1 prune' -s u -d 'On Arch, remove only uninstalled packages'

# Groups.
set -l group '__upkg_word 1 group; and __upkg_count 1'
complete -c upkg -n $group -a install -d 'Install the packages of groups'
complete -c upkg -n $group -a list -d 'Print the package names of groups'
complete -c upkg -n $group -a show -d 'Print the catalog rows of groups'
complete -c upkg -n '__upkg_word 1 group; and __upkg_word 2 install list show' \
    -a '(upkg -o text group 2>/dev/null | cut -f1)'
complete -c upkg -n '__upkg_word 1 group; and __upkg_word 2 list' -s s -x \
    -a 'arch aur void debian fedora openbsd' -d 'The column to print'

# The catalog.
set -l catalog '__upkg_word 1 catalog; and __upkg_count 1'
complete -c upkg -n $catalog -a show -d 'Print catalog rows'
complete -c upkg -n $catalog -a search -d 'Print the ids matching a term'
complete -c upkg -n $catalog -a ids -d 'Print the ids'
complete -c upkg -n $catalog -a check -d 'Check the package files'
complete -c upkg -n $catalog -a update -d 'Fill the details of package files'
complete -c upkg -n $catalog -a rank -d 'Rank the package files by popularity'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 rank' -a '(__fish_complete_directories)'
complete -c upkg -n $catalog -a sync -d 'Download the latest catalog and refresh it'
complete -c upkg -n $catalog -a schedule -d 'Turn the daily sync on or off'
complete -c upkg -n $catalog -a clean -d 'Remove expired entries from the cache'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 show' \
    -a '(upkg -o text catalog ids -d (commandline -ct) 2>/dev/null)'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 ids' -s d -d 'With each description'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 update' -s f -d 'Overwrite fields that have a value'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 update' -s j -x -a '1 2 4 8 16' -d 'Packages to fetch at once'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 update' -a '(__fish_complete_directories)'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 clean' -s a -d 'Remove the whole cache'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 sync' -s f -d 'Download even when unchanged'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 sync' -s l -d 'Ask only the package manager'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 sync' -s v -d 'Print every package and change'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 sync' -s j -x -a '1 2 4 8 16' -d 'Packages to refresh at once'
complete -c upkg -n '__upkg_word 1 catalog; and __upkg_word 2 schedule; and __upkg_count 2' -x -a 'on\t"Turn the daily sync on" off\t"Turn the daily sync off" status\t"Print its state"'
