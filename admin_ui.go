package main

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

const adminSidebarSubtitle = "Managing Soju via sojuctl"

const (
	adminOutputPageSize    = 8
	adminDefaultHelpWidth  = 80
	adminDefaultHelpHeight = 20
)

type adminBrandLine struct {
	text  string
	style tcell.Style
}

// fullAdminBrand adapts the Roy3d letterform to plain terminal cells and the
// application's existing palette; it intentionally contains no ANSI escapes.
var fullAdminBrand = []adminBrandLine{
	{text: adminBrandWithBottle("  ______     _____      ___    ___  __", "____", 52), style: styleAccent},
	{text: adminBrandWithBottle(" /  ____>   /  __ \\_   /\\ .\\  /\\  \\/\\ \\_", "|    |", 51), style: styleAccent},
	{text: adminBrandWithBottle("/\\_____ \\_ /\\  \\/\\ ,\\  \\ \\ \\\\ \\ \\  \\ \\ ,\\", "|____|", 51), style: styleAccent},
	{text: adminBrandWithBottle("\\/____/> ,\\\\ \\_ \\_> \\\\ _\\_>  \\ \\ \\_ \\_> \\\\", "/      \\", 50), style: styleAccent},
	{text: adminBrandWithBottle("  /\\______/ \\/ >_____//\\_____/  \\/ >_____/", "/          \\", 48), style: styleAccent},
	{text: adminBrandWithBottle("  \\/_____/   \\/_____/ \\/____/    \\/_____/", "/            \\", 47), style: styleAccent},
	{text: adminBrandWithBottle("", "|              |", 46), style: styleInfo},
	{text: adminBrandWithBottle(" _________  ___  __     ___", "|     SOJU     |", 46), style: styleInfo},
	{text: adminBrandWithBottle("/\\__    __\\/\\  \\/\\ \\_  /\\  \\", "|      TUI     |", 46), style: styleInfo},
	{text: adminBrandWithBottle("\\/__/\\ ,\\_/\\ \\  \\ \\ ,\\ \\ \\ .\\", "|              |", 46), style: styleInfo},
	{text: adminBrandWithBottle("    \\ \\ \\\\  \\ \\_ \\_> \\\\ \\ \\ \\\\", "|              |", 46), style: styleInfo},
	{text: adminBrandWithBottle("     \\ \\__\\  \\/ >_____/  \\ \\__\\", "|______________|", 46), style: styleInfo},
	{text: adminBrandWithBottle("      \\/__/   \\/_____/    \\/__/", "\\____________/", 47), style: styleInfo},
	{text: "", style: styleMuted},
	{text: `              SOJU-TUI ADMINISTRATION CONSOLE`, style: styleMuted},
}

// adminBrandWithBottle keeps the bottle on a fixed column even when a wordmark
// row has a different width. This prevents small spacing edits from skewing its
// center axis on terminals with different pane widths.
func adminBrandWithBottle(left, bottle string, bottleColumn int) string {
	padding := bottleColumn - runewidth.StringWidth(left)
	if padding < 1 {
		padding = 1
	}
	return left + strings.Repeat(" ", padding) + bottle
}

