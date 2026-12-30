// Package sync implements git-friendly memory synchronization for yiz-brain.
//
// Instead of a single large JSON file, memories are stored as compressed
// JSONL chunks with a manifest index. This design:
//
//   - Avoids git merge conflicts (each sync creates a NEW chunk, never modifies old ones)
//   - Keeps files small (each chunk is gzipped JSONL)
//   - Tracks what's been imported via chunk IDs (no duplicates)
//   - Works for teams (multiple devs create independent chunks)
//
// Directory structure:
//
//	.yiz-brain/
//	├── manifest.json          ← index of all chunks (small, mergeable)
//	├── chunks/
//	│   ├── a3f8c1d2.jsonl.gz ← chunk 1 (compressed)
//	│   ├── b7d2e4f1.jsonl.gz ← chunk 2
//	│   └── ...
//	└── yiz-brain.db              ← local working DB (gitignored)
package sync

import (
	"bytes"
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/chunkcodec"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

var (
	jsonMarshalChunk    = json.Marshal
	jsonMarshalManifest = json.MarshalIndent
	osCreateFile        = os.Create
	gzipWriterFactory   = func(f *os.File) gzipWriter { return gzip.NewWriter(f) }
	osHostname          = os.Hostname
	storeGetSynced      = func(s *store.Store, targetKey string) (map[string]bool, error) {
		return s.GetSyncedChunksForTarget(targetKey)
	}
	storeExportData           = func(s *store.Store) (*store.ExportData, error) { return s.Export() }
	storeExportDataForProject = func(s *store.Store, project string) (*store.ExportData, error) { return s.ExportProject(project) }
	storeExportRelations      = func(s *store.Store, project string) ([]store.SyncMutation, error) {
		return s.ExportRelationMutations(project)
	}
	storeExportLocalDeleteTombstones = func(s *store.Store, project string) ([]store.SyncMutation, error) {
		return s.ExportLocalDeleteTombstones(project)
	}
	storeListMutationsAfterSeq = func(s *store.Store, targetKey string, afterSeq int64, limit int) ([]store.SyncMutation, error) {
		return s.ListPendingSyncMutationsAfterSeq(targetKey, afterSeq, limit)
	}
	storeAckMutationSeq = func(s *store.Store, targetKey string, seqs []int64) error {
		return s.AckSyncMutationSeqs(targetKey, seqs)
	}
	storeApplyPulledChunk = func(s *store.Store, targetKey, chunkID string, mutations []store.SyncMutation, cloud bool) error {
		return s.ApplyPulledChunkForDomain(targetKey, chunkID, mutations, cloud)
	}
	storeRecordSynced = func(s *store.Store, targetKey, chunkID string) error {
		return s.RecordSyncedChunkForTarget(targetKey, chunkID)
	}
)

type gzipWriter interface {
	Write(p []byte) (n int, err error)
	Close() error
}

// ─── Manifest ────────────────────────────────────────────────────────────────

// Manifest is the index file that lists all chunks.
// This is the only file git needs to diff/merge — it's small and append-only.
type Manifest struct {
	Version int          `json:"version"`
	Chunks  []ChunkEntry `json:"chunks"`
}

const ownershipModeManifestVersion = 2

// ChunkEntry describes a single chunk in the manifest.
type ChunkEntry struct {
	ID        string `json:"id"`         // SHA-256 hash prefix (8 chars) of content
	CreatedBy string `json:"created_by"` // Username or machine identifier
	CreatedAt string `json:"created_at"` // ISO timestamp
	Sessions  int    `json:"sessions"`   // Number of sessions in chunk
	Memories  int    `json:"memories"`   // Number of observations in chunk
	Prompts   int    `json:"prompts"`    // Number of prompts in chunk
}

// ChunkData is the content of a single chunk file (JSONL entries).
type ChunkData struct {
	Sessions     []store.Session      `json:"sessions"`
	Observations []store.Observation  `json:"observations"`
	Prompts      []store.Prompt       `json:"prompts"`
	Mutations    []store.SyncMutation `json:"mutations,omitempty"`
	// Git-only receipts; never populated by cloud export or legacy snapshots.
	ReviewClears []string `json:"review_clears,omitempty"`
}

// plain retains the decoder's original type name in JSON error messages.
type plain ChunkData

// UnmarshalJSON validates project-owned session directories before plain string
// decoding could turn JSON null into an apparently valid isolated directory.
func (c *ChunkData) UnmarshalJSON(raw []byte) error {
	var fields struct {
		Sessions []json.RawMessage `json:"sessions"`
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	for i, session := range fields.Sessions {
		var owner struct {
			Mode string `json:"ownership_mode"`
		}
		if err := json.Unmarshal(session, &owner); err != nil {
			return err
		}
		if owner.Mode == store.SessionOwnershipProjectOwned {
			if err := store.ValidateCloudSessionDirectory(session); err != nil {
				return fmt.Errorf("sessions[%d]: %w", i, err)
			}
		}
	}
	var decoded plain
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	*c = ChunkData(decoded)
	return nil
}

// DecodeHistoricalChunk reads a stored chunk and
// preserves the validation of all sections performed by ChunkData.UnmarshalJSON.
func DecodeHistoricalChunk(raw []byte) (ChunkData, error) {
	if !bytes.Contains(raw, []byte(store.SessionOwnershipProjectOwned)) && !bytes.Contains(raw, []byte(`\u`)) {
		// The raw session scan above has no additional validation without
		// project-owned sessions. Decode every typed section as usual.
		var chunk plain
		if err := json.Unmarshal(raw, &chunk); err == nil {
			return ChunkData(chunk), nil
		}
	}
	// The full decoder preserves directory validation and error precedence.
	var chunk ChunkData
	if err := json.Unmarshal(raw, &chunk); err != nil {
		return ChunkData{}, err
	}
	return chunk, nil
}

// SyncResult is returned after a sync operation.
type SyncResult struct {
	ChunkID              string `json:"chunk_id,omitempty"`
	ChunksExported       int    `json:"chunks_exported,omitempty"`
	SessionsExported     int    `json:"sessions_exported"`
	ObservationsExported int    `json:"observations_exported"`
	PromptsExported      int    `json:"prompts_exported"`
	MutationsExported    int    `json:"mutations_exported"`
	IsEmpty              bool   `json:"is_empty"` // true if nothing new to sync
}

// ImportResult is returned after importing chunks.
type ImportResult struct {
	ChunksImported       int `json:"chunks_imported"`
	ChunksSkipped        int `json:"chunks_skipped"` // Already imported
	SessionsImported     int `json:"sessions_imported"`
	ObservationsImported int `json:"observations_imported"`
	PromptsImported      int `json:"prompts_imported"`
	RelationsReplayed    int `json:"relations_replayed"`
	RelationsDeferred    int `json:"relations_deferred"`
	RelationsDead        int `json:"relations_dead"`
}

// ImportProgress is a point-in-time snapshot of an import. Percentage uses the
// pending chunk count captured before the import starts, so retries never count
// as completed work.
type ImportProgress struct {
	LocalChunks   int
	RemoteChunks  int
	PendingChunks int
	Percentage    int
}

// ─── Syncer ──────────────────────────────────────────────────────────────────

// Syncer handles exporting and importing memory chunks.
type Syncer struct {
	store     *store.Store
	syncDir   string    // Path to .yiz-brain/ in the project repo (kept for backward compat)
	transport Transport // Pluggable I/O backend (filesystem, remote, etc.)
	project   string
}

// New creates a Syncer with a FileTransport rooted at syncDir.
// This preserves the original constructor signature for backward compatibility.
func New(s *store.Store, syncDir string) *Syncer {
	return &Syncer{
		store:     s,
		syncDir:   syncDir,
		transport: NewFileTransport(syncDir),
	}
}

// NewLocal is an alias for New — creates a Syncer backed by the local filesystem.
// Preferred in call sites where the name makes the intent clearer.
func NewLocal(s *store.Store, syncDir string) *Syncer {
	return New(s, syncDir)
}

// NewLocalWithProject creates a filesystem Syncer whose deferred replay is
// limited to the supplied project. An empty project preserves all-project mode.
func NewLocalWithProject(s *store.Store, syncDir, project string) *Syncer {
	sy := New(s, syncDir)
	project, _ = store.NormalizeProject(project)
	sy.project = strings.TrimSpace(project)
	return sy
}

// NewWithTransport creates a Syncer with a custom Transport implementation.
func NewWithTransport(s *store.Store, transport Transport) *Syncer {
	return &Syncer{
		store:     s,
		transport: transport,
	}
}

// Export creates a new chunk with memories not yet in any chunk.
// It reads the manifest to know what's already exported, then creates
// a new chunk with only the new data.
func (sy *Syncer) Export(createdBy string, project string) (*SyncResult, error) {
	return sy.ExportWithOptions(createdBy, project, GitExportOptions{})
}

// GitExportOptions controls intentional prompt sharing in local Git chunks.
// It does not change standalone snapshots or cloud replication.
type GitExportOptions struct {
	IncludePrompts bool
}

// ExportWithOptions exports local Git data with an explicit sharing policy.
func (sy *Syncer) ExportWithOptions(createdBy string, project string, opts GitExportOptions) (*SyncResult, error) {
	project, _ = store.NormalizeProject(project)

	// Pre-flight: ensure the sync directory structure exists for filesystem transports.
	// This preserves the original error ordering where "create chunks dir" was the
	// first check in Export, before manifest reading.
	if sy.syncDir != "" {
		chunksDir := filepath.Join(sy.syncDir, "chunks")
		if err := os.MkdirAll(chunksDir, 0755); err != nil {
			return nil, fmt.Errorf("create chunks dir: %w", err)
		}
	}

	// Read current manifest (or create empty one)
	manifest, err := sy.readManifest()
	if err != nil {
		return nil, err
	}
	chunkTargetKey := sy.chunkTrackingTargetKey(project)

	// Get chunk IDs already recorded locally.
	locallySyncedChunks, err := storeGetSynced(sy.store, chunkTargetKey)
	if err != nil {
		return nil, fmt.Errorf("get synced chunks: %w", err)
	}
	projectOwned, err := sy.store.HasProjectOwnedSessionsForProject(project)
	if err != nil {
		return nil, fmt.Errorf("inspect session ownership modes: %w", err)
	}
	knownChunks := make(map[string]bool, len(locallySyncedChunks))
	for chunkID, ok := range locallySyncedChunks {
		if ok {
			knownChunks[chunkID] = true
		}
	}

	// Also consider chunks in the manifest as known
	for _, c := range manifest.Chunks {
		knownChunks[c.ID] = true
	}

	// Export data from DB (project-scoped in project syncs to avoid global dumps)
	var data *store.ExportData
	if strings.TrimSpace(project) != "" {
		data, err = storeExportDataForProject(sy.store, project)
	} else {
		data, err = storeExportData(sy.store)
	}
	if err != nil {
		return nil, fmt.Errorf("export data: %w", err)
	}
	if strings.TrimSpace(project) != "" {
		data = filterExportDataToProjectScope(data)
	}
	if projectOwned && manifest.Version < ownershipModeManifestVersion {
		manifest.Version = ownershipModeManifestVersion
		if err := sy.writeManifest(manifest); err != nil {
			return nil, fmt.Errorf("write manifest: %w", err)
		}
	}
	relationMutations, err := storeExportRelations(sy.store, project)
	if err != nil {
		return nil, fmt.Errorf("export relations: %w", err)
	}

	// Get the timestamp of the last chunk to filter "new" data
	lastChunkTime := sy.lastChunkTime(manifest)

	// Relations are filtered by chunk presence, not timestamp; see the
	// rationale on filterRelationMutationsForExport and issue #353.
	historicalPrompts := make(map[string]struct{})
	exportedRelations, exportedObservations, historicalObservations, exportedDeletes, err := sy.exportedChunkKeys(manifest, historicalPrompts)
	if err != nil {
		return nil, fmt.Errorf("scan exported relations: %w", err)
	}
	localDeletes, err := storeExportLocalDeleteTombstones(sy.store, project)
	if err != nil {
		return nil, fmt.Errorf("export local delete tombstones: %w", err)
	}
	reviewDates, exportedClears, observationUpdates, err := sy.exportedObservationState(manifest)
	if err != nil {
		return nil, err
	}
	// Store-owned events prove local clear intent even without cloud enrollment.
	events, err := sy.store.ExportReviewClearEvents()
	if err != nil {
		return nil, fmt.Errorf("export review clears: %w", err)
	}
	chunk, err := buildGitExportChunk(data, gitExportInputs{
		lastChunkTime:          lastChunkTime,
		includePrompts:         opts.IncludePrompts,
		historicalPrompts:      historicalPrompts,
		historicalObservations: historicalObservations,
		observationUpdates:     observationUpdates,
		reviewDates:            reviewDates,
		relationMutations:      relationMutations,
		exportedRelations:      exportedRelations,
		localDeletes:           localDeletes,
		exportedDeletes:        exportedDeletes,
		events:                 events,
		exportedClears:         exportedClears,
	})
	if err != nil {
		return nil, err
	}
	if err := filterRelationMutationsForEndpointAvailability(chunk, data, exportedObservations, strings.TrimSpace(project) != ""); err != nil {
		return nil, fmt.Errorf("filter relation endpoints: %w", err)
	}

	// Nothing new to export
	if len(chunk.Sessions) == 0 && len(chunk.Observations) == 0 && len(chunk.Prompts) == 0 && len(chunk.Mutations) == 0 {
		return &SyncResult{IsEmpty: true}, nil
	}

	// Serialize and compress the chunk
	chunkJSON, err := jsonMarshalChunk(chunk)
	if err != nil {
		return nil, fmt.Errorf("marshal chunk: %w", err)
	}

	// Generate chunk ID from content hash
	chunkID := chunkcodec.ChunkID(chunkJSON)

	// Tracking and manifest references do not prove the payload is available.
	// Restore only the current content-addressed chunk when its bytes are missing.
	payloadAvailable := false
	if knownChunks[chunkID] {
		_, payloadErr := sy.transport.ReadChunk(chunkID)
		if payloadErr != nil && !errors.Is(payloadErr, ErrChunkNotFound) {
			return nil, fmt.Errorf("read chunk %s: %w", chunkID, payloadErr)
		}
		payloadAvailable = payloadErr == nil
	}
	if payloadAvailable {
		if !locallySyncedChunks[chunkID] {
			if err := storeRecordSynced(sy.store, chunkTargetKey, chunkID); err != nil {
				return nil, fmt.Errorf("reconcile synced chunk %s: %w", chunkID, err)
			}
		}
		return &SyncResult{IsEmpty: true}, nil
	}

	// Build manifest entry
	entry := ChunkEntry{
		ID:        chunkID,
		CreatedBy: createdBy,
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Sessions:  len(chunk.Sessions),
		Memories:  len(chunk.Observations),
		Prompts:   len(chunk.Prompts),
	}

	// Retain existing metadata when restoring a referenced payload.
	inManifest := false
	for _, existing := range manifest.Chunks {
		if existing.ID == chunkID {
			entry = existing
			inManifest = true
			break
		}
	}

	// Write chunk via transport before acknowledging or reconciling tracking.
	if err := sy.transport.WriteChunk(chunkID, chunkJSON, entry); err != nil {
		return nil, fmt.Errorf("write chunk: %w", err)
	}

	// A restored payload already has a manifest entry; never duplicate it.
	if !inManifest {
		manifest.Chunks = append(manifest.Chunks, entry)
		if err := sy.writeManifest(manifest); err != nil {
			return nil, fmt.Errorf("write manifest: %w", err)
		}
	}

	// Record this chunk as synced in the local DB
	if err := storeRecordSynced(sy.store, chunkTargetKey, chunkID); err != nil {
		return nil, fmt.Errorf("record synced chunk: %w", err)
	}

	return &SyncResult{
		ChunkID:              chunkID,
		SessionsExported:     len(chunk.Sessions),
		ObservationsExported: len(chunk.Observations),
		PromptsExported:      len(chunk.Prompts),
		MutationsExported:    len(chunk.Mutations),
	}, nil
}

// Import reads the manifest and imports any chunks not yet in the local DB.
// Its behavior remains compatible with callers that do not need progress.
func (sy *Syncer) Import() (*ImportResult, error) {
	return sy.ImportWithProgress(nil)
}

// ImportWithProgress reads the manifest and imports any chunks not yet in the
// local DB, reporting an initial snapshot, successful committed chunks, and a
// final snapshot. A failed or deferred attempt does not advance progress.
func (sy *Syncer) ImportWithProgress(report func(ImportProgress)) (*ImportResult, error) {
	manifest, err := sy.readManifest()
	if err != nil {
		return nil, err
	}
	entries := manifest.Chunks

	if len(entries) == 0 {
		if report == nil {
			return sy.finalizeImport(&ImportResult{})
		}
		knownChunks, err := storeGetSynced(sy.store, sy.chunkTrackingTargetKey(""))
		if err != nil {
			return nil, fmt.Errorf("get synced chunks: %w", err)
		}
		snapshot := importProgressSnapshot(len(knownChunks), 0, 0, 0)
		report(snapshot)
		result, err := sy.finalizeImport(&ImportResult{})
		if err != nil {
			return nil, err
		}
		report(snapshot)
		return result, nil
	}

	// Get chunks we've already imported.
	knownChunks, err := storeGetSynced(sy.store, sy.chunkTrackingTargetKey(""))
	if err != nil {
		return nil, fmt.Errorf("get synced chunks: %w", err)
	}
	remainingPending, initialPending := 0, 0
	var afterCommit func()
	if report != nil {
		remainingPending = pendingChunkCount(entries, knownChunks)
		initialPending = remainingPending
		report(importProgressSnapshot(len(knownChunks), len(entries), remainingPending, initialPending))
		// The final committed chunk is reported by the final snapshot below, after
		// deferred relations have been finalized, rather than as a duplicate event.
		afterCommit = func() {
			remainingPending--
			if remainingPending > 0 {
				report(importProgressSnapshot(len(knownChunks), len(entries), remainingPending, initialPending))
			}
		}
	}

	result, err := sy.importEntriesDependencySafeWithProgress(entries, knownChunks, manifest.Version, afterCommit)
	if err != nil {
		return nil, err
	}
	result, err = sy.finalizeImport(result)
	if err != nil {
		return nil, err
	}
	if report != nil {
		report(importProgressSnapshot(len(knownChunks), len(entries), remainingPending, initialPending))
	}
	return result, nil
}

func pendingChunkCount(entries []ChunkEntry, knownChunks map[string]bool) int {
	pending := 0
	for _, entry := range entries {
		if !knownChunks[entry.ID] {
			pending++
		}
	}
	return pending
}

func importProgressSnapshot(local, remote, pending, initialPending int) ImportProgress {
	percentage := 100
	if initialPending > 0 {
		percentage = (initialPending - pending) * 100 / initialPending
	}
	return ImportProgress{
		LocalChunks:   local,
		RemoteChunks:  remote,
		PendingChunks: pending,
		Percentage:    percentage,
	}
}

// finalizeImport drives the bounded deferred-relation lifecycle after every
// successful import, including imports with no new chunks.
func (sy *Syncer) finalizeImport(result *ImportResult) (*ImportResult, error) {
	targetKey := sy.chunkTrackingTargetKey("")
	replay, err := sy.store.ReplayDeferredForScope(targetKey, sy.project)
	if err != nil {
		return nil, fmt.Errorf("replay deferred relations: %w", err)
	}
	result.RelationsReplayed = replay.Succeeded
	result.RelationsDeferred, result.RelationsDead, err = sy.store.CountDeferredAndDeadForScope(targetKey, sy.project)
	if err != nil {
		return nil, fmt.Errorf("count deferred relations: %w", err)
	}
	return result, nil
}

const (
	recoveredMissingSessionDirectory = "(recovered-missing-session)"
	recoveredMissingSessionStartedAt = "1970-01-01 00:00:00"
)

func (sy *Syncer) importEntriesDependencySafeWithProgress(entries []ChunkEntry, knownChunks map[string]bool, manifestVersion int, afterCommit func()) (*ImportResult, error) {
	result := &ImportResult{}
	pendingEntries := make([]ChunkEntry, 0, len(entries))
	for _, entry := range entries {
		// Skip already-imported chunks
		if knownChunks[entry.ID] {
			result.ChunksSkipped++
			continue
		}
		pendingEntries = append(pendingEntries, entry)
	}

	if len(pendingEntries) == 0 {
		return result, nil
	}
	// decodedChunks holds pending chunks already parsed in this import, so the
	// apply loop reuses them instead of reading and decoding them again. The
	// legacy ownership preflight seeds it; local classification adds the rest.
	decodedChunks, err := sy.preflightLegacyChunkOwnership(pendingEntries, manifestVersion)
	if err != nil {
		return nil, err
	}
	availableSessionIDs, err := sy.sessionIDsAvailableInChunks(entries, knownChunks, decodedChunks)
	if err != nil {
		return nil, err
	}

	lastErrors := map[string]error{}
	for pass := 1; len(pendingEntries) > 0; pass++ {
		progress := false
		nextPending := make([]ChunkEntry, 0, len(pendingEntries))

		for _, entry := range pendingEntries {
			chunk, loaded := decodedChunks[entry.ID]
			if !loaded {
				chunkJSON, err := sy.transport.ReadChunk(entry.ID)
				if err != nil {
					if errors.Is(err, ErrChunkNotFound) {
						result.ChunksSkipped++
						continue
					}
					return nil, fmt.Errorf("read chunk %s: %w", entry.ID, err)
				}
				if err := json.Unmarshal(chunkJSON, &chunk); err != nil {
					return nil, fmt.Errorf("parse chunk %s: %w", entry.ID, err)
				}
				if err := sy.ensureChunkOwnershipCompatibility(manifestVersion, chunk); err != nil {
					return nil, err
				}
			}

			// Legacy local chunks may reference sessions that no longer exist in
			// any chunk. Recover those stubs before applying, because missing
			// observation and prompt parents can now defer without returning an
			// error from ApplyPulledChunk.
			recoveredChunk, recovered, recoveryErr := sy.recoverLocalMissingSessionDependencies(chunk, availableSessionIDs)
			if recoveryErr != nil {
				return nil, recoveryErr
			}
			if recovered {
				chunk = recoveredChunk
			}

			if err := sy.importMutationChunk(entry.ID, chunk); err != nil {
				recoveredChunk, recovered, recoveryErr := sy.recoverLocalMissingSessionDependencies(chunk, availableSessionIDs)
				if recoveryErr != nil {
					return nil, recoveryErr
				}
				if recovered {
					if retryErr := sy.importMutationChunk(entry.ID, recoveredChunk); retryErr == nil {
						chunk = recoveredChunk
						goto imported
					} else {
						err = retryErr
					}
				}
				lastErrors[entry.ID] = importDependencyError(chunk, err)
				nextPending = append(nextPending, entry)
				continue
			}

		imported:
			importResult := estimateMutationImportResult(chunk)
			knownChunks[entry.ID] = true
			delete(lastErrors, entry.ID)
			// An imported chunk is never applied again; release its decode.
			delete(decodedChunks, entry.ID)

			result.ChunksImported++
			result.SessionsImported += importResult.SessionsImported
			result.ObservationsImported += importResult.ObservationsImported
			result.PromptsImported += importResult.PromptsImported
			if afterCommit != nil {
				afterCommit()
			}
			progress = true
		}

		if !progress {
			if len(nextPending) == 0 {
				return result, nil
			}
			stalled := nextPending[0]
			return nil, fmt.Errorf("dependency-safe local import stalled after %d pass(es); chunk %s: %w", pass, stalled.ID, lastErrors[stalled.ID])
		}

		pendingEntries = nextPending
	}

	return result, nil
}

func (sy *Syncer) preflightLegacyChunkOwnership(entries []ChunkEntry, manifestVersion int) (map[string]ChunkData, error) {
	chunks := make(map[string]ChunkData)
	if manifestVersion >= ownershipModeManifestVersion {
		return chunks, nil
	}
	for _, entry := range entries {
		payload, err := sy.transport.ReadChunk(entry.ID)
		if err != nil {
			if errors.Is(err, ErrChunkNotFound) {
				continue
			}
			return nil, fmt.Errorf("read chunk %s: %w", entry.ID, err)
		}
		var chunk ChunkData
		if err := json.Unmarshal(payload, &chunk); err != nil {
			return nil, fmt.Errorf("parse chunk %s: %w", entry.ID, err)
		}
		if err := sy.ensureChunkOwnershipCompatibility(manifestVersion, chunk); err != nil {
			return nil, err
		}
		chunks[entry.ID] = chunk
	}
	return chunks, nil
}

// importMutationChunk applies one decoded chunk through the store's pulled
// apply path.
func (sy *Syncer) importMutationChunk(chunkID string, chunk ChunkData) error {
	mutations := buildImportMutations(chunk)
	mutations = orderMutationsForApply(mutations)
	return storeApplyPulledChunk(sy.store, sy.chunkTrackingTargetKey(""), chunkID, mutations, false)
}

func importDependencyError(chunk ChunkData, err error) error {
	mutations := buildImportMutations(chunk)
	referenced := referencedSessionIDsFromNonSessionUpserts(mutations)
	if len(referenced) == 0 {
		return err
	}
	sessions := make([]string, 0, len(referenced))
	for sessionID := range referenced {
		sessions = append(sessions, sessionID)
	}
	sort.Strings(sessions)
	return fmt.Errorf("%w; pending session dependencies: %s", err, strings.Join(sessions, ", "))
}

// sessionIDsAvailableInChunks collects the session upserts of every manifest
// entry, already-known entries included. It reuses chunks in decoded and adds
// each pending chunk it parses there, so the apply loop never decodes it again;
// already-known chunks are scanned but not retained. Retained chunks skip the
// apply loop's ownership check safely: it is a no-op for current manifests, and
// legacy pending chunks were already checked and seeded by the preflight.
func (sy *Syncer) sessionIDsAvailableInChunks(entries []ChunkEntry, knownChunks map[string]bool, decoded map[string]ChunkData) (map[string]struct{}, error) {
	available := make(map[string]struct{})
	for _, entry := range entries {
		chunk, ok := decoded[entry.ID]
		if !ok {
			chunkJSON, err := sy.transport.ReadChunk(entry.ID)
			if err != nil {
				if errors.Is(err, ErrChunkNotFound) || knownChunks[entry.ID] {
					continue
				}
				return nil, fmt.Errorf("read chunk %s: %w", entry.ID, err)
			}
			if err := json.Unmarshal(chunkJSON, &chunk); err != nil {
				if knownChunks[entry.ID] {
					continue
				}
				return nil, fmt.Errorf("parse chunk %s: %w", entry.ID, err)
			}
			if !knownChunks[entry.ID] {
				decoded[entry.ID] = chunk
			}
		}
		for _, mutation := range buildImportMutations(chunk) {
			if mutation.Entity != store.SyncEntitySession || mutation.Op != store.SyncOpUpsert {
				continue
			}
			sessionID := mutation.EntityKey
			if strings.TrimSpace(sessionID) != "" {
				available[sessionID] = struct{}{}
			}
		}
	}
	return available, nil
}

func (sy *Syncer) recoverLocalMissingSessionDependencies(chunk ChunkData, availableSessionIDs map[string]struct{}) (ChunkData, bool, error) {
	mutations := buildImportMutations(chunk)
	projectsBySession := referencedSessionProjectsFromNonSessionUpserts(mutations)
	if len(projectsBySession) == 0 {
		return chunk, false, nil
	}

	missingIDs := make([]string, 0, len(projectsBySession))
	for sessionID := range projectsBySession {
		if _, available := availableSessionIDs[sessionID]; available {
			continue
		}
		_, err := sy.store.GetSession(sessionID)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return chunk, false, fmt.Errorf("check recovered session dependency %s: %w", sessionID, err)
		}
		missingIDs = append(missingIDs, sessionID)
	}
	if len(missingIDs) == 0 {
		return chunk, false, nil
	}

	sort.Strings(missingIDs)
	recovered := chunk
	stubSessions := make([]store.Session, 0, len(missingIDs))
	for _, sessionID := range missingIDs {
		stubSessions = append(stubSessions, store.Session{
			ID:        sessionID,
			Project:   projectsBySession[sessionID],
			Directory: recoveredMissingSessionDirectory,
			StartedAt: recoveredMissingSessionStartedAt,
		})
	}
	recovered.Sessions = append(stubSessions, recovered.Sessions...)
	return recovered, true, nil
}

func buildImportMutations(chunk ChunkData) []store.SyncMutation {
	if len(chunk.Mutations) == 0 {
		return synthesizeMutationsFromChunk(chunk)
	}

	explicit := chunk.Mutations
	requiredSessionIDs := referencedSessionIDsFromMutations(explicit)
	synthesized := synthesizeMutationsFromChunk(chunk)
	if len(synthesized) == 0 {
		return explicit
	}

	explicitKeys := make(map[string]struct{}, len(explicit))
	for _, mutation := range explicit {
		explicitKeys[mutationIdentityKey(mutation)] = struct{}{}
	}

	retainedSynthesized := make([]store.SyncMutation, 0, len(synthesized))
	for _, mutation := range synthesized {
		if _, exists := explicitKeys[mutationIdentityKey(mutation)]; exists {
			continue
		}
		retainedSynthesized = append(retainedSynthesized, mutation)
	}
	for sessionID := range referencedSessionIDsFromNonSessionUpserts(retainedSynthesized) {
		requiredSessionIDs[sessionID] = struct{}{}
	}

	merged := make([]store.SyncMutation, 0, len(synthesized)+len(explicit))
	for _, mutation := range retainedSynthesized {
		if mutation.Entity == store.SyncEntitySession && mutation.Op == store.SyncOpUpsert {
			if _, required := requiredSessionIDs[mutation.EntityKey]; !required {
				continue
			}
		}
		merged = append(merged, mutation)
	}
	merged = append(merged, explicit...)
	return merged
}

func referencedSessionIDsFromMutations(mutations []store.SyncMutation) map[string]struct{} {
	required := make(map[string]struct{})
	for _, mutation := range mutations {
		if mutation.Op != store.SyncOpUpsert {
			continue
		}
		switch mutation.Entity {
		case store.SyncEntitySession:
			sessionID := mutation.EntityKey
			if strings.TrimSpace(sessionID) != "" {
				required[sessionID] = struct{}{}
			}
		case store.SyncEntityObservation, store.SyncEntityPrompt:
			var payload struct {
				SessionID string `json:"session_id"`
			}
			if err := decodeSyncPayloadForProject([]byte(mutation.Payload), &payload); err != nil {
				continue
			}
			sessionID := payload.SessionID
			if strings.TrimSpace(sessionID) != "" {
				required[sessionID] = struct{}{}
			}
		}
	}
	return required
}

func referencedSessionIDsFromNonSessionUpserts(mutations []store.SyncMutation) map[string]struct{} {
	required := make(map[string]struct{})
	for _, mutation := range mutations {
		if mutation.Op != store.SyncOpUpsert {
			continue
		}
		switch mutation.Entity {
		case store.SyncEntityObservation, store.SyncEntityPrompt:
			var payload struct {
				SessionID string `json:"session_id"`
			}
			if err := decodeSyncPayloadForProject([]byte(mutation.Payload), &payload); err != nil {
				continue
			}
			sessionID := payload.SessionID
			if strings.TrimSpace(sessionID) != "" {
				required[sessionID] = struct{}{}
			}
		}
	}
	return required
}

func referencedSessionProjectsFromNonSessionUpserts(mutations []store.SyncMutation) map[string]string {
	projects := make(map[string]string)
	for _, mutation := range mutations {
		if mutation.Op != store.SyncOpUpsert {
			continue
		}
		switch mutation.Entity {
		case store.SyncEntityObservation, store.SyncEntityPrompt:
			var payload struct {
				SessionID string  `json:"session_id"`
				Project   *string `json:"project"`
			}
			if err := decodeSyncPayloadForProject([]byte(mutation.Payload), &payload); err != nil {
				continue
			}
			sessionID := payload.SessionID
			if strings.TrimSpace(sessionID) == "" {
				continue
			}
			project, _ := store.NormalizeProject(strings.TrimSpace(mutation.Project))
			project = strings.TrimSpace(project)
			if project == "" && payload.Project != nil {
				project, _ = store.NormalizeProject(strings.TrimSpace(*payload.Project))
				project = strings.TrimSpace(project)
			}
			if existing := strings.TrimSpace(projects[sessionID]); existing == "" || (project != "" && project < existing) {
				projects[sessionID] = project
			}
		}
	}
	return projects
}

func mutationIdentityKey(mutation store.SyncMutation) string {
	key := mutation.EntityKey
	if mutation.Entity != store.SyncEntitySession {
		key = strings.TrimSpace(key)
	}
	return fmt.Sprintf("%s:%s", mutation.Entity, key)
}

func (sy *Syncer) chunkTrackingTargetKey(string) string {
	return store.LocalChunkTargetKey
}

// orderMutationsForApply groups one pulled chunk's mutations into the phases
// the store's foreign keys require: session upserts first (observations and
// relations reference them), then other upserts, then relation upserts, then
// non-session deletes, and finally session deletes.
//
// A session delete whose entity is upserted again later in the SAME chunk
// (issue #1494: one chunk carrying create, delete, recreate, attach) cannot
// wait for the final phase: by then the recreated session owns observations
// again and the delete fails the foreign key, rolling the chunk back on every
// import pass. Such a superseded delete instead rides at its original
// relative position among its entity's upserts, so the chunk replays the
// source's history in order and converges to the source's final state.
// Deletes whose entity no later upsert recreates keep the final phase:
// nothing in the chunk re-owns what they remove.
func orderMutationsForApply(mutations []store.SyncMutation) []store.SyncMutation {
	if len(mutations) <= 1 {
		return mutations
	}
	type indexedMutation struct {
		mutation store.SyncMutation
		index    int
	}
	sessionUpserts := make([]indexedMutation, 0, len(mutations))
	otherUpserts := make([]indexedMutation, 0, len(mutations))
	relationUpserts := make([]indexedMutation, 0, len(mutations))
	otherDeletes := make([]indexedMutation, 0, len(mutations))
	sessionDeletes := make([]indexedMutation, 0, len(mutations))

	for index, mutation := range mutations {
		indexed := indexedMutation{mutation: mutation, index: index}
		switch {
		case mutation.Entity == store.SyncEntitySession && mutation.Op == store.SyncOpUpsert:
			sessionUpserts = append(sessionUpserts, indexed)
		case mutation.Entity == store.SyncEntitySession && mutation.Op == store.SyncOpDelete:
			sessionDeletes = append(sessionDeletes, indexed)
		case mutation.Op == store.SyncOpDelete:
			otherDeletes = append(otherDeletes, indexed)
		case mutation.Entity == store.SyncEntityRelation:
			relationUpserts = append(relationUpserts, indexed)
		default:
			otherUpserts = append(otherUpserts, indexed)
		}
	}

	// relocateAt maps each session delete to the session-upsert slot of the
	// first upsert of the same entity that FOLLOWS it in the chunk's original
	// order, or -1 when no later upsert recreates the deleted session. The
	// sessionUpserts bucket preserves original order, so the first follower
	// by bucket slot is also the first by arrival.
	relocateAt := make([]int, len(sessionDeletes))
	for deletePos, deleted := range sessionDeletes {
		relocateAt[deletePos] = -1
		for upsertPos, upsert := range sessionUpserts {
			if upsert.index > deleted.index && mutationIdentityKey(upsert.mutation) == mutationIdentityKey(deleted.mutation) {
				relocateAt[deletePos] = upsertPos
				break
			}
		}
	}

	ordered := make([]store.SyncMutation, 0, len(mutations))
	// A relocated session delete must not overtake deletes that preceded it
	// in the chunk's original order: a child that still references the session
	// (an observation hard delete, a relation delete) has to die first, or the
	// sessions foreign key rejects the chunk while the child row exists
	// (PR #1520 review). The drain is a monotonic cursor over the original
	// order, so every preceding delete rides ahead of the session delete it
	// protects, and the remaining deletes keep their phase.
	otherDeleteCursor := 0
	// A drained delete must not invert against its own entity's history: a
	// same-identity non-session upsert that preceded the delete in the
	// chunk's original order rides ahead of it, so the delete still lands on
	// the upsert's result and the chunk converges to the source's final state
	// instead of resurrecting the entity in a later phase.
	otherUpsertEmitted := make([]bool, len(otherUpserts))
	relationUpsertEmitted := make([]bool, len(relationUpserts))
	drainPrecedingDeletes := func(limit int) {
		for otherDeleteCursor < len(otherDeletes) && otherDeletes[otherDeleteCursor].index < limit {
			drained := otherDeletes[otherDeleteCursor]
			for upsertSlot, upsert := range otherUpserts {
				if !otherUpsertEmitted[upsertSlot] && upsert.index < drained.index && mutationIdentityKey(upsert.mutation) == mutationIdentityKey(drained.mutation) {
					ordered = append(ordered, upsert.mutation)
					otherUpsertEmitted[upsertSlot] = true
				}
			}
			for upsertSlot, upsert := range relationUpserts {
				if !relationUpsertEmitted[upsertSlot] && upsert.index < drained.index && mutationIdentityKey(upsert.mutation) == mutationIdentityKey(drained.mutation) {
					ordered = append(ordered, upsert.mutation)
					relationUpsertEmitted[upsertSlot] = true
				}
			}
			ordered = append(ordered, drained.mutation)
			otherDeleteCursor++
		}
	}
	for upsertPos, upsert := range sessionUpserts {
		for deletePos, deleted := range sessionDeletes {
			if relocateAt[deletePos] == upsertPos {
				drainPrecedingDeletes(deleted.index)
				ordered = append(ordered, deleted.mutation)
			}
		}
		ordered = append(ordered, upsert.mutation)
	}
	for upsertSlot, mutation := range otherUpserts {
		if otherUpsertEmitted[upsertSlot] {
			continue
		}
		ordered = append(ordered, mutation.mutation)
	}
	for upsertSlot, mutation := range relationUpserts {
		if relationUpsertEmitted[upsertSlot] {
			continue
		}
		ordered = append(ordered, mutation.mutation)
	}
	for ; otherDeleteCursor < len(otherDeletes); otherDeleteCursor++ {
		ordered = append(ordered, otherDeletes[otherDeleteCursor].mutation)
	}
	for deletePos, deleted := range sessionDeletes {
		if relocateAt[deletePos] == -1 {
			ordered = append(ordered, deleted.mutation)
		}
	}
	return ordered
}

func synthesizeMutationsFromChunk(chunk ChunkData) []store.SyncMutation {
	mutations := make([]store.SyncMutation, 0, len(chunk.Sessions)+len(chunk.Observations)+len(chunk.Prompts))
	for _, session := range chunk.Sessions {
		payload, err := json.Marshal(map[string]any{
			"id":             session.ID,
			"project":        session.Project,
			"ownership_mode": session.OwnershipMode,
			"directory":      session.Directory,
			"started_at":     session.StartedAt,
			"ended_at":       session.EndedAt,
			"summary":        session.Summary,
		})
		if err != nil {
			continue
		}
		mutations = append(mutations, store.SyncMutation{
			Entity:    store.SyncEntitySession,
			EntityKey: session.ID,
			Op:        store.SyncOpUpsert,
			Payload:   string(payload),
		})
	}
	for _, obs := range chunk.Observations {
		op := store.SyncOpUpsert
		if obs.DeletedAt != nil {
			op = store.SyncOpDelete
		}
		fields := map[string]any{
			"sync_id":         obs.SyncID,
			"session_id":      obs.SessionID,
			"type":            obs.Type,
			"title":           obs.Title,
			"content":         obs.Content,
			"tool_name":       obs.ToolName,
			"project":         obs.Project,
			"scope":           obs.Scope,
			"topic_key":       obs.TopicKey,
			"revision_count":  obs.RevisionCount,
			"duplicate_count": obs.DuplicateCount,
			"last_seen_at":    obs.LastSeenAt,
			"created_at":      obs.CreatedAt,
			"updated_at":      obs.UpdatedAt,
			"deleted":         obs.DeletedAt != nil,
			"deleted_at":      obs.DeletedAt,
			"hard_delete":     false,
		}
		// Legacy observation arrays omit null lifecycle fields. Preserve that
		// absence so old chunks cannot clear an existing local review date.
		if obs.ReviewAfter != nil {
			fields["review_after"] = *obs.ReviewAfter
		}
		if obs.SupersededBySyncID != nil {
			fields["superseded_by_sync_id"] = *obs.SupersededBySyncID
		}
		payload, err := json.Marshal(fields)
		if err != nil {
			continue
		}
		mutations = append(mutations, store.SyncMutation{
			Entity:    store.SyncEntityObservation,
			EntityKey: strings.TrimSpace(obs.SyncID),
			Op:        op,
			Payload:   string(payload),
		})
	}
	for _, prompt := range chunk.Prompts {
		payload, err := json.Marshal(map[string]any{
			"sync_id":    prompt.SyncID,
			"session_id": prompt.SessionID,
			"content":    prompt.Content,
			"project":    prompt.Project,
			"created_at": prompt.CreatedAt,
		})
		if err != nil {
			continue
		}
		mutations = append(mutations, store.SyncMutation{
			Entity:    store.SyncEntityPrompt,
			EntityKey: strings.TrimSpace(prompt.SyncID),
			Op:        store.SyncOpUpsert,
			Payload:   string(payload),
		})
	}
	return mutations
}

func (sy *Syncer) ensureChunkOwnershipCompatibility(manifestVersion int, chunk ChunkData) error {
	if manifestVersion >= ownershipModeManifestVersion {
		return nil
	}

	projects := make(map[string]struct{})
	addProject := func(project string) {
		project, _ = store.NormalizeProject(strings.TrimSpace(project))
		project = strings.TrimSpace(project)
		if project != "" {
			projects[project] = struct{}{}
		}
	}
	for _, mutation := range effectiveMutationsForImport(chunk) {
		switch mutation.Entity {
		case store.SyncEntitySession:
			var payload struct {
				Project       string `json:"project"`
				OwnershipMode string `json:"ownership_mode"`
				ID            string `json:"id"`
				Deleted       bool   `json:"deleted"`
				HardDelete    bool   `json:"hard_delete"`
			}
			isDelete := mutation.Op == store.SyncOpDelete
			if !isDelete || strings.TrimSpace(mutation.Payload) != "" {
				if err := decodeSyncPayloadForProject([]byte(mutation.Payload), &payload); err != nil {
					return fmt.Errorf("decode session ownership payload: %w", err)
				}
			}
			if isDelete || payload.Deleted || payload.HardDelete {
				id := payload.ID
				if strings.TrimSpace(id) == "" {
					id = mutation.EntityKey
				}
				session, err := sy.store.GetSession(id)
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				if err != nil {
					return fmt.Errorf("inspect session ownership: %w", err)
				}
				if session.OwnershipMode == store.SessionOwnershipProjectOwned {
					return fmt.Errorf("sync downgrade is unsupported when a legacy delete targets project-owned session %q", id)
				}
				continue
			}
			if payload.OwnershipMode == store.SessionOwnershipProjectOwned {
				return fmt.Errorf("sync downgrade is unsupported when incoming project-owned sessions exist; peer manifest version %d does not support ownership modes", manifestVersion)
			}
			addProject(payload.Project)

		case store.SyncEntityObservation, store.SyncEntityPrompt:
			var payload struct {
				Project *string `json:"project"`
			}
			if mutation.Op == store.SyncOpUpsert || strings.TrimSpace(mutation.Payload) != "" {
				if err := decodeSyncPayloadForProject([]byte(mutation.Payload), &payload); err != nil {
					return fmt.Errorf("decode %s ownership payload: %w", mutation.Entity, err)
				}
			}
			project := mutation.Project
			if strings.TrimSpace(project) == "" && payload.Project != nil {
				project = *payload.Project
			}
			addProject(project)
		}
	}
	for project := range projects {
		projectOwned, err := sy.store.HasProjectOwnedSessionsForProject(project)
		if err != nil {
			return fmt.Errorf("inspect session ownership modes: %w", err)
		}
		if projectOwned {
			return fmt.Errorf("sync downgrade is unsupported after project-owned sessions exist for project %q; peer manifest version %d does not support ownership modes", project, manifestVersion)
		}
	}
	return nil
}

func estimateMutationImportResult(chunk ChunkData) *store.ImportResult {
	mutations := effectiveMutationsForImport(chunk)
	res := &store.ImportResult{}
	for _, mutation := range mutations {
		if mutation.Op == store.SyncOpDelete {
			continue
		}
		switch mutation.Entity {
		case store.SyncEntitySession:
			res.SessionsImported++
		case store.SyncEntityObservation:
			res.ObservationsImported++
		case store.SyncEntityPrompt:
			res.PromptsImported++
		}
	}
	return res
}

func effectiveMutationsForImport(chunk ChunkData) []store.SyncMutation {
	mutations := buildImportMutations(chunk)
	if len(mutations) <= 1 {
		return mutations
	}

	lastByIdentity := make(map[string]int, len(mutations))
	for idx, mutation := range mutations {
		lastByIdentity[mutationIdentityKey(mutation)] = idx
	}

	effective := make([]store.SyncMutation, 0, len(lastByIdentity))
	for idx, mutation := range mutations {
		if lastByIdentity[mutationIdentityKey(mutation)] != idx {
			continue
		}
		effective = append(effective, mutation)
	}

	return effective
}

// Status returns information about what would be synced.
func (sy *Syncer) Status() (localChunks int, remoteChunks int, pendingImport int, err error) {
	manifest, err := sy.readManifest()
	if err != nil {
		return 0, 0, 0, err
	}

	known, err := storeGetSynced(sy.store, sy.chunkTrackingTargetKey(""))
	if err != nil {
		return 0, 0, 0, err
	}

	remoteChunks = len(manifest.Chunks)
	localChunks = len(known)

	for _, entry := range manifest.Chunks {
		if !known[entry.ID] {
			pendingImport++
		}
	}

	return localChunks, remoteChunks, pendingImport, nil
}

func (sy *Syncer) readManifest() (*Manifest, error) {
	return sy.transport.ReadManifest()
}

func (sy *Syncer) writeManifest(m *Manifest) error {
	return sy.transport.WriteManifest(m)
}

func (sy *Syncer) lastChunkTime(m *Manifest) string {
	if len(m.Chunks) == 0 {
		return ""
	}
	// Find the most recent chunk
	latest := m.Chunks[0].CreatedAt
	for _, c := range m.Chunks[1:] {
		if normalizeTime(c.CreatedAt) > normalizeTime(latest) {
			latest = c.CreatedAt
		}
	}
	return latest
}

// ─── Filtering ───────────────────────────────────────────────────────────────

// filterNewData returns only data created after the given timestamp.
// If lastChunkTime is empty, returns everything (first sync).
func filterNewData(data *store.ExportData, lastChunkTime string) *ChunkData {
	chunk := &ChunkData{}

	if lastChunkTime == "" {
		// First sync — everything is new
		chunk.Sessions = data.Sessions
		chunk.Observations = data.Observations
		chunk.Prompts = data.Prompts
		return chunk
	}

	// Parse the last chunk time for comparison.
	// Normalize: DB times are "2006-01-02 15:04:05", manifest times are RFC3339.
	// We compare as strings since both sort lexicographically.
	cutoff := normalizeTime(lastChunkTime)

	for _, s := range data.Sessions {
		if normalizeTime(s.StartedAt) > cutoff {
			chunk.Sessions = append(chunk.Sessions, s)
		}
	}

	for _, o := range data.Observations {
		if normalizeTime(o.CreatedAt) > cutoff || normalizeTime(o.UpdatedAt) > cutoff {
			chunk.Observations = append(chunk.Observations, o)
		}
	}

	for _, p := range data.Prompts {
		if normalizeTime(p.CreatedAt) > cutoff {
			chunk.Prompts = append(chunk.Prompts, p)
		}
	}

	return chunk
}

func filterObservationsForExport(observations []store.Observation, historical map[string]struct{}, lastChunkTime string, updates map[string]string) []store.Observation {
	if lastChunkTime == "" {
		return observations
	}

	cutoff := normalizeTime(lastChunkTime)
	filtered := make([]store.Observation, 0, len(observations))
	for _, observation := range observations {
		_, present := historical[observation.SyncID]
		observationCutoff := cutoff
		if updated, known := updates[observation.SyncID]; known {
			if updated != "" {
				observationCutoff = normalizeTime(updated)
			}
		} else if present {
			// Presence without a readable version does not prove this edit was
			// exported. One conservative snapshot establishes that evidence.
			filtered = append(filtered, observation)
			continue
		}
		if !present || normalizeTime(observation.CreatedAt) > observationCutoff || normalizeTime(observation.UpdatedAt) > observationCutoff {
			filtered = append(filtered, observation)
		}
	}
	return filtered
}

func includeObservationParentSessions(chunk *ChunkData, sessions []store.Session) {
	if len(chunk.Observations) == 0 && len(chunk.Prompts) == 0 {
		return
	}

	byID := make(map[string]store.Session, len(sessions))
	for _, session := range sessions {
		byID[session.ID] = session
	}
	included := make(map[string]struct{}, len(chunk.Sessions))
	for _, session := range chunk.Sessions {
		included[session.ID] = struct{}{}
	}
	parentIDs := make([]string, 0, len(chunk.Observations)+len(chunk.Prompts))
	for _, observation := range chunk.Observations {
		parentIDs = append(parentIDs, observation.SessionID)
	}
	for _, prompt := range chunk.Prompts {
		parentIDs = append(parentIDs, prompt.SessionID)
	}
	for _, parentID := range parentIDs {
		if _, ok := included[parentID]; ok {
			continue
		}
		if session, ok := byID[parentID]; ok {
			chunk.Sessions = append(chunk.Sessions, session)
			included[session.ID] = struct{}{}
		}
	}
}

// filterExportDataToProjectScope excludes personal observations from a local
// project export. Scope is a privacy boundary even when an observation has the
// same project as the requested chunk.
func filterExportDataToProjectScope(data *store.ExportData) *store.ExportData {
	filtered := *data
	filtered.Observations = make([]store.Observation, 0, len(data.Observations))
	for _, observation := range data.Observations {
		if observation.Scope == "project" {
			filtered.Observations = append(filtered.Observations, observation)
		}
	}
	return &filtered
}

// filterRelationMutationsForEndpointAvailability retains relation upserts only
// when both endpoints are available in the current or a prior manifest chunk.
// It never re-exports stale observations as relation closure because a receiver
// could overwrite newer local content. Relations involving endpoints outside
// a named project export are skipped with a visible warning.
func filterRelationMutationsForEndpointAvailability(chunk *ChunkData, data *store.ExportData, exportedObservations map[string]struct{}, requireProjectScope bool) error {
	observationsBySyncID := make(map[string]store.Observation, len(data.Observations))
	for _, observation := range data.Observations {
		observationsBySyncID[observation.SyncID] = observation
	}

	includedObservations := make(map[string]struct{}, len(chunk.Observations)+len(exportedObservations))
	for syncID := range exportedObservations {
		includedObservations[syncID] = struct{}{}
	}
	for _, observation := range chunk.Observations {
		includedObservations[observation.SyncID] = struct{}{}
	}

	retainedMutations := make([]store.SyncMutation, 0, len(chunk.Mutations))
	for _, mutation := range chunk.Mutations {
		if mutation.Entity != store.SyncEntityRelation || mutation.Op != store.SyncOpUpsert {
			retainedMutations = append(retainedMutations, mutation)
			continue
		}
		var payload struct {
			SourceID string `json:"source_id"`
			TargetID string `json:"target_id"`
		}
		if err := decodeSyncPayloadForProject([]byte(mutation.Payload), &payload); err != nil {
			return fmt.Errorf("decode relation %s: %w", mutation.EntityKey, err)
		}
		skip := false
		for _, endpointID := range []string{strings.TrimSpace(payload.SourceID), strings.TrimSpace(payload.TargetID)} {
			if endpointID == "" {
				return fmt.Errorf("relation %s has an empty endpoint", mutation.EntityKey)
			}
			observation, ok := observationsBySyncID[endpointID]
			if !ok {
				log.Printf("[sync] warning: skipping relation %s because endpoint %s is outside the project export", mutation.EntityKey, endpointID)
				skip = true
				break
			}
			if requireProjectScope && observation.Scope != "project" {
				log.Printf("[sync] warning: skipping relation %s because endpoint %s has %q scope", mutation.EntityKey, endpointID, observation.Scope)
				skip = true
				break
			}
			if _, included := includedObservations[endpointID]; !included {
				log.Printf("[sync] warning: skipping relation %s because endpoint %s was excluded by incremental export", mutation.EntityKey, endpointID)
				skip = true
				break
			}
		}
		if skip {
			continue
		}

		retainedMutations = append(retainedMutations, mutation)
	}
	chunk.Mutations = retainedMutations

	return nil
}

// Absence from the map is unknown; a present nil date is authoritative null.
// Tombstones invalidate prior dates without implying a review restoration.
type historicalReviewState struct {
	date    *string
	deleted bool
}

// exportedObservationState follows replay order for review state and retains
// each observation's newest exported timestamp independently of unrelated chunks.
func (sy *Syncer) exportedObservationState(m *Manifest) (map[string]historicalReviewState, map[string]bool, map[string]string, error) {
	dates, clears := make(map[string]historicalReviewState), make(map[string]bool)
	updates := make(map[string]string)
	for _, entry := range m.Chunks {
		raw, err := sy.transport.ReadChunk(entry.ID)
		if errors.Is(err, ErrChunkNotFound) {
			continue
		}
		if err != nil {
			return nil, nil, nil, err
		}
		var chunk ChunkData
		if err := json.Unmarshal(raw, &chunk); err != nil {
			return nil, nil, nil, err
		}
		for _, receipt := range chunk.ReviewClears {
			clears[receipt] = true
		}
		for _, mutation := range buildImportMutations(chunk) {
			if mutation.Entity != store.SyncEntityObservation {
				continue
			}
			if mutation.Op == store.SyncOpDelete {
				dates[mutation.EntityKey] = historicalReviewState{deleted: true}
				// Retain a delete floor so a later stale upsert cannot lower it.
				// Empty means a legacy tombstone: preserve its watermark fallback.
				updates[mutation.EntityKey] = exportedObservationTime(mutation.OccurredAt)
				continue
			}
			var fields struct {
				SyncID      string          `json:"sync_id"`
				ReviewAfter json.RawMessage `json:"review_after"`
				UpdatedAt   json.RawMessage `json:"updated_at"`
				CreatedAt   json.RawMessage `json:"created_at"`
			}
			if err := decodeSyncPayloadForProject([]byte(mutation.Payload), &fields); err != nil {
				return nil, nil, nil, err
			}
			// Legacy identity-only snapshots establish presence, not a revision.
			// Do not make their timestamps an additional format requirement.
			var updated, created string
			_ = json.Unmarshal(fields.UpdatedAt, &updated)
			_ = json.Unmarshal(fields.CreatedAt, &created)
			version := exportedObservationTime(updated)
			if createdVersion := exportedObservationTime(created); createdVersion > version {
				version = createdVersion
			}
			if version > updates[fields.SyncID] {
				updates[fields.SyncID] = version
			}
			if fields.ReviewAfter != nil {
				var date *string
				if err := json.Unmarshal(fields.ReviewAfter, &date); err != nil {
					return nil, nil, nil, err
				}
				dates[fields.SyncID] = historicalReviewState{date: date}
			} else if dates[fields.SyncID].deleted {
				// An undated recreation has presence, not authoritative review state.
				delete(dates, fields.SyncID)
			}
		}
	}
	return dates, clears, updates, nil
}

// Only readable timestamps establish a known exported version. Older chunks
// without one are conservatively re-exported unless history establishes a delete.
func exportedObservationTime(value string) string {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999"} {
		if parsed, err := time.Parse(layout, strings.TrimSpace(value)); err == nil {
			return parsed.UTC().Format("2006-01-02 15:04:05.000000000")
		}
	}
	return ""
}

