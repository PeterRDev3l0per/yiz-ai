package cli

import (
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
)

// managedAssetDigest returns a content digest of the managed assets this
// binary embeds. It deliberately does not use a build identity (vcs revision,
// module version, ldflags), which differs between two binaries built from the
// same source even when they embed byte-identical assets.
func managedAssetDigest() (string, error) {
	digest, err := assets.ManagedDigest()
	if err != nil {
		return "", fmt.Errorf("derive managed asset digest: %w", err)
	}
	return digest, nil
}

// gentleAIVersionAndCommit resolves the build's own version and commit.
// AppVersion, stamped by internal/app, is the string `gentle-ai --version`
// prints; build info answers when nothing stamped the binary.
func gentleAIVersionAndCommit() (string, string) {
	version, commit := "dev", "unknown"
	if stamped := strings.TrimSpace(AppVersion); stamped != "" && stamped != "dev" {
		version = stamped
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if version == "dev" && info.Main.Version != "" && info.Main.Version != "(devel)" {
			version = strings.TrimPrefix(info.Main.Version, "v")
		}
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" {
				commit = setting.Value
			}
		}
	}
	return version, commit
}

// managedAssetsBareExecutable is the allowlist of path characters that are safe
// unquoted in every shell that may run a printed command.
var managedAssetsBareExecutable = regexp.MustCompile(`^[A-Za-z0-9/._+=@:,-]+$`)

// managedAssetsGOOS selects the quoting form; a var keeps it stubbable in tests.
var managedAssetsGOOS = runtime.GOOS

// managedAssetsExecutableToken renders one executable path as a command-line
// token: POSIX platforms use single quotes, which no POSIX shell expands, and
// Windows uses the double quotes cmd.exe accepts.
func managedAssetsExecutableToken(path string) string {
	if managedAssetsBareExecutable.MatchString(path) {
		return path
	}
	if managedAssetsGOOS == "windows" {
		return "\"" + strings.ReplaceAll(path, "\"", "\\\"") + "\""
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// managedAssetsArgvZeroIdentity accepts only an absolute, single-line path: an
// unqualified argv[0] may be a PATH command, not this process.
func managedAssetsArgvZeroIdentity(path string) bool {
	return path != "" && !strings.ContainsAny(path, "\r\n") && filepath.IsAbs(path)
}
