package main

import (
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
