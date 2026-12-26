// Package logging writes structured JSON logs with sensitive values removed.
package logging

import (
	"context"
	"io"
	"log/slog"
	"strings"

	"github.com/pradiptac/socman/backend/internal/platform/reqctx"
	"github.com/pradiptac/socman/backend/internal/platform/tracing"
)

// Matched as substrings of the lowercased attribute name.
var sensitive = []string{
	"password", "token", "secret", "authorization", "cookie", "otp", "recovery_code",
	"encryption_key", "email", "phone",
}

func New(w io.Writer, level string) *slog.Logger {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		l = slog.LevelInfo
	}
	return slog.New(handler{slog.NewJSONHandler(w, &slog.HandlerOptions{Level: l, ReplaceAttr: redact})})
}

func redact(_ []string, a slog.Attr) slog.Attr {
	name := strings.ToLower(a.Key)
	for _, s := range sensitive {
		if strings.Contains(name, s) {
			return slog.String(a.Key, "[redacted]")
		}
	}
	return a
}

// handler adds the request ID to every record logged with a request's context.
type handler struct{ slog.Handler }

func (h handler) Handle(ctx context.Context, r slog.Record) error {
	if id := reqctx.From(ctx).RequestID; id != "" {
		r.AddAttrs(slog.String("request_id", id))
	}
	if id := tracing.ID(ctx); id != "" {
		r.AddAttrs(slog.String("trace_id", id))
	}
	return h.Handler.Handle(ctx, r)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return handler{h.Handler.WithAttrs(attrs)}
}

func (h handler) WithGroup(name string) slog.Handler { return handler{h.Handler.WithGroup(name)} }
