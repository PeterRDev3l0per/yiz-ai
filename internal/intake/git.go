package intake

import (
	"bufio"
	"compress/zlib"
	"crypto/sha1" // Git names its files with it.
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// A folder cloned with git keeps its history in .git. Git changes some of those
// files by itself, so they do not count as a change of the extension. Each one
// must have the format that git writes. Those that can carry other text are
// named by gitUsed: whoever uses them is asked about, and then all of .git
// counts as part of the extension.

var (
	gitObject  = regexp.MustCompile(`^objects/([0-9a-f]{2})/([0-9a-f]{38,62})$`)
	gitPack    = regexp.MustCompile(`^(?:index|objects/(?:pack/pack-[0-9a-f]+\.(?:pack|idx|rev|mtimes|bitmap)|pack/multi-pack-index|info/(?:packs|commit-graph|commit-graphs/graph-[0-9a-f]+\.graph)))$`)
	gitName    = regexp.MustCompile(`^(?:[A-Z_]*HEAD|packed-refs|shallow|info/refs|objects/info/commit-graphs/commit-graph-chain|(?:logs|refs)/[\w./@+-]+)$`)
	gitSample  = regexp.MustCompile(`^(?:description|COMMIT_EDITMSG|info/exclude|hooks/[\w-]+\.sample)$`)
	gitPointer = regexp.MustCompile(`^(?:ref: refs/[\w./@+-]+|\^?[0-9a-f]{40,64}(?:[ \t][\w./@+^{}-]+)?|# pack-refs with:[\w -]*|)$`)
	gitNote    = regexp.MustCompile(`^(?:[0-9a-f]{40,64}[ \t].*|)$`)
	// gitUsed is somebody else reading what git keeps. gitTouched is any use of
	// git, which is normal, but then what it keeps matters.
	gitUsed    = regexp.MustCompile(`\.git[/\\]+(?:objects|logs|index\b|FETCH_HEAD)|\b(?:cat-file|unpack-file|unpack-objects)\b|[=:]\s*["']?(?:[^\s"';&|]*/)?\.git["']?\s*(?:$|[;&|])|(?:^|[\s"'/])\.g[^\s/]*[*?][^\s/]*/|\bgit\b[^\n;|]*\s(?:show|archive)\b[^\n;|>]*>\s*[^\s&>]|\bcd\s+["']?(?:[^\s"';&|]*/)?\.git\b["']?(?:\s|/|$|[;&|])|\bgit\b[^\n;|]*\s(?:show|log|archive|notes|stash|config)\b[^\n;|]*\|\s*(?:sudo\s+)?(?:(?:ba|z|da)?sh|python[0-9.]*|node|perl|ruby|source|eval)\b`)
	gitTouched = regexp.MustCompile(`\.git(?:$|[^\w-])|\bgit\s`)
	gitMagic   = []string{"DIRC", "PACK", "\xfftOc", "RIDX", "MTME", "BITM", "CGPH", "MIDX", "P pack-"}
	gitSetting = regexp.MustCompile(`(?i)^\s*(?:$|[#;]|\[(?:core|user|init|(?:remote|branch)\s+"[\w./@+-]+")\]\s*$|(?:repositoryformatversion|filemode|bare|logallrefupdates|ignorecase|precomposeunicode|symlinks|autocrlf|fetch|remote|merge|rebase|name|email|defaultbranch|tagopt|vscode-merge-base|promisor|partialclonefilter|(?:push)?url)\s*=\s*[^\\]*$)`)
)

// gitFile returns the path inside .git, or nothing for any other file.
func gitFile(name string) string {
	name = "/" + name
	if at := strings.LastIndex(name, "/.git/"); at >= 0 {
		return name[at+len("/.git/"):]
	}
	if path.Base(name) == ".git" {
		return ".git" // It sends git to another folder.
	}
	return ""
}

// gitWrites reports whether git changes this file by itself and it has the
// format that git gives it, so that it holds nothing else.
func gitWrites(own, file string) bool {
	if m := gitObject.FindStringSubmatch(own); m != nil {
		return isObject(file, m[1]+m[2])
	}
	if gitPack.MatchString(own) {
		start := make([]byte, 7)
		opened, err := os.Open(file)
		if err != nil {
			return false
		}
		defer opened.Close()
		count, _ := io.ReadFull(opened, start)
		return slices.ContainsFunc(gitMagic, func(magic string) bool { return strings.HasPrefix(string(start[:count]), magic) })
	}
	if !gitName.MatchString(own) {
		return false
	}
	if own == "FETCH_HEAD" || strings.HasPrefix(own, "logs/") {
		return everyLine(file, gitNote.MatchString) // They carry names and messages.
	}
	return everyLine(file, gitPointer.MatchString)
}

// isObject opens a file of git and confirms that its name is its fingerprint.
func isObject(file, name string) bool {
	opened, err := os.Open(file)
	if err != nil {
		return false
	}
	defer opened.Close()
	packed := bufio.NewReader(opened)
	content, err := zlib.NewReader(packed)
	if err != nil {
		return false
	}
	var sum hash.Hash = sha1.New()
	if len(name) == 64 {
		sum = sha256.New()
	}
	if count, err := io.Copy(sum, io.LimitReader(content, maxTotal)); err != nil || count == maxTotal {
		return false
	}
	_, err = packed.ReadByte()
	return err == io.EOF && hex.EncodeToString(sum.Sum(nil)) == name
}

func everyLine(file string, good func(string) bool) bool {
	data, ok := readFile(file)
	return ok && !slices.ContainsFunc(strings.Split(strings.ReplaceAll(string(data), "\r", ""), "\n"), func(one string) bool { return !good(one) })
}

// inertGit reports whether git runs nothing because of a file of its own.
func inertGit(own, file string) bool {
	if own != "config" {
		return gitSample.MatchString(own) || gitWrites(own, file)
	}
	return everyLine(file, func(one string) bool { return gitSetting.MatchString(one) && !strings.Contains(one, "ext::") })
}

// usesGit reports whether a file of the extension itself works with git.
func usesGit(root string) bool {
	found := false
	_ = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() && entry.Name() == ".git" {
			return fs.SkipDir
		}
		if data, ok := readFile(file); ok && gitTouched.Match(decode(data)) {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}
