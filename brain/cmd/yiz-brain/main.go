// yiz-brain — Persistent memory for AI coding agents.
//
// Usage:
//
//	yiz-brain serve          Start HTTP + MCP server
//	yiz-brain mcp            Start MCP server only (stdio transport)
//	yiz-brain search <query> Search memories from CLI
//	yiz-brain save           Save a memory from CLI
//	yiz-brain context        Show recent context
//	yiz-brain stats          Show memory stats
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/diagnostic"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/mcp"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/obsidian"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/project"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/server"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/setup"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
	yizBrainsync "github.com/PeterRDev3l0per/yiz-ai/brain/internal/sync"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/timeutil"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

// version is set via ldflags at build time by goreleaser.
// Falls back to "dev" for local builds; init() tries Go module info first.
var version = "dev"

func init() {
	if version != "dev" {
		return
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		version = strings.TrimPrefix(info.Main.Version, "v")
	}
}

var (
	storeNew                   = store.New
	storeNewForLocalStartup    = store.NewWithStartupContext
	storeDefaultConfig         = store.DefaultConfig
	newHTTPServer              = server.New
	listenLocalStartup         = server.ListenLocalStartup
	startHTTP                  = (*server.Server).Start
	serveGenerationInvalidated = (*server.Server).GenerationInvalidated
	serveGenerationError       = (*store.Store).GenerationError

	newMCPServer           = mcp.NewServer
	newMCPServerWithTools  = mcp.NewServerWithTools
	newMCPServerWithConfig = mcp.NewServerWithConfig
	resolveMCPTools        = mcp.ResolveTools
	serveMCP               = runMCPStdio

	// mcpStdioInput is the raw stdin source for the MCP stdio transport. It is
	// injectable for testing so tests can drive EOF-driven shutdown with an
	// os.Pipe instead of the real stdin. runMCPStdio wraps it in exactly one
	// eofShutdownReader; nothing else may read from it.
	mcpStdioInput io.Reader = os.Stdin

	// mcpStdioOnShutdown runs once when the stdio transport shuts down: on a
	// signal, or after Listen returns.
	mcpStdioOnShutdown = func() {}

	mcpStdioEOFCancelAfter = 5 * time.Second

	// listenMCPStdio runs the mcp-go stdio transport on the given streams.
	// Injectable for testing: mcp-go's StdioServer.Listen registers a
	// package-singleton stdio session, so tests keep it to a single real
	// invocation per test process.
	listenMCPStdio = func(ctx context.Context, server *mcpserver.MCPServer, stdin io.Reader, stdout io.Writer) error {
		return mcpserver.NewStdioServer(server).Listen(ctx, stdin, stdout)
	}

	// Sync-status inspection must not establish a project identity.
	detectProject = func(dir string) string {
		res := project.DetectProjectFullWithOptions(dir, project.DetectionOptions{InspectOnly: true})
		if res.Error != nil || res.Source == project.SourceUnboundGit {
			return ""
		}
		return res.Project
	}
	// detectProjectFull is injectable for commands that require unambiguous identity.
	detectProjectFull = project.DetectProjectFullWithOptions

	newTUIModel   = func(s *store.Store) tui.Model { return tui.New(s, version) }
	newTeaProgram = tea.NewProgram
	runTeaProgram = (*tea.Program).Run

	migrateOrphanedDatabase = migrateOrphanedDB

	setupSupportedAgents                   = setup.SupportedAgents
	setupInstallAgent                      = setup.Install
	setupAddClaudeCodeAllowlist            = setup.AddClaudeCodeAllowlist
	setupAddClaudeCodeMemoryWriteAllowlist = setup.AddClaudeCodeMemoryWriteAllowlist
	setupEnsureMCPOnly                     = setup.EnsureMCPOnly
	setupSetClaudeWindowsNativePrompt      = setup.SetClaudeWindowsNativePrompt
	setupSetClaudeWindowsExtendedGuard     = setup.SetClaudeWindowsNativePromptWithExtendedGuard
	setupVerifyClaudeCodeSlim              = setup.VerifyClaudeCodeSlimCapability
	scanInputLine                          = fmt.Scanln

	storeSearch = func(s *store.Store, query string, opts store.SearchOptions) ([]store.SearchResult, error) {
		return s.Search(query, opts)
	}
	storeAddObservation    = func(s *store.Store, p store.AddObservationParams) (int64, error) { return s.AddObservation(p) }
	storeDeleteObservation = func(s *store.Store, id int64, hard bool) error { return s.DeleteObservation(id, hard) }
	storeDeleteSession     = func(s *store.Store, id string) error { return s.DeleteSession(id) }
	storeDeletePrompt      = func(s *store.Store, id int64) error { return s.DeletePrompt(id) }
	storeDeleteProject     = func(s *store.Store, name string, hard bool) (*store.DeleteProjectResult, error) {
		return s.DeleteProject(name, hard)
	}
	storePruneProject = func(s *store.Store, name string) (*store.PruneResult, error) { return s.PruneProject(name) }
	storeTimeline     = func(s *store.Store, observationID int64, before, after int) (*store.TimelineResult, error) {
		return s.Timeline(observationID, before, after)
	}
	storeFormatContext = func(s *store.Store, project, scope string) (string, error) { return s.FormatContext(project, scope) }
	storeStats         = func(s *store.Store) (*store.Stats, error) { return s.Stats() }
	storeStatsProject  = func(s *store.Store, project string) (*store.Stats, error) { return s.StatsProject(project) }
	storeExport        = func(s *store.Store) (*store.ExportData, error) { return s.Export() }
	storeExportProject = func(s *store.Store, project string) (*store.ExportData, error) { return s.ExportProject(project) }
	jsonMarshalIndent  = json.MarshalIndent
	runDiagnostics     = func(ctx context.Context, s *store.Store, project, check string) (diagnostic.Report, error) {
		runner := diagnostic.NewRunner()
		scope := diagnostic.Scope{Store: s, Project: project, Now: time.Now()}
		if strings.TrimSpace(check) != "" {
			return runner.RunOne(ctx, scope, check)
		}
		return runner.RunAll(ctx, scope)
	}
	buildRepairPlan = diagnostic.BuildRepairPlan

	syncStatus = func(sy *yizBrainsync.Syncer) (localChunks int, remoteChunks int, pendingImport int, err error) {
		return sy.Status()
	}
	syncImport = func(sy *yizBrainsync.Syncer) (*yizBrainsync.ImportResult, error) { return sy.Import() }
	syncExport = func(sy *yizBrainsync.Syncer, createdBy, project string) (*yizBrainsync.SyncResult, error) {
		return sy.Export(createdBy, project)
	}
	syncExportWithPrompts = func(sy *yizBrainsync.Syncer, createdBy, project string) (*yizBrainsync.SyncResult, error) {
		return sy.ExportWithOptions(createdBy, project, yizBrainsync.GitExportOptions{IncludePrompts: true})
	}

	exitFunc = os.Exit

	notifySignals = signal.Notify
	stopSignals   = signal.Stop

	stdinScanner = func() *bufio.Scanner { return bufio.NewScanner(os.Stdin) }
	userHomeDir  = os.UserHomeDir

	// newObsidianExporter is injectable for testing.
	newObsidianExporter = obsidian.NewExporter

	// newObsidianWatcher is injectable for testing.
	newObsidianWatcher = obsidian.NewWatcher

	// agentRunnerFactory is injectable for testing. In production it delegates to
	// llm.NewRunner; tests substitute a fake to avoid real CLI invocations.
	agentRunnerFactory = defaultAgentRunnerFactory
)

// resolveCLIProject adapts the shared resolver for project-scoped CLI reads.
// Explicit and process-level values must already exist; cwd detection remains
// valid before a repository has written its first memory.
func resolveCLIProject(s *store.Store, explicit string, requireKnownOverrides bool) (string, error) {
	return resolveCLIProjectWithDetector(s, explicit, requireKnownOverrides, func(dir string) project.DetectionResult {
		return detectProjectFull(dir, project.DetectionOptions{HistoryLookup: s.ProjectHistory})
	})
}

func resolveCLIProjectScope(s *store.Store, explicit string, all, requireKnownOverrides bool) (string, error) {
	if all {
		if strings.TrimSpace(explicit) != "" {
			return "", fmt.Errorf("--all y --project no se pueden usar juntos")
		}
		resolved, err := project.Resolve(project.ResolutionOptions{Mode: project.ResolutionAll})
		return resolved.Project, err
	}
	return resolveCLIProject(s, explicit, requireKnownOverrides)
}

func requiredProjectValue(args []string, index int) (string, error) {
	if index+1 >= len(args) {
		return "", fmt.Errorf("--project necesita el nombre de un proyecto")
	}
	value := strings.TrimSpace(args[index+1])
	if value == "" || strings.HasPrefix(value, "-") {
		return "", fmt.Errorf("--project necesita el nombre de un proyecto")
	}
	return value, nil
}

func resolveCLIProjectWithDetector(s *store.Store, explicit string, requireKnownOverrides bool, detect func(string) project.DetectionResult) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	result, err := project.Resolve(project.ResolutionOptions{
		Mode:                 project.ResolutionCurrent,
		Explicit:             explicit,
		Directory:            cwd,
		Detect:               detect,
		ProjectExists:        s.ProjectExists,
		RequireKnownExplicit: requireKnownOverrides && strings.TrimSpace(explicit) != "",
		RequireKnownProcess:  requireKnownOverrides,
	})
	if err != nil {
		return "", err
	}
	return result.Project, nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "migrate-copy" {
		if code := runMigrateCopy(os.Args[2:], os.Stdout, os.Stderr); code != 0 {
			exitFunc(code)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "compatibility" {
		if code := runCompatibility(os.Args[2:], os.Stdout, os.Stderr); code != 0 {
			exitFunc(code)
		}
		return
	}
	if len(os.Args) < 2 {
		printUsage()
		exitFunc(1)
	}
	// Self-tests must run before configuration resolution, and orphan
	// migration so released binaries cannot touch user data.
	if strings.EqualFold(strings.TrimSpace(os.Args[1]), "test") {
		if code := cmdTest(os.Args[2:]); code != testExitSuccess {
			exitFunc(code)
		}
		return
	}

	// Help for backup commands must not resolve configuration or open a store.
	if os.Args[1] == "export" || os.Args[1] == "import" {
		for _, arg := range os.Args[2:] {
			if arg != "--help" {
				continue
			}
			if os.Args[1] == "export" {
				fmt.Println("Uso: yiz-brain export [archivo.json] [--project NOMBRE | --all]\n\nOpciones:\n  --project NOMBRE  Exporta un proyecto (por defecto, el actual)\n  --all             Exporta todos los proyectos\n  --help            Muestra esta ayuda")
			} else {
				fmt.Println("Uso: yiz-brain import <archivo.json>\n\nOpciones:\n  --help          Muestra esta ayuda")
			}
			return
		}
	}

	if os.Args[1] == "serve-background" {
		if err := cmdServeBackground(os.Args[2:]); err != nil {
			fatal(err)
		}
		return
	}

	// Reject Git-only prompt options before startup can touch local state.
	if os.Args[1] == "sync" {
		if err := validateSyncPromptPrivacy(os.Args[2:]); err != nil {
			fatal(err)
			return
		}
	}

	// Reject unsupported export limits before any startup side effects.
	if os.Args[1] == "obsidian-export" {
		if err := validateObsidianExportLimit(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "error: %s\n", err)
			exitFunc(1)
			return
		}
	}

	// MCP-only setup does not need database configuration or startup maintenance.
	if os.Args[1] == "setup" && slices.Contains(os.Args[2:], "--mcp-only") {
		cmdSetup(store.Config{})
		return
	}

	if handleConfigFreeCommand(os.Args[1:]) {
		return
	}

	if os.Args[1] == "serve" {
		if _, err := validateSessionOwned(os.Args[2:]); err != nil {
			fatal(err)
			return
		}
	}
	cfg, cfgErr := storeDefaultConfig()
	if cfgErr != nil {
		// Fallback: try to resolve home directory from environment variables
		// that os.UserHomeDir() might have missed (e.g. MCP subprocesses on
		// Windows where %USERPROFILE% is not propagated).
		if home := resolveHomeFallback(); home != "" {
			log.Printf("[yiz-brain] no encontré tu carpeta personal; uso: %s", home)
			cfg = store.FallbackConfig(filepath.Join(home, ".yiz-brain"))
		} else {
			fatal(cfgErr)
		}
	}

	// Allow overriding data dir via env. Blank values retain the resolved default.
	if dir := os.Getenv("YIZ_BRAIN_DATA_DIR"); strings.TrimSpace(dir) != "" {
		cfg.DataDir = dir
	}

	if os.Args[1] == "instance-id" {
		id, err := store.EnsureInstanceID(cfg.DataDir)
		if err != nil {
			fatal(err)
			return
		}
		fmt.Println(id)
		return
	}

	if os.Args[1] == "doctor" && len(os.Args) > 2 && os.Args[2] == "host-session" {
		cmdDoctorHostSession(cfg, os.Args[3:])
		return
	}

	if usesLocalSQLite(os.Args[1:]) {
		release, err := prepareSQLiteTemp(cfg.DataDir)
		if err != nil {
			fatal(err)
			return
		}
		defer release()
	}

	// Migrate orphaned databases that ended up in wrong locations
	// (e.g. drive root on Windows due to previous bug).
	owned, _ := validateSessionOwned(os.Args[2:])
	if os.Args[1] != "serve" || !owned {
		migrateOrphanedDatabase(cfg.DataDir)
	}

	switch os.Args[1] {
	case "serve":
		if err := cmdServe(cfg); err != nil {
			fatal(err)
		}
	case "run":
		if err := cmdRun(cfg, os.Args[2:]); err != nil {
			fatal(err)
		}
	case "ps":
		if err := cmdPs(cfg, os.Args[2:]); err != nil {
			fatal(err)
		}
	case "stop":
		if err := cmdStop(cfg, os.Args[2:]); err != nil {
			fatal(err)
		}
	case "logs":
		if err := cmdLogs(cfg, os.Args[2:]); err != nil {
			fatal(err)
		}
	case "restart":
		if err := cmdRestart(cfg, os.Args[2:]); err != nil {
			fatal(err)
		}
	case "mcp":
		cmdMCP(cfg)
	case "tui":
		cmdTUI(cfg)
	case "search":
		cmdSearch(cfg)
	case "save":
		cmdSave(cfg)
	case "delete":
		cmdDelete(cfg)
	case "timeline":
		cmdTimeline(cfg)
	case "conflicts":
		cmdConflicts(cfg)
	case "doctor":
		cmdDoctor(cfg)
	case "context":
		cmdContext(cfg)
	case "stats":
		cmdStats(cfg)
	case "export":
		if _, err := cmdExport(cfg); err != nil {
			fatal(err)
		}
	case "import":
		cmdImport(cfg)
	case "import-engram":
		cmdImportEngram(cfg)
	case "graph":
		cmdGraph(cfg)
	case "antigravity-waiting":
		cmdAntigravityWaiting()
	case "code-map":
		cmdCodeMap()
	case "sync":
		cmdSync(cfg)
	case "obsidian-export":
		cmdObsidianExport(cfg)
	case "projects":
		cmdProjects(cfg)
	case "setup":
		cmdSetup(cfg)
	case "protocol-mode":
		cmdProtocolMode(cfg)
	case "version", "--version", "-v":
		fmt.Printf("yiz-brain %s\n", version)
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "comando desconocido: %s\n\n", os.Args[1])
		printUsage()
		exitFunc(1)
	}
}

