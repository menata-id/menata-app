package installer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The setting is one line: written, replaced and removed, in the manifest or in one Application's file, comments kept.
func TestSetTimezoneWritesOneLine(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "ws.yaml")
	app := filepath.Join(dir, "app.yaml")
	for path, body := range map[string]string{
		manifest:                       "# kept\nworkspace: ws\nmachines:\n  - mch.yaml\napplications:\n  - app.yaml\n",
		app:                            "id: app_a\nname: A # kept\nmachines: [mch_a]\n",
		filepath.Join(dir, "mch.yaml"): "id: mch_a\nname: A\nfields:\n  - {id: fld_title, name: Title, type: text}\n",
	} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for _, c := range []struct{ app, value, path, want string }{
		{"", "+7", manifest, "workspace: ws\ntimezone: \"+7\"\nmachines"},
		{"", "+8", manifest, "workspace: ws\ntimezone: \"+8\"\nmachines"},
		{"app_a", "-3", app, "id: app_a\ntimezone: \"-3\"\nname: A # kept"},
		{"", "", manifest, "# kept\nworkspace: ws\nmachines"},
	} {
		changed, err := SetTimezone(manifest, c.app, c.value)
		if err != nil || !changed || !strings.Contains(read(c.path), c.want) {
			t.Fatalf("%q %q: changed=%v err=%v\n%s", c.app, c.value, changed, err, read(c.path))
		}
	}
	if changed, err := SetTimezone(manifest, "", ""); changed || err != nil {
		t.Errorf("asking for the state it is in: changed=%v err=%v", changed, err)
	}
	if _, err := SetTimezone(manifest, "", "Asia/Jakarta"); err == nil {
		t.Error("a zone name was written")
	}
}
