package intake

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/internal/dirlink"
)

// These change only in tests.
var (
	npmRegistry  = "https://registry.npmjs.org"
	npmDownloads = "https://api.npmjs.org/downloads/point/last-week"
	pypiRegistry = "https://pypi.org/pypi"
	pypiFiles    = "https://files.pythonhosted.org/"
	osvAddress   = "https://api.osv.dev/v1/querybatch"
	gitProtocol  = "https"
	client       = &http.Client{Timeout: 90 * time.Second, CheckRedirect: sameHost}
	now          = time.Now
	retryAfter   = time.Second
)

const (
	maxDownload = 200 << 20
	checkEvery  = 300 * time.Millisecond
)

// sameHost refuses to follow an answer that sends to another place.
func sameHost(request *http.Request, via []*http.Request) error {
	if first := via[0].URL; len(via) > 5 || request.URL.Scheme != first.Scheme || request.URL.Host != first.Host {
		return errors.New("redirected to another host")
	}
	return nil
}

// Package is a public dependency with an exact version.
type Package struct{ Ecosystem, Name, Version string }

// Source is an extension ready to be read.
type Source struct {
	// Name and Pin are what the owner is deciding about, such as "npm:x" and
	// "1.2.3".
	Name, Pin string
	// Root is the folder to read.
	Root string
	// Remote is false for a folder of this computer, whose content is private.
	Remote  bool
	Package *Package
	// Needs counts dependencies whose exact version is unknown.
	Needs    int
	Findings []Finding
	// New means that the version is only days old, and Settled is the newest one
	// that is not, when there is one.
	New     bool
	Settled string
	// Veteran is a package with years of versions that many use. What it does
	// with keys may be its job, so for a library the owner decides.
	Veteran bool
	// Exact means that this version was asked for by its whole number.
	Exact bool
	// Several means that each system gets a different file.
	Several bool
}