// exportedChunkKeys scans manifest chunks for availability and historical
// presence, independently of whether they contain authoritative review fields.
func (sy *Syncer) exportedChunkKeys(m *Manifest, promptHistory ...map[string]struct{}) (map[string]struct{}, map[string]struct{}, map[string]struct{}, map[string]struct{}, error) {
	relationKeys := make(map[string]struct{})
	observationKeys := make(map[string]struct{})
	historicalObservationKeys := make(map[string]struct{})
	deleteKeys := make(map[string]struct{})
	if m == nil {
		return relationKeys, observationKeys, historicalObservationKeys, deleteKeys, nil
	}
	for _, entry := range m.Chunks {
		// Read through the transport (not the local filesystem directly) so the
		// scan honors the active backend — the import path uses the same
		// contract. A missing chunk surfaces as ErrChunkNotFound.
		raw, err := sy.transport.ReadChunk(entry.ID)
		if err != nil {
			if errors.Is(err, ErrChunkNotFound) {
				// The manifest can list chunks that live on another machine and
				// were never pulled locally. A missing chunk contributes no known
				// relations; at worst a relation is re-exported, which is an
				// idempotent upsert — never a silent drop. A chunk that exists
				// but cannot be read is a real fault and fails loudly below.
				continue
			}
			return nil, nil, nil, nil, fmt.Errorf("read chunk %s: %w", entry.ID, err)
		}
		var chunk ChunkData
		if err := json.Unmarshal(raw, &chunk); err != nil {
			return nil, nil, nil, nil, fmt.Errorf("unmarshal chunk %s: %w", entry.ID, err)
		}
		for _, observation := range chunk.Observations {
			observationKeys[observation.SyncID] = struct{}{}
			historicalObservationKeys[observation.SyncID] = struct{}{}
		}
		// Any historical prompt identity, even a tombstone, prevents
		// opt-in from duplicating or resurrecting it.
		for _, prompt := range chunk.Prompts {
			for _, history := range promptHistory {
				history[prompt.SyncID] = struct{}{}
			}
		}
		for _, mutation := range effectiveMutationsForImport(chunk) {
			if mutation.Entity == store.SyncEntityPrompt {
				for _, history := range promptHistory {
					history[mutation.EntityKey] = struct{}{}
				}
			}
			// Reconcile delete intent in manifest order. A later snapshot or
			// upsert starts a generation; a later delete restores suppression.
			key := mutationIdentityKey(mutation)
			if mutation.Op == store.SyncOpDelete {
				deleteKeys[key] = struct{}{}
			} else {
				delete(deleteKeys, key)
			}
		}
		for _, mutation := range chunk.Mutations {
			if mutation.Entity == store.SyncEntityRelation {
				relationKeys[mutation.EntityKey] = struct{}{}
			}
			if mutation.Entity == store.SyncEntityObservation {
				switch mutation.Op {
				case store.SyncOpDelete:
					if strings.TrimSpace(mutation.EntityKey) != "" {
						historicalObservationKeys[mutation.EntityKey] = struct{}{}
					}
				case store.SyncOpUpsert:
					if syncID, ok := observationUpsertIdentity(mutation); ok {
						historicalObservationKeys[syncID] = struct{}{}
						observationKeys[syncID] = struct{}{}
					}
				}
			}
		}
	}
	return relationKeys, observationKeys, historicalObservationKeys, deleteKeys, nil
}

