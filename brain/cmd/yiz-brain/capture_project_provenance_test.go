package main

import (
	"strconv"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

func TestCaptureProjectProvenanceCLISave(t *testing.T) {
	stubExitWithPanic(t)
	cfg := testConfig(t)
	withCwd(t, t.TempDir())
	withArgs(t, "yiz-brain", "save", "Evidence title", "Evidence content", "--project", "example")
	stdout, stderr := captureOutput(t, func() { cmdSave(cfg) })
	if stdout != "Memoria guardada: #1 \"Evidence title\" (manual)\n" || stderr != "" {
		t.Fatalf("stdout=%q stderr=%q", stdout, stderr)
	}
	st, err := store.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	observations, err := st.RecentObservations("example", "project", 10)
	if err != nil || len(observations) != 1 {
		t.Fatalf("observations=%+v err=%v", observations, err)
	}
	for _, identity := range [][2]string{
		{"observation", strconv.FormatInt(observations[0].ID, 10)},
		{"session", observations[0].SessionID},
	} {
		p, err := st.CaptureProjectProvenance(identity[0], identity[1])
		if err != nil || p == nil || p.Source != "explicit_override" || p.RawProject != "example" {
			t.Fatalf("%v evidence=%+v err=%v", identity, p, err)
		}
	}
}
