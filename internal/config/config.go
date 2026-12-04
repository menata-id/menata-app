// Package config reads runtime configuration from the environment. It carries no business
// or Runtime Metadata concerns — those belong to internal/metadata.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds process-level configuration.
type Config struct {
	Port string
	// ListenHost is the address the server binds to. Loopback by default: the app sits behind Caddy (TLS, its own rules),
	// and a bind on every interface made :4000 reachable from the internet over plain HTTP. Set LISTEN_HOST only to
	// expose it on purpose (a container, a LAN dev box).
	ListenHost   string
	DatabaseURL  string
	MetadataPath string
	// TemplatePath is the template library root: the *.yaml Machine files an Application is installed
	// from, plus applications/ beside them (internal/installer). Separate from MetadataPath, which is
	// where installations land, because the two are genuinely different directories with different
	// rules -- one is only ever read, the other is written per Workspace. Deriving one from the other
	// (the library is MetadataPath's parent today) would be true only for the default layout.
	TemplatePath string

	// AdminUsername/AdminPassword and SessionSecret gate writes and reads behind a session
	// cookie (internal/authorization). Phase 2 (ROADMAP.md): one shared admin credential, no
	// per-user login yet. These have no safe default and must be set explicitly.
	AdminUsername string
	AdminPassword string
	SessionSecret string
	// SessionSecretsPrevious are keys that no longer sign but still verify (SESSION_SECRET_PREVIOUS, comma-separated):
	// the rotation window. SESSION_SECRET signs the session cookie, the pending-Workspace cookie and the invite, reset and
	// verification links; putting the old key here keeps every one of them readable until it is removed.
	SessionSecretsPrevious []string
	// AdminUserID is the mch_user record the shared admin credential resolves to (ROADMAP.md
	// Phase 7) -- the session cookie signs this real identity, not a hardcoded literal. Defaults
	// to the placeholder "admin" before a real mch_user record exists (bootstrap: log in with
	// the shared credential, create the record, then set this env var to its id and restart).
	AdminUserID string
	// SecureCookies must be true in production (HTTPS); false for local http://localhost dev,
	// where a Secure cookie would be silently dropped by the browser.
	SecureCookies bool
	// UploadsDir is the local-disk root for FieldTypeFile uploads (development-history.md Phase 11) --
	// 007 SS4.10's single-binary constraint, no object storage until a real scale case forces one.
	UploadsDir string

	// SMTPHost/Port/Username/Password/From configure internal/mail's SMTPMailer (email
	// verification, Phase 21 round 2). An empty SMTPHost means no real SMTP is configured --
	// internal/mail.NewMailerFromConfig falls back to logging instead of sending, never guessing
	// at credentials that were never supplied.
	SMTPHost     string
	SMTPPort     string
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	// AppBaseURL is this app's own externally-reachable origin, needed to build an absolute link
	// inside an email body -- a relative link means nothing once it's outside a browser tab that
	// already knows the origin. Defaults to a local dev URL using Port.
	AppBaseURL string

	// GeminiAPIKey configures internal/aiassist's real Gemini client (the "New application"/
	// "extend an application" AI conversation, Flow 2 gap study Tahap 8). An empty value means no
	// AI assistant is configured -- internal/aiassist.NewClientFromConfig returns an
	// UnconfiguredClient (mirrors SMTPHost's own posture), and the feature's own entry point is
	// hidden rather than offered-then-broken (internal/web, same "hide, don't 403" convention
	// ShowMembersAndGroups already uses).
	GeminiAPIKey string

	// PDFBrowser is the headless browser a page is printed to PDF with (`write: pdf`): a path to chrome-headless-shell or
	// Chromium. Empty means look for a known name on PATH; none found means PDF output is not offered (a page hides its
	// PDF button), the way an empty GeminiAPIKey hides the assistant.
	PDFBrowser string

	// AndroidPackageName and AndroidCertFingerprints publish this origin's Digital Asset Links
	// (/.well-known/assetlinks.json), the proof Chrome asks for before a Trusted Web Activity -- the
	// Google Play wrapper around this PWA -- may open it without a browser address bar. The package
	// name is the one chosen in Play Console; the fingerprints are the SHA-256 of the key Play
	// *signs the release with* (Play Console > App integrity > App signing, not the upload keystore),
	// comma-separated so the upload and signing keys may both be listed. Either empty means no
	// Android app is declared: the route answers 404 rather than publishing a half-declared link.
	AndroidPackageName      string
	AndroidCertFingerprints []string

	// ScheduleIntervalMinutes is how often cmd/server's own ticker calls
	// execution.RunScheduledEvents (the SLA-breach reminder, Flow 2 canvas re-audit 2026-09-27) --
	// the first, and so far only, schedule-shaped Event this runtime evaluates. 15 minutes by
	// default: frequent enough that "overdue" reads as roughly real-time, infrequent enough that
	// it never competes meaningfully with request traffic for the pool.
	ScheduleIntervalMinutes int

	// TrustedProxies lists the addresses (CIDRs or bare IPs, comma-separated in TRUSTED_PROXIES) whose
	// X-Forwarded-For this app believes when rate limiting. Default is loopback, which is where the Caddy
	// reverse proxy on this host connects from; behind anything else the limiter would see the proxy as
	// the only client. A peer outside the list is never trusted, so a client cannot choose its own budget.
	TrustedProxies []string

	// StatementTimeoutSeconds bounds every SQL statement the app issues (db.Connect, K20). 20 by default: the
	// slowest statement measured at this app's volume is a small fraction of a second, so the bound exists to
	// stop a runaway query holding a pooled connection, not to shape normal traffic. 0 disables it.
	StatementTimeoutSeconds int

	// MaxUploadMB caps one record write's request body, file uploads included, in megabytes (MAX_UPLOAD_MB; 20 by
	// default). A body over it is refused with 413 before it is read to disk (internal/web.parseRecordForm). Read it
	// through MaxUploadBytes, which also applies the default to an unset or non-positive value.
	MaxUploadMB int
	// MaxReadingsPerHour is how many documents one Workspace may send to the document reader in an hour (MAX_READINGS_PER_HOUR;
	// 60 by default): a ceiling against a loop, until a usage quota says otherwise. Zero or negative means the default.
	MaxReadingsPerHour int
	// MaxAssistantTurnsPerUserHour and MaxAssistantTurnsPerWorkspaceHour cap the messages people send the AI assistant in an
	// hour (MAX_ASSISTANT_TURNS_PER_USER_HOUR, MAX_ASSISTANT_TURNS_PER_WORKSPACE_HOUR): each one is a Gemini call of up to a
	// minute that the host pays for. Read them through AssistantTurnsPerUserHour/PerWorkspaceHour, which apply the defaults.
	MaxAssistantTurnsPerUserHour      int
	MaxAssistantTurnsPerWorkspaceHour int

	// BackupDir is where installer.SnapshotWorkspace writes a Workspace's installation before an install or an
	// assistant publish rewrites it (K10). Empty disables snapshots.
	BackupDir string
}

