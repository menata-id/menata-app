package authorization

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// ks is a key ring written the way a test reads it: the first key signs, every key verifies.
func ks(keys ...string) []string { return keys }

const (
	oldKey = "old-key-0123456789-0123456789-0123456789"
	newKey = "new-key-0123456789-0123456789-0123456789"
)

// cookieRequest carries one cookie, as the browser would send it back.
func cookieRequest(name, value string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: name, Value: value})
	return r
}

// TestRotatedKeyStillVerifiesWhatItSigned: one SESSION_SECRET signs five kinds of value (the session cookie, the
// pending-Workspace cookie and the invite, reset and verification links). Rotation must keep every one of them
// readable while the old key sits in the previous list, or a link already in someone's inbox dies on deploy; and it
// must stop reading them once the old key is removed, or rotating changes nothing.
func TestRotatedKeyStillVerifiesWhatItSigned(t *testing.T) {
	rotated := ks(newKey, oldKey) // after rotation: new signs, old only verifies
	removed := ks(newKey)         // after the old key is dropped from the list

	cases := map[string]struct {
		issue  func() func(keys []string) bool // signs with the OLD key, returns a verifier
		reason string
	}{
		"session cookie": {issue: func() func([]string) bool {
			v := encodeCookie(oldKey, "rec_user1", 2)
			return func(k []string) bool {
				s, g, ok := CurrentSession(cookieRequest(SessionCookieName, v), k)
				return ok && s == "rec_user1" && g == 2
			}
		}},
		"pending-workspace cookie": {issue: func() func([]string) bool {
			v := encodeCookie(oldKey, "a@example.com", 0)
			return func(k []string) bool {
				e, ok := PendingEmail(cookieRequest(PendingWorkspaceCookieName, v), k)
				return ok && e == "a@example.com"
			}
		}},
		"invite link": {issue: func() func([]string) bool {
			tok := NewInviteToken(oldKey, "a@example.com", "ws_1")
			return func(k []string) bool {
				e, w, ok := VerifyInviteToken(k, tok)
				return ok && e == "a@example.com" && w == "ws_1"
			}
		}},
		"password reset link": {issue: func() func([]string) bool {
			tok := NewPasswordResetToken(oldKey, "a@example.com", "hash")
			return func(k []string) bool {
				e, _, ok := VerifyPasswordResetToken(k, tok)
				return ok && e == "a@example.com"
			}
		}},
		"email verification link": {issue: func() func([]string) bool {
			tok := NewEmailVerificationToken(oldKey, "a@example.com")
			return func(k []string) bool {
				e, ok := VerifyEmailVerificationToken(k, tok)
				return ok && e == "a@example.com"
			}
		}},
	}
	for name, c := range cases {
		verify := c.issue()
		if !verify(ks(oldKey)) {
			t.Errorf("%s: the value does not verify under the key that signed it (the test is not reaching what it stands for)", name)
		}
		if !verify(rotated) {
			t.Errorf("%s: signed with the old key, refused while the old key is still listed", name)
		}
		if verify(removed) {
			t.Errorf("%s: signed with the old key, still accepted after it was removed from the list", name)
		}
	}
}

// TestNewValuesAreSignedWithTheFirstKey: signing never uses a previous key; the caller hands the signers one secret,
// and a value they make verifies with the new key alone.
func TestNewValuesAreSignedWithTheFirstKey(t *testing.T) {
	v := encodeCookie(newKey, "rec_user1", 1)
	if _, _, ok := CurrentSession(cookieRequest(SessionCookieName, v), ks(newKey)); !ok {
		t.Error("a cookie signed with the new key does not verify under the new key alone")
	}
	if _, _, ok := CurrentSession(cookieRequest(SessionCookieName, v), ks(oldKey)); ok {
		t.Error("a cookie signed with the new key verified under the old key")
	}
}

// TestAnEmptyKeyNeverVerifies: HMAC with an empty key is a valid HMAC, so a ring with a blank entry (a trailing comma
// in SESSION_SECRET_PREVIOUS, an unset variable) would accept a signature anyone can compute.
func TestAnEmptyKeyNeverVerifies(t *testing.T) {
	forged := encodeCookie("", "rec_admin", 0)
	for _, ring := range [][]string{ks(""), ks(newKey, ""), nil} {
		if _, _, ok := CurrentSession(cookieRequest(SessionCookieName, forged), ring); ok {
			t.Errorf("a cookie signed with the empty key verified under ring %q", ring)
		}
	}
	tok := newSignedToken("", "x", time.Hour)
	if _, ok := verifySignedToken(ks(newKey, ""), tok); ok {
		t.Error("a token signed with the empty key verified")
	}
}
