package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunDoctor_AssetVersionRemediation(t *testing.T) {
	stubDoctorToolProbe(t)
	setStdioProbeForTest(t, nil)
	t.Setenv(brainHealthEnvVar, "")
	origExec, origLook := osExecutableDoctor, lookPathFn
	origHome, origDirs, origAvail := osUserHomeDirDoctor, pathDirsFn, availableBytesFn
	origGOOS := managedAssetsGOOS
	t.Cleanup(func() {
		osExecutableDoctor, lookPathFn = origExec, origLook
		osUserHomeDirDoctor, pathDirsFn, availableBytesFn = origHome, origDirs, origAvail
		managedAssetsGOOS = origGOOS
	})

	home := t.TempDir()
	statePath := filepath.Join(home, ".yiz-ai", "state.json")
	if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
		t.Fatal(err)
	}
	writeDoctorBrainConfig(t, home, "yiz-brain", []string{"mcp", "--tools=agent"})
	osUserHomeDirDoctor = func() (string, error) { return home, nil }
	pathDirsFn = func() []string { return nil }
	availableBytesFn = func(string) (int64, error) { return 1024 * 1024 * 1024, nil }

	simple := filepath.ToSlash(filepath.Join(home, "pinned", "yiz-ai"))
	// Temp dirs can contain characters outside the bare allowlist (the "~" of
	// Windows 8.3 names such as RUNNER~1), which the continuation must quote.
	simpleWord := simple
	if !managedAssetsBareExecutable.MatchString(simple) {
		simpleWord = "'" + simple + "'"
	}
	spaces := filepath.Join(home, "pinned build", "yiz-ai")
	apostrophe := filepath.Join(home, "user's build", "yiz-ai")
	other := filepath.Join(home, "homebrew", "yiz-ai")
	for _, tc := range []struct {
		name, invoked, pathCopy, goos, want string
		execErr                             error
		matching                            bool
	}{
		{name: "different PATH build", invoked: simple, pathCopy: other, goos: "linux", want: simpleWord + " sync"},
		{name: "same PATH build", invoked: simple, pathCopy: simple, goos: "linux", want: simpleWord + " sync"},
		{name: "POSIX spaces", invoked: spaces, pathCopy: other, goos: "linux", want: "'" + spaces + "' sync"},
		{name: "POSIX apostrophe", invoked: apostrophe, pathCopy: other, goos: "linux", want: "'" + strings.ReplaceAll(apostrophe, "'", `'\''`) + "' sync"},
		{name: "Windows spaces", invoked: spaces, pathCopy: other, goos: "windows", want: "\"" + spaces + "\" sync"},
		{name: "lookup failure", pathCopy: other, execErr: errors.New("unavailable"), goos: "linux"},
		{name: "relative identity", invoked: "yiz-ai", pathCopy: other, goos: "linux"},
		{name: "multiline identity", invoked: simple + "\nunsafe", pathCopy: other, goos: "linux"},
		{name: "matching assets", invoked: simple, pathCopy: simple, goos: "linux", matching: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			version := "v0.9.0"
			if tc.matching {
				version = AppVersion
			}
			before := []byte(fmt.Sprintf(`{"installed_binary_version":%q}`, version))
			if err := os.WriteFile(statePath, before, 0o600); err != nil {
				t.Fatal(err)
			}
			osExecutableDoctor = func() (string, error) { return tc.invoked, tc.execErr }
			lookPathFn = func(name string) (string, error) {
				if name == "yiz-ai" {
					return tc.pathCopy, nil
				}
				return filepath.Join(home, name), nil
			}
			managedAssetsGOOS = tc.goos
			var output bytes.Buffer
			if err := RunDoctor(context.Background(), &output); err != nil {
				t.Fatalf("RunDoctor: %v", err)
			}
			var line string
			for _, candidate := range strings.Split(output.String(), "\n") {
				if strings.Contains(candidate, "installed:asset_version") {
					line = candidate
				}
			}
			want := "lo instalado coincide con la versión del programa (" + AppVersion + ")"
			if !tc.matching {
				want = "lo instalado lo configuró yiz-ai v0.9.0, pero el programa actual es " + AppVersion
				if tc.want == "" {
					want += " — no se puede determinar la ruta absoluta del ejecutable; ejecuta sync con la ruta absoluta de este programa para actualizar lo instalado"
				} else {
					want += " — ejecuta `" + tc.want + "` para actualizar lo instalado"
					if tc.invoked != tc.pathCopy {
						want += "; el yiz-ai del PATH es " + tc.pathCopy + ", distinto del que se está ejecutando; usa la ruta invocada de arriba"
					}
				}
			}
			if !strings.HasSuffix(line, want) {
				t.Errorf("asset check:\n%s\nwant suffix:\n%s", line, want)
			}
			icon := "[!!]"
			if tc.matching {
				icon = "[ok]"
			}
			if !strings.Contains(line, icon) {
				t.Errorf("missing %s: %s", icon, line)
			}
			after, err := os.ReadFile(statePath)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("doctor modified state: %q, %v", after, err)
			}
		})
	}
}