// Load reads Config from the environment, applying defaults where unset.
func Load() Config {
	port := getenv("PORT", "8080")
	return Config{
		Port:                              port,
		ListenHost:                        getenv("LISTEN_HOST", "127.0.0.1"),
		DatabaseURL:                       getenv("DATABASE_URL", ""),
		MetadataPath:                      getenv("METADATA_PATH", "metadata/workspaces"),
		TemplatePath:                      getenv("TEMPLATE_PATH", "metadata"),
		AdminUsername:                     getenv("ADMIN_USERNAME", ""),
		AdminPassword:                     getenv("ADMIN_PASSWORD", ""),
		SessionSecret:                     getenv("SESSION_SECRET", ""),
		SessionSecretsPrevious:            splitList(os.Getenv("SESSION_SECRET_PREVIOUS")),
		AdminUserID:                       getenv("ADMIN_USER_ID", "admin"),
		SecureCookies:                     getenv("SECURE_COOKIES", "true") == "true",
		UploadsDir:                        getenv("UPLOADS_DIR", "uploads"),
		SMTPHost:                          getenv("SMTP_HOST", ""),
		SMTPPort:                          getenv("SMTP_PORT", "587"),
		SMTPUsername:                      getenv("SMTP_USERNAME", ""),
		SMTPPassword:                      getenv("SMTP_PASSWORD", ""),
		SMTPFrom:                          getenv("SMTP_FROM", ""),
		AppBaseURL:                        getenv("APP_BASE_URL", "http://localhost:"+port),
		GeminiAPIKey:                      getenv("GEMINI_API_KEY", ""),
		PDFBrowser:                        getenv("PDF_BROWSER", ""),
		AndroidPackageName:                getenv("ANDROID_PACKAGE_NAME", ""),
		AndroidCertFingerprints:           splitList(getenv("ANDROID_CERT_FINGERPRINTS", "")),
		TrustedProxies:                    splitList(getenv("TRUSTED_PROXIES", "127.0.0.1,::1")),
		BackupDir:                         getenv("BACKUP_DIR", "backups/metadata"),
		StatementTimeoutSeconds:           getenvInt("STATEMENT_TIMEOUT_SECONDS", 20),
		ScheduleIntervalMinutes:           getenvInt("SCHEDULE_INTERVAL_MINUTES", 15),
		MaxUploadMB:                       getenvInt("MAX_UPLOAD_MB", DefaultMaxUploadMB),
		MaxReadingsPerHour:                getenvInt("MAX_READINGS_PER_HOUR", DefaultMaxReadingsPerHour),
		MaxAssistantTurnsPerUserHour:      getenvInt("MAX_ASSISTANT_TURNS_PER_USER_HOUR", DefaultMaxAssistantTurnsPerUserHour),
		MaxAssistantTurnsPerWorkspaceHour: getenvInt("MAX_ASSISTANT_TURNS_PER_WORKSPACE_HOUR", DefaultMaxAssistantTurnsPerWorkspaceHour),
	}
}

