package pkgmgr

// Where a package comes from, the same on every system: the system's own
// repositories, the community's recipes, or this machine alone.
const (
	Official  = "official"
	Community = "community"
	Local     = "local"
)

// Origin returns where a package comes from on a system, by its
// repository: on Arch, the AUR is the community's, local, installed by
// hand from no repository, this machine's, and any repository pacman
// knows the system's own. "" when it cannot tell.
func Origin(system, repository string) string {
	if repository == "" {
		return ""
	}
	switch system {
	case "arch":
		switch repository {
		case "aur":
			return Community
		case "local":
			return Local
		}
		return Official
	}
	return ""
}
