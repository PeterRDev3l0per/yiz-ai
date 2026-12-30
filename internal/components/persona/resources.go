package persona

import (
	"path/filepath"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// OutputStylePaths describes the output-style resources owned for one persona.
// Write is also the post-apply verification target. Backup may include a retired
// style because a switch removes it and must be recoverable.
type OutputStylePaths struct {
	Write  string
	Backup []string
	Remove []string
}

// OutputStyle describes the selected managed output style.
type OutputStyle struct {
	Name      string
	File      string
	AssetPath string
}

// ResourcePlan is the ephemeral managed-resource definition for one persona.
// It derives write, backup, verification, and removal paths without storing state.
type ResourcePlan struct {
	outputStyle *OutputStyle
	retired     []string
}

var managedOutputStyles = []OutputStyle{
	{Name: "Yiz", File: "yiz.md", AssetPath: "claude/output-style-yiz.md"},
	{Name: "Neutral", File: "neutral.md", AssetPath: "claude/output-style-neutral.md"},
}

// formerOutputStyleFile is where the Mexican style lived under its old name.
const formerOutputStyleFile = "gentleman.md"

// OutputStyleFiles returns every output-style file yiz-ai writes, or wrote
// under a former name, in dir.
func OutputStyleFiles(dir string) []string {
	paths := make([]string, 0, len(managedOutputStyles)+1)
	for _, style := range managedOutputStyles {
		paths = append(paths, filepath.Join(dir, style.File))
	}
	return append(paths, filepath.Join(dir, formerOutputStyleFile))
}

// ResourcePlanFor returns the managed resources selected by persona.
func ResourcePlanFor(persona model.PersonaID) ResourcePlan {
	persona = persona.Canonical()
	switch {
	case isMexicanaPersona(persona):
		return ResourcePlan{outputStyle: &managedOutputStyles[0], retired: []string{formerOutputStyleFile}}
	case persona == model.PersonaNeutral:
		return ResourcePlan{outputStyle: &managedOutputStyles[1], retired: []string{managedOutputStyles[0].File, formerOutputStyleFile}}
	default:
		return ResourcePlan{}
	}
}

// OutputStyle returns the selected output-style definition, if this persona owns one.
func (p ResourcePlan) OutputStyle() (OutputStyle, bool) {
	if p.outputStyle == nil {
		return OutputStyle{}, false
	}
	return *p.outputStyle, true
}

// OutputStylePaths derives all output-style paths for a delivery directory.
func (p ResourcePlan) OutputStylePaths(dir string) OutputStylePaths {
	if dir == "" || p.outputStyle == nil {
		return OutputStylePaths{}
	}

	paths := OutputStylePaths{
		Write:  filepath.Join(dir, p.outputStyle.File),
		Backup: OutputStyleFiles(dir),
	}
	for _, file := range p.retired {
		paths.Remove = append(paths.Remove, filepath.Join(dir, file))
	}
	return paths
}
