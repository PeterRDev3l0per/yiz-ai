package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/llm"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

// cmdConflicts is the top-level dispatcher for `yiz-brain conflicts <subcommand>`.
// Switch on os.Args[2] → delegate to sub-command function.
func cmdConflicts(cfg store.Config) {
	if len(os.Args) < 3 {
		printConflictsUsage()
		exitFunc(1)
		return
	}
	switch os.Args[2] {
	case "list":
		cmdConflictsList(cfg)
	case "show":
		cmdConflictsShow(cfg)
	case "stats":
		cmdConflictsStats(cfg)
	case "scan":
		cmdConflictsScan(cfg)
	case "deferred":
		cmdConflictsDeferred(cfg)
	case "prune":
		cmdConflictsPrune(cfg)
	default:
		fmt.Fprintf(os.Stderr, "comando de conflicts desconocido: %s\n", os.Args[2])
		printConflictsUsage()
		exitFunc(1)
	}
}

func printConflictsUsage() {
	fmt.Fprintln(os.Stderr, "uso: yiz-brain conflicts <comando> [opciones]")
	fmt.Fprintln(os.Stderr, "comandos: list, show, stats, scan, deferred, prune")
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "  list       [--project P|--all]  [--status S]  [--since RFC3339]  [--limit N]")
	fmt.Fprintln(os.Stderr, "  show       <relation_id>")
	fmt.Fprintln(os.Stderr, "  stats      [--project P|--all]")
	fmt.Fprintln(os.Stderr, "             list y stats omiten los pares pendientes entre proyectos distintos; show conserva la evidencia.")
	fmt.Fprintln(os.Stderr, "  scan       [--project P|--all]  [--since RFC3339]  [--limit N]  [--cursor ID]  [--dry-run]  [--apply]  [--max-insert N]")
	fmt.Fprintln(os.Stderr, "             [--semantic]  [--concurrency N]  [--timeout-per-call SECONDS]")
	fmt.Fprintln(os.Stderr, "             [--max-semantic N]  [--yes]")
	fmt.Fprintln(os.Stderr, "  deferred   [--status S]  [--limit N]  [--inspect SYNC_ID]  [--replay]")
	fmt.Fprintln(os.Stderr, "  prune      [--max-age-days N]  [--max-per-scope N]  [--dry-run]  [--apply]")
	fmt.Fprintln(os.Stderr, "             No acepta opciones desconocidas; separa cada valor con un espacio.")
	fmt.Fprintln(os.Stderr, "             Conserva las relaciones que todavía se podrían recuperar.")
}

func resolveConflictsProject(s *store.Store, explicit string, all bool) string {
	project, err := resolveCLIProjectScope(s, explicit, all, true)
	if err != nil {
		fatal(err)
		return ""
	}
	return project
}

// ─── list ─────────────────────────────────────────────────────────────────────

func cmdConflictsList(cfg store.Config) {
	args := os.Args[3:]

	var projectFlag, statusFlag, sinceFlag string
	allProjects := false
	limit := 50

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--project":
			if i+1 < len(args) {
				projectFlag = args[i+1]
				i++
			}
		case "--all":
			allProjects = true
		case "--status":
			if i+1 < len(args) {
				statusFlag = args[i+1]
				i++
			}
		case "--since":
			if i+1 < len(args) {
				sinceFlag = args[i+1]
				i++
			}
		case "--limit":
			if i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					limit = n
				}
				i++
			}
		}
	}

	var sinceTime time.Time
	if sinceFlag != "" {
		t, err := time.Parse(time.RFC3339, sinceFlag)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: --since debe tener el formato RFC3339: %v\n", err)
			exitFunc(1)
			return
		}
		sinceTime = t
	}

	if limit > 500 {
		fmt.Fprintln(os.Stderr, "error: --limit no puede pasar de 500")
		exitFunc(1)
		return
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
		return
	}
	defer s.Close()
	proj := resolveConflictsProject(s, projectFlag, allProjects)

	opts := store.ListRelationsOptions{
		Project:            proj,
		Status:             statusFlag,
		SinceTime:          sinceTime,
		Limit:              limit,
		ExcludeNotConflict: true,
		ActionableOnly:     true,
	}

	items, err := s.ListRelations(opts)
	if err != nil {
		fatal(err)
		return
	}

	total, err := s.CountRelations(opts)
	if err != nil {
		fatal(err)
		return
	}

	fmt.Printf("Conflictos entre memorias (proyecto: %s)\n", proj)
	fmt.Printf("  Total:     %d\n", total)
	fmt.Printf("  Se muestran: %d\n", len(items))
	if len(items) == 0 {
		fmt.Println("  No hay relaciones.")
		return
	}
	fmt.Println()
	for _, item := range items {
		fmt.Printf("  id:             %d\n", item.ID)
		fmt.Printf("  sync_id:        %s\n", item.SyncID)
		fmt.Printf("  relation:       %s\n", item.Relation)
		fmt.Printf("  judgment_status: %s\n", item.JudgmentStatus)
		fmt.Printf("  source:         %s — %s\n", item.SourceID, truncate(item.SourceTitle, 60))
		fmt.Printf("  target:         %s — %s\n", item.TargetID, truncate(item.TargetTitle, 60))
		fmt.Printf("  created_at:     %s\n", item.CreatedAt)
		fmt.Println()
	}
}

