package rendering

import (
	"context"
	"time"

	"menata.app/internal/domain"
)

type viewerKey struct{}

type viewer struct {
	id  string
	now time.Time
}

// WithViewer puts on ctx who the page is drawn for and when, so a create form can start a Field at what the runtime would
// give it (`default: $today`, `$current_user`). The clock is read by the caller.
func WithViewer(ctx context.Context, id string, now time.Time) context.Context {
	return context.WithValue(ctx, viewerKey{}, viewer{id: id, now: now})
}

// createDefault is f's declared default as this request's create form starts it; nil when it has none here. With no viewer on
// ctx a default that depends on one is left to the create route.
func createDefault(ctx context.Context, m *domain.Machine, f domain.Field) any {
	v, ok := ctx.Value(viewerKey{}).(viewer)
	if !ok {
		if s, isText := f.Default.(string); isText {
			if _, day := domain.DayOffset(s); day || s == domain.DefaultCurrentUserToken {
				return nil
			}
		}
		return f.Default
	}
	value, _ := m.DefaultValue(f, v.now, v.id)
	return value
}
