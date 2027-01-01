package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type AdminMenuItem struct {
	Label   string
	Kind    string
	Command string
}

func parseAdminCommandHelp(help string) map[string]bool {
	commands := make(map[string]bool)
	lower := strings.ToLower(help)
	marker := "available commands:"
	index := strings.Index(lower, marker)
	if index < 0 {
		return commands
	}
	help = help[index+len(marker):]
	for _, command := range strings.Split(strings.ReplaceAll(help, "\n", ","), ",") {
		command = strings.TrimSpace(command)
		if command != "" {
			commands[command] = true
		}
	}
	return commands
}

var sojuUserStatusSuffix = regexp.MustCompile(`: [0-9]+ networks(?: \(-?[0-9]+ max\))?$`)

func parseFirstSojuUsername(output string) string {
	users := parseSojuUsernames(output)
	if len(users) > 0 {
		return users[0]
	}
	return ""
}

func parseSojuUsernames(output string) []string {
	users := make([]string, 0)
	seen := make(map[string]bool)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSuffix(line, "\r")
		suffix := sojuUserStatusSuffix.FindStringIndex(line)
		if suffix == nil {
			continue
		}
		username := line[:suffix[0]]
		for _, attributes := range []string{" (admin, disabled)", " (disabled, admin)", " (admin)", " (disabled)"} {
			if strings.HasSuffix(username, attributes) {
				username = strings.TrimSuffix(username, attributes)
				break
			}
		}
		if username != "" && !seen[username] {
			users = append(users, username)
			seen[username] = true
		}
	}
	return users
}

func isUserStatusArgs(args []string) bool {
	return len(args) == 2 && args[0] == "user" && args[1] == "status"
}

func isSASLStatusArgs(args []string) bool {
	return len(args) >= 5 &&
		args[0] == "user" &&
		args[1] == "run" &&
		args[3] == "sasl" &&
		args[4] == "status"
}

func clarifySASLStatusOutput(output string) string {
	const upstreamMessage = "Unauthenticated on upstream network"
	if !strings.Contains(output, upstreamMessage) {
		return output
	}

	clarified := strings.Replace(output, upstreamMessage, "Upstream account not reported to Soju", 1)
	return strings.TrimRight(clarified, "\n") + "\n\n" +
		"SOJU-TUI NOTE: Soju records the upstream account after numeric 900 (RPL_LOGGEDIN). " +
		"Some IRC servers establish or later recognize an account without sending numeric 900, including some CertFP flows, so this result does not prove authentication failed. " +
		"Verify the account with NickServ/WHOIS and check the Soju log for an explicit SASL failure."
}

func isCertFPNotConfigured(output string) bool {
	return strings.Contains(strings.ToLower(output), "certfp not set up")
}

func isCertificateFingerprintReport(output string) bool {
	return strings.Contains(strings.ToLower(output), "sha-256 fingerprint:")
}