var compactAdminBrand = []adminBrandLine{
	{text: `   SOJU-TUI`, style: styleAccent},
	{text: `      ____`, style: styleInfo},
	{text: `     |    |`, style: styleInfo},
	{text: `     |____|`, style: styleInfo},
	{text: `    /      \`, style: styleInfo},
	{text: `   /        \`, style: styleInfo},
	{text: `  |   SOJU   |`, style: styleInfo},
	{text: `  |   TUI    |`, style: styleInfo},
	{text: `  |          |`, style: styleInfo},
	{text: `  |__________|`, style: styleInfo},
	{text: ` ADMINISTRATION`, style: styleMuted},
}

func handleAdminKeyEvent(app *App, event *tcell.EventKey) {
	handleAdminKeyEventWithViewport(app, event, adminDefaultHelpWidth, adminDefaultHelpHeight)
}

func handleAdminKeyEventWithViewport(app *App, event *tcell.EventKey, helpWidth, helpHeight int) {
	key := ""
	switch event.Key() {
	case tcell.KeyUp:
		if event.Modifiers()&tcell.ModShift != 0 {
			key = "scroll-up"
		} else {
			key = "up"
		}
	case tcell.KeyDown:
		if event.Modifiers()&tcell.ModShift != 0 {
			key = "scroll-down"
		} else {
			key = "down"
		}
	case tcell.KeyLeft:
		key = "left"
	case tcell.KeyRight:
		key = "right"
	case tcell.KeyHome:
		key = "home"
	case tcell.KeyEnd:
		key = "end"
	case tcell.KeyPgUp:
		key = "pageup"
	case tcell.KeyPgDn:
		key = "pagedown"
	case tcell.KeyTAB:
		key = "tab"
	case tcell.KeyBacktab:
		key = "backtab"
	case tcell.KeyEnter:
		key = "enter"
	case tcell.KeyCtrlS:
		key = "submit"
	case tcell.KeyF1:
		key = "help"
	case tcell.KeyCtrlC, tcell.KeyCtrlQ:
		key = "quit"
	case tcell.KeyEscape:
		key = "esc"
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		key = "backspace"
	case tcell.KeyRune:
		if event.Rune() == ' ' {
			key = "space"
		} else {
			key = string(event.Rune())
		}
	}
	app.adminHandleKeyWithViewport(key, event.Rune(), helpWidth, helpHeight)
}

func drawAdminUI(screen tcell.Screen, app *App) {
	width, height := screen.Size()
	sidebarWidth, contentX, contentWidth, contentHeight := adminContentGeometry(width, height)
	header := fmt.Sprintf(" %s   ADMINISTRATION   sojuctl: %s", versionHeader(), app.backend.Path)
	putClipped(screen, 0, 0, width, header, styleHeader)
	drawAdminSidebar(screen, app, sidebarWidth, height-3)
	for y := 1; y < height-2; y++ {
		putClipped(screen, sidebarWidth, y, 1, "│", styleDivider)
	}
	if app.admin.ExitConfirm {
		drawExitConfirmation(screen, app, contentX, contentWidth, 2, contentHeight)
	} else if app.admin.Confirm != nil {
		drawAdminConfirmation(screen, app, contentX, contentWidth, 2, contentHeight)
	} else if app.admin.Form != nil {
		drawAdminForm(screen, app, contentX, contentWidth, 2, contentHeight)
	} else if app.admin.HelpOpen {
		drawAdminHelp(screen, app, contentX, contentWidth, 2, contentHeight)
	} else {
		drawAdminOutput(screen, app, contentX, contentWidth, 2, contentHeight)
	}
	footer := " ↑↓/JK/WS select  →/L/D open  ←/H/A back  PgUp/PgDn output  ? help  q quit"
	if app.admin.View == adminOutput && app.admin.OutputScroll > 0 {
		footer = " ↑↓/JK/WS select  PgUp older  PgDn newer  End menu  ? help  q quit"
	}
	if app.admin.HelpOpen && !app.admin.ExitConfirm {
		footer = " ↑↓/JK/WS scroll  PgUp/PgDn page  Home/End jump  ←/H/A/Esc/? close"
	}
	putClipped(screen, 0, height-2, width, footer, styleMuted)
	status := " " + app.currentStatusLocked()
	if app.admin.Busy {
		status += "  [running]"
	}
	putClipped(screen, 0, height-1, width, status, styleInput)
	screen.HideCursor()
	screen.Show()
}

func adminContentGeometry(width, height int) (sidebarWidth, contentX, contentWidth, contentHeight int) {
	sidebarWidth = 38
	if sidebarWidth > width/2 {
		sidebarWidth = width / 3
	}
	contentX = sidebarWidth + 2
	contentWidth = width - contentX - 1
	contentHeight = height - 4
	return
}

func drawAdminSidebar(screen tcell.Screen, app *App, width, height int) {
	for y := 1; y < height; y++ {
		putClipped(screen, 0, y, width, " ", styleMuted)
	}
	putClipped(screen, 1, 1, width-1, "SOJU ADMINISTRATION", styleAccent)
	putClipped(screen, 1, 2, width-1, adminSidebarSubtitle, styleMuted)
	items := app.adminMenuItemsLocked()
	start := 0
	visible := height - 4
	if visible < 1 {
		visible = 1
	}
	if app.admin.Cursor >= visible {
		start = app.admin.Cursor - visible + 1
	}
	for i := start; i < len(items); i++ {
		y := i - start + 4
		if y >= height {
			break
		}
		style := styleMuted
		item := items[i]
		if strings.Contains(item.Kind, "cert") {
			style = styleInfo
		}
		if i == app.admin.Cursor && app.admin.Form == nil && app.admin.Confirm == nil {
			style = styleAccent.Background(tcell.ColorDarkBlue)
		}
		putClipped(screen, 0, y, width, fmt.Sprintf(" %02d %s", i+1, item.Label), style)
	}
}

func drawAdminOutput(screen tcell.Screen, app *App, x, width, y, height int) {
	if len(app.admin.Output) == 0 {
		putClipped(screen, x, y, width, "No sojuctl output yet.", styleMuted)
		drawAdminBrand(screen, x, width, y+2, y+height)
		return
	}
	lines := make([]styledLine, 0, len(app.admin.Output))
	for _, text := range app.admin.Output {
		style := styleNormal
		lower := strings.ToLower(text)
		if strings.HasPrefix(text, "> ") {
			style = styleAccent
		}
		if strings.HasPrefix(text, "UPSTREAM CERTFP FINGERPRINTS FOR USER:") || strings.HasPrefix(text, "CERTFP NETWORK:") {
			style = styleAccent
		}
		if strings.Contains(lower, "fingerprint:") {
			style = styleInfo
		}
		if strings.HasPrefix(text, "  Not configured") || strings.HasPrefix(text, "──") {
			style = styleMuted
		}
		if strings.Contains(strings.ToUpper(text), "CERTIFICATE") && !strings.HasPrefix(text, "ERROR:") {
			style = styleInfo
		}
		if strings.HasPrefix(text, "ERROR:") || strings.Contains(lower, "permission denied") {
			style = styleError
		}
		for _, rawLine := range strings.Split(text, "\n") {
			for _, piece := range wrapText(rawLine, width) {
				lines = append(lines, styledLine{text: piece, style: style})
			}
		}
	}
	maxScroll := len(lines) - height
	if maxScroll < 0 {
		maxScroll = 0
	}
	scroll := app.admin.OutputScroll
	if scroll > maxScroll {
		scroll = maxScroll
	}
	start := len(lines) - height - scroll
	if start < 0 {
		start = 0
	}
	end := start + height
	if end > len(lines) {
		end = len(lines)
	}
	row := y
	for _, line := range lines[start:end] {
		if row >= y+height {
			break
		}
		putClipped(screen, x, row, width, line.text, line.style)
		row++
	}
	if scroll == 0 {
		drawAdminBrand(screen, x, width, row+1, y+height)
	}
}

func drawAdminBrand(screen tcell.Screen, x, width, top, bottom int) {
	availableHeight := bottom - top
	brand := fullAdminBrand
	brandWidth := adminBrandWidth(brand)
	if width < brandWidth+2 || availableHeight < len(fullAdminBrand)+2 {
		brand = compactAdminBrand
		brandWidth = adminBrandWidth(brand)
	}
	if width < brandWidth || availableHeight < len(brand)+1 {
		return
	}
	brandTop := top + (availableHeight-len(brand))/2
	brandX := x + (width-brandWidth)/2
	for index, line := range brand {
		putClipped(screen, brandX, brandTop+index, brandWidth, line.text, line.style)
	}
}

func adminBrandWidth(brand []adminBrandLine) int {
	width := 0
	for _, line := range brand {
		if lineWidth := runewidth.StringWidth(line.text); lineWidth > width {
			width = lineWidth
		}
	}
	return width
}

func drawAdminHelp(screen tcell.Screen, app *App, x, width, y, height int) {
	lines := adminHelpLines(width)
	start := app.admin.HelpScroll
	if start < 0 {
		start = 0
	}
	if maxScroll := adminHelpMaxScroll(width, height); start > maxScroll {
		start = maxScroll
	}
	end := start + height
	if end > len(lines) {
		end = len(lines)
	}
	for index, line := range lines[start:end] {
		putClipped(screen, x, y+index, width, line.text, line.style)
	}
}

func adminHelpMaxScroll(width, height int) int {
	if height <= 0 {
		return 0
	}
	last := len(adminHelpLines(width)) - height
	if last < 0 {
		return 0
	}
	return last
}

func adminHelpLines(width int) []styledLine {
	if width <= 1 {
		width = adminDefaultHelpWidth
	}
	result := make([]styledLine, 0, len(sojuTUIHelp()))
	for index, line := range sojuTUIHelp() {
		style := styleNormal
		if index == 0 || strings.ToUpper(line) == line && line != "" && !strings.Contains(line, "HTTPS://") {
			style = styleAccent
		}
		if strings.Contains(line, "https://") {
			style = styleInfo
		}
		for _, wrapped := range wrapText(line, width) {
			result = append(result, styledLine{text: wrapped, style: style})
		}
	}
	return result
}

func drawAdminForm(screen tcell.Screen, app *App, x, width, y, height int) {
	form := app.admin.Form
	if form == nil {
		return
	}
	putClipped(screen, x, y, width, form.Title, styleAccent)
	putClipped(screen, x, y+1, width, "Enter advances · Space cycles choices · Ctrl-S previews · Esc cancels", styleMuted)
	row := y + 3
	visible := (height - 3) / 2
	if visible < 1 {
		visible = 1
	}
	start := 0
	if form.Cursor >= visible {
		start = form.Cursor - visible + 1
	}
	for i := start; i < len(form.Fields); i++ {
		field := form.Fields[i]
		if row >= y+height {
			break
		}
		style := styleNormal
		if i == form.Cursor {
			style = styleAccent.Background(tcell.ColorDarkBlue)
		}
		value := field.Value
		if field.Secret && value != "" {
			value = strings.Repeat("•", len([]rune(value)))
		}
		if (field.Kind == "user" || field.Kind == "network" || field.Kind == "channel") && len(field.Options) > 0 {
			choice := "custom"
			for index, option := range field.Options {
				if value == option {
					choice = fmt.Sprintf("%d/%d", index+1, len(field.Options))
					break
				}
			}
			value += "  [" + choice + "]"
		}
		line := fmt.Sprintf("%-22s %s", field.Label+":", value)
		putClipped(screen, x, row, width, line, style)
		if i == form.Cursor && field.Help != "" {
			putClipped(screen, x+2, row+1, width-2, field.Help, styleMuted)
		}
		row += 2
	}
}

// The typed prompt starts four rows from the bottom, after five header rows.
func confirmationLayout(op AdminOperation, width, height int) (int, bool) {
	if !op.RequireFullPreview {
		return min(height, 14), true
	}
	needed := 9 + len(wrapText(op.Preview, width-4))
	return min(height, max(14, needed)), width >= 4+runewidth.StringWidth("Type exactly: "+op.ConfirmPhrase) && height >= needed
}

func drawAdminConfirmation(screen tcell.Screen, app *App, x, width, y, height int) {
	confirmation := app.admin.Confirm
	if confirmation == nil {
		return
	}
	boxWidth := width
	if boxWidth < 30 {
		boxWidth = 30
	}
	boxHeight, fits := confirmationLayout(confirmation.Operation, width, height)
	if !fits {
		for i, line := range wrapText("Removal paused. Enlarge the terminal to review all references or press Esc and select fewer.", width) {
			if i >= height {
				break
			}
			putClipped(screen, x, y+i, width, line, styleError)
		}
		return
	}
	boxY := y + (height-boxHeight)/2
	presentation := adminConfirmationPresentationFor(confirmation.Operation.ConfirmationImpact)
	background := presentation.heading
	for row := 0; row < boxHeight; row++ {
		putClipped(screen, x, boxY+row, boxWidth, " ", background)
	}
	putClipped(screen, x+2, boxY+1, boxWidth-4, presentation.title, background.Bold(true))
	putClipped(screen, x+2, boxY+3, boxWidth-4, confirmation.Operation.Summary, styleNormal.Background(presentation.background))
	row := boxY + 5
	for _, line := range wrapText(confirmation.Operation.Preview, boxWidth-4) {
		if row >= boxY+boxHeight-2 {
			break
		}
		putClipped(screen, x+2, row, boxWidth-4, line, styleNormal.Background(presentation.background))
		row++
	}
	if confirmation.Operation.ConfirmPhrase == "" {
		putClipped(screen, x+2, boxY+boxHeight-2, boxWidth-4, "Press y to apply · n or Esc to cancel", styleAccent.Background(presentation.background))
		return
	}
	phraseRow := boxY + boxHeight - 4
	putClipped(screen, x+2, phraseRow, boxWidth-4, "Type exactly: "+confirmation.Operation.ConfirmPhrase, styleAccent.Background(presentation.background))
	putClipped(screen, x+2, phraseRow+1, boxWidth-4, "> "+string(confirmation.Input), styleInput.Background(presentation.background))
	putClipped(screen, x+2, boxY+boxHeight-2, boxWidth-4, "Enter confirms · Esc cancels", styleAccent.Background(presentation.background))
}

type adminConfirmationPresentation struct {
	title      string
	background tcell.Color
	heading    tcell.Style
}

func adminConfirmationPresentationFor(impact AdminConfirmationImpact) adminConfirmationPresentation {
	switch impact {
	case adminConfirmationAddition:
		return adminConfirmationPresentation{
			title:      "CONFIRM ADDITION",
			background: tcell.ColorDarkGreen,
			heading:    tcell.StyleDefault.Foreground(tcell.ColorLightGreen).Background(tcell.ColorDarkGreen),
		}
	case adminConfirmationDestructive:
		return adminConfirmationPresentation{
			title:      "CONFIRM DESTRUCTIVE ACTION",
			background: tcell.ColorDarkRed,
			heading:    styleError.Background(tcell.ColorDarkRed),
		}
	default:
		return adminConfirmationPresentation{
			title:      "CONFIRM ADMINISTRATIVE CHANGE",
			background: tcell.ColorDarkBlue,
			heading:    styleAccent.Background(tcell.ColorDarkBlue),
		}
	}
}

func drawExitConfirmation(screen tcell.Screen, app *App, x, width, y, height int) {
	boxHeight := 9
	if boxHeight > height {
		boxHeight = height
	}
	boxY := y + (height-boxHeight)/2
	background := styleError.Background(tcell.ColorDarkRed)
	for row := 0; row < boxHeight; row++ {
		putClipped(screen, x, boxY+row, width, " ", background)
	}
	putClipped(screen, x+2, boxY+1, width-4, "EXIT SOJU ADMINISTRATION?", background.Bold(true))
	message := "No administrative changes will be made by exiting."
	if app.admin.Busy {
		message = "A sojuctl operation is running and will be cancelled."
	}
	putClipped(screen, x+2, boxY+3, width-4, message, styleNormal.Background(tcell.ColorDarkRed))
	putClipped(screen, x+2, boxY+boxHeight-2, width-4, "Press y to exit · n or Esc to stay", styleAccent.Background(tcell.ColorDarkRed))
}
