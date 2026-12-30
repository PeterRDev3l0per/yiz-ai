//go:build !windows

package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// yiz-brain and Engram must run side by side: no command of yiz-brain may write
// to Engram's data folder, project folder, plugin files or agent entries.
func TestYizBrainNeverWritesToEngramPaths(t *testing.T) {
	binary := buildCompatibilityBinary(t)
	home, project, tools := t.TempDir(), t.TempDir(), t.TempDir()
	engramOwned := []string{
		filepath.Join(home, ".engram", "engram.db"),
		filepath.Join(home, ".engram", "serve.pid"),
		filepath.Join(home, ".claude", "plugins", "cache", "engram", "engram", "plugin.json"),
		filepath.Join(home, ".claude", "plugins", "marketplaces", "engram", "marketplace.json"),
		filepath.Join(home, ".config", "opencode", "plugins", "engram.ts"),
		filepath.Join(project, ".engram", "config.json"),
		filepath.Join(project, ".engram", "manifest.json"),
	}
	for _, path := range engramOwned {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(`{"owner":"engram"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	openCodeConfig := filepath.Join(home, ".config", "opencode", "opencode.json")
	if err := os.WriteFile(openCodeConfig, []byte(`{"mcp":{"engram":{"type":"local","command":["engram","mcp"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := filepath.Join(tools, "calls.log")
	for _, name := range []string{"claude", "codex"} {
		script := fmt.Sprintf("#!/bin/sh\necho %s \"$@\" >> %q\n", name, calls)
		if err := os.WriteFile(filepath.Join(tools, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("git", "-C", project, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}

	snapshot := func() map[string]string {
		files := map[string]string{}
		for _, root := range []string{filepath.Join(home, ".engram"), filepath.Join(project, ".engram"), filepath.Join(home, ".claude", "plugins")} {
			err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return err
				}
				data, err := os.ReadFile(path)
				files[path] = fmt.Sprintf("%x", sha256.Sum256(data))
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, path := range engramOwned {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			files[path] = fmt.Sprintf("%x", sha256.Sum256(data))
		}
		return files
	}
	before := snapshot()

	env := []string{"HOME=" + home, "PATH=" + tools + string(os.PathListSeparator) + os.Getenv("PATH"), "TMPDIR=" + t.TempDir()}
	run := func(stdin string, args ...string) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		cmd.Dir, cmd.Env, cmd.Stdin = project, env, strings.NewReader(stdin)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("yiz-brain %v: %v\n%s", args, err, out)
		}
	}
	run("", "init")
	run("", "save", "title", "content")
	run("", "search", "content")
	run("", "sync")
	run(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`+"\n", "mcp")
	run("n\n", "setup", "claude-code")
	run("n\n", "setup", "codex")
	run("n\n", "setup", "opencode")

	after := snapshot()
	if fmt.Sprint(before) != fmt.Sprint(after) {
		t.Fatalf("Engram files changed:\nbefore %v\nafter  %v", before, after)
	}
	log, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(log), "\n") {
		if strings.Contains(strings.ToLower(strings.ReplaceAll(line, home, "")), "engram") {
			t.Fatalf("agent CLI call touches Engram: %s", line)
		}
	}
	data, err := os.ReadFile(openCodeConfig)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		MCP map[string]json.RawMessage `json:"mcp"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if _, ok := config.MCP["engram"]; !ok || config.MCP["yiz-brain"] == nil {
		t.Fatalf("opencode MCP entries = %s, want engram preserved and yiz-brain added", data)
	}
}
