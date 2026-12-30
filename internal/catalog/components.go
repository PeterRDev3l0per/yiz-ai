package catalog

import "github.com/PeterRDev3l0per/yiz-ai/internal/model"

type Component struct {
	ID          model.ComponentID
	Name        string
	Description string
}

var mvpComponents = []Component{
	{ID: model.ComponentBrain, Name: "Memoria", Description: "Recuerda decisiones y hallazgos entre sesiones, solo en tu equipo (yiz-brain)"},
	{ID: model.ComponentSkills, Name: "Skills", Description: "Commits, revisión adversarial, documentación, issues y más"},
	{ID: model.ComponentContext7, Name: "Documentación al día", Description: "Consulta la versión actual de cada librería (Context7)"},
	{ID: model.ComponentPersona, Name: "Persona", Description: "El tono con el que te habla"},
	{ID: model.ComponentPermission, Name: "Permisos", Description: "Claude trabaja solo y te pregunta en lo delicado; bloquea llaves y contraseñas"},
	{ID: model.ComponentStatusLine, Name: "Barra de estado", Description: "Modelo, contexto y uso de tu suscripción, bajo la caja de texto"},
	{ID: model.ComponentGGA, Name: "Revisión con GGA", Description: "Revisa tus cambios antes de cada commit"},
	{ID: model.ComponentTheme, Name: "Tema de OpenCode", Description: "Colores para OpenCode"},
	{ID: model.ComponentClaudeTheme, Name: "Temas yiz-ai", Description: "Acero y Cromo, dos temas de color para Claude Code"},
	{ID: model.ComponentOpenCodeGentleLogo, Name: "Logo de OpenCode", Description: "Cambia el logo de inicio de OpenCode"},
}

func MVPComponents() []Component {
	components := make([]Component, len(mvpComponents))
	copy(components, mvpComponents)
	return components
}