func filterUnexportedDeleteMutations(mutations []store.SyncMutation, exported map[string]struct{}) []store.SyncMutation {
	filtered := make([]store.SyncMutation, 0, len(mutations))
	for _, mutation := range mutations {
		if _, exists := exported[mutationIdentityKey(mutation)]; !exists {
			filtered = append(filtered, mutation)
		}
	}
	return filtered
}

// observationUpsertIdentity returns the payload-owned identity of a replayable
// observation upsert. It keeps the identity byte-exact: whitespace only proves
// non-emptiness, never changes the key stored in the export indexes.
func observationUpsertIdentity(mutation store.SyncMutation) (string, bool) {
	if store.ValidateSyncMutationPayload(mutation.Entity, mutation.Op, mutation.Payload, mutation.EntityKey).ReasonCode != "" {
		return "", false
	}

	payload := strings.TrimSpace(mutation.Payload)
	if payload == "" {
		return "", false
	}
	if payload[0] == '"' {
		if err := json.Unmarshal([]byte(payload), &payload); err != nil {
			return "", false
		}
		payload = strings.TrimSpace(payload)
	}
	var body struct {
		SyncID string `json:"sync_id"`
	}
	if err := json.Unmarshal([]byte(payload), &body); err != nil || strings.TrimSpace(body.SyncID) == "" || body.SyncID != mutation.EntityKey {
		return "", false
	}
	return body.SyncID, true
}

