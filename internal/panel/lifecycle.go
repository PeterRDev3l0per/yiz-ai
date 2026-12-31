package panel

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const unitName = "yiz-ai-panel.service"

// Replaced in tests: they must never touch the services of the machine.
var (
	systemctl = func(args ...string) error {
		return exec.Command("systemctl", append([]string{"--user"}, args...)...).Run()
	}
	hasSystemd = func() bool {
		_, err := os.Stat("/run/systemd/system")
		return runtime.GOOS == "linux" && err == nil
	}
	spawn = func(program, log string) error {
		out, err := os.OpenFile(log, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return err
		}
		defer out.Close()
		tied, err := startDetached(func() *exec.Cmd {
			cmd := exec.Command(program, "panel", "serve")
			cmd.Stdout, cmd.Stderr = out, out
			return cmd
		})
		if err == nil && tied {
			return ErrTied
		}
		return err
	}
)

// ErrTied means that the panel started, but the program that ran the command
// may close it when the command ends.
var ErrTied = errors.New("el panel puede cerrarse al terminar este comando")

func onPath(home string) string { return filepath.Join(dir(home), "on") }

func offPath(home string) string { return filepath.Join(dir(home), "off") }

func unitPath(home string) string {
	return filepath.Join(home, ".config", "systemd", "user", unitName)
}

// Enabled reports whether the owner wants the panel running.
func Enabled(home string) bool {
	_, err := os.Stat(onPath(home))
	return err == nil
}

// Enable starts the panel now and at every login. program is the installed
// yiz-ai, so an upgrade replaces what runs.
func Enable(home, program, version string) error {
	if _, err := accessKey(home); err != nil {
		return err
	}
	if err := writeFile(onPath(home), []byte(program+"\n")); err != nil {
		return err
	}
	_ = os.Remove(offPath(home))
	// Without a user service manager (a container, a bare SSH login) the panel
	// still runs; the next session starts it instead of the login.
	if hasSystemd() && installUnit(home, program) != nil {
		_ = os.Remove(unitPath(home))
	}
	return Revive(home, version)
}

func installUnit(home, program string) error {
	if strings.ContainsAny(program, "\n\"\\%$") {
		return fmt.Errorf("ruta no válida para el servicio: %q", program)
	}
	unit := fmt.Sprintf("[Unit]\nDescription=Panel de yiz-ai\n\n[Service]\nExecStart=\"%s\" panel serve\nRestart=always\nRestartSec=2\n\n[Install]\nWantedBy=default.target\n", program)
	if old, err := os.ReadFile(unitPath(home)); err != nil || string(old) != unit {
		if err := writeFile(unitPath(home), []byte(unit)); err != nil {
			return err
		}
		if err := systemctl("daemon-reload"); err != nil {
			return err
		}
	}
	return systemctl("enable", unitName)
}

// EnableByDefault is Enable for the installer: it respects an owner who turned
// the panel off.
func EnableByDefault(home, program, version string) error {
	if _, err := os.Stat(offPath(home)); err == nil {
		return nil
	}
	return Enable(home, program, version)
}

// Disable turns the panel off until the owner turns it on again.
func Disable(home string) error {
	if err := takeDown(home); err != nil {
		return err
	}
	return writeFile(offPath(home), nil)
}

// Remove takes back everything the panel put on the machine. All its files are
// rebuilt when it is turned on again.
func Remove(home string) error {
	if err := takeDown(home); err != nil {
		return err
	}
	// Windows keeps the log of the panel until its process ends.
	var err error
	for range 50 {
		if err = os.RemoveAll(dir(home)); err == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return err
}

func takeDown(home string) error {
	if err := os.Remove(onPath(home)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := os.Stat(unitPath(home)); err == nil {
		if hasSystemd() {
			if err := systemctl("disable", "--now", unitName); err != nil {
				return err
			}
		}
		if err := os.Remove(unitPath(home)); err != nil {
			return err
		}
		if hasSystemd() {
			_ = systemctl("daemon-reload")
		}
	}
	return stop(home)
}

// Revive makes sure the panel runs with this version. It does nothing when the
// owner turned the panel off.
func Revive(home, version string) error {
	raw, err := os.ReadFile(onPath(home))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	running, up := ping()
	if up && running == version {
		return nil
	}
	if up {
		if err := stop(home); err != nil {
			return err
		}
	}
	if _, err := os.Stat(unitPath(home)); err == nil && hasSystemd() {
		return systemctl("restart", unitName)
	}
	return spawn(strings.TrimSpace(string(raw)), filepath.Join(dir(home), "panel.log"))
}

// Check is the silent look of every session: at most one every half minute, and
// never an error, because it runs inside the status line.
func Check(home, version string, now time.Time) {
	mark := filepath.Join(dir(home), "checked")
	if info, err := os.Stat(mark); err == nil && now.Sub(info.ModTime()).Abs() < 30*time.Second {
		return
	}
	raw, err := os.ReadFile(onPath(home))
	if err != nil || writeFile(mark, nil) != nil {
		return
	}
	// Another copy of yiz-ai would restart the panel back and forth.
	if self, err := os.Executable(); err != nil || self != strings.TrimSpace(string(raw)) {
		return
	}
	_ = Revive(home, version)
}

// Running reports the version of the panel that answers, if any.
func Running() (string, bool) { return ping() }

var client = &http.Client{Timeout: 400 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func ping() (string, bool) {
	response, err := client.Get("http://" + address() + "/api/ping")
	if err != nil {
		return "", false
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 200))
	return string(body), err == nil && response.StatusCode == http.StatusOK
}

func stop(home string) error {
	// Without a key this home never had a panel: what answers is not ours.
	if _, err := os.Stat(filepath.Join(dir(home), "key")); err != nil {
		return nil
	}
	if _, up := ping(); !up {
		return nil
	}
	_, err := ask(home, "/api/quit")
	return err
}

// ask sends an order to the running panel with the key of this home folder.
func ask(home, path string) (string, error) { return askWith(client, home, path) }

func askWith(client *http.Client, home, path string) (string, error) {
	key, err := accessKey(home)
	if err != nil {
		return "", err
	}
	request, err := http.NewRequest(http.MethodPost, "http://"+address()+path, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("X-Yiz-Ai-Key", key)
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		return "", fmt.Errorf("el panel que responde en %s no es tuyo", address())
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 200))
	return string(body), err
}

// URL opens the panel once, within a minute, in a browser that has not
// visited it yet.
func URL(home string) (string, error) {
	pass, err := ask(home, "/api/pass")
	if err != nil {
		return "", err
	}
	return Address() + "/entrar?p=" + pass, nil
}

// Open shows the panel in the browser. On Windows the panel opens it by itself:
// a browser started here belongs to the job of this command, and an assistant
// closes them together.
func Open(home string) (url string, opened bool, err error) {
	if runtime.GOOS == "windows" {
		patient := &http.Client{Timeout: 5 * time.Second, CheckRedirect: client.CheckRedirect}
		if _, err := askWith(patient, home, "/api/open"); err == nil {
			return "", true, nil
		}
	}
	if url, err = URL(home); err != nil {
		return "", false, err
	}
	return url, browse(url), nil
}

// browse is replaced in tests.
var browse = func(url string) bool {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url).Run() == nil
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Run() == nil
	}
	screen := os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
	return screen && exec.Command("xdg-open", url).Run() == nil
}
