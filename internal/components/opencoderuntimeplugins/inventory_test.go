package opencoderuntimeplugins

import (
	"reflect"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestManagedOpenCodePluginInventory(t *testing.T) {
	for _, tc := range []struct {
		name     string
		agent    model.AgentID
		managed  []string
		eligible bool
	}{
		{"OpenCode", model.AgentOpenCode, []string{"model-variants.ts", "skill-registry.ts"}, true},

		{"Claude", model.AgentClaudeCode, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ManagedPluginNames(tc.agent); !reflect.DeepEqual(got, tc.managed) {
				t.Errorf("managed = %v, want %v", got, tc.managed)
			}
			if got := AgentReceivesManagedOpenCodePlugins(tc.agent); got != tc.eligible {
				t.Errorf("eligible = %v, want %v", got, tc.eligible)
			}
		})
	}
	if got := ManagedOpenCodePluginNames(); !reflect.DeepEqual(got, []string{"model-variants.ts", "skill-registry.ts"}) {
		t.Errorf("default inventory = %v", got)
	}
}
