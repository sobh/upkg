package pkgmgr

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sobh/upkg/internal/system"
)

// namesDays is how long a list of installable names is kept.
const namesDays = 1

// arch is Arch Linux: pacman, and the AUR through yay or paru.
type arch struct {
	env Env
	aur *aur
}

func (b *arch) Install(r *system.Runner, names []string, reinstall bool) error {
	if reinstall {
		return r.RunRoot(append([]string{"pacman", "-S"}, names...)...)
	}
	return r.RunRoot(append([]string{"pacman", "-S", "--needed"}, names...)...)
}

// InstallAUR installs AUR packages with yay or paru, which run as the user
// and ask for root themselves; reinstalling builds them again from fresh
// build files, so that a -git package builds from its latest commit.
func (b *arch) InstallAUR(r *system.Runner, names []string, reinstall bool) error {
	helper := b.Helper()
	if helper == "" {
		if !r.DryRun {
			return &Problem{"yay or paru is needed for the AUR packages: " + strings.Join(names, " "), 2}
		}
		helper = "yay"
	} else if _, err := b.env.LookPath(helper); err != nil && !r.DryRun {
		return &Problem{fmt.Sprintf("The AUR helper '%s' is not installed.", helper), 2}
	}
	if reinstall {
		return r.Run(append([]string{helper, "-S", "--rebuild", "--redownload"}, names...)...)
	}
	return r.Run(append([]string{helper, "-S", "--needed"}, names...)...)
}

// Helper returns the AUR helper: UPKG_AUR_HELPER, else the first installed
// of yay and paru, else "".
func (b *arch) Helper() string {
	if helper := b.env.Settings["UPKG_AUR_HELPER"]; helper != "" {
		return helper
	}
	for _, helper := range []string{"yay", "paru"} {
		if _, err := b.env.LookPath(helper); err == nil {
			return helper
		}
	}
	return ""
}

func (b *arch) Remove(r *system.Runner, names []string) error {
	return r.RunRoot(append([]string{"pacman", "-Rsn"}, names...)...)
}

// Update updates with yay or paru when one is there, so that AUR packages
// update too, and with --devel -git ones from their latest commits; else
// with pacman.
func (b *arch) Update(r *system.Runner) error {
	if helper := b.Helper(); helper != "" {
		if _, err := b.env.LookPath(helper); err == nil {
			return r.Run(helper, "-Syu", "--devel")
		}
	}
	return r.RunRoot("pacman", "-Syu")
}

// pacmanSearch matches a pacman -Ss result's first line: repo/name
// version, then maybe groups and [installed].
var pacmanSearch = regexp.MustCompile(`^([^/ ]+)/(\S+) (\S+)`)

// Search returns pacman's results, then the AUR's.
func (b *arch) Search(term string) (Records, error) {
	out, err := query("pacman", "-Ss", term)
	records := parsePacmanSearch(out)
	installed := map[string]bool{}
	found := b.aur.Search(term)
	if len(found) > 0 {
		for _, name := range b.Installed() {
			installed[name] = true
		}
		err = nil
	}
	for _, p := range found {
		yes := "no"
		if installed[p.Name] {
			yes = "yes"
		}
		records = append(records, []string{
			p.Name, p.Version, "aur", yes, oneLine(p.Description), "", "",
			strconv.Itoa(p.NumVotes), popularity(p.Popularity), flagged(p),
		})
	}
	return records, err
}

func parsePacmanSearch(out string) Records {
	var records Records
	var repo, name, version, installed string
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, " ") {
			m := pacmanSearch.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			repo, name, version = m[1], m[2], m[3]
			installed = "no"
			if strings.Contains(line, "[installed") {
				installed = "yes"
			}
			continue
		}
		records = append(records, []string{name, version, repo, installed, strings.TrimLeft(line, " ")})
	}
	return records
}

