package antigravityrules

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/antigravity"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
)

// ownedRule is the only name shape Publish writes, and managedHeader starts
// each file, so cleaning never touches a rule of the user.
var (
	ownedRule     = regexp.MustCompile(`^yiz-ai-\d{2}-[A-Za-z0-9_.-]+\.md$`)
	managedHeader = regexp.MustCompile(`\A---\ntrigger: (always_on|model_decision\ndescription: "[^"\\\n]*")\n---\n`)
)

// StagingPath is the file where every writer of yiz-ai adds its section.
func StagingPath(baseDir string) string { return antigravity.NewAdapter().SystemPromptFile(baseDir) }

// RulesDir is where Antigravity reads the global rules.
func RulesDir(baseDir string) string {
	return filepath.Join(antigravity.NewAdapter().GlobalConfigDir(baseDir), "rules")
}

// Publish writes the staged guidance as rules and removes the ones it no longer
// needs. Without guidance it removes them all. It returns what it changed.
func Publish(baseDir string) ([]string, error) {
	staging, err := os.ReadFile(StagingPath(baseDir))
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("read Antigravity guidance: %w", err)
	}
	var changed []string
	wanted := map[string]bool{}
	for _, rule := range Render(string(staging)) {
		path := filepath.Join(RulesDir(baseDir), rule.Name)
		wanted[path] = true
		write, err := filemerge.WriteFileAtomic(path, []byte(rule.Content), 0o644)
		if err != nil {
			return changed, fmt.Errorf("write Antigravity rule %q: %w", path, err)
		}
		if write.Changed {
			changed = append(changed, path)
		}
	}
	owned, err := ownedPaths(baseDir)
	if err != nil {
		return changed, err
	}
	for _, path := range owned {
		if wanted[path] {
			continue
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return changed, fmt.Errorf("remove stale Antigravity rule %q: %w", path, err)
		}
		changed = append(changed, path)
	}
	return changed, nil
}

func ownedPaths(baseDir string) ([]string, error) {
	entries, err := os.ReadDir(RulesDir(baseDir))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read Antigravity rules: %w", err)
	}
	var paths []string
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !ownedRule.MatchString(entry.Name()) {
			continue
		}
		path := filepath.Join(RulesDir(baseDir), entry.Name())
		content, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read Antigravity rule %q: %w", path, err)
		}
		if managedHeader.Match(content) {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// ManagedPaths lists what Publish may write or remove, for the backup. Publish
// itself reports what cannot be read.
func ManagedPaths(baseDir string) []string {
	paths, _ := ownedPaths(baseDir)
	staging, _ := os.ReadFile(StagingPath(baseDir))
	for _, rule := range Render(string(staging)) {
		if path := filepath.Join(RulesDir(baseDir), rule.Name); !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}
	return append(paths, StagingPath(baseDir))
}
