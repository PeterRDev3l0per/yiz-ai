package agentguidance

import (
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/assets"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
)

// RemoteAuthorizationSectionID names the managed section that carries the
// behavioral boundary inside a guidance carrier.
const RemoteAuthorizationSectionID = "remote-authorization"

// InjectRemoteAuthorization projects the canonical behavioral boundaries, the
// security rules and the one for remote work, into a prompt without changing
// native permissions. Repeated projection is a no-op.
// Executor integrations can reuse it without importing coordinator routing.
func InjectRemoteAuthorization(prompt string) string {
	contract := strings.TrimSpace(assets.MustRead("generic/security-contract.md")) + "\n\n" +
		strings.TrimSpace(assets.MustRead("generic/remote-authorization-contract.md"))
	return filemerge.InjectMarkdownSection(prompt, RemoteAuthorizationSectionID, contract)
}
