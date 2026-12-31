package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/mcp"
	yizBrainsrv "github.com/PeterRDev3l0per/yiz-ai/brain/internal/server"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/setup"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
	yizBrainsync "github.com/PeterRDev3l0per/yiz-ai/brain/internal/sync"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
	mcpserver "github.com/mark3labs/mcp-go/server"
	_ "modernc.org/sqlite"
)

type exitCode int

type stubCloudAutosyncManager struct {
	onRun    func()
	notified int
}

type stubCloudRuntimeServer struct {
	started bool
	err     error
}

type stubManifestReader struct {
	manifest *yizBrainsync.Manifest
	err      error
}

func (s stubManifestReader) ReadManifest(context.Context, string) (*yizBrainsync.Manifest, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.manifest != nil {
		return s.manifest, nil
	}
	return &yizBrainsync.Manifest{}, nil
}

func (m *stubCloudAutosyncManager) Run(ctx context.Context) {
	if m.onRun != nil {
		m.onRun()
	}
	<-ctx.Done()
}

func (m *stubCloudAutosyncManager) NotifyDirty() {
	m.notified++
}

func captureOutputAndRecover(t *testing.T, fn func()) (stdout string, stderr string, recovered any) {
	t.Helper()

	oldOut := os.Stdout
	oldErr := os.Stderr

	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatalf("stderr pipe: %v", err)
	}

	os.Stdout = outW
	os.Stderr = errW

	func() {
		defer func() {
			recovered = recover()
		}()
		fn()
	}()

	_ = outW.Close()
	_ = errW.Close()
	os.Stdout = oldOut
	os.Stderr = oldErr

	outBytes, err := io.ReadAll(outR)
	if err != nil {
		t.Fatalf("read stdout: %v", err)
	}
	errBytes, err := io.ReadAll(errR)
	if err != nil {
		t.Fatalf("read stderr: %v", err)
	}

	return string(outBytes), string(errBytes), recovered
}

func stubExitWithPanic(t *testing.T) {
	t.Helper()
	old := exitFunc
	exitFunc = func(code int) { panic(exitCode(code)) }
	t.Cleanup(func() { exitFunc = old })
}

func TestMainDataDirEnvBlankUsesDefault(t *testing.T) {
	stubExitWithPanic(t)

	oldStoreDefaultConfig := storeDefaultConfig
	t.Cleanup(func() { storeDefaultConfig = oldStoreDefaultConfig })

	cwd := t.TempDir()
	withCwd(t, cwd)

	explicitDataDir := " explicit-data-dir "
	if runtime.GOOS == "windows" {
		// Windows does not preserve trailing spaces in directory names.
		explicitDataDir = " explicit-data-dir"
	}

	tests := []struct {
		name          string
		unsetEnv      bool
		envValue      string
		createDataDir bool
		wantDataDir   func(defaultDir string) string
	}{
		{
			name:        "absent uses default",
			unsetEnv:    true,
			wantDataDir: func(defaultDir string) string { return defaultDir },
		},
		{
			name:        "empty uses default",
			envValue:    "",
			wantDataDir: func(defaultDir string) string { return defaultDir },
		},
		{
			name:        "whitespace only uses default",
			envValue:    " \t\n ",
			wantDataDir: func(defaultDir string) string { return defaultDir },
		},
		{
			name:          "explicit path is preserved",
			envValue:      explicitDataDir,
			createDataDir: true,
			wantDataDir:   func(string) string { return filepath.Join(cwd, explicitDataDir) },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			defaultDir := filepath.Join(t.TempDir(), "default")
			storeDefaultConfig = func() (store.Config, error) {
				return store.Config{DataDir: defaultDir}, nil
			}

			if tc.unsetEnv {
				previous, wasSet := os.LookupEnv("YIZ_BRAIN_DATA_DIR")
				if err := os.Unsetenv("YIZ_BRAIN_DATA_DIR"); err != nil {
					t.Fatalf("unset YIZ_BRAIN_DATA_DIR: %v", err)
				}
				t.Cleanup(func() {
					if wasSet {
						_ = os.Setenv("YIZ_BRAIN_DATA_DIR", previous)
						return
					}
					_ = os.Unsetenv("YIZ_BRAIN_DATA_DIR")
				})
			} else {
				t.Setenv("YIZ_BRAIN_DATA_DIR", tc.envValue)
			}

			wantDataDir := tc.wantDataDir(defaultDir)
			if tc.createDataDir {
				if err := os.MkdirAll(wantDataDir, 0o755); err != nil {
					t.Fatalf("create explicit data directory: %v", err)
				}
			}

			withArgs(t, "yiz-brain", "instance-id")
			stdout, stderr, recovered := captureOutputAndRecover(t, main)
			if recovered != nil || stderr != "" {
				t.Fatalf("instance-id should succeed, panic=%v stderr=%q", recovered, stderr)
			}

			id := strings.TrimSpace(stdout)
			if len(id) != 32 {
				t.Fatalf("instance ID length = %d, want 32: %q", len(id), id)
			}
			for _, char := range id {
				if char < '0' || char > '9' && char < 'a' || char > 'f' {
					t.Fatalf("instance ID = %q, want lowercase hex", id)
				}
			}

			if _, err := os.Stat(filepath.Join(wantDataDir, ".instance-id")); err != nil {
				t.Fatalf("instance ID file in expected data directory: %v", err)
			}
		})
	}
}

func stubRuntimeHooks(t *testing.T) {
	t.Helper()
	oldStoreNew := storeNew
	oldNewHTTPServer := newHTTPServer
	oldListenLocalStartup := listenLocalStartup
	oldStartHTTP := startHTTP
	oldNewMCPServer := newMCPServer
	oldNewMCPServerWithTools := newMCPServerWithTools
	oldServeMCP := serveMCP
	oldNewTUIModel := newTUIModel
	oldNewTeaProgram := newTeaProgram
	oldRunTeaProgram := runTeaProgram
	oldSetupSupportedAgents := setupSupportedAgents
	oldSetupInstallAgent := setupInstallAgent
	oldScanInputLine := scanInputLine
	oldStoreSearch := storeSearch
	oldStoreAddObservation := storeAddObservation
	oldStoreTimeline := storeTimeline
	oldStoreFormatContext := storeFormatContext
	oldStoreStats := storeStats
	oldStoreExport := storeExport
	oldJSONMarshalIndent := jsonMarshalIndent
	oldSyncStatus := syncStatus
	oldSyncImport := syncImport
	oldSyncExport := syncExport

	storeNew = store.New
	newHTTPServer = func(s *store.Store, _ int) *yizBrainsrv.Server { return yizBrainsrv.New(s, 0) }
	listenLocalStartup = func(int) (*yizBrainsrv.LocalStartup, error) { return nil, nil }
	startHTTP = func(_ *yizBrainsrv.Server) error { return nil }
	newMCPServer = func(s *store.Store) *mcpserver.MCPServer {
		return mcpserver.NewMCPServer("test", "0", mcpserver.WithRecovery())
	}
	newMCPServerWithTools = func(s *store.Store, allowlist map[string]bool) *mcpserver.MCPServer {
		return mcpserver.NewMCPServer("test", "0", mcpserver.WithRecovery())
	}
	serveMCP = func(_ *mcpserver.MCPServer, _ ...mcpserver.StdioOption) error { return nil }
	newTUIModel = func(_ *store.Store) tui.Model { return tui.New(nil, "") }
	newTeaProgram = func(tea.Model, ...tea.ProgramOption) *tea.Program { return &tea.Program{} }
	runTeaProgram = func(*tea.Program) (tea.Model, error) { return nil, nil }
	setupSupportedAgents = setup.SupportedAgents
	setupInstallAgent = setup.Install
	scanInputLine = fmt.Scanln
	storeSearch = func(s *store.Store, query string, opts store.SearchOptions) ([]store.SearchResult, error) {
		return s.Search(query, opts)
	}
	storeAddObservation = func(s *store.Store, p store.AddObservationParams) (int64, error) {
		return s.AddObservation(p)
	}
	storeTimeline = func(s *store.Store, observationID int64, before, after int) (*store.TimelineResult, error) {
		return s.Timeline(observationID, before, after)
	}
	storeFormatContext = func(s *store.Store, project, scope string) (string, error) {
		return s.FormatContext(project, scope)
	}
	storeStats = func(s *store.Store) (*store.Stats, error) { return s.Stats() }
	storeExport = func(s *store.Store) (*store.ExportData, error) { return s.Export() }
	jsonMarshalIndent = json.MarshalIndent
	syncStatus = func(sy *yizBrainsync.Syncer) (localChunks int, remoteChunks int, pendingImport int, err error) {
		return sy.Status()
	}
	syncImport = func(sy *yizBrainsync.Syncer) (*yizBrainsync.ImportResult, error) { return sy.Import() }
	syncExport = func(sy *yizBrainsync.Syncer, createdBy, project string) (*yizBrainsync.SyncResult, error) {
		return sy.Export(createdBy, project)
	}

	t.Cleanup(func() {
		storeNew = oldStoreNew
		newHTTPServer = oldNewHTTPServer
		listenLocalStartup = oldListenLocalStartup
		startHTTP = oldStartHTTP
		newMCPServer = oldNewMCPServer
		newMCPServerWithTools = oldNewMCPServerWithTools
		serveMCP = oldServeMCP
		newTUIModel = oldNewTUIModel
		newTeaProgram = oldNewTeaProgram
		runTeaProgram = oldRunTeaProgram
		setupSupportedAgents = oldSetupSupportedAgents
		setupInstallAgent = oldSetupInstallAgent
		scanInputLine = oldScanInputLine
		storeSearch = oldStoreSearch
		storeAddObservation = oldStoreAddObservation
		storeTimeline = oldStoreTimeline
		storeFormatContext = oldStoreFormatContext
		storeStats = oldStoreStats
		storeExport = oldStoreExport
		jsonMarshalIndent = oldJSONMarshalIndent
		syncStatus = oldSyncStatus
		syncImport = oldSyncImport
		syncExport = oldSyncExport
	})
}