var (
	githubShort = regexp.MustCompile(`^([\w.-]+)/([\w.-]+)$`)
	githubTree  = regexp.MustCompile(`^(/[\w.-]+/[\w.-]+)/(?:tree|blob)/([\w.-]+)(?:/(.+))?$`)
	gitRef      = regexp.MustCompile(`^[\w][\w./-]*$`)
	npmName     = regexp.MustCompile(`^(?:@[a-z0-9~-][a-z0-9._~-]*/)?[a-zA-Z0-9~-][a-zA-Z0-9._~-]*$`)
	pypiName    = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9._-]*[A-Za-z0-9])?$`)
	versionText = regexp.MustCompile(`^[\w.+!-]{1,64}$`)
)

const forms = "Formas válidas: una carpeta, https://github.com/dueño/repo, dueño/repo#version, npm:paquete@version o pypi:paquete==version"

// Fetch brings an extension into dir without running anything of it.
func Fetch(ctx context.Context, spec, dir string) (Source, error) {
	switch {
	case strings.HasPrefix(spec, "npm:"):
		return fetchNPM(ctx, strings.TrimPrefix(spec, "npm:"), dir)
	case strings.HasPrefix(spec, "pypi:"):
		return fetchPyPI(ctx, strings.TrimPrefix(spec, "pypi:"), dir)
	}
	if info, err := os.Stat(spec); err == nil {
		root, err := filepath.Abs(spec)
		if err != nil {
			return Source{}, err
		}
		if !info.IsDir() && archive.MatchString(spec) {
			return Source{}, errors.New("no reviso archivos comprimidos. Extráelo en una carpeta nueva y revisa esa carpeta")
		}
		return Source{Name: SafePath(root), Root: root}, nil
	}
	address, ref, _ := strings.Cut(spec, "#")
	if githubShort.MatchString(address) {
		address = "https://github.com/" + address
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != gitProtocol || parsed.Host == "" && gitProtocol == "https" || parsed.User != nil {
		return Source{}, fmt.Errorf("no reconozco %q. %s", spec, forms)
	}
	inside := ""
	if m := githubTree.FindStringSubmatch(parsed.Path); m != nil && parsed.Host == "github.com" {
		parsed.Path, ref, inside = m[1], m[2], m[3]
	}
	parsed.RawQuery = ""
	return fetchGit(ctx, parsed.String(), ref, inside, dir)
}

func fetchGit(ctx context.Context, address, ref, inside, dir string) (Source, error) {
	if ref == "" {
		ref = "HEAD"
	}
	if !gitRef.MatchString(ref) {
		return Source{}, fmt.Errorf("la versión %q no es válida", ref)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	// No configuration, credentials, hooks or filters of this computer take part.
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=" + gitProtocol, "GIT_LFS_SKIP_SMUDGE=1", "LC_ALL=C"}
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy", "SSL_CERT_FILE", "SYSTEMROOT"} {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	if out, err := git("init", "-q", "--template="); err != nil {
		return Source{}, fmt.Errorf("git no pudo preparar la carpeta: %s", out)
	}
	// A repository can be bigger than the disk, and git has no limit for it.
	full := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-full:
				return
			case <-time.After(checkEvery):
				if size(dir) > maxTotal {
					cancel()
					return
				}
			}
		}
	}()
	_, err := git("fetch", "-q", "--depth", "1", "--no-tags", "--no-recurse-submodules", "--", address, ref)
	close(full)
	<-done
	if size(dir) > maxTotal {
		return Source{}, errTooBig
	}
	if err != nil {
		return Source{}, fmt.Errorf("no pude descargar %s en la versión %s. Revisa el nombre y que sea público; si es privado, clónalo tú y revisa esa carpeta", address, ref)
	}
	// Few bytes can become many files, so they are counted before writing them.
	if err := countTree(ctx, dir, env); err != nil {
		return Source{}, err
	}
	if _, err := git("checkout", "-q", "--detach", "FETCH_HEAD"); err != nil {
		return Source{}, errGit
	}
	pin, err := git("rev-parse", "HEAD")
	if err != nil || len(pin) < 40 {
		return Source{}, errGit
	}
	// What remains is only what the author publishes.
	if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
		return Source{}, err
	}
	source := Source{Name: strings.TrimSuffix(address, ".git"), Pin: pin, Root: dir, Remote: true}
	if inside != "" {
		inside = path.Clean("/" + inside)[1:]
		source.Root = filepath.Join(dir, filepath.FromSlash(inside))
		source.Name += "/" + inside
		// A link here could lead out of the download.
		real, err := dirlink.Resolve(source.Root)
		base, baseErr := dirlink.Resolve(dir)
		if err != nil || baseErr != nil || !strings.HasPrefix(real, base+string(filepath.Separator)) {
			return Source{}, fmt.Errorf("%s no tiene la carpeta %s", address, inside)
		}
	}
	return source, nil
}

// countTree refuses a repository with too many files. It stops at the limit:
// a small one can list millions.
func countTree(ctx context.Context, dir string, env []string) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "ls-tree", "-r", "-t", "-l", "-z", "FETCH_HEAD")
	cmd.Env = env
	out, err := cmd.StdoutPipe()
	if err != nil {
		return errGit
	}
	if err := cmd.Start(); err != nil {
		return errGit
	}
	count, total := 0, int64(0)
	list := bufio.NewScanner(out)
	list.Split(func(data []byte, end bool) (int, []byte, error) {
		if at := bytes.IndexByte(data, 0); at >= 0 {
			return at + 1, data[:at], nil
		}
		if end && len(data) > 0 {
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	for list.Scan() {
		header, _, _ := strings.Cut(list.Text(), "\t")
		if fields := strings.Fields(header); len(fields) == 4 {
			size, _ := strconv.ParseInt(fields[3], 10, 64)
			count, total = count+1, total+size
		}
		if count > 2*maxFiles || total > maxTotal {
			stop()
			_ = cmd.Wait()
			return errTooBig
		}
	}
	if list.Err() != nil {
		stop()
		_ = cmd.Wait()
		return errGit
	}
	if cmd.Wait() != nil {
		return errGit
	}
	return nil
}

var (
	errMissing = errors.New("no existe")
	errTooBig  = errors.New("es demasiado grande para revisarlo completo. No lo instales, o revisa solo la carpeta que necesitas")
	errGit     = errors.New("git no pudo abrir lo que descargó. Repite; si vuelve a pasar, no lo instales")
	errPackage = errors.New("no pude abrir el paquete: está dañado o su contenido no es válido. No lo instales")
)

func size(dir string) (total int64) {
	_ = filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			if info, err := entry.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}

func get(ctx context.Context, address string, limit int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		// The error can carry an address chosen by the server.
		return nil, errors.New("no pude descargarlo, o el servidor mandó a otro sitio. Revisa tu internet y repite")
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, errMissing
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("el servidor respondió %d. Repite en unos minutos", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, errors.New("la descarga se cortó. Repite")
	}
	if int64(len(data)) > limit {
		return nil, errTooBig
	}
	return data, nil
}

// ErrInvented means that the registry does not know the package.
var ErrInvented = errors.New("nombre inventado")

type inventedError struct{ error }

func (inventedError) Unwrap() error { return ErrInvented }

func invented(registry, name string) error {
	return inventedError{fmt.Errorf("%q no existe en %s. Puede ser un nombre inventado por una IA: confírmalo en la página oficial del proyecto y no instales uno parecido", name, registry)}
}

// ages reports a version or a project that is too new to trust.
func ages(source *Source, published, created time.Time) {
	report := Report{}
	if !published.IsZero() {
		if days := int(now().Sub(published).Hours() / 24); days < 7 {
			source.New = true
			when := fmt.Sprintf("hace %d días", days)
			if days <= 0 {
				when = "hoy"
			} else if days == 1 {
				when = "ayer"
			}
			report.add(Ask, "Esta versión se publicó "+when+". Las maliciosas suelen descubrirse en la primera semana", "")
		}
	}
	if !created.IsZero() && now().Sub(created) < 30*24*time.Hour {
		report.add(Ask, "El proyecto tiene menos de un mes", "")
	}
	source.Findings = append(source.Findings, report.Findings...)
}

var plainVersion = regexp.MustCompile(`^([0-9]{1,9})\.([0-9]{1,9})(?:\.([0-9]{1,9}))?$`)

func versionParts(version string) (parts [3]int, ok bool) {
	m := plainVersion.FindStringSubmatch(version)
	if m == nil {
		return parts, false
	}
	for i := range parts {
		parts[i], _ = strconv.Atoi(m[i+1])
	}
	return parts, true
}

// settled returns the newest version before current that is over a week old and
// has the same first number, so that it works in the same way.
func settled(current string, published map[string]time.Time) string {
	limit, ok := versionParts(current)
	if !ok {
		return ""
	}
	best, found := [3]int{}, ""
	for version, at := range published {
		parts, ok := versionParts(version)
		if ok && !at.IsZero() && now().Sub(at) >= 7*24*time.Hour && parts[0] == limit[0] && slices.Compare(parts[:], limit[:]) < 0 &&
			(found == "" || slices.Compare(parts[:], best[:]) > 0) {
			best, found = parts, version
		}
	}
	return found
}

const manyDownloads = 50000 // In a week.

// veteran reports a package with a year of history and ten versions or more.
func veteran(published []time.Time) bool {
	old, oldest := 0, now()
	for _, at := range published {
		if !at.IsZero() && now().Sub(at) >= 7*24*time.Hour {
			old++
			if at.Before(oldest) {
				oldest = at
			}
		}
	}
	return old >= 10 && now().Sub(oldest) >= 365*24*time.Hour
}

func (s *Source) ask(what string) {
	s.Findings = append(s.Findings, Finding{Level: Ask, What: what})
}

func fetchNPM(ctx context.Context, spec, dir string) (Source, error) {
	name, version := spec, "latest"
	if at := strings.LastIndex(spec, "@"); at > 0 {
		name, version = spec[:at], spec[at+1:]
	}
	inside := within(version, false)
	if !npmName.MatchString(name) || !versionText.MatchString(version) && inside == nil {
		return Source{}, fmt.Errorf("%q no es un paquete con una versión exacta. Ejemplo: npm:paquete@1.2.3", spec)
	}
	data, err := get(ctx, npmRegistry+"/"+url.PathEscape(name), 200<<20)
	if errors.Is(err, errMissing) {
		return Source{}, invented("npm", name)
	} else if err != nil {
		return Source{}, err
	}
	var info struct {
		Tags     map[string]string `json:"dist-tags"`
		RawTime  map[string]any    `json:"time"`
		Versions map[string]struct {
			Deprecated any `json:"deprecated"`
			Dist       struct {
				Tarball   string `json:"tarball"`
				Integrity string `json:"integrity"`
			} `json:"dist"`
		} `json:"versions"`
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return Source{}, errors.New("no entendí la respuesta de npm. Repite en unos minutos")
	}
	exact := false
	if tagged, ok := info.Tags[version]; ok {
		version, inside = tagged, nil
	} else if _, exact = info.Versions[version]; exact {
		inside = nil
	} else if inside != nil {
		var usable []string
		for other, one := range info.Versions {
			if one.Deprecated == nil || one.Deprecated == "" || one.Deprecated == false {
				usable = append(usable, other)
			}
		}
		if version = choose(usable, info.Tags["latest"], inside); version == "" {
			return Source{}, fmt.Errorf("no supe qué versión de %s llegaría. Escribe el número completo", name)
		}
	}
	chosen, ok := info.Versions[version]
	if !ok || !versionText.MatchString(version) {
		return Source{}, fmt.Errorf("npm no tiene la versión %q de %s", version, name)
	}
	source := Source{Name: "npm:" + name, Pin: version, Root: dir, Remote: true, Exact: exact, Package: &Package{"npm", name, version}}
	when := func(key string) time.Time {
		text, _ := info.RawTime[key].(string)
		at, _ := time.Parse(time.RFC3339, text)
		return at
	}
	ages(&source, when(version), when("created"))
	if source.New {
		others := map[string]time.Time{}
		for other, one := range info.Versions {
			if (one.Deprecated == nil || one.Deprecated == "" || one.Deprecated == false) && (inside == nil || inside(numeric(other))) {
				others[other] = when(other)
			}
		}
		source.Settled = settled(version, others)
	}
	if chosen.Deprecated != nil && chosen.Deprecated != "" && chosen.Deprecated != false {
		source.ask("Su autor pide ya no usar esta versión")
	}
	var weekly struct {
		Downloads *int `json:"downloads"`
	}
	data, err = get(ctx, npmDownloads+"/"+name, 1<<20)
	if err != nil && !errors.Is(err, errMissing) { // It refuses many questions in a row.
		select {
		case <-ctx.Done():
		case <-time.After(retryAfter):
			data, err = get(ctx, npmDownloads+"/"+name, 1<<20)
		}
	}
	if err == nil && json.Unmarshal(data, &weekly) == nil && weekly.Downloads != nil {
		if *weekly.Downloads < 500 {
			source.ask("Casi nadie lo descarga. Confirma que el nombre sea el del proyecto que buscas")
		}
		var published []time.Time
		for other := range info.Versions {
			published = append(published, when(other))
		}
		source.Veteran = *weekly.Downloads >= manyDownloads && veteran(published)
	}
	if !strings.HasPrefix(chosen.Dist.Tarball, npmRegistry+"/") {
		return Source{}, errors.New("npm manda a descargar este paquete desde otro sitio, y no lo hice. No lo instales")
	}
	sum, ok := strings.CutPrefix(chosen.Dist.Integrity, "sha512-")
	if !ok {
		return Source{}, errors.New("esta versión es muy vieja y no trae una huella segura. Busca una más reciente")
	}
	data, err = get(ctx, chosen.Dist.Tarball, maxDownload)
	if err != nil {
		return Source{}, err
	}
	if got := sha512.Sum512(data); base64.StdEncoding.EncodeToString(got[:]) != strings.Fields(sum + " ")[0] {
		return Source{}, errors.New("el archivo no coincide con la huella que publica npm. No lo instales")
	}
	return source, extractTar(data, dir)
}

func fetchPyPI(ctx context.Context, spec, dir string) (Source, error) {
	name, version, fixed := strings.Cut(spec, "==")
	var inside func([]int) bool
	if at := strings.IndexAny(spec, "=<>!~"); at > 0 && (!fixed || strings.ContainsAny(version, ",*") || strings.ContainsAny(name, "<>!~")) {
		name, fixed = spec[:at], false
		if inside = within(spec[at:], true); inside == nil {
			return Source{}, fmt.Errorf("no supe qué versión de %s llegaría. Escribe el número completo", SafeName(name))
		}
	}
	if !pypiName.MatchString(name) || fixed && !versionText.MatchString(version) {
		return Source{}, fmt.Errorf("%q no es un paquete con una versión exacta. Ejemplo: pypi:paquete==1.2.3", spec)
	}
	address := pypiRegistry + "/" + name
	if fixed {
		address += "/" + version
	}
	data, err := get(ctx, address+"/json", 50<<20)
	if errors.Is(err, errMissing) {
		if fixed {
			return Source{}, fmt.Errorf("PyPI no tiene %s en la versión %s. Si el nombre te lo dio una IA, confírmalo en la página oficial del proyecto", name, version)
		}
		return Source{}, invented("PyPI", name)
	} else if err != nil {
		return Source{}, err
	}
	var info struct {
		Info struct {
			Version string
			Needs   []string `json:"requires_dist"`
		}
		URLs []struct {
			Kind     string `json:"packagetype"`
			Filename string
			URL      string
			Yanked   bool
			Uploaded time.Time `json:"upload_time_iso_8601"`
			Digests  struct{ SHA256 string }
		} `json:"urls"`
		Releases map[string][]struct {
			Yanked   bool
			Uploaded time.Time `json:"upload_time_iso_8601"`
		}
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return Source{}, errors.New("no entendí la respuesta de PyPI. Repite en unos minutos")
	}
	usable := map[string]time.Time{}
	for other, files := range info.Releases {
		if len(files) > 0 && !files[0].Yanked && (inside == nil || inside(numeric(other))) {
			usable[other] = files[0].Uploaded
		}
	}
	if inside != nil {
		wanted := choose(slices.Collect(maps.Keys(info.Releases)), "", func(v []int) bool { return inside(v) })
		if _, ok := usable[wanted]; !ok {
			return Source{}, fmt.Errorf("no supe qué versión de %s llegaría. Escribe el número completo", name)
		}
		if wanted != info.Info.Version {
			source, err := fetchPyPI(ctx, name+"=="+wanted, dir)
			source.Exact = false
			if source.New {
				source.Settled = settled(wanted, usable)
			}
			return source, err
		}
	}
	version = info.Info.Version
	if !versionText.MatchString(version) || len(info.URLs) == 0 {
		return Source{}, fmt.Errorf("PyPI no ofrece archivos de %s", name)
	}
	best := 0
	rank := func(i int) int { // The usual file first; the source, which runs on install, last.
		switch file := info.URLs[i]; {
		case strings.HasSuffix(file.Filename, "-none-any.whl"):
			return 3
		case strings.HasSuffix(file.Filename, ".whl") && strings.Contains(file.Filename, "linux") && strings.Contains(file.Filename, "x86_64"):
			return 2
		case strings.HasSuffix(file.Filename, ".whl"):
			return 1
		}
		return 0
	}
	for i := range info.URLs {
		if rank(i) > rank(best) {
			best = i
		}
	}
	file := info.URLs[best]
	source := Source{Name: "pypi:" + name, Pin: version, Root: dir, Remote: true, Exact: fixed, Package: &Package{"PyPI", name, version}}
	for _, need := range info.Info.Needs {
		if !strings.Contains(need, "extra ==") {
			source.Needs++
		}
	}
	ages(&source, file.Uploaded, time.Time{})
	releases := info.Releases
	if fixed { // The answer for one version does not list the others.
		all := info // Its files are those of another version, so only the list counts.
		all.URLs, all.Releases = nil, nil
		if data, err := get(ctx, pypiRegistry+"/"+name+"/json", 50<<20); err == nil && json.Unmarshal(data, &all) == nil {
			releases = all.Releases
		}
	}
	var published []time.Time
	for _, files := range releases {
		if len(files) > 0 {
			published = append(published, files[0].Uploaded)
		}
	}
	source.Veteran = veteran(published)
	if source.New {
		source.Settled = settled(version, usable)
	}
	if file.Yanked {
		source.ask("Su autor retiró esta versión")
	}
	if rank(best) == 0 {
		source.ask(whatPython)
	}
	source.Several = len(info.URLs) > 1 && rank(best) < 3
	if !strings.HasPrefix(file.URL, pypiFiles) {
		return Source{}, errors.New("PyPI manda a descargar este paquete desde otro sitio, y no lo hice. No lo instales")
	}
	data, err = get(ctx, file.URL, maxDownload)
	if err != nil {
		return Source{}, err
	}
	if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != file.Digests.SHA256 {
		return Source{}, errors.New("el archivo no coincide con la huella que publica PyPI. No lo instales")
	}
	if rank(best) > 0 || strings.HasSuffix(file.Filename, ".zip") {
		return source, extractZip(data, dir)
	}
	return source, extractTar(data, dir)
}

// writer puts files inside a folder and nowhere else.
type writer struct {
	dir   string
	files int
	total int64
}

func (w *writer) write(name string, from io.Reader, mode fs.FileMode) error {
	local := filepath.FromSlash(name)
	if !filepath.IsLocal(local) {
		return errors.New("el paquete intenta escribir fuera de su carpeta. No lo instales")
	}
	if w.files++; w.files > maxFiles {
		return errTooBig
	}
	target := filepath.Join(w.dir, local)
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return errPackage
	}
	// Two files with one name could show one and install the other.
	file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600|mode&0o100)
	if err != nil {
		return errPackage
	}
	count, err := io.Copy(file, io.LimitReader(from, maxTotal-w.total+1))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if w.total += count; w.total > maxTotal {
		return errTooBig
	}
	if err != nil {
		return errPackage
	}
	return nil
}

// extractTar opens a package without the folder that wraps it. Links are not
// needed in a package, so one stops the review.
func extractTar(data []byte, dir string) error {
	unzipped, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return errPackage
	}
	out, archive := writer{dir: dir}, tar.NewReader(unzipped)
	for {
		header, err := archive.Next()
		if err == io.EOF {
			return nil
		} else if err != nil {
			return errPackage
		}
		switch header.Typeflag {
		case tar.TypeDir, tar.TypeXGlobalHeader:
			continue
		case tar.TypeReg:
		default:
			return errors.New("el paquete trae enlaces o archivos especiales. No lo instales")
		}
		_, name, ok := strings.Cut(strings.TrimPrefix(header.Name, "./"), "/")
		if !ok {
			name = header.Name
		}
		if err := out.write(name, archive, header.FileInfo().Mode()); err != nil {
			return err
		}
	}
}

func extractZip(data []byte, dir string) error {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return errPackage
	}
	out := writer{dir: dir}
	for _, file := range archive.File {
		if file.FileInfo().IsDir() {
			continue
		}
		content, err := file.Open()
		if err != nil {
			return errPackage
		}
		err = out.write(file.Name, content, file.Mode())
		content.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
