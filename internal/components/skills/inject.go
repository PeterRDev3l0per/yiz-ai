package skills

import (
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents"
	"github.com/PeterRDev3l0per/yiz-ai/internal/assets"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
	"github.com/PeterRDev3l0per/yiz-ai/internal/dirlink"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

// IsSDDSkill identifies retired SDD skill IDs retained for compatibility.
// They are never installed, regardless of the requested capability.
func IsSDDSkill(id model.SkillID) bool {
	return strings.HasPrefix(string(id), "sdd-")
}

// Writable leaves out the skills whose folder in skillDir is not yiz-ai's: a
// link, or a skill of the owner that has the same name.
func Writable(skillDir string, skillIDs []model.SkillID) []model.SkillID {
	return slices.DeleteFunc(slices.Clone(skillIDs), func(id model.SkillID) bool {
		dir := filepath.Join(skillDir, string(id))
		return IsLinked(dir) || IsOwners(dir)
	})
}

// IsOwners reports whether a folder named like a shipped skill holds one of the
// owner. Every version of a shipped skill names the same author, so any other
// author, or none, means that somebody else wrote it.
func IsOwners(dir string) bool {
	there, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil || strings.TrimSpace(string(there)) == "" {
		return false
	}
	shipped, err := assets.Read("skills/" + filepath.Base(dir) + "/SKILL.md")
	return err == nil && author(string(there)) != author(shipped)
}

// author returns the author that the header of a SKILL.md names.
func author(text string) string {
	lines := strings.Split(text, "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		return ""
	}
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if line == "---" {
			break
		}
		if value, ok := strings.CutPrefix(line, "author:"); ok {
			return strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return ""
}

// IsLinked reports whether path is itself a link.
func IsLinked(path string) bool { return dirlink.Is(path) }

type InjectionResult struct {
	Changed bool
	Files   []string
	Skipped []model.SkillID
	Kept    []string // The owner's skills that share a name with a shipped one.
}

// InjectWithCapability writes retained skill files for the given capability.
func InjectWithCapability(homeDir string, adapter agents.Adapter, skillIDs []model.SkillID, capability string) (InjectionResult, error) {
	if !adapter.SupportsSkills() {
		return InjectionResult{Skipped: skillIDs}, nil
	}

	skillDir := adapter.SkillsDir(homeDir)
	if skillDir == "" {
		return InjectionResult{Skipped: skillIDs}, nil
	}
	if adapter.Agent() == model.AgentCodex {
		if err := system.ValidateCodexHome(homeDir); err != nil {
			return InjectionResult{}, err
		}
	}
	result, err := InjectDirectoryWithCapability(skillDir, Writable(skillDir, skillIDs), capability)
	if err != nil {
		return InjectionResult{}, err
	}
	for _, id := range skillIDs {
		if dir := filepath.Join(skillDir, string(id)); !IsLinked(dir) && IsOwners(dir) {
			result.Kept = append(result.Kept, filepath.Join(dir, "SKILL.md"))
		}
	}
	support, err := injectSupportFiles(homeDir, adapter, skillDir, skillIDs)
	if err != nil {
		return InjectionResult{}, err
	}
	result.Changed = result.Changed || support.Changed
	result.Files = append(result.Files, support.Files...)
	return result, nil
}

type directoryAsset struct {
	source      string
	destination string
}

// DirectoryPaths returns every file that directory injection may write.
func DirectoryPaths(skillDir string, skillIDs []model.SkillID, capability string) ([]string, error) {
	entries, _, err := directoryAssets(skillDir, skillIDs, capability)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		paths = append(paths, entry.destination)
	}
	return paths, nil
}

func directoryAssets(skillDir string, skillIDs []model.SkillID, capability string) ([]directoryAsset, []model.SkillID, error) {
	var result []directoryAsset
	var skipped []model.SkillID
	for _, id := range skillIDs {
		if IsSDDSkill(id) {
			continue
		}
		embedDir := "skills/" + string(id)
		entries, err := fs.ReadDir(assets.FS, embedDir)
		if err != nil {
			log.Printf("skills: skipping %q — embedded asset not found: %v", id, err)
			skipped = append(skipped, id)
			continue
		}
		if len(entries) == 0 {
			return nil, nil, fmt.Errorf("skill %q: embedded directory exists but is empty — build may be corrupt", id)
		}
		err = fs.WalkDir(assets.FS, embedDir, func(source string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			relative, err := filepath.Rel(filepath.FromSlash(embedDir), filepath.FromSlash(source))
			if err != nil {
				return fmt.Errorf("resolve relative path for %q: %w", source, err)
			}
			result = append(result, directoryAsset{source: source, destination: filepath.Join(skillDir, string(id), relative)})
			return nil
		})
		if err != nil {
			return nil, nil, fmt.Errorf("skill %q: enumerate embedded directory: %w", id, err)
		}
	}
	return result, skipped, nil
}

// InjectDirectoryWithCapability writes skills directly to an already-selected
// skills directory. Operation-level compatibility refreshes use this to avoid
// routing the shared directory through every selected agent adapter.
func InjectDirectoryWithCapability(skillDir string, skillIDs []model.SkillID, capability string) (InjectionResult, error) {
	return InjectDirectoryWithCapabilityWithWriter(skillDir, skillIDs, capability, filemerge.WriteFileAtomic)
}

// InjectDirectoryWithWriter refreshes the shared ~/.agents/skills
// compatibility root with a caller-selected writer, keeping its
// physical-directory contract. Besides the selected skills it writes the
// skills/_shared references, because every runtime reads this root (#4471).
func InjectDirectoryWithWriter(skillDir string, skillIDs []model.SkillID, writeFile func(string, []byte, fs.FileMode) (filemerge.WriteResult, error)) (InjectionResult, error) {
	result, err := InjectDirectoryWithCapabilityWithWriter(skillDir, skillIDs, "", writeFile)
	if err != nil {
		return InjectionResult{}, err
	}
	shared, err := injectSharedReferences(skillDir, writeFile)
	if err != nil {
		return InjectionResult{}, err
	}
	result.Changed = result.Changed || shared.Changed
	result.Files = append(result.Files, shared.Files...)
	return result, nil
}

// InjectDirectoryWithCapabilityWithWriter writes skills with a caller-selected writer.
func InjectDirectoryWithCapabilityWithWriter(skillDir string, skillIDs []model.SkillID, capability string, writeFile func(string, []byte, fs.FileMode) (filemerge.WriteResult, error)) (InjectionResult, error) {
	entries, skipped, err := directoryAssets(skillDir, skillIDs, capability)
	if err != nil {
		return InjectionResult{}, err
	}
	result := InjectionResult{Files: make([]string, 0, len(entries)), Skipped: skipped}
	for _, entry := range entries {
		content, err := assets.Read(entry.source)
		if err != nil {
			return InjectionResult{}, fmt.Errorf("read %q: %w", entry.source, err)
		}
		if len(content) == 0 {
			return InjectionResult{}, fmt.Errorf("embedded asset %q is empty", entry.source)
		}
		if capability != "" {
			content = extractModelSection(content, capability)
		}
		writeResult, err := writeFile(entry.destination, []byte(content), 0o644)
		if err != nil {
			return InjectionResult{}, fmt.Errorf("write %q: %w", entry.destination, err)
		}
		result.Changed = result.Changed || writeResult.Changed
		result.Files = append(result.Files, entry.destination)
	}
	return result, nil
}

// Inject writes the embedded SKILL.md files for each requested skill
// to the correct directory for the given agent adapter.
//
// The skills directory is determined by adapter.SkillsDir(), removing
// the need for any agent-specific switch statements.
//
// Retired SDD skill IDs are skipped; they cannot be restored by explicit selection.
//
// Individual skill failures (e.g., missing embedded asset) are logged
// and skipped rather than aborting the entire operation.
func Inject(homeDir string, adapter agents.Adapter, skillIDs []model.SkillID) (InjectionResult, error) {
	return InjectWithCapability(homeDir, adapter, skillIDs, "")
}

// SkillPathForAgent returns the filesystem path where a skill file would be written.
func SkillPathForAgent(homeDir string, adapter agents.Adapter, id model.SkillID) string {
	skillDir := adapter.SkillsDir(homeDir)
	if skillDir == "" {
		return ""
	}
	return filepath.Join(skillDir, string(id), "SKILL.md")
}

// extractModelSection extracts the section matching the given capability
// ("capable" or "small") from content containing <!-- section:model-capable -->
// and <!-- section:model-small --> markers. If no matching section is found,
// the full content is returned.
func extractModelSection(content, capability string) string {
	return filemerge.ExtractHTMLCommentSection(content, "model-"+capability)
}