func TestFatal(t *testing.T) {
	stubExitWithPanic(t)
	_, stderr, recovered := captureOutputAndRecover(t, func() {
		fatal(errors.New("boom"))
	})

	code, ok := recovered.(exitCode)
	if !ok || int(code) != 1 {
		t.Fatalf("expected exit code 1 panic, got %v", recovered)
	}
	if !strings.Contains(stderr, "yiz-brain: boom") {
		t.Fatalf("fatal stderr mismatch: %q", stderr)
	}
}

func TestCmdServeWiresBuildVersionIntoHealth(t *testing.T) {
	cfg := testConfig(t)
	stubRuntimeHooks(t)
	withArgs(t, "yiz-brain", "serve")
	t.Setenv("YIZ_BRAIN_CLOUD_AUTOSYNC", "")

	const buildVersion = "test-build-version"
	oldVersion := version
	version = buildVersion
	t.Cleanup(func() { version = oldVersion })

	checkedHealth := false
	startHTTP = func(srv *yizBrainsrv.Server) error {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		res := httptest.NewRecorder()
		srv.Handler().ServeHTTP(res, req)

		if res.Code != http.StatusOK {
			t.Fatalf("health status=%d want=%d", res.Code, http.StatusOK)
		}
		var health struct {
			Version string `json:"version"`
		}
		if err := json.NewDecoder(res.Body).Decode(&health); err != nil {
			t.Fatalf("decode health response: %v", err)
		}
		if health.Version != buildVersion {
			t.Fatalf("health version=%q want=%q", health.Version, buildVersion)
		}
		checkedHealth = true
		return nil
	}

	cmdServe(cfg)
	if !checkedHealth {
		t.Fatal("cmdServe did not start the HTTP server")
	}
}

func TestCmdServeParsesPortAndErrors(t *testing.T) {
	cfg := testConfig(t)
	stubRuntimeHooks(t)

	tests := []struct {
		name      string
		envPort   string
		argPort   string
		wantPort  int
		startErr  error
		wantFatal bool
		wantError string
	}{
		{name: "default port", wantPort: 7447},
		{name: "env port", envPort: "8123", wantPort: 8123},
		{name: "arg overrides env", envPort: "8123", argPort: "9001", wantPort: 9001},
		{name: "invalid env keeps default", envPort: "nope", wantPort: 7447},
		{name: "invalid argument is rejected", envPort: "8123", argPort: "bad", wantPort: -1, wantFatal: true, wantError: "opción de serve desconocida"},
		{name: "start failure", wantPort: 7447, startErr: errors.New("listen failed"), wantFatal: true, wantError: "listen failed"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubExitWithPanic(t)
			t.Setenv("YIZ_BRAIN_SOCKET", "")
			if tc.envPort != "" {
				t.Setenv("YIZ_BRAIN_PORT", tc.envPort)
			} else {
				t.Setenv("YIZ_BRAIN_PORT", "")
			}

			args := []string{"yiz-brain", "serve"}
			if tc.argPort != "" {
				args = append(args, tc.argPort)
			}
			withArgs(t, args...)

			seenPort := -1
			newHTTPServer = func(s *store.Store, port int) *yizBrainsrv.Server {
				seenPort = port
				return yizBrainsrv.New(s, 0)
			}
			startHTTP = func(_ *yizBrainsrv.Server) error {
				return tc.startErr
			}

			_, stderr, recovered := captureOutputAndRecover(t, func() {
				if err := cmdServe(cfg); err != nil {
					fatal(err)
				}
			})

			if seenPort != tc.wantPort {
				t.Fatalf("port=%d want=%d", seenPort, tc.wantPort)
			}
			if tc.wantFatal {
				if _, ok := recovered.(exitCode); !ok {
					t.Fatalf("expected fatal exit, got %v", recovered)
				}
				if !strings.Contains(stderr, tc.wantError) {
					t.Fatalf("stderr missing expected error: %q", stderr)
				}
			} else if recovered != nil {
				t.Fatalf("expected no panic, got %v", recovered)
			}
		})
	}
}

func TestCmdServeGenerationChangeReturnsTerminalError(t *testing.T) {
	run, ok := any(cmdServe).(func(store.Config) error)
	if !ok {
		t.Fatal("cmdServe cannot return a terminal cause after cleanup")
	}
	stubRuntimeHooks(t)
	withArgs(t, "yiz-brain", "serve")
	t.Setenv("YIZ_BRAIN_SOCKET", "")
	oldNotify := serveGenerationInvalidated
	t.Cleanup(func() { serveGenerationInvalidated = oldNotify })
	notification := make(chan struct{}, 1)
	serveGenerationInvalidated = func(*yizBrainsrv.Server) <-chan struct{} { return notification }
	startHTTP = func(*yizBrainsrv.Server) error { notification <- struct{}{}; return nil }
	var diagnostic bytes.Buffer
	oldLog := log.Writer()
	log.SetOutput(&diagnostic)
	t.Cleanup(func() { log.SetOutput(oldLog) })
	cfg := testConfig(t)
	var opened *store.Store
	storeNew = func(cfg store.Config) (*store.Store, error) {
		var err error
		opened, err = store.New(cfg)
		return opened, err
	}
	err := run(cfg)
	if _, err := opened.Stats(); err == nil {
		t.Fatal("store not closed before return")
	}
	const message = "[yiz-brain] la base de datos cambió; el servidor se detiene. Vuelve a abrir yiz-brain"
	if strings.Count(diagnostic.String(), message) != 1 || strings.Contains(diagnostic.String(), cfg.DataDir) {
		t.Fatalf("unsafe or duplicate diagnostic: %q", diagnostic.String())
	}
	if !errors.Is(err, store.ErrDatabaseGenerationChanged) {
		t.Fatalf("terminal cause = %v", err)
	}
}

