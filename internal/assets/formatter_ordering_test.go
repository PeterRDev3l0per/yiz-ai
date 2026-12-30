package assets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/versions"
)

func TestSDDOrchestratorsRequireSafeFormatterOrdering(t *testing.T) {
	shared := MustRead("skills/_shared/odd-orchestrator-sections.md")
	for _, required := range []string{
		"Final source-mutating normalization (formatters, generators, fixers) happens before functional verification.",
		"only check-only formatting, typechecking, and tests may run",
		"any byte, path, or mode change after verification requires re-running the affected checks",
	} {
		if !strings.Contains(shared, required) {
			t.Errorf("shared checking contract missing formatter ordering %q", required)
		}
	}
}

func TestArchOpenCodeProvisioningRunsPublishedRepairBeforeVersionCheck(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "e2e", "Dockerfile.arch"))
	if err != nil {
		t.Fatal(err)
	}
	required := "RUN npm install --global opencode-ai@" + versions.OpenCode + " && \\\n" +
		"    (cd \"$(npm root --global)/opencode-ai\" && node postinstall.mjs) && \\\n" +
		"    opencode_version=\"$(opencode --version)\" && \\\n" +
		"    test \"$opencode_version\" = \"" + versions.OpenCode + "\" && \\\n"
	if !strings.Contains(string(data), required) {
		t.Fatal("Arch must run the package-published postinstall repair in its package directory and fail closed on the pinned version before installing other runtimes")
	}
}
