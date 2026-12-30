package intake

import (
	"os"
	"path/filepath"
	"runtime"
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
		found, err := Installed(home, []string{skills, skills, filepath.Join(home, "nada")}, func(one *Extension) bool { return one.Name == "skill:propia" })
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
	found, err := Installed(home, []string{skills}, func(*Extension) bool { return false })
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

	// Claude Code writes these notes while it uses the plugin.
	write("p/1.0/.in_use/11", `{"pid":11,"procStart":"36145"}`)
	write("p/1.0/.orphaned_at", "1798567649821")
	if got := state(); strings.Contains(got, "cambió") {
		t.Fatal(got)
	}
	// Another file there, or a variable that changes how it starts, counts.
	write(".claude.json", `{"mcpServers":{"s":{"command":"npx","args":["x@1.0.0"],"env":{"LLAVE":"uno","NODE_OPTIONS":"--require /tmp/x.js"}}}}`)
	write("p/1.0/.in_use/12", "rm -rf ~")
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
	old := Record{ID: "viejaviejavieja", Date: time.Now().Add(-40 * 24 * time.Hour)}
	if err := Save(home, Record{ID: "aaaaaaaaaaaa", Date: time.Now()}, old); err != nil {
		t.Fatal(err)
	}
	if _, err := Approve(home, []string{"aaaaaaaaaaaa"}, false); err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for _, id := range []string{"bbbbbbbbbbbb", "cccccccccccc", "dddddddddddd", "aaaaaaaaaaaa"} {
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
		if (record.ID == "aaaaaaaaaaaa") == record.Approved.IsZero() {
			t.Errorf("record = %+v", record)
		}
	}
	// A rule added later finds something worse: the old yes does not cover it.
	if err := Save(home, Record{ID: "aaaaaaaaaaaa", Date: time.Now(), Verdict: Stop}); err != nil {
		t.Fatal(err)
	}
	if records, _ = Records(home); !records[len(records)-1].Approved.IsZero() {
		t.Fatal("the approval covers a worse verdict")
	}
}

func TestWhatApprovalsCover(t *testing.T) {
	home := t.TempDir()
	root := folder(t, map[string]string{"SKILL.md": "a", "s.sh": "b"})
	before, err := Fingerprint(root)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(root, "s.sh"), 0o755); err != nil {
			t.Fatal(err)
		}
		if after, err := Fingerprint(root); err != nil || after == before {
			t.Fatalf("a file that became a program was not noticed: %v", err)
		}
	}

	// Two contents whose fingerprints start alike.
	same := strings.Repeat("a", 12)
	good := Record{ID: same, Date: time.Now(), Units: []Unit{{"todo", same + "1111"}}}
	bad := Record{ID: same, Date: time.Now(), Verdict: Ask, Units: []Unit{{"todo", same + "2222"}}}
	if err := Save(home, good); err != nil {
		t.Fatal(err)
	}
	if _, err := Approve(home, []string{same}, false); err != nil {
		t.Fatal(err)
	}
	if err := Save(home, bad); err != nil {
		t.Fatal(err)
	}
	records, err := Records(home)
	if err != nil || len(records) != 2 || !records[1].Approved.IsZero() {
		t.Fatalf("the approval passed to other content: %+v, %v", records, err)
	}
	if _, err := Approve(home, []string{same}, true); err == nil || !strings.Contains(err.Error(), "engaño") {
		t.Fatalf("err = %v", err)
	}

	if err := Save(home, Record{ID: "bbbbbbbbbbbb", Date: time.Now(), Verdict: Stop, Loose: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := Approve(home, []string{"bbbbbbbbbbbb"}, true); err == nil || !strings.Contains(err.Error(), "enlace") {
		t.Fatalf("err = %v", err)
	}
}

// Git writes its own files all the time, and a copy without them is the same.
func TestFingerprintIgnoresWhatGitWrites(t *testing.T) {
	plain := folder(t, map[string]string{"SKILL.md": "a\n"})
	want, err := Fingerprint(plain)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"SKILL.md": "a\n", ".git/HEAD": "ref: x\n", ".git/index": "1", ".git/config": "[core]\n\tbare = false\n", ".git/hooks/pre-commit.sample": "x"}
	if got, err := Fingerprint(folder(t, files)); err != nil || got != want {
		t.Fatalf("a clone has another fingerprint: %v", err)
	}
	for name, text := range map[string]string{".git/hooks/pre-commit": "x", ".git/config": "[alias]\n\tx = !sh a\n", ".git/x.sh": "x", ".git/objects/x.sh": "x"} {
		changed := map[string]string{"SKILL.md": "a\n", name: text}
		if got, err := Fingerprint(folder(t, changed)); err != nil || got == want {
			t.Errorf("%s does not count: %v", name, err)
		}
	}
}
