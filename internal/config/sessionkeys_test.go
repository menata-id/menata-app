package config

import (
	"strings"
	"testing"
)

const goodKey = "0123456789abcdef0123456789abcdef0123456789abcdef"

// TestSessionKeysListTheActiveKeyFirst: the first key signs, so it must be the active one whatever the previous list
// holds; a Config built without a previous list (every test fixture) has exactly one key.
func TestSessionKeysListTheActiveKeyFirst(t *testing.T) {
	c := Config{SessionSecret: goodKey, SessionSecretsPrevious: []string{"older-0123456789-0123456789-0123456789"}}
	got := c.SessionKeys()
	if len(got) != 2 || got[0] != goodKey || got[1] != c.SessionSecretsPrevious[0] {
		t.Errorf("SessionKeys() = %q, want the active key then the previous ones", got)
	}
	if one := (Config{SessionSecret: "fixture"}).SessionKeys(); len(one) != 1 || one[0] != "fixture" {
		t.Errorf("a Config with no previous list has keys %q, want just its secret", one)
	}
}

// TestSessionSecretsPreviousComesFromTheEnvironment: comma-separated, blanks dropped, so a trailing comma cannot
// add an empty key (which would verify anything, see authorization.TestAnEmptyKeyNeverVerifies).
func TestSessionSecretsPreviousComesFromTheEnvironment(t *testing.T) {
	t.Setenv("SESSION_SECRET", goodKey)
	t.Setenv("SESSION_SECRET_PREVIOUS", " older-a-0123456789-0123456789-0123456789 , ,older-b-0123456789-0123456789-0123456789,")
	c := Load()
	if len(c.SessionSecretsPrevious) != 2 || strings.Contains(strings.Join(c.SessionSecretsPrevious, "|"), " ") {
		t.Errorf("SessionSecretsPrevious = %q, want two trimmed keys", c.SessionSecretsPrevious)
	}
}

// TestSessionKeyProblem: what the server refuses to start with. The placeholder is the one that matters most: it is
// the literal value in .env.example, so a copied file runs with a key anyone can read in the repository.
func TestSessionKeyProblem(t *testing.T) {
	short := "too-short-key"
	for name, c := range map[string]struct {
		cfg     Config
		wantErr string // "" = accepted
	}{
		"good key":                {Config{SessionSecret: goodKey}, ""},
		"good key and previous":   {Config{SessionSecret: goodKey, SessionSecretsPrevious: []string{goodKey + "x"}}, ""},
		"empty":                   {Config{}, "SESSION_SECRET"},
		"placeholder":             {Config{SessionSecret: "CHANGE_ME"}, "CHANGE_ME"},
		"placeholder, padded":     {Config{SessionSecret: "CHANGE_ME" + strings.Repeat("x", 30)}, ""}, // long enough, and not the literal
		"short":                   {Config{SessionSecret: short}, "32"},
		"short previous":          {Config{SessionSecret: goodKey, SessionSecretsPrevious: []string{short}}, "SESSION_SECRET_PREVIOUS"},
		"previous is placeholder": {Config{SessionSecret: goodKey, SessionSecretsPrevious: []string{"CHANGE_ME"}}, "SESSION_SECRET_PREVIOUS"},
	} {
		err := c.cfg.SessionKeyProblem()
		switch {
		case c.wantErr == "" && err != nil:
			t.Errorf("%s: refused: %v", name, err)
		case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
			t.Errorf("%s: err = %v, want one naming %q", name, err, c.wantErr)
		}
	}
}