func handleConfigFreeCommand(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "version", "--version", "-v":
		fmt.Printf("yiz-brain %s\n", version)
		return true
	case "help", "--help", "-h":
		printUsage()
		return true
	case "init":
		cmdInit()
		return true
	case "hook":
		cmdHook(args[1:])
		return true
	}
	return false
}

// ─── Commands ────────────────────────────────────────────────────────────────

func cmdServe(cfg store.Config) error {
	options, err := resolveServeOptions(os.Args[2:])
	if err != nil {
		return err
	}
	return serveWith(cfg, options)
}

var localServeTraceEpoch = time.Now()

// serveWith is the shared serving body behind `yiz-brain serve` and `yiz-brain run`
// (foreground mode). It owns the store, server, and signal loop.
func serveWith(cfg store.Config, options serveOptions) error {
	var err error
	var ownedListener net.Listener
	if options.sessionOwned {
		ownedListener, err = inheritedOwnedListener()
		if err != nil {
			return err
		}
		if ownedListener != nil {
			defer func() { _ = ownedListener.Close() }()
		}
	}
	readyFile, readyToken := os.Getenv("YIZ_BRAIN_RUN_READY_FILE"), os.Getenv("YIZ_BRAIN_RUN_READY_TOKEN")
	detachedDaemon := readyFile != "" && readyToken != ""
	var startup *server.LocalStartup
	var trace *store.StartupTrace
	if !options.sessionOwned && options.socketPath == "" && options.port > 0 && !detachedDaemon {
		if os.Getenv("YIZ_BRAIN_STARTUP_PHASES") == "1" {
			trace = store.NewStartupTrace(os.Stderr, localServeTraceEpoch)
		}
		// An already occupied port still takes the normal bind path, which
		// uses the validated store identity to classify its current owner.
		trace.Mark("early-bind")
		startup, _ = listenLocalStartup(options.port)
		trace.Mark("early-bind-attempted")
		if startup != nil {
			defer startup.Close()
		} else {
			trace.Mark("early-bind-unavailable")
		}
	}

	// Owned EOF cancels startup lock waits as well as serving. Construction
	// stays synchronous so cleanup cannot race abandoned live store work.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var parentEOF <-chan struct{}
	var s *store.Store
	if options.sessionOwned {
		parentEOF = watchOwnedParent(os.Stdin, cancel)
		if ownedListener != nil {
			cfg.DataDir = filepath.Clean(cfg.DataDir)
			if err := store.ValidateDataDirectory(cfg.DataDir); err != nil {
				return err
			}
			if err := retainOwnedStoreLease(ctx, cfg.DataDir); err != nil {
				if errors.Is(err, context.Canceled) {
					return nil
				}
				return err
			}
		}
		s, err = store.NewWithContext(ctx, cfg)
	} else if startup != nil {
		trace.Mark("store-open")
		s, err = storeNewForLocalStartup(trace.Context(startup.Context()), cfg)
		if cause := context.Cause(startup.Context()); cause != nil {
			if s != nil {
				_ = s.Close()
			}
			return fmt.Errorf("yiz-brain server stopped during initialization: %w", cause)
		}
	} else {
		s, err = storeNew(cfg)
	}
	if err != nil {
		if options.sessionOwned && errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	defer s.Close()
	if options.sessionOwned && ctx.Err() != nil {
		return nil
	}

	srv := newHTTPServer(s, options.port)
	if startup != nil {
		srv.UseLocalStartup(startup)
	}
	if options.sessionOwned {
		srv.SetSessionOwnedToken(os.Getenv("YIZ_BRAIN_TOKEN"))
		if ownedListener != nil {
			srv.UseSessionOwnedListener(ownedListener)
		}
		srv.SetOnReady(func(addr net.Addr) error {
			select {
			case <-parentEOF:
				return fmt.Errorf("el programa que lo abrió se cerró antes de tiempo")
			default:
			}
			return emitOwnedReadiness(addr, s.InstanceID(), ownedListener != nil)
		})
	}
	// Daemon child mode (`yiz-brain run -d`): publish the pidfile and the parent
	// handshake record once the listener is bound; errors abort serving so a
	// half-started daemon never reports success. The start token is also
	// reported on /health so pidfile owners can confirm this daemon's
	// identity before signaling its pid.
	if detachedDaemon && !options.sessionOwned {
		dataDir := cfg.DataDir
		srv.SetDaemonToken(readyToken)
		srv.SetOnReady(func(addr net.Addr) error {
			return writeRunReadiness(dataDir, readyFile, readyToken, addr)
		})
	}
	srv.SetSocketPath(options.socketPath)
	srv.SetVersion(version)

	// Wire the semantic runner factory and prompt builder for POST /conflicts/scan.
	// Both live in cmd/yiz-brain so internal/server avoids a direct dependency on internal/llm.
	srv.SetRunnerFactory(agentRunnerFactory)
	srv.SetPromptBuilder(func(a, b store.ObservationSnippet) string {
		return llmBuildPrompt(a, b)
	})

	// The process owner handles notification, never the request goroutine.
	// All exit paths stop background work before closing the store.
	stopBackground := cancel
	defer func() {
		stopBackground()
		_ = srv.Close()
	}()
	sigCh := make(chan os.Signal, 1)
	notifySignals(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals(sigCh)
	serveResult := make(chan error, 1)
	trace.Mark("http-dispatch")
	go func() { serveResult <- startHTTP(srv) }()
	var terminal, serveErr error
	select {
	case <-serveGenerationInvalidated(srv):
		terminal = store.ErrDatabaseGenerationChanged
	case <-parentEOF:
		log.Println("[yiz-brain] se cerró el programa que lo abrió; apagando...")
	case <-sigCh:
		log.Println("[yiz-brain] apagando...")
	case serveErr = <-serveResult:
		// Preserve the serving result while sharing cleanup and the late generation check.
	}
	stopBackground()
	drainCtx, drainCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer drainCancel()
	_ = srv.Shutdown(drainCtx) // expiry forces active connections closed
	// Forced connection closure does not join handlers: the store may already be
	// sticky-invalidated before middleware can notify us. Read only that observed
	// state, without probing the filesystem or waiting for a handler to return.
	if errors.Is(serveGenerationError(s), store.ErrDatabaseGenerationChanged) {
		terminal = store.ErrDatabaseGenerationChanged
	}
	// Also preserve notifications that arrived during background cleanup or draining.
	if terminal == nil {
		select {
		case <-serveGenerationInvalidated(srv):
			terminal = store.ErrDatabaseGenerationChanged
		default:
		}
	}
	if terminal != nil {
		log.Println("[yiz-brain] la base de datos cambió; el servidor se detiene. Vuelve a abrir yiz-brain")
	}
	if terminal != nil {
		return terminal
	}
	return serveErr
}

type serveOptions struct {
	sessionOwned bool
	port         int
	socketPath   string
}

func resolveServeOptions(args []string) (serveOptions, error) {
	owned, err := validateSessionOwned(args)
	if err != nil {
		return serveOptions{}, err
	}
	if owned {
		return serveOptions{sessionOwned: true, port: 0}, nil
	}
	options := serveOptions{port: 7447, socketPath: strings.TrimSpace(os.Getenv("YIZ_BRAIN_SOCKET"))}
	portExplicit := false
	if p := strings.TrimSpace(os.Getenv("YIZ_BRAIN_PORT")); p != "" {
		if n, err := strconv.ParseUint(p, 10, 16); err == nil && n > 0 {
			options.port = int(n)
			portExplicit = true
		}
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--socket":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return serveOptions{}, fmt.Errorf("--socket necesita una ruta")
			}
			i++
			options.socketPath = strings.TrimSpace(args[i])
		case strings.HasPrefix(arg, "--socket="):
			options.socketPath = strings.TrimSpace(strings.TrimPrefix(arg, "--socket="))
			if options.socketPath == "" {
				return serveOptions{}, fmt.Errorf("--socket necesita una ruta")
			}
		default:
			if n, err := strconv.Atoi(arg); err == nil {
				options.port = n
				portExplicit = true
			} else {
				return serveOptions{}, fmt.Errorf("opción de serve desconocida: %s", arg)
			}
		}
	}

	if options.socketPath != "" && portExplicit {
		return serveOptions{}, fmt.Errorf("no se puede usar un socket y un puerto a la vez")
	}
	return options, nil
}

func cmdMCP(cfg store.Config) {
	// On Windows, arrange parent-owned process lifetime before opening any
	// resources. Setup is best-effort to preserve existing MCP startup behavior
	// when parent wrappers, nested jobs, or process permissions reject it.
	if err := retainMCPProcessUntilParentExit(); err != nil {
		log.Printf("[mcp] WARNING: parent-lifetime job setup unavailable: %v", err)
	}

	toolsFilter, requireWorkspace := "", false
	// The --project flag below is the explicit process argument of the shared
	// override rule; project.ProcessOverride supplies the YIZ_BRAIN_PROJECT step.
	projectOverride, _ := project.ProcessOverride("")
	for i := 2; i < len(os.Args); i++ {
		if strings.HasPrefix(os.Args[i], "--tools=") {
			toolsFilter = strings.TrimPrefix(os.Args[i], "--tools=")
		} else if os.Args[i] == "--tools" && i+1 < len(os.Args) {
			toolsFilter = os.Args[i+1]
			i++
		} else if os.Args[i] == "--workspace=required" {
			requireWorkspace = true
		} else if strings.HasPrefix(os.Args[i], "--project=") {
			projectOverride = strings.TrimSpace(strings.TrimPrefix(os.Args[i], "--project="))
			if projectOverride == "" {
				fatal(fmt.Errorf("--project necesita el nombre de un proyecto"))
			}
		} else if os.Args[i] == "--project" {
			if i+1 >= len(os.Args) {
				fatal(fmt.Errorf("--project necesita el nombre de un proyecto"))
			}
			projectOverride = strings.TrimSpace(os.Args[i+1])
			if projectOverride == "" {
				fatal(fmt.Errorf("--project necesita el nombre de un proyecto"))
			}
			i++
		}
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
	}
	defer s.Close()

	mcpCfg := mcp.MCPConfig{DefaultProject: projectOverride, RequireWorkspace: requireWorkspace, Version: version}
	// Setup uses agent. A host-wide core selection also covers its plugin hooks.
	if os.Getenv("YIZ_BRAIN_PROFILE") == "core" && (toolsFilter == "" || toolsFilter == "agent") {
		toolsFilter = "core"
	}
	allowlist := resolveMCPTools(toolsFilter)
	mcpSrv := newMCPServerWithConfig(s, mcpCfg, allowlist)

	if err := serveMCP(mcpSrv); err != nil {
		fatal(err)
	}
}

// runMCPStdio serves server over stdio with yiz-brain-owned lifecycle handling.
// It replaces mcp-go's ServeStdio (issue #886): when the parent closes its
// end of the stdio pipe, EOF surfaces through eofShutdownReader, which starts
// a bounded cancellation deadline while mcp-go drains queued tool calls. SIGINT and
// SIGTERM still cancel the transport context. A signal-initiated shutdown
// makes the transport return context.Canceled, which is translated to nil so
// cmdMCP exits cleanly via its own defers instead of fatal.
func runMCPStdio(server *mcpserver.MCPServer, _ ...mcpserver.StdioOption) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	eofCancelTimer := time.AfterFunc(time.Hour, cancel)
	eofCancelTimer.Stop()
	var eofCancelOnce sync.Once
	scheduleEOFCancel := func() {
		eofCancelOnce.Do(func() { eofCancelTimer.Reset(mcpStdioEOFCancelAfter) })
	}
	defer eofCancelTimer.Stop()

	var onShutdownOnce sync.Once
	onShutdown := func() { onShutdownOnce.Do(mcpStdioOnShutdown) }
	defer onShutdown()

	// shutdownTransport is reserved for signal handling. EOF must reach
	// Listen with ctx still active so its worker queue drains normally.
	var shutdownTransportOnce sync.Once
	shutdownTransport := func() {
		shutdownTransportOnce.Do(func() {
			cancel()
			onShutdown()
		})
	}

	// Graceful shutdown on SIGINT/SIGTERM (mirrors cmdServe).
	sigCh := make(chan os.Signal, 1)
	notifySignals(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals(sigCh)
	done := make(chan struct{})
	watcherDone := make(chan struct{})
	defer func() {
		close(done)
		// Closing done requests exit; join the watcher before returning so
		// neither shutdown nor test cleanup can outlive its lifecycle owner.
		<-watcherDone
	}()
	go func() {
		defer close(watcherDone)
		select {
		case <-sigCh:
			log.Println("[yiz-brain] apagando...")
			shutdownTransport()
		case <-done:
		}
	}()

	err := listenMCPStdio(ctx, server, &eofShutdownReader{inner: mcpStdioInput, onUnwind: scheduleEOFCancel}, os.Stdout)
	if errors.Is(err, context.Canceled) {
		// Signal-initiated shutdown is graceful: exit cleanly instead of fatal.
		return nil
	}
	return err
}

// eofShutdownReader is the single reader between the MCP stdio transport and
// the process stdin: the SDK's bufio.Reader sits on top of it, so no second
// raw reader ever touches the stream. Bytes pass through untouched; when the
// underlying stream reports EOF or a read error — the parent closed its end
// of the pipe — it starts a bounded cancellation deadline while mcp-go drains
// queued tool calls before Listen unwinds. A read that returns data together
// with io.EOF is special: the EOF is retained (pendingEOF) and the graceful
// sequence runs only when that retained EOF is surfaced on a later zero-byte
// read, after bufio has served the final buffered request. onUnwind must be
// once-guarded because bufio may issue further reads after the stream has ended.
type eofShutdownReader struct {
	inner      io.Reader
	onUnwind   func()
	pendingEOF bool
}

func (r *eofShutdownReader) Read(p []byte) (int, error) {
	if r.pendingEOF {
		// The retained EOF is all that is left: the transport consumed the
		// buffered bytes, so it is safe to unwind and surface the real
		// end of stream. pendingEOF stays set — EOF is sticky, and onUnwind
		// is once-guarded by the caller.
		r.onUnwind()
		return 0, io.EOF
	}
	n, err := r.inner.Read(p)
	switch {
	case err == io.EOF && n > 0:
		// Data arrived together with EOF. Returning the EOF now would let a
		// cancelled context abandon the final buffered request inside mcp-go
		// (readNextLine/processMessage), and bufio would cache the EOF so
		// this wrapper would never be called again — the shutdown would race
		// the last request. Retaining the EOF and returning nil forces bufio
		// to call back once its buffer drains; that next call surfaces the
		// retained EOF and unwinds.
		r.pendingEOF = true
		return n, nil
	case err != nil:
		// Immediate EOF (n == 0) or a real read error: unwind before the
		// transport sees it.
		r.onUnwind()
		return n, err
	default:
		return n, err
	}
}

func cmdTUI(cfg store.Config) {
	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
	}
	defer s.Close()

	model := newTUIModel(s)
	p := newTeaProgram(model)
	if _, err := runTeaProgram(p); err != nil {
		fatal(err)
	}
}

