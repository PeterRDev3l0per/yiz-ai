package main

import (
	"reflect"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

func TestProjectsMergeCanonicalization(t *testing.T) {
	for _, tc := range []struct{ name, source string }{
		{"exact spelling", "Acme-api"},
		{"surrounding whitespace", " \tAcme-api \t"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testProjectsMergeCanonicalization(t, tc.source)
		})
	}
}

func testProjectsMergeCanonicalization(t *testing.T, source string) {
	cfg := testConfig(t)
	mustSeedObservation(t, cfg, "legacy-session", "acme-api", "note", "legacy-note", "content", "project")
	s, err := store.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// Reproduce a stored legacy spelling without going through current normalization.
	if _, err := s.DB().Exec(`UPDATE observations SET project = 'Acme-api'; UPDATE sessions SET project = 'Acme-api'`); err != nil {
		t.Fatal(err)
	}
	before, err := s.Export()
	if err != nil {
		t.Fatal(err)
	}
	pendingBefore, err := s.ListPendingSyncMutations(store.DefaultSyncTargetKey, 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	withArgs(t, "yiz-brain", "projects", "merge", "--from", source, "--to", "acme-api", "--dry-run")
	out, stderr := captureOutput(t, func() { cmdProjects(cfg) })
	want := "[simulación] \"Acme-api\" -> \"acme-api\": memorias 1, sesiones 1, mensajes 0. Cambia la identidad de sincronización: false. No se cambió nada. Al aplicarlo se revisa otra vez y los números pueden variar.\n"
	if out != want || stderr != "" {
		t.Fatalf("stdout=%q stderr=%q", out, stderr)
	}
	s, err = store.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	previewed, err := s.Export()
	if err != nil {
		t.Fatal(err)
	}
	before.ExportedAt, previewed.ExportedAt = "", ""
	previewPending, err := s.ListPendingSyncMutations(store.DefaultSyncTargetKey, 100)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, previewed) || !reflect.DeepEqual(pendingBefore, previewPending) {
		t.Fatal("dry-run changed records or journal")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	withArgs(t, "yiz-brain", "projects", "merge", "--from", source, "--to", "acme-api", "--apply")
	out, stderr = captureOutput(t, func() { cmdProjects(cfg) })
	want = "\"Acme-api\" quedó unido a \"acme-api\": memorias 1, sesiones 1, mensajes 0. También puede cambiar la identidad de sincronización.\n"
	if out != want || stderr != "" {
		t.Fatalf("stdout=%q stderr=%q", out, stderr)
	}
	s, err = store.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if _, err := s.PreviewExplicitProjectMerge("Acme-api", "acme-api"); err == nil {
		t.Fatal("apply left source")
	}
	after, err := s.Export()
	if err != nil {
		t.Fatal(err)
	}
	before.ExportedAt, after.ExportedAt = "", ""
	for i := range before.Sessions {
		before.Sessions[i].Project = "acme-api"
	}
	for i := range before.Observations {
		p := "acme-api"
		before.Observations[i].Project = &p
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("apply changed records beyond ownership: before=%+v after=%+v", before, after)
	}
	pendingAfter, err := s.ListPendingSyncMutations(store.DefaultSyncTargetKey, 100)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pendingBefore, pendingAfter) {
		t.Fatal("local merge changed journal")
	}
	oldExit := exitFunc
	exitFunc = func(code int) { panic(exitCode(code)) }
	t.Cleanup(func() { exitFunc = oldExit })
	withArgs(t, "yiz-brain", "projects", "merge", "--from", source, "--to", "acme-api", "--apply")
	out, stderr, recovered := captureOutputAndRecover(t, func() { cmdProjects(cfg) })
	if recovered != exitCode(1) || out != "" || stderr != "yiz-brain: source project \"Acme-api\" does not exist\n" {
		t.Fatalf("repeat stdout=%q stderr=%q exit=%v", out, stderr, recovered)
	}
	repeated, err := s.Export()
	if err != nil {
		t.Fatal(err)
	}
	repeated.ExportedAt = ""
	pendingRepeated, err := s.ListPendingSyncMutations(store.DefaultSyncTargetKey, 100)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(after, repeated) || !reflect.DeepEqual(pendingAfter, pendingRepeated) {
		t.Fatal("repeat rejection mutated state")
	}
	enrolled, err := s.ListEnrolledProjects()
	if err != nil || len(enrolled) != 0 {
		t.Fatalf("enrollment = %+v, %v", enrolled, err)
	}
}
