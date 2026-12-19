package pkgmgr

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

// aurRPC is the AUR's API.
const aurRPC = "https://aur.archlinux.org/rpc/v5"

// aur asks the AUR's API.
type aur struct {
	client    *http.Client
	userAgent string
}

func newAUR(userAgent string) *aur {
	return &aur{client: &http.Client{Timeout: 30 * time.Second}, userAgent: userAgent}
}

// aurPackage is a package in the AUR's answers.
type aurPackage struct {
	Name        string   `json:"Name"`
	Version     string   `json:"Version"`
	Description string   `json:"Description"`
	URL         string   `json:"URL"`
	License     []string `json:"License"`
	Depends     []string `json:"Depends"`
	NumVotes    int      `json:"NumVotes"`
	Popularity  float64  `json:"Popularity"`
	OutOfDate   *int64   `json:"OutOfDate"`
}

// get asks the AUR's API, nil when it cannot answer.
func (a *aur) get(path string, query url.Values) []aurPackage {
	address := aurRPC + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	request, err := http.NewRequest("GET", address, nil)
	if err != nil {
		return nil
	}
	request.Header.Set("User-Agent", a.userAgent)
	response, err := a.client.Do(request)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil
	}
	var answer struct {
		Results []aurPackage `json:"results"`
	}
	if json.NewDecoder(response.Body).Decode(&answer) != nil {
		return nil
	}
	return answer.Results
}

// plainTerm matches the terms the AUR's search takes: not a regular
// expression, nor a single character.
var plainTerm = regexp.MustCompile(`^[A-Za-z0-9@._+-]{2,}$`)

// Search returns the AUR's packages whose name or description has the
// term, most popular first.
func (a *aur) Search(term string) []aurPackage {
	if !plainTerm.MatchString(term) {
		return nil
	}
	found := a.get("/search/"+url.PathEscape(term), url.Values{"by": {"name-desc"}})
	sort.SliceStable(found, func(i, j int) bool { return found[i].Popularity > found[j].Popularity })
	return found
}

// Info returns the AUR's packages of the names.
func (a *aur) Info(names []string) []aurPackage {
	if len(names) == 0 {
		return nil
	}
	return a.get("/info", url.Values{"arg[]": names})
}

// Has reports whether the AUR has a package of the name.
func (a *aur) Has(name string) bool {
	return len(a.Info([]string{name})) > 0
}

// aurPopularity writes the AUR's popularity to two decimals, as the shell
// version's jq does: 2.559136 as 2.56, 3 as 3.
func aurPopularity(p float64) string {
	rounded := math.Round(p*100) / 100
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", rounded), "0"), ".")
}

func flagged(p aurPackage) string {
	if p.OutOfDate != nil {
		return "flagged"
	}
	return ""
}

// oneLine replaces tabs and newlines with spaces.
func oneLine(text string) string {
	return strings.NewReplacer("\t", " ", "\n", " ").Replace(text)
}
