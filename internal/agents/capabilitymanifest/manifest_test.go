package capabilitymanifest

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestCanonicalImplementationRoutingBoundaries(t *testing.T) {
	t.Parallel()

	got := CanonicalImplementationRouting()
	want := ImplementationRoutingFacts{
		DirectInline: DirectInlineFacts{
			MaxEvidenceBatches:                       1,
			MaxEvidenceCalls:                         3,
			ApproxEvidenceTokens:                     10000,
			EvidenceMustUseBoundedRanges:             true,
			MaxMechanicalWriteFiles:                  1,
			MechanicalWriteMustBeAlreadyUnderstood:   true,
			MechanicalWriteMustNotRequireResearch:    true,
			MechanicalWriteMustNotHaveOpenDesignWork: true,
		},
		DelegatedDirect: DelegatedDirectFacts{
			ApproxSequentialLookupLimit:    5,
			DelegateWhenLongSessionMapping: true,
			ApproxHandoffTokens:            2000,
			MaxParentSpotChecks:            1,
			ApproxParentContextTokens:      150000,
			ContextBackstopIsAdvisory:      true,
			WriterMinNonTrivialFiles:       2,
			DelegateWhenReadPreparesWrite:  true,
			DelegateWhenBroadResearch:      true,
		},
		SDD: SDDProposalFacts{
			ProposeWhenSubstantialOrAmbiguous:     true,
			DurableArtifactsMustReduceUncertainty: true,
			SelectionPolicy:                       SDDSelectionExplicitRequestOrAcceptedProposal,
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CanonicalImplementationRouting() = %#v, want %#v", got, want)
	}
}

func TestManifestRejectsWeakenedRoutingFacts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		weaken func(*AgentCapabilityManifest)
	}{
		{
			name: "legacy minimum file count is rejected",
			weaken: func(manifest *AgentCapabilityManifest) {
				manifest.ImplementationRouting.DirectInline.MinUnderstandingFiles = 1
			},
		},
		{
			name: "legacy maximum file count is rejected",
			weaken: func(manifest *AgentCapabilityManifest) {
				manifest.ImplementationRouting.DirectInline.MaxUnderstandingFiles = 4
			},
		},
		{
			name: "legacy mapping file count is rejected",
			weaken: func(manifest *AgentCapabilityManifest) {
				manifest.ImplementationRouting.DelegatedDirect.MappingMinUnderstandingFiles = 5
			},
		},
		{
			name:   "multiple inline batches",
			weaken: func(m *AgentCapabilityManifest) { m.ImplementationRouting.DirectInline.MaxEvidenceBatches = 2 },
		},
		{
			name:   "four inline calls",
			weaken: func(m *AgentCapabilityManifest) { m.ImplementationRouting.DirectInline.MaxEvidenceCalls = 4 },
		},
		{
			name:   "larger inline evidence",
			weaken: func(m *AgentCapabilityManifest) { m.ImplementationRouting.DirectInline.ApproxEvidenceTokens = 20000 },
		},
		{
			name: "unbounded reads",
			weaken: func(m *AgentCapabilityManifest) {
				m.ImplementationRouting.DirectInline.EvidenceMustUseBoundedRanges = false
			},
		},
		{
			name: "longer sequential exploration",
			weaken: func(m *AgentCapabilityManifest) {
				m.ImplementationRouting.DelegatedDirect.ApproxSequentialLookupLimit = 6
			},
		},
		{
			name: "long-session mapping stays inline",
			weaken: func(m *AgentCapabilityManifest) {
				m.ImplementationRouting.DelegatedDirect.DelegateWhenLongSessionMapping = false
			},
		},
		{
			name:   "larger mapper handoff",
			weaken: func(m *AgentCapabilityManifest) { m.ImplementationRouting.DelegatedDirect.ApproxHandoffTokens = 10000 },
		},
		{
			name:   "parent repeats mapped evidence",
			weaken: func(m *AgentCapabilityManifest) { m.ImplementationRouting.DelegatedDirect.MaxParentSpotChecks = 2 },
		},
		{
			name: "later context backstop",
			weaken: func(m *AgentCapabilityManifest) {
				m.ImplementationRouting.DelegatedDirect.ApproxParentContextTokens = 200000
			},
		},
		{
			name: "claims mechanical context enforcement",
			weaken: func(m *AgentCapabilityManifest) {
				m.ImplementationRouting.DelegatedDirect.ContextBackstopIsAdvisory = false
			},
		},
		{
			name:   "multiple mechanical write files",
			weaken: func(m *AgentCapabilityManifest) { m.ImplementationRouting.DirectInline.MaxMechanicalWriteFiles = 2 },
		},
		{
			name: "mechanical write not already understood",
			weaken: func(m *AgentCapabilityManifest) {
				m.ImplementationRouting.DirectInline.MechanicalWriteMustBeAlreadyUnderstood = false
			},
		},
		{
			name: "mechanical write requires research",
			weaken: func(m *AgentCapabilityManifest) {
				m.ImplementationRouting.DirectInline.MechanicalWriteMustNotRequireResearch = false
			},
		},
		{
			name: "mechanical write has open design work",
			weaken: func(m *AgentCapabilityManifest) {
				m.ImplementationRouting.DirectInline.MechanicalWriteMustNotHaveOpenDesignWork = false
			},
		},
		{
			name: "writer starts after two non-trivial files",
			weaken: func(manifest *AgentCapabilityManifest) {
				manifest.ImplementationRouting.DelegatedDirect.WriterMinNonTrivialFiles = 3
			},
		},
		{
			name: "read preparing write no longer delegates",
			weaken: func(manifest *AgentCapabilityManifest) {
				manifest.ImplementationRouting.DelegatedDirect.DelegateWhenReadPreparesWrite = false
			},
		},
		{
			name: "broad research no longer delegates",
			weaken: func(manifest *AgentCapabilityManifest) {
				manifest.ImplementationRouting.DelegatedDirect.DelegateWhenBroadResearch = false
			},
		},
		{
			name: "substantial ambiguity no longer proposes SDD",
			weaken: func(manifest *AgentCapabilityManifest) {
				manifest.ImplementationRouting.SDD.ProposeWhenSubstantialOrAmbiguous = false
			},
		},
		{
			name: "SDD proposal need not reduce durable uncertainty",
			weaken: func(manifest *AgentCapabilityManifest) {
				manifest.ImplementationRouting.SDD.DurableArtifactsMustReduceUncertainty = false
			},
		},
		{
			name: "SDD selection bypasses explicit consent",
			weaken: func(manifest *AgentCapabilityManifest) {
				manifest.ImplementationRouting.SDD.SelectionPolicy = "automatic"
			},
		},
	}

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			manifest := MustForAgent(model.AgentClaudeCode)
			test.weaken(&manifest)
			if err := manifest.Validate(); err == nil {
				t.Fatal("Validate() = nil, want non-canonical routing rejection")
			}
		})
	}
}

