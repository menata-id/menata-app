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