// filterRelationMutationsForExport returns the relation mutations that still
// need to be written to a chunk. A relation is exported when it is absent from
// every prior chunk (covers brand-new relations and the upgrade/backfill case
// where pre-existing relations never reached a chunk) or when it was updated
// after the most recent chunk (so re-judged relations still propagate).
// Presence is the source of truth; the timestamp only adds updates.
func filterRelationMutationsForExport(mutations []store.SyncMutation, exported map[string]struct{}, lastChunkTime string) []store.SyncMutation {
	if len(mutations) == 0 {
		return nil
	}
	if lastChunkTime == "" {
		return mutations // first sync — nothing has been exported yet
	}

	cutoff := normalizeTime(lastChunkTime)
	filtered := make([]store.SyncMutation, 0, len(mutations))
	for _, mutation := range mutations {
		_, alreadyExported := exported[mutation.EntityKey]
		updatedSinceLastChunk := normalizeTime(mutation.OccurredAt) > cutoff
		if !alreadyExported || updatedSinceLastChunk {
			filtered = append(filtered, mutation)
		}
	}
	return filtered
}

func filterByProject(data *store.ExportData, project string) *store.ExportData {
	targetProject, _ := store.NormalizeProject(project)
	result := &store.ExportData{
		Version:    data.Version,
		ExportedAt: data.ExportedAt,
	}

	// Step 1: index sessions that match by their own project
	sessionIDs := make(map[string]bool)
	for _, s := range data.Sessions {
		sessionProject, _ := store.NormalizeProject(s.Project)
		if sessionProject == targetProject {
			sessionIDs[s.ID] = true
		}
	}

	// Step 2: observations — match by own project OR by session
	referencedSessionIDs := make(map[string]bool)
	for _, o := range data.Observations {
		match := sessionIDs[o.SessionID]
		if !match && o.Project != nil {
			observationProject, _ := store.NormalizeProject(*o.Project)
			if observationProject == targetProject {
				match = true
			}
		}
		if match {
			result.Observations = append(result.Observations, o)
			referencedSessionIDs[o.SessionID] = true
		}
	}

	// Step 3: prompts — match by own project OR by session
	for _, p := range data.Prompts {
		match := sessionIDs[p.SessionID]
		if !match {
			promptProject, _ := store.NormalizeProject(p.Project)
			if promptProject == targetProject {
				match = true
			}
		}
		if match {
			result.Prompts = append(result.Prompts, p)
			referencedSessionIDs[p.SessionID] = true
		}
	}

	// Step 4: include sessions that matched directly or are referenced by included entities
	for _, s := range data.Sessions {
		if sessionIDs[s.ID] || referencedSessionIDs[s.ID] {
			result.Sessions = append(result.Sessions, s)
		}
	}

	return result
}

