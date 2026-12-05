package conformance

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestOnlyTheOutboxWorkerSendsMail: every email is queued (data.Store.EnqueueEmail) and delivered by internal/outbox, which retries it, paces the
// shared relay and shares it fairly across Workspaces. A call to a Mailer's Send anywhere else is an email that can be lost to the first relay
// outage, and is not paced. internal/mail defines Send and may call itself; tests may fake it.
func TestOnlyTheOutboxWorkerSendsMail(t *testing.T) {
	send := regexp.MustCompile(`(?i)\bmailer\.Send\(`)
	var hits []string
	for _, root := range []string{"../../internal", "../../cmd"} {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			slash := filepath.ToSlash(path)
			if strings.Contains(slash, "/internal/outbox/") || strings.Contains(slash, "/internal/mail/") {
				return nil
			}
			src, rerr := os.ReadFile(path)
			if rerr != nil {
				return nil
			}
			for i, l := range strings.Split(string(src), "\n") {
				if code, _, _ := strings.Cut(l, "//"); send.MatchString(code) {
					hits = append(hits, slash+":"+strconv.Itoa(i+1))
				}
			}
			return nil
		})
	}
	if len(hits) > 0 {
		t.Errorf("mail is sent outside internal/outbox, where it can be lost and is not paced; queue it with data.Store.EnqueueEmail instead: %v", hits)
	}
}

// TestOutboundHTTPGoesThroughTheOutboundClient: a call to the model provider (and any service after it) is sent by
// internal/outbound, which retries what a retry can cure, reads Retry-After and stops at the caller's deadline. A bare
// `HTTPClient.Do(` elsewhere is a call that gives up at the first 429 or 503 and treats a service's "not now" as a failure.
func TestOutboundHTTPGoesThroughTheOutboundClient(t *testing.T) {
	call := regexp.MustCompile(`\bHTTPClient\.Do\(`)
	var hits []string
	for _, root := range []string{"../../internal", "../../cmd"} {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			slash := filepath.ToSlash(path)
			if strings.Contains(slash, "/internal/outbound/") {
				return nil
			}
			src, rerr := os.ReadFile(path)
			if rerr != nil {
				return nil
			}
			for i, l := range strings.Split(string(src), "\n") {
				if code, _, _ := strings.Cut(l, "//"); call.MatchString(code) {
					hits = append(hits, slash+":"+strconv.Itoa(i+1))
				}
			}
			return nil
		})
	}
	if len(hits) > 0 {
		t.Errorf("HTTP is sent outside internal/outbound, with no retry and no Retry-After; use outbound.Client: %v", hits)
	}
}

// TestEveryPaidRouteIsPaced: a POST route whose handler is given the model provider (d.AIClient, d.Extractor) is wrapped by
// rateLimitPaid, so a burst from one person in one Workspace is stopped before it reaches the provider. The stored hourly caps
// count totals; this is the pace. A new paid route that forgets the wrapper fails here.
func TestEveryPaidRouteIsPaced(t *testing.T) {
	src, err := os.ReadFile("../../internal/web/router.go")
	if err != nil {
		t.Fatal(err)
	}
	paid := 0
	for i, l := range strings.Split(string(src), "\n") {
		code, _, _ := strings.Cut(l, "//")
		if !strings.Contains(code, ".Post(") || !(strings.Contains(code, "d.AIClient") || strings.Contains(code, "d.Extractor")) {
			continue
		}
		paid++
		if !strings.Contains(code, "rateLimitPaid(") {
			t.Errorf("router.go:%d is a POST route that spends the model provider's money and is not wrapped by rateLimitPaid: %s", i+1, strings.TrimSpace(code))
		}
	}
	if paid == 0 {
		t.Error("found no paid POST route in router.go; the gate reads nothing and proves nothing")
	}
}