// ─── show ─────────────────────────────────────────────────────────────────────

func cmdConflictsShow(cfg store.Config) {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "uso: yiz-brain conflicts show <id_relación>")
		exitFunc(1)
		return
	}

	idStr := strings.TrimSpace(os.Args[3])
	relID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: el id de la relación debe ser un número: %v\n", err)
		exitFunc(1)
		return
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
		return
	}
	defer s.Close()

	// Scan via ListRelations (no filter, no limit) and find by integer ID.
	// Phase 4 hook: add GetRelationByID to store for O(log N) lookup.
	items, err := s.ListRelations(store.ListRelationsOptions{Limit: 0})
	if err != nil {
		fatal(err)
		return
	}

	var found *store.RelationListItem
	for i := range items {
		if items[i].ID == relID {
			found = &items[i]
			break
		}
	}

	if found == nil {
		fmt.Fprintf(os.Stderr, "error: no existe la relación %d\n", relID)
		exitFunc(1)
		return
	}

	fmt.Printf("Detalle del conflicto\n")
	fmt.Printf("  relation_id:     %d\n", found.ID)
	fmt.Printf("  sync_id:         %s\n", found.SyncID)
	fmt.Printf("  relation:        %s\n", found.Relation)
	fmt.Printf("  judgment_status: %s\n", found.JudgmentStatus)
	fmt.Printf("  created_at:      %s\n", found.CreatedAt)
	fmt.Printf("  updated_at:      %s\n", found.UpdatedAt)
	fmt.Println()
	fmt.Printf("  source_id:       %s\n", found.SourceID)
	fmt.Printf("  source_title:    %s\n", found.SourceTitle)
	fmt.Println()
	fmt.Printf("  target_id:       %s\n", found.TargetID)
	fmt.Printf("  target_title:    %s\n", found.TargetTitle)
}

// ─── stats ────────────────────────────────────────────────────────────────────

func cmdConflictsStats(cfg store.Config) {
	args := os.Args[3:]

	var projectFlag string
	allProjects := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--project":
			if i+1 < len(args) {
				projectFlag = args[i+1]
				i++
			}
		case "--all":
			allProjects = true
		}
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
		return
	}
	defer s.Close()
	proj := resolveConflictsProject(s, projectFlag, allProjects)

	stats, err := s.GetActionableRelationStats(proj)
	if err != nil {
		fatal(err)
		return
	}

	fmt.Printf("Resumen de conflictos (proyecto: %s)\n", proj)
	fmt.Println()

	if len(stats.ByJudgmentStatus) == 0 {
		fmt.Println("  No hay relaciones.")
	} else {
		fmt.Println("  Por judgment_status:")
		// Print in a stable order: pending, accepted, rejected, orphaned, then
		// others. Orphaned gets an explicit label so the audited disposition is
		// visible deterministically when > 0.
		for _, status := range []string{"pending", "accepted", "rejected", "orphaned"} {
			if n, ok := stats.ByJudgmentStatus[status]; ok {
				fmt.Printf("    %-12s %d\n", status+":", n)
			}
		}
		for status, n := range stats.ByJudgmentStatus {
			if status != "pending" && status != "accepted" && status != "rejected" && status != "orphaned" {
				fmt.Printf("    %-12s %d\n", status+":", n)
			}
		}
	}

	if len(stats.ByRelation) > 0 {
		fmt.Println()
		fmt.Println("  Por tipo de relación:")
		for rel, n := range stats.ByRelation {
			fmt.Printf("    %-20s %d\n", rel+":", n)
		}
	}

	fmt.Println()
	fmt.Printf("  En espera:   %d\n", stats.DeferredCount)
	fmt.Printf("  Descartadas: %d\n", stats.DeadCount)
}

