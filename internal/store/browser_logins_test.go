package store

import (
	"testing"

	"github.com/lichdotdev/lich/api"
	"github.com/lichdotdev/lich/internal/providers"
)

// Every agent's browser is lich's own, so what decides is the session's
// sandbox alone, for all of them.
func TestOnlyASessionKnownToRunOutsideTheSandboxGetsTheLogins(t *testing.T) {
	for _, p := range providers.Registry {
		for sandbox, want := range map[string]bool{SessionUnconfined: true, SessionConfined: false, "": false} {
			t.Run(p.ID+"/"+sandbox, func(t *testing.T) {
				svc := sandboxProject(t, "/work/alpha")
				if _, err := svc.AddSession(t.Context(), api.AddSessionOptions{ProjectID: "p1", SessionID: "s1", Label: "one", Kind: p.ID, Sandbox: sandbox}); err != nil {
					t.Fatal(err)
				}
				project, ok := svc.LoginsProject("s1")
				if ok != want || want && project != "p1" {
					t.Fatalf("LoginsProject = %q, %v, want %v", project, ok, want)
				}
			})
		}
	}
	if _, ok := sandboxProject(t, "/work/beta").LoginsProject("gone"); ok {
		t.Fatal("a session the store does not hold gets logins")
	}
}

func TestLoginsAreKeptPerProjectAndOffUntilAsked(t *testing.T) {
	svc := sandboxProject(t, "/work/alpha")
	if svc.KeepsLogins("p1") {
		t.Fatal("on before anyone asked")
	}
	if err := svc.SetKeepsLogins("p1", true); err != nil {
		t.Fatal(err)
	}
	if !svc.KeepsLogins("p1") || svc.KeepsLogins("p2") || svc.KeepsLogins(globalScope) {
		t.Fatal("want p1 alone on")
	}
	if err := svc.SetKeepsLogins("p1", false); err != nil {
		t.Fatal(err)
	}
	if svc.KeepsLogins("p1") {
		t.Fatal("still on")
	}
}