// This accessor seam proves owner consultation before store close, not a blocked
// handler integration or real store invalidation. The notification stays empty.
func TestCmdServeStickyGenerationWithoutNotification(t *testing.T) {
	for _, trigger := range []string{"signal", "serve_error", "serve_nil"} {
		for _, state := range []string{"sticky", "nil", "transient"} {
			t.Run(trigger+"/"+state, func(t *testing.T) {
				stubRuntimeHooks(t)
				withArgs(t, "yiz-brain", "serve")
				t.Setenv("YIZ_BRAIN_SOCKET", "")
				oldGeneration := serveGenerationInvalidated
				oldAccessor, oldNotify, oldStop := serveGenerationError, notifySignals, stopSignals
				t.Cleanup(func() {
					serveGenerationInvalidated = oldGeneration
					serveGenerationError, notifySignals, stopSignals = oldAccessor, oldNotify, oldStop
				})
				notification := make(chan struct{})
				serveGenerationInvalidated = func(*yizBrainsrv.Server) <-chan struct{} { return notification }
				notifySignals = func(ch chan<- os.Signal, _ ...os.Signal) {
					if trigger == "signal" {
						ch <- syscall.SIGTERM
					}
				}
				stopSignals = func(chan<- os.Signal) {}
				var original error
				if trigger == "serve_error" {
					original = errors.New("serving loop failed")
				}
				release, serverDone := make(chan struct{}), make(chan struct{})
				startHTTP = func(*yizBrainsrv.Server) error {
					defer close(serverDone)
					if trigger == "signal" {
						<-release
					}
					return original
				}
				var reads int
				var observed error
				switch state {
				case "sticky":
					observed = fmt.Errorf("private fixture detail: %w", store.ErrDatabaseGenerationChanged)
				case "transient":
					observed = errors.New("private transient fixture detail")
				}
				serveGenerationError = func(s *store.Store) error {
					reads++
					if _, err := s.Stats(); err != nil {
						t.Fatalf("store closed before sticky accessor: %v", err)
					}
					return observed
				}
				var diagnostic bytes.Buffer
				oldLog := log.Writer()
				log.SetOutput(&diagnostic)
				t.Cleanup(func() { log.SetOutput(oldLog) })
				var opened *store.Store
				storeNew = func(cfg store.Config) (*store.Store, error) {
					var err error
					opened, err = store.New(cfg)
					return opened, err
				}
				err := cmdServe(testConfig(t))
				close(release)
				<-serverDone
				if _, err := opened.Stats(); err == nil {
					t.Fatal("store not closed before return")
				}
				want, count := original, 0
				if state == "sticky" {
					want, count = store.ErrDatabaseGenerationChanged, 1
				}
				if err != want {
					t.Fatalf("terminal cause = %v, want %v", err, want)
				}
				if reads != 1 {
					t.Fatalf("accessor reads = %d, want 1", reads)
				}
				const message = "[yiz-brain] la base de datos cambió; el servidor se detiene. Vuelve a abrir yiz-brain"
				if strings.Count(diagnostic.String(), message) != count || strings.Contains(diagnostic.String(), "private") {
					t.Fatalf("diagnostic = %q, want %d privacy-safe generation messages", diagnostic.String(), count)
				}
			})
		}
	}
}

func TestCmdServeResultShutdownGenerationPrecedence(t *testing.T) {
	for _, generation := range []bool{false, true} {
		t.Run(fmt.Sprintf("late_generation=%t", generation), func(t *testing.T) {
			stubRuntimeHooks(t)
			withArgs(t, "yiz-brain", "serve")
			t.Setenv("YIZ_BRAIN_SOCKET", "")
			oldGeneration := serveGenerationInvalidated
			oldNotify, oldStop := notifySignals, stopSignals
			t.Cleanup(func() {
				serveGenerationInvalidated = oldGeneration
				notifySignals, stopSignals = oldNotify, oldStop
			})
			notification := make(chan struct{}, 1)
			serveGenerationInvalidated = func(*yizBrainsrv.Server) <-chan struct{} { return notification }
			notifySignals = func(chan<- os.Signal, ...os.Signal) {}
			stopSignals = func(chan<- os.Signal) {}
			serveErr := errors.New("serving loop failed")
			startHTTP = func(*yizBrainsrv.Server) error {
				if generation {
					notification <- struct{}{}
				}
				return serveErr
			}
			cfg := testConfig(t)
			var opened *store.Store
			storeNew = func(cfg store.Config) (*store.Store, error) {
				var err error
				opened, err = store.New(cfg)
				return opened, err
			}
			var diagnostic bytes.Buffer
			oldLog := log.Writer()
			log.SetOutput(&diagnostic)
			t.Cleanup(func() { log.SetOutput(oldLog) })
			err := cmdServe(cfg)
			if _, err := opened.Stats(); err == nil {
				t.Fatal("store not closed before return")
			}
			wantErr := serveErr
			wantDiagnostics := 0
			if generation {
				wantErr = store.ErrDatabaseGenerationChanged
				wantDiagnostics = 1
			}
			if !errors.Is(err, wantErr) {
				t.Fatalf("terminal cause = %v, want %v", err, wantErr)
			}
			const message = "[yiz-brain] la base de datos cambió; el servidor se detiene. Vuelve a abrir yiz-brain"
			if strings.Count(diagnostic.String(), message) != wantDiagnostics {
				t.Fatalf("diagnostic = %q, want count %d", diagnostic.String(), wantDiagnostics)
			}
		})
	}
}

func TestCmdServeSignalShutdownGenerationPrecedence(t *testing.T) {
	for _, generation := range []bool{false, true} {
		t.Run(fmt.Sprintf("late_generation=%t", generation), func(t *testing.T) {
			stubRuntimeHooks(t)
			withArgs(t, "yiz-brain", "serve")
			t.Setenv("YIZ_BRAIN_SOCKET", "")
			oldGeneration := serveGenerationInvalidated
			oldNotify, oldStop := notifySignals, stopSignals
			t.Cleanup(func() {
				serveGenerationInvalidated = oldGeneration
				notifySignals, stopSignals = oldNotify, oldStop
			})
			notification := make(chan struct{}, 1)
			serveGenerationInvalidated = func(*yizBrainsrv.Server) <-chan struct{} { return notification }
			notifySignals = func(ch chan<- os.Signal, _ ...os.Signal) {
				if generation {
					notification <- struct{}{}
				}
				ch <- syscall.SIGTERM
			}
			stopSignals = func(chan<- os.Signal) {}
			release, serverDone := make(chan struct{}), make(chan struct{})
			startHTTP = func(*yizBrainsrv.Server) error { defer close(serverDone); <-release; return nil }
			cfg := testConfig(t)
			var opened *store.Store
			storeNew = func(cfg store.Config) (*store.Store, error) {
				var err error
				opened, err = store.New(cfg)
				return opened, err
			}
			var diagnostic bytes.Buffer
			oldLog := log.Writer()
			log.SetOutput(&diagnostic)
			t.Cleanup(func() { log.SetOutput(oldLog) })
			err := cmdServe(cfg)
			close(release)
			<-serverDone
			if _, err := opened.Stats(); err == nil {
				t.Fatal("store not closed before return")
			}
			if generation && !errors.Is(err, store.ErrDatabaseGenerationChanged) {
				t.Fatalf("late generation terminal cause = %v, want ErrDatabaseGenerationChanged", err)
			}
			if !generation && err != nil {
				t.Fatalf("signal-only terminal cause = %v, want nil", err)
			}
			wantDiagnostics := 0
			if generation {
				wantDiagnostics = 1
			}
			const message = "[yiz-brain] la base de datos cambió; el servidor se detiene. Vuelve a abrir yiz-brain"
			if strings.Count(diagnostic.String(), message) != wantDiagnostics || strings.Contains(diagnostic.String(), cfg.DataDir) {
				t.Fatalf("unsafe or duplicate diagnostic: %q", diagnostic.String())
			}
		})
	}
}

func TestCmdMCPAndTUIBranches(t *testing.T) {
	cfg := testConfig(t)
	stubRuntimeHooks(t)
	stubExitWithPanic(t)

	serveMCP = func(_ *mcpserver.MCPServer, _ ...mcpserver.StdioOption) error { return errors.New("mcp failed") }
	_, mcpErr, recovered := captureOutputAndRecover(t, func() { cmdMCP(cfg) })
	if _, ok := recovered.(exitCode); !ok || !strings.Contains(mcpErr, "mcp failed") {
		t.Fatalf("expected mcp fatal, got panic=%v stderr=%q", recovered, mcpErr)
	}

	serveMCP = func(_ *mcpserver.MCPServer, _ ...mcpserver.StdioOption) error { return nil }
	_, _, recovered = captureOutputAndRecover(t, func() { cmdMCP(cfg) })
	if recovered != nil {
		t.Fatalf("unexpected panic on successful mcp: %v", recovered)
	}

	runTeaProgram = func(*tea.Program) (tea.Model, error) { return nil, errors.New("tui failed") }
	_, tuiErr, recovered := captureOutputAndRecover(t, func() { cmdTUI(cfg) })
	if _, ok := recovered.(exitCode); !ok || !strings.Contains(tuiErr, "tui failed") {
		t.Fatalf("expected tui fatal, got panic=%v stderr=%q", recovered, tuiErr)
	}

	runTeaProgram = func(*tea.Program) (tea.Model, error) { return nil, nil }
	_, _, recovered = captureOutputAndRecover(t, func() { cmdTUI(cfg) })
	if recovered != nil {
		t.Fatalf("unexpected panic on successful tui: %v", recovered)
	}
}

