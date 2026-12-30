package planner

import (
	"reflect"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// TestResolverSkillsAloneResolvesWithoutSDDOrBrain guards #3554: selecting
// only the Skills component must not force-install SDD (and transitively
// yiz-brain). Standalone skill files have no hard dependency on SDD; the
// SDD-authored skills are installed by the SDD component itself.
//
// This test replaces the old TestResolverAddsMissingDependenciesInOrder,
// which encoded the previous (buggy) expansion of Skills into
// [yiz-brain, SDD, Skills].
func TestResolverSkillsAloneResolvesWithoutSDDOrBrain(t *testing.T) {
	resolver := NewResolver(MVPGraph())

	selection := model.Selection{
		Agents:     []model.AgentID{model.AgentClaudeCode, model.AgentOpenCode},
		Components: []model.ComponentID{model.ComponentSkills},
	}

	plan, err := resolver.Resolve(selection)
	if err != nil {
		t.Fatalf("Resolve() returned error: %v", err)
	}

	if !reflect.DeepEqual(plan.Agents, []model.AgentID{model.AgentClaudeCode, model.AgentOpenCode}) {
		t.Fatalf("Resolve() agents = %v", plan.Agents)
	}

	if !reflect.DeepEqual(plan.OrderedComponents, []model.ComponentID{model.ComponentSkills}) {
		t.Fatalf("Resolve() ordered components = %v, want [skills] only", plan.OrderedComponents)
	}

	if len(plan.AddedDependencies) != 0 {
		t.Fatalf("Resolve() added dependencies = %v, want none", plan.AddedDependencies)
	}
}

// TestResolverSDDAloneStillPullsBrain guards that removing Skills' hard
// dependency on SDD did not weaken SDD's own dependency on yiz-brain.
func TestResolverSDDAloneStillPullsBrain(t *testing.T) {
	resolver := NewResolver(MVPGraph())

	selection := model.Selection{
		Components: []model.ComponentID{model.ComponentSDD},
	}

	plan, err := resolver.Resolve(selection)
	if err != nil {
		t.Fatalf("Resolve() returned error: %v", err)
	}

	if !reflect.DeepEqual(plan.OrderedComponents, []model.ComponentID{model.ComponentBrain, model.ComponentSDD}) {
		t.Fatalf("Resolve() ordered components = %v, want [yiz-brain, sdd]", plan.OrderedComponents)
	}

	if !reflect.DeepEqual(plan.AddedDependencies, []model.ComponentID{model.ComponentBrain}) {
		t.Fatalf("Resolve() added dependencies = %v, want [yiz-brain]", plan.AddedDependencies)
	}
}

// TestResolverSkillsAndSDDBothSelectedDeterministicOrderNoDuplicates guards a
// #3554 review finding: dropping Skills' hard dependency on SDD must not
// regress selecting both together — order stays deterministic, once each.
func TestResolverSkillsAndSDDBothSelectedDeterministicOrderNoDuplicates(t *testing.T) {
	resolver := NewResolver(MVPGraph())
	selection := model.Selection{
		Components: []model.ComponentID{model.ComponentSkills, model.ComponentSDD},
	}

	plan, err := resolver.Resolve(selection)
	if err != nil {
		t.Fatalf("Resolve() returned error: %v", err)
	}

	want := []model.ComponentID{model.ComponentBrain, model.ComponentSDD, model.ComponentSkills}
	if !reflect.DeepEqual(plan.OrderedComponents, want) {
		t.Fatalf("Resolve() ordered components = %v, want %v (sdd before skills, no duplicates)", plan.OrderedComponents, want)
	}
}

func TestResolverPersonaOrderedBeforeBrainAndSDDWhenSelected(t *testing.T) {
	resolver := NewResolver(MVPGraph())

	selection := model.Selection{
		Components: []model.ComponentID{model.ComponentPersona, model.ComponentSDD},
	}

	plan, err := resolver.Resolve(selection)
	if err != nil {
		t.Fatalf("Resolve() returned error: %v", err)
	}

	if !reflect.DeepEqual(plan.OrderedComponents, []model.ComponentID{model.ComponentPersona, model.ComponentBrain, model.ComponentSDD}) {
		t.Fatalf("Resolve() ordered components = %v", plan.OrderedComponents)
	}

	if !reflect.DeepEqual(plan.AddedDependencies, []model.ComponentID{model.ComponentBrain}) {
		t.Fatalf("Resolve() added dependencies = %v", plan.AddedDependencies)
	}
}

func TestResolverBrainOnlyDoesNotForcePersona(t *testing.T) {
	resolver := NewResolver(MVPGraph())

	selection := model.Selection{
		Components: []model.ComponentID{model.ComponentBrain},
	}

	plan, err := resolver.Resolve(selection)
	if err != nil {
		t.Fatalf("Resolve() returned error: %v", err)
	}

	if !reflect.DeepEqual(plan.OrderedComponents, []model.ComponentID{model.ComponentBrain}) {
		t.Fatalf("Resolve() ordered components = %v", plan.OrderedComponents)
	}

	if len(plan.AddedDependencies) != 0 {
		t.Fatalf("Resolve() added dependencies = %v, want none", plan.AddedDependencies)
	}
}

func TestResolverSDDOnlyDoesNotForcePersona(t *testing.T) {
	resolver := NewResolver(MVPGraph())

	selection := model.Selection{
		Components: []model.ComponentID{model.ComponentSDD},
	}

	plan, err := resolver.Resolve(selection)
	if err != nil {
		t.Fatalf("Resolve() returned error: %v", err)
	}

	for _, dep := range plan.AddedDependencies {
		if dep == model.ComponentPersona {
			t.Fatalf("SDD-only selection should NOT force Persona, got AddedDependencies=%v", plan.AddedDependencies)
		}
	}
}

func TestResolverPersonaAndBrainWithoutSDD(t *testing.T) {
	resolver := NewResolver(MVPGraph())

	selection := model.Selection{
		Components: []model.ComponentID{model.ComponentPersona, model.ComponentBrain},
	}

	plan, err := resolver.Resolve(selection)
	if err != nil {
		t.Fatalf("Resolve() returned error: %v", err)
	}

	if !reflect.DeepEqual(plan.OrderedComponents, []model.ComponentID{model.ComponentPersona, model.ComponentBrain}) {
		t.Fatalf("Resolve() ordered components = %v, want [persona, yiz-brain]", plan.OrderedComponents)
	}

	if len(plan.AddedDependencies) != 0 {
		t.Fatalf("Resolve() added dependencies = %v, want none", plan.AddedDependencies)
	}
}

func TestResolverExcludesUnsupportedAgents(t *testing.T) {
	resolver := NewResolver(MVPGraph())

	selection := model.Selection{
		Agents: []model.AgentID{model.AgentClaudeCode, model.AgentID("unknown-agent")},
	}

	plan, err := resolver.Resolve(selection)
	if err != nil {
		t.Fatalf("Resolve() returned error: %v", err)
	}

	if !reflect.DeepEqual(plan.Agents, []model.AgentID{model.AgentClaudeCode}) {
		t.Fatalf("Resolve() agents = %v", plan.Agents)
	}

	if !reflect.DeepEqual(plan.UnsupportedAgents, []model.AgentID{model.AgentID("unknown-agent")}) {
		t.Fatalf("Resolve() unsupported agents = %v", plan.UnsupportedAgents)
	}
}
