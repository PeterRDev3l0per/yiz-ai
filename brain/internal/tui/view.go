package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/setup"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/timeutil"
	"github.com/charmbracelet/lipgloss"
)

const copiedFeedback = "✓ Copiado"

// ─── Layout ──────────────────────────────────────────────────────────────────

// minFramedWidth is the narrowest terminal that gets the frame around every
// screen, as in the installer. A frame that does not fit in height is left out.
const minFramedWidth = 60

// listChromeHeight counts the frame, title, scroll indicator, help and blank
// lines around a list.
const listChromeHeight = 10

// contentWidth returns the width inside the frame; zero means unknown.
func (m Model) contentWidth() int {
	if m.Width < minFramedWidth {
		return max(0, m.Width)
	}
	return m.Width - frameStyle.GetHorizontalFrameSize()
}

func (m Model) frameHeight() int {
	if m.Width < minFramedWidth {
		return 0
	}
	return frameStyle.GetVerticalFrameSize()
}

func (m Model) frame(content string) string {
	if width := m.contentWidth(); width > 0 {
		content = lipgloss.NewStyle().MaxWidth(width).Render(content)
	}
	if m.Width < minFramedWidth || !m.fits(content) {
		return content
	}
	return frameStyle.Width(m.Width - frameStyle.GetHorizontalBorderSize()).Render(content)
}

// fits reports whether content and its frame fit in a terminal of known height.
func (m Model) fits(content string) bool {
	return m.Height <= 0 || lipgloss.Height(content)+m.frameHeight() <= m.Height
}

// wrap renders text in lines no wider than the content.
func (m Model) wrap(style lipgloss.Style, text string) string {
	if width := m.contentWidth(); width > 0 {
		style = style.Width(width)
	}
	return style.Render(text)
}

// truncate cuts text to what is left of a line of which used columns are taken.
func (m Model) truncate(text string, used, limit int) string {
	if width := m.contentWidth(); width > 0 {
		limit = min(limit, max(1, width-used-len("...")))
	}
	return truncateStr(text, limit)
}

func (m Model) visibleMemories(chromeHeight int) int {
	return max(3, (m.Height-chromeHeight)/2) // 2 lines per memory
}

func (m Model) visibleSessions() int {
	return max(5, m.Height-listChromeHeight)
}

// ─── View (main router) ─────────────────────────────────────────────────────

func (m Model) View() string {
	return m.frame(m.withNotices(m.screenView()))
}

func (m Model) screenView() string {
	switch m.Screen {
	case ScreenDashboard:
		return m.viewDashboard()
	case ScreenSearch:
		return m.viewSearch()
	case ScreenSearchResults:
		return m.viewSearchResults()
	case ScreenRecent:
		return m.viewRecent()
	case ScreenObservationDetail:
		return m.viewObservationDetail()
	case ScreenTimeline:
		return m.viewTimeline()
	case ScreenSessions:
		return m.viewSessions()
	case ScreenSessionDetail:
		return m.viewSessionDetail()
	case ScreenSetup:
		return m.viewSetup()
	default:
		return "Pantalla desconocida"
	}
}

// withNotices adds the error below the screen and shows the copy feedback in
// place of the help line, so that a full list does not change its height.
func (m Model) withNotices(content string) string {
	content = strings.TrimRight(content, "\n")
	if m.CopyFeedback != "" {
		content = content[:strings.LastIndex(content, "\n")+1] + successStyle.Render(m.CopyFeedback)
	}
	if m.ErrorMsg != "" {
		content += "\n\n" + m.wrap(errorStyle, "Error: "+m.ErrorMsg)
	}
	return content
}

// ─── Dashboard ───────────────────────────────────────────────────────────────