func TestCmdSaveCreatesManualSessionWithCWDDirectory(t *testing.T) {
	stubExitWithPanic(t)
	stubRuntimeHooks(t)

	cfg := testConfig(t)
	cwd := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get wd: %v", err)
	}
	if err := os.Chdir(cwd); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWd) })

	withArgs(t, "yiz-brain", "save", "Manual title", "Manual content", "--project", "manual-proj")
	_, stderr, recovered := captureOutputAndRecover(t, func() { cmdSave(cfg) })
	if recovered != nil || stderr != "" {
		t.Fatalf("cmdSave should succeed, panic=%v stderr=%q", recovered, stderr)
	}

	s, err := store.New(cfg)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()
	session, err := s.GetSession("manual-save-manual-proj")
	if err != nil {
		t.Fatalf("get manual session: %v", err)
	}
	wantDir, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		t.Fatalf("resolve cwd symlinks: %v", err)
	}
	gotDir, err := filepath.EvalSymlinks(session.Directory)
	if err != nil {
		t.Fatalf("resolve session directory symlinks: %v", err)
	}
	if gotDir != wantDir {
		t.Fatalf("manual session directory = %q, want %q", session.Directory, cwd)
	}
}

func TestCmdSetupDirectAndInteractive(t *testing.T) {
	stubRuntimeHooks(t)
	stubExitWithPanic(t)
	cfg := testConfig(t)

	setupInstallAgent = func(agent string) (*setup.Result, error) {
		if agent == "broken" {
			return nil, errors.New("install failed")
		}
		return &setup.Result{Agent: agent, Destination: "/tmp/dest", Files: 2}, nil
	}

	withArgs(t, "yiz-brain", "setup", "codex")
	out, errOut, recovered := captureOutputAndRecover(t, func() { cmdSetup(cfg) })
	if recovered != nil || errOut != "" {
		t.Fatalf("direct setup should succeed, panic=%v stderr=%q", recovered, errOut)
	}
	if !strings.Contains(out, "codex quedó conectado") {
		t.Fatalf("unexpected direct setup output: %q", out)
	}

	withArgs(t, "yiz-brain", "setup", "broken")
	_, errOut, recovered = captureOutputAndRecover(t, func() { cmdSetup(cfg) })
	if _, ok := recovered.(exitCode); !ok || !strings.Contains(errOut, "install failed") {
		t.Fatalf("expected direct setup fatal, panic=%v stderr=%q", recovered, errOut)
	}

	setupSupportedAgents = func() []setup.Agent {
		return []setup.Agent{{Name: "opencode", Description: "OpenCode", InstallDir: "/tmp/opencode"}}
	}
	scanInputLine = func(a ...any) (int, error) {
		p := a[0].(*string)
		*p = "1"
		return 1, nil
	}

	withArgs(t, "yiz-brain", "setup")
	out, errOut, recovered = captureOutputAndRecover(t, func() { cmdSetup(cfg) })
	if recovered != nil || errOut != "" {
		t.Fatalf("interactive setup should succeed, panic=%v stderr=%q", recovered, errOut)
	}
	if !strings.Contains(out, "Conectando opencode") {
		t.Fatalf("unexpected interactive setup output: %q", out)
	}

	scanInputLine = func(a ...any) (int, error) {
		p := a[0].(*string)
		*p = "99"
		return 1, nil
	}
	withArgs(t, "yiz-brain", "setup")
	_, errOut, recovered = captureOutputAndRecover(t, func() { cmdSetup(cfg) })
	if _, ok := recovered.(exitCode); !ok || !strings.Contains(errOut, "Esa opción no existe") {
		t.Fatalf("expected invalid choice exit, panic=%v stderr=%q", recovered, errOut)
	}
}

func TestCmdExportDefaultAndCmdImportErrors(t *testing.T) {
	workDir := t.TempDir()
	withCwd(t, workDir)

	cfg := testConfig(t)
	stubExitWithPanic(t)

	mustSeedObservation(t, cfg, "s-exp-default", "proj", "note", "title", "content", "project")

	withArgs(t, "yiz-brain", "export")
	stdout, stderr, recovered := captureOutputAndRecover(t, func() {
		if _, err := cmdExport(cfg); err != nil {
			fatal(err)
		}
	})
	if recovered != nil || stderr != "" {
		t.Fatalf("export default should succeed, panic=%v stderr=%q", recovered, stderr)
	}
	if !strings.Contains(stdout, "Exportado a yiz-brain-export.json") {
		t.Fatalf("unexpected default export output: %q", stdout)
	}
	if _, err := os.Stat(filepath.Join(workDir, "yiz-brain-export.json")); err != nil {
		t.Fatalf("expected default export file: %v", err)
	}

	badPath := filepath.Join(workDir, "missing", "out.json")
	withArgs(t, "yiz-brain", "export", badPath)
	_, stderr, recovered = captureOutputAndRecover(t, func() {
		if _, err := cmdExport(cfg); err != nil {
			fatal(err)
		}
	})
	if _, ok := recovered.(exitCode); !ok || !strings.Contains(stderr, "out.json") {
		t.Fatalf("expected export write fatal, panic=%v stderr=%q", recovered, stderr)
	}

	withArgs(t, "yiz-brain", "import")
	_, stderr, recovered = captureOutputAndRecover(t, func() { cmdImport(cfg) })
	if _, ok := recovered.(exitCode); !ok || !strings.Contains(stderr, "uso: yiz-brain import") {
		t.Fatalf("expected import usage exit, panic=%v stderr=%q", recovered, stderr)
	}

	withArgs(t, "yiz-brain", "import", filepath.Join(workDir, "nope.json"))
	_, stderr, recovered = captureOutputAndRecover(t, func() { cmdImport(cfg) })
	if _, ok := recovered.(exitCode); !ok || !strings.Contains(stderr, "read") {
		t.Fatalf("expected import read fatal, panic=%v stderr=%q", recovered, stderr)
	}

	invalidJSON := filepath.Join(workDir, "invalid.json")
	if err := os.WriteFile(invalidJSON, []byte("{invalid"), 0644); err != nil {
		t.Fatalf("write invalid json: %v", err)
	}
	withArgs(t, "yiz-brain", "import", invalidJSON)
	_, stderr, recovered = captureOutputAndRecover(t, func() { cmdImport(cfg) })
	if _, ok := recovered.(exitCode); !ok || !strings.Contains(stderr, "parse") {
		t.Fatalf("expected import parse fatal, panic=%v stderr=%q", recovered, stderr)
	}
}

func TestMainDispatchServeMCPAndTUI(t *testing.T) {
	stubRuntimeHooks(t)

	t.Setenv("YIZ_BRAIN_DATA_DIR", t.TempDir())
	withArgs(t, "yiz-brain", "serve", "8088")
	_, stderr, recovered := captureOutputAndRecover(t, func() { main() })
	if recovered != nil || stderr != "" {
		t.Fatalf("serve dispatch failed: panic=%v stderr=%q", recovered, stderr)
	}

	withArgs(t, "yiz-brain", "mcp")
	_, stderr, recovered = captureOutputAndRecover(t, func() { main() })
	if recovered != nil || stderr != "" {
		t.Fatalf("mcp dispatch failed: panic=%v stderr=%q", recovered, stderr)
	}

	withArgs(t, "yiz-brain", "tui")
	_, stderr, recovered = captureOutputAndRecover(t, func() { main() })
	if recovered != nil || stderr != "" {
		t.Fatalf("tui dispatch failed: panic=%v stderr=%q", recovered, stderr)
	}
}