func TestEveryManifestKeepsWorkRoutingDormantAndHashesCanonically(t *testing.T) {
	t.Parallel()

	const wantRoutingDigest = "sha256:1c343ca2792be730e02b35f1655a19884a2672dc0d2915ef2afb33b6ac01bc1c"
	// Digests pin the four providers with an enforceable fresh-reviewer
	// boundary: Claude Code's generated reviewer has no live tools, OpenCode
	// relays one ordinary task through Go-owned admission, Codex's provider
	// subprocess reaches the same contract, and gentle-pi's host relay
	// forwards the Go-issued opaque task to a fresh locked-down pi
	// subprocess (gentle-pi#311, gentle-ai#3249).
	wantManifestDigests := map[model.AgentID]string{

		model.AgentClaudeCode: "sha256:17ed886de3d413bccab07cbabf5d312058f20f285d238dd7180a1b63bea0486e",
		model.AgentCodex:      "sha256:b9baabdbee86627897bf440b806b77f15d65ffe277fd01727748751de139edf4",

		model.AgentGeminiCLI: "sha256:945b8bb7e08b9f05352ad431690ce9c5924da09c9e5ab9140b58400e2edb1cf5",

		model.AgentOpenCode: "sha256:457863a74349080ab1b259c77167e1cdb37dd4f9c47393068fa09e952aa35b7b",
	}

	for agent, wantDigest := range wantManifestDigests {
		agent := agent
		wantDigest := wantDigest
		t.Run(string(agent), func(t *testing.T) {
			t.Parallel()

			manifest := MustForAgent(agent)
			if err := manifest.Validate(); err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
			if manifest.Contracts.WorkRoutingV1.Exposure != ContractExposureDormant {
				t.Fatalf("work-routing exposure = %q, want %q", manifest.Contracts.WorkRoutingV1.Exposure, ContractExposureDormant)
			}
			if manifest.Advertises(ContractWorkRoutingV1) {
				t.Fatal("work-routing must remain unadvertised before final activation")
			}
			payload, err := manifest.CanonicalJSON()
			if err != nil {
				t.Fatalf("CanonicalJSON() error = %v", err)
			}
			// Keep the v1 capability envelope and adapter claims, but never
			// serialize the retired file-count policy as active routing facts.
			for _, retired := range []string{"minUnderstandingFiles", "maxUnderstandingFiles", "mappingMinUnderstandingFiles"} {
				if strings.Contains(string(payload), retired) {
					t.Errorf("canonical JSON retains %s", retired)
				}
			}
			if manifest.SchemaVersion != SchemaV1 {
				t.Error("routing update changed capability schema")
			}
			var roundTrip AgentCapabilityManifest
			if err := json.Unmarshal(payload, &roundTrip); err != nil {
				t.Fatalf("Unmarshal(CanonicalJSON()) error = %v", err)
			}
			if roundTrip != manifest {
				t.Fatalf("canonical JSON round trip = %#v, want %#v", roundTrip, manifest)
			}

			gotDigest, err := roundTrip.Digest()
			if err != nil {
				t.Fatalf("Digest() error = %v", err)
			}
			if gotDigest != wantDigest {
				t.Fatalf("Digest() = %q, want %q", gotDigest, wantDigest)
			}

			gotRoutingDigest, err := manifest.RoutingDigest()
			if err != nil {
				t.Fatalf("RoutingDigest() error = %v", err)
			}
			if gotRoutingDigest != wantRoutingDigest {
				t.Fatalf("RoutingDigest() = %q, want %q", gotRoutingDigest, wantRoutingDigest)
			}
		})
	}
}