func (m Model) viewDashboard() string {
	var b strings.Builder

	b.WriteString(m.wrap(subtextStyle, "yiz-brain "+m.Version+" — la memoria de yiz-ai"))
	b.WriteString("\n\n")

	if m.Stats != nil {
		projects := m.Stats.Projects
		b.WriteString(strings.Join([]string{
			renderStat(m.Stats.TotalSessions, "sesión", "sesiones"),
			renderStat(m.Stats.TotalObservations, "memoria", "memorias"),
			renderStat(m.Stats.TotalPrompts, "mensaje", "mensajes"),
			renderStat(len(projects), "proyecto", "proyectos"),
		}, "   "))
		b.WriteString("\n")

		if len(projects) > 0 {
			const limit = 5
			more := ""
			if len(projects) > limit {
				more = fmt.Sprintf(" y %d más", len(projects)-limit)
				projects = projects[:limit]
			}
			b.WriteString(m.wrap(subtextStyle, "Proyectos: "+strings.Join(projects, ", ")+more))
			b.WriteString("\n")
		}
	} else {
		b.WriteString(subtextStyle.Render("Cargando…"))
		b.WriteString("\n")
	}

	b.WriteString("\n" + headingStyle.Render("Menú") + "\n\n")
	b.WriteString(renderMenu(dashboardMenuItems, m.Cursor))
	b.WriteString("\n" + m.wrap(helpStyle, "↑↓ mover   enter elegir   s buscar   q salir"))

	// The logo is optional: without room for it, the menu stays whole.
	menu := b.String()
	logo := renderLogo(m.contentWidth())
	view := logo + "\n\n" + menu
	if (m.contentWidth() > 0 && lipgloss.Width(logo) > m.contentWidth()) || !m.fits(m.withNotices(view)) {
		return menu
	}
	return view
}

func renderStat(count int, singular, plural string) string {
	return selectedStyle.Render(fmt.Sprintf("%d", count)) + " " + textStyle.Render(noun(count, singular, plural))
}

func noun(count int, singular, plural string) string {
	if count == 1 {
		return singular
	}
	return plural
}

// renderMenu renders a vertical list of selectable menu items with a cursor.
func renderMenu(items []string, cursor int) string {
	var b strings.Builder
	for i, item := range items {
		b.WriteString(renderCursor(i == cursor, item))
		b.WriteString("\n")
	}
	return b.String()
}

func renderCursor(selected bool, text string) string {
	if selected {
		return selectedStyle.Render(cursorMark + text)
	}
	return textStyle.Render("  " + text)
}

// ─── Search ──────────────────────────────────────────────────────────────────

func (m Model) viewSearch() string {
	const boxWidth = 66
	box := panelStyle.Width(boxWidth)
	if width := m.contentWidth(); width > 0 {
		box = panelStyle.Width(min(boxWidth, max(1, width-panelStyle.GetHorizontalBorderSize())))
	}
	return titleStyle.Render("Buscar memorias") + "\n\n" +
		box.Render(m.SearchInput.View()) + "\n\n" +
		m.wrap(helpStyle, "enter buscar   esc volver")
}

// ─── Search Results ──────────────────────────────────────────────────────────

func (m Model) viewSearchResults() string {
	var b strings.Builder

	count := len(m.SearchResults)
	b.WriteString(titleStyle.Render(fmt.Sprintf("Resultados de %q (%d)", truncateStr(m.SearchQuery, 40), count)))
	b.WriteString("\n\n")

	if count == 0 {
		b.WriteString(m.wrap(warningStyle, "No hay memorias con esas palabras. Prueba con otras."))
		b.WriteString("\n\n")
		b.WriteString(m.wrap(helpStyle, "/ buscar   esc volver"))
		return b.String()
	}

	end := min(count, m.Scroll+m.visibleMemories(listChromeHeight))
	for i := m.Scroll; i < end; i++ {
		r := m.SearchResults[i]
		b.WriteString(m.renderObservationListItem(i, r.ID, r.Type, r.Title, r.Content, r.CreatedAt, r.Project, r.State(), r.ReviewAfter, r.Pinned))
	}
	b.WriteString(renderScrollIndicator(m.Scroll, end, count))
	b.WriteString("\n" + m.wrap(helpStyle, "↑↓ mover   enter abrir   c copiar   t cronología   / buscar   esc volver"))

	return b.String()
}