func cmdSearch(cfg store.Config) {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "uso: yiz-brain search <texto> [--type TYPE] [--project PROJECT|--all] [--scope SCOPE] [--org ORG] [--limit N] [--match all|any]")
		exitFunc(1)
	}

	// Collect the query (everything that's not a flag)
	var queryParts []string
	opts := store.SearchOptions{Limit: 10}
	allProjects := false

	for i := 2; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--type":
			if i+1 < len(os.Args) {
				opts.Type = os.Args[i+1]
				i++
			}
		case "--project":
			if i+1 < len(os.Args) {
				opts.Project = os.Args[i+1]
				i++
			}
		case "--all":
			allProjects = true
		case "--limit":
			if i+1 < len(os.Args) {
				if n, err := strconv.Atoi(os.Args[i+1]); err == nil {
					opts.Limit = n
				}
				i++
			}
		case "--scope":
			if i+1 < len(os.Args) {
				opts.Scope = os.Args[i+1]
				i++
			}
		case "--match":
			if i+1 < len(os.Args) {
				opts.MatchMode = os.Args[i+1]
				i++
			}
		case "--org":
			if i+1 >= len(os.Args) || strings.HasPrefix(os.Args[i+1], "-") {
				fmt.Fprintln(os.Stderr, "error: --org necesita un valor")
				exitFunc(1)
				return
			}
			opts.Org = strings.TrimSpace(os.Args[i+1])
			i++
		default:
			queryParts = append(queryParts, os.Args[i])
		}
	}

	query := strings.Join(queryParts, " ")
	if query == "" {
		fmt.Fprintln(os.Stderr, "error: falta el texto que quieres buscar")
		exitFunc(1)
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
		return
	}
	defer s.Close()
	resolved, resolveErr := resolveCLIProjectScope(s, opts.Project, allProjects, true)
	if resolveErr != nil {
		fatal(resolveErr)
		return
	}
	opts.Project = resolved

	results, err := storeSearch(s, query, opts)
	if err != nil {
		fatal(err)
		return
	}

	if len(results) == 0 {
		fmt.Printf("No hay memorias con: %q\n", query)
		return
	}

	fmt.Printf("Memorias encontradas: %d\n\n", len(results))
	for i, r := range results {
		project := ""
		if r.Project != nil {
			project = fmt.Sprintf(" | proyecto: %s", *r.Project)
		}
		org := ""
		if r.Org != nil {
			org = fmt.Sprintf(" | org: %s", *r.Org)
		}
		fmt.Printf("[%d] #%d (%s) — %s\n    %s\n    %s%s | scope: %s%s\n\n",
			i+1, r.ID, r.Type, r.Title,
			truncate(r.Content, 300),
			timeutil.FormatLocal(r.CreatedAt), project, r.Scope, org)
	}
}

const saveUsage = "uso: yiz-brain save <título> <contenido> [--type TYPE] [--project PROJECT] [--scope SCOPE] [--topic TOPIC_KEY] [--org ORG]\nSi tu carpeta personal es un repositorio de Git, una carpeta sin registrar en él necesita --project, YIZ_BRAIN_PROJECT o project_name en .yiz-brain/config.json."

type saveArgs struct {
	title       string
	content     string
	typ         string
	projectName string
	scope       string
	topicKey    string
	org         string
}

// parseSaveArgs accepts save flags anywhere around the two required positionals.
// A conventional -- ends option parsing so titles and content may begin with --.
func parseSaveArgs(args []string) (saveArgs, error) {
	parsed := saveArgs{typ: "manual", scope: "project"}
	positionals := make([]string, 0, 2)
	endOfOptions := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !endOfOptions && arg == "--" {
			endOfOptions = true
			continue
		}
		if !endOfOptions && strings.HasPrefix(arg, "-") {
			if arg != "--type" && arg != "--project" && arg != "--scope" && arg != "--topic" && arg != "--org" {
				return saveArgs{}, fmt.Errorf("opción de save desconocida: %s", arg)
			}
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" || strings.HasPrefix(args[i+1], "-") {
				return saveArgs{}, fmt.Errorf("%s necesita un valor", arg)
			}
			i++
			switch arg {
			case "--type":
				parsed.typ = args[i]
			case "--project":
				parsed.projectName = args[i]
			case "--scope":
				parsed.scope = args[i]
			case "--topic":
				parsed.topicKey = args[i]
			case "--org":
				parsed.org = strings.TrimSpace(args[i])
			}
			continue
		}
		positionals = append(positionals, arg)
		if len(positionals) > 2 {
			return saveArgs{}, errors.New("save necesita un título y un contenido")
		}
	}

	if len(positionals) != 2 {
		return saveArgs{}, errors.New("save necesita un título y un contenido")
	}
	parsed.title = positionals[0]
	parsed.content = positionals[1]
	return parsed, nil
}

func cmdSave(cfg store.Config) {
	args, err := parseSaveArgs(os.Args[2:])
	if err != nil {
		fmt.Fprintln(os.Stderr, saveUsage)
		fatal(err)
		return
	}
	title := args.title
	content := args.content
	typ := args.typ
	projectName := args.projectName
	scope := args.scope
	topicKey := args.topicKey
	org := args.org

	// Reject titleless saves before opening the store or creating a session
	// (#459). The store applies the same rule as a backstop.
	if err := store.ValidateObservationTitle(args.title); err != nil {
		fatal(err)
		return
	}

	cwd, err := os.Getwd()
	if err != nil {
		fatal(err)
		return
	}
	// Reject malformed overrides/config and repository ambiguity before opening
	// SQLite, without creating a Git identity during this preflight.
	_, preflightErr := project.Resolve(project.ResolutionOptions{
		Mode: project.ResolutionCurrent, Explicit: projectName, Directory: cwd,
		Detect: func(dir string) project.DetectionResult {
			return detectProjectFull(dir, project.DetectionOptions{InspectOnly: true, RequireExplicitHomeProject: true})
		},
	})
	if preflightErr != nil {
		fatal(fmt.Errorf("no se puede guardar sin saber de qué proyecto es: %w; usa --project <nombre>", preflightErr))
		return
	}
	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
	}
	defer func() { _ = s.Close() }()
	// The shared resolver preserves save's legitimate creation contract for an
	// explicit name or a newly detected cwd, while rejecting malformed overrides.
	rawProjectName := projectName
	resolved, resolveErr := project.Resolve(project.ResolutionOptions{
		Mode:      project.ResolutionCurrent,
		Explicit:  projectName,
		Directory: cwd,
		Detect: func(dir string) project.DetectionResult {
			return detectProjectFull(dir, project.DetectionOptions{HistoryLookup: s.ProjectHistory, RequireExplicitHomeProject: true})
		},
	})
	if resolveErr != nil || strings.TrimSpace(resolved.Project) == "" {
		if resolveErr != nil {
			fatal(fmt.Errorf("no se puede guardar sin saber de qué proyecto es: %w; usa --project <nombre>", resolveErr))
		} else {
			fatal(errors.New("no se puede guardar sin saber de qué proyecto es; usa --project <nombre>"))
		}
		return
	}
	if rawProjectName == "" {
		if override, ok := project.ProcessOverride(""); ok {
			rawProjectName = override
		} else {
			rawProjectName = resolved.Project
		}
	}
	projectName = rawProjectName
	var warning string
	projectName, warning = store.NormalizeProject(projectName)
	if warning != "" {
		fmt.Fprintln(os.Stderr, warning)
	}
	if strings.TrimSpace(projectName) == "" {
		fatal(errors.New("no se puede guardar sin saber de qué proyecto es; usa --project <nombre>"))
		return
	}

	if advisory := resolved.ImplicitGitProjectCollisionWarning(s.DataDir()); advisory != "" {
		_, _ = fmt.Fprintln(os.Stderr, advisory)
	}

	// --org wins when given explicitly; otherwise inherit from the nearest
	// .yiz-brain/config.json org field for this cwd, independent of how the
	// project name itself was resolved (#776).
	if strings.TrimSpace(org) == "" {
		// InspectOnly: this lookup only wants the org label; it must not
		// publish a Git identity binding as a side effect (#1596).
		if cfgResult := detectProjectFull(cwd, project.DetectionOptions{InspectOnly: true}); cfgResult.Org != "" {
			org = cfgResult.Org
		}
	}

	provenance := &store.ProjectProvenance{Source: resolved.Source, Directory: cwd}
	if strings.TrimSpace(args.projectName) != "" {
		provenance.RawProject = args.projectName
	} else if override, ok := project.ProcessOverride(""); ok {
		provenance.RawProject = override
	}
	sessionID, err := s.ResolveManualSession(projectName, cwd, provenance)
	if err != nil {
		fatal(err)
		return
	}
	truncation := s.ContentTruncation(content)
	id, err := storeAddObservation(s, store.AddObservationParams{
		ProjectProvenance: provenance,
		SessionID:         sessionID,
		Type:              typ,
		Title:             title,
		Content:           content,
		Project:           projectName,
		Scope:             scope,
		TopicKey:          topicKey,
		Org:               org,
	})
	if err != nil {
		fatal(err)
	}

	fmt.Printf("Memoria guardada: #%d %q (%s)\n", id, title, typ)
	if truncation.Truncated {
		fmt.Fprintf(os.Stderr, "⚠ AVISO: el texto era de %d bytes y se recortó a %d. Divídelo en memorias más cortas.\n", truncation.OriginalBytes, truncation.LimitBytes)
	}
}

func cmdDelete(cfg store.Config) {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "uso: yiz-brain delete <id_memoria> [--hard]")
		fmt.Fprintln(os.Stderr, "       yiz-brain delete session  <id>")
		fmt.Fprintln(os.Stderr, "       yiz-brain delete prompt   <id>")
		fmt.Fprintln(os.Stderr, "       yiz-brain delete project  <nombre> [--hard]")
		exitFunc(1)
		return
	}

	sub := os.Args[2]
	switch sub {
	case "session":
		cmdDeleteSession(cfg)
	case "prompt":
		cmdDeletePrompt(cfg)
	case "project":
		cmdDeleteProject(cfg)
	default:
		// Backward-compat: treat the second arg as a numeric observation ID.
		cmdDeleteObservation(cfg)
	}
}

// parseDeleteTrailingArgs validates the tokens that follow a delete command's
// target and reports which supported flags were present. Delete paths mutate
// persistent data, so any token other than a documented flag must be rejected
// before the store is opened; silently ignoring an unsupported option such as
// --dry-run would let the deletion proceed anyway. On rejection it prints the
// offending token(s) and the usage line to stderr, calls exitFunc(1), and
// reports ok=false.
func parseDeleteTrailingArgs(args []string, usage string, supported ...string) (flags map[string]bool, ok bool) {
	flags = make(map[string]bool)
	var unexpected []string
	for _, arg := range args {
		known := false
		for _, s := range supported {
			if arg == s {
				known = true
				break
			}
		}
		if known {
			flags[arg] = true
			continue
		}
		unexpected = append(unexpected, fmt.Sprintf("%q", arg))
	}
	if len(unexpected) > 0 {
		fmt.Fprintf(os.Stderr, "error: no se esperaba: %s\n", strings.Join(unexpected, " "))
		fmt.Fprintln(os.Stderr, "uso: "+usage)
		exitFunc(1)
		return nil, false
	}
	return flags, true
}

// rejectDeleteHelpTarget rejects standard CLI help tokens before store access.
func rejectDeleteHelpTarget(target, usage string) bool {
	if target != "--help" && target != "-h" {
		return false
	}
	fmt.Fprintln(os.Stderr, "uso: "+usage)
	exitFunc(1)
	return true
}

func cmdDeleteObservation(cfg store.Config) {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "uso: yiz-brain delete <id_memoria> [--hard]")
		exitFunc(1)
		return
	}

	id, err := strconv.ParseInt(os.Args[2], 10, 64)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %q no es el número de una memoria\n", os.Args[2])
		exitFunc(1)
		return
	}

	flags, ok := parseDeleteTrailingArgs(os.Args[3:], "yiz-brain delete <id_memoria> [--hard]", "--hard")
	if !ok {
		return
	}
	hard := flags["--hard"]

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
		return
	}
	defer s.Close()

	if err := storeDeleteObservation(s, id, hard); err != nil {
		fatal(err)
		return
	}

	kind := "quitada (se puede recuperar)"
	if hard {
		kind = "borrada para siempre"
	}
	fmt.Printf("Memoria #%d %s\n", id, kind)
}

func cmdDeleteSession(cfg store.Config) {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "uso: yiz-brain delete session <id>")
		exitFunc(1)
		return
	}

	id := os.Args[3]
	if rejectDeleteHelpTarget(id, "yiz-brain delete session <id>") {
		return
	}

	if _, ok := parseDeleteTrailingArgs(os.Args[4:], "yiz-brain delete session <id>"); !ok {
		return
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
		return
	}
	defer s.Close()

	if err := storeDeleteSession(s, id); err != nil {
		fatal(err)
		return
	}
	fmt.Printf("Sesión %q borrada\n", id)
}

func cmdDeletePrompt(cfg store.Config) {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "uso: yiz-brain delete prompt <id>")
		exitFunc(1)
		return
	}

	id, err := strconv.ParseInt(os.Args[3], 10, 64)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %q no es el número de un mensaje\n", os.Args[3])
		exitFunc(1)
		return
	}

	if _, ok := parseDeleteTrailingArgs(os.Args[4:], "yiz-brain delete prompt <id>"); !ok {
		return
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
		return
	}
	defer s.Close()

	if err := storeDeletePrompt(s, id); err != nil {
		fatal(err)
		return
	}
	fmt.Printf("Mensaje #%d borrado\n", id)
}

func cmdDeleteProject(cfg store.Config) {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "uso: yiz-brain delete project <nombre> [--hard]")
		exitFunc(1)
		return
	}

	name := os.Args[3]
	if rejectDeleteHelpTarget(name, "yiz-brain delete project <nombre> [--hard]") {
		return
	}

	flags, ok := parseDeleteTrailingArgs(os.Args[4:], "yiz-brain delete project <nombre> [--hard]", "--hard")
	if !ok {
		return
	}
	hard := flags["--hard"]

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
		return
	}
	defer s.Close()

	result, err := storeDeleteProject(s, name, hard)
	if err != nil {
		fatal(err)
		return
	}

	kind := "Se quitó (se puede recuperar)"
	if hard {
		kind = "Se borró para siempre"
	}
	fmt.Printf("Proyecto %q. %s: memorias %d, mensajes %d, sesiones %d\n",
		result.Project, kind, result.ObservationsDeleted, result.PromptsDeleted, result.SessionsDeleted)
}