// DefaultMaxUploadMB is the record-write body cap when MAX_UPLOAD_MB is unset: generous enough for a scanned contract
// or a handful of photos, small enough that one request cannot fill the disk.
const DefaultMaxUploadMB = 20

// DefaultMaxReadingsPerHour is MaxReadingsPerHour when unset.
const DefaultMaxReadingsPerHour = 60

// The assistant's defaults come from measured use (2026-12-04, 29 days: 26 person-hours with a median of 4 turns, p95 18
// and a maximum of 24 in one hour), so they sit well above any ordinary conversation: a safety net against a runaway
// loop or an abusive session, not a rationing of normal use. Revisit with the ASSISTANT-LIMIT log lines.
const (
	DefaultMaxAssistantTurnsPerUserHour      = 40
	DefaultMaxAssistantTurnsPerWorkspaceHour = 120
)

// AssistantTurnsPerUserHour is MaxAssistantTurnsPerUserHour with the default standing in for an unset, zero or negative value.
func (c Config) AssistantTurnsPerUserHour() int {
	if c.MaxAssistantTurnsPerUserHour < 1 {
		return DefaultMaxAssistantTurnsPerUserHour
	}
	return c.MaxAssistantTurnsPerUserHour
}

// AssistantTurnsPerWorkspaceHour is MaxAssistantTurnsPerWorkspaceHour with the default standing in likewise.
func (c Config) AssistantTurnsPerWorkspaceHour() int {
	if c.MaxAssistantTurnsPerWorkspaceHour < 1 {
		return DefaultMaxAssistantTurnsPerWorkspaceHour
	}
	return c.MaxAssistantTurnsPerWorkspaceHour
}

// ReadingsPerHour is MaxReadingsPerHour with the default standing in for an unset, zero or negative value.
func (c Config) ReadingsPerHour() int {
	if c.MaxReadingsPerHour < 1 {
		return DefaultMaxReadingsPerHour
	}
	return c.MaxReadingsPerHour
}

// MaxUploadBytes is MaxUploadMB in bytes, with DefaultMaxUploadMB standing in for an unset, zero or negative value --
// a cap of nothing would refuse every upload, and a Config built in a test without one must still have a cap.
func (c Config) MaxUploadBytes() int64 {
	mb := c.MaxUploadMB
	if mb <= 0 {
		mb = DefaultMaxUploadMB
	}
	return int64(mb) << 20
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func splitList(v string) []string {
	var out []string
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func getenvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

// SessionKeys is the key ring for verifying what SessionSecret signed: the active key first, then the previous ones.
// Signing uses SessionSecret alone; every verifier takes this list (authorization.TestRotatedKeyStillVerifiesWhatItSigned,
// web.TestNoVerifierIsHandedASingleSecret).
func (c Config) SessionKeys() []string {
	if len(c.SessionSecretsPrevious) == 0 {
		return []string{c.SessionSecret}
	}
	return append([]string{c.SessionSecret}, c.SessionSecretsPrevious...)
}

// minSessionKeyLength is the shortest key the server starts with. HMAC-SHA256 is only as strong as its key; one shorter
// than the 32-byte hash output can be guessed offline from a single cookie, since the signature is right there in it.
const minSessionKeyLength = 32

// sessionKeyPlaceholder is the value .env.example ships. A copied file that was never edited would otherwise run
// with a key anyone can read in the repository.
const sessionKeyPlaceholder = "CHANGE_ME"

// SessionKeyProblem says why the keys cannot be used, or nil. A previous key is held to the same bar as the active
// one: it verifies, so a weak one lets a forged cookie in as surely as a weak active key would.
func (c Config) SessionKeyProblem() error {
	if c.SessionSecret == "" {
		return errors.New("SESSION_SECRET is not set: no safe default exists for a signing key")
	}
	check := func(name, k string) error {
		switch {
		case k == sessionKeyPlaceholder:
			return fmt.Errorf("%s is still the %s placeholder from .env.example: set a random value of at least %d characters", name, sessionKeyPlaceholder, minSessionKeyLength)
		case len(k) < minSessionKeyLength:
			return fmt.Errorf("%s is %d characters: it must be at least %d", name, len(k), minSessionKeyLength)
		}
		return nil
	}
	if err := check("SESSION_SECRET", c.SessionSecret); err != nil {
		return err
	}
	for _, k := range c.SessionSecretsPrevious {
		if err := check("SESSION_SECRET_PREVIOUS", k); err != nil {
			return err
		}
	}
	return nil
}