// ─── scan ─────────────────────────────────────────────────────────────────────

func cmdConflictsScan(cfg store.Config) {
	args := os.Args[3:]

	var projectFlag, sinceFlag string
	allProjects := false
	dryRunFlag := false // Tracks explicit --dry-run; apply=false preserves the default.
	apply := false
	maxInsert := 100
	limit := 0
	var cursor int64

	// Phase 4 semantic flags (parsed here; wired into ScanOptions below).
	semantic := false
	concurrency := 5
	timeoutPerCall := 60
	yesFlag := false
	maxSemantic := 100

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--project":
			if i+1 < len(args) {
				projectFlag = args[i+1]
				i++
			}
		case "--all":
			allProjects = true
		case "--since":
			if i+1 < len(args) {
				sinceFlag = args[i+1]
				i++
			}
		case "--dry-run":
			dryRunFlag = true
		case "--apply":
			apply = true
		case "--max-insert":
			if i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					maxInsert = n
				}
				i++
			}
		case "--limit":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "error: --limit necesita un valor")
				exitFunc(1)
				return
			}
			value, err := strconv.Atoi(args[i+1])
			if err != nil || value < 1 || value > store.DefaultScanLimit {
				fmt.Fprintf(os.Stderr, "error: --limit debe estar entre 1 y %d\n", store.DefaultScanLimit)
				exitFunc(1)
				return
			}
			limit = value
			i++
		case "--cursor":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "error: --cursor necesita un valor")
				exitFunc(1)
				return
			}
			value, err := strconv.ParseInt(args[i+1], 10, 64)
			if err != nil || value < 0 {
				fmt.Fprintln(os.Stderr, "error: --cursor debe ser el número de una memoria")
				exitFunc(1)
				return
			}
			cursor = value
			i++
		case "--semantic":
			semantic = true
		case "--concurrency":
			if i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					concurrency = n
				}
				i++
			}
		case "--timeout-per-call":
			if i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					timeoutPerCall = n
				}
				i++
			}
		case "--yes":
			yesFlag = true
		case "--max-semantic":
			if i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					maxSemantic = n
				}
				i++
			}
		}
	}

	// Explicit mutex enforcement
	if dryRunFlag && apply {
		fmt.Fprintln(os.Stderr, "error: --dry-run y --apply no se pueden usar juntos")
		exitFunc(1)
		return
	}

	// Concurrency range validation (1–20).
	if concurrency < 1 || concurrency > 20 {
		fmt.Fprintf(os.Stderr, "error: --concurrency debe estar entre 1 y 20, no %d\n", concurrency)
		exitFunc(1)
		return
	}

	var sinceTime time.Time
	if sinceFlag != "" {
		t, err := time.Parse(time.RFC3339, sinceFlag)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: --since debe tener el formato RFC3339: %v\n", err)
			exitFunc(1)
			return
		}
		sinceTime = t
	}
	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
		return
	}
	defer s.Close()
	proj := resolveConflictsProject(s, projectFlag, allProjects)

	opts := store.ScanOptions{
		Project:   proj,
		Since:     sinceTime,
		Limit:     limit,
		Cursor:    cursor,
		Apply:     apply,
		MaxInsert: maxInsert,
	}

	// Wire semantic runner when --semantic is set.
	if semantic {
		runner, err := resolveAgentRunner()
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			exitFunc(1)
			return
		}

		// Cost estimate and confirmation prompt (skipped on --yes).
		if !yesFlag {
			inToks, outToks := llm.EstimateScanCost(maxSemantic)
			fmt.Printf("La revisión semántica hará hasta %d consultas al modelo (~%d tokens de entrada y ~%d de salida).\n",
				maxSemantic, inToks, outToks)
			fmt.Println("Si usas una suscripción, cuenta para tu límite.")
			fmt.Print("¿Continuar? [s/N] ")
			var answer string
			fmt.Scanln(&answer) //nolint:errcheck
			if answer = normalizeAnswer(answer); answer != "s" && answer != "y" && answer != "yes" {
				fmt.Println("Cancelado.")
				return
			}
		}

		buildPrompt := func(a, b store.ObservationSnippet) string {
			return llm.BuildPrompt(
				llm.ObservationSnippet{ID: a.SyncID, Title: a.Title, Type: a.Type, Content: a.Content},
				llm.ObservationSnippet{ID: b.SyncID, Title: b.Title, Type: b.Type, Content: b.Content},
			)
		}

		opts.Semantic = true
		opts.Concurrency = concurrency
		opts.TimeoutPerCall = time.Duration(timeoutPerCall) * time.Second
		opts.MaxSemantic = maxSemantic
		opts.Runner = runner
		opts.BuildPrompt = buildPrompt
	}

	var result store.ScanResult
	if allProjects {
		result, err = s.ScanAllProjects(opts)
	} else {
		result, err = s.ScanProject(opts)
	}
	if err != nil {
		fatal(err)
		return
	}

	fmt.Printf("Búsqueda de conflictos (proyecto: %s)\n", proj)
	fmt.Printf("  inspected:        %d\n", result.Inspected)
	fmt.Printf("  ranked_queries:   %d\n", result.RankedQueries)
	fmt.Printf("  candidates_found: %d\n", result.CandidatesFound)
	fmt.Printf("  already_related:  %d\n", result.AlreadyRelated)
	fmt.Printf("  inserted:         %d\n", result.RelationsInserted)
	fmt.Printf("  dry_run:          %v\n", result.DryRun)
	if result.NextCursor != nil {
		fmt.Printf("  next_cursor:      %d\n", *result.NextCursor)
	}
	if semantic {
		fmt.Printf("  semantic_judged:  %d\n", result.SemanticJudged)
		fmt.Printf("  semantic_skipped: %d\n", result.SemanticSkipped)
		fmt.Printf("  semantic_errors:  %d\n", result.SemanticErrors)
	}

	if result.Capped {
		if semantic {
			fmt.Printf("AVISO: se llegó al límite de max-semantic (%d) y esta página quedó a medias; repite con --cursor %d y un límite mayor.\n", maxSemantic, cursor)
		} else {
			fmt.Printf("AVISO: se llegó al límite de max-insert (%d) y esta página quedó a medias; repite con --cursor %d y un límite mayor.\n", maxInsert, cursor)
		}
	}
}

