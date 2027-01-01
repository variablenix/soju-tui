package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestWebPushOperations(t *testing.T) {
	for _, kind := range []string{"push-list", "push-remove", "account-push-list", "account-push-remove"} {
		f, err := newAdminForm(kind)
		if err != nil {
			t.Fatal(err)
		}
		for i, v := range f.Fields {
			f.Fields[i].Value = map[string]string{"User": "alice", "Network": "test", "References": "0123456789abcdef, fedcba9876543210"}[v.Label]
		}
		op, err := buildAdminOperation("", f)
		if err != nil {
			t.Fatal(err)
		}
		scope := "-network test"
		if strings.HasPrefix(kind, "account-") {
			scope = "-account"
		}
		if strings.Join(op.Refresh, " ") != "user run alice webpush list "+scope {
			t.Fatal(op.Refresh)
		}
		if strings.HasSuffix(kind, "remove") {
			if !op.Mutating || op.ConfirmPhrase != "REMOVE WEB PUSH" || op.ConfirmationImpact != adminConfirmationDestructive || strings.Join(op.Args, " ") != "user run alice webpush remove "+scope+" -confirm 0123456789abcdef,fedcba9876543210" {
				t.Fatal(op)
			}
			for _, bad := range []string{"", "*", "-account", "0123456789abcdef,0123456789abcdef"} {
				f.Fields[len(f.Fields)-1].Value = bad
				if _, err = buildAdminOperation("", f); err == nil {
					t.Fatal(bad)
				}
			}
		} else if op.Mutating {
			t.Fatal(op)
		}
	}
}

func TestWebPushMenuDiscovery(t *testing.T) {
	app := newTestApp()
	defer app.close()
	for _, tc := range []struct {
		help            string
		lists, removals int
	}{
		{sojuV0101UserHelp, 0, 0},
		{"available commands: webpush remove", 0, 0},
		{"available commands: webpush list", 2, 0},
		{"available commands: webpush list, webpush remove", 2, 2},
	} {
		app.admin.Capabilities = AdminCapabilities{Known: true, Commands: parseAdminCommandHelp(tc.help)}
		count := map[string]int{}
		for _, item := range app.adminMenuItemsLocked() {
			count[item.Command]++
		}
		if count["webpush list"] != tc.lists || count["webpush remove"] != tc.removals {
			t.Errorf("help %q gave %v", tc.help, count)
		}
	}
}

func TestWebPushFullPreview(t *testing.T) {
	app := newTestApp()
	defer app.close()
	app.backend = &SojuCtl{Path: "/usr/bin/sojuctl", Config: "/etc/soju/config"}
	f, err := newAdminForm("push-remove")
	if err != nil {
		t.Fatal(err)
	}
	refs := []string{}
	for i := 0; i < 25; i++ {
		refs = append(refs, fmt.Sprintf("%016x", i))
	}
	f.Fields[0].Value = "alice"
	f.Fields[1].Value = "example"
	f.Fields[2].Value = strings.Join(refs, ",")
	op, err := buildAdminOperation(app.backend.Config, f)
	if err != nil {
		t.Fatal(err)
	}
	app.admin.Confirm = &AdminConfirmation{Operation: op, Input: []rune(op.ConfirmPhrase)}
	if !strings.Contains(renderAdminScreen(t, app, 80, 15), "Removal paused") {
		t.Fatal("clipped preview allowed")
	}
	app.adminHandleKeyWithViewport("enter", 0, 39, 11)
	if app.admin.Confirm == nil || app.admin.Busy {
		t.Fatal("submitted a clipped preview")
	}
	large := renderAdminScreen(t, app, 128, 26)
	_, x, width, _ := adminContentGeometry(128, 26)
	var content strings.Builder
	for _, line := range strings.Split(strings.TrimSuffix(large, "\n"), "\n") {
		content.WriteString(strings.TrimRight(string([]rune(line)[x+2:x+width-2]), " "))
	}
	if !strings.Contains(large, "Type exactly: REMOVE WEB PUSH") || !strings.Contains(content.String(), strings.Join(refs, ",")) {
		t.Fatalf("preview missing last reference or prompt: %s", large)
	}
	app.adminHandleKey("esc", 0)
	if app.admin.Confirm != nil {
		t.Fatal("cancel failed")
	}
}