func cmdTimeline(cfg store.Config) {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "uso: yiz-brain timeline <id_memoria> [--before N] [--after N] [--project PROJECT|--all]")
		exitFunc(1)
	}

	obsID, err := strconv.ParseInt(os.Args[2], 10, 64)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %q no es el número de una memoria\n", os.Args[2])
		exitFunc(1)
	}

	before, after := 5, 5
	projectName := ""
	allProjects := false
	for i := 3; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--before":
			if i+1 < len(os.Args) {
				if n, err := strconv.Atoi(os.Args[i+1]); err == nil {
					before = n
				}
				i++
			}
		case "--after":
			if i+1 < len(os.Args) {
				if n, err := strconv.Atoi(os.Args[i+1]); err == nil {
					after = n
				}
				i++
			}
		case "--project":
			value, err := requiredProjectValue(os.Args, i)
			if err != nil {
				fatal(err)
				return
			}
			projectName = value
			i++
		case "--all":
			allProjects = true
		}
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
	}
	defer s.Close()
	resolved, resolveErr := resolveCLIProjectScope(s, projectName, allProjects, true)
	if resolveErr != nil {
		fatal(resolveErr)
		return
	}
	if resolved != "" {
		focus, err := s.GetObservation(obsID)
		if err != nil {
			fatal(err)
			return
		}
		if focus.Project == nil || !strings.EqualFold(strings.TrimSpace(*focus.Project), resolved) {
			fatal(errors.New("esa memoria no es de este proyecto; usa --project <nombre> o --all"))
			return
		}
	}

	result, err := storeTimeline(s, obsID, before, after)
	if err != nil {
		fatal(err)
	}

	// Session header
	if result.SessionInfo != nil {
		summary := ""
		if result.SessionInfo.Summary != nil {
			summary = fmt.Sprintf(" — %s", truncate(*result.SessionInfo.Summary, 100))
		}
		fmt.Printf("Sesión: %s (%s)%s\n", result.SessionInfo.Project, result.SessionInfo.StartedAt, summary)
		fmt.Printf("Memorias en la sesión: %d\n\n", result.TotalInRange)
	}

	// Before
	if len(result.Before) > 0 {
		fmt.Println("─── Antes ───")
		for _, e := range result.Before {
			fmt.Printf("  #%d [%s] %s — %s\n", e.ID, e.Type, e.Title, truncate(e.Content, 150))
		}
		fmt.Println()
	}

	// Focus
	fmt.Printf(">>> #%d [%s] %s <<<\n", result.Focus.ID, result.Focus.Type, result.Focus.Title)
	fmt.Printf("    %s\n", truncate(result.Focus.Content, 500))
	fmt.Printf("    %s\n\n", timeutil.FormatLocal(result.Focus.CreatedAt))

	// After
	if len(result.After) > 0 {
		fmt.Println("─── Después ───")
		for _, e := range result.After {
			fmt.Printf("  #%d [%s] %s — %s\n", e.ID, e.Type, e.Title, truncate(e.Content, 150))
		}
	}
}

var storeFormatContextWithOptions = func(s *store.Store, project, scope string, opts store.ContextOptions) (string, error) {
	return s.FormatContextWithOptions(project, scope, opts)
}

func cmdContext(cfg store.Config) {
	olderHistory := false
	projectName := ""
	legacyProject := ""
	scope := ""
	projectFlagSeen := false
	allProjects := false

	for i := 2; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--older-history":
			olderHistory = true
		case "--project":
			if i+1 >= len(os.Args) || strings.TrimSpace(os.Args[i+1]) == "" {
				fatal(errors.New("--project necesita el nombre de un proyecto"))
				return
			}
			if projectFlagSeen {
				fatal(errors.New("indica un solo proyecto"))
				return
			}
			projectName = os.Args[i+1]
			projectFlagSeen = true
			i++
		case "--all":
			if allProjects {
				fatal(errors.New("indica --all una sola vez"))
				return
			}
			allProjects = true
		case "--scope":
			if i+1 < len(os.Args) {
				scope = os.Args[i+1]
				i++
			}
		default:
			if strings.HasPrefix(os.Args[i], "-") {
				fatal(fmt.Errorf("opción de context desconocida: %s", os.Args[i]))
				return
			}
			if legacyProject != "" {
				fatal(errors.New("indica un solo proyecto"))
				return
			}
			legacyProject = os.Args[i]
		}
	}
	if projectFlagSeen && legacyProject != "" {
		fatal(errors.New("indica el proyecto una sola vez, con --project o sin él"))
		return
	}
	if allProjects && (projectFlagSeen || legacyProject != "") {
		fatal(errors.New("--all y un proyecto no se pueden usar juntos"))
		return
	}
	if legacyProject != "" {
		projectName = legacyProject
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
	}
	defer func() { _ = s.Close() }()
	resolved, resolveErr := resolveCLIProjectScope(s, projectName, allProjects, true)
	if resolveErr != nil {
		fatal(resolveErr)
		return
	}

	var ctx string
	if olderHistory {
		ctx, err = storeFormatContextWithOptions(s, resolved, scope, store.ContextOptions{OlderHistory: true})
	} else {
		ctx, err = storeFormatContext(s, resolved, scope)
	}
	if err != nil {
		fatal(err)
	}

	if ctx == "" {
		fmt.Println("Todavía no hay memorias de otras sesiones.")
		return
	}

	fmt.Print(ctx)
}

func cmdStats(cfg store.Config) {
	projectName := ""
	allProjects := false
	for i := 2; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--project":
			value, err := requiredProjectValue(os.Args, i)
			if err != nil {
				fatal(err)
				return
			}
			projectName = value
			i++
		case "--all":
			allProjects = true
		}
	}
	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
	}
	defer s.Close()

	resolved, resolveErr := resolveCLIProjectScope(s, projectName, allProjects, true)
	if resolveErr != nil {
		fatal(resolveErr)
		return
	}
	var stats *store.Stats
	if resolved != "" {
		stats, err = storeStatsProject(s, resolved)
	} else {
		stats, err = storeStats(s)
	}
	if err != nil {
		fatal(err)
	}

	projects := "ninguno todavía"
	if len(stats.Projects) > 0 {
		projects = strings.Join(stats.Projects, ", ")
	}

	fmt.Printf("Tu memoria en números\n")
	fmt.Printf("  Sesiones:  %d\n", stats.TotalSessions)
	fmt.Printf("  Memorias:  %d\n", stats.TotalObservations)
	fmt.Printf("  Mensajes:  %d\n", stats.TotalPrompts)
	fmt.Printf("  Proyectos: %s\n", projects)
	fmt.Printf("  Archivo:   %s/yiz-brain.db\n", cfg.DataDir)
}

func cmdExport(cfg store.Config) (string, error) {
	outFile := "yiz-brain-export.json"
	projectName := ""
	allProjects := false
	for i := 2; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--project":
			value, err := requiredProjectValue(os.Args, i)
			if err != nil {
				return "", err
			}
			projectName = value
			i++
		case "--all":
			allProjects = true
		default:
			if !strings.HasPrefix(os.Args[i], "-") {
				outFile = os.Args[i]
			}
		}
	}

	s, err := storeNew(cfg)
	if err != nil {
		return "", err
	}
	defer s.Close()

	resolved, resolveErr := resolveCLIProjectScope(s, projectName, allProjects, true)
	if resolveErr != nil {
		return "", resolveErr
	}
	var data *store.ExportData
	if resolved != "" {
		data, err = storeExportProject(s, resolved)
	} else {
		data, err = storeExport(s)
	}
	if err != nil {
		return "", err
	}

	out, err := jsonMarshalIndent(data, "", "  ")
	if err != nil {
		return "", err
	}

	if err := os.WriteFile(outFile, out, 0644); err != nil {
		return "", fmt.Errorf("write %s: %w", outFile, err)
	}

	fmt.Printf("Exportado a %s\n", outFile)
	fmt.Printf("  Sesiones:  %d\n", len(data.Sessions))
	fmt.Printf("  Memorias:  %d\n", len(data.Observations))
	fmt.Printf("  Mensajes:  %d\n", len(data.Prompts))
	return outFile, nil
}

func cmdImport(cfg store.Config) {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "uso: yiz-brain import <archivo.json>")
		exitFunc(1)
	}

	inFile := os.Args[2]
	raw, err := os.ReadFile(inFile)
	if err != nil {
		fatal(fmt.Errorf("read %s: %w", inFile, err))
	}

	var data store.ExportData
	if err := json.Unmarshal(raw, &data); err != nil {
		fatal(fmt.Errorf("parse %s: %w", inFile, err))
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
	}
	defer s.Close()

	result, err := s.Import(&data)
	if err != nil {
		fatal(err)
	}

	fmt.Printf("Importado de %s\n", inFile)
	fmt.Printf("  Sesiones:  %d\n", result.SessionsImported)
	fmt.Printf("  Memorias:  %d nuevas, %d actualizadas, %d omitidas por ser más viejas\n", result.ObservationsImported, result.ObservationsUpdated, result.ObservationsSkippedStale)
	fmt.Printf("  Mensajes:  %d\n", result.PromptsImported)
}

func printImportRelationCounts(result *yizBrainsync.ImportResult) {
	fmt.Printf("  Relaciones aplicadas:   %d\n", result.RelationsReplayed)
	fmt.Printf("  Relaciones en espera:   %d\n", result.RelationsDeferred)
	fmt.Printf("  Relaciones descartadas: %d\n", result.RelationsDead)
}

// storeAdapter wraps *store.Store to satisfy obsidian.StoreReader.
// The real store.Stats() returns (*store.Stats, error); the interface expects *store.Stats.
type storeAdapter struct {
	s       *store.Store
	project string
}

func (a *storeAdapter) Export() (*store.ExportData, error) {
	if a.project != "" {
		return a.s.ExportProject(a.project)
	}
	return a.s.Export()
}
func (a *storeAdapter) Stats() *store.Stats {
	st, _ := a.s.Stats()
	return st
}

// validateObsidianExportLimit follows the command's value consumption and stops
// at unknown flags so preflight does not reorder existing parser errors.
func validateObsidianExportLimit(args []string) error {
	for i := 0; i < len(args); i++ {
		if args[i] == "--limit" || strings.HasPrefix(args[i], "--limit=") {
			return errors.New("obsidian-export no acepta --limit; quítalo para exportar todo")
		}
		switch args[i] {
		case "--vault", "--project", "--since", "--graph-config", "--interval":
			if i+1 < len(args) {
				i++
			}
		case "--all", "--force", "--watch":
		default:
			return nil
		}
	}
	return nil
}

func cmdObsidianExport(cfg store.Config) {
	if err := validateObsidianExportLimit(os.Args[2:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %s\n", err)
		exitFunc(1)
		return
	}
	// Parse flags
	var (
		vault       string
		project     string
		org         string
		since       string
		force       bool
		graphConfig string
		watch       bool
		interval    string
		allProjects bool
	)

	for i := 2; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--vault":
			if i+1 < len(os.Args) {
				vault = os.Args[i+1]
				i++
			}
		case "--project":
			if i+1 < len(os.Args) {
				project = os.Args[i+1]
				i++
			}
		case "--org":
			if i+1 >= len(os.Args) || strings.HasPrefix(os.Args[i+1], "-") {
				fmt.Fprintln(os.Stderr, "error: --org necesita un valor")
				exitFunc(1)
				return
			}
			org = strings.TrimSpace(os.Args[i+1])
			i++
		case "--all":
			allProjects = true
		case "--since":
			if i+1 < len(os.Args) {
				since = os.Args[i+1]
				i++
			}
		case "--force":
			force = true
		case "--graph-config":
			if i+1 < len(os.Args) {
				graphConfig = os.Args[i+1]
				i++
			}
		case "--watch":
			watch = true
		case "--interval":
			if i+1 < len(os.Args) {
				interval = os.Args[i+1]
				i++
			}
		default:
			fmt.Fprintf(os.Stderr, "yiz-brain: opción desconocida: %s\n", os.Args[i])
			exitFunc(1)
		}
	}

	if vault == "" {
		fmt.Fprintln(os.Stderr, "error: falta --vault con la carpeta de tu bóveda de Obsidian")
		exitFunc(1)
	}

	// Default --graph-config to "preserve"
	if graphConfig == "" {
		graphConfig = string(obsidian.GraphConfigPreserve)
	}

	graphMode, err := obsidian.ParseGraphConfigMode(graphConfig)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: --graph-config no acepta %s; usa preserve, force o skip\n", graphConfig)
		exitFunc(1)
	}

	// Validate --interval requires --watch
	if interval != "" && !watch {
		fmt.Fprintln(os.Stderr, "error: --interval solo sirve con --watch")
		exitFunc(1)
	}

	// Parse and validate --interval (default 10m when --watch is set)
	var watchInterval time.Duration
	if watch {
		intervalStr := interval
		if intervalStr == "" {
			intervalStr = "10m"
		}
		d, parseErr := time.ParseDuration(intervalStr)
		if parseErr != nil {
			fmt.Fprintf(os.Stderr, "error: --interval no acepta %q: %v\n", intervalStr, parseErr)
			exitFunc(1)
		}
		if d < time.Minute {
			fmt.Fprintf(os.Stderr, "error: --interval debe ser de 1m o más, no de %v\n", d)
			exitFunc(1)
		}
		watchInterval = d
	}

	exportCfg := obsidian.ExportConfig{
		VaultPath:   vault,
		Project:     project,
		Org:         org,
		Force:       force,
		GraphConfig: graphMode,
	}

	if since != "" {
		// Try common date formats: full RFC3339, date-only (YYYY-MM-DD)
		var sinceTime time.Time
		var parseErr error
		for _, layout := range []string{time.RFC3339, "2006-01-02"} {
			sinceTime, parseErr = time.Parse(layout, since)
			if parseErr == nil {
				break
			}
		}
		if parseErr != nil {
			fmt.Fprintf(os.Stderr, "error: --since no acepta %q; usa AAAA-MM-DD o RFC3339\n", since)
			exitFunc(1)
		}
		exportCfg.Since = sinceTime
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
	}
	defer s.Close()
	resolved, resolveErr := resolveCLIProjectScope(s, project, allProjects, true)
	if resolveErr != nil {
		fatal(resolveErr)
		return
	}
	if resolved != "" {
		exportCfg.Project = resolved
	}

	exp := newObsidianExporter(&storeAdapter{s: s, project: resolved}, exportCfg)

	if watch {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()

		w := newObsidianWatcher(obsidian.WatcherConfig{
			Exporter: exp,
			Interval: watchInterval,
			Logf:     log.Printf,
		})

		if w != nil {
			if runErr := w.Run(ctx); runErr != nil {
				log.Printf("[yiz-brain] terminando la exportación continua: %v", runErr)
			} else {
				log.Printf("[yiz-brain] terminando la exportación continua")
			}
		}
		exitFunc(0)
		return
	}

	result, err := exp.Export()
	if err != nil {
		fatal(err)
	}

	fmt.Printf("Exportación a Obsidian terminada\n")
	fmt.Printf("  Creadas:      %d\n", result.Created)
	fmt.Printf("  Actualizadas: %d\n", result.Updated)
	fmt.Printf("  Borradas:     %d\n", result.Deleted)
	fmt.Printf("  Sin cambios:  %d\n", result.Skipped)
	fmt.Printf("  Índices:      %d\n", result.HubsCreated)
	if len(result.Errors) > 0 {
		fmt.Fprintf(os.Stderr, "  Errores:      %d\n", len(result.Errors))
		for _, e := range result.Errors {
			fmt.Fprintf(os.Stderr, "    - %v\n", e)
		}
		exitFunc(1)
	}
}

func cmdProjects(cfg store.Config) {
	// Route: yiz-brain projects list | yiz-brain projects consolidate [--all] [--dry-run]
	subCmd := "list"
	if len(os.Args) > 2 {
		subCmd = os.Args[2]
	}
	switch subCmd {
	case "alias":
		cmdProjectsAlias(cfg)
	case "merge":
		cmdProjectsMerge(cfg)
	case "consolidate":
		cmdProjectsConsolidate(cfg)
	case "prune":
		cmdProjectsPrune(cfg)
	case "rescue-ownership":
		cmdProjectsRescueOwnership(cfg)
	case "list", "":
		cmdProjectsList(cfg)
	default:
		fmt.Fprintf(os.Stderr, "comando de projects desconocido: %s\n", subCmd)
		printProjectsUsage()
		exitFunc(1)
	}
}

