package intake

import (
	"path"
	"regexp"
	"strings"
)

// A folder cloned with git keeps its history in .git. Git changes those files
// by itself, so they do not count as a change of the extension, unless they
// make git run something.

var (
	gitStore   = regexp.MustCompile(`^(?:index|objects/(?:[0-9a-f]{2}/[0-9a-f]+|pack/pack-[0-9a-f]+\.(?:pack|idx|rev|mtimes)|info/(?:packs|commit-graph)))$`)
	gitNotes   = regexp.MustCompile(`^(?:[A-Z_]*HEAD|packed-refs|shallow|description|COMMIT_EDITMSG|info/(?:exclude|refs)|(?:logs|refs)/[\w./@+-]+|hooks/[\w-]+\.sample)$`)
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

// inertGit reports whether git runs nothing because of a file of its own.
func inertGit(own, file string) bool {
	if own != "config" {
		return gitStore.MatchString(own) || gitNotes.MatchString(own)
	}
	data, ok := readFile(file)
	if !ok {
		return false
	}
	for _, one := range strings.Split(strings.ReplaceAll(string(data), "\r", ""), "\n") {
		if !gitSetting.MatchString(one) || strings.Contains(one, "ext::") {
			return false
		}
	}
	return true
}