// normalizeTime converts various time formats to a comparable string.
func normalizeTime(t string) string {
	// Try RFC3339 first
	if parsed, err := time.Parse(time.RFC3339, t); err == nil {
		return parsed.UTC().Format("2006-01-02 15:04:05.000000000")
	}
	// Already in SQLite time format
	return strings.TrimSpace(t)
}

// ─── Gzip I/O ────────────────────────────────────────────────────────────────

func writeGzip(path string, data []byte) error {
	f, err := osCreateFile(path)
	if err != nil {
		return err
	}
	defer f.Close()

	gz := gzipWriterFactory(f)
	if _, err := gz.Write(data); err != nil {
		return err
	}
	return gz.Close()
}

func readGzip(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gz.Close()

	data, err := io.ReadAll(gz)
	if err != nil {
		return nil, err
	}
	return data, nil
}

// ─── Helpers ─────────────────────────────────────────────────────────────────

// GetUsername returns the current username for chunk attribution.
func GetUsername() string {
	if u := os.Getenv("USER"); u != "" {
		return u
	}
	if u := os.Getenv("USERNAME"); u != "" {
		return u
	}
	hostname, _ := osHostname()
	if hostname != "" {
		return hostname
	}
	return "unknown"
}

// ManifestSummary returns a human-readable summary of the manifest.
func ManifestSummary(m *Manifest) string {
	if len(m.Chunks) == 0 {
		return "No chunks synced yet."
	}

	totalMemories := 0
	totalSessions := 0
	authors := make(map[string]int)

	for _, c := range m.Chunks {
		totalMemories += c.Memories
		totalSessions += c.Sessions
		authors[c.CreatedBy]++
	}

	// Sort authors for consistent output
	authorList := make([]string, 0, len(authors))
	for a := range authors {
		authorList = append(authorList, a)
	}
	sort.Strings(authorList)

	authorStrs := make([]string, 0, len(authorList))
	for _, a := range authorList {
		authorStrs = append(authorStrs, fmt.Sprintf("%s (%d chunks)", a, authors[a]))
	}

	return fmt.Sprintf(
		"%d chunks, %d memories, %d sessions — contributors: %s",
		len(m.Chunks), totalMemories, totalSessions,
		strings.Join(authorStrs, ", "),
	)
}

func decodeSyncPayloadForProject(payload []byte, dest any) error {
	trimmed := strings.TrimSpace(string(payload))
	if trimmed == "" {
		return fmt.Errorf("empty payload")
	}
	if trimmed[0] != '"' {
		return json.Unmarshal([]byte(trimmed), dest)
	}
	var encoded string
	if err := json.Unmarshal([]byte(trimmed), &encoded); err != nil {
		return err
	}
	return json.Unmarshal([]byte(encoded), dest)
}