// TestEveryManifestDigestStaysByteStable pins every non-Pi row at the
// evidence-budget routing baseline .
func TestEveryManifestDigestStaysByteStable(t *testing.T) {
	t.Parallel()

	wantNonPiDigests := map[model.AgentID]string{

		model.AgentClaudeCode: "sha256:17ed886de3d413bccab07cbabf5d312058f20f285d238dd7180a1b63bea0486e",
		model.AgentCodex:      "sha256:b9baabdbee86627897bf440b806b77f15d65ffe277fd01727748751de139edf4",

		model.AgentGeminiCLI: "sha256:945b8bb7e08b9f05352ad431690ce9c5924da09c9e5ab9140b58400e2edb1cf5",

		model.AgentOpenCode: "sha256:457863a74349080ab1b259c77167e1cdb37dd4f9c47393068fa09e952aa35b7b",
	}

	nonPiAgents := make([]model.AgentID, 0, len(wantNonPiDigests))
	for agent := range wantNonPiDigests {
		nonPiAgents = append(nonPiAgents, agent)
	}

	if got := len(nonPiAgents); got != 4 {
		t.Fatalf("want 4 agents, got %d", got)
	}

	for _, agent := range nonPiAgents {
		agent := agent
		wantDigest := wantNonPiDigests[agent]
		t.Run(string(agent), func(t *testing.T) {
			t.Parallel()

			manifest := MustForAgent(agent)
			gotDigest, err := manifest.Digest()
			if err != nil {
				t.Fatalf("Digest() error = %v", err)
			}
			if gotDigest != wantDigest {
				t.Fatalf("Digest() = %q, want %q (byte-stable contract)", gotDigest, wantDigest)
			}
		})
	}
}

func TestForAgentRejectsUnknownAgent(t *testing.T) {
	t.Parallel()

	_, err := ForAgent(model.AgentID("unknown"))
	if !errors.Is(err, ErrUnsupportedAgent) {
		t.Fatalf("ForAgent() error = %v, want ErrUnsupportedAgent", err)
	}
}