// Info returns the repositories' packages from pacman, the others from the
// AUR.
func (b *arch) Info(names []string) (Records, error) {
	var repo, others []string
	for _, name := range names {
		if b.Has(name) {
			repo = append(repo, name)
		} else {
			others = append(others, name)
		}
	}
	var records Records
	var failed error
	if len(repo) > 0 {
		out, err := query(append([]string{"pacman", "-Si"}, repo...)...)
		records = parsePacmanInfo(out)
		failed = err
	}
	if len(others) > 0 {
		found := map[string]bool{}
		for _, p := range b.aur.Info(others) {
			found[p.Name] = true
			// Dependencies without their versions, as pacman lists them.
			var depends []string
			for _, d := range p.Depends {
				if cut := strings.IndexAny(d, "<>="); cut >= 0 {
					d = d[:cut]
				}
				depends = append(depends, d)
			}
			records = append(records, []string{
				p.Name, p.Version, "aur", "", strings.Join(p.License, " "), p.URL,
				strings.Join(depends, " "), oneLine(p.Description), "", "",
				strconv.Itoa(p.NumVotes), popularity(p.Popularity), flagged(p),
			})
		}
		for _, name := range others {
			if !found[name] {
				fmt.Fprintf(os.Stderr, "upkg: error: No package named %s in the repositories or the AUR.\n", name)
				failed = Status(1)
			}
		}
	}
	return records, failed
}

// parsePacmanInfo reads pacman -Si's blocks: "Key : value" lines, values
// continued on indented lines; None is empty.
func parsePacmanInfo(out string) Records {
	var records Records
	fields := map[string]string{}
	last := ""
	flush := func() {
		if fields["Name"] != "" {
			records = append(records, []string{
				fields["Name"], fields["Version"], fields["Repository"],
				mib(fields["Installed Size"]), fields["Licenses"], fields["URL"],
				fields["Depends On"], fields["Description"],
			})
		}
		fields = map[string]string{}
	}
	spaces := regexp.MustCompile(`  +`)
	for _, line := range strings.Split(out, "\n") {
		switch {
		case line == "":
			flush()
		case strings.HasPrefix(line, " "):
			fields[last] += " " + strings.TrimLeft(line, " ")
		case isLetter(line[0]):
			key, value, _ := strings.Cut(line, ":")
			key = strings.TrimRight(key, " ")
			value = spaces.ReplaceAllString(strings.TrimPrefix(value, " "), " ")
			if value == "None" {
				value = ""
			}
			fields[key] = value
			last = key
		}
	}
	flush()
	return records
}

func isLetter(c byte) bool { return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' }

func (b *arch) Version(names []string) (Records, error) {
	out, err := query(append([]string{"pacman", "-Q"}, names...)...)
	return columns(out, 2), err
}

func (b *arch) Files(names []string) (Records, error) {
	out, err := query(append([]string{"pacman", "-Ql"}, names...)...)
	return columns(out, 2), err
}

var pacmanOwner = regexp.MustCompile(`^(.*) is owned by (\S+) (.*)$`)

func (b *arch) Owner(path string) (Records, error) {
	out, err := query("pacman", "-Qo", path)
	var records Records
	for _, line := range lines(out) {
		if m := pacmanOwner.FindStringSubmatch(line); m != nil {
			records = append(records, []string{m[1], m[2], m[3]})
		}
	}
	return records, err
}

func (b *arch) Installed() []string {
	out, _ := quiet("pacman", "-Qq")
	return uniqueSorted(lines(out))
}

// Available returns pacman's and the AUR's package names, from a list
// kept for namesDays in the cache.
func (b *arch) Available() []string {
	return cachedNames(b.env.Cache, "arch", func() []string {
		out, _ := quiet("pacman", "-Slq")
		names := lines(out)
		return append(names, b.aurNames()...)
	})
}

// aurNames returns every AUR package's name, from its list.
func (b *arch) aurNames() []string {
	request, err := http.NewRequest("GET", "https://aur.archlinux.org/packages.gz", nil)
	if err != nil {
		return nil
	}
	request.Header.Set("User-Agent", b.env.UserAgent)
	response, err := b.aur.client.Do(request)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil
	}
	var reader io.Reader = response.Body
	// The list may come compressed, or decompressed by the transport.
	buffered := bufio.NewReader(response.Body)
	if magic, err := buffered.Peek(2); err == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		gz, err := gzip.NewReader(buffered)
		if err != nil {
			return nil
		}
		defer gz.Close()
		reader = gz
	} else {
		reader = buffered
	}
	var names []string
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		if line := scanner.Text(); line != "" && !strings.HasPrefix(line, "#") {
			names = append(names, line)
		}
	}
	if scanner.Err() != nil {
		return nil
	}
	return names
}

