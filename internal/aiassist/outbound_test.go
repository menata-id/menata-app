package aiassist

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func extractorAt(srv *httptest.Server) GeminiExtractor {
	return GeminiExtractor{APIKey: "test-key", HTTPClient: srv.Client(), Endpoint: srv.URL}
}

// TestAProviderThatIsBusyIsAskedAgainOnce: a 503 that asks for no wait is a "not now"; the second attempt is the one the
// person sees. Here the second attempt answers with something unusable, which proves it was made (and that its answer, not the
// 503, is what came back).
func TestAProviderThatIsBusyIsAskedAgainOnce(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"candidates":[]}`))
	}))
	defer srv.Close()
	_, err := extractorAt(srv).Extract(context.Background(), contractRequest())
	var pe *ProviderError
	if errors.As(err, &pe) {
		t.Fatalf("the busy answer came back as the result: %v", err)
	}
	if n.Load() != 2 {
		t.Errorf("provider was called %d times, want 2", n.Load())
	}
}

// TestAnAnswerNoRetryCanCureIsNotRepeated: a 402 means no credit; asking again spends time and changes nothing.
func TestAnAnswerNoRetryCanCureIsNotRepeated(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.WriteHeader(http.StatusPaymentRequired)
	}))
	defer srv.Close()
	_, err := extractorAt(srv).Extract(context.Background(), contractRequest())
	if FaultOf(err) != FaultBilling {
		t.Fatalf("fault = %v, want billing", FaultOf(err))
	}
	if n.Load() != 1 {
		t.Errorf("provider was called %d times, want 1", n.Load())
	}
}