// ─── deferred ─────────────────────────────────────────────────────────────────

func cmdConflictsDeferred(cfg store.Config) {
	args := os.Args[3:]

	var statusFlag, inspectFlag string
	replay := false
	limit := 50

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--status":
			if i+1 < len(args) {
				statusFlag = args[i+1]
				i++
			}
		case "--limit":
			if i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					limit = n
				}
				i++
			}
		case "--inspect":
			if i+1 < len(args) {
				inspectFlag = args[i+1]
				i++
			}
		case "--replay":
			replay = true
		}
	}

	// Mutex: --inspect and --replay cannot be combined.
	if inspectFlag != "" && replay {
		fmt.Fprintln(os.Stderr, "error: --inspect y --replay no se pueden usar juntos")
		exitFunc(1)
		return
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
		return
	}
	defer s.Close()

	if replay {
		result, err := s.ReplayDeferred()
		if err != nil {
			fatal(err)
			return
		}
		fmt.Printf("Reintento de lo que estaba en espera\n")
		fmt.Printf("  retried:   %d\n", result.Retried)
		fmt.Printf("  succeeded: %d\n", result.Succeeded)
		fmt.Printf("  failed:    %d\n", result.Failed)
		fmt.Printf("  dead:      %d\n", result.Dead)
		return
	}

	if inspectFlag != "" {
		row, err := s.GetDeferred(inspectFlag)
		if err != nil {
			// GetDeferred wraps sql.ErrNoRows with a "not found" message.
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			exitFunc(1)
			return
		}
		fmt.Printf("Registro en espera\n")
		fmt.Printf("  sync_id:          %s\n", row.SyncID)
		fmt.Printf("  entity:           %s\n", row.Entity)
		// A quarantined row is keyed on the discarded mutation's own material, so
		// its key does not name the mutation. Print what the mutation carried.
		fmt.Printf("  entity_key:       %s\n", row.EntityKey)
		fmt.Printf("  op:               %s\n", row.Op)
		fmt.Printf("  apply_status:     %s\n", row.ApplyStatus)
		fmt.Printf("  retry_count:      %d\n", row.RetryCount)
		fmt.Printf("  payload_valid:    %v\n", row.PayloadValid)
		if row.PayloadValid {
			fmt.Printf("  payload:          %v\n", row.Payload)
		} else {
			fmt.Printf("  payload_raw:      %s\n", row.PayloadRaw)
		}
		if row.LastError != nil {
			fmt.Printf("  last_error:       %s\n", *row.LastError)
		}
		fmt.Printf("  first_seen_at:    %s\n", row.FirstSeenAt)
		return
	}

	// Default: list deferred rows.
	opts := store.ListDeferredOptions{
		Status: statusFlag,
		Limit:  limit,
	}
	rows, err := s.ListDeferred(opts)
	if err != nil {
		fatal(err)
		return
	}

	fmt.Printf("Registros en espera\n")
	fmt.Printf("  Se muestran: %d\n", len(rows))
	if len(rows) == 0 {
		fmt.Println("  No hay nada en espera.")
		return
	}
	fmt.Println()
	for _, row := range rows {
		fmt.Printf("  sync_id:      %s\n", row.SyncID)
		fmt.Printf("  entity_key:   %s\n", row.EntityKey)
		fmt.Printf("  apply_status: %s\n", row.ApplyStatus)
		fmt.Printf("  retry_count:  %d\n", row.RetryCount)
		fmt.Printf("  first_seen_at: %s\n", row.FirstSeenAt)
		fmt.Println()
	}
}