func TestMainTUISkipsOuterUpdateCheck(t *testing.T) {
	stubRuntimeHooks(t)
	t.Setenv("YIZ_BRAIN_DATA_DIR", t.TempDir())
	withArgs(t, "yiz-brain", "tui")

	checks := 0

	_, stderr, recovered := captureOutputAndRecover(t, func() { main() })
	if recovered != nil || stderr != "" {
		t.Fatalf("tui dispatch failed: panic=%v stderr=%q", recovered, stderr)
	}
	if checks != 0 {
		t.Fatalf("outer tui update checks = %d, want 0", checks)
	}
}

func TestStoreInitFailurePaths(t *testing.T) {
	stubRuntimeHooks(t)
	stubExitWithPanic(t)
	cfg := testConfig(t)
	importFile := filepath.Join(t.TempDir(), "import.json")
	if err := os.WriteFile(importFile, []byte(`{"version":"0.1.0","exported_at":"2026-01-01T00:00:00Z","sessions":[],"observations":[],"prompts":[]}`), 0644); err != nil {
		t.Fatalf("write import file: %v", err)
	}

	storeNew = func(store.Config) (*store.Store, error) {
		return nil, errors.New("store init failed")
	}

	cmds := []func(store.Config){
		func(cfg store.Config) {
			if err := cmdServe(cfg); err != nil {
				fatal(err)
			}
		},
		cmdMCP,
		cmdTUI,
		cmdSearch,
		cmdSave,
		cmdTimeline,
		cmdContext,
		cmdStats,
		func(cfg store.Config) {
			if _, err := cmdExport(cfg); err != nil {
				fatal(err)
			}
		},
		cmdImport,
		cmdSync,
	}

	argsByCmd := [][]string{
		{"yiz-brain", "serve"},
		{"yiz-brain", "mcp"},
		{"yiz-brain", "tui"},
		{"yiz-brain", "search", "q"},
		{"yiz-brain", "save", "t", "c"},
		{"yiz-brain", "timeline", "1"},
		{"yiz-brain", "context"},
		{"yiz-brain", "stats"},
		{"yiz-brain", "export"},
		{"yiz-brain", "import", importFile},
		{"yiz-brain", "sync"},
	}

	for i, fn := range cmds {
		withArgs(t, argsByCmd[i]...)
		_, stderr, recovered := captureOutputAndRecover(t, func() { fn(cfg) })
		if _, ok := recovered.(exitCode); !ok {
			t.Fatalf("command %d: expected exit panic, got %v", i, recovered)
		}
		if !strings.Contains(stderr, "store init failed") {
			t.Fatalf("command %d: expected store failure stderr, got %q", i, stderr)
		}
	}
}

func TestUsageAndValidationExits(t *testing.T) {
	cfg := testConfig(t)
	stubExitWithPanic(t)

	tests := []struct {
		name       string
		args       []string
		run        func(store.Config)
		errSubstr  string
		stderrOnly bool
	}{
		{name: "search usage", args: []string{"yiz-brain", "search"}, run: cmdSearch, errSubstr: "uso: yiz-brain search"},
		{name: "search missing query", args: []string{"yiz-brain", "search", "--limit", "3"}, run: cmdSearch, errSubstr: "falta el texto que quieres buscar"},
		{name: "save usage", args: []string{"yiz-brain", "save", "title"}, run: cmdSave, errSubstr: "uso: yiz-brain save"},
		{name: "timeline usage", args: []string{"yiz-brain", "timeline"}, run: cmdTimeline, errSubstr: "uso: yiz-brain timeline"},
		{name: "timeline invalid id", args: []string{"yiz-brain", "timeline", "abc"}, run: cmdTimeline, errSubstr: "no es el número de una memoria"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			withArgs(t, tc.args...)
			_, stderr, recovered := captureOutputAndRecover(t, func() { tc.run(cfg) })
			if _, ok := recovered.(exitCode); !ok {
				t.Fatalf("expected exit panic, got %v", recovered)
			}
			if !strings.Contains(stderr, tc.errSubstr) {
				t.Fatalf("stderr missing %q: %q", tc.errSubstr, stderr)
			}
		})
	}
}

func TestMainDispatchRemainingCommands(t *testing.T) {
	stubRuntimeHooks(t)
	stubExitWithPanic(t)
	withCwd(t, t.TempDir())

	dataDir := t.TempDir()
	t.Setenv("YIZ_BRAIN_DATA_DIR", dataDir)

	seedCfg, scErr := store.DefaultConfig()
	if scErr != nil {
		t.Fatalf("DefaultConfig: %v", scErr)
	}
	seedCfg.DataDir = dataDir
	focusID := mustSeedObservation(t, seedCfg, "s-main", "main-proj", "note", "focus", "focus content", "project")
	t.Setenv("YIZ_BRAIN_PROJECT", "main-proj")

	importFile := filepath.Join(t.TempDir(), "import.json")
	if err := os.WriteFile(importFile, []byte(`{"version":"0.1.0","exported_at":"2026-01-01T00:00:00Z","sessions":[],"observations":[],"prompts":[]}`), 0644); err != nil {
		t.Fatalf("write import file: %v", err)
	}

	setupInstallAgent = func(agent string) (*setup.Result, error) {
		return &setup.Result{Agent: agent, Destination: "/tmp/dest", Files: 1}, nil
	}

	tests := []struct {
		name string
		args []string
	}{
		{name: "search", args: []string{"yiz-brain", "search", "focus"}},
		{name: "save", args: []string{"yiz-brain", "save", "t", "c"}},
		{name: "timeline", args: []string{"yiz-brain", "timeline", fmt.Sprintf("%d", focusID)}},
		{name: "context", args: []string{"yiz-brain", "context", "main-proj"}},
		{name: "stats", args: []string{"yiz-brain", "stats"}},
		{name: "export", args: []string{"yiz-brain", "export", filepath.Join(t.TempDir(), "exp.json")}},
		{name: "import", args: []string{"yiz-brain", "import", importFile}},
		{name: "sync", args: []string{"yiz-brain", "sync", "--all"}},
		{name: "setup", args: []string{"yiz-brain", "setup", "codex"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			withArgs(t, tc.args...)
			_, stderr, recovered := captureOutputAndRecover(t, func() { main() })
			if recovered != nil {
				t.Fatalf("main panic for %s: %v stderr=%q", tc.name, recovered, stderr)
			}
		})
	}
}

func TestCmdSyncAdditionalBranches(t *testing.T) {
	stubExitWithPanic(t)

	t.Run("all projects empty export message", func(t *testing.T) {
		workDir := t.TempDir()
		withCwd(t, workDir)
		cfg := testConfig(t)

		withArgs(t, "yiz-brain", "sync", "--all")
		stdout, stderr, recovered := captureOutputAndRecover(t, func() { cmdSync(cfg) })
		if recovered != nil || stderr != "" {
			t.Fatalf("expected clean run, panic=%v stderr=%q", recovered, stderr)
		}
		if !strings.Contains(stdout, "Exportando las memorias de todos los proyectos") || !strings.Contains(stdout, "No hay nada nuevo") {
			t.Fatalf("unexpected output: %q", stdout)
		}
	})

	t.Run("status parse error", func(t *testing.T) {
		workDir := t.TempDir()
		withCwd(t, workDir)
		cfg := testConfig(t)

		if err := os.MkdirAll(filepath.Join(workDir, ".yiz-brain"), 0755); err != nil {
			t.Fatalf("mkdir .yiz-brain: %v", err)
		}
		if err := os.WriteFile(filepath.Join(workDir, ".yiz-brain", "manifest.json"), []byte("{bad json"), 0644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}

		withArgs(t, "yiz-brain", "sync", "--status")
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdSync(cfg) })
		if _, ok := recovered.(exitCode); !ok {
			t.Fatalf("expected fatal exit, got %v", recovered)
		}
		if !strings.Contains(stderr, "parse manifest") {
			t.Fatalf("unexpected stderr: %q", stderr)
		}
	})

	t.Run("import parse error", func(t *testing.T) {
		workDir := t.TempDir()
		withCwd(t, workDir)
		cfg := testConfig(t)

		if err := os.MkdirAll(filepath.Join(workDir, ".yiz-brain"), 0755); err != nil {
			t.Fatalf("mkdir .yiz-brain: %v", err)
		}
		if err := os.WriteFile(filepath.Join(workDir, ".yiz-brain", "manifest.json"), []byte("{bad json"), 0644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}

		withArgs(t, "yiz-brain", "sync", "--import")
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdSync(cfg) })
		if _, ok := recovered.(exitCode); !ok {
			t.Fatalf("expected fatal exit, got %v", recovered)
		}
		if !strings.Contains(stderr, "parse manifest") {
			t.Fatalf("unexpected stderr: %q", stderr)
		}
	})

	t.Run("export parse error", func(t *testing.T) {
		workDir := t.TempDir()
		withCwd(t, workDir)
		cfg := testConfig(t)

		if err := os.MkdirAll(filepath.Join(workDir, ".yiz-brain"), 0755); err != nil {
			t.Fatalf("mkdir .yiz-brain: %v", err)
		}
		if err := os.WriteFile(filepath.Join(workDir, ".yiz-brain", "manifest.json"), []byte("{bad json"), 0644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}

		withArgs(t, "yiz-brain", "sync")
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdSync(cfg) })
		if _, ok := recovered.(exitCode); !ok {
			t.Fatalf("expected fatal exit, got %v", recovered)
		}
		if !strings.Contains(stderr, "parse manifest") {
			t.Fatalf("unexpected stderr: %q", stderr)
		}
	})
}