func (a *App) adminMenuItemsLocked() []AdminMenuItem {
	items := adminMenuItems()
	if !a.admin.Capabilities.Known {
		return items
	}
	filtered := make([]AdminMenuItem, 0, len(items))
	for _, item := range items {
		if item.Command == "webpush remove" && !a.admin.Capabilities.Commands["webpush list"] {
			continue
		}
		if item.Kind == "cert-generate" && !a.admin.Capabilities.Commands["certfp fingerprint"] {
			continue
		}
		if item.Command == "" || a.admin.Capabilities.Commands[item.Command] {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

var safeDisplayArg = regexp.MustCompile(`^[A-Za-z0-9_@+.,:/=-]+$`)

const allNetworksSelection = "<all networks>"

func adminMenuItems() []AdminMenuItem {
	return []AdminMenuItem{
		{Label: "Server status", Kind: "server-status", Command: "server status"},
		{Label: "View Soju host TLS certificate", Kind: "server-tls-certificate"},
		{Label: "List all users", Kind: "user-status", Command: "user status"},
		{Label: "Show specific user", Kind: "user-status-specific", Command: "user status"},
		{Label: "Create user", Kind: "user-create", Command: "user create"},
		{Label: "Change my password", Kind: "user-password-change", Command: "user update"},
		{Label: "Reset user password", Kind: "user-password-reset", Command: "user update"},
		{Label: "Update user", Kind: "user-update", Command: "user update"},
		{Label: "Update user IRC identity", Kind: "user-identity-update", Command: "user update"},
		{Label: "Delete user", Kind: "user-delete", Command: "user delete"},
		{Label: "Network status for user", Kind: "network-status", Command: "network status"},
		{Label: "Create network for user", Kind: "network-create", Command: "network create"},
		{Label: "Update network for user", Kind: "network-update", Command: "network update"},
		{Label: "Reconnect upstream network", Kind: "network-reconnect", Command: "network update"},
		{Label: "Delete network for user", Kind: "network-delete", Command: "network delete"},
		{Label: "Send raw network command", Kind: "network-quote", Command: "network quote"},
		{Label: "Channel status for user", Kind: "channel-status", Command: "channel status"},
		{Label: "Create channel for user", Kind: "channel-create", Command: "channel create"},
		{Label: "Update channel for user", Kind: "channel-update", Command: "channel update"},
		{Label: "Delete channel for user", Kind: "channel-delete", Command: "channel delete"},
		{Label: "Generate upstream IRC CertFP (self-signed)", Kind: "cert-generate", Command: "certfp generate"},
		{Label: "Show upstream CertFP fingerprints", Kind: "cert-fingerprint", Command: "certfp fingerprint"},
		{Label: "Show SASL status", Kind: "sasl-status", Command: "sasl status"},
		{Label: "Set SASL PLAIN", Kind: "sasl-set-plain", Command: "sasl set-plain"},
		{Label: "Reset SASL", Kind: "sasl-reset", Command: "sasl reset"},
		{Label: "Client device certificates", Kind: "device-cert-status", Command: "device-certificate status"},
		{Label: "Register client device certificate", Kind: "device-cert-create", Command: "device-certificate create"},
		{Label: "Delete client device certificate", Kind: "device-cert-delete", Command: "device-certificate delete"},
		{Label: "List network Web Push", Kind: "push-list", Command: "webpush list"},
		{Label: "Remove network Web Push", Kind: "push-remove", Command: "webpush remove"},
		{Label: "List account-wide Web Push", Kind: "account-push-list", Command: "webpush list"},
		{Label: "Remove account-wide Web Push", Kind: "account-push-remove", Command: "webpush remove"},
		{Label: "Broadcast server notice", Kind: "server-notice", Command: "server notice"},
		{Label: "Toggle server debug", Kind: "server-debug", Command: "server debug"},
		{Label: "Soju-TUI help & documentation", Kind: "tui-help"},
		{Label: "BouncerServ command help", Kind: "help", Command: "help"},
	}
}

func sojuTUIHelp() []string {
	return []string{
		"SOJU-TUI HELP & DOCUMENTATION",
		"Administration-only frontend for a running Soju instance through sojuctl. It manages bouncer configuration and runtime state.",
		"",
		"NAVIGATION",
		"  Arrow keys, Vim H/J/K/L, and W/A/S/D navigate menus and help.",
		"  Up/K/W and Down/J/S move; Left/H/A backs; Right/L/D opens.",
		"  PgUp/PgDn: scroll output      Enter: open or advance",
		"  Space: cycle users, networks, channels, and choices",
		"  Ctrl-S: preview a form       Esc: cancel or go back",
		"  ? or F1: this help           q/Q/Ctrl-C/Ctrl-Q: confirm exit",
		"  Letter navigation is inactive in forms and confirmations so typed input stays literal.",
		"",
		"USERS",
		"  List or inspect users; create, update, disable, promote, or delete an account; change or reset passwords; update IRC identity defaults.",
		"  Password replacement is authorized by the Soju admin socket and does not require or verify the old password.",
		"",
		"NETWORKS & CHANNELS",
		"  Discover and select each user's saved networks and channels before inspecting or changing them. Reconnect upstream networks when new SASL or CertFP settings need to take effect. Raw network commands are high-risk and redacted.",
		"",
		"CERTIFICATES & SASL",
		"  Inspect the Soju host TLS certificate; manage per-network upstream CertFP and SASL; manage client certificates when supported.",
		"  Host TLS, upstream CertFP, and downstream client certificates are separate certificate types.",
		"",
		"WEB PUSH (COMPATIBLE SERVERS)",
		"  List one user's network or account-wide subscriptions. Account-wide entries have no network.",
		"  Check the timestamps and confirm which devices are obsolete. Age alone cannot establish inactivity.",
		"  Remove up to 25 comma-separated references from the same list. Type REMOVE WEB PUSH and press Enter or Esc to cancel.",
		"",
		"SERVER OPERATIONS",
		"  View server status, broadcast notices, toggle debug logging, or query the server-provided BouncerServ command help.",
		"  On Linux/systemd hosts, readable service and journal timestamps add exact server uptime and connected-network ages; unavailable evidence is never estimated.",
		"",
		"SAFETY",
		"  Read-only actions run directly. Every mutation requires confirmation; destructive or high-risk actions require an exact phrase.",
		"  Confirmation color describes the effect: green adds, blue changes, and red deletes, clears, resets, or replaces.",
		"  Passwords and sensitive network commands are redacted. Normal TUI operation never invokes sudo or a shell.",
		"",
		"UPSTREAM SOJU DOCUMENTATION",
		"  Project:  https://soju.im/",
		"  Manual:   https://soju.im/doc/soju.1.html",
		"  sojuctl:  https://soju.im/doc/sojuctl.1.html",
		"  Source:   https://codeberg.org/emersion/soju",
		"",
		"URLs are displayed as plain text for copying. Soju-TUI does not open them or fetch remote content.",
	}
}

func (a *App) adminHandleKey(key string, r rune) {
	a.adminHandleKeyWithViewport(key, r, adminDefaultHelpWidth, adminDefaultHelpHeight)
}

func (a *App) adminHandleKeyWithViewport(key string, r rune, helpWidth, helpHeight int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.admin.ExitConfirm {
		switch {
		case key == "esc", r == 'n' || r == 'N':
			a.admin.ExitConfirm = false
			a.setStatusLocked("exit cancelled", 3e9)
		case r == 'y' || r == 'Y':
			a.admin.ExitConfirm = false
			a.closeLocked()
		}
		return
	}
	if key == "quit" || ((r == 'q' || r == 'Q') && a.admin.Form == nil && a.admin.Confirm == nil) {
		a.admin.ExitConfirm = true
		if a.admin.Busy {
			a.setStatusLocked("confirm exit; the running operation will be cancelled", 0)
		} else {
			a.setStatusLocked("confirm exit", 0)
		}
		return
	}
	if a.admin.Busy {
		return
	}
	if a.admin.Confirm != nil {
		confirmation := a.admin.Confirm
		if confirmation.Operation.ConfirmPhrase != "" {
			switch key {
			case "esc":
				a.admin.Confirm = nil
				a.setStatusLocked("operation cancelled", 3e9)
			case "backspace":
				if len(confirmation.Input) > 0 {
					confirmation.Input = confirmation.Input[:len(confirmation.Input)-1]
				}
			case "enter":
				if _, fits := confirmationLayout(confirmation.Operation, helpWidth, helpHeight); !fits {
					a.setStatusLocked("enlarge the terminal or use a smaller selection", 4e9)
					return
				}
				if string(confirmation.Input) != confirmation.Operation.ConfirmPhrase {
					a.setStatusLocked("confirmation phrase does not match", 4e9)
					return
				}
				op := confirmation.Operation
				a.admin.Confirm = nil
				a.requestConfirmedOperationLocked(op)
			default:
				if r != 0 && r >= 0x20 && r != 0x7f {
					confirmation.Input = append(confirmation.Input, r)
				}
			}
			return
		}
		switch {
		case key == "esc", r == 'n' || r == 'N':
			a.admin.Confirm = nil
			a.setStatusLocked("operation cancelled", 3e9)
		case r == 'y' || r == 'Y':
			op := a.admin.Confirm.Operation
			a.admin.Confirm = nil
			a.mu.Unlock()
			a.requestOperation(op)
			a.mu.Lock()
		}
		return
	}
	if a.admin.Form != nil {
		a.adminFormKeyLocked(key, r)
		return
	}
	key = adminNavigationAlias(key)
	if a.admin.HelpOpen {
		a.adminHelpKeyLocked(key, helpWidth, helpHeight)
		return
	}
	if a.admin.View == adminOutput && a.admin.Form == nil && a.admin.Confirm == nil {
		switch key {
		case "pageup", "scroll-up":
			a.admin.OutputScroll += adminOutputPageSize
			a.setStatusLocked("viewing older output · PgDn returns toward the latest lines", 0)
			return
		case "pagedown", "scroll-down":
			a.admin.OutputScroll -= adminOutputPageSize
			if a.admin.OutputScroll < 0 {
				a.admin.OutputScroll = 0
			}
			if a.admin.OutputScroll == 0 {
				a.setStatusLocked("showing latest output", 3e9)
			} else {
				a.setStatusLocked("viewing newer output", 0)
			}
			return
		}
	}
	if key == "help" || key == "?" {
		a.adminShowHelpLocked()
		return
	}
	items := a.adminMenuItemsLocked()
	if a.admin.OutputScroll > 0 && (key == "home" || key == "end") {
		a.admin.OutputScroll = 0
	}
	switch key {
	case "up":
		if len(items) > 0 {
			a.admin.Cursor = (a.admin.Cursor - 1 + len(items)) % len(items)
		}
	case "down":
		if len(items) > 0 {
			a.admin.Cursor = (a.admin.Cursor + 1) % len(items)
		}
	case "home":
		a.admin.Cursor = 0
	case "end":
		if len(items) > 0 {
			a.admin.Cursor = len(items) - 1
		}
	case "enter", "right":
		a.adminActivateMenuLocked(a.admin.Cursor)
	case "esc", "left":
		a.admin.View = adminDashboard
	case "r":
		a.adminRefreshLocked()
	}
}

// adminNavigationAlias translates letter keys only after forms and
// confirmations have consumed their input. Keeping the translation at this
// layer prevents navigation shortcuts from changing typed usernames,
// passwords, commands, or exact confirmation phrases.
func adminNavigationAlias(key string) string {
	switch key {
	case "k", "K", "w", "W":
		return "up"
	case "j", "J", "s", "S":
		return "down"
	case "h", "H", "a", "A":
		return "left"
	case "l", "L", "d", "D":
		return "right"
	default:
		return key
	}
}

func (a *App) requestConfirmedOperationLocked(operation AdminOperation) {
	if operation.CertificateState != "" {
		a.admin.PendingOperation = &operation
		probe := makeAdminOperation(a.backend.Config, "Revalidate upstream SASL certificate", operation.Preflight, nil, false, nil)
		probe.FollowUpKind = "cert-generate-guard"
		probe.Quiet = true
		a.mu.Unlock()
		a.requestOperation(probe)
		a.mu.Lock()
		a.setStatusLocked("rechecking upstream CertFP state before generation...", 0)
		return
	}
	a.mu.Unlock()
	a.requestOperation(operation)
	a.mu.Lock()
}

func (a *App) adminActivateMenuLocked(cursor int) {
	items := a.adminMenuItemsLocked()
	if cursor < 0 || cursor >= len(items) {
		return
	}
	item := items[cursor]
	if item.Kind != "tui-help" {
		a.admin.HelpOpen = false
		a.admin.HelpScroll = 0
	}
	switch item.Kind {
	case "server-status":
		a.adminRequestReadOnlyLocked("Server status", []string{"server", "status"})
	case "server-tls-certificate":
		a.adminShowServerTLSLocked()
	case "user-status":
		a.adminRequestReadOnlyLocked("List users", []string{"user", "status"})
	case "tui-help":
		a.adminShowHelpLocked()
	case "help":
		a.adminRequestReadOnlyLocked("BouncerServ help", []string{"help"})
	default:
		if adminFormRequiresExistingUser(item.Kind) {
			a.adminLoadUsersForFormLocked(item.Kind)
		} else {
			a.adminOpenFormLocked(item.Kind)
		}
	}
}

func (a *App) adminShowHelpLocked() {
	a.admin.HelpOpen = true
	a.admin.HelpScroll = 0
	a.admin.View = adminOutput
	a.setStatusLocked("Soju-TUI help · arrows/HJKL/WASD scroll · Esc or ? closes", 0)
}

func (a *App) adminHelpKeyLocked(key string, width, height int) {
	last := adminHelpMaxScroll(width, height)
	if a.admin.HelpScroll > last {
		a.admin.HelpScroll = last
	}
	switch key {
	case "help", "?", "esc", "left":
		a.admin.HelpOpen = false
		a.admin.HelpScroll = 0
		a.setStatusLocked("ready", 0)
	case "up":
		if a.admin.HelpScroll > 0 {
			a.admin.HelpScroll--
		}
	case "down":
		if a.admin.HelpScroll < last {
			a.admin.HelpScroll++
		}
	case "pageup":
		a.admin.HelpScroll -= 8
		if a.admin.HelpScroll < 0 {
			a.admin.HelpScroll = 0
		}
	case "pagedown":
		a.admin.HelpScroll += 8
		if a.admin.HelpScroll > last {
			a.admin.HelpScroll = last
		}
	case "home":
		a.admin.HelpScroll = 0
	case "end":
		a.admin.HelpScroll = last
	}
}

func adminFormRequiresExistingUser(kind string) bool {
	switch kind {
	case "user-status-specific", "user-password-change", "user-password-reset", "user-update", "user-identity-update", "user-delete",
		"network-create", "network-update", "network-reconnect", "network-delete", "network-status", "network-quote",
		"channel-create", "channel-update", "channel-delete", "channel-status",
		"cert-generate", "cert-fingerprint",
		"push-list", "push-remove", "account-push-list", "account-push-remove", "sasl-status", "sasl-set-plain", "sasl-reset",
		"device-cert-status", "device-cert-create", "device-cert-delete":
		return true
	default:
		return false
	}
}

func (a *App) adminLoadUsersForFormLocked(kind string) {
	op := makeAdminOperation(a.backend.Config, "Load Soju users", []string{"user", "status"}, nil, false, nil)
	op.FollowUpKind = "open-user-form"
	op.FormKind = kind
	op.Quiet = true
	a.mu.Unlock()
	a.requestOperation(op)
	a.mu.Lock()
}

func (a *App) adminRequestReadOnlyLocked(summary string, args []string) {
	op := makeAdminOperation(a.backend.Config, summary, args, args, false, nil)
	a.mu.Unlock()
	a.requestOperation(op)
	a.mu.Lock()
}

func (a *App) adminRefreshLocked() {
	args := a.admin.LastRefresh
	if len(args) == 0 {
		args = []string{"server", "status"}
	}
	op := makeAdminOperation(a.backend.Config, "Refresh", args, args, false, nil)
	a.mu.Unlock()
	a.requestOperation(op)
	a.mu.Lock()
}

func (a *App) adminOpenFormLocked(kind string) {
	form, err := newAdminForm(kind)
	if err != nil {
		a.setStatusLocked(err.Error(), 5e9)
		return
	}
	a.admin.Form = form
	a.admin.View = adminForm
	a.admin.Confirm = nil
	a.setStatusLocked("Enter advances · Space cycles choices · Ctrl-S previews · Esc cancels", 0)
}

func (a *App) adminOpenFormWithUsersLocked(kind string, users []string) error {
	if adminFormRequiresExistingNetwork(kind) {
		title := "Choose a user"
		if target, err := newAdminForm(kind); err == nil {
			title += " — " + target.Title
		}
		form := &AdminForm{
			Kind:       "network-discovery",
			TargetKind: kind,
			Title:      title,
			Fields: []AdminField{{
				Label: "User", Required: true, Kind: "text",
				Help: "select the user whose saved networks should be loaded",
			}},
		}
		if err := addUserChoices(form, users); err != nil {
			return err
		}
		a.admin.Form = form
		a.admin.View = adminForm
		a.admin.Confirm = nil
		a.setStatusLocked("Choose a user, then load their saved networks", 0)
		return nil
	}
	form, err := newAdminForm(kind)
	if err != nil {
		return err
	}
	if kind == "user-password-change" {
		users = preferExactUser(users, a.localUsername)
	}
	if err := addUserChoices(form, users); err != nil {
		return err
	}
	a.admin.Form = form
	a.admin.View = adminForm
	a.admin.Confirm = nil
	if kind == "user-password-change" {
		a.setStatusLocked("Confirm your Soju account · local username is preferred when it matches", 0)
	} else {
		a.setStatusLocked("Space cycles discovered users · typing selects a specific username", 0)
	}
	return nil
}

func preferExactUser(users []string, preferred string) []string {
	ordered := append([]string(nil), users...)
	if preferred == "" {
		return ordered
	}
	for index, candidate := range ordered {
		if candidate != preferred {
			continue
		}
		copy(ordered[1:index+1], ordered[0:index])
		ordered[0] = candidate
		break
	}
	return ordered
}

func adminFormRequiresExistingNetwork(kind string) bool {
	switch kind {
	case "network-update", "network-reconnect", "network-delete", "network-quote",
		"channel-create", "channel-update", "channel-delete", "channel-status",
		"cert-generate", "cert-fingerprint",
		"push-list", "push-remove", "sasl-status", "sasl-set-plain", "sasl-reset":
		return true
	default:
		return false
	}
}

func adminFormRequiresExistingChannel(kind string) bool {
	return kind == "channel-update" || kind == "channel-delete"
}

func networkSelectionAllowsAll(kind string) bool {
	return kind == "channel-status" || kind == "cert-fingerprint" || kind == "sasl-status"
}

func networkTargets(networks []NetworkStatus) []string {
	targets := make([]string, 0, len(networks))
	seen := make(map[string]bool)
	for _, network := range networks {
		target := network.Target()
		if target != "" && !seen[target] {
			targets = append(targets, target)
			seen[target] = true
		}
	}
	return targets
}

func addNetworkChoices(form *AdminForm, user string, networks []NetworkStatus, allowAll bool) error {
	targets := networkTargets(networks)
	if len(targets) == 0 {
		return errors.New("this user has no saved Soju networks")
	}
	for index := range form.Fields {
		field := &form.Fields[index]
		switch field.Label {
		case "User":
			field.Kind = "readonly"
			field.Value = user
			field.Original = user
			field.Help = "selected user; cancel to choose another"
		case "Network":
			options := append([]string(nil), targets...)
			if allowAll {
				options = append([]string{allNetworksSelection}, options...)
				field.Required = false
			}
			field.Kind = "network"
			field.Options = options
			field.Value = options[0]
			field.Original = options[0]
			field.Help = "Space cycles discovered networks; Backspace/type enters a specific network"
			if allowAll {
				field.Help = "Space cycles All/discovered networks; blank also means all networks"
			}
		}
	}
	return nil
}

func (a *App) adminOpenNetworkFormLocked(kind, user, output string) error {
	networks := parseNetworkStatuses(output)
	if len(networks) == 0 {
		return errors.New("no saved Soju networks were discovered for user " + user)
	}
	if adminFormRequiresExistingChannel(kind) {
		form := &AdminForm{Kind: "channel-discovery", TargetKind: kind, Title: "Choose a network", Fields: []AdminField{
			{Label: "User", Value: user, Original: user, Required: true, Kind: "readonly", Help: "selected user; cancel to choose another"},
			{Label: "Network", Required: true, Kind: "text"},
		}}
		if err := addNetworkChoices(form, user, networks, false); err != nil {
			return err
		}
		a.admin.Form = form
		a.admin.View = adminForm
		a.setStatusLocked("Choose a network, then load its saved channels", 0)
		return nil
	}
	form, err := newAdminForm(kind)
	if err != nil {
		return err
	}
	if err := addNetworkChoices(form, user, networks, networkSelectionAllowsAll(kind)); err != nil {
		return err
	}
	a.admin.Form = form
	a.admin.View = adminForm
	a.setStatusLocked("Space cycles discovered networks; typing selects a specific network", 0)
	return nil
}

func addChannelChoices(form *AdminForm, user, network string, channels []ChannelStatus) error {
	if len(channels) == 0 {
		return errors.New("no saved channels were discovered on network " + network)
	}
	for index := range form.Fields {
		field := &form.Fields[index]
		switch field.Label {
		case "User":
			field.Kind, field.Value, field.Original = "readonly", user, user
		case "Network":
			field.Kind, field.Value, field.Original = "readonly", network, network
		case "Channel":
			field.Kind = "channel"
			field.Options = make([]string, 0, len(channels))
			for _, channel := range channels {
				field.Options = append(field.Options, channel.Name)
			}
			field.Value, field.Original = field.Options[0], field.Options[0]
			field.Help = "Space cycles discovered channels; Backspace/type enters a specific channel"
		}
	}
	return nil
}

func (a *App) adminOpenChannelFormLocked(kind, user, network, output string) error {
	channels := parseChannelStatuses(output)
	if len(channels) == 0 {
		return errors.New("no saved channels were discovered on network " + network)
	}
	if kind == "channel-update" {
		form := &AdminForm{Kind: "channel-update-lookup", TargetKind: kind, Title: "Choose a channel to update", Fields: []AdminField{
			{Label: "User", Value: user, Original: user, Required: true, Kind: "readonly"},
			{Label: "Network", Value: network, Original: network, Required: true, Kind: "readonly"},
			{Label: "Channel", Required: true, Kind: "text"},
		}}
		if err := addChannelChoices(form, user, network, channels); err != nil {
			return err
		}
		a.admin.Form = form
		a.admin.View = adminForm
		a.setStatusLocked("Choose a saved channel to load its current public state", 0)
		return nil
	}
	form, err := newAdminForm(kind)
	if err != nil {
		return err
	}
	if err := addChannelChoices(form, user, network, channels); err != nil {
		return err
	}
	a.admin.Form = form
	a.admin.View = adminForm
	a.setStatusLocked("Space cycles discovered channels; typing selects a specific channel", 0)
	return nil
}

func addUserChoices(form *AdminForm, users []string) error {
	if len(users) == 0 {
		return errors.New("no Soju users available")
	}
	targetLabel := "User"
	if form.Kind == "user-password-change" || form.Kind == "user-password-reset" || form.Kind == "user-update" || form.Kind == "user-delete" {
		targetLabel = "Username"
	}
	for index := range form.Fields {
		field := &form.Fields[index]
		if field.Label != targetLabel {
			continue
		}
		field.Kind = "user"
		field.Value = users[0]
		field.Original = users[0]
		field.Options = append([]string(nil), users...)
		field.Help = "Space cycles all discovered users; Backspace/type enters a specific username"
		return nil
	}
	return fmt.Errorf("form %q has no %s field", form.Kind, targetLabel)
}

func newAdminForm(kind string) (*AdminForm, error) {
	field := func(label, value string, required, secret bool, fieldKind, help string) AdminField {
		return AdminField{Label: label, Value: value, Required: required, Secret: secret, Kind: fieldKind, Help: help}
	}
	boolField := func(label, value string, required bool) AdminField {
		return field(label, value, required, false, "bool", "Space cycles true/false")
	}
	optionalBool := func(label string) AdminField {
		return field(label, "", false, false, "optional-bool", "Space cycles unset/true/false")
	}
	presenceField := func(label, help string) AdminField {
		return field(label, "", false, false, "optional-flag", help+"; Space cycles unset/true")
	}
	selectField := func(label, help string, options ...string) AdminField {
		value := ""
		if len(options) > 0 {
			value = options[0]
		}
		return AdminField{Label: label, Value: value, Original: value, Kind: "select", Help: help, Options: options}
	}
	userTarget := field("User", "", true, false, "text", "soju username")
	networkTarget := field("Network", "", true, false, "text", "network name or address")

	baseNetwork := []AdminField{
		userTarget,
		networkTarget,
		field("Address", "", true, false, "text", "ircs://host[:port], irc+insecure://host, or irc+unix:///path"),
		field("Name", "", false, false, "text", "short display name"),
		field("Nickname", "", false, false, "text", "upstream nickname"),
		field("Username", "", false, false, "text", "upstream username"),
		field("Password", "", false, true, "text", "upstream server password"),
		field("Realname", "", false, false, "text", "upstream real name"),
		field("Server TLS fingerprint", "", false, false, "text", "optional SHA-256/SHA-512 upstream server certificate pin; not SASL CertFP"),
		optionalBool("Auto-away"),
		optionalBool("Enabled"),
		presenceField("Ignore limit", "admin-only override for this operation"),
		field("Connect command", "", false, false, "text", "raw IRC command sent after connecting"),
		field("Additional connect commands", "", false, false, "text", `optional JSON array, e.g. ["MODE nick +i","PRIVMSG NickServ :IDENTIFY ..."]`),
	}
	baseChannel := []AdminField{
		userTarget,
		networkTarget,
		field("Channel", "", true, false, "text", "channel name, e.g. #chat"),
		optionalBool("Detached"),
		selectField("Relay detached", "message, highlight, none, default", "", "message", "highlight", "none", "default"),
		selectField("Reattach on", "message, highlight, none, default", "", "message", "highlight", "none", "default"),
		field("Detach after", "", false, false, "text", "duration such as 30m or 0"),
		selectField("Detach on", "message, highlight, none, default", "", "message", "highlight", "none", "default"),
	}

	switch kind {
	case "user-status-specific":
		return &AdminForm{Kind: kind, Title: "Show specific soju user", Fields: []AdminField{userTarget}}, nil
	case "user-create":
		return &AdminForm{Kind: kind, Title: "Create soju user", Fields: []AdminField{
			field("Username", "", true, false, "text", "immutable account name"),
			field("Password", "", false, true, "text", "bouncer login password; omit only when password is disabled"),
			boolField("Admin", "false", false),
			field("Nickname", "", false, false, "text", "fallback IRC nickname"),
			field("Realname", "", false, false, "text", "fallback IRC real name"),
			boolField("Enabled", "true", false),
			field("Max networks", "-1", false, false, "text", "0 none, -1 global default"),
			presenceField("Disable password", "disable password authentication for this account"),
		}}, nil
	case "user-password-change":
		return &AdminForm{Kind: kind, Title: "Change my password", Fields: []AdminField{
			field("Username", "", true, false, "text", "confirm your Soju account; the matching local username is preferred when available"),
			field("New password", "", true, true, "text", "new bouncer login password"),
			field("Confirm password", "", true, true, "text", "enter the new password again"),
		}}, nil
	case "user-password-reset":
		return &AdminForm{Kind: kind, Title: "Reset user password", Fields: []AdminField{
			field("Username", "", true, false, "text", "account whose bouncer login password will be replaced"),
			field("New password", "", true, true, "text", "replacement bouncer login password"),
			field("Confirm password", "", true, true, "text", "enter the replacement password again"),
		}}, nil
	case "user-update":
		return &AdminForm{Kind: kind, Title: "Update soju user", Fields: []AdminField{
			field("Username", "", true, false, "text", "account to update"),
			field("New password", "", false, true, "text", "leave blank to keep current"),
			field("Confirm new password", "", false, true, "text", "required when setting a new password"),
			optionalBool("Admin"),
			optionalBool("Enabled"),
			field("Max networks", "", false, false, "text", "leave blank to keep current"),
			presenceField("Disable password", "disable password authentication; set a new password to re-enable it"),
		}}, nil
	case "user-identity-update":
		return &AdminForm{Kind: kind, Title: "Update user's IRC identity", Fields: []AdminField{
			userTarget,
			field("Nickname", "", false, false, "text", "new fallback IRC nickname; blank keeps current"),
			field("Realname", "", false, false, "text", "new fallback IRC real name; blank keeps current"),
			selectField("Explicitly clear", "clear one saved identity value", "", "nickname", "realname"),
		}}, nil
	case "user-delete":
		return &AdminForm{Kind: kind, Title: "Delete soju user", Fields: []AdminField{field("Username", "", true, false, "text", "account to delete")}}, nil
	case "network-create":
		fields := append([]AdminField{baseNetwork[0]}, baseNetwork[2:]...)
		return &AdminForm{Kind: kind, Title: "Create network for user", Fields: fields}, nil
	case "network-update":
		return &AdminForm{Kind: "network-update-lookup", Title: "Load network settings", Fields: []AdminField{
			userTarget,
			networkTarget,
		}}, nil
	case "network-reconnect":
		return &AdminForm{Kind: kind, Title: "Reconnect upstream network", Fields: []AdminField{userTarget, networkTarget}}, nil
	case "network-delete":
		return &AdminForm{Kind: kind, Title: "Delete network for user", Fields: []AdminField{userTarget, networkTarget}}, nil
	case "network-status":
		return &AdminForm{Kind: kind, Title: "Show networks for user", Fields: []AdminField{userTarget}}, nil
	case "network-quote":
		return &AdminForm{Kind: kind, Title: "Send raw command to network", Fields: []AdminField{userTarget, networkTarget, field("IRC command", "", true, false, "text", "sent literally to the upstream")}}, nil
	case "channel-create", "channel-update":
		return &AdminForm{Kind: kind, Title: map[string]string{"channel-create": "Create channel for user", "channel-update": "Update channel for user"}[kind], Fields: baseChannel}, nil
	case "channel-delete", "channel-status":
		fields := []AdminField{userTarget, networkTarget}
		if kind == "channel-status" {
			fields[1].Required = false
			fields[1].Help = "blank lists channels across all networks"
		}
		if kind == "channel-delete" {
			fields = append(fields, field("Channel", "", true, false, "text", "channel to delete"))
		}
		return &AdminForm{Kind: kind, Title: map[string]string{"channel-delete": "Delete channel for user", "channel-status": "Show channels for user"}[kind], Fields: fields}, nil
	case "cert-generate":
		return &AdminForm{Kind: kind, Title: "Generate self-signed upstream IRC CertFP (host TLS is untouched)", Fields: []AdminField{userTarget, networkTarget, selectField("Key type", "replaces only this network's SASL EXTERNAL key: rsa, ecdsa, ed25519", "rsa", "ecdsa", "ed25519"), field("RSA bits", "3072", false, false, "text", "RSA only; secure range 2048-8192")}}, nil
	case "cert-fingerprint":
		return &AdminForm{Kind: kind, Title: "Show upstream CertFP fingerprints", Fields: []AdminField{userTarget, networkTarget}}, nil
	case "push-list", "push-remove", "account-push-list", "account-push-remove":
		fields := []AdminField{userTarget}
		scope := "account-wide"
		if !strings.HasPrefix(kind, "account-") {
			fields = append(fields, networkTarget)
			scope = "network"
		}
		action := "List"
		if strings.HasSuffix(kind, "-remove") {
			action = "Remove"
			fields = append(fields, field("References", "", true, false, "text", "Paste 1-25 comma-separated references from List Web Push. Active devices may stop receiving notifications."))
		}
		return &AdminForm{Kind: kind, Title: action + " " + scope + " Web Push subscriptions", Fields: fields}, nil
	case "sasl-status":
		return &AdminForm{Kind: kind, Title: "Show SASL status", Fields: []AdminField{userTarget, networkTarget}}, nil
	case "sasl-set-plain":
		return &AdminForm{Kind: kind, Title: "Set SASL PLAIN", Fields: []AdminField{userTarget, networkTarget, field("Upstream username", "", true, false, "text", "IRC account username"), field("Upstream password", "", true, true, "text", "IRC account password")}}, nil
	case "sasl-reset":
		return &AdminForm{Kind: kind, Title: "Reset SASL", Fields: []AdminField{userTarget, networkTarget}}, nil
	case "device-cert-status":
		return &AdminForm{Kind: kind, Title: "Show client device certificates", Fields: []AdminField{userTarget}}, nil
	case "device-cert-create":
		return &AdminForm{Kind: kind, Title: "Register client device certificate", Fields: []AdminField{userTarget, field("Fingerprint", "", true, false, "text", "downstream client certificate fingerprint; requires client-cert-auth"), field("Label", "", true, false, "text", "human-readable device label")}}, nil
	case "device-cert-delete":
		return &AdminForm{Kind: kind, Title: "Delete device certificate", Fields: []AdminField{userTarget, field("Fingerprint", "", true, false, "text", "certificate fingerprint")}}, nil
	case "server-notice":
		return &AdminForm{Kind: kind, Title: "Broadcast server notice", Fields: []AdminField{field("Message", "", true, false, "text", "sent to every connected bouncer user")}}, nil
	case "server-debug":
		return &AdminForm{Kind: kind, Title: "Change debug logging", Fields: []AdminField{boolField("Debug", "false", true)}}, nil
	default:
		return nil, fmt.Errorf("unknown admin form %q", kind)
	}
}

func (a *App) adminFormKeyLocked(key string, r rune) {
	form := a.admin.Form
	if form == nil {
		return
	}
	field := &form.Fields[form.Cursor]
	switch key {
	case "up":
		if form.Cursor > 0 {
			form.Cursor--
		}
	case "down", "tab":
		if form.Cursor < len(form.Fields)-1 {
			form.Cursor++
		}
	case "backtab":
		if form.Cursor > 0 {
			form.Cursor--
		}
	case "backspace":
		if field.Kind == "text" || field.Kind == "user" || field.Kind == "network" || field.Kind == "channel" {
			runes := []rune(field.Value)
			if len(runes) > 0 {
				field.Value = string(runes[:len(runes)-1])
			}
		}
	case "space":
		if field.Kind == "text" {
			field.Value += " "
		} else {
			adminCycleField(field)
		}
	case "enter":
		if form.Cursor < len(form.Fields)-1 {
			form.Cursor++
		} else {
			a.adminSubmitFormLocked()
		}
	case "submit":
		a.adminSubmitFormLocked()
	case "esc":
		a.admin.Form = nil
		a.admin.View = adminDashboard
		a.setStatusLocked("form cancelled", 3e9)
	default:
		if r != 0 && (field.Kind == "text" || field.Kind == "user" || field.Kind == "network" || field.Kind == "channel") {
			field.Value += string(r)
		}
	}
}

func adminCycleField(field *AdminField) {
	switch field.Kind {
	case "bool":
		if field.Value == "true" {
			field.Value = "false"
		} else {
			field.Value = "true"
		}
	case "optional-bool":
		switch field.Value {
		case "":
			field.Value = "true"
		case "true":
			field.Value = "false"
		default:
			field.Value = ""
		}
	case "optional-flag":
		if field.Value == "true" {
			field.Value = ""
		} else {
			field.Value = "true"
		}
	case "select":
		if len(field.Options) == 0 {
			return
		}
		for i, value := range field.Options {
			if field.Value == value {
				field.Value = field.Options[(i+1)%len(field.Options)]
				return
			}
		}
		field.Value = field.Options[0]
	case "user", "network", "channel":
		if len(field.Options) == 0 {
			return
		}
		for index, value := range field.Options {
			if field.Value == value {
				field.Value = field.Options[(index+1)%len(field.Options)]
				return
			}
		}
		field.Value = field.Options[0]
	}
}

func (a *App) adminSubmitFormLocked() {
	form := a.admin.Form
	if form == nil {
		return
	}
	if form.Kind == "network-discovery" {
		a.adminSubmitNetworkDiscoveryLocked(form)
		return
	}
	if form.Kind == "channel-discovery" {
		a.adminSubmitChannelDiscoveryLocked(form)
		return
	}
	if form.Kind == "cert-fingerprint" && (formValue(form, "Network") == "" || formValue(form, "Network") == allNetworksSelection) {
		a.adminStartCertFingerprintBatchLocked(form)
		return
	}
	if form.Kind == "sasl-status" && (formValue(form, "Network") == "" || formValue(form, "Network") == allNetworksSelection) {
		a.adminStartSASLStatusBatchLocked(form)
		return
	}
	op, err := buildAdminOperation(a.backend.Config, form)
	if err != nil {
		a.setStatusLocked(err.Error(), 5e9)
		return
	}
	a.admin.Form = nil
	if form.Kind == "cert-generate" {
		if len(op.Preflight) == 0 {
			a.admin.Output = append(a.admin.Output, "ERROR: certificate generation has no safe preflight command")
			a.admin.View = adminOutput
			a.setStatusLocked("certificate generation cancelled safely", 0)
			return
		}
		a.admin.PendingOperation = &op
		probe := makeAdminOperation(a.backend.Config, "Check existing upstream SASL certificate", op.Preflight, nil, false, nil)
		probe.FollowUpKind = "cert-generate-preflight"
		probe.Quiet = true
		a.mu.Unlock()
		a.requestOperation(probe)
		a.mu.Lock()
		a.setStatusLocked("checking for an existing upstream CertFP before generation...", 0)
		return
	}
	if op.Mutating {
		a.admin.Confirm = &AdminConfirmation{Operation: op}
		a.admin.View = adminOutput
		if op.ConfirmPhrase != "" {
			a.setStatusLocked("type the displayed phrase exactly and press Enter, or Esc to cancel", 0)
		} else {
			a.setStatusLocked("review the redacted command, then press y to apply or n to cancel", 0)
		}
		return
	}
	a.mu.Unlock()
	a.requestOperation(op)
	a.mu.Lock()
}

func formValue(form *AdminForm, label string) string {
	for _, field := range form.Fields {
		if field.Label == label {
			return strings.TrimSpace(field.Value)
		}
	}
	return ""
}

func (a *App) adminSubmitNetworkDiscoveryLocked(form *AdminForm) {
	user := formValue(form, "User")
	if user == "" {
		a.setStatusLocked("User is required", 5e9)
		return
	}
	op := makeAdminOperation(a.backend.Config, "Load saved networks for "+user, []string{"user", "run", user, "network", "status"}, nil, false, nil)
	op.FollowUpKind, op.FormKind, op.TargetUser, op.Quiet = "open-network-form", form.TargetKind, user, true
	a.admin.Form = nil
	a.mu.Unlock()
	a.requestOperation(op)
	a.mu.Lock()
}

func (a *App) adminSubmitChannelDiscoveryLocked(form *AdminForm) {
	user, network := formValue(form, "User"), formValue(form, "Network")
	if user == "" || network == "" {
		a.setStatusLocked("User and Network are required", 5e9)
		return
	}
	op := makeAdminOperation(a.backend.Config, "Load saved channels on "+network, []string{"user", "run", user, "channel", "status", "-network", network}, nil, false, nil)
	op.FollowUpKind, op.FormKind, op.TargetUser, op.TargetNetwork, op.Quiet = "open-channel-form", form.TargetKind, user, network, true
	a.admin.Form = nil
	a.mu.Unlock()
	a.requestOperation(op)
	a.mu.Lock()
}

func certFingerprintBatchOperations(config, user string, networks []string) []AdminOperation {
	operations := make([]AdminOperation, 0, len(networks))
	for _, network := range networks {
		if network == "" || network == allNetworksSelection {
			continue
		}
		args := []string{"user", "run", user, "certfp", "fingerprint", "-network", network}
		op := makeAdminOperation(config, "Show upstream CertFP fingerprints", args, nil, false, nil)
		op.FollowUpKind, op.TargetUser, op.TargetNetwork, op.Quiet = "cert-fingerprint-batch", user, network, true
		operations = append(operations, op)
	}
	return operations
}

func saslStatusBatchOperations(config, user string, networks []string) []AdminOperation {
	operations := make([]AdminOperation, 0, len(networks))
	for _, network := range networks {
		if network == "" || network == allNetworksSelection {
			continue
		}
		args := []string{"user", "run", user, "sasl", "status", "-network", network}
		op := makeAdminOperation(config, "Show SASL status", args, nil, false, nil)
		op.FollowUpKind, op.TargetUser, op.TargetNetwork, op.Quiet = "sasl-status-batch", user, network, true
		operations = append(operations, op)
	}
	return operations
}

func (a *App) adminStartCertFingerprintBatchLocked(form *AdminForm) {
	user := formValue(form, "User")
	var networks []string
	for _, field := range form.Fields {
		if field.Label == "Network" {
			for _, option := range field.Options {
				if option != allNetworksSelection {
					networks = append(networks, option)
				}
			}
		}
	}
	operations := certFingerprintBatchOperations(a.backend.Config, user, networks)
	if user == "" || len(operations) == 0 {
		a.setStatusLocked("No discovered networks are available for CertFP inspection", 5e9)
		return
	}
	a.admin.Form = nil
	a.admin.Output = append(a.admin.Output, "UPSTREAM CERTFP FINGERPRINTS FOR USER: "+user)
	a.admin.PendingBatch = append([]AdminOperation(nil), operations[1:]...)
	a.admin.BatchFailures = 0
	a.mu.Unlock()
	a.requestOperation(operations[0])
	a.mu.Lock()
}

func (a *App) adminStartSASLStatusBatchLocked(form *AdminForm) {
	user := formValue(form, "User")
	var networks []string
	for _, field := range form.Fields {
		if field.Label == "Network" {
			for _, option := range field.Options {
				if option != allNetworksSelection {
					networks = append(networks, option)
				}
			}
		}
	}
	operations := saslStatusBatchOperations(a.backend.Config, user, networks)
	if user == "" || len(operations) == 0 {
		a.setStatusLocked("No discovered networks are available for SASL inspection", 5e9)
		return
	}
	a.admin.Form = nil
	a.admin.Output = append(a.admin.Output, "SASL STATUS FOR USER: "+user)
	a.admin.PendingBatch = append([]AdminOperation(nil), operations[1:]...)
	a.admin.BatchFailures = 0
	a.mu.Unlock()
	a.requestOperation(operations[0])
	a.mu.Lock()
}

func newChannelUpdateForm(user, network string, channel ChannelStatus) *AdminForm {
	detached := "false"
	if channel.Detached {
		detached = "true"
	}
	field := func(label, value, kind, help string) AdminField {
		return AdminField{Label: label, Value: value, Original: value, Required: label == "User" || label == "Network" || label == "Channel", Kind: kind, Help: help}
	}
	return &AdminForm{Kind: "channel-update", Title: "Update channel for user", Fields: []AdminField{
		field("User", user, "readonly", "loaded target; cancel to choose another user"),
		field("Network", network, "readonly", "loaded target; cancel to choose another network"),
		field("Channel", channel.Name, "readonly", "loaded target; cancel to choose another channel"),
		field("Detached", detached, "optional-bool", "loaded from channel status; Space cycles true/false"),
		{Label: "Relay detached", Kind: "select", Help: "not exposed by Soju; blank keeps current; Space cycles choices", Options: []string{"", "message", "highlight", "none", "default"}},
		{Label: "Reattach on", Kind: "select", Help: "not exposed by Soju; blank keeps current; Space cycles choices", Options: []string{"", "message", "highlight", "none", "default"}},
		field("Detach after", "", "text", "not exposed by Soju; blank keeps current; duration such as 30m or 0"),
		{Label: "Detach on", Kind: "select", Help: "not exposed by Soju; blank keeps current; Space cycles choices", Options: []string{"", "message", "highlight", "none", "default"}},
	}}
}

func newNetworkUpdateForm(user string, network NetworkStatus) *AdminForm {
	field := func(label, value string, required, secret bool, kind, help string) AdminField {
		return AdminField{Label: label, Value: value, Original: value, Required: required, Secret: secret, Kind: kind, Help: help}
	}
	optional := func(label, value, help string) AdminField {
		return field(label, value, false, false, "optional-bool", help)
	}
	presence := func(label, help string) AdminField {
		return field(label, "", false, false, "optional-flag", help+"; Space cycles unset/true")
	}
	selectField := func(label, help string, options ...string) AdminField {
		return AdminField{Label: label, Kind: "select", Help: help, Options: options}
	}
	enabled := "true"
	if network.Disabled {
		enabled = "false"
	}
	return &AdminForm{Kind: "network-update", Title: "Update network for user", Fields: []AdminField{
		field("User", user, true, false, "readonly", "loaded target; cancel to choose a different user"),
		field("Network", network.Target(), true, false, "readonly", "loaded target; cancel to choose a different network"),
		field("Address", network.Address, false, false, "text", "loaded from sojuctl; cannot be empty"),
		field("Name", network.Name, false, false, "text", "loaded from sojuctl; blank clears it only if changed"),
		field("Nickname", "", false, false, "text", "not exposed by sojuctl; blank keeps current"),
		field("Username", "", false, false, "text", "not exposed by sojuctl; blank keeps current"),
		field("Password", "", false, true, "text", "never read or displayed; blank keeps current"),
		field("Realname", "", false, false, "text", "not exposed by sojuctl; blank keeps current"),
		field("Server TLS fingerprint", "", false, false, "text", "SHA-256/SHA-512 upstream server pin; blank keeps current; not SASL CertFP"),
		optional("Auto-away", "", "not exposed by sojuctl; unset keeps current"),
		optional("Enabled", enabled, "loaded from network status"),
		presence("Ignore limit", "admin-only override for this operation"),
		field("Connect command", "", false, false, "text", "not exposed by sojuctl; entering commands replaces the saved list"),
		field("Additional connect commands", "", false, false, "text", "optional JSON array; combined maximum is 20 commands"),
		selectField("Explicitly clear", "clear one undisclosed saved value", "", "password", "server TLS fingerprint", "nickname", "username", "realname", "connect commands"),
	}}
}

var pushReference = regexp.MustCompile("^[0-9a-f]{16}$")

func buildAdminOperation(config string, form *AdminForm) (AdminOperation, error) {
	values := make(map[string]string, len(form.Fields))
	originals := make(map[string]string, len(form.Fields))
	for _, field := range form.Fields {
		if strings.ContainsAny(field.Value, "\x00\r\n") {
			return AdminOperation{}, fmt.Errorf("%s contains a forbidden control character", field.Label)
		}
		values[field.Label] = field.Value
		originals[field.Label] = field.Original
		if field.Required && strings.TrimSpace(field.Value) == "" {
			return AdminOperation{}, fmt.Errorf("%s is required", field.Label)
		}
	}
	if form.Kind == "network-update" {
		if values["User"] != originals["User"] || values["Network"] != originals["Network"] {
			return AdminOperation{}, errors.New("user and network identify the loaded target and cannot be changed; cancel and load a different network")
		}
		if originals["Address"] != "" && strings.TrimSpace(values["Address"]) == "" {
			return AdminOperation{}, errors.New("address cannot be empty; cancel and delete the network if it is no longer needed")
		}
	}
	if form.Kind == "channel-update" {
		for _, label := range []string{"User", "Network", "Channel"} {
			if originals[label] != "" && values[label] != originals[label] {
				return AdminOperation{}, errors.New("user, network, and channel identify the loaded target and cannot be changed; cancel and load a different channel")
			}
		}
	}
	boolArg := func(args *[]string, flagName, value string) error {
		if value == "" {
			return nil
		}
		if value != "true" && value != "false" {
			return fmt.Errorf("%s must be true or false", flagName)
		}
		*args = append(*args, flagName, value)
		return nil
	}
	standardBoolArg := func(args *[]string, flagName, value string) error {
		if value != "true" && value != "false" {
			return fmt.Errorf("%s must be true or false", flagName)
		}
		// Go's standard bool flags treat a bare -flag as true and do not
		// consume the following argv entry. The =value form is therefore
		// required when explicitly selecting false (and is unambiguous for true).
		*args = append(*args, flagName+"="+value)
		return nil
	}
	presenceFlag := func(args *[]string, flagName, value string) error {
		if value == "" {
			return nil
		}
		if value != "true" && value != "false" {
			return fmt.Errorf("%s must be true or false", flagName)
		}
		if value == "true" {
			*args = append(*args, flagName)
		}
		return nil
	}
	userRun := func(user string, commandParts ...string) []string {
		return append([]string{"user", "run", user}, commandParts...)
	}
	var networkCommandSecrets []string
	networkArgs := func(create bool) ([]string, error) {
		args := []string{}
		address := values["Address"]
		if strings.HasPrefix(address, "irc+unix://") {
			// Soju v0.9.0 and v0.10.1 service command validators require the
			// legacy unix:// spelling even though irc+unix:// is the clearer
			// public form. Normalize at the argv boundary for both supported
			// stable releases.
			address = "unix://" + strings.TrimPrefix(address, "irc+unix://")
		}
		if create {
			args = append(args, "-addr", address)
		} else if values["Address"] != originals["Address"] {
			args = append(args, "-addr", address)
		}
		for _, pair := range [][2]string{{"-name", "Name"}, {"-nick", "Nickname"}, {"-username", "Username"}, {"-pass", "Password"}, {"-realname", "Realname"}, {"-certfp", "Server TLS fingerprint"}} {
			if (create && values[pair[1]] != "") || (!create && values[pair[1]] != originals[pair[1]]) {
				args = append(args, pair[0], values[pair[1]])
			}
		}
		connectCommands := make([]string, 0, 20)
		if values["Connect command"] != "" {
			connectCommands = append(connectCommands, values["Connect command"])
		}
		if encoded := strings.TrimSpace(values["Additional connect commands"]); encoded != "" {
			var additional []string
			if err := json.Unmarshal([]byte(encoded), &additional); err != nil {
				return nil, fmt.Errorf("additional connect commands must be a JSON array of strings: %w", err)
			}
			connectCommands = append(connectCommands, additional...)
		}
		if len(connectCommands) > 20 {
			return nil, errors.New("soju accepts at most 20 connect commands")
		}
		for index, command := range connectCommands {
			if command == "" {
				return nil, fmt.Errorf("connect command %d is empty", index+1)
			}
			if strings.ContainsAny(command, "\x00\r\n") {
				return nil, fmt.Errorf("connect command %d contains a forbidden control character", index+1)
			}
			networkCommandSecrets = append(networkCommandSecrets, command)
		}
		for _, command := range connectCommands {
			args = append(args, "-connect-command", command)
		}
		clearSelection := values["Explicitly clear"]
		clearFields := map[string][2]string{
			"password":               {"-pass", "Password"},
			"server TLS fingerprint": {"-certfp", "Server TLS fingerprint"},
			"nickname":               {"-nick", "Nickname"},
			"username":               {"-username", "Username"},
			"realname":               {"-realname", "Realname"},
			"connect commands":       {"-connect-command", "Connect command"},
		}
		if clearSelection != "" {
			clearField, ok := clearFields[clearSelection]
			if !ok {
				return nil, fmt.Errorf("unknown Explicitly clear selection %q", clearSelection)
			}
			if clearSelection == "connect commands" {
				if len(connectCommands) > 0 {
					return nil, errors.New("clearing connect commands cannot be combined with new connect commands")
				}
			} else if values[clearField[1]] != "" {
				return nil, fmt.Errorf("clearing %s cannot be combined with a new value", clearSelection)
			}
			args = append(args, clearField[0], "")
		}
		for _, pair := range [][2]string{{"-auto-away", "Auto-away"}, {"-enabled", "Enabled"}} {
			value := values[pair[1]]
			if !create && value == originals[pair[1]] {
				value = ""
			}
			if err := boolArg(&args, pair[0], value); err != nil {
				return nil, err
			}
		}
		ignoreLimit := values["Ignore limit"]
		if !create && ignoreLimit == originals["Ignore limit"] {
			ignoreLimit = ""
		}
		if err := presenceFlag(&args, "-ignore-limit", ignoreLimit); err != nil {
			return nil, err
		}
		return args, nil
	}
	channelArgs := func(create bool) ([]string, error) {
		args := []string{}
		detached := values["Detached"]
		if !create && detached == originals["Detached"] {
			detached = ""
		}
		if err := boolArg(&args, "-detached", detached); err != nil {
			return nil, err
		}
		for _, pair := range [][2]string{{"-relay-detached", "Relay detached"}, {"-reattach-on", "Reattach on"}, {"-detach-after", "Detach after"}, {"-detach-on", "Detach on"}} {
			if values[pair[1]] != "" && (create || values[pair[1]] != originals[pair[1]]) {
				args = append(args, pair[0], values[pair[1]])
			}
		}
		return args, nil
	}

	mutating := true
	var refresh []string
	var preflight []string
	secrets := []string{}
	var args []string
	summary := form.Title
	switch form.Kind {
	case "user-status-specific":
		mutating = false
		args = []string{"user", "status", values["User"]}
		refresh = args
	case "user-create":
		if err := validateDiscoverableUsername(values["Username"]); err != nil {
			return AdminOperation{}, err
		}
		if _, err := parseMaxNetworks(values["Max networks"]); err != nil {
			return AdminOperation{}, err
		}
		if values["Disable password"] == "true" && values["Password"] != "" {
			return AdminOperation{}, errors.New("password must be empty when Disable password is true")
		}
		if values["Disable password"] != "true" && strings.TrimSpace(values["Password"]) == "" {
			return AdminOperation{}, errors.New("password is required unless Disable password is true")
		}
		args = []string{"user", "create", "-username", values["Username"]}
		if values["Password"] != "" {
			args = append(args, "-password", values["Password"])
		}
		secrets = append(secrets, values["Password"])
		if values["Admin"] != "false" {
			if err := standardBoolArg(&args, "-admin", values["Admin"]); err != nil {
				return AdminOperation{}, err
			}
		}
		for _, pair := range [][2]string{{"-nick", "Nickname"}, {"-realname", "Realname"}} {
			if values[pair[1]] != "" {
				args = append(args, pair[0], values[pair[1]])
			}
		}
		if values["Max networks"] != "" && values["Max networks"] != "-1" {
			args = append(args, "-max-networks", values["Max networks"])
		}
		if values["Enabled"] != "true" {
			if err := standardBoolArg(&args, "-enabled", values["Enabled"]); err != nil {
				return AdminOperation{}, err
			}
		}
		if err := presenceFlag(&args, "-disable-password", values["Disable password"]); err != nil {
			return AdminOperation{}, err
		}
		refresh = []string{"user", "status"}
	case "user-password-change", "user-password-reset":
		if values["New password"] != values["Confirm password"] {
			return AdminOperation{}, errors.New("new password and confirmation do not match")
		}
		args = []string{"user", "update", values["Username"], "-password", values["New password"]}
		secrets = append(secrets, values["New password"])
		refresh = []string{"user", "status", values["Username"]}
	case "user-update":
		if values["Max networks"] != "" {
			if _, err := parseMaxNetworks(values["Max networks"]); err != nil {
				return AdminOperation{}, err
			}
		}
		if values["Disable password"] == "true" && values["New password"] != "" {
			return AdminOperation{}, errors.New("new password must be empty when Disable password is true")
		}
		if values["New password"] != values["Confirm new password"] {
			return AdminOperation{}, errors.New("new password and confirmation do not match")
		}
		args = []string{"user", "update", values["Username"]}
		if values["New password"] != "" {
			args = append(args, "-password", values["New password"])
			secrets = append(secrets, values["New password"])
		}
		for _, pair := range [][2]string{{"-admin", "Admin"}, {"-enabled", "Enabled"}} {
			if err := boolArg(&args, pair[0], values[pair[1]]); err != nil {
				return AdminOperation{}, err
			}
		}
		if err := presenceFlag(&args, "-disable-password", values["Disable password"]); err != nil {
			return AdminOperation{}, err
		}
		if values["Max networks"] != "" {
			args = append(args, "-max-networks", values["Max networks"])
		}
		if len(args) == 3 {
			return AdminOperation{}, errors.New("no user settings changed")
		}
		refresh = []string{"user", "status"}
	case "user-identity-update":
		args = userRun(values["User"], "user", "update")
		for _, pair := range [][2]string{{"-nick", "Nickname"}, {"-realname", "Realname"}} {
			if values[pair[1]] != "" {
				args = append(args, pair[0], values[pair[1]])
			}
		}
		if clearSelection := values["Explicitly clear"]; clearSelection != "" {
			clearFlags := map[string][2]string{
				"nickname": {"-nick", "Nickname"},
				"realname": {"-realname", "Realname"},
			}
			clearField, ok := clearFlags[clearSelection]
			if !ok {
				return AdminOperation{}, fmt.Errorf("unknown Explicitly clear selection %q", clearSelection)
			}
			if values[clearField[1]] != "" {
				return AdminOperation{}, fmt.Errorf("clearing %s cannot be combined with a new value", clearSelection)
			}
			args = append(args, clearField[0], "")
		}
		if len(args) == 5 {
			return AdminOperation{}, errors.New("no IRC identity settings changed")
		}
		refresh = []string{"user", "status", values["User"]}
	case "user-delete":
		args = []string{"user", "delete", values["Username"]}
		refresh = []string{"user", "status"}
	case "network-create", "network-update":
		if fingerprint := values["Server TLS fingerprint"]; fingerprint != "" {
			if err := validateFingerprint(fingerprint, 32, 64); err != nil {
				return AdminOperation{}, fmt.Errorf("server TLS fingerprint: %w", err)
			}
		}
		networkOptions, err := networkArgs(form.Kind == "network-create")
		if err != nil {
			return AdminOperation{}, err
		}
		if form.Kind == "network-create" {
			args = userRun(values["User"], append([]string{"network", "create"}, networkOptions...)...)
		} else {
			if len(networkOptions) == 0 {
				return AdminOperation{}, errors.New("no network settings changed")
			}
			args = userRun(values["User"], append([]string{"network", "update", values["Network"]}, networkOptions...)...)
		}
		secrets = append(secrets, values["Password"])
		secrets = append(secrets, networkCommandSecrets...)
		refresh = userRun(values["User"], "network", "status")
	case "network-reconnect":
		args = userRun(values["User"], "network", "update", values["Network"])
		refresh = userRun(values["User"], "network", "status")
	case "network-update-lookup":
		mutating = false
		args = userRun(values["User"], "network", "status")
		refresh = args
	case "channel-update-lookup":
		mutating = false
		args = userRun(values["User"], "channel", "status", "-network", values["Network"])
		refresh = args
	case "network-delete":
		args = userRun(values["User"], "network", "delete", values["Network"])
		refresh = userRun(values["User"], "network", "status")
	case "network-status":
		mutating = false
		args = userRun(values["User"], "network", "status")
		refresh = args
	case "network-quote":
		args = userRun(values["User"], "network", "quote", values["Network"], values["IRC command"])
		secrets = append(secrets, values["IRC command"])
		refresh = userRun(values["User"], "network", "status")
	case "channel-create", "channel-update":
		if duration := values["Detach after"]; duration != "" {
			parsed, err := time.ParseDuration(duration)
			if err != nil || parsed < 0 {
				return AdminOperation{}, errors.New("detach after must be 0 or a non-negative Go duration such as 30m or 2h")
			}
		}
		channelOptions, err := channelArgs(form.Kind == "channel-create")
		if err != nil {
			return AdminOperation{}, err
		}
		if form.Kind == "channel-create" {
			args = userRun(values["User"], append([]string{"channel", "create", values["Channel"] + "/" + values["Network"]}, channelOptions...)...)
		} else {
			if len(channelOptions) == 0 {
				return AdminOperation{}, errors.New("no channel settings changed")
			}
			args = userRun(values["User"], append([]string{"channel", "update", values["Channel"] + "/" + values["Network"]}, channelOptions...)...)
		}
		refresh = userRun(values["User"], "channel", "status", "-network", values["Network"])
	case "channel-delete":
		args = userRun(values["User"], "channel", "delete", values["Channel"]+"/"+values["Network"])
		refresh = userRun(values["User"], "channel", "status", "-network", values["Network"])
	case "channel-status":
		mutating = false
		args = userRun(values["User"], "channel", "status")
		if values["Network"] != "" && values["Network"] != allNetworksSelection {
			args = append(args, "-network", values["Network"])
		}
		refresh = args
	case "cert-generate":
		if values["Key type"] == "rsa" || values["Key type"] == "" {
			bits, err := strconv.Atoi(values["RSA bits"])
			if err != nil || bits < 2048 || bits > 8192 {
				return AdminOperation{}, errors.New("RSA key size must be an integer from 2048 through 8192 bits")
			}
		}
		args = userRun(values["User"], "certfp", "generate", "-network", values["Network"])
		preflight = userRun(values["User"], "certfp", "fingerprint", "-network", values["Network"])
		if values["Key type"] != "" && values["Key type"] != "rsa" {
			args = append(args, "-key-type", values["Key type"])
		}
		if (values["Key type"] == "" || values["Key type"] == "rsa") && values["RSA bits"] != "" && values["RSA bits"] != "3072" {
			args = append(args, "-bits", values["RSA bits"])
		}
		refresh = userRun(values["User"], "network", "status")
	case "cert-fingerprint":
		mutating = false
		args = userRun(values["User"], "certfp", "fingerprint", "-network", values["Network"])
		refresh = args
	case "push-list", "push-remove", "account-push-list", "account-push-remove":
		scope := []string{"-account"}
		if !strings.HasPrefix(form.Kind, "account-") {
			scope = []string{"-network", values["Network"]}
		}
		refresh = userRun(values["User"], append([]string{"webpush", "list"}, scope...)...)
		mutating = strings.HasSuffix(form.Kind, "-remove")
		args = refresh
		if mutating {
			refs := strings.Split(values["References"], ",")
			seen := map[string]bool{}
			for i, raw := range refs {
				ref := strings.TrimSpace(raw)
				if len(refs) > 25 || seen[ref] || !pushReference.MatchString(ref) {
					return AdminOperation{}, errors.New("enter 1-25 distinct 16-character references from the current list")
				}
				seen[ref] = true
				refs[i] = ref
			}
			args = userRun(values["User"], append(append([]string{"webpush", "remove"}, scope...), "-confirm", strings.Join(refs, ","))...)
		}
	case "sasl-status":
		mutating = false
		args = userRun(values["User"], "sasl", "status", "-network", values["Network"])
		refresh = args
	case "sasl-set-plain":
		args = userRun(values["User"], "sasl", "set-plain", "-network", values["Network"], values["Upstream username"], values["Upstream password"])
		secrets = append(secrets, values["Upstream password"])
		refresh = userRun(values["User"], "sasl", "status", "-network", values["Network"])
	case "sasl-reset":
		args = userRun(values["User"], "sasl", "reset", "-network", values["Network"])
		refresh = userRun(values["User"], "sasl", "status", "-network", values["Network"])
	case "device-cert-status":
		mutating = false
		args = userRun(values["User"], "device-certificate", "status")
		refresh = args
	case "device-cert-create":
		if err := validateFingerprint(values["Fingerprint"], 64); err != nil {
			return AdminOperation{}, fmt.Errorf("fingerprint: %w", err)
		}
		args = userRun(values["User"], "device-certificate", "create", "-fingerprint", values["Fingerprint"], "-label", values["Label"])
		refresh = userRun(values["User"], "device-certificate", "status")
	case "device-cert-delete":
		if err := validateFingerprintRange(values["Fingerprint"], 6, 64); err != nil {
			return AdminOperation{}, fmt.Errorf("fingerprint: %w", err)
		}
		args = userRun(values["User"], "device-certificate", "delete", values["Fingerprint"])
		refresh = userRun(values["User"], "device-certificate", "status")
	case "server-notice":
		args = []string{"server", "notice", values["Message"]}
		refresh = []string{"server", "status"}
	case "server-debug":
		if values["Debug"] != "true" && values["Debug"] != "false" {
			return AdminOperation{}, errors.New("debug must be true or false")
		}
		args = []string{"server", "debug", values["Debug"]}
		refresh = []string{"server", "status"}
	default:
		return AdminOperation{}, fmt.Errorf("unsupported admin operation %q", form.Kind)
	}
	if len(args) == 0 {
		return AdminOperation{}, errors.New("operation has no command")
	}
	if values["User"] != "" {
		summary += " for user " + values["User"]
	}
	if values["Username"] != "" {
		summary += " / " + values["Username"]
	}
	if values["Network"] != "" {
		summary += " / network " + values["Network"]
	}
	if values["Channel"] != "" {
		summary += " / channel " + values["Channel"]
	}
	op := makeAdminOperation(config, summary, args, refresh, mutating, secrets)
	op.Preflight = append([]string(nil), preflight...)
	switch form.Kind {
	case "user-create", "network-create", "channel-create", "cert-generate", "device-cert-create":
		op.ConfirmationImpact = adminConfirmationAddition
	case "user-password-reset", "user-delete", "network-delete", "channel-delete", "sasl-reset", "device-cert-delete":
		op.ConfirmationImpact = adminConfirmationDestructive
	}
	switch form.Kind {
	case "network-update-lookup":
		op.FollowUpKind = "network-update"
		op.TargetUser = values["User"]
		op.TargetNetwork = values["Network"]
	case "channel-update-lookup":
		op.FollowUpKind = "channel-update"
		op.TargetUser = values["User"]
		op.TargetNetwork = values["Network"]
		op.TargetChannel = values["Channel"]
	case "user-create":
		if values["Admin"] == "true" {
			op.ConfirmPhrase = "CREATE ADMIN USER"
		}
	case "user-update":
		if values["Admin"] != "" {
			op.ConfirmPhrase = "CHANGE USER ADMIN STATUS"
		}
	case "user-password-reset":
		op.ConfirmPhrase = "RESET USER PASSWORD " + values["Username"]
	case "user-delete":
		op.ConfirmPhrase = "DELETE USER " + values["Username"]
	case "network-delete":
		op.ConfirmPhrase = "DELETE NETWORK " + values["Network"]
	case "network-quote":
		op.ConfirmPhrase = "SEND RAW COMMAND"
	case "network-create", "network-update":
		switch {
		case values["Explicitly clear"] != "":
			op.ConfirmPhrase = "CLEAR NETWORK SETTING"
			op.ConfirmationImpact = adminConfirmationDestructive
		case values["Server TLS fingerprint"] != "":
			op.ConfirmPhrase = "CHANGE SERVER TLS PIN"
		case values["Connect command"] != "" || values["Additional connect commands"] != "":
			op.ConfirmPhrase = "SET NETWORK CONNECT COMMANDS"
		case values["Ignore limit"] == "true":
			op.ConfirmPhrase = "IGNORE NETWORK LIMIT"
		}
	case "user-identity-update":
		if values["Explicitly clear"] != "" {
			op.ConfirmPhrase = "CLEAR USER IDENTITY SETTING"
			op.ConfirmationImpact = adminConfirmationDestructive
		}
	case "channel-delete":
		op.ConfirmPhrase = "DELETE CHANNEL " + values["Channel"]
	case "cert-generate":
		op.ConfirmPhrase = "GENERATE OR REPLACE UPSTREAM CERTIFICATE"
	case "sasl-set-plain":
		op.ConfirmPhrase = "SET SASL PLAIN"
	case "push-remove", "account-push-remove":
		op.ConfirmationImpact = adminConfirmationDestructive
		op.RequireFullPreview = true
		op.ConfirmPhrase = "REMOVE WEB PUSH"
	case "sasl-reset":
		op.ConfirmPhrase = "RESET SASL"
	case "device-cert-create":
		op.ConfirmPhrase = "REGISTER DEVICE CERTIFICATE"
	case "device-cert-delete":
		op.ConfirmPhrase = "DELETE DEVICE CERTIFICATE"
	case "server-notice":
		op.ConfirmPhrase = "BROADCAST SERVER NOTICE"
	case "server-debug":
		if values["Debug"] == "true" {
			op.ConfirmPhrase = "ENABLE DEBUG"
		}
	}
	if form.Kind == "user-create" {
		op.CapabilityUser = values["Username"]
	}
	if form.Kind == "user-delete" {
		op.NeedsSojuConfirmation = true
		op.TargetUser = values["Username"]
	}
	if form.Kind == "network-create" || form.Kind == "network-update" {
		if fallback := unixSchemeFallbackArgs(op.Args); len(fallback) > 0 {
			op.CompatibilityFallback = fallback
			op.FallbackPreview = redactedCommandPreview(config, fallback, secrets)
		}
	}
	return op, nil
}

func validateDiscoverableUsername(username string) error {
	if username != strings.TrimSpace(username) {
		return errors.New("username cannot begin or end with whitespace because Soju status output cannot represent it unambiguously")
	}
	for _, ambiguous := range []string{" (admin)", " (disabled)", " (admin, disabled)", " (disabled, admin)"} {
		if strings.HasSuffix(username, ambiguous) {
			return errors.New("username cannot end with a Soju status attribute marker such as " + ambiguous)
		}
	}
	return nil
}

func parseMaxNetworks(value string) (int, error) {
	limit, err := strconv.Atoi(value)
	if err != nil || limit < -1 {
		return 0, errors.New("max networks must be an integer of -1 or greater")
	}
	return limit, nil
}

func validateFingerprint(value string, allowedByteLengths ...int) error {
	decoded, err := decodeFingerprint(value)
	if err != nil {
		return err
	}
	for _, length := range allowedByteLengths {
		if len(decoded) == length {
			return nil
		}
	}
	lengths := make([]string, 0, len(allowedByteLengths))
	for _, length := range allowedByteLengths {
		lengths = append(lengths, strconv.Itoa(length*8))
	}
	return fmt.Errorf("must be a %s-bit fingerprint", strings.Join(lengths, " or "))
}

func validateFingerprintRange(value string, minimumBytes, maximumBytes int) error {
	decoded, err := decodeFingerprint(value)
	if err != nil {
		return err
	}
	if len(decoded) < minimumBytes || len(decoded) > maximumBytes {
		return fmt.Errorf("must contain between %d and %d fingerprint bytes", minimumBytes, maximumBytes)
	}
	return nil
}

func decodeFingerprint(value string) ([]byte, error) {
	decoded, err := hex.DecodeString(strings.ReplaceAll(value, ":", ""))
	if err != nil {
		return nil, errors.New("must contain only hexadecimal bytes, with optional colons")
	}
	return decoded, nil
}

func makeAdminOperation(config, summary string, args, refresh []string, mutating bool, secrets []string) AdminOperation {
	preview := redactedCommandPreview(config, args, secrets)
	return AdminOperation{
		Summary:               summary,
		Args:                  append([]string(nil), args...),
		Refresh:               append([]string(nil), refresh...),
		Mutating:              mutating,
		Secrets:               append([]string(nil), secrets...),
		Preview:               preview,
		NeedsSojuConfirmation: false,
	}
}

func redactedCommandPreview(config string, args, secrets []string) string {
	previewArgs := append([]string(nil), args...)
	for i, value := range previewArgs {
		for _, secret := range secrets {
			if secret != "" && value == secret {
				previewArgs[i] = "••••••"
			}
		}
	}
	return formatSojuCtlCommand(config, previewArgs)
}

var userDeleteConfirmationToken = regexp.MustCompile(` ([0-9a-f]{6})"`)

func parseUserDeleteConfirmation(output, expectedUsername string) ([]string, string, bool) {
	if expectedUsername == "" {
		return nil, "", false
	}
	expectedPrefix := `To confirm user deletion, send "user delete ` + expectedUsername
	start := strings.Index(output, expectedPrefix)
	if start < 0 {
		return nil, "", false
	}
	remainder := output[start+len(expectedPrefix):]
	match := userDeleteConfirmationToken.FindStringSubmatch(remainder)
	if len(match) != 2 || match[0] != remainder[:len(match[0])] {
		return nil, "", false
	}
	return []string{"user", "delete", expectedUsername, match[1]}, expectedUsername, true
}

func unixSchemeFallbackArgs(args []string) []string {
	fallback := append([]string(nil), args...)
	for index := 0; index+1 < len(fallback); index++ {
		if fallback[index] != "-addr" || !strings.HasPrefix(fallback[index+1], "unix://") {
			continue
		}
		fallback[index+1] = "irc+unix://" + strings.TrimPrefix(fallback[index+1], "unix://")
		return fallback
	}
	return nil
}

var unixSchemeCompatibilityError = regexp.MustCompile(`(?i)unknown scheme ["']unix["'].*supported schemes:.*irc\+unix`)

func isUnixSchemeCompatibilityError(output string) bool {
	return unixSchemeCompatibilityError.MatchString(output)
}

func redactText(text string, secrets []string) string {
	for _, secret := range secrets {
		if secret != "" {
			text = strings.ReplaceAll(text, secret, "••••••")
		}
	}
	return text
}