// ─── Recent Observations ─────────────────────────────────────────────────────

func (m Model) viewRecent() string {
	var b strings.Builder

	count := len(m.RecentObservations)
	b.WriteString(titleStyle.Render(fmt.Sprintf("Memorias recientes (%d)", count)))
	b.WriteString("\n\n")

	if count == 0 {
		b.WriteString(warningStyle.Render("Todavía no hay memorias."))
		b.WriteString("\n\n")
		b.WriteString(helpStyle.Render("esc volver"))
		return b.String()
	}

	end := min(count, m.Scroll+m.visibleMemories(listChromeHeight))
	for i := m.Scroll; i < end; i++ {
		o := m.RecentObservations[i]
		b.WriteString(m.renderObservationListItem(i, o.ID, o.Type, o.Title, o.Content, o.CreatedAt, o.Project, o.State(), o.ReviewAfter, o.Pinned))
	}
	b.WriteString(renderScrollIndicator(m.Scroll, end, count))
	b.WriteString("\n" + m.wrap(helpStyle, "↑↓ mover   enter abrir   c copiar   t cronología   esc volver"))

	return b.String()
}

// ─── Observation Detail ──────────────────────────────────────────────────────

func (m Model) viewObservationDetail() string {
	if m.SelectedObservation == nil {
		return titleStyle.Render("Memoria") + "\n\n" + subtextStyle.Render("Cargando…")
	}

	contentLines := m.observationDetailContentLines()
	maxLines := m.observationDetailViewport()
	m.DetailScroll = m.clampDetailScroll()

	var b strings.Builder
	b.WriteString(m.observationDetailChrome())
	end := min(len(contentLines), m.DetailScroll+maxLines)
	for i := m.DetailScroll; i < end; i++ {
		b.WriteString(contentLines[i])
		b.WriteString("\n")
	}

	if maxLines > 0 && len(contentLines) > maxLines {
		b.WriteString("\n" + subtextStyle.Render(fmt.Sprintf("líneas %d-%d de %d", m.DetailScroll+1, end, len(contentLines))) + "\n")
	}
	b.WriteString("\n" + m.observationDetailHelp())

	return b.String()
}

// ─── Timeline ────────────────────────────────────────────────────────────────

func (m Model) viewTimeline() string {
	if m.Timeline == nil {
		return titleStyle.Render("Cronología") + "\n\n" + subtextStyle.Render("Cargando…")
	}

	var b strings.Builder
	tl := m.Timeline
	b.WriteString(titleStyle.Render(fmt.Sprintf("Cronología de la memoria #%d", tl.Focus.ID)))
	b.WriteString("\n" + subtextStyle.Render(fmt.Sprintf("%d %s en la sesión", tl.TotalInRange, noun(tl.TotalInRange, "memoria", "memorias"))) + "\n\n")

	if tl.SessionInfo != nil {
		b.WriteString(m.renderField("Sesión", idStyle, tl.SessionInfo.ID) + "\n")
		b.WriteString(m.renderField("Proyecto", projectStyle, tl.SessionInfo.Project) + "\n\n")
	}

	if len(tl.Before) > 0 {
		b.WriteString(headingStyle.Render("Antes") + "\n")
		for _, e := range tl.Before {
			b.WriteString(m.renderTimelineEntry(e.ID, e.Type, e.Title))
		}
	}

	// Focus (highlighted)
	focusPrefix := idStyle.Render(fmt.Sprintf("#%d", tl.Focus.ID)) + "  " + typeStyle.Render(tl.Focus.Type) + "  "
	panel := panelStyle
	if width := m.contentWidth(); width > 0 {
		panel = panel.Width(max(1, width-panel.GetHorizontalBorderSize()))
	}
	b.WriteString(panel.Render(focusPrefix +
		selectedStyle.Render(m.truncate(tl.Focus.Title, lipgloss.Width(focusPrefix)+panel.GetHorizontalFrameSize(), 100)) + "\n" +
		textStyle.Render(truncateStr(tl.Focus.Content, 120))))
	b.WriteString("\n")

	if len(tl.After) > 0 {
		b.WriteString(headingStyle.Render("Después") + "\n")
		for _, e := range tl.After {
			b.WriteString(m.renderTimelineEntry(e.ID, e.Type, e.Title))
		}
	}

	b.WriteString("\n" + helpStyle.Render("esc volver"))
	return b.String()
}

