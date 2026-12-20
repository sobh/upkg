package update

import (
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"strings"

	"github.com/sobh/upkg/internal/web"
)

// forge is what a repository's host says of it.
type forge struct{ description, homepage, language, license, stars string }

// repository is a repository in GitHub's, Codeberg's (Gitea's), and
// GitLab's answers: each fills its own fields.
type repository struct {
	Description string `json:"description"`
	Homepage    string `json:"homepage"` // GitHub
	Website     string `json:"website"`  // Codeberg
	Language    string `json:"language"` // GitHub, Codeberg
	License     *struct {
		SPDX string `json:"spdx_id"`
	} `json:"license"` // GitHub
	Licenses    []string `json:"licenses"`         // Codeberg
	GitHubStars *int     `json:"stargazers_count"` // GitHub
	GiteaStars  *int     `json:"stars_count"`      // Codeberg
	GitLabStars *int     `json:"star_count"`       // GitLab
}

// api returns a way to ask a repository's host about it, by the path
// after the repository's API address, such as "/languages", and whether
// the host counts its languages in bytes; nil for a host upkg cannot ask.
func (u *Updater) api(repo string) (get func(suffix string, into any) bool, bytes bool) {
	switch {
	case strings.HasPrefix(repo, "https://github.com/"):
		path := "repos/" + strings.TrimPrefix(repo, "https://github.com/")
		return func(suffix string, into any) bool { return u.github(path+suffix, into) }, true
	case strings.HasPrefix(repo, "https://codeberg.org/"):
		base := "https://codeberg.org/api/v1/repos/" + strings.TrimPrefix(repo, "https://codeberg.org/")
		return func(suffix string, into any) bool { return web.JSON(u.http, base+suffix, into) == nil }, true
	case strings.HasPrefix(repo, "https://git.sr.ht/"):
		return nil, false
	case strings.HasPrefix(repo, "https://"):
		// GitLab counts its languages in percent.
		base := gitlabProject(repo)
		return func(suffix string, into any) bool { return web.JSON(u.http, base+suffix, into) == nil }, false
	}
	return nil, false
}

// github asks GitHub's API: with gh when it is logged in, else without a
// token.
func (u *Updater) github(path string, into any) bool {
	if u.githubWith == "gh" {
		out, err := exec.Command("gh", "api", path).Output()
		return err == nil && json.Unmarshal(out, into) == nil
	}
	return web.JSON(u.http, "https://api.github.com/"+path, into) == nil
}

// forgeInfo returns what a repository's host says of it, and the lines of
// its largest language: its bytes over bytesPerLine.
func (u *Updater) forgeInfo(repo string) (f forge, loc string) {
	get, bytes := u.api(repo)
	if get == nil {
		return forge{}, ""
	}
	var r repository
	if get("", &r) {
		f = forge{description: firstLine(r.Description), homepage: r.Homepage + r.Website,
			language: r.Language, license: strings.Join(r.Licenses, " ")}
		if r.License != nil && r.License.SPDX != "NOASSERTION" {
			f.license = r.License.SPDX
		}
		for _, stars := range []*int{r.GitHubStars, r.GiteaStars, r.GitLabStars} {
			if stars != nil {
				f.stars = fmt.Sprint(*stars)
			}
		}
	}
	var languages map[string]float64
	if !get("/languages", &languages) {
		return f, ""
	}
	if f.language == "" {
		f.language = largest(languages)
	}
	if !bytes {
		return f, ""
	}
	if lines := int(math.Floor(languages[largest(languages)] / bytesPerLine)); lines > 0 {
		loc = fmt.Sprint(lines)
	}
	return f, loc
}

// firstLine returns a description's first line that is not blank: GitLab's
// may run on for paragraphs, which a package file's field cannot hold.
func firstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(strings.ReplaceAll(line, "\t", " ")); line != "" {
			return line
		}
	}
	return ""
}

// gitlabProject returns a GitLab repository's API address.
func gitlabProject(repo string) string {
	host, path, _ := strings.Cut(strings.TrimPrefix(repo, "https://"), "/")
	return "https://" + host + "/api/v4/projects/" + strings.ReplaceAll(path, "/", "%2F")
}

// largest returns the language with the most bytes, or percent; the first
// by name of a tie.
func largest(languages map[string]float64) string {
	best, most := "", -1.0
	for name, size := range languages {
		if size > most || (size == most && name < best) {
			best, most = name, size
		}
	}
	return best
}
