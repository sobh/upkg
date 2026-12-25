package pkgmgr

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/sobh/upkg/internal/cache"
	"github.com/sobh/upkg/internal/system"
	"github.com/sobh/upkg/internal/web"
)

// namesDays is how long a list of installable names is kept.
const namesDays = 1

// arch is Arch Linux: pacman, and the AUR through yay or paru.
type arch struct {
	env Env
	aur *aur

	snapshotData []byte // the snapshot of pacman's package lists, once read
	snapshotRead bool   // whether the snapshot was read
}

func (b *arch) Install(r *system.Runner, names []string, o InstallOptions) error {
	args := []string{"pacman", "-S"}
	if !o.Reinstall {
		args = append(args, "--needed")
	}
	if o.AsDeps {
		args = append(args, "--asdeps")
	}
	return r.RunRoot(append(args, names...)...)
}

// InstallAUR installs AUR packages with yay or paru, which run as the user
// and ask for root themselves; reinstalling builds them again from fresh
// build files, so that a -git package builds from its latest commit.
func (b *arch) InstallAUR(r *system.Runner, names []string, o InstallOptions) error {
	helper := b.Helper()
	if helper == "" {
		if !r.DryRun {
			return &Problem{"yay or paru is needed for the AUR packages: " + strings.Join(names, " "), 2}
		}
		helper = "yay"
	} else if _, err := b.env.LookPath(helper); err != nil && !r.DryRun {
		return &Problem{fmt.Sprintf("The AUR helper '%s' is not installed.", helper), 2}
	}
	args := []string{helper, "-S", "--needed"}
	if o.Reinstall {
		args = []string{helper, "-S", "--rebuild", "--redownload"}
	}
	if o.AsDeps {
		args = append(args, "--asdeps")
	}
	return r.Run(append(args, names...)...)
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

// Remove removes with pacman -Rsn, and with cascade -Rsnc, which removes
// the packages that depend on them too.
func (b *arch) Remove(r *system.Runner, names []string, cascade bool) error {
	flags := "-Rsn"
	if cascade {
		flags = "-Rsnc"
	}
	return r.RunRoot(append([]string{"pacman", flags}, names...)...)
}

// Mark changes the install reason with pacman -D.
func (b *arch) Mark(r *system.Runner, names []string, asDeps bool) error {
	reason := "--asexplicit"
	if asDeps {
		reason = "--asdeps"
	}
	return r.RunRoot(append([]string{"pacman", "-D", reason}, names...)...)
}

// Dependents reads the Required By of pacman -Qi.
func (b *arch) Dependents(names []string) []string {
	out, _ := quiet(append([]string{"pacman", "-Qi"}, names...)...)
	wanted := setOf(names)
	var found []string
	for _, line := range lines(out) {
		key, value, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(key) != "Required By" {
			continue
		}
		for _, name := range strings.Fields(value) {
			if name != "None" && !wanted[name] {
				found = append(found, name)
			}
		}
	}
	return uniqueSorted(found)
}

// Upgrade upgrades with yay or paru when one is there, so that AUR packages
// upgrade too, and with --devel -git ones from their latest commits; else
// with pacman.
// Upgrade upgrades the repositories' packages with pacman, which does not
// ask again once confirmed, then the AUR's with the helper, which builds
// them, after asking itself. Unconfirmed, the helper does both, as it can,
// or pacman the repositories' alone.
func (b *arch) Upgrade(r *system.Runner, o UpgradeOptions) error {
	if !o.Confirmed && o.Repos && o.Builds {
		if helper := b.helper(); helper != "" {
			return r.Run(helper, "-Syu", "--devel")
		}
	}
	if o.Repos {
		if err := r.RunRoot(yesIf(o.Confirmed, "pacman", "-Syu")...); err != nil {
			return err
		}
	}
	if o.Builds {
		return b.UpgradeBuilds(r)
	}
	return nil
}

// helper returns the AUR helper when it is installed, else "".
func (b *arch) helper() string {
	if helper := b.Helper(); helper != "" {
		if _, err := b.env.LookPath(helper); err == nil {
			return helper
		}
	}
	return ""
}

// pacmanSearch matches a pacman -Ss result's first line: repo/name
// version, then maybe groups and [installed].
var pacmanSearch = regexp.MustCompile(`^([^/ ]+)/(\S+) (\S+)`)

// Search returns the repositories' packages, from the snapshot, else
// pacman, then the AUR's.
func (b *arch) Search(term string) (Records, error) {
	// The AUR is asked while pacman searches.
	aurFound := make(chan []aurPackage, 1)
	go func() { aurFound <- b.aurSearch(term) }()
	records, ok, err := b.searchSnapshot(term)
	if !ok {
		var out string
		out, err = query("pacman", "-Ss", term)
		records = parsePacmanSearch(out)
	}
	installed := map[string]bool{}
	found := <-aurFound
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
			strconv.Itoa(p.NumVotes), aurPopularity(p.Popularity), flagged(p),
		})
	}
	return records, err
}

