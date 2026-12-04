package applog

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

type requestIDKey struct{}

// WithRequestID returns ctx carrying the id the person was shown (X-Request-Id).
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestID is the id ctx carries, "" outside a request.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// Q marks a string attribute to be written quoted (%q).
type Q string

// Handler prints a record in the log's contract shape. See the package comment.
type Handler struct {
	level slog.Level
}

// New is a Handler that prints records at INFO and above.
func New() *Handler { return &Handler{level: slog.LevelInfo} }

// L is the logger code calls. It is not the slog default (see the package comment).
var L = slog.New(New())

func (h *Handler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.level }

// WithAttrs and WithGroup are not used by this app's lines; refusing them loudly beats printing a shape no reader expects.
func (h *Handler) WithAttrs([]slog.Attr) slog.Handler {
	panic("applog: WithAttrs is not supported; pass attributes at the call")
}
func (h *Handler) WithGroup(string) slog.Handler { panic("applog: WithGroup is not supported") }

func (h *Handler) Handle(ctx context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool {
		b.WriteByte(' ')
		b.WriteString(a.Key)
		b.WriteByte('=')
		b.WriteString(format(a.Value))
		return true
	})
	if r.Level >= slog.LevelWarn {
		b.WriteString(" lvl=" + r.Level.String())
	}
	if id := RequestID(ctx); id != "" {
		b.WriteString(" rid=" + id)
	}
	return log.Output(3, b.String())
}

// format writes one value the way the %s/%d/%v/%q of the replaced format string did.
func format(v slog.Value) string {
	v = v.Resolve()
	switch v.Kind() {
	case slog.KindString:
		return v.String()
	case slog.KindDuration:
		return v.Duration().String()
	case slog.KindTime:
		return v.Time().Format(time.RFC3339)
	case slog.KindAny:
		switch x := v.Any().(type) {
		case Q:
			return strconv.Quote(string(x))
		case error:
			return x.Error()
		default:
			return fmt.Sprint(x)
		}
	default:
		return v.String()
	}
}