func (m Model) renderTimelineEntry(id int64, obsType, title string) string {
	prefix := "  " + renderIDAndType(id, obsType)
	return prefix + subtextStyle.Render(m.truncate(title, lipgloss.Width(prefix), 80)) + "\n"
}

// ─── Sessions ────────────────────────────────────────────────────────────────

func (m Model) viewSessions() string {
	var b strings.Builder

	switch m.SessionDeleteState {
	case SessionDeleteStateDeleting:
		return titleStyle.Render("Borrando la sesión") + "\n\n" +
			m.wrap(warningStyle, fmt.Sprintf("Borrando %q…", m.SessionDeleteID))
	case SessionDeleteStatePrompt:
		b.WriteString(titleStyle.Render("Borrar sesión") + "\n\n")
		b.WriteString(m.renderField("Sesión", selectedStyle, m.SessionDeleteID) + "\n")
		b.WriteString(m.renderField("Proyecto", projectStyle, m.SessionDeleteProject) + "\n\n")
		b.WriteString(m.wrap(warningStyle, "¿Borrar esta sesión?") + "\n")
		b.WriteString(m.wrap(subtextStyle, "Una sesión con memorias no se puede borrar.") + "\n\n")
		b.WriteString(m.wrap(helpStyle, "y borrar   n cancelar   esc cancelar"))
		return b.String()
	}

	count := len(m.Sessions)
	b.WriteString(titleStyle.Render(fmt.Sprintf("Sesiones (%d)", count)))
	b.WriteString("\n\n")

	if count == 0 {
		b.WriteString(warningStyle.Render("Todavía no hay sesiones."))
		b.WriteString("\n\n")
		b.WriteString(helpStyle.Render("esc volver"))
		return b.String()
	}

	end := min(count, m.Scroll+m.visibleSessions())
	for i := m.Scroll; i < end; i++ {
		s := m.Sessions[i]
		style := textStyle
		if i == m.Cursor {
			style = selectedStyle
		}

		line := renderCursor(i == m.Cursor, fmt.Sprintf("%-20s", truncateStr(s.Project, 17))) + "  " +
			subtextStyle.Render(localTime(s.StartedAt)) + "  " +
			projectStyle.Render(fmt.Sprintf("%4d %-8s", s.ObservationCount, noun(s.ObservationCount, "memoria", "memorias"))) + "  "
		if s.Summary != nil {
			line += style.Render(m.truncate(*s.Summary, lipgloss.Width(line), 80))
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	b.WriteString(renderScrollIndicator(m.Scroll, end, count))
	b.WriteString("\n" + m.wrap(helpStyle, "↑↓ mover   enter abrir   d borrar   esc volver"))

	return b.String()
}

// ─── Session Detail ──────────────────────────────────────────────────────────

func (m Model) viewSessionDetail() string {
	if m.SelectedSessionIdx >= len(m.Sessions) {
		return titleStyle.Render("Sesión") + "\n\n" +
			warningStyle.Render("No se encontró la sesión.") + "\n\n" +
			helpStyle.Render("esc volver")
	}

	var b strings.Builder
	b.WriteString(m.sessionDetailHeader())

	count := len(m.SessionObservations)
	if count == 0 {
		b.WriteString(warningStyle.Render("Esta sesión no tiene memorias."))
		b.WriteString("\n\n")
		b.WriteString(helpStyle.Render("esc volver"))
		return b.String()
	}

	end := min(count, m.SessionDetailScroll+m.visibleMemories(m.sessionDetailChromeHeight()))
	for i := m.SessionDetailScroll; i < end; i++ {
		o := m.SessionObservations[i]
		b.WriteString(m.renderObservationListItem(i, o.ID, o.Type, o.Title, o.Content, o.CreatedAt, o.Project, o.State(), o.ReviewAfter, o.Pinned))
	}
	b.WriteString(renderScrollIndicator(m.SessionDetailScroll, end, count))
	b.WriteString("\n" + m.wrap(helpStyle, "↑↓ mover   enter abrir   c copiar   t cronología   esc volver"))

	return b.String()
}

func (m Model) sessionDetailHeader() string {
	sess := m.Sessions[m.SelectedSessionIdx]
	header := titleStyle.Render(fmt.Sprintf("Sesión de %s, %s", sess.Project, localTime(sess.StartedAt))) + "\n\n"
	if sess.Summary != nil {
		header += m.renderField("Resumen", textStyle, *sess.Summary) + "\n\n"
	}
	return header + headingStyle.Render(fmt.Sprintf("Memorias (%d)", len(m.SessionObservations))) + "\n"
}

// sessionDetailChromeHeight is the height of everything but the memories: the
// title and its blank line are already counted in listChromeHeight.
func (m Model) sessionDetailChromeHeight() int {
	if m.SelectedSessionIdx >= len(m.Sessions) {
		return listChromeHeight + 1
	}
	return listChromeHeight + strings.Count(m.sessionDetailHeader(), "\n") - 2
}

// ─── Setup ───────────────────────────────────────────────────────────────────

// viewSetup renders the agent-plugin install screen, including progress,
// the permissions allowlist prompt, and post-install next steps.
func (m Model) viewSetup() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("Conectar un agente"))
	b.WriteString("\n\n")

	// Show spinner while installing
	if m.SetupInstalling {
		b.WriteString(m.SetupSpinner.View() + "  " + warningStyle.Render("Instalando el complemento en "+m.SetupInstallingName) + "\n\n")
		switch m.SetupInstallingName {
		case "opencode":
			b.WriteString(m.wrap(subtextStyle, "Copiando el archivo a la carpeta de complementos"))
		case "claude-code":
			b.WriteString(m.wrap(subtextStyle, "Ejecutando claude plugin marketplace add y claude plugin install"))
		}
		return b.String()
	}

	// Show allowlist prompt after successful claude-code install
	if m.SetupAllowlistPrompt && m.SetupResult != nil {
		b.WriteString(successStyle.Render("✓ Complemento instalado en "+m.SetupResult.Agent) + "\n\n")
		b.WriteString(headingStyle.Render("Permisos de Claude Code") + "\n\n")
		b.WriteString(m.wrap(textStyle, "¿Agregar las herramientas de yiz-brain a los permisos de "+setup.ClaudeCodeSettingsPath()+"?") + "\n")
		b.WriteString(m.wrap(subtextStyle, "Así Claude Code no te pide permiso cada vez que las usa.") + "\n\n")
		b.WriteString(helpStyle.Render("y sí   n no"))
		return b.String()
	}

	// Show result after install
	if m.SetupDone {
		if m.SetupError != "" {
			b.WriteString(m.wrap(errorStyle, "✗ No se pudo instalar: "+m.SetupError))
			b.WriteString("\n\n")
		} else if m.SetupResult != nil {
			b.WriteString(m.viewSetupResult())
		}
		b.WriteString(helpStyle.Render("enter volver al inicio"))
		return b.String()
	}

	// Agent selection
	for i, agent := range m.SetupAgents {
		name, _, _ := strings.Cut(agent.Description, " — ")
		row := renderCursor(i == m.Cursor, fmt.Sprintf("%-20s", name)) + "  "
		b.WriteString(row + subtextStyle.Render(m.truncate(installDirLabel(agent.InstallDir), lipgloss.Width(row), 200)) + "\n")
	}
	b.WriteString("\n" + m.wrap(helpStyle, "↑↓ mover   enter instalar   esc volver"))

	return b.String()
}

