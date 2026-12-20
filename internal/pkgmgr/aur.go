package pkgmgr

import (
	"bytes"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/popularity"
	"github.com/sobh/upkg/internal/web"
)

// aurRPC is the AUR's API.
const aurRPC = "https://aur.archlinux.org/rpc/v5"

// aur asks the AUR's API.
type aur struct{ client *http.Client }

func newAUR() *aur { return &aur{client: web.Quick} }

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
	var answer struct {
		Results []aurPackage `json:"results"`
	}
	if web.JSON(a.client, address, &answer) != nil {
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

// searchDump is Search from the AUR's dump that catalog sync keeps,
// aur.tsv, with its descriptions: the packages whose name or description
// has the term, ignoring ASCII case, as the API matches. It reports false
// when the dump is missing or lacks the descriptions, which an older upkg
// left out.
func searchDump(file, term string) ([]aurPackage, bool) {
	if !popularity.HasDescriptions(file) {
		return nil, false
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, false
	}
	if !plainTerm.MatchString(term) {
		return nil, true
	}
	needle := string(lowerASCII([]byte(term)))
	lower := lowerASCII(data)
	var found []aurPackage
	for start := 0; start < len(data); {
		end := bytes.IndexByte(data[start:], '\n')
		if end < 0 {
			end = len(data)
		} else {
			end += start
		}
		line, lowerLine := data[start:end], lower[start:end]
		start = end + 1
		// The lines with the term anywhere first, as grep picks them.
		if !bytes.Contains(lowerLine, []byte(needle)) {
			continue
		}
		f := strings.Split(string(line), "\t")
		if len(f) < popularity.AURFields {
			continue
		}
		low := strings.Split(string(lowerLine), "\t")
		if !strings.Contains(low[0], needle) && !strings.Contains(low[6], needle) {
			continue
		}
		p := aurPackage{Name: f[0], Version: f[3], URL: f[5], Description: f[6]}
		p.NumVotes, _ = strconv.Atoi(f[1])
		p.Popularity, _ = strconv.ParseFloat(f[2], 64)
		if f[4] != "" {
			// The dump has no date, only that it is flagged.
			p.OutOfDate = new(int64)
		}
		found = append(found, p)
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].Popularity != found[j].Popularity {
			return found[i].Popularity > found[j].Popularity
		}
		return found[i].Name < found[j].Name
	})
	return found, true
}

// lowerASCII returns text with its ASCII letters lowercase, as awk's
// tolower in the C locale: the same length, unlike bytes.ToLower.
func lowerASCII(text []byte) []byte {
	out := make([]byte, len(text))
	for i, c := range text {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		out[i] = c
	}
	return out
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
