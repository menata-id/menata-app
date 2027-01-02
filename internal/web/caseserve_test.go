package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"menata.app/internal/authorization"
)

// afterScenario, when a test sets it, is called with the Workspace a scenario has just filled, before it is removed.
var afterScenario func(h http.Handler, sc caseScenario, cookies map[string]string, subst func(string) string)

// TestServeCase keeps a played case on a local port, for looking at its screens in a browser. It does nothing unless
// CASE_SERVE names the file to write the address, the actors' session cookies and the screens to; it serves until a
// file of that name with ".stop" appears, or ten minutes. CASE names the case (house_project).
func TestServeCase(t *testing.T) {
	out := os.Getenv("CASE_SERVE")
	if out == "" {
		t.Skip("set CASE_SERVE to serve a case to a browser")
	}
	name := os.Getenv("CASE")
	if name == "" {
		name = "house_project"
	}
	type screen struct{ Actor, Path string }
	afterScenario = func(h http.Handler, sc caseScenario, cookies map[string]string, subst func(string) string) {
		srv := httptest.NewServer(h)
		defer srv.Close()
		// The screens are the ones the scenario itself opens and expects to be shown.
		var screens []screen
		seen := map[screen]bool{}
		for _, s := range sc.Steps {
			if s.View == nil || s.Expect != "ok" {
				continue
			}
			one := screen{s.As, subst(s.View.Path)}
			if !seen[one] {
				seen[one] = true
				screens = append(screens, one)
			}
		}
		b, _ := json.Marshal(map[string]any{"url": srv.URL, "cookieName": authorization.SessionCookieName, "cookies": cookies, "screens": screens})
		if err := os.WriteFile(out, b, 0o600); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 600; i++ {
			if _, err := os.Stat(out + ".stop"); err == nil {
				return
			}
			time.Sleep(time.Second)
		}
	}
	defer func() { afterScenario = nil }()
	rep := playCase(t, authTestPool(t), "testdata/cases/"+name)
	if !rep.Loads {
		t.Fatalf("case %s does not load: %v", name, rep.Results)
	}
}
