package rendering

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// templ reads `@name(` as a call only at the start of a line; after text on the same line it is printed as written.
func TestCheckYourEmailLinksToResend(t *testing.T) {
	var buf bytes.Buffer
	if err := CheckYourEmailPage("person@example.com").Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if !strings.Contains(html, `href="/resend-verification"`) || strings.Contains(html, "@staticLink") {
		t.Errorf("the resend link is not drawn as a link:\n%s", html)
	}
}
