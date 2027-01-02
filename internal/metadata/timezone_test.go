package metadata

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// An Application's `timezone:` wins over the Workspace's, and a Machine takes the one of the Application that claims it.
func TestTimezoneOfAnApplicationWinsOverTheWorkspaces(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"a", "b"} {
		write("mch_"+id+".yaml", "id: mch_"+id+"\nname: "+id+"\nfields:\n  - {id: fld_title, name: Title, type: text}\n")
	}
	write("app_a.yaml", "id: app_a\nname: A\nmachines: [mch_a]\n")
	write("app_b.yaml", "id: app_b\nname: B\ntimezone: \"+9\"\nmachines: [mch_b]\n")
	write("ws.yaml", "workspace: ws\ntimezone: +7\nmachines: [mch_a.yaml, mch_b.yaml]\napplications: [app_a.yaml, app_b.yaml]\n")
	loaded, err := LoadApplication(filepath.Join(dir, "ws.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	for i, want := range []string{"+07:00", "+09:00"} {
		if got := loaded.Machines[i].LocalTime(at).Format("-07:00"); got != want {
			t.Errorf("%s: %s, want %s", loaded.Machines[i].ID, got, want)
		}
	}
	write("ws.yaml", "workspace: ws\ntimezone: Asia/Jakarta\nmachines: []\napplications: []\n")
	if _, err := LoadApplication(filepath.Join(dir, "ws.yaml")); err == nil {
		t.Error("a zone name was accepted")
	}
}
