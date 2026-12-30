package screens

import (
	"fmt"
	"slices"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/catalog"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/planner"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

func DependencyTreeOptions() []string {
	return []string{"Continuar", "Volver"}
}

// AllComponents returns the full list of available components for the custom picker.
func AllComponents() []catalog.Component {
	components := catalog.MVPComponents()
	if catalog.IsOfferedAgent(model.AgentOpenCode) {
		return components
	}
	return slices.DeleteFunc(components, func(component catalog.Component) bool {
		return component.ID == model.ComponentTheme || component.ID == model.ComponentOpenCodeGentleLogo
	})
}

// RenderDependencyTree shows the install plan. For custom presets, it shows
// toggleable checkboxes; for other presets it shows a read-only ordered list.
func RenderDependencyTree(plan planner.ResolvedPlan, selection model.Selection, cursor int) string {
	if selection.Preset == model.PresetCustom {
		return renderCustomPicker(selection, cursor)
	}

	return renderPresetPlan(plan, selection, cursor)
}

func renderPresetPlan(plan planner.ResolvedPlan, selection model.Selection, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Plan de instalación"))
	b.WriteString("\n\n")

	if len(plan.OrderedComponents) == 0 {
		b.WriteString(styles.WarningStyle.Render("Todavía no eliges nada."))
		b.WriteString("\n")
		b.WriteString("\n\n")
	} else {
		b.WriteString(styles.HeadingStyle.Render("Se va a instalar"))
		b.WriteString("\n")

		autoSet := make(map[model.ComponentID]struct{}, len(plan.AddedDependencies))
		for _, auto := range plan.AddedDependencies {
			autoSet[auto] = struct{}{}
		}

		descMap := componentDescriptions()

		for idx, component := range plan.OrderedComponents {
			num := styles.SubtextStyle.Render(fmt.Sprintf("%d.", idx+1))
			name := styles.UnselectedStyle.Render(componentLabel(component))
			note := ""
			if _, isAuto := autoSet[component]; isAuto {
				note = styles.SubtextStyle.Render(" (la necesita otra pieza)")
			}
			b.WriteString(fmt.Sprintf("  %s %s%s\n", num, name, note))
			if desc, ok := descMap[component]; ok {
				b.WriteString(styles.SubtextStyle.Render(fmt.Sprintf("     %s", desc)) + "\n")
			}
		}
		b.WriteString("\n")
	}

	b.WriteString(renderOptions(DependencyTreeOptions(), cursor))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   enter elegir   esc volver"))

	return b.String()
}

func renderCustomPicker(selection model.Selection, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Elige las piezas"))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Marca o desmarca con espacio o enter."))
	b.WriteString("\n\n")

	allComps := AllComponents()
	selectedSet := make(map[model.ComponentID]struct{}, len(selection.Components))
	for _, c := range selection.Components {
		selectedSet[c] = struct{}{}
	}

	for idx, comp := range allComps {
		_, checked := selectedSet[comp.ID]
		focused := idx == cursor
		b.WriteString(renderCheckbox(comp.Name, checked, focused))
		b.WriteString(styles.SubtextStyle.Render("    "+comp.Description) + "\n")
	}

	b.WriteString("\n")
	actionOffset := cursor - len(allComps)
	b.WriteString(renderOptions(DependencyTreeOptions(), actionOffset))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   espacio marcar   esc volver"))

	return b.String()
}

func componentDescriptions() map[model.ComponentID]string {
	comps := catalog.MVPComponents()
	m := make(map[model.ComponentID]string, len(comps))
	for _, c := range comps {
		m[c.ID] = c.Description
	}
	return m
}
