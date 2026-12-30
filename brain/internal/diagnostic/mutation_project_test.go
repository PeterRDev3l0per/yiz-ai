package diagnostic

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/Gentleman-Programming/engram/v3/internal/store"
)

func TestRequiredFieldsIgnoresLocallyAcknowledgedMutation(t *testing.T) {
	s, cfg := newDiagnosticTestStoreWithConfig(t)
	if err := s.EnrollProject("demo"); err != nil {
		t.Fatal(err)
	}
	const payload = `{"id":"manual-save","project":"","directory":"/synthetic","started_at":"2026-01-01 00:00:00"}`
	seedDiagnosticPendingMutation(t, cfg.DataDir, "", store.SyncEntitySession, "manual-save", store.SyncOpUpsert, payload)
	if _, err := s.DB().Exec(`UPDATE sync_mutations
		SET disposition = 'acked_local_no_pipeline', disposition_reason = 'local writes preserved',
		    disposition_at = '2026-01-02 00:00:00' WHERE entity_key = 'manual-save'`); err != nil {
		t.Fatal(err)
	}

	check := func(t *testing.T) Report {
		t.Helper()
		before, err := s.ListPendingProjectMutations("")
		if err != nil {
			t.Fatal(err)
		}
		report, err := NewRunner().RunOne(context.Background(), Scope{Store: s}, CheckSyncMutationRequiredFields)
		if err != nil {
			t.Fatal(err)
		}
		after, err := s.ListPendingProjectMutations("")
		if err != nil || !reflect.DeepEqual(before, after) {
			t.Fatalf("diagnostic changed the journal: before=%+v after=%+v err=%v", before, after, err)
		}
		return report
	}
	t.Run("locally acknowledged only", func(t *testing.T) {
		report := check(t)
		if report.Status != StatusOK || len(report.Checks) != 1 || len(report.Checks[0].Findings) != 0 {
			t.Fatalf("locally acknowledged mutation must not block doctor: %+v", report)
		}
		if !strings.Contains(string(report.Checks[0].Evidence), `"pending_mutations_evaluated":0`) {
			t.Fatalf("locally acknowledged mutation was counted as pending: %s", report.Checks[0].Evidence)
		}
	})
	t.Run("defective pending row", func(t *testing.T) {
		seedDiagnosticPendingMutation(t, cfg.DataDir, "", store.SyncEntitySession, "manual-save", store.SyncOpUpsert, `{}`)
		report := check(t)
		if report.Status != StatusBlocked || len(report.Checks) != 1 || len(report.Checks[0].Findings) != 1 ||
			report.Checks[0].ReasonCode == "sync_mutation_required_fields_ok" {
			t.Fatalf("only the pending mutation should block doctor: %+v", report)
		}
	})
}

func TestCompleteMutationWithRecoverableProject(t *testing.T) {
	s, cfg := newDiagnosticTestStoreWithConfig(t)
	if err := s.CreateSession("manual-save", "demo", "/synthetic"); err != nil {
		t.Fatal(err)
	}
	if err := s.EnrollProject("demo"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`DELETE FROM sync_mutations`); err != nil {
		t.Fatal(err)
	}
	payload := `{"id":"manual-save","project":"demo","directory":"/synthetic","started_at":"2026-01-01 00:00:00","ownership_mode":""}`
	seedDiagnosticPendingMutation(t, cfg.DataDir, "", store.SyncEntitySession, "manual-save", store.SyncOpUpsert, payload)
	dry, err := RepairSyncMutationRequiredFields(s, "", RepairModeDryRun)
	if err != nil || len(dry.ProjectRepairs) != 1 {
		t.Fatalf("dry-run: %+v %v", dry, err)
	}
	before, err := s.ListPendingProjectMutations("")
	if err != nil || len(before) != 1 || before[0].Project != "" {
		t.Fatalf("dry-run wrote: %+v %v", before, err)
	}
	if _, err := RepairSyncMutationRequiredFields(s, "", RepairModeApply); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListPendingProjectMutations("")
	if err != nil || len(rows) != 1 || rows[0].Project != "demo" || rows[0].Payload != payload || rows[0].Disposition != store.SyncMutationDispositionPending || rows[0].AckedAt != nil {
		t.Fatalf("recoverable project not restored safely: %+v %v", rows, err)
	}
	again, err := RepairSyncMutationRequiredFields(s, "", RepairModeApply)
	if err != nil || len(again.ProjectRepairs) != 0 {
		t.Fatalf("repeat repair: %+v %v", again, err)
	}
}