// aurSearch returns the AUR's packages with the term: from the AUR's dump
// that catalog sync keeps, else, without its descriptions, from the AUR's
// API.
func (b *arch) aurSearch(term string) []aurPackage {
	if found, ok := searchDump(b.aurDump(), term); ok {
		return found
	}
	return b.aur.Search(term)
}

// aurDump returns the AUR's dump that catalog sync keeps, aur.tsv.
func (b *arch) aurDump() string {
	return filepath.Join(b.env.Cache, "popularity", "aur.tsv")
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

// Info returns the repositories' packages from the snapshot, else pacman,
// the others from the AUR.
func (b *arch) Info(names []string) (Records, error) {
	var records Records
	if data := b.snapshot(); data != nil {
		// The first repository's, in the order asked for, as pacman -Si.
		first := firstRows(snapshotRows(data, names))
		printed := map[string]bool{}
		for _, name := range names {
			if row, ok := first[name]; ok && !printed[name] {
				printed[name] = true
				records = append(records, append([]string(nil), row[:8]...))
			}
		}
	} else {
		// One pacman -Si for every name: those it does not know are the
		// AUR's.
		out, _ := quiet(append([]string{"pacman", "-Si", "--"}, names...)...)
		records = parsePacmanInfo(out)
	}
	inRepo := map[string]bool{}
	for _, r := range records {
		inRepo[r[0]] = true
	}
	var others []string
	for _, name := range names {
		if !inRepo[name] {
			others = append(others, name)
		}
	}
	var failed error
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
				strconv.Itoa(p.NumVotes), aurPopularity(p.Popularity), flagged(p),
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
	for _, fields := range pacmanBlocks(out) {
		records = append(records, []string{
			fields["Name"], fields["Version"], fields["Repository"],
			bytesOf(fields["Installed Size"]), fields["Licenses"], fields["URL"],
			fields["Depends On"], fields["Description"],
		})
	}
	return records
}

// pacmanBlocks returns each "Key : value" block of pacman -Si or -Qi, a
// package's, as a map; a value wrapped onto more lines is joined, and None
// is empty.
func pacmanBlocks(out string) []map[string]string {
	var blocks []map[string]string
	fields := map[string]string{}
	last := ""
	flush := func() {
		if fields["Name"] != "" {
			blocks = append(blocks, fields)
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
	return blocks
}

func isLetter(c byte) bool { return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' }

// pacmanDB is pacman's database directory.
var pacmanDB = "/var/lib/pacman"

// Inventory reads pacman's local database, each package's desc file, whose
// %REASON% is 1 for a dependency. The repository is the first that has the
// package, from the snapshot, else pacman -Sl; else aur when the AUR's dump
// has it, else local.
func (b *arch) Inventory(names []string) (Records, error) {
	dir := filepath.Join(pacmanDB, "local")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var records Records
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(dir, entry.Name(), "desc"))
		if err != nil {
			continue
		}
		desc := descFields(data)
		explicit := "yes"
		if desc["REASON"] == "1" {
			explicit = "no"
		}
		records = append(records, []string{desc["NAME"], desc["VERSION"], "", desc["SIZE"], explicit, desc["DESC"]})
	}
	records, err = pick(records, names)
	repositories := b.repositories(records)
	for _, record := range records {
		record[2] = repositories[record[0]]
	}
	return records, err
}

// descFields returns the first value of each %KEY% of a desc file.
func descFields(data []byte) map[string]string {
	fields := map[string]string{}
	key := ""
	for _, line := range strings.Split(string(data), "\n") {
		switch {
		case strings.HasPrefix(line, "%") && strings.HasSuffix(line, "%") && len(line) > 2:
			key = line[1 : len(line)-1]
		case key != "" && line != "":
			fields[key] = line
			key = ""
		}
	}
	return fields
}

// repositories returns the repository of each record's package: the first
// sync database's, else aur or local.
func (b *arch) repositories(records Records) map[string]string {
	names := make([]string, len(records))
	for i, record := range records {
		names[i] = record[0]
	}
	repositories := map[string]string{}
	if data := b.snapshot(); data != nil {
		for name, row := range firstRows(snapshotRows(data, names)) {
			repositories[name] = row[2]
		}
	} else {
		out, _ := quiet("pacman", "-Sl")
		for _, line := range lines(out) {
			if f := strings.Fields(line); len(f) >= 2 && repositories[f[1]] == "" {
				repositories[f[1]] = f[0]
			}
		}
	}
	var foreign []string
	for _, name := range names {
		if repositories[name] == "" {
			foreign = append(foreign, name)
		}
	}
	inAUR := aurHas(b.aurDump(), foreign)
	for _, name := range foreign {
		repositories[name] = "local"
		if inAUR[name] {
			repositories[name] = "aur"
		}
	}
	return repositories
}

// aurHas returns which of the names the AUR's dump lists.
func aurHas(dump string, names []string) map[string]bool {
	has := map[string]bool{}
	if len(names) == 0 {
		return has
	}
	data, err := os.ReadFile(dump)
	if err != nil {
		return has
	}
	wanted := setOf(names)
	for _, line := range lines(string(data)) {
		if name, _, ok := strings.Cut(line, "\t"); ok && wanted[name] {
			has[name] = true
		}
	}
	return has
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

// Available returns pacman's and the AUR's package names, from files kept
// current, so that completing is quick: the snapshot, else pacman -Slq, and
// the AUR's dump that catalog sync keeps, else the AUR's list.
func (b *arch) Available() []string { return b.AvailableWith("") }

// AvailableWith returns the names Available does that start with a prefix:
// only their lines are split, which keeps completing a word quick.
func (b *arch) AvailableWith(prefix string) []string {
	var names []string
	if data := b.snapshot(); data != nil {
		names = firstFields(data, prefix)
	} else {
		out, _ := quiet("pacman", "-Slq")
		names = withPrefix(lines(out), prefix)
	}
	if data, err := os.ReadFile(b.aurDump()); err == nil && len(data) > 0 {
		names = append(names, firstFields(data, prefix)...)
	} else {
		names = append(names, withPrefix(b.aurNames(), prefix)...)
	}
	return uniqueSorted(names)
}

// withPrefix returns the names that start with a prefix.
func withPrefix(names []string, prefix string) []string {
	var kept []string
	for _, name := range names {
		if strings.HasPrefix(name, prefix) {
			kept = append(kept, name)
		}
	}
	return kept
}

// firstFields returns each line's first tab-separated field, of the lines
// that start with a prefix.
func firstFields(data []byte, prefix string) []string {
	start := []byte(prefix)
	var fields []string
	for len(data) > 0 {
		line := data
		if end := bytes.IndexByte(data, '\n'); end >= 0 {
			line, data = data[:end], data[end+1:]
		} else {
			data = nil
		}
		if !bytes.HasPrefix(line, start) {
			continue
		}
		if tab := bytes.IndexByte(line, '\t'); tab > 0 {
			fields = append(fields, string(line[:tab]))
		} else if len(line) > 0 {
			fields = append(fields, string(line))
		}
	}
	return fields
}

// aurNames returns every AUR package's name, from its list.
func (b *arch) aurNames() []string {
	body, _, err := web.Open(b.aur.client, "https://aur.archlinux.org/packages.gz")
	if err != nil {
		return nil
	}
	defer body.Close()
	reader, err := web.Gunzip(body)
	if err != nil {
		return nil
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
func (b *arch) Upgradable() []string { return b.UpgradableOf(nil) }

// UpgradableOf is Upgradable for some names, or all of them for nil. For
// names, pacman -Q gives the installed versions from the local database,
// the snapshot or one pacman -Si the repositories', and the names they do
// not know are foreign, compared with the AUR's dump.
func (b *arch) UpgradableOf(names []string) []string {
	if names == nil {
		return b.upgradableAll()
	}
	if len(names) == 0 {
		return nil
	}
	local, _ := quiet(append([]string{"pacman", "-Q", "--"}, names...)...)
	installed := map[string]string{}
	var targets []string
	for _, line := range lines(local) {
		if f := strings.Fields(line); len(f) >= 2 {
			installed[f[0]] = f[1]
			targets = append(targets, f[0])
		}
	}
	if len(targets) == 0 {
		return nil
	}
	var upgradable []string
	foreign := map[string]string{}
	for name, version := range installed {
		foreign[name] = version
	}
	latest := b.repositoryVersions(targets)
	for _, name := range targets {
		version, ok := latest[name]
		if !ok {
			continue
		}
		delete(foreign, name)
		if version != installed[name] && newer(installed[name], version, b.env) {
			upgradable = append(upgradable, name)
		}
	}
	return append(upgradable, b.aurUpgradable(foreign)...)
}

// repositoryVersions returns the versions of the repositories' packages,
// the first repository's of each, by name: from the snapshot, else pacman
// -Si.
func (b *arch) repositoryVersions(names []string) map[string]string {
	versions := map[string]string{}
	if data := b.snapshot(); data != nil {
		for name, row := range firstRows(snapshotRows(data, names)) {
			versions[name] = row[1]
		}
		return versions
	}
	out, _ := quiet(append([]string{"pacman", "-Si", "--"}, names...)...)
	for _, r := range parsePacmanInfo(out) {
		if _, ok := versions[r[0]]; !ok {
			versions[r[0]] = r[1]
		}
	}
	return versions
}

// upgradableAll returns every upgradable package.
func (b *arch) upgradableAll() []string {
	out, _ := quiet("pacman", "-Qu")
	var upgradable []string
	for _, line := range lines(out) {
		upgradable = append(upgradable, strings.Fields(line)[0])
	}
	foreign, _ := quiet("pacman", "-Qm")
	installed := map[string]string{}
	for _, line := range lines(foreign) {
		if f := strings.Fields(line); len(f) >= 2 {
			installed[f[0]] = f[1]
		}
	}
	return append(upgradable, b.aurUpgradable(installed)...)
}

// aurUpgradable returns the foreign packages, by their installed versions,
// that have a newer version in the AUR's dump, kept by catalog sync. Only
// their lines are split: the dump has every AUR package.
func (b *arch) aurUpgradable(installed map[string]string) []string {
	var names []string
	for _, record := range b.aurUpgrades(installed) {
		names = append(names, record[0])
	}
	return names
}

// aurUpgrades is aurUpgradable with each package's new version and
// description from the dump: name, version, and description.
func (b *arch) aurUpgrades(installed map[string]string) Records {
	if len(installed) == 0 {
		return nil
	}
	dump, err := os.ReadFile(b.aurDump())
	if err != nil {
		return nil
	}
	var upgradable Records
	for len(dump) > 0 {
		line := dump
		if end := bytes.IndexByte(dump, '\n'); end >= 0 {
			line, dump = dump[:end], dump[end+1:]
		} else {
			dump = nil
		}
		tab := bytes.IndexByte(line, '\t')
		if tab < 0 {
			continue
		}
		version, ok := installed[string(line[:tab])]
		if !ok {
			continue
		}
		f := strings.Split(string(line), "\t")
		if len(f) >= 4 && f[3] != "" && f[3] != version && newer(version, f[3], b.env) {
			upgradable = append(upgradable, []string{f[0], f[3], at(f, 6)})
		}
	}
	return upgradable
}

// NewerThanInstalled returns the installed packages older than the newest
// versions given, by name, from pacman's local database alone: search's
// and info's versions are the newest, so the sync databases are not read
// again.
func (b *arch) NewerThanInstalled(latest map[string]string) []string {
	if len(latest) == 0 {
		return nil
	}
	names := make([]string, 0, len(latest))
	for name := range latest {
		names = append(names, name)
	}
	sort.Strings(names)
	local, _ := quiet(append([]string{"pacman", "-Q", "--"}, names...)...)
	var upgradable []string
	for _, line := range lines(local) {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		if newest := latest[f[0]]; newest != "" && newest != f[1] && newer(f[1], newest, b.env) {
			upgradable = append(upgradable, f[0])
		}
	}
	return upgradable
}

// newer reports whether version latest is newer than installed, by
// pacman's vercmp.
func newer(installed, latest string, env Env) bool {
	if _, err := env.LookPath("vercmp"); err != nil {
		return false
	}
	order, ok := quiet("vercmp", installed, latest)
	return ok && strings.HasPrefix(strings.TrimSpace(order), "-")
}

// Has reports whether the repositories have a package of the name: from
// the snapshot, else pacman.
func (b *arch) Has(name string) bool {
	if data := b.snapshot(); data != nil {
		return len(snapshotRows(data, []string{name})) > 0
	}
	_, ok := quiet("pacman", "-Si", "--", name)
	return ok
}

// HasAUR reports whether the AUR has a package of the name.
func (b *arch) HasAUR(name string) bool { return b.aur.Has(name) }

// Clean removes downloaded packages with paccache, from pacman-contrib,
// keeping 3 versions of each, else with pacman.
func (b *arch) Clean(r *system.Runner, p CleanOptions) error {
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
func cachedNames(root, system string, list func() []string) []string {
	file := filepath.Join(root, "names", system)
	writable := cache.Writable(root, filepath.Dir(file), root != cache.Default)
	// A list that cannot be made again here is kept, however old, rather
	// than made at every completion.
	if cache.Fresh(file, namesDays) || !writable {
		if data, err := os.ReadFile(file); err == nil && len(data) > 0 {
			return lines(string(data))
		}
	}
	names := uniqueSorted(list())
	if len(names) > 0 && writable {
		cache.Write(file, []byte(strings.Join(names, "\n")+"\n"))
	}
	return names
}

// Problem is a failure upkg reports itself; Code is the exit code.
type Problem struct {
	Message string
	Code    int
}

func (p *Problem) Error() string { return p.Message }