// Upgradable returns pacman -Qu's packages and the AUR packages whose
// version in the AUR's dump, kept by catalog sync, is newer.
func (b *arch) Upgradable() []string {
	out, _ := quiet("pacman", "-Qu")
	var names []string
	for _, line := range lines(out) {
		names = append(names, strings.Fields(line)[0])
	}
	latest := map[string]string{}
	if dump, err := os.ReadFile(filepath.Join(b.env.Cache, "popularity", "aur.tsv")); err == nil {
		for _, line := range lines(string(dump)) {
			if f := strings.Split(line, "\t"); len(f) >= 4 {
				latest[f[0]] = f[3]
			}
		}
	}
	if len(latest) > 0 {
		if _, err := b.env.LookPath("vercmp"); err == nil {
			foreign, _ := quiet("pacman", "-Qm")
			for _, line := range lines(foreign) {
				f := strings.Fields(line)
				if len(f) < 2 || latest[f[0]] == "" || latest[f[0]] == f[1] {
					continue
				}
				if order, ok := quiet("vercmp", f[1], latest[f[0]]); ok && strings.HasPrefix(strings.TrimSpace(order), "-") {
					names = append(names, f[0])
				}
			}
		}
	}
	return names
}

func (b *arch) Has(name string) bool {
	_, ok := quiet("pacman", "-Si", "--", name)
	return ok
}

// HasAUR reports whether the AUR has a package of the name.
func (b *arch) HasAUR(name string) bool { return b.aur.Has(name) }

// Prune removes downloaded packages with paccache, from pacman-contrib,
// keeping 3 versions of each, else with pacman.
func (b *arch) Prune(r *system.Runner, p PruneOptions) error {
	if _, err := b.env.LookPath("paccache"); err == nil {
		switch {
		case p.All:
			return r.RunRoot("paccache", "-rk0")
		case p.Uninstalled:
			keep := p.Keep
			if keep == "" {
				keep = "0"
			}
			return r.RunRoot("paccache", "-ruk"+keep)
		}
		keep := p.Keep
		if keep == "" {
			keep = "3"
		}
		return r.RunRoot("paccache", "-rk"+keep)
	}
	b.env.Info("paccache, from pacman-contrib, is missing: using pacman.")
	if p.All {
		return r.RunRoot("pacman", "-Scc")
	}
	// Removes the packages that are not installed.
	return r.RunRoot("pacman", "-Sc")
}

func (b *arch) Autoremove(r *system.Runner) error {
	// pacman -Qdtq fails when there are none.
	out, _ := quiet("pacman", "-Qdtq")
	orphans := lines(out)
	if len(orphans) == 0 {
		b.env.Info("No orphaned packages.")
		return nil
	}
	return r.RunRoot(append([]string{"pacman", "-Rns"}, orphans...)...)
}

// columns splits each line into its first n space-separated fields.
func columns(out string, n int) Records {
	var records Records
	for _, line := range lines(out) {
		f := strings.Fields(line)
		if len(f) >= n {
			records = append(records, f[:n])
		}
	}
	return records
}

// cachedNames returns a list of names kept in the cache for namesDays, or
// made by list when it is older or missing; a list that cannot be kept is
// returned all the same.
func cachedNames(cache, system string, list func() []string) []string {
	file := filepath.Join(cache, "names", system)
	if info, err := os.Stat(file); err == nil && info.Size() > 0 &&
		time.Since(info.ModTime()) < namesDays*24*time.Hour {
		if data, err := os.ReadFile(file); err == nil {
			return lines(string(data))
		}
	}
	names := uniqueSorted(list())
	if len(names) > 0 && writable(filepath.Dir(file)) {
		part := file + ".part"
		// Readable by everyone, whatever the umask: other users read it.
		if os.WriteFile(part, []byte(strings.Join(names, "\n")+"\n"), 0o644) == nil &&
			os.Chmod(part, 0o644) == nil {
			os.Rename(part, file)
		}
	}
	return names
}

// writable reports whether this user may write a directory of the cache:
// only the cache's owner writes to it.
func writable(dir string) bool {
	root := filepath.Dir(dir)
	info, err := os.Stat(root)
	if err != nil || !ownedByMe(info) {
		return false
	}
	if os.MkdirAll(dir, 0o755) != nil {
		return false
	}
	test, err := os.CreateTemp(dir, ".write")
	if err != nil {
		return false
	}
	test.Close()
	os.Remove(test.Name())
	return true
}

// Problem is a failure upkg reports itself; Code is the exit code.
type Problem struct {
	Message string
	Code    int
}

func (p *Problem) Error() string { return p.Message }