func TestCmdSyncRejectsCombinedProjectSelectorsBeforeStoreConstruction(t *testing.T) {
	for _, args := range [][]string{
		{"yiz-brain", "sync", "--all", "--project", "alpha"},
		{"yiz-brain", "sync", "--project", "alpha", "--all"},
	} {
		t.Run(strings.Join(args[2:], " "), func(t *testing.T) {
			stubExitWithPanic(t)
			calledStoreNew := false
			originalStoreNew := storeNew
			storeNew = func(store.Config) (*store.Store, error) {
				calledStoreNew = true
				return nil, errors.New("store must not be constructed")
			}
			t.Cleanup(func() { storeNew = originalStoreNew })

			withArgs(t, args...)
			_, stderr, recovered := captureOutputAndRecover(t, func() { cmdSync(testConfig(t)) })
			if _, ok := recovered.(exitCode); !ok {
				t.Fatalf("expected combined selectors to exit, got %v", recovered)
			}
			if !strings.Contains(stderr, "--all y --project no se pueden usar juntos") {
				t.Fatalf("combined selector error = %q", stderr)
			}
			if calledStoreNew {
				t.Fatal("combined selectors constructed a store")
			}
		})
	}

	for _, args := range [][]string{
		{"yiz-brain", "sync", "--all", "--status"},
		{"yiz-brain", "sync", "--project", "alpha", "--status"},
	} {
		t.Run(strings.Join(args[2:], " "), func(t *testing.T) {
			stubExitWithPanic(t)
			withCwd(t, t.TempDir())
			withArgs(t, args...)
			stdout, stderr, recovered := captureOutputAndRecover(t, func() { cmdSync(testConfig(t)) })
			if recovered != nil || stderr != "" || !strings.Contains(stdout, "Sincronización:") {
				t.Fatalf("valid selector failed: stdout=%q stderr=%q panic=%v", stdout, stderr, recovered)
			}
		})
	}
}

func TestCmdImportStoreImportFailure(t *testing.T) {
	stubExitWithPanic(t)
	cfg := testConfig(t)

	badImport := filepath.Join(t.TempDir(), "bad-import.json")
	badJSON := `{
		"version":"0.1.0",
		"exported_at":"2026-01-01T00:00:00Z",
		"sessions":[],
		"observations":[{"id":1,"session_id":"missing-session","type":"note","title":"x","content":"y","scope":"project","revision_count":1,"duplicate_count":1,"created_at":"2026-01-01 00:00:00","updated_at":"2026-01-01 00:00:00"}],
		"prompts":[]
	}`
	if err := os.WriteFile(badImport, []byte(badJSON), 0644); err != nil {
		t.Fatalf("write bad import: %v", err)
	}

	withArgs(t, "yiz-brain", "import", badImport)
	_, stderr, recovered := captureOutputAndRecover(t, func() { cmdImport(cfg) })
	if _, ok := recovered.(exitCode); !ok {
		t.Fatalf("expected fatal exit, got %v", recovered)
	}
	if !strings.Contains(stderr, "import observation") {
		t.Fatalf("unexpected stderr: %q", stderr)
	}
}

