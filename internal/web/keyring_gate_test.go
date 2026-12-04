package web

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestNoVerifierIsHandedASingleSecret: every place that reads a signed cookie or link passes the key ring
// (cfg.SessionKeys()), never cfg.SessionSecret. A verifier given the one active key would reject everything the
// previous key signed, so the day the key is rotated the call site that was missed logs people out or kills an
// emailed link, and no test of a single key notices. Signing is the other way round: it takes SessionSecret alone.
//
// It reads the sources of internal/web and cmd/server (the packages that hold request handling), non-test files.
func TestNoVerifierIsHandedASingleSecret(t *testing.T) {
	verifier := regexp.MustCompile(`\b(CurrentUserID|CurrentSession|IsAuthenticated|PendingEmail|VerifyInviteToken|VerifyPasswordResetToken|VerifyEmailVerificationToken)\(([^()]|\([^()]*\))*\bSessionSecret\b`)
	var scanned, verifiers int
	for _, dir := range []string{".", filepath.Join("..", "..", "cmd", "server")} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") || strings.HasSuffix(f, "_templ.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			scanned++
			verifiers += len(regexp.MustCompile(`SessionKeys\(\)`).FindAll(src, -1))
			for _, m := range verifier.FindAll(src, -1) {
				t.Errorf("%s hands a verifier the single secret: %s", f, m)
			}
		}
	}
	// The gate must be looking at the real thing: a refactor that renames the helper would otherwise leave this
	// passing over zero call sites.
	if scanned < 20 || verifiers < 20 {
		t.Errorf("the gate saw %d files and %d key-ring call sites; it no longer reads what it guards", scanned, verifiers)
	}
}
