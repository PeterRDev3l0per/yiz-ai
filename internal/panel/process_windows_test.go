//go:build windows

package panel

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const roleVar = "YIZ_AI_PANEL_TEST_ROLE"

func TestMain(m *testing.M) {
	folder := os.Getenv("YIZ_AI_PANEL_TEST_FOLDER")
	again := func(role string) *exec.Cmd {
		self, _ := os.Executable()
		cmd := exec.Command(self)
		cmd.Env = append(os.Environ(), roleVar+"="+role)
		return cmd
	}
	note := func(name, text string) {
		path := filepath.Join(folder, name)
		_ = os.WriteFile(path+".part", []byte(text), 0o600)
		_ = os.Rename(path+".part", path)
	}
	switch os.Getenv(roleVar) {
	case "":
		os.Exit(m.Run())
	case "command": // What an assistant runs: it starts the panel and ends.
		for { // Until the test puts it in the job.
			if _, err := os.Stat(filepath.Join(folder, "go")); err == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		tied, err := startDetached(func() *exec.Cmd { return again("panel") })
		own := again("browser")
		_ = own.Start()
		note("own", strconv.Itoa(own.Process.Pid))
		note("started", fmt.Sprint(tied, " ", err))
	case "panel":
		_ = again("child").Run()
		browser := again("browser")
		_ = browser.Start()
		note("browser", strconv.Itoa(browser.Process.Pid))
		note("panel", strconv.Itoa(os.Getpid()))
		time.Sleep(20 * time.Second)
	case "browser":
		time.Sleep(20 * time.Second)
	case "child": // The same as git: a console program.
		window, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow").Call()
		visible, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("IsWindowVisible").Call(window)
		note("child", fmt.Sprint(window != 0 && visible != 0))
	}
	os.Exit(0)
}

func waitFor(t *testing.T, folder, name string) string {
	t.Helper()
	for range 150 {
		if raw, err := os.ReadFile(filepath.Join(folder, name)); err == nil {
			return string(raw)
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("no %s after 15 seconds", name)
	return ""
}

// The owner's first trial on Windows: a window blinked on every look of the
// panel, and the panel ended together with the command that opened it.
func TestPanelStaysWithoutWindows(t *testing.T) {
	for name, limit := range map[string]uint32{
		"its job lets it leave": windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK,
		"its job keeps it":      windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
	} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(self)
			cmd.Env = append(os.Environ(), roleVar+"=command", "YIZ_AI_PANEL_TEST_FOLDER="+folder)
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			job, err := windows.CreateJobObject(nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: limit}}
			if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
				t.Fatal(err)
			}
			process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
			if err != nil {
				t.Fatal(err)
			}
			if err := windows.AssignProcessToJobObject(job, process); err != nil {
				t.Fatal(err)
			}
			windows.CloseHandle(process)
			if err := os.WriteFile(filepath.Join(folder, "go"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			started := waitFor(t, folder, "started")
			tied := strings.HasPrefix(started, "true")
			if !strings.HasSuffix(started, " <nil>") {
				t.Fatalf("the panel did not start: %s", started)
			}
			if visible := waitFor(t, folder, "child"); visible != "false" {
				t.Error("a program of the panel opened a window")
			}
			number := func(name string) int {
				pid, err := strconv.Atoi(waitFor(t, folder, name))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if left, err := os.FindProcess(pid); err == nil {
						_ = left.Kill()
					}
				})
				return pid
			}
			pid, browser, own := number("panel"), number("browser"), number("own")
			_ = cmd.Wait()
			windows.CloseHandle(job)
			time.Sleep(time.Second)
			if alive := pidAlive(pid); alive == tied {
				t.Errorf("alive = %v and tied = %v: the owner is told the opposite", alive, tied)
			}
			// Why the panel, and not the command, opens the page.
			if pidAlive(own) {
				t.Error("a browser of the command outlived its job: Open can be simpler")
			}
			if alive := pidAlive(browser); alive == tied {
				t.Errorf("the browser of the panel: alive = %v, tied = %v", alive, tied)
			}
			if want := limit&windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK == 0; tied != want {
				t.Errorf("tied = %v, want %v", tied, want)
			}
		})
	}
}