func printProjectsUsage() {
	fmt.Fprint(os.Stderr, projectAliasUsage)
	fmt.Fprintln(os.Stderr, "uso: yiz-brain projects list")
	fmt.Fprintln(os.Stderr, "       yiz-brain projects merge --from <origen> --to <destino> (--dry-run|--apply)")
	fmt.Fprintln(os.Stderr, "       yiz-brain projects consolidate [--all] [--dry-run]")
	fmt.Fprintln(os.Stderr, "       yiz-brain projects prune [--dry-run] [--paths-only]")
	fmt.Fprintln(os.Stderr, "       yiz-brain projects rescue-ownership --project <nombre> [--session <id>]... [--observation <id>]... [--prompt <id>]...")
}

func cmdProjectsMerge(cfg store.Config) {
	var from, to string
	var dryRun, apply bool
	seen := map[string]bool{}
	for i := 3; i < len(os.Args); i++ {
		flag := os.Args[i]
		if seen[flag] {
			printProjectsUsage()
			exitFunc(1)
			return
		}
		seen[flag] = true
		switch flag {
		case "--from", "--to":
			if i+1 >= len(os.Args) || strings.HasPrefix(os.Args[i+1], "--") {
				printProjectsUsage()
				exitFunc(1)
				return
			}
			i++
			if flag == "--from" {
				from = os.Args[i]
			} else {
				to = os.Args[i]
			}
		case "--dry-run":
			dryRun = true
		case "--apply":
			apply = true
		default:
			printProjectsUsage()
			exitFunc(1)
			return
		}
	}
	if strings.TrimSpace(from) == "" || strings.TrimSpace(to) == "" || dryRun == apply {
		printProjectsUsage()
		exitFunc(1)
		return
	}
	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
		return
	}
	defer func() { _ = s.Close() }() // Closing the command's store is best effort.
	// Preview and apply share store eligibility; apply revalidates transactionally.
	preview, err := s.PreviewExplicitProjectMerge(from, to)
	if err != nil {
		fatal(err)
		return
	}
	if dryRun {
		fmt.Printf("[simulación] %q -> %q: memorias %d, sesiones %d, mensajes %d. Cambia la identidad de sincronización: %t. No se cambió nada. Al aplicarlo se revisa otra vez y los números pueden variar.\n", preview.Source, preview.Canonical, preview.ObservationsUpdated, preview.SessionsUpdated, preview.PromptsUpdated, preview.SyncIdentityChanges)
		return
	}
	result, err := s.MergeExplicitProjectVariants([]string{from}, to)
	if err != nil {
		fatal(err)
		return
	}
	fmt.Printf("%q quedó unido a %q: memorias %d, sesiones %d, mensajes %d. También puede cambiar la identidad de sincronización.\n", preview.Source, result.Canonical, result.ObservationsUpdated, result.SessionsUpdated, result.PromptsUpdated)
}

// cmdProjectsRescueOwnership assigns explicit ownership to legacy rows that
// carry none. It reaches the local store directly, so it is available in a
// zero-config install where YIZ_BRAIN_HTTP_TOKEN is unset and the HTTP rescue
// endpoint is not served. Every ownership error names this command.
func cmdProjectsRescueOwnership(cfg store.Config) {
	params := store.ProjectRescueParams{}
	for i := 3; i < len(os.Args); i++ {
		next := func() (string, bool) {
			if i+1 >= len(os.Args) {
				return "", false
			}
			i++
			return os.Args[i], true
		}
		switch os.Args[i] {
		case "--project":
			if value, ok := next(); ok {
				params.TargetProject = value
			}
		case "--session":
			if value, ok := next(); ok {
				params.SessionIDs = append(params.SessionIDs, value)
			}
		case "--observation":
			if value, ok := next(); ok {
				id, err := strconv.ParseInt(value, 10, 64)
				if err != nil {
					fatal(fmt.Errorf("--observation no acepta %q: %w", value, err))
					return
				}
				params.ObservationIDs = append(params.ObservationIDs, id)
			}
		case "--prompt":
			if value, ok := next(); ok {
				id, err := strconv.ParseInt(value, 10, 64)
				if err != nil {
					fatal(fmt.Errorf("--prompt no acepta %q: %w", value, err))
					return
				}
				params.PromptIDs = append(params.PromptIDs, id)
			}
		}
	}

	if strings.TrimSpace(params.TargetProject) == "" {
		fmt.Fprintln(os.Stderr, "falta --project <nombre>")
		printProjectsUsage()
		exitFunc(1)
		return
	}
	if len(params.SessionIDs) == 0 && len(params.ObservationIDs) == 0 && len(params.PromptIDs) == 0 {
		fmt.Fprintln(os.Stderr, "indica al menos un --session, --observation o --prompt")
		printProjectsUsage()
		exitFunc(1)
		return
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
		return
	}
	defer s.Close()

	result, err := s.RescueNullProjectOwnership(params)
	if err != nil {
		fatal(err)
		return
	}

	fmt.Printf("Ahora son de %q: sesiones %d, memorias %d, mensajes %d\n",
		params.TargetProject, result.RescuedSessions, result.RescuedObservations, result.RescuedPrompts)
	if result.Complete {
		fmt.Println("Todo lo que elegiste ya es de ese proyecto.")
	} else {
		fmt.Printf("Quedaron sin pasar: %d\n", len(result.Blocked))
		for _, blocked := range result.Blocked {
			owner := blocked.OwnedBy
			if owner == "" {
				owner = "-"
			}
			fmt.Printf("  %-11s %-24s %s (dueño: %s)\n", blocked.Kind, blocked.ID, blocked.Reason, owner)
		}
	}
	if result.Journaled {
		fmt.Println("Se actualizó el registro local de sincronización.")
	}
}

func cmdProjectsList(cfg store.Config) {
	org := ""
	for i := 3; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--org":
			if i+1 >= len(os.Args) || strings.HasPrefix(os.Args[i+1], "-") {
				fmt.Fprintln(os.Stderr, "error: --org necesita un valor")
				exitFunc(1)
				return
			}
			org = strings.TrimSpace(os.Args[i+1])
			i++
		}
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
	}
	defer s.Close()

	projects, err := s.ListProjectsWithStats(org)
	if err != nil {
		fatal(err)
	}

	if len(projects) == 0 {
		fmt.Println("No hay proyectos.")
		return
	}

	if org != "" {
		fmt.Printf("Proyectos (%d) — org: %s\n", len(projects), org)
	} else {
		fmt.Printf("Proyectos (%d):\n", len(projects))
	}
	for _, p := range projects {
		sessionWord := "sesiones"
		if p.SessionCount == 1 {
			sessionWord = "sesión"
		}
		promptWord := "mensajes"
		if p.PromptCount == 1 {
			promptWord = "mensaje"
		}
		fmt.Printf("  %-30s %4d memorias  %3d %-9s %3d %s\n",
			p.Name,
			p.ObservationCount,
			p.SessionCount, sessionWord,
			p.PromptCount, promptWord,
		)
	}
}

// projectGroup represents a set of project names that should be merged.
type projectGroup struct {
	Names     []string
	Canonical string // normalized operational canonical
}

// groupSimilarProjects groups only project names that normalize to the same value.
// Similarity signals and shared directories are deliberately not merge eligibility.
func groupSimilarProjects(projects []store.ProjectStats) []projectGroup {
	byNormalizedName := make(map[string][]store.ProjectStats)
	for _, p := range projects {
		normalized, _ := store.NormalizeProject(p.Name)
		if normalized != "" {
			byNormalizedName[normalized] = append(byNormalizedName[normalized], p)
		}
	}

	// Build groups — skip singletons (no normalization-equivalent names).
	var groups []projectGroup
	for canonical, members := range byNormalizedName {
		if len(members) < 2 {
			continue
		}
		grpNames := make([]string, len(members))
		for i, member := range members {
			grpNames[i] = member.Name
		}
		sort.Strings(grpNames)
		groups = append(groups, projectGroup{
			Names:     grpNames,
			Canonical: canonical,
		})
	}
	// Sort groups by canonical name for deterministic output
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].Canonical < groups[j].Canonical
	})
	return groups
}

func findNormalizationEquivalentProjects(name string, existing []string) []project.ProjectMatch {
	normalized, _ := store.NormalizeProject(name)
	if normalized == "" {
		return nil
	}

	var matches []project.ProjectMatch
	for _, candidate := range existing {
		candidateNormalized, _ := store.NormalizeProject(candidate)
		if candidate == name || candidateNormalized != normalized {
			continue
		}
		matches = append(matches, project.ProjectMatch{
			Name:      candidate,
			MatchType: "mismo nombre, escrito distinto",
		})
	}
	return matches
}

// mergedRecordCount reports how many records a merge actually moved. The store
// validates every source against the canonical name and fail-closes on the ones
// it cannot prove normalization-equivalent, so a merge can succeed while moving
// nothing at all. Callers must report that outcome honestly instead of
// announcing a completed merge.
func mergedRecordCount(result *store.MergeResult) int64 {
	if result == nil {
		return 0
	}
	return result.ObservationsUpdated + result.SessionsUpdated + result.PromptsUpdated
}

// reportUnmergedSources names the selected sources the store left untouched, so
// a partially applied merge never reads as a complete one.
func reportUnmergedSources(sources []string, result *store.MergeResult) {
	merged := make(map[string]bool, len(result.SourcesMerged))
	for _, name := range result.SourcesMerged {
		merged[name] = true
	}

	// SourcesMerged holds the trimmed spelling the store actually rewrote, while
	// sources holds the raw spellings the operator selected. Only a source that
	// is literally the canonical name was a no-op by request.
	var skipped []string
	seen := make(map[string]bool, len(sources))
	for _, source := range sources {
		if strings.TrimSpace(source) == "" || source == result.Canonical {
			continue
		}
		if merged[strings.TrimSpace(source)] || seen[source] {
			continue
		}
		seen[source] = true
		skipped = append(skipped, source)
	}
	if len(skipped) == 0 {
		return
	}
	fmt.Printf("  Sin unir (no había nada que mover): %s\n", strings.Join(skipped, ", "))
}

func cmdProjectsConsolidate(cfg store.Config) {
	doAll := false
	dryRun := false
	for i := 3; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--all":
			doAll = true
		case "--dry-run":
			dryRun = true
		}
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
	}
	defer s.Close()

	if !doAll {
		// Single-project mode: detect canonical project for cwd, find variants
		cwd, err := os.Getwd()
		if err != nil {
			fatal(err)
		}
		res := detectProjectFull(cwd, project.DetectionOptions{HistoryLookup: s.ProjectHistory})
		if res.Error != nil {
			fatal(res.Error)
			return
		}
		canonical, _ := store.NormalizeProject(res.Project)

		allNames, err := s.ListProjectNames()
		if err != nil {
			fatal(err)
		}

		// Check if the detected canonical actually exists in the DB.
		canonicalExists := false
		for _, n := range allNames {
			if n == canonical {
				canonicalExists = true
				break
			}
		}
		if !canonicalExists {
			fmt.Printf("Nota: %q todavía no tiene memorias. Al unir, pasarán a ese nombre nuevo.\n", canonical)
		}

		// Only normalization-equivalent legacy names are safe automatic candidates.
		similar := findNormalizationEquivalentProjects(canonical, allNames)

		allStats, _ := s.ListProjectsWithStats("")
		statsMap := make(map[string]store.ProjectStats)
		for _, ps := range allStats {
			statsMap[ps.Name] = ps
		}

		if len(similar) == 0 {
			fmt.Printf("No hay nombres parecidos a %q. No hay nada que unir.\n", canonical)
			return
		}

		fmt.Printf("Proyecto detectado: %q\n\n", canonical)
		fmt.Printf("Nombres parecidos:\n")
		for i, sm := range similar {
			obs := 0
			if ps, ok := statsMap[sm.Name]; ok {
				obs = ps.ObservationCount
			}
			fmt.Printf("  [%d] %-30s %3d memorias  (%s)\n", i+1, sm.Name, obs, sm.MatchType)
		}

		fmt.Printf("\n¿Cuáles unes a %q? (números separados por comas, «todos» o «ninguno»): ", canonical)
		var answer string
		if n, err := scanInputLine(&answer); err != nil && dryRun && n == 0 {
			fatal(fmt.Errorf("la simulación necesita que elijas algo: %w", err))
			return
		}
		answer = normalizeAnswer(answer)

		if answer == "none" || answer == "n" || answer == "" {
			if dryRun && answer == "" {
				fatal(errors.New("la simulación necesita que elijas algo"))
				return
			}
			fmt.Println("Cancelado.")
			return
		}

		plan := planDetectedProjectConsolidation(canonical, similar, answer)
		if len(plan.invalidSelections) > 0 {
			fmt.Fprintf(os.Stderr, "%q no es una opción (elige de 1 a %d)\n", plan.invalidSelections[0], len(similar))
			if dryRun {
				exitFunc(1)
			}
			return
		}
		sources := plan.sources
		if len(sources) == 0 {
			fmt.Println("No elegiste nada.")
			return
		}
		if dryRun {
			fmt.Printf("\n[simulación] Proyectos que se unirían a %[2]q: %[1]d\n", len(sources), canonical)
			return
		}

		fmt.Printf("\nProyectos que se unen a %[2]q: %[1]d\n", len(sources), canonical)
		result, err := s.MergeProjects(sources, canonical)
		if err != nil {
			fatal(err)
		}

		if mergedRecordCount(result) == 0 {
			fmt.Printf("No se unió nada a %q: no había registros que mover. Proyectos elegidos: %d.\n",
				result.Canonical, len(sources))
			return
		}

		fmt.Printf("Listo. Proyectos unidos a %[2]q: %[1]d\n", len(result.SourcesMerged), result.Canonical)
		fmt.Printf("  Memorias:  %d\n", result.ObservationsUpdated)
		fmt.Printf("  Sesiones:  %d\n", result.SessionsUpdated)
		fmt.Printf("  Mensajes:  %d\n", result.PromptsUpdated)
		reportUnmergedSources(sources, result)
		return
	}

	// --all mode: group all projects by normalization equivalence.
	projects, err := s.ListProjectsWithStats("")
	if err != nil {
		fatal(err)
	}

	groups := groupSimilarProjects(projects)

	if len(groups) == 0 {
		fmt.Println("No hay grupos de nombres parecidos.")
		return
	}

	fmt.Printf("Grupos de nombres parecidos: %d\n\n", len(groups))

	// Build stats map for obs counts
	projectStatsMap := make(map[string]store.ProjectStats)
	for _, p := range projects {
		projectStatsMap[p.Name] = p
	}

	for i, g := range groups {
		fmt.Printf("Grupo %d:\n", i+1)
		for j, name := range g.Names {
			obs := 0
			if ps, ok := projectStatsMap[name]; ok {
				obs = ps.ObservationCount
			}
			marker := "  "
			if name == g.Canonical {
				marker = "→ "
			}
			fmt.Printf("  %s[%d] %-30s %3d memorias\n", marker, j+1, name, obs)
		}
		fmt.Printf("  Nombre sugerido: %q (→)\n", g.Canonical)

		if dryRun {
			fmt.Printf("  [simulación] Se uniría a %q\n\n", g.Canonical)
			continue
		}

		fmt.Printf("\n  Opciones:\n")
		fmt.Printf("    todos      — une todo a %q\n", g.Canonical)
		fmt.Printf("    1,3,...    — une a %q solo esos números\n", g.Canonical)
		fmt.Printf("    renombrar  — elige otro nombre\n")
		fmt.Printf("    saltar     — no toca este grupo\n")
		fmt.Printf("  Tu elección: ")
		var answer string
		scanInputLine(&answer)
		answer = normalizeAnswer(answer)

		if answer == "skip" || answer == "s" || answer == "n" || answer == "" {
			fmt.Println("  Omitido.")
			fmt.Println()
			continue
		}

		renameTarget := ""
		if answer == "rename" || answer == "r" {
			fmt.Printf("  Nombre nuevo: ")
			var input string
			scanInputLine(&input)
			input = strings.TrimSpace(input)
			if input == "" {
				fmt.Println("  Sin nombre; se omite.")
				fmt.Println()
				continue
			}
			// Merging only ever targets the group's normalization-equivalent
			// canonical; the rename is applied afterwards as an explicit
			// project migration so sync identity follows the new name.
			renameTarget, _ = store.NormalizeProject(input)
			answer = "all" // after rename, merge everything then migrate
		}
		plan := planGroupedProjectConsolidation(g, answer, renameTarget)
		mergeCanonical, sources := plan.canonical, plan.sources
		for _, part := range plan.invalidSelections {
			fmt.Fprintf(os.Stderr, "  %q no es una opción (elige de 1 a %d)\n", part, len(g.Names))
			fmt.Println()
		}
		if len(sources) == 0 {
			fmt.Println("  No hay nada que unir.")
			fmt.Println()
			continue
		}

		result, err := s.MergeProjects(sources, mergeCanonical)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  No se pudo unir: %v\n", err)
			fmt.Println()
			continue
		}
		if mergedRecordCount(result) == 0 {
			fmt.Printf("  No se unió nada a %q: no había registros que mover. Proyectos elegidos: %d.\n",
				mergeCanonical, len(sources))
		} else {
			fmt.Printf("  Unidos: memorias %d, sesiones %d, mensajes %d\n",
				result.ObservationsUpdated, result.SessionsUpdated, result.PromptsUpdated)
			reportUnmergedSources(sources, result)
		}

		if plan.renameTarget != "" && plan.renameTarget != mergeCanonical {
			migrateResult, err := s.MigrateProject(mergeCanonical, plan.renameTarget)
			if err != nil {
				fmt.Fprintf(os.Stderr, "  No se pudo renombrar %q → %q: %v\n", mergeCanonical, plan.renameTarget, err)
				fmt.Println()
				continue
			}
			fmt.Printf("  Renombrado %q → %q: memorias %d, sesiones %d, mensajes %d\n",
				mergeCanonical, plan.renameTarget,
				migrateResult.ObservationsUpdated, migrateResult.SessionsUpdated, migrateResult.PromptsUpdated)
		}
		fmt.Println()
	}
}