func (m Model) viewSetupResult() string {
	var b strings.Builder

	success := "✓ Complemento instalado en " + m.SetupResult.Agent
	if files := m.SetupResult.Files; files > 0 {
		success += fmt.Sprintf(" (%d %s)", files, noun(files, "archivo", "archivos"))
	}
	b.WriteString(successStyle.Render(success) + "\n")
	b.WriteString(m.renderField("Ubicación", projectStyle, installDirLabel(m.SetupResult.Destination)) + "\n\n")

	// Post-install instructions
	var steps []string
	switch m.SetupResult.Agent {
	case "opencode":
		steps = []string{
			"1. Reinicia OpenCode",
			"2. El complemento se carga solo desde ~/.config/opencode/plugins/",
			"3. Revisa que yiz-brain esté en tu configuración MCP (opencode.json)",
		}
	case "claude-code":
		if m.SetupAllowlistApplied {
			b.WriteString(m.wrap(successStyle, "✓ Las herramientas de yiz-brain ya no piden permiso") + "\n\n")
		} else if m.SetupAllowlistError != "" {
			b.WriteString(m.wrap(errorStyle, "✗ No se pudieron guardar los permisos: "+m.SetupAllowlistError) + "\n")
			b.WriteString(m.wrap(subtextStyle, "Agrégalos a mano en permissions.allow de "+setup.ClaudeCodeSettingsPath()) + "\n\n")
		}
		steps = []string{
			"1. Reinicia Claude Code; el complemento ya está activo",
			"2. Compruébalo con: claude plugin list",
		}
	}
	if len(steps) > 0 {
		b.WriteString(headingStyle.Render("Siguientes pasos") + "\n")
		for _, step := range steps {
			b.WriteString(m.wrap(textStyle, step) + "\n")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// installDirLabel translates the one location that is not a path.
func installDirLabel(dir string) string {
	if strings.Contains(dir, "claude plugin system") {
		return "lo administra Claude Code"
	}
	return dir
}

// ─── Shared Renderers ────────────────────────────────────────────────────────

func (m Model) renderObservationListItem(index int, id int64, obsType, title, content, createdAt string, project *string, state string, reviewAfter *string, pinned bool) string {
	cursor, style := "  ", textStyle
	if index == m.Cursor {
		cursor, style = selectedStyle.Render(cursorMark), selectedStyle
	}

	badges := ""
	if state == "needs_review" {
		badges += "  " + headingStyle.Render("por revisar")
	}
	if pinned {
		badges += "  " + headingStyle.Render("fijada")
	}

	prefix := cursor + renderIDAndType(id, obsType)
	line := prefix + style.Render(m.truncate(title, lipgloss.Width(prefix)+lipgloss.Width(badges), 80)) + badges + "\n"

	// Project, date and content preview on the second line
	meta := "    "
	if project != nil {
		meta += projectStyle.Render(*project) + "  "
	}
	meta += subtextStyle.Render(localTime(createdAt)) + "  "
	return line + meta + subtextStyle.Render(m.truncate(content, lipgloss.Width(meta), 80)) + "\n"
}

func renderIDAndType(id int64, obsType string) string {
	return idStyle.Render(fmt.Sprintf("#%-5d", id)) + " " + typeStyle.Render(fmt.Sprintf("%-12s", obsType)) + "  "
}

// renderScrollIndicator returns nothing when the whole list is visible.
func renderScrollIndicator(start, end, count int) string {
	if start == 0 && end == count {
		return ""
	}
	return "\n" + subtextStyle.Render(fmt.Sprintf("mostrando %d-%d de %d", start+1, end, count)) + "\n"
}

func (m Model) renderField(label string, style lipgloss.Style, value string) string {
	if width := m.contentWidth(); width > labelWidth {
		style = style.Width(width - labelWidth)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, labelStyle.Render(label), style.Render(value))
}

// ─── Helpers ─────────────────────────────────────────────────────────────────

func (m Model) observationDetailChrome() string {
	obs := m.SelectedObservation
	if obs == nil {
		return ""
	}
	pinned := "no"
	if obs.Pinned {
		pinned = "sí"
	}
	metadata := []string{
		m.renderField("Tipo", typeStyle, obs.Type),
		m.renderField("Título", selectedStyle, obs.Title),
		m.renderField("Sesión", idStyle, obs.SessionID),
		m.renderField("Creada", textStyle, localTime(obs.CreatedAt)),
		m.renderField("Estado", textStyle, stateLabel(obs.State())),
		m.renderField("Fijada", textStyle, pinned),
	}
	if obs.ReviewAfter != nil {
		metadata = append(metadata, m.renderField("Revisar", textStyle, formatReviewDate(*obs.ReviewAfter)))
	}
	if obs.ToolName != nil {
		metadata = append(metadata, m.renderField("Herramienta", textStyle, *obs.ToolName))
	}
	if obs.Project != nil {
		metadata = append(metadata, m.renderField("Proyecto", projectStyle, *obs.Project))
	}

	// On short terminals, remove trailing metadata until chrome leaves one content row.
	for {
		chrome := titleStyle.Render(fmt.Sprintf("Memoria #%d", obs.ID)) + "\n\n" +
			strings.Join(append(metadata, ""), "\n") + "\n" +
			headingStyle.Render("Contenido") + "\n"
		if m.Height <= 0 || m.detailRoom(chrome) > 0 || len(metadata) == 0 {
			return chrome
		}
		metadata = metadata[:len(metadata)-1]
	}
}

func (m Model) observationDetailHelp() string {
	return m.wrap(helpStyle, "↑↓ desplazar   c copiar   t cronología   esc volver")
}

func (m Model) observationDetailContentLines() []string {
	if m.SelectedObservation == nil {
		return nil
	}
	width := m.contentWidth()
	if width <= 0 {
		width = 20
	}
	return strings.Split(textStyle.Width(width).Render(m.SelectedObservation.Content), "\n")
}

// detailRoom returns the lines left for the content between chrome, the frame,
// the line indicator and the help.
func (m Model) detailRoom(chrome string) int {
	footer := "\nindicator\n\n" + m.observationDetailHelp()
	return max(0, m.Height-m.frameHeight()-lipgloss.Height(chrome+footer))
}

func (m Model) observationDetailViewport() int {
	if m.Height <= 0 {
		return 5
	}
	return m.detailRoom(m.observationDetailChrome())
}

func (m Model) observationDetailMaxScroll() int {
	visibleLines := m.observationDetailViewport()
	if visibleLines == 0 {
		return 0
	}
	maxScroll := len(m.observationDetailContentLines()) - visibleLines
	if maxScroll < 0 {
		return 0
	}
	return maxScroll
}

func (m Model) clampDetailScroll() int {
	if m.DetailScroll < 0 {
		return 0
	}
	if maxScroll := m.observationDetailMaxScroll(); m.DetailScroll > maxScroll {
		return maxScroll
	}
	return m.DetailScroll
}

// localTime converts a UTC timestamp string from SQLite to local time for display.
func localTime(utc string) string {
	return timeutil.FormatLocal(utc)
}

func stateLabel(state string) string {
	switch state {
	case "active":
		return "vigente"
	case "needs_review":
		return "por revisar"
	}
	return state
}

func formatReviewDate(value string) string {
	trimmed := strings.TrimSpace(value)
	formats := []string{"2006-01-02 15:04:05", time.RFC3339, time.RFC3339Nano, "2006-01-02"}
	for _, layout := range formats {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return parsed.Format("2006-01-02")
		}
	}
	if len(trimmed) >= len("2006-01-02") {
		return trimmed[:len("2006-01-02")]
	}
	return trimmed
}

func truncateStr(s string, max int) string {
	// Remove newlines for single-line display
	s = strings.ReplaceAll(s, "\n", " ")
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + "..."
}
