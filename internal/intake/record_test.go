package intake

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestApprovedExtensionsAndTheirChanges(t *testing.T) {
	home := t.TempDir()
	skills := filepath.Join(home, ".claude", "skills")
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	plugin := filepath.Join(home, "p", "1.0")
	write(".claude/skills/uno/SKILL.md", "uno")
	write(".claude/skills/propia/SKILL.md", "propia")
	write(".claude/skills/suelta.md", "no es una skill")
	write("p/1.0/.claude-plugin/plugin.json", `{"name":"plug"}`)
	write(".claude/plugins/installed_plugins.json", `{"plugins":{"plug@m":[{"installPath":"`+filepath.ToSlash(plugin)+`"}],"ido@m":[{"installPath":"/no/existe"}]}}`)
	write(".claude.json", `{"mcpServers":{"s":{"command":"npx","args":["x@1.0.0"],"env":{"LLAVE":"uno"}}}}`)
	state := func() string {
		t.Helper()
		found, err := Installed(home, []string{skills, skills, filepath.Join(home, "nada")}, func(name, _ string) bool { return name == "propia" })
		if err != nil {
			t.Fatal(err)
		}
		var all []string
		for _, one := range found {
			label := "nueva"
			if one.Approved {
				label = "aprobada"
			} else if one.Changed {
				label = "cambió"
			}
			all = append(all, one.Name+" "+label)
		}
		return strings.Join(all, ", ")
	}
	if got := state(); got != "mcp:s nueva, plugin:plug nueva, skill:uno nueva" {
		t.Fatal(got)
	}
	found, err := Installed(home, []string{skills}, func(string, string) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, one := range found {
		record := Record{ID: ID(one.Hash), Date: time.Now(), Units: []Unit{{one.Name, one.Hash}}}
		if one.Name == "skill:uno" {
			record.Verdict = Stop
		}
		ids = append(ids, record.ID)
		if err := Save(home, record); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Approve(home, ids, false); err == nil || !strings.Contains(err.Error(), "--aun-asi") {
		t.Fatalf("a dangerous one was approved without the word: %v", err)
	}
	if got := state(); strings.Contains(got, "aprobada") {
		t.Fatalf("a refused approval was kept: %s", got)
	}
	if _, err := Approve(home, ids, true); err != nil {
		t.Fatal(err)
	}
	if got := state(); got != "mcp:s aprobada, plugin:plug aprobada, skill:uno aprobada" {
		t.Fatal(got)
	}

	// The value of a variable can be a secret and does not count; .in_use is
	// written by the program that uses the plugin.
	write(".claude.json", `{"mcpServers":{"s":{"command":"npx","args":["x@1.0.0"],"env":{"LLAVE":"dos"}}}}`)
	write("p/1.0/.in_use/1", "")
	if got := state(); strings.Contains(got, "cambió") {
		t.Fatal(got)
	}
	write(".claude.json", `{"mcpServers":{"s":{"command":"npx","args":["x@1.0.1"]}}}`)
	write("p/1.0/hooks/nuevo.sh", "")
	write(".claude/skills/uno/SKILL.md", "otra")
	if got := state(); got != "mcp:s cambió, plugin:plug cambió, skill:uno cambió" {
		t.Fatal(got)
	}
	if _, err := Approve(home, []string{"000000000000"}, false); err == nil {
		t.Fatal("something never reviewed was approved")
	}
}

func TestSaveKeepsApprovalsAndForgetsOldReviews(t *testing.T) {
	home := t.TempDir()
	old := Record{ID: "vieja", Date: time.Now().Add(-40 * 24 * time.Hour)}
	if err := Save(home, Record{ID: "a", Date: time.Now()}, old); err != nil {
		t.Fatal(err)
	}
	if _, err := Approve(home, []string{"a"}, false); err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for _, id := range []string{"b", "c", "d", "a"} {
		wait.Go(func() {
			if err := Save(home, Record{ID: id, Date: time.Now()}); err != nil {
				t.Error(err)
			}
		})
	}
	wait.Wait()
	records, err := Records(home)
	if err != nil || len(records) != 4 {
		t.Fatalf("records = %+v, %v", records, err)
	}
	for _, record := range records {
		if (record.ID == "a") == record.Approved.IsZero() {
			t.Errorf("record = %+v", record)
		}
	}
	// A rule added later finds something worse: the old yes does not cover it.
	if err := Save(home, Record{ID: "a", Date: time.Now(), Verdict: Stop}); err != nil {
		t.Fatal(err)
	}
	if records, _ = Records(home); !records[len(records)-1].Approved.IsZero() {
		t.Fatal("the approval covers a worse verdict")
	}
}