func cmdProjectsPrune(cfg store.Config) {
	dryRun := false
	pathsOnly := false
	for i := 3; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--dry-run":
			dryRun = true
		case "--paths-only":
			pathsOnly = true
		}
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
	}
	defer s.Close()

	allStats, err := s.ListProjectsWithStats("")
	if err != nil {
		fatal(err)
	}

	// Find projects with 0 observations.
	var candidates []store.ProjectStats
	for _, ps := range allStats {
		if ps.ObservationCount != 0 || (pathsOnly && !isPathLikeProjectName(ps.Name)) {
			continue
		}
		candidates = append(candidates, ps)
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Name < candidates[j].Name })

	if len(candidates) == 0 {
		if pathsOnly {
			fmt.Println("No hay proyectos vacíos con nombre de ruta.")
			return
		}
		fmt.Println("No hay proyectos vacíos.")
		return
	}

	fmt.Printf("Proyectos sin memorias: %d\n\n", len(candidates))
	for i, ps := range candidates {
		fmt.Printf("  [%d] %-30s %3d sesiones  %3d mensajes\n", i+1, ps.Name, ps.SessionCount, ps.PromptCount)
	}

	if dryRun {
		fmt.Printf("\n[simulación] Proyectos que se quitarían: %d\n", len(candidates))
		return
	}

	fmt.Printf("\n¿Cuáles quitas? (números separados por comas, «todos» o «ninguno»): ")
	var answer string
	scanInputLine(&answer)
	answer = normalizeAnswer(answer)

	if answer == "none" || answer == "n" || answer == "" {
		fmt.Println("Cancelado.")
		return
	}

	var selected []store.ProjectStats
	if answer == "all" || answer == "a" {
		selected = candidates
	} else {
		for _, part := range strings.Split(answer, ",") {
			part = strings.TrimSpace(part)
			idx := 0
			if _, err := fmt.Sscanf(part, "%d", &idx); err != nil || idx < 1 || idx > len(candidates) {
				fmt.Fprintf(os.Stderr, "%q no es una opción (elige de 1 a %d)\n", part, len(candidates))
				return
			}
			selected = append(selected, candidates[idx-1])
		}
	}

	if len(selected) == 0 {
		fmt.Println("No elegiste nada.")
		return
	}

	totalSessions := int64(0)
	totalPrompts := int64(0)
	successful := 0
	for _, ps := range selected {
		result, err := storePruneProject(s, ps.Name)
		if err != nil {
			fmt.Fprintf(os.Stderr, "No se pudo quitar %q: %v\n", ps.Name, err)
			continue
		}
		successful++
		totalSessions += result.SessionsDeleted
		totalPrompts += result.PromptsDeleted
	}

	fmt.Printf("\nProyectos quitados: %d (sesiones %d, mensajes %d)\n", successful, totalSessions, totalPrompts)
}

func cmdInit() {
	var (
		force       bool
		projectName string
	)

	args := os.Args[2:]
	for i := 0; i < len(args); i++ {
		token := args[i]
		switch {
		case token == "-h" || token == "--help" || token == "help":
			fmt.Println("uso: yiz-brain init [nombre] [--force]")
			return
		case token == "-f" || token == "--force":
			force = true
		case strings.HasPrefix(token, "-"):
			fmt.Fprintf(os.Stderr, "yiz-brain: opción desconocida: %s\n\nuso: yiz-brain init [nombre] [--force]\n", token)
			exitFunc(1)
			return
		default:
			if projectName == "" {
				projectName = token
			} else {
				fmt.Fprintf(os.Stderr, "yiz-brain: no se esperaba: %s\n\nuso: yiz-brain init [nombre] [--force]\n", token)
				exitFunc(1)
				return
			}
		}
	}

	cwd, err := os.Getwd()
	if err != nil {
		fatal(fmt.Errorf("ubicar la carpeta actual: %w", err))
		return
	}

	if projectName == "" {
		projectName = filepath.Base(cwd)
	}

	trimmed := strings.TrimSpace(projectName)
	if trimmed == "" {
		fatal(errors.New("falta el nombre del proyecto"))
		return
	}
	if strings.ContainsAny(trimmed, `/\\`) {
		fatal(errors.New("el proyecto necesita un nombre, no una ruta"))
		return
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			fatal(errors.New("el nombre del proyecto tiene caracteres que no se pueden usar"))
			return
		}
	}

	data := map[string]string{
		"project_name": trimmed,
	}
	bytes, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		fatal(fmt.Errorf("marshal config: %w", err))
		return
	}
	bytes = append(bytes, '\n')

	if err := writeInitConfig(cwd, bytes, force); err != nil {
		fatal(err)
		return
	}

	fmt.Printf("Proyecto %q creado en .yiz-brain/config.json\n", trimmed)
}

// normalizeAnswer maps the Spanish answers that the questions offer to the words
// that the commands have always read, which still work.
func normalizeAnswer(answer string) string {
	answer = strings.TrimSpace(strings.ToLower(answer))
	for english, spanish := range map[string][]string{
		"all":    {"todos", "todas"},
		"none":   {"ninguno", "ninguna"},
		"rename": {"renombrar"},
		"skip":   {"saltar"},
		"yes":    {"sí", "si"},
	} {
		if slices.Contains(spanish, answer) {
			return english
		}
	}
	return answer
}