// ─── prune ────────────────────────────────────────────────────────────────────

// cmdConflictsPrune bounds dead sync_apply_deferred rows (issue #849). It is a
// dry run unless --apply is given, and every flag is validated before the store
// is opened so a rejected invocation never touches data.
func cmdConflictsPrune(cfg store.Config) {
	args := os.Args[3:]

	maxAgeDays := store.DefaultDeadRowMaxAgeDays
	maxPerScope := store.DefaultDeadRowMaxPerScope
	dryRunFlag := false
	apply := false
	invalid := ""

	positiveInt := func(i int) (int, bool) {
		if i+1 >= len(args) {
			return 0, false
		}
		n, err := strconv.Atoi(args[i+1])
		return n, err == nil && n > 0
	}

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--max-age-days":
			n, ok := positiveInt(i)
			if !ok && invalid == "" {
				invalid = "--max-age-days"
			}
			maxAgeDays = n
			i++
		case "--max-per-scope":
			n, ok := positiveInt(i)
			if !ok && invalid == "" {
				invalid = "--max-per-scope"
			}
			maxPerScope = n
			i++
		case "--dry-run":
			dryRunFlag = true
		case "--apply":
			apply = true
		default:
			fmt.Fprintf(os.Stderr, "error: opción de prune desconocida: %s\n", args[i])
			exitFunc(1)
			return
		}
	}

	if invalid != "" {
		fmt.Fprintf(os.Stderr, "error: %s debe ser un número mayor que cero\n", invalid)
		exitFunc(1)
		return
	}
	if dryRunFlag && apply {
		fmt.Fprintln(os.Stderr, "error: --dry-run y --apply no se pueden usar juntos")
		exitFunc(1)
		return
	}

	s, err := storeNew(cfg)
	if err != nil {
		fatal(err)
		return
	}
	defer func() { _ = s.Close() }()

	result, err := s.PruneDeadRows(store.PruneDeadRowsOptions{
		MaxAgeDays:  maxAgeDays,
		MaxPerScope: maxPerScope,
		Apply:       apply,
	})
	if err != nil {
		fatal(err)
		return
	}

	if apply {
		fmt.Printf("Limpieza de registros descartados (aplicada)\n")
	} else {
		fmt.Printf("Limpieza de registros descartados (simulación)\n")
	}
	fmt.Printf("  max_age_days:  %d\n", maxAgeDays)
	fmt.Printf("  max_per_scope: %d\n", maxPerScope)
	if apply {
		fmt.Printf("  evicted:       %d\n", result.Total)
	} else {
		fmt.Printf("  would_evict:   %d\n", result.Total)
	}
	if result.Total == 0 {
		fmt.Println("  No hay nada que quitar.")
		return
	}

	orNone := func(v string) string {
		if v == "" {
			return "(none)"
		}
		return v
	}
	fmt.Println()
	fmt.Println("  Por alcance:")
	for _, scope := range result.Scopes {
		fmt.Printf("    target=%s project=%s by_age=%d by_cap=%d\n", orNone(scope.TargetKey), orNone(scope.Project), scope.ByAge, scope.ByCap)
	}
	fmt.Println()
	fmt.Println("  Por motivo:")
	for _, reason := range result.Reasons {
		fmt.Printf("    entity=%s reason_code=%s age=%s count=%d\n", orNone(reason.Entity), orNone(reason.ReasonCode), reason.AgeBucket, reason.Count)
	}
	if !apply {
		fmt.Println()
		fmt.Println("Simulación: no se borró nada. Repite con --apply para borrarlos.")
	}
}
