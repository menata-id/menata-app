package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"menata.app/internal/config"
	"menata.app/internal/domain"
	"menata.app/internal/rendering"
)

// A screen of a scoped view group opens at the viewer's last choice: the choice is kept, a full page asked for without it is sent
// to the address that names it, an address naming another wins, and one viewer's choice is not another's.
func TestAScopeChoiceIsRememberedPerViewer(t *testing.T) {
	group := domain.ViewGroup{Scope: &domain.ViewScope{Parameter: "project", Machine: "mch_project"}}
	header := &rendering.ViewHeader{Preset: &rendering.ViewPreset{Value: "rec_one"}}

	chose := httptest.NewRecorder()
	if keepScope(chose, httptest.NewRequest(http.MethodGet, "/pages/nav_x?project=rec_one", nil), config.Config{}, group, header, "usr_a") {
		t.Fatal("an address that names the choice must be served, not redirected")
	}
	cookies := chose.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %v, want the one choice", cookies)
	}

	again := httptest.NewRequest(http.MethodGet, "/pages/nav_x?range=month", nil)
	again.AddCookie(cookies[0])
	if got := scopeParams(again, group, "usr_a")["project"]; got != "rec_one" {
		t.Errorf("remembered choice = %q, want rec_one", got)
	}
	if got := scopeParams(again, group, "usr_b")["project"]; got != "" {
		t.Errorf("another viewer got %q, want no choice", got)
	}
	sent := httptest.NewRecorder()
	if !keepScope(sent, again, config.Config{}, group, header, "usr_a") {
		t.Fatal("a full page without the choice must be sent to the address that names it")
	}
	if got := sent.Header().Get("Location"); got != "/pages/nav_x?project=rec_one&range=month" {
		t.Errorf("Location = %q", got)
	}

	other := httptest.NewRequest(http.MethodGet, "/pages/nav_x?project=rec_two", nil)
	other.AddCookie(cookies[0])
	if got := scopeParams(other, group, "usr_a")["project"]; got != "rec_two" {
		t.Errorf("the address must win over the remembered choice, got %q", got)
	}
}