func TestCmdSearchAndSaveDanglingFlags(t *testing.T) {
	stubExitWithPanic(t)
	cfg := testConfig(t)

	withArgs(t, "yiz-brain", "save", "dangling-title", "dangling-content", "--type")
	_, stderr, recovered := captureOutputAndRecover(t, func() { cmdSave(cfg) })
	if _, ok := recovered.(exitCode); !ok {
		t.Fatalf("save with dangling flag panic = %v, want exitCode", recovered)
	}
	if !strings.Contains(stderr, "--type necesita un valor") {
		t.Fatalf("save with dangling flag stderr = %q, want --type necesita un valor", stderr)
	}
	if _, err := os.Stat(filepath.Join(cfg.DataDir, "yiz-brain.db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("save with dangling flag opened store or left state: %v", err)
	}

	withArgs(t, "yiz-brain", "save", "dangling-title", "dangling-content")
	stdout, stderr, recovered := captureOutputAndRecover(t, func() { cmdSave(cfg) })
	if recovered != nil || stderr != "" {
		t.Fatalf("valid save failed, panic=%v stderr=%q", recovered, stderr)
	}
	if !strings.Contains(stdout, "Memoria guardada:") {
		t.Fatalf("unexpected valid save output: %q", stdout)
	}

	withArgs(t, "yiz-brain", "search", "dangling-content", "--limit", "not-a-number", "--project")
	stdout, stderr, recovered = captureOutputAndRecover(t, func() { cmdSearch(cfg) })
	if recovered != nil || stderr != "" {
		t.Fatalf("search with dangling flags failed, panic=%v stderr=%q", recovered, stderr)
	}
	if !strings.Contains(stdout, "Memorias encontradas") {
		t.Fatalf("unexpected search output: %q", stdout)
	}
}

func TestCmdSearchForwardsMatchModeWithoutChangingQuery(t *testing.T) {
	cfg := testConfig(t)

	var gotQuery string
	var gotOpts store.SearchOptions
	oldStoreSearch := storeSearch
	storeSearch = func(_ *store.Store, query string, opts store.SearchOptions) ([]store.SearchResult, error) {
		gotQuery = query
		gotOpts = opts
		return nil, nil
	}
	t.Cleanup(func() { storeSearch = oldStoreSearch })

	withArgs(t, "yiz-brain", "search", "auth", "compliance", "session", "--all", "--match", "any")
	_, stderr, recovered := captureOutputAndRecover(t, func() { cmdSearch(cfg) })
	if recovered != nil || stderr != "" {
		t.Fatalf("search failed, panic=%v stderr=%q", recovered, stderr)
	}
	if gotOpts.MatchMode != "any" {
		t.Fatalf("match mode=%q want any", gotOpts.MatchMode)
	}
	if gotQuery != "auth compliance session" {
		t.Fatalf("query=%q want %q", gotQuery, "auth compliance session")
	}
}

func TestCmdSetupHyphenArgFallsBackToInteractive(t *testing.T) {
	stubRuntimeHooks(t)
	stubExitWithPanic(t)
	cfg := testConfig(t)

	setupSupportedAgents = func() []setup.Agent {
		return []setup.Agent{{Name: "codex", Description: "Codex", InstallDir: "/tmp/codex"}}
	}
	setupInstallAgent = func(agent string) (*setup.Result, error) {
		return &setup.Result{Agent: agent, Destination: "/tmp/codex", Files: 1}, nil
	}
	scanInputLine = func(a ...any) (int, error) {
		p := a[0].(*string)
		*p = "1"
		return 1, nil
	}

	withArgs(t, "yiz-brain", "setup", "--not-an-agent")
	stdout, stderr, recovered := captureOutputAndRecover(t, func() { cmdSetup(cfg) })
	if recovered != nil || stderr != "" {
		t.Fatalf("setup interactive fallback failed: panic=%v stderr=%q", recovered, stderr)
	}
	if !strings.Contains(stdout, "¿Qué asistente quieres conectar?") || !strings.Contains(stdout, "Conectando codex") {
		t.Fatalf("unexpected setup output: %q", stdout)
	}
}

func TestCmdTimelineNoBeforeAfterSections(t *testing.T) {
	cfg := testConfig(t)
	focusID := mustSeedObservation(t, cfg, "solo-session", "solo", "note", "focus", "only content", "project")
	t.Setenv("YIZ_BRAIN_PROJECT", "solo")

	withArgs(t, "yiz-brain", "timeline", fmt.Sprintf("%d", focusID), "--before", "0", "--after", "0")
	stdout, stderr, recovered := captureOutputAndRecover(t, func() { cmdTimeline(cfg) })
	if recovered != nil || stderr != "" {
		t.Fatalf("timeline failed: panic=%v stderr=%q", recovered, stderr)
	}
	if strings.Contains(stdout, "─── Antes ───") || strings.Contains(stdout, "─── Después ───") {
		t.Fatalf("unexpected before/after sections in output: %q", stdout)
	}
}

func TestCmdStatsNoProjectsYet(t *testing.T) {
	cfg := testConfig(t)
	withArgs(t, "yiz-brain", "stats")
	stdout, stderr, recovered := captureOutputAndRecover(t, func() { cmdStats(cfg) })
	if recovered != nil || stderr != "" {
		t.Fatalf("stats failed: panic=%v stderr=%q", recovered, stderr)
	}
	if !strings.Contains(stdout, "Proyectos: ninguno todavía") {
		t.Fatalf("expected empty projects output, got: %q", stdout)
	}
}

func TestCmdSyncImportEmptyAndMixedChunks(t *testing.T) {
	stubExitWithPanic(t)

	t.Run("import with empty manifest", func(t *testing.T) {
		workDir := t.TempDir()
		withCwd(t, workDir)
		cfg := testConfig(t)

		if err := os.MkdirAll(filepath.Join(workDir, ".yiz-brain"), 0755); err != nil {
			t.Fatalf("mkdir .yiz-brain: %v", err)
		}
		if err := os.WriteFile(filepath.Join(workDir, ".yiz-brain", "manifest.json"), []byte(`{"version":1,"chunks":[]}`), 0644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}

		withArgs(t, "yiz-brain", "sync", "--import")
		stdout, stderr, recovered := captureOutputAndRecover(t, func() { cmdSync(cfg) })
		if recovered != nil || stderr != "" {
			t.Fatalf("empty import failed: panic=%v stderr=%q", recovered, stderr)
		}
		if !strings.Contains(stdout, "No hay nada nuevo que importar") || strings.Contains(stdout, "ya importadas") {
			t.Fatalf("unexpected empty import output: %q", stdout)
		}
	})

	t.Run("import new plus skipped chunk", func(t *testing.T) {
		workDir := t.TempDir()
		withCwd(t, workDir)

		exportCfg := testConfig(t)
		importCfg := testConfig(t)

		mustSeedObservation(t, exportCfg, "mix-1", "mix", "note", "one", "content-one", "project")
		withArgs(t, "yiz-brain", "sync", "--all")
		_, _, _ = captureOutputAndRecover(t, func() { cmdSync(exportCfg) })

		withArgs(t, "yiz-brain", "sync", "--import")
		_, _, _ = captureOutputAndRecover(t, func() { cmdSync(importCfg) })

		time.Sleep(1100 * time.Millisecond)
		mustSeedObservation(t, exportCfg, "mix-2", "mix", "note", "two", "content-two", "project")
		withArgs(t, "yiz-brain", "sync", "--all")
		_, _, _ = captureOutputAndRecover(t, func() { cmdSync(exportCfg) })

		withArgs(t, "yiz-brain", "sync", "--import")
		stdout, stderr, recovered := captureOutputAndRecover(t, func() { cmdSync(importCfg) })
		if recovered != nil || stderr != "" {
			t.Fatalf("mixed import failed: panic=%v stderr=%q", recovered, stderr)
		}
		if !strings.Contains(stdout, "Partes nuevas importadas de .yiz-brain/: 1") || !strings.Contains(stdout, "Omitidas:") {
			t.Fatalf("unexpected mixed import output: %q", stdout)
		}
	})
}

func TestCmdSyncImportPrintsRelationCounts(t *testing.T) {
	stubExitWithPanic(t)
	workDir := t.TempDir()
	withCwd(t, workDir)
	cfg := testConfig(t)

	originalSyncImport := syncImport
	t.Cleanup(func() { syncImport = originalSyncImport })
	syncImport = func(*yizBrainsync.Syncer) (*yizBrainsync.ImportResult, error) {
		return &yizBrainsync.ImportResult{RelationsReplayed: 2, RelationsDeferred: 3, RelationsDead: 4}, nil
	}

	withArgs(t, "yiz-brain", "sync", "--import")
	stdout, stderr, recovered := captureOutputAndRecover(t, func() { cmdSync(cfg) })
	if recovered != nil || stderr != "" {
		t.Fatalf("sync import failed: panic=%v stderr=%q", recovered, stderr)
	}
	for _, want := range []string{"No hay nada nuevo que importar", "Relaciones aplicadas:   2", "Relaciones en espera:   3", "Relaciones descartadas: 4"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected output to contain %q, got %q", want, stdout)
		}
	}
}

func TestCommandErrorSeamsAndUncoveredBranches(t *testing.T) {
	stubRuntimeHooks(t)
	stubExitWithPanic(t)
	cfg := testConfig(t)

	assertFatal := func(t *testing.T, stderr string, recovered any, want string) {
		t.Helper()
		if _, ok := recovered.(exitCode); !ok {
			t.Fatalf("expected fatal exit, got %v", recovered)
		}
		if !strings.Contains(stderr, want) {
			t.Fatalf("stderr missing %q: %q", want, stderr)
		}
	}

	t.Run("search seam error", func(t *testing.T) {
		withArgs(t, "yiz-brain", "search", "needle")
		storeSearch = func(*store.Store, string, store.SearchOptions) ([]store.SearchResult, error) {
			return nil, errors.New("forced search error")
		}
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdSearch(cfg) })
		assertFatal(t, stderr, recovered, "forced search error")
	})

	t.Run("save seam error", func(t *testing.T) {
		withArgs(t, "yiz-brain", "save", "title", "content")
		storeAddObservation = func(*store.Store, store.AddObservationParams) (int64, error) {
			return 0, errors.New("forced save error")
		}
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdSave(cfg) })
		assertFatal(t, stderr, recovered, "forced save error")
	})

	t.Run("timeline seam error", func(t *testing.T) {
		withArgs(t, "yiz-brain", "timeline", "1", "--all")
		storeTimeline = func(*store.Store, int64, int, int) (*store.TimelineResult, error) {
			return nil, errors.New("forced timeline error")
		}
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdTimeline(cfg) })
		assertFatal(t, stderr, recovered, "forced timeline error")
	})

	t.Run("timeline prints session summary", func(t *testing.T) {
		summary := "this session has a non-empty summary"
		withArgs(t, "yiz-brain", "timeline", "1", "--all")
		storeTimeline = func(*store.Store, int64, int, int) (*store.TimelineResult, error) {
			return &store.TimelineResult{
				Focus:        store.Observation{ID: 1, Type: "note", Title: "focus", Content: "content", CreatedAt: "2026-01-01"},
				SessionInfo:  &store.Session{Project: "proj", StartedAt: "2026-01-01", Summary: &summary},
				TotalInRange: 1,
			}, nil
		}
		stdout, stderr, recovered := captureOutputAndRecover(t, func() { cmdTimeline(cfg) })
		if recovered != nil || stderr != "" {
			t.Fatalf("expected successful timeline render, panic=%v stderr=%q", recovered, stderr)
		}
		if !strings.Contains(stdout, "Sesión: proj") || !strings.Contains(stdout, "non-empty summary") {
			t.Fatalf("expected summary in timeline output, got: %q", stdout)
		}
	})

	t.Run("context seam error", func(t *testing.T) {
		withArgs(t, "yiz-brain", "context")
		storeFormatContext = func(*store.Store, string, string) (string, error) {
			return "", errors.New("forced context error")
		}
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdContext(cfg) })
		assertFatal(t, stderr, recovered, "forced context error")
	})

	t.Run("stats seam error", func(t *testing.T) {
		withArgs(t, "yiz-brain", "stats", "--all")
		storeStats = func(*store.Store) (*store.Stats, error) {
			return nil, errors.New("forced stats error")
		}
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdStats(cfg) })
		assertFatal(t, stderr, recovered, "forced stats error")
	})

	t.Run("export seam error", func(t *testing.T) {
		withArgs(t, "yiz-brain", "export", "--all")
		storeExport = func(*store.Store) (*store.ExportData, error) {
			return nil, errors.New("forced export error")
		}
		_, stderr, recovered := captureOutputAndRecover(t, func() {
			if _, err := cmdExport(cfg); err != nil {
				fatal(err)
			}
		})
		assertFatal(t, stderr, recovered, "forced export error")
	})

	t.Run("export marshal seam error", func(t *testing.T) {
		withArgs(t, "yiz-brain", "export")
		storeExport = func(s *store.Store) (*store.ExportData, error) { return s.Export() }
		jsonMarshalIndent = func(any, string, string) ([]byte, error) {
			return nil, errors.New("forced marshal error")
		}
		_, stderr, recovered := captureOutputAndRecover(t, func() {
			if _, err := cmdExport(cfg); err != nil {
				fatal(err)
			}
		})
		assertFatal(t, stderr, recovered, "forced marshal error")
	})

	t.Run("sync seam status error", func(t *testing.T) {
		withCwd(t, t.TempDir())
		withArgs(t, "yiz-brain", "sync", "--status")
		syncStatus = func(*yizBrainsync.Syncer) (int, int, int, error) {
			return 0, 0, 0, errors.New("forced status error")
		}
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdSync(cfg) })
		assertFatal(t, stderr, recovered, "forced status error")
	})

	t.Run("sync uses explicit project flag", func(t *testing.T) {
		withCwd(t, t.TempDir())
		withArgs(t, "yiz-brain", "sync", "--project", "explicit-proj")
		stdout, stderr, recovered := captureOutputAndRecover(t, func() { cmdSync(cfg) })
		if recovered != nil || stderr != "" {
			t.Fatalf("sync with --project should succeed, panic=%v stderr=%q", recovered, stderr)
		}
		if !strings.Contains(stdout, `Exportando las memorias de "explicit-proj"`) {
			t.Fatalf("expected explicit project output, got: %q", stdout)
		}
	})

	t.Run("setup interactive install error", func(t *testing.T) {
		setupSupportedAgents = func() []setup.Agent {
			return []setup.Agent{{Name: "codex", Description: "Codex", InstallDir: "/tmp/codex"}}
		}
		scanInputLine = func(a ...any) (int, error) {
			p := a[0].(*string)
			*p = "1"
			return 1, nil
		}
		setupInstallAgent = func(string) (*setup.Result, error) {
			return nil, errors.New("forced setup error")
		}

		withArgs(t, "yiz-brain", "setup")
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdSetup(cfg) })
		assertFatal(t, stderr, recovered, "forced setup error")
	})
}