func isPathLikeProjectName(name string) bool {
	return strings.ContainsAny(name, `/\`)
}

// cmdSetup classifies os.Args[2:] with a two-pass, order-independent
// algorithm. The FIRST pass scans every token and only
// accumulates classification state — it never dispatches mid-loop. This
// guarantees a token like --protocol=<v> is always parsed regardless of
// what precedes it (e.g. an earlier unrecognized hyphen-prefixed token no
// longer short-circuits the loop before later tokens are read). The SECOND
// pass dispatches once, in a fixed priority order, using the fully
// accumulated state: helpSeen > extraBareSeen > unknownFlagSeen > slug
// present > protocol-only > no args.
func cmdSetup(cfg store.Config) {
	args := os.Args[2:]

	var (
		helpSeen          bool
		protocolRaw       string
		protocolFlag      bool
		mcpOnly           bool
		allowMemoryWrites bool
		nativePrompt      string
		nativePromptSeen  bool
		windowsGuard      string
		windowsGuardSeen  bool
		slug              string
		slugSeen          bool
		extraBareSeen     bool
		unknownFlagSeen   bool
	)

	for i := 0; i < len(args); i++ {
		token := args[i]
		switch {
		case token == "--help" || token == "-h" || token == "help":
			helpSeen = true
		case token == "--protocol":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				protocolRaw = args[i+1]
				i++
			} else {
				// Dangling --protocol: either it's the last token, or the
				// next token is itself a flag (e.g. `--protocol --help`).
				// Do NOT consume the next token as the value — leave it to
				// be classified normally on the next iteration so
				// `--protocol --help` still shows usage.
				protocolRaw = ""
			}
			protocolFlag = true
		case strings.HasPrefix(token, "--protocol="):
			protocolRaw = strings.TrimPrefix(token, "--protocol=")
			protocolFlag = true
		case token == "--allow-memory-writes":
			allowMemoryWrites = true
		case token == "--mcp-only":
			mcpOnly = true
		case token == "--native-windows-prompt" || strings.HasPrefix(token, "--native-windows-prompt="):
			unknownFlagSeen = unknownFlagSeen || nativePromptSeen
			nativePromptSeen = true
			nativePrompt = strings.TrimPrefix(token, "--native-windows-prompt=")
		case token == "--windows-pretooluse" || strings.HasPrefix(token, "--windows-pretooluse="):
			unknownFlagSeen = unknownFlagSeen || windowsGuardSeen
			windowsGuardSeen = true
			windowsGuard = strings.TrimPrefix(token, "--windows-pretooluse=")
		case strings.HasPrefix(token, "-"):
			// Unrecognized hyphen-prefixed token: record it but keep
			// scanning so a --protocol appearing later is still parsed
			// (regression fix).
			unknownFlagSeen = true
		default:
			if slugSeen {
				extraBareSeen = true
			} else {
				slug = token
				slugSeen = true
			}
		}
	}

	switch {
	case helpSeen:
		printSetupUsage()
		return
	case nativePromptSeen || windowsGuardSeen:
		if slug != "claude-code" || mcpOnly || allowMemoryWrites || protocolFlag || extraBareSeen || unknownFlagSeen ||
			(nativePrompt != "enable" && nativePrompt != "disable") ||
			(windowsGuardSeen && (nativePrompt != "enable" || windowsGuard != "extended")) {
			fatal(fmt.Errorf("uso: yiz-brain setup claude-code --native-windows-prompt=enable|disable [--windows-pretooluse=extended, solo con enable]"))
			return
		}
		if windowsGuardSeen {
			if err := setupSetClaudeWindowsExtendedGuard(); err != nil {
				fatal(err)
				return
			}
			fmt.Println("Claude Code en Windows: aviso nativo de mensajes y plazo ampliado de PreToolUse encendidos.")
			return
		}
		if err := setupSetClaudeWindowsNativePrompt(nativePrompt == "enable"); err != nil {
			fatal(err)
			return
		}
		if nativePrompt == "enable" {
			fmt.Println("Claude Code en Windows: aviso nativo de mensajes encendido.")
		} else {
			fmt.Println("Claude Code en Windows: aviso nativo de mensajes apagado.")
		}
		return
	case allowMemoryWrites && (!slugSeen || slug != "claude-code" || mcpOnly || extraBareSeen || unknownFlagSeen):
		fatal(fmt.Errorf("--allow-memory-writes solo sirve con claude-code, sin --mcp-only ni otras opciones"))
		return
	case mcpOnly:
		if extraBareSeen || unknownFlagSeen || protocolFlag {
			fatal(fmt.Errorf("--mcp-only no se puede usar con --protocol ni con otras opciones"))
			return
		}
		message, err := setupEnsureMCPOnly(slug)
		if err != nil {
			fatal(err)
			return
		}
		fmt.Println(message)
		return
	case extraBareSeen:
		fmt.Fprintln(os.Stderr, "uso: yiz-brain setup [<agente>] [--protocol=slim|full]")
		exitFunc(1)
		return
	case unknownFlagSeen:
		// Preserve the legacy fallback to the interactive menu (keeps
		// TestCmdSetupHyphenArgFallsBackToInteractive green), but forward
		// the already-parsed --protocol mode (if any) instead of dropping
		// it, regardless of the unknown flag's position.
		mode := ""
		if protocolFlag {
			mode = resolveProtocolModeFlag(protocolRaw)
		}
		cmdSetupInteractive(cfg, mode)
		return
	case slugSeen:
		result, err := setupInstallAgent(slug)
		if err != nil {
			fatal(err)
			return
		}
		if allowMemoryWrites {
			if !result.MCPConfigured {
				fatal(fmt.Errorf("--allow-memory-writes necesita que Claude Code tenga registrado el MCP; no se agregaron permisos"))
				return
			}
			if err := setupAddClaudeCodeMemoryWriteAllowlist(); err != nil {
				fatal(err)
				return
			}
		}
		if protocolFlag {
			mode := resolveProtocolModeFlag(protocolRaw)
			applyProtocolMode(cfg, slug, mode)
			warnIfClaudeCodeSlimUnverified(slug, mode)
		}
		fmt.Printf("✓ %s quedó conectado (archivos: %d)\n", result.Agent, result.Files)
		fmt.Printf("  → %s\n", result.Destination)
		printPostInstallWithMemoryWrites(result, allowMemoryWrites)
	default:
		// No slug: interactive menu. Mode (if any) applies to whichever
		// slug the user selects.
		mode := ""
		if protocolFlag {
			mode = resolveProtocolModeFlag(protocolRaw)
		}
		cmdSetupInteractive(cfg, mode)
	}
}

// cmdSetupInteractive renders the agent picker and installs the chosen
// agent. mode is the already-resolved --protocol value ("slim"/"full") from
// a slug-less invocation, or "" when --protocol was not given at all.
func cmdSetupInteractive(cfg store.Config, mode string) {
	agents := setupSupportedAgents()

	fmt.Println("yiz-brain setup: conecta la memoria a tu asistente")
	fmt.Println()
	fmt.Println("¿Qué asistente quieres conectar?")
	fmt.Println()

	for i, a := range agents {
		fmt.Printf("  [%d] %s\n", i+1, a.Description)
		fmt.Printf("      Se instala en: %s\n\n", a.InstallDir)
	}

	fmt.Print("Elige una opción (1-", len(agents), "): ")
	var input string
	scanInputLine(&input)

	choice, err := strconv.Atoi(strings.TrimSpace(input))
	if err != nil || choice < 1 || choice > len(agents) {
		fmt.Fprintln(os.Stderr, "Esa opción no existe.")
		exitFunc(1)
	}

	selected := agents[choice-1]
	fmt.Printf("\nConectando %s...\n", selected.Name)

	result, err := setupInstallAgent(selected.Name)
	if err != nil {
		fatal(err)
	}
	if mode != "" {
		applyProtocolMode(cfg, selected.Name, mode)
		warnIfClaudeCodeSlimUnverified(selected.Name, mode)
	}

	fmt.Printf("✓ %s quedó conectado (archivos: %d)\n", result.Agent, result.Files)
	fmt.Printf("  → %s\n", result.Destination)
	printPostInstall(result)
}

// printSetupUsage prints `yiz-brain setup --help` output. Its Flags section
// MUST contain the literal "--protocol" (Guarantee 1); it must never read
// stdin (Guarantee 2 — safe under a detached/non-TTY stdin).
func printSetupUsage() {
	fmt.Println("uso: yiz-brain setup [<agente>] [--protocol=slim|full]")
	fmt.Println()
	fmt.Println("Conecta la memoria a un asistente (claude-code, opencode, codex...).")
	fmt.Println("Si Claude Code ya tiene el plugin yiz-brain@yiz-brain, lo actualiza; si eso falla, se detiene.")
	fmt.Println("Sin <agente>, muestra un menú.")
	fmt.Println()
	fmt.Println("OPCIONES")
	fmt.Println("  --protocol=<slim|full>  Cuánto texto recibe el asistente al iniciar la sesión (por defecto: full).")
	fmt.Println("                          Otro valor se toma como full, con un aviso. slim solo funciona con")
	fmt.Println("                          claude-code, una versión publicada de yiz-brain 1.4.0 o posterior y")
	fmt.Println("                          el plugin 0.1.1 o posterior; si no se puede comprobar, avisa y sigue.")
	fmt.Println("  --allow-memory-writes  Solo Claude Code: permite guardar memorias sin preguntarte cada vez.")
	fmt.Println("                          Esas herramientas ya no piden permiso ni pasan por la revisión")
	fmt.Println("                          automática. No incluye mem_delete ni mem_merge_projects, y la sesión")
	fmt.Println("                          se sigue comprobando. No se puede usar con --mcp-only.")
	fmt.Println("  --mcp-only              Solo registra el servidor MCP en claude-code, codex u opencode. Un registro")
	fmt.Println("                          nuevo usa el perfil core; si ya elegiste otro, se conserva.")
	fmt.Println("  --native-windows-prompt=enable|disable")
	fmt.Println("                          Solo Claude Code en Windows: usa el aviso nativo de mensajes o")
	fmt.Println("                          regresa al de Bash.")
	fmt.Println("  --windows-pretooluse=extended")
	fmt.Println("                          Con --native-windows-prompt=enable, da 10 segundos a Claude y 7 a")
	fmt.Println("                          yiz-brain para confirmar la sesión.")
	fmt.Println("  --help, -h              Muestra esta ayuda")
}

// resolveProtocolModeFlag normalizes a --protocol value to "slim" or "full".
// Unknown or empty values fall back to "full" with a non-fatal stderr
// warning — an invalid --protocol value never fails `yiz-brain setup`.
func resolveProtocolModeFlag(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case setup.ProtocolModeSlim:
		return setup.ProtocolModeSlim
	case setup.ProtocolModeFull:
		return setup.ProtocolModeFull
	default:
		fmt.Fprintf(os.Stderr, "aviso: --protocol no acepta %q; se usa full\n", raw)
		return setup.ProtocolModeFull
	}
}

// applyProtocolMode persists the resolved protocol mode for slug, using the
// SAME cfg.DataDir main() resolved (YIZ_BRAIN_DATA_DIR override included) so the
// `protocol-mode` subcommand's read path matches this write path (JD-005). A
// write failure is reported as a non-fatal warning — it never fails setup.
func applyProtocolMode(cfg store.Config, slug, mode string) {
	if err := setup.WriteProtocolMode(cfg.DataDir, slug, mode); err != nil {
		fmt.Fprintf(os.Stderr, "aviso: no se pudo guardar el modo del protocolo: %v\n", err)
	}

	classification := classifyProtocolVersion(version)
	if mode != setup.ProtocolModeSlim || classification == protocolVersionSupported {
		return
	}

	if classification == protocolVersionBelowFloor {
		fmt.Fprintf(os.Stderr, "aviso: slim seguirá como full: yiz-brain %q es anterior a la 1.4.0; instala una versión publicada 1.4.0 o posterior.\n", strings.TrimSpace(version))
		return
	}
	fmt.Fprintf(os.Stderr, "aviso: slim seguirá como full: yiz-brain %q no es una versión publicada; instala una 1.4.0 o posterior.\n", strings.TrimSpace(version))
}

func warnIfClaudeCodeSlimUnverified(slug, mode string) {
	if slug != "claude-code" || mode != setup.ProtocolModeSlim {
		return
	}
	if err := setupVerifyClaudeCodeSlim(); err != nil {
		fmt.Fprintf(os.Stderr, "aviso: no se pudo comprobar que el plugin de yiz-brain en Claude Code acepte --protocol=slim (requiere el plugin 0.1.1 o posterior): %v\n", err)
		fmt.Fprintln(os.Stderr, "  Actualiza el plugin desde Claude Code, como siempre, y reinícialo.")
		fmt.Fprintln(os.Stderr, "  Esta revisión no ve los plugins que se cargan solo para una sesión con `claude --plugin-dir ...`.")
	}
}

// cmdProtocolMode implements `yiz-brain protocol-mode <slug>`: prints "slim" to
// stdout ONLY when the persisted mode for slug is "slim" AND the running
// binary's version meets the slim floor (>= 1.4.0); any other case
// (unrecognized slug, missing/corrupted mode file, version below floor,
// unparseable version) prints "full". All branching lives here in Go so it
// runs under `go test` — the Claude Code hook scripts only read this single
// line of stdout.
func cmdProtocolMode(cfg store.Config) {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "uso: yiz-brain protocol-mode <agente>")
		exitFunc(1)
		return
	}
	slug := os.Args[2]

	mode := setup.ReadProtocolMode(cfg.DataDir, slug)
	if mode == setup.ProtocolModeSlim && meetsProtocolVersionFloor(version) {
		fmt.Println(setup.ProtocolModeSlim)
		return
	}
	fmt.Println(setup.ProtocolModeFull)
}

// protocolVersionFloor is the minimum yiz-brain version required to honor a
// persisted "slim" protocol-mode: the slim status block relies on the
// MCP serverInstructions duplication fix shipped in this release.
var protocolVersionFloor = [3]int{1, 4, 0}

type protocolVersionClassification uint8

const (
	protocolVersionUnsupported protocolVersionClassification = iota
	protocolVersionBelowFloor
	protocolVersionSupported
)

// classifyProtocolVersion distinguishes clean releases that can use slim from
// releases below the floor and development, pseudo, dirty, or other non-release
// build versions. Legacy numeric versions such as "1.4" remain supported.
func classifyProtocolVersion(v string) protocolVersionClassification {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	segments := strings.Split(v, ".")
	if len(segments) < 2 || len(segments) > 3 {
		return protocolVersionUnsupported
	}

	var parts [3]int
	for i, segment := range segments {
		if segment == "" {
			return protocolVersionUnsupported
		}
		n, err := strconv.Atoi(segment)
		if err != nil || n < 0 {
			return protocolVersionUnsupported
		}
		parts[i] = n
	}

	for i := 0; i < 3; i++ {
		if parts[i] != protocolVersionFloor[i] {
			if parts[i] > protocolVersionFloor[i] {
				return protocolVersionSupported
			}
			return protocolVersionBelowFloor
		}
	}
	return protocolVersionSupported
}

// meetsProtocolVersionFloor reports whether v is a clean release at or above
// protocolVersionFloor. Unsupported versions fall back to "full".
func meetsProtocolVersionFloor(v string) bool {
	return classifyProtocolVersion(v) == protocolVersionSupported
}

// printPostInstall prints the agent-specific next steps after a successful
// setup run, including MCP registration status and allowlist prompts.
func printPostInstall(result *setup.Result) {
	printPostInstallWithMemoryWrites(result, false)
}

// memoryWritesAllowed means the explicit, bounded settings write already succeeded.
func printPostInstallWithMemoryWrites(result *setup.Result, memoryWritesAllowed bool) {
	switch result.Agent {
	case "opencode":
		fmt.Println("\nQué sigue:")
		if result.MCPConfigured {
			fmt.Println("  1. Se escribió la configuración: el plugin de OpenCode y el registro MCP de yiz-brain.")
		} else {
			fmt.Println("  1. Se escribió el plugin, pero falta registrar el MCP de yiz-brain a mano, como se indica arriba.")
		}
		fmt.Println("  2. Reinicia OpenCode y ejecuta `opencode mcp list` para confirmar que yiz-brain aparece conectado.")
		fmt.Println("  3. Abre una sesión nueva en OpenCode y confirma que puede usar una herramienta `yiz-brain_mem_*`.")
		fmt.Println("     La instalación no puede comprobar qué herramientas ve la sesión abierta.")
		fmt.Println("  4. El plugin enciende el servidor de yiz-brain cuando hace falta.")
		if result.TUIPluginEnabled {
			fmt.Println("\nTambién se encendió opencode-subagent-statusline en tui.json: muestra la actividad de los subagentes.")
		}
	case "claude-code":
		if memoryWritesAllowed {
			fmt.Println("  Claude Code ya puede guardar memorias sin preguntarte, con los dos prefijos MCP de yiz-brain.")
			fmt.Println("  Esas herramientas ya no piden permiso ni pasan por la revisión automática; la sesión se sigue comprobando.")
			fmt.Println("  No se incluyeron mem_delete ni mem_merge_projects; tus demás permisos siguen igual.")
		} else {
			// Offer to add yiz-brain tools to the permissions allowlist
			fmt.Printf("\n¿Agrego las herramientas de yiz-brain a los permisos de %s?\n", setup.ClaudeCodeSettingsPath())
			fmt.Print("Así Claude Code no te pide permiso cada vez que las usa.\n")
			fmt.Print("¿Agregarlas? (s/N): ")
			var answer string
			// EOF or unreadable input leaves the default decision as no consent.
			_, _ = scanInputLine(&answer)
			answer = normalizeAnswer(answer)
			if answer == "s" || answer == "y" || answer == "yes" {
				if err := setupAddClaudeCodeAllowlist(); err != nil {
					fmt.Fprintf(os.Stderr, "  aviso: no se pudieron cambiar los permisos: %v\n", err)
					fmt.Fprintf(os.Stderr, "  Puedes agregarlas a mano en permissions.allow de %s\n", setup.ClaudeCodeSettingsPath())
				} else {
					fmt.Println("  ✓ Herramientas de yiz-brain agregadas a los permisos")
				}
			} else {
				fmt.Printf("  Sin cambios. Puedes agregarlas después en permissions.allow de %s\n", setup.ClaudeCodeSettingsPath())
			}
		}

		fmt.Println("\nQué sigue:")
		fmt.Println("  1. Reinicia Claude Code; el plugin ya está activo")
		fmt.Println("  2. Compruébalo con: claude plugin list")
		if result.MCPConfigured {
			fmt.Printf("  3. Claude registró el servidor MCP en %s con la ruta completa del programa\n", setup.ClaudeCodeUserMCPPath())
			fmt.Println("     Si mueves el programa, ejecuta: claude mcp remove yiz-brain --scope user")
			fmt.Println("     Y después: yiz-brain setup claude-code")
		} else {
			fmt.Println("  3. No se escribió la configuración MCP. Corrige el error de arriba y repite: yiz-brain setup claude-code")
		}
	default:
		// Every other agent's "next steps" are declared as data in the registry,
		// so the message is rendered generically instead of one case per agent.
		printNextSteps(setup.PostInstallSteps(result.Agent))
	}
}

// printNextSteps renders a numbered "Next steps" list, or nothing when empty.
func printNextSteps(steps []string) {
	if len(steps) == 0 {
		return
	}
	fmt.Println("\nQué sigue:")
	for i, step := range steps {
		fmt.Printf("  %d. %s\n", i+1, step)
	}
}

// ─── Helpers ─────────────────────────────────────────────────────────────────

func printUsage() {
	fmt.Printf(`yiz-brain v%s: la memoria de tus asistentes de programación

USO
  yiz-brain <comando> [opciones]

TUS MEMORIAS
  tui                Abre la memoria en pantalla
  search <texto>     Busca memorias [--type TYPE] [--project PROJECT|--all] [--scope SCOPE] [--org ORG] [--limit N] [--match all|any]
  save <título> <contenido>
                     Guarda una memoria [--type TYPE] [--project PROJECT] [--scope SCOPE] [--org ORG]
  context [proyecto] [--project PROJECT|--all] [--scope SCOPE] [--older-history]
                     Muestra lo reciente de otras sesiones
  timeline <id>      Muestra qué pasó antes y después de una memoria [--before N] [--after N] [--project PROJECT|--all]
  stats [--project PROJECT|--all]
                     Muestra tu memoria en números
  delete <id> [--hard]
                     Quita una memoria; se puede recuperar, salvo con --hard
  delete session <id>
                     Borra una sesión que no tenga memorias
  delete prompt <id> Borra un mensaje para siempre
  delete project <nombre> [--hard]
                     Quita las memorias de un proyecto y borra sus mensajes; con --hard borra
                     todo para siempre, también las sesiones

PROYECTOS
  init [nombre]      Le pone nombre al proyecto de esta carpeta (.yiz-brain/config.json)
                       --force, -f   Reemplaza el archivo si ya existe
  projects list [--org ORG]
                     Lista los proyectos con sus memorias, sesiones y mensajes
  projects merge --from <origen> --to <destino> (--dry-run|--apply)
                     Une dos nombres que solo cambian en mayúsculas, separadores o acentos
  projects consolidate [--all] [--dry-run]
                     Une nombres parecidos en uno solo
                       --all      Busca en todos los proyectos
                       --dry-run  Muestra qué se uniría, sin cambiar nada
  projects prune [--dry-run] [--paths-only]
                     Quita los proyectos que no tienen memorias
                       --dry-run     Muestra cuáles, sin quitar nada
                       --paths-only  Solo los que tienen / o \ en el nombre

COPIAS Y TRASLADOS
  export [archivo] [--project PROJECT|--all]
                     Exporta memorias a JSON (por defecto: yiz-brain-export.json)
  import <archivo>   Importa memorias de un archivo JSON
  import-engram [--from <carpeta>] [--dry-run]
                     Copia las memorias de Engram (por defecto: ~/.engram) sin modificarlo;
                     se puede repetir
  sync               Exporta las memorias nuevas a .yiz-brain/ para compartirlas con Git
                       --import   Importa lo nuevo de .yiz-brain/
                       --status   Muestra qué falta por importar
                       --project  Solo un proyecto
                       --all      Todos los proyectos
  obsidian-export [--project PROJECT|--all]
                     Exporta las memorias a una bóveda de Obsidian
                       --vault         Carpeta de la bóveda (obligatoria)
                       --project       Solo un proyecto; no se puede usar con --all
                       --org           Solo una organización
                       --all           Todos los proyectos
                       --limit         No se acepta: la exportación debe ser completa
                       --since         Solo lo posterior a esta fecha, por ejemplo 2026-01-01
                       --force         Exporta todo otra vez
                       --graph-config  Diseño del grafo: preserve|force|skip (por defecto: preserve)
                       --watch         Sigue exportando hasta que presiones Ctrl+C
                       --interval      Cada cuánto exporta --watch (por defecto: 10m, mínimo: 1m)
  migrate-copy --data-dir <carpeta-de-origen> --output-dir <carpeta-nueva> --confirm-quiescent --json
                     Copia una memoria detenida y actualiza solo la copia; pide rutas absolutas

REVISIÓN
  doctor             Revisa la memoria sin cambiar nada [--json] [--project P] [--check CODE]
                       repair --project P --check CODE (--plan|--dry-run|--apply)
                       repair solo escribe con --apply
  conflicts <comando>
                     Muestra y administra memorias que se contradicen
                       list     [--project P]  [--status S]  [--since RFC3339]  [--limit N]
                       show     <id_relación>
                       stats    [--project P]
                       scan     [--project P]  [--since RFC3339]  [--limit N]  [--cursor ID]
                                [--dry-run]  [--apply]  [--max-insert N]  [--semantic]  [--concurrency N]  [--timeout-per-call SECONDS]
                                [--max-semantic N]  [--yes]
                       deferred [--status S]  [--limit N]  [--inspect SYNC_ID]  [--replay]
  test [grupo] [--quick] [--json]
                     Prueba la memoria en tu equipo, aislada de tus datos
                       grupos: reliability, performance (por defecto, los dos)
  compatibility --data-dir <carpeta> --json
                     Dice si esta versión puede abrir una memoria, sin abrirla ni cambiarla;
                     pide una ruta absoluta

CONEXIÓN CON TUS ASISTENTES
  setup [agente]     Conecta la memoria a un asistente (opencode, claude-code,
                     gemini-cli, codex, antigravity-cli, windsurf, qwen, kiro,
                     cursor, vscode-copilot, kilocode, kimi, commandcode)
  mcp [--tools=PROFILE] [--project NAME] [--workspace=required]
                     Enciende el servidor MCP que usan los asistentes
                       Perfiles: agent (%d herramientas), admin (%d), all (por defecto, %d)
                       --tools=core deja 6 herramientas; YIZ_BRAIN_PROFILE=core hace lo mismo
                       Se combinan: --tools=agent,admin, o herramientas por su nombre
                       Ejemplo: yiz-brain mcp --tools=agent
                       --project NAME  Proyecto por defecto, en lugar del de la carpeta actual.
                                       También sirve YIZ_BRAIN_PROJECT=NAME.
                       --workspace=required  Cada consulta debe decir su carpeta o proyecto; es para
                                       los programas que usan un solo servidor con varios proyectos.
                       YIZ_BRAIN_MEM_SAVE_TIMING=1  Registra cuánto tarda mem_save (apagado por defecto).
  serve [puerto]     Enciende la API HTTP (por defecto: 7447)
  serve --session-owned
                     Servidor HTTP privado y temporal; necesita YIZ_BRAIN_TOKEN y termina con
                     el programa que lo abrió
  run [-d] [-p PORT] Enciende el servicio; con -d queda en segundo plano y muestra su pid y su puerto
  ps                 Dice si el servicio está encendido
  stop               Apaga el servicio
  logs [-f]          Muestra el registro del servicio; -f lo sigue (Ctrl+C para salir)
  restart [-p PORT]  Reinicia el servicio en segundo plano

PARA OTROS PROGRAMAS
  graph              Escribe en JSON las memorias y sus enlaces, sin cambiar nada
  antigravity-waiting <db>...
                     Dice qué conversaciones de Antigravity te esperan, sin leer lo que dicen;
                     lo usa el panel de yiz-ai
  code-map <carpeta> Escribe en JSON los archivos, las funciones y las conexiones que hay en el
                     índice de CodeGraph, sin cambiarlo; lo usa yiz-ai diagrama codigo
  hook resolve-hook-project
                     Dice de qué proyecto es una carpeta, sin escribir nada

  version            Muestra la versión
  help               Muestra esta ayuda

VARIABLES DE ENTORNO
  YIZ_BRAIN_DATA_DIR    Carpeta de datos (por defecto: ~/.yiz-brain)
  YIZ_BRAIN_PORT        Puerto del servidor HTTP (por defecto: 7447)
  YIZ_BRAIN_PROJECT     Proyecto por defecto. Primero vale el que se indica en cada consulta o en
                        yiz-brain save --project; luego yiz-brain mcp --project; después esta
                        variable, y al final el de la carpeta actual.
  YIZ_BRAIN_HTTP_TOKEN  Clave opcional del servidor HTTP local. Con ella, estas rutas piden
                        Authorization: Bearer <token>:
                          DELETE /sessions/{id}, DELETE /observations/{id}, DELETE /prompts/{id},
                          GET /export, POST /import
                        POST /projects/rescue-ownership y su nombre anterior, POST /projects/migrate,
                        siempre la piden; sin una clave configurada responden 503. Se lee en cada
                        consulta, así que no hace falta reiniciar. Sin ella, las demás rutas quedan abiertas.
  YIZ_BRAIN_TIMEZONE    Zona horaria de las fechas en pantalla, por ejemplo America/Mexico_City.
                        Si falta o no es válida, se usa la de tu equipo.
  YIZ_BRAIN_URL         Dirección de un servidor en otro lugar, también por un túnel SSH. Con ella, los
                        avisos de Claude y Codex revisan el proyecto en tu equipo; sin ella, lo hace
                        el servidor local. Los permisos del servidor siguen mandando.
  YIZ_BRAIN_HOOK_SESSION_CONFIRMATION_TIMEOUT
                        Tiempo máximo del aviso PreToolUse de Claude y Codex (por defecto: 4s).
                        Acepta valores como 8s o 500ms; si no es válido, se usan 4s. Si lo aumentas,
                        aumenta también el límite del aviso en tu asistente. No cambia la captura de
                        mensajes de Codex ni omite la confirmación de la sesión.
  YIZ_BRAIN_AGENT_CLI   Modelo que usa conflicts scan --semantic (claude u opencode)

CONFIGURACIÓN MCP (para la de tu asistente)
  {
    "mcp": {
      "yiz-brain": {
        "type": "stdio",
        "command": "yiz-brain",
        "args": ["mcp", "--tools=agent"]
      }
    }
  }
`, version, len(mcp.ProfileAgent), len(mcp.ProfileAdmin), len(mcp.ResolveTools("agent,admin")))
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "yiz-brain: %s\n", err)
	exitFunc(1)
}

// resolveHomeFallback tries platform-specific environment variables to find
// a home directory when os.UserHomeDir() fails. This commonly happens on
// Windows when yiz-brain is launched as an MCP subprocess without full env
// propagation.
func resolveHomeFallback() string {
	// Windows: try common env vars that might be set even when
	// %USERPROFILE% is missing.
	for _, env := range []string{"USERPROFILE", "HOME", "LOCALAPPDATA"} {
		if v := os.Getenv(env); v != "" {
			if env == "LOCALAPPDATA" {
				// LOCALAPPDATA is C:\Users\<user>\AppData\Local — go up two levels.
				parent := filepath.Dir(filepath.Dir(v))
				if parent != "." && parent != v {
					return parent
				}
			}
			return v
		}
	}

	// Unix: $HOME should always work, but try passwd-style fallback.
	if v := os.Getenv("HOME"); v != "" {
		return v
	}

	return ""
}

// migrateOrphanedDB checks for yiz-brain databases that ended up in wrong
// locations (e.g. drive root on Windows when UserHomeDir failed silently)
// and moves them to the correct location if the correct location has no DB.
func migrateOrphanedDB(correctDir string) {
	correctDB := filepath.Join(correctDir, "yiz-brain.db")

	// If the correct DB already exists, nothing to migrate.
	if _, err := os.Stat(correctDB); err == nil {
		return
	}

	// Known wrong locations: relative ".yiz-brain" resolved from common roots.
	// On Windows this typically ends up at C:\.yiz-brain or D:\.yiz-brain.
	candidates := []string{
		filepath.Join(string(filepath.Separator), ".yiz-brain", "yiz-brain.db"),
	}

	// On Windows, check all drive letter roots.
	if filepath.Separator == '\\' {
		for _, drive := range "CDEFGHIJ" {
			candidates = append(candidates,
				filepath.Join(string(drive)+":\\", ".yiz-brain", "yiz-brain.db"),
			)
		}
	}

	for _, candidate := range candidates {
		if candidate == correctDB {
			continue
		}
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() {
			continue
		}

		// Found an orphaned DB — migrate it.
		log.Printf("[yiz-brain] encontré una base de datos en %s y la paso a %s", candidate, correctDB)

		if err := os.MkdirAll(correctDir, 0755); err != nil {
			log.Printf("[yiz-brain] no se pudo pasar (al crear la carpeta): %v", err)
			return
		}

		// Move DB and WAL/SHM files if they exist.
		for _, suffix := range []string{"", "-wal", "-shm"} {
			src := candidate + suffix
			dst := correctDB + suffix
			if _, statErr := os.Stat(src); statErr != nil {
				continue
			}
			if renameErr := os.Rename(src, dst); renameErr != nil {
				log.Printf("[yiz-brain] no se pudo pasar (al mover %s): %v", filepath.Base(src), renameErr)
				return
			}
		}

		// Clean up empty orphaned directory.
		orphanDir := filepath.Dir(candidate)
		entries, _ := os.ReadDir(orphanDir)
		if len(entries) == 0 {
			os.Remove(orphanDir)
		}

		log.Printf("[yiz-brain] listo: memorias recuperadas")
		return
	}
}

func truncate(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + "..."
}

// validateSyncPromptPrivacy is a read-only preflight shared by main and cmdSync.
// Leave help and existing project-parse errors to their established handlers.
func validateSyncPromptPrivacy(args []string) error {
	includePrompts, incompatible := false, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h", "help":
			return nil
		case "--project":
			if _, err := requiredProjectValue(args, i); err != nil {
				return nil
			}
			i++ // A project value is not a mode or help flag.
		case "--include-prompts":
			includePrompts = true
		case "--import", "--status":
			incompatible = true
		}
	}
	if includePrompts && incompatible {
		return fmt.Errorf("--include-prompts solo sirve al exportar; no se puede usar con --import ni con --status")
	}
	return nil
}

func cmdSync(cfg store.Config) {
	if err := validateSyncPromptPrivacy(os.Args[2:]); err != nil {
		fatal(err)
		return
	}
	// Parse flags
	doImport := false
	doStatus := false
	doAll := false
	includePrompts := false
	project := ""
	projectProvided := false
	for i := 2; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--help", "-h", "help":
			printSyncUsage()
			return
		case "--import":
			doImport = true
		case "--status":
			doStatus = true
		case "--all":
			doAll = true
		case "--include-prompts":
			includePrompts = true
		case "--project":
			value, err := requiredProjectValue(os.Args, i)
			if err != nil {
				fatal(err)
				return
			}
			project, projectProvided = value, true
			i++
		default:
			if strings.HasPrefix(os.Args[i], "--project=") {
				project = strings.TrimPrefix(os.Args[i], "--project=")
				if strings.TrimSpace(project) == "" {
					fatal(fmt.Errorf("--project necesita el nombre de un proyecto"))
					return
				}
				projectProvided = true
			}
		}
	}
	if doAll && projectProvided {
		fatal(fmt.Errorf("--all y --project no se pueden usar juntos"))
		return
	}

	syncDir := ".yiz-brain"

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
	}
	defer s.Close()
	// Sync is project-scoped unless --all is explicit. Route its omitted project
	// through the same process-override-before-cwd resolver as other CLI paths.
	if !doAll {
		resolved, resolveErr := resolveCLIProject(s, project, false)
		if resolveErr != nil {
			fatal(resolveErr)
			return
		}
		project = resolved
	}
	sy := yizBrainsync.NewLocalWithProject(s, syncDir, project)

	if doStatus {
		local, remote, pending, err := syncStatus(sy)
		if err != nil {
			fatal(err)
		}
		fmt.Printf("Sincronización:\n")
		fmt.Printf("  Partes en tu equipo: %d\n", local)
		fmt.Printf("  Partes compartidas:  %d\n", remote)
		fmt.Printf("  Por importar:        %d\n", pending)
		return
	}

	if doImport {
		result, err := syncImport(sy)
		if err != nil {
			fatal(err)
		}

		if result.ChunksImported == 0 {
			fmt.Println("No hay nada nuevo que importar.")
			if result.ChunksSkipped > 0 {
				fmt.Printf("  (partes que ya estaban importadas: %d)\n", result.ChunksSkipped)
			}
			printImportRelationCounts(result)
			return
		}

		fmt.Printf("Partes nuevas importadas de .yiz-brain/: %d\n", result.ChunksImported)
		fmt.Printf("  Sesiones:  %d\n", result.SessionsImported)
		fmt.Printf("  Memorias:  %d\n", result.ObservationsImported)
		fmt.Printf("  Mensajes:  %d\n", result.PromptsImported)
		if result.ChunksSkipped > 0 {
			fmt.Printf("  Omitidas:  %d (ya importadas)\n", result.ChunksSkipped)
		}
		printImportRelationCounts(result)
		return
	}

	// Export: DB → new chunk
	username := yizBrainsync.GetUsername()
	if doAll {
		fmt.Println("Exportando las memorias de todos los proyectos...")
	} else {
		fmt.Printf("Exportando las memorias de %q...\n", project)
	}
	if !includePrompts {
		fmt.Println("No se incluyen tus mensajes; si quieres compartirlos, usa --include-prompts.")
	}
	var result *yizBrainsync.SyncResult
	if includePrompts {
		result, err = syncExportWithPrompts(sy, username, project)
	} else {
		result, err = syncExport(sy, username, project)
	}
	if err != nil {
		fatal(err)
	}

	if result.IsEmpty {
		if doAll {
			fmt.Println("No hay nada nuevo: todas las memorias ya están exportadas.")
		} else {
			fmt.Printf("No hay nada nuevo de %q: todas sus memorias ya están exportadas.\n", project)
		}
		return
	}

	if result.ChunksExported > 1 {
		fmt.Printf("Partes creadas: %d (la última, %s)\n", result.ChunksExported, result.ChunkID)
	} else {
		fmt.Printf("Parte creada: %s\n", result.ChunkID)
	}
	fmt.Printf("  Sesiones:  %d\n", result.SessionsExported)
	fmt.Printf("  Memorias:  %d\n", result.ObservationsExported)
	fmt.Printf("  Mensajes:  %d\n", result.PromptsExported)
	if result.MutationsExported > 0 {
		fmt.Printf("  Cambios:   %d\n", result.MutationsExported)
	}
	fmt.Println()
	fmt.Println("Aviso: las sesiones, las memorias y los mensajes incluidos pueden tener información delicada.")
	fmt.Println("Revisa .yiz-brain/ antes de compartirla: lo que entra a un commit puede quedarse para siempre en el historial de Git.")
	fmt.Println("Quitar los mensajes después no borra las partes ya creadas ni el historial.")
	fmt.Println("Para agregarla a Git:")
	fmt.Printf("  git add .yiz-brain/ && git commit -m \"sync yiz-brain memories\"\n")
}

func printSyncUsage() {
	fmt.Println("uso: yiz-brain sync [--import | --status] [--all] [--include-prompts] [--project PROJECT]")
	fmt.Println("Exporta las memorias de un proyecto a .yiz-brain/. Tus mensajes no se incluyen, tampoco con --all.")
	fmt.Println("--include-prompts sí los incluye al exportar; no se puede usar con --import ni con --status.")
}