func TestCmdMCP(t *testing.T) {
	cfg := testConfig(t)
	stubRuntimeHooks(t)
	stubExitWithPanic(t)

	assertFatal := func(t *testing.T, stderr string, recovered any, want string) {
		t.Helper()
		code, ok := recovered.(exitCode)
		if !ok || int(code) != 1 {
			t.Fatalf("expected exit code 1 panic, got %v", recovered)
		}
		if !strings.Contains(stderr, want) {
			t.Fatalf("expected stderr to contain %q, got %q", want, stderr)
		}
	}

	t.Run("no tools filter uses newMCPServerWithConfig with nil allowlist", func(t *testing.T) {
		called := false
		newMCPServerWithConfig = func(s *store.Store, mcpCfg mcp.MCPConfig, allowlist map[string]bool) *mcpserver.MCPServer {
			called = true
			if allowlist != nil {
				t.Errorf("expected nil allowlist for no tools filter, got %v", allowlist)
			}
			return mcpserver.NewMCPServer("test", "0")
		}
		withArgs(t, "yiz-brain", "mcp")
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdMCP(cfg) })
		if recovered != nil || stderr != "" {
			t.Fatalf("expected clean run, got panic=%v stderr=%q", recovered, stderr)
		}
		if !called {
			t.Fatal("expected newMCPServerWithConfig to be called")
		}
	})

	t.Run("--tools flag uses newMCPServerWithConfig with non-nil allowlist", func(t *testing.T) {
		var gotAllowlist map[string]bool
		newMCPServerWithConfig = func(s *store.Store, mcpCfg mcp.MCPConfig, allowlist map[string]bool) *mcpserver.MCPServer {
			gotAllowlist = allowlist
			return mcpserver.NewMCPServer("test", "0")
		}
		withArgs(t, "yiz-brain", "mcp", "--tools=agent")
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdMCP(cfg) })
		if recovered != nil || stderr != "" {
			t.Fatalf("expected clean run, got panic=%v stderr=%q", recovered, stderr)
		}
		if gotAllowlist == nil {
			t.Fatal("expected newMCPServerWithConfig to be called with non-nil allowlist")
		}
	})

	t.Run("--tools as separate arg uses newMCPServerWithConfig with non-nil allowlist", func(t *testing.T) {
		var gotAllowlist map[string]bool
		newMCPServerWithConfig = func(s *store.Store, mcpCfg mcp.MCPConfig, allowlist map[string]bool) *mcpserver.MCPServer {
			gotAllowlist = allowlist
			return mcpserver.NewMCPServer("test", "0")
		}
		withArgs(t, "yiz-brain", "mcp", "--tools", "agent")
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdMCP(cfg) })
		if recovered != nil || stderr != "" {
			t.Fatalf("expected clean run, got panic=%v stderr=%q", recovered, stderr)
		}
		if gotAllowlist == nil {
			t.Fatal("expected newMCPServerWithConfig to be called with non-nil allowlist")
		}
	})

	t.Run("storeNew failure calls fatal", func(t *testing.T) {
		storeNew = func(cfg store.Config) (*store.Store, error) {
			return nil, errors.New("db open failed")
		}
		withArgs(t, "yiz-brain", "mcp")
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdMCP(cfg) })
		assertFatal(t, stderr, recovered, "db open failed")
	})

	t.Run("serveMCP failure calls fatal", func(t *testing.T) {
		storeNew = store.New
		serveMCP = func(_ *mcpserver.MCPServer, _ ...mcpserver.StdioOption) error {
			return errors.New("stdio failed")
		}
		withArgs(t, "yiz-brain", "mcp")
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdMCP(cfg) })
		assertFatal(t, stderr, recovered, "stdio failed")
	})
}

// TestCmdSaveRejectsEmptyTitle pins that `yiz-brain save` exits non-zero with the
// store's title-admission message instead of persisting a titleless
// observation (#459). The guard runs before the store is opened, so a rejected
// save must not even create the database or the `manual-save` session.
func TestCmdSaveRejectsEmptyTitle(t *testing.T) {
	cfg := testConfig(t)
	stubExitWithPanic(t)

	for _, title := range []string{"", "   ", " \t\n "} {
		withArgs(t, "yiz-brain", "save", title, "content body")
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdSave(cfg) })
		if _, ok := recovered.(exitCode); !ok {
			t.Fatalf("title %q: expected exit panic, got %v", title, recovered)
		}
		if !strings.Contains(stderr, store.ErrObservationTitleRequired.Error()) {
			t.Fatalf("title %q: stderr missing title guard message: %q", title, stderr)
		}
		if _, err := os.Stat(filepath.Join(cfg.DataDir, "yiz-brain.db")); !os.IsNotExist(err) {
			t.Fatalf("title %q: rejected save opened the store (stat error %v)", title, err)
		}
	}

	// A valid title still saves, so the guard is not rejecting everything.
	withArgs(t, "yiz-brain", "save", "Real title", "content body")
	stdout, stderr, recovered := captureOutputAndRecover(t, func() { cmdSave(cfg) })
	if recovered != nil {
		t.Fatalf("valid save exited: %v (stderr %q)", recovered, stderr)
	}
	if !strings.Contains(stdout, "Memoria guardada") {
		t.Fatalf("expected a saved memory, got stdout %q stderr %q", stdout, stderr)
	}
}
